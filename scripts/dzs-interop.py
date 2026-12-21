"""Independent DZS decoder checks and reproducible corruption fixtures.

Run from the repository root with Python 3 and msgpack installed.
Pass --fixtures NEW_DIRECTORY to keep the generated test files for manual use.
All inputs come from the public examples in this repository.
"""
import argparse
import copy
import json
import math
import subprocess
import tempfile
import warnings
import zipfile
from hashlib import sha256
from pathlib import Path

import msgpack

SAMPLES = Path("examples/dzs")
MANIFEST = "manifest.msgpack"
DOCUMENT = "document.msgpack"
SLIDE = "slides/00000001.msgpack"
COVER = "previews/cover.webp"
EXTENSION = "extensions/lab/reference.bin"
VECTOR = [None, False, True, -9007199254740991, -33, 0, 127, 128, 1.5, 9007199254740991, "文 ✨"]
VECTOR_HEX = "9bc0c2c3d3ffe0000000000001d0df007fcc80cb3ff8000000000000cf001fffffffffffffa7e6968720e29ca8"


def checked_pairs(pairs):
    keys = [k for k, _ in pairs]
    assert all(isinstance(k, str) for k in keys)
    assert keys == sorted(set(keys), key=lambda k: k.encode("utf-8"))
    return dict(pairs)


def decode(data):
    obj = msgpack.unpackb(data, raw=False, object_pairs_hook=checked_pairs)
    assert isinstance(obj, dict)
    assert encode(obj) == data
    return obj


def canonical(value):
    if isinstance(value, dict):
        return {k: canonical(value[k]) for k in sorted(value)}
    if isinstance(value, list):
        return [canonical(v) for v in value]
    if isinstance(value, (int, float)):
        assert math.isfinite(value) and abs(value) <= 2**53 - 1
    else:
        assert value is None or isinstance(value, str)
    return value


def encode(value):
    return msgpack.packb(canonical(value), use_bin_type=True)


def read_sample(path):
    with zipfile.ZipFile(path) as archive:
        assert archive.testzip() is None
        assert archive.namelist()[0] == MANIFEST
        assert archive.getinfo(MANIFEST).compress_type == zipfile.ZIP_STORED
        records = {n: archive.read(n) for n in archive.namelist()}
    m = decode(records.pop(MANIFEST))
    assert m["format"] == "DeziroSlides"
    assert m["entries"].keys() == records.keys()
    for key, data in records.items():
        assert m["entries"][key]["sha256"] == sha256(data).hexdigest()
        assert m["entries"][key]["size"] == len(data)
        if key.endswith(".msgpack") and not key.startswith("extensions/"):
            decode(data)
    index = decode(records[DOCUMENT])
    assert len(index["slides"]) == m["pageCount"]
    for name in ("slides", "scenes", "datasets"):
        for row in index.get(name, []):
            assert decode(records[row["path"]])["id"] == row["id"]
    for row in index.get("assets", []):
        digest = sha256(records[row["path"]]).hexdigest()
        assert row["path"] == f"assets/sha256/{digest[:2]}/{digest}"
        assert row["record"]["digest"].lower().removeprefix("sha256:") == digest
    return m, records


def fixture(folder, name, meta, records, *, force64=False, duplicate=False, recalc=True):
    path = folder / (name + ".dzs")
    m = copy.deepcopy(meta)
    if recalc:
        m["entries"] = {
            k: {"size": len(v), "sha256": sha256(v).hexdigest()}
            for k, v in records.items()
        }
    with zipfile.ZipFile(path, "x", allowZip64=True) as z:
        z.writestr(MANIFEST, encode(m))
        for key, data in records.items():
            it = zipfile.ZipInfo(key)
            it.compress_type = zipfile.ZIP_DEFLATED
            with z.open(it, "w", force_zip64=force64) as target:
                target.write(data)
        if duplicate:
            with warnings.catch_warnings():
                warnings.simplefilter("ignore", UserWarning)
                z.writestr(SLIDE, records[SLIDE])
    return path


def run(app, *args, error=None):
    result = subprocess.run([app, *args, "--json"], capture_output=True, timeout=90)
    if error:
        assert result.returncode != 0 and not result.stdout, (args, result)
        issue = json.loads(result.stderr)
        assert issue["code"] == error, (args, issue, error)
        return
    assert result.returncode == 0, (args, result.stderr)
    return json.loads(result.stdout)


