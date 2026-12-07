#!/usr/bin/env python3
"""Builds every model and the shared palette (docs/architecture/content-pipeline.md#models).

    tools/build-models.py                  # the palette and every model
    tools/build-models.py caveman          # the palette and just these models
    tools/build-models.py --check          # is everything committed up to date? (writes nothing)
    tools/build-models.py --check --quiet  # the same without each mesh's triangle count (the fast check)
    tools/build-models.py --preview DIR    # also render preview PNGs of each model into DIR

The palette (assets-src/models/palette.json) is drawn into client/assets/models/palette.png with
nothing but the Python standard library. Each model is a script, assets-src/models/<id>.py, run by
headless Blender 5.3 from a factory-fresh start; it writes client/assets/models/<id>.glb with a
hash of everything it was built from in the file.

--check fails if the palette image differs from palette.json, a model has no .glb (or a .glb no
script), or a .glb's recorded hash doesn't match its sources now. That needs no Blender, so CI runs
it. Where Blender is installed it also rebuilds every model into a temporary folder and compares the
bytes, which proves the .glb really is what its script makes.

Env: BLENDER (path to Blender 5.3; defaults to the Mac app).
"""

import hashlib
import json
import os
import shutil
import struct
import subprocess
import sys
import tempfile
import zlib
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
SRC = REPO / "assets-src" / "models"
OUT = REPO / "client" / "assets" / "models"
PALETTE_JSON = SRC / "palette.json"
PALETTE_PNG = OUT / "palette.png"
APPEARANCE = REPO / "data" / "appearance.json"
BLENDER = os.environ.get("BLENDER", "/Applications/Blender.app/Contents/MacOS/Blender")
BLENDER_VERSION = "5.3"
QUIET = "--quiet" in sys.argv


# --- The palette ------------------------------------------------------------------------------

def _hex(c: str) -> tuple[int, int, int]:
    c = c.lstrip("#")
    return (int(c[0:2], 16), int(c[2:4], 16), int(c[4:6], 16))


def tint_preview(tint: dict, skin: tuple, hair: tuple) -> tuple[int, int, int]:
    """A tint square's colour for a skin tone and hair colour: the same sums as the caveman's
    shader (in sRGB here; it's only a preview)."""
    out = []
    for s, h in zip(skin, hair):
        v = (s + (h - s) * tint["hair"]) * tint["scale"]
        v = v + (255.0 - v) * tint["lighten"]
        out.append(max(0, min(255, round(v))))
    return (out[0], out[1], out[2])


def palette_png() -> bytes:
    pal = json.loads(PALETTE_JSON.read_text())
    n, px = pal["cells"], pal["cell_px"]
    size = n * px
    grid = [[(255, 0, 255)] * n for _ in range(n)]  # unused squares are loud magenta
    seen: dict[tuple[int, int], str] = {}
    ids: set[str] = set()

    def put(at: list, colour: tuple, cid: str) -> None:
        if cid in ids:
            raise SystemExit(f"palette.json: {cid} is used twice")
        ids.add(cid)
        x, y = at
        if not (0 <= x < n and 0 <= y < n):
            raise SystemExit(f"palette.json: {cid} is outside the {n}x{n} grid")
        if (x, y) in seen:
            raise SystemExit(f"palette.json: {cid} and {seen[(x, y)]} share square {x},{y}")
        seen[(x, y)] = cid
        grid[y][x] = colour

    look = json.loads(APPEARANCE.read_text())
    default = look["default"]
    skin = next(_hex(t["colour"]) for t in look["skin_tones"] if t["id"] == default["skinTone"])
    hair = next(_hex(t["colour"]) for t in look["hair_colours"] if t["id"] == default["hairColour"])
    for c in pal["colours"]:
        put(c["at"], _hex(c["colour"]), c["id"])
    for t in pal["tints"]:
        if t["at"][1] != n - 1:
            raise SystemExit(f"palette.json: tint {t['id']} must be in the last row")
        put(t["at"], tint_preview(t, skin, hair), t["id"])
    rows = bytearray()
    for y in range(size):
        rows.append(0)  # no filter
        for x in range(size):
            rows.extend(grid[y // px][x // px])
    return _png(size, size, bytes(rows))


def _png(w: int, h: int, raw: bytes) -> bytes:
    def chunk(kind: bytes, data: bytes) -> bytes:
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF)

    ihdr = struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)  # 8-bit RGB
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", zlib.compress(raw, 9)) + chunk(b"IEND", b"")


# --- Models -----------------------------------------------------------------------------------

def model_ids() -> list[str]:
    return sorted(p.stem for p in SRC.glob("*.py"))


def glb_extras(path: Path) -> dict:
    """The scene extras of a .glb (its source hash and files)."""
    data = path.read_bytes()
    magic, _version, _length = struct.unpack_from("<III", data, 0)
    if magic != 0x46546C67:
        raise ValueError(f"{path} is not a .glb")
    clen, ctype = struct.unpack_from("<II", data, 12)
    if ctype != 0x4E4F534A:
        raise ValueError(f"{path} has no JSON chunk")
    doc = json.loads(data[20:20 + clen])
    scenes = doc.get("scenes") or [{}]
    return scenes[doc.get("scene", 0)].get("extras", {})


