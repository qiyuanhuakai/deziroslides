"""Create a deterministic presentation with many high-resolution test patterns."""

import base64
import hashlib
import json
from pathlib import Path
import struct
import sys
import zlib


def chunk(tag, payload):
    return (struct.pack(">I", len(payload)) + tag + payload
            + struct.pack(">I", zlib.crc32(tag + payload)))


def pattern(i, w, h):
    header = struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)
    rows = [b"\0" + b"".join(bytes(((i * 13 + x * 7) % 256,
                              (64 + i * 5 + y * 10) % 256, 182 - (x + y + i) % 128))
                              * 48 for x in range(w // 48)) for y in range(h // 48)]
    data = zlib.compress(b"".join(row * 48 for row in rows), 2)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header) +
            chunk(b"IDAT", data) + chunk(b"IEND", b""))


def fixture():
    assets, slides, scenes, ids = [], [], [], []
    w, h = 3072, 1728
    for n in range(12):
        png = pattern(n, w, h)
        sha = hashlib.sha256(png).hexdigest()
        assets.append(dict(id="a_" + sha, mediaType="image/png", width=w, height=h,
                           filename=f"test-{n}.png", alt="Color tiles", digest=sha,
                           data=base64.b64encode(png).decode("ascii")))
    for i in range(36):
        page, scene = f"p{i + 1}", f"s{i + 1}"
        title = f"Image {i + 1:02}"
        ids.append(page)
        slides.append(dict(id=page, sceneId=scene, title=title, background="#f5f7fb"))
        pieces = [dict(id="title", type="text", x=70, y=54, w=1120, h=76,
                       content=title, style=dict(fontSize=44, fontWeight=650))]
        for j in range(2):
            asset = assets[(i + 5*j) % len(assets)]
            pieces.append(dict(id=f"panel{j}", type="image", x=70 + 573*j, y=165,
                               w=550, h=310, assetId=asset["id"], fit="contain"))
        for j in range(6):
            pieces.append(dict(id=f"label{j}", type="text",
                               x=70 + 573*(j % 2), y=510 + j//2 * 43,
                               w=550, h=38, content=f"Sample {i + 1} · 色块 {j + 1}",
                               style=dict(fontSize=22, color="#213754")))
        motion = dict(id="move", version=1, durationMs=680, kind="keyframes",
                      property="y", targets=["title"], at=0,
                      keys=[dict(t=0, value=54, ease="smooth"), dict(t=1, value=80)])
        scenes.append(dict(id=scene, base=dict(elements=pieces),
                           steps=[dict(id="click", autoMotion=True, ops=[], motion=[motion])]))
    return dict(schemaVersion="2.0.0",
                meta=dict(title="Memory and rendering", viewport=dict(width=1280, height=720), fps=60),
                sections=[dict(id="test", title="Images", slideIds=ids)],
                slides=slides, scenes=scenes, assets=assets)


if __name__ == "__main__":
    with Path(sys.argv[1]).open("x", encoding="utf8") as out:
        json.dump(fixture(), out, ensure_ascii=False)
