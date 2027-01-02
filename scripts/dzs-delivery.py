"""Exercise the installed CLI, then independently read the generated files."""
import argparse
import json
import math
import os
from pathlib import Path
import struct
import subprocess
import tempfile
import xml.etree.ElementTree as ET
import zipfile


def cli(*args):
    raw = subprocess.check_output([binary, *args, "--json"], cwd=root, timeout=90)
    return json.loads(raw)


def export(path, *args):
    return cli("export", "talk.dzs", path, "--renderer", "mygo", *args)


def inspect_slide(archive, index):
    root = ET.fromstring(archive.read(f"ppt/slides/slide{index}.xml"))
    shapes = root.findall(".//{*}cNvPr")
    ids = [shape.attrib["id"] for shape in shapes]
    assert ids and len(ids) == len(set(ids))
    assert root.findall(".//{*}txBody/{*}p/{*}r/{*}t"), "missing editable text"
    return root


def media_info(path):
    raw = subprocess.check_output([
        "ffprobe", "-v", "error", "-show_entries",
        "stream=codec_name,width,height,nb_frames", "-of", "json", path,
    ], timeout=20)
    video, = json.loads(raw)["streams"]
    assert video["codec_name"] == "h264"
    return video


def check_office():
    path = root / "steps.pptx"
    opts = ["--pptx-mode", "motion"]
    preview = export(path, *opts, "--preflight", "--detailed")
    assert not path.exists() and not preview["pptx"]["estimated"]
    actual = export(path, *opts)
    assert preview["pages"] == actual["pages"] == 4
    with zipfile.ZipFile(path) as archive:
        assert archive.testzip() is None
        previous = set()
        for i, page in enumerate(actual["pptx"]["pages"], start=1):
            slide = inspect_slide(archive, i)
            names = [n.get("name", "") for n in slide.findall(".//{*}cNvPr")]
            keys = [name for name in names if name.startswith("!!")]
            assert len(keys) == len(set(keys))
            assert page["nativeText"] > 0 and not page["wholePage"]
            if i > 1:
                assert previous.intersection(keys) and page["matched"] > 0
                assert slide.find(".//{*}morph") is not None
            previous = set(keys)


def check_comparison():
    cli("new", "matrix.dzs", "--example", "matrix", "--language", "en")
    views = ["pane" + letter for letter in "ABCDE"]
    for mode, order in (("layout", [views]), ("sequential", [[v] for v in views])):
        path = root / (mode + ".pptx")
        args = ("export", "matrix.dzs", path, "--renderer", "mygo",
                "--pptx-mode", "editable", "--pptx-views", mode)
        preview = cli(*args, "--preflight")
        assert not path.exists() and preview["pptx"]["estimated"]
        actual = cli(*args)
        assert preview["pages"] == actual["pages"] == len(order)
        with zipfile.ZipFile(path) as archive:
            assert archive.testzip() is None
            assert not any(p.startswith("ppt/notesSlides/") for p in archive.namelist())
            for i, expected in enumerate(order):
                page = actual["pptx"]["pages"][i]
                assert not page["wholePage"] and page["nativeText"] > 0
                for info in (page, preview["pptx"]["pages"][i]):
                    assert [v["id"] for v in info["panes"]] == expected
                slide = inspect_slide(archive, i + 1)
                shapes = {n.get("id") for n in slide.findall(".//{*}sp/{*}nvSpPr/{*}cNvPr")}
                bars = [o for o in page["objects"] if o.get("localKey", "").endswith("/bar")]
                assert [o["viewId"] for o in bars] == expected
                assert all(o["output"] == "shape" and str(o["shapeId"]) in shapes for o in bars)


def check_frames():
    folder = root / "frames"
    export(folder, "--sequence", "--transparent", "--fps", "60", *selection)
    info = json.loads((folder / "manifest.json").read_bytes())
    n = info["frames"]
    assert info["transparent"] and info["fps"] == 60
    assert n == math.ceil(info["durationMs"] * 60 / 1000)
    assert len(list(folder.glob("*.png"))) == n
    for i in range(1, n + 1):
        with (folder / f"frame-{i:06}.png").open("rb") as file:
            header = file.read(26)
            assert header[:8] == bytes.fromhex("89504e470d0a1a0a")
            assert struct.unpack(">II", header[16:24]) == (1280, 720)
            assert header[25] == 6, "expected an RGBA image"


def check_video():
    path = root / "clip.mp4"
    plan = export(path, *selection, "--preflight")
    assert not path.exists() and plan["encoderAvailable"]
    actual = export(path, *selection)
    t = actual["timeline"]
    assert t == plan["timeline"] and t["timing"] == "fixed"
    assert t["segments"][0]["holdMs"] == 100 and not t["narration"]
    info = media_info(path)
    assert (info["width"], info["height"]) == (1280, 720)
    assert int(info["nb_frames"]) == t["frames"] == math.ceil(t["durationMs"] * 30 / 1000)

    office = root / "animation.pptx"
    report = export(office, "--pptx-mode", "editable", "--states", "all",
                    "--pptx-video", "--pptx-clips", "1.1,1.3", "--pptx-play", "auto")
    pages = report["pptx"]["pages"]
    assert [p["embeddedVideos"] for p in pages] == [0, 1, 0, 1]
    with zipfile.ZipFile(office) as archive:
        clips = [file for file in archive.namelist() if file.endswith(".mp4")]
        assert len(clips) == 2
        for number in (2, 4):
            page = pages[number - 1]
            assert not page["wholePage"] and page["nativeSources"] > 0
            slide = inspect_slide(archive, number)
            assert slide.find(".//{*}video") is not None
            rels = ET.fromstring(archive.read(f"ppt/slides/_rels/slide{number}.xml.rels"))
            assert all(r.get("TargetMode") != "External" for r in rels)
        for name in clips:
            path = root / "embedded.mp4"
            path.write_bytes(archive.read(name))
            info = media_info(path)
            assert 0 < info["width"] < 1280 and 0 < info["height"] < 720
            assert int(info["nb_frames"]) > 1


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("binary", type=Path)
    parser.add_argument("--video", action="store_true")
    settings = parser.parse_args()
    binary = settings.binary.resolve(strict=True)
    selection = ["--resolution", "720p", "--from", "1.1", "--to", "1.1", "--hold-ms", "100"]
    with tempfile.TemporaryDirectory(prefix="dzs-交付 ") as folder:
        root = Path(folder)
        os.environ["DZS_PACKAGE_DIR"] = str(root / "test-packages")
        src = Path(__file__).resolve().parents[1] / "examples" / "extensions" / "academic"
        cli("package", "pack", src, "--out", "academic.dzsp")
        cli("package", "install", "academic.dzsp")
        cli("new", "talk.dzs", "--example", "flow", "--language", "en")
        check_office()
        check_comparison()
        check_frames()
        print("Verified editable objects, comparison layouts, sequential views, Morph pairs, PNG numbering and transparency")
        if settings.video:
            check_video()
            print("Verified actual H.264 frames and two isolated PowerPoint clips")