def source_hash(files: list[str]) -> str:
    """The same sum as assets-src/models/lib/udg_blender.py's source_hash."""
    h = hashlib.sha256()
    for p in files:
        h.update(p.encode() + b"\0")
        h.update((REPO / p).read_bytes())
        h.update(b"\0")
    return h.hexdigest()


def blender_ok() -> bool:
    if not (os.path.isfile(BLENDER) and os.access(BLENDER, os.X_OK)):
        return False
    out = subprocess.run([BLENDER, "--version"], capture_output=True, text=True).stdout
    if f"Blender {BLENDER_VERSION}" not in out:
        print(f"Blender at {BLENDER} isn't {BLENDER_VERSION} ({out.splitlines()[:1]}); models are pinned to it.")
        return False
    return True


def run_blender(model: str, out: Path, preview: str = "") -> None:
    cmd = [BLENDER, "--factory-startup", "-b", "--python-exit-code", "1",
           "--python", str(SRC / f"{model}.py"), "--", "--out", str(out)]
    if preview:
        cmd += ["--preview", preview]
    res = subprocess.run(cmd, capture_output=True, text=True)
    log = res.stdout + res.stderr
    bad = [ln for ln in log.splitlines() if "Traceback" in ln or "Error" in ln]
    if res.returncode != 0 or bad or not out.exists():
        print(log)
        raise SystemExit(f"Building {model} failed (above).")
    for ln in log.splitlines() if not QUIET else []:
        if ln.startswith("udg:"):
            print(f"  {ln[4:].strip()}")


def build(models: list[str], preview: str) -> None:
    OUT.mkdir(parents=True, exist_ok=True)
    PALETTE_PNG.write_bytes(palette_png())
    print(f"Wrote {PALETTE_PNG.relative_to(REPO)}")
    if not blender_ok():
        raise SystemExit(f"Blender {BLENDER_VERSION} not found at {BLENDER} (set BLENDER=...).")
    for m in models:
        out = OUT / f"{m}.glb"
        run_blender(m, out, preview)
        print(f"Wrote {out.relative_to(REPO)} ({out.stat().st_size // 1024} KB)")


def check() -> int:
    bad = 0
    want = palette_png()
    if not PALETTE_PNG.exists() or PALETTE_PNG.read_bytes() != want:
        print(f"{PALETTE_PNG.relative_to(REPO)} doesn't match palette.json"); bad = 1
    scripts = set(model_ids())
    glbs = {p.stem for p in OUT.glob("*.glb")}
    for m in sorted(scripts - glbs):
        print(f"{m}: no client/assets/models/{m}.glb"); bad = 1
    for m in sorted(glbs - scripts):
        print(f"{m}.glb: no script at assets-src/models/{m}.py"); bad = 1
    for m in sorted(scripts & glbs):
        extras = glb_extras(OUT / f"{m}.glb")
        files = extras.get("udg_source_files") or []
        if not files or any(not (REPO / f).exists() for f in files):
            print(f"{m}.glb: its recorded sources are missing"); bad = 1; continue
        if source_hash(files) != extras.get("udg_source_hash"):
            print(f"{m}.glb: built from different sources than are here now ({', '.join(files)})"); bad = 1
    if bad:
        print("Stale models. Run: tools/build-models.py, then commit the scripts and client/assets/models/ together.", file=sys.stderr)
        return 1
    if not blender_ok():
        print(f"(Blender {BLENDER_VERSION} not installed here: checked the source hashes only, without rebuilding the models.)")
        return 0
    with tempfile.TemporaryDirectory() as tmp:
        for m in sorted(scripts):
            out = Path(tmp) / f"{m}.glb"
            run_blender(m, out)
            if out.read_bytes() != (OUT / f"{m}.glb").read_bytes():
                print(f"{m}.glb: rebuilding it gives different bytes")
                bad = 1
    if bad:
        print("A rebuilt model differs from the committed one. Run: tools/build-models.py and commit.", file=sys.stderr)
        return 1
    print(f"Palette and {len(scripts)} model(s) up to date (rebuilt and compared).")
    return 0


def main() -> int:
    args = [a for a in sys.argv[1:] if a != "--quiet"]
    if "--check" in args:
        return check()
    preview = ""
    if "--preview" in args:
        i = args.index("--preview")
        preview = str(Path(args[i + 1]).resolve())
        del args[i:i + 2]
    models = args or model_ids()
    unknown = [m for m in models if m not in model_ids()]
    if unknown:
        raise SystemExit(f"No model script for: {', '.join(unknown)} (have: {', '.join(model_ids())})")
    build(models, preview)
    return 0


if __name__ == "__main__":
    sys.exit(main())