def exercise(app, folder):
    assert encode(VECTOR).hex() == VECTOR_HEX
    samples = sorted(SAMPLES.glob("*.dzs*"))
    assert len(samples) >= 7
    for file in samples:
        m, records = read_sample(file)
        assert records[COVER][:4] == b"RIFF" and records[COVER][8:12] == b"WEBP"
        assert run(app, "validate", file, "--full")["kind"] == m["kind"]

    meta, records = read_sample(SAMPLES / "minimal.dzs")
    index = decode(records[DOCUMENT])
    index["x-interop"] = VECTOR
    index["slides"][0]["x-lab"] = {"key": 42}
    index["entryPoint"]["x-focus"] = "A"
    other = {**records, DOCUMENT: encode(index), EXTENSION: b"\x00\x01\xffraw"}
    optional = {**meta, "optionalFeatures": ["lab"], "x-interop": VECTOR, "formatVersion": "1.1"}
    source = fixture(folder, "python-zip64", optional, other, force64=True)
    assert run(app, "validate", source, "--full")["scope"] == "full"
    tree = folder / "tree"
    run(app, "unpack", source, tree)
    assert not (tree / "previews").exists()
    for name in ("unchanged", "edited"):
        if name == "edited":
            page = tree / SLIDE.replace(".msgpack", ".json")
            value = json.loads(page.read_text(encoding="utf-8"))
            value["title"] = "Independent Python edit"
            page.write_text(json.dumps(value), encoding="utf-8")
        target = folder / (name + ".dzs")
        run(app, "pack", tree, target, "--no-previews")
        after, blobs = read_sample(target)
        assert after["documentId"] == meta["documentId"]
        assert after["formatVersion"] == optional["formatVersion"]
        assert after["optionalFeatures"] == ["lab"] and after["x-interop"] == VECTOR
        for key, data in other.items():
            if key.startswith("previews/"):
                continue
            if key == SLIDE and name == "edited":
                assert decode(blobs[key])["title"] == "Independent Python edit"
            else:
                assert blobs[key] == data, key

    for name, overrides, code in [
        ("future", {"formatVersion": "2.0"}, "UNSUPPORTED_VERSION"),
        ("unknown-model", {"documentVersion": "3.0.0"}, "UNSUPPORTED_VERSION"),
        ("unknown-required", {"requiredFeatures": ["advanced"]}, "UNSUPPORTED_FEATURE"),
    ]:
        bad = fixture(folder, name, {**meta, **overrides}, records)
        info = run(app, "inspect", bad)
        assert info["scope"] == "manifest" and info["hasCover"] and info["readOnly"]
        assert info["reason"] == code
        run(app, "validate", bad, error=code)

    for name, changes, opts, code in [
        ("duplicate", {}, {"duplicate": True}, "INVALID_CONTAINER"),
        ("bad-slide", {SLIDE: b"x"}, {"recalc": False}, "BAD_DIGEST"),
        ("unsafe", {"../outside": b"invalid"}, {}, "UNSAFE_PATH"),
        ("duplicate-key", {SLIDE: bytes.fromhex("82a16101a16102")}, {}, "INVALID_CONTAINER"),
        ("trailing", {SLIDE: records[SLIDE] + b"\xc0"}, {}, "INVALID_CONTAINER"),
        ("huge-count", {SLIDE: bytes.fromhex("dfffffffff")}, {}, "LIMIT_EXCEEDED"),
    ]:
        path = fixture(folder, name, meta, {**records, **changes}, **opts)
        run(app, "validate", path, "--full", error=code)
    bad = fixture(folder, "stale-cover", meta, {**records, COVER: b"bad"}, recalc=False)
    assert not run(app, "inspect", bad)["hasCover"]
    assert run(app, "validate", bad)["ok"]
    print("Verified", len(samples), "samples, Python ZIP64, optional extensions and damaged packages")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("app", type=Path)
    parser.add_argument("--fixtures", type=Path)
    args = parser.parse_args()
    if args.fixtures:
        args.fixtures.mkdir()
        exercise(args.app.resolve(), args.fixtures)
    else:
        with tempfile.TemporaryDirectory() as td:
            exercise(args.app.resolve(), Path(td))
