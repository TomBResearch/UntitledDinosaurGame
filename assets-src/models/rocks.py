"""The rocks players mine, one for each rock tier, and their mined-out looks (docs/design/art.md,
rocks.png).

Run by tools/build-models.py in headless Blender; writes client/assets/models/rocks.glb with a mesh
for every Excavating node in data/nodes/excavating.json, named by its id (rock, flint_rock), and
<id>__depleted, the same rock mined down with loose chips round it. The server decides when a rock
is mined out; the client only shows it.

Each is about waist high and stays within about 0.9 m of its middle, so a player mining from 1.2 m
stands clear of it.
"""

import json
import math
import random
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))
sys.path.insert(0, str(Path(__file__).resolve().parent / "valley"))

import props  # noqa: E402
import udg_blender as udg  # noqa: E402
from props import V, blob, column, pebbles, shard, speckle  # noqa: E402
from udg_blender import MeshBuilder  # noqa: E402

SCRIPT = Path(__file__).resolve()
INPUTS = ["data/nodes/excavating.json", props.INPUT]
NODES = json.loads((udg.REPO / "data" / "nodes" / "excavating.json").read_text())["nodes"]


def shaded(lit: str, dark: str, centre, cut: float = 0.15):
    """Faces high on the rock take lit, low ones dark."""
    cz = V(centre).z + cut
    return lambda p: lit if p.z >= cz else dark


# --- Rock: plain grey stone in a few lumps -------------------------------------------------

def rock(mb: MeshBuilder, low: bool) -> None:
    s = 0.55 if low else 1.0
    lumps = [((0.0, 0.0, 0.35 * s), (0.75, 0.62, 0.62 * s)), ((0.45, -0.35, 0.22 * s), (0.42, 0.38, 0.4 * s)),
             ((-0.45, 0.3, 0.2 * s), (0.42, 0.4, 0.36 * s))]
    for i, (c, r) in enumerate(lumps):
        blob(mb, c, r, shaded("rock_grey", "rock_grey_dark", c), 200 + i, segs=7, rings=4, jitter=0.12, bottom=-0.5)
    if low:
        pebbles(mb, (0, 0, 0), 5, 1.0, 0.11, "rock_grey", random.Random(205), min_r=0.6)


# --- Flint: a chalk mound with dark flint nodules sticking out ------------------------------

def flint_rock(mb: MeshBuilder, low: bool) -> None:
    s = 0.6 if low else 1.0
    c = (0.0, 0.0, 0.3 * s)
    blob(mb, c, (0.8, 0.7, 0.6 * s), shaded("chalk", "chalk_dark", c), 210, segs=8, rings=4, jitter=0.12, bottom=-0.5)
    blob(mb, (0.4, 0.35, 0.2 * s), (0.45, 0.4, 0.38 * s), shaded("chalk", "chalk_dark", (0.4, 0.35, 0.2 * s)), 211,
         segs=6, rings=3, bottom=-0.5)
    rnd = random.Random(212)
    if low:
        # The nodules are gone, leaving dark hollows.
        for (x, y, z) in ((0.2, -0.3, 0.42), (-0.35, 0.1, 0.36)):
            blob(mb, (x, y, z), (0.17, 0.15, 0.05), "chalk_dark", rnd.randrange(1 << 30), segs=5, rings=2)
        pebbles(mb, (0, 0, 0), 4, 0.95, 0.1, "chalk", rnd, min_r=0.6)
        pebbles(mb, (0, 0, 0), 2, 0.95, 0.08, "flint_nodule", rnd, min_r=0.6)
        return
    for (x, y, z, r) in ((0.15, -0.25, 0.85, 0.34), (-0.45, 0.05, 0.6, 0.26), (0.55, 0.2, 0.62, 0.24),
                         (-0.1, 0.5, 0.55, 0.2), (0.3, 0.55, 0.3, 0.16)):
        blob(mb, (x, y, z), (r, r * 0.8, r * 0.75), shaded("obsidian_edge", "flint_nodule", (x, y, z), 0.0),
             rnd.randrange(1 << 30), segs=5, rings=3, jitter=0.2)


# --- Granite: a speckled boulder of pink, grey and dark grains ------------------------------

def granite_rock(mb: MeshBuilder, low: bool) -> None:
    s = 0.55 if low else 1.0
    grains = ["granite_rock", "granite_rock_grey", "granite_rock_grey", "granite_dark"]
    blob(mb, (0.0, 0.0, 0.42 * s), (0.82, 0.68, 0.72 * s), speckle(grains, 220), 221, segs=12, rings=6,
         jitter=0.1, bottom=-0.55)
    blob(mb, (0.55, -0.3, 0.28 * s), (0.42, 0.4, 0.45 * s), speckle(grains, 222), 223, segs=9, rings=5,
         jitter=0.12, bottom=-0.55)
    if low:
        pebbles(mb, (0, 0, 0), 5, 1.0, 0.1, speckle(grains, 224), random.Random(225), min_r=0.6)


# --- Basalt: tight hexagonal columns of dark stone ------------------------------------------

def basalt_rock(mb: MeshBuilder, low: bool) -> None:
    cols = [(0.0, 0.0, 1.35), (0.42, 0.18, 1.0), (-0.38, 0.22, 0.95), (0.05, -0.42, 0.8),
            (0.2, 0.5, 0.65), (-0.45, -0.3, 0.55), (0.55, -0.32, 0.45)]
    rnd = random.Random(230)
    for i, (x, y, h) in enumerate(cols):
        hh = h * (0.4 if low else 1.0) if i < 4 else h * (0.6 if low else 1.0)
        column(mb, (x, y, -0.1), 0.21 + rnd.uniform(-0.02, 0.03), hh + 0.1, 6,
               lambda i2, k: "basalt_rock" if k % 2 else "obsidian_edge", "basalt_top", phase=rnd.uniform(0, 1.0))
    if low:
        for i in range(3):
            a = rnd.uniform(0, 2 * math.pi)
            d = rnd.uniform(0.7, 1.0)
            # A broken column lying on its side.
            blob(mb, (math.cos(a) * d, math.sin(a) * d, 0.1), (0.2, 0.12, 0.1), "basalt_rock", rnd.randrange(1 << 30),
                 segs=6, rings=2, jitter=0.05)


# --- Obsidian: sharp black shards with a purple glassy shine --------------------------------

def obsidian_rock(mb: MeshBuilder, low: bool) -> None:
    rnd = random.Random(240)

    def cells(k: int) -> str:
        return ("obsidian_shine", "obsidian_rock", "obsidian_edge", "obsidian_rock")[k % 4]

    shards = [((-0.25, 0.0, -0.05), 0.7, 1.3, (0.4, 0.05)), ((0.4, -0.2, -0.05), 0.6, 0.95, (0.35, -0.1)),
              ((-0.15, 0.5, -0.05), 0.5, 0.7, (-0.2, 0.25)), ((0.35, 0.45, -0.05), 0.4, 0.55, (0.15, 0.2)),
              ((-0.6, -0.35, -0.05), 0.4, 0.5, (-0.25, -0.15))]
    for (c, r, h, lean) in shards:
        hh = h * (0.32 if low else 1.0)
        shard(mb, c, r, hh, 5, (lean[0] * (0.5 if low else 1.0), lean[1]), cells, rnd)
    blob(mb, (0.0, 0.1, 0.0), (0.85, 0.7, 0.25), "obsidian_rock", 241, segs=7, rings=2, jitter=0.15, bottom=0.0)
    if low:
        pebbles(mb, (0, 0, 0), 5, 1.0, 0.09, "obsidian_edge", rnd, min_r=0.6)


ROCKS = {
    "rock": rock,
    "flint_rock": flint_rock,
    "granite_rock": granite_rock,
    "basalt_rock": basalt_rock,
    "obsidian_rock": obsidian_rock,
}


def main() -> None:
    out = Path(udg.arg_value("--out", str(udg.REPO / "client" / "assets" / "models" / "rocks.glb")))
    preview = udg.arg_value("--preview")
    udg.reset_scene()
    pal = udg.Palette()
    mat = udg.palette_material(udg.REPO / "client" / "assets" / "models" / "palette.png" if preview else None)
    counts: dict[str, int] = {}
    for node in NODES:
        if node["id"] not in ROCKS:
            raise SystemExit(f"rocks.py: no model for {node['id']} (data/nodes/excavating.json)")
        for name, low in ((node["id"], False), (node["id"] + "__depleted", True)):
            mb = MeshBuilder(name, pal)
            ROCKS[node["id"]](mb, low)
            props.build_static(mb, mat, counts)
    props.report(counts)
    if preview:
        names = [n["id"] for n in NODES]
        props.render_row(Path(preview), "rocks.png", 2.6, 13.0, height=0.5, only=names, pitch=22.0)
        props.render_row(Path(preview), "rocks-depleted.png", 2.6, 13.0, height=0.3,
                         only=[n + "__depleted" for n in names], pitch=22.0)
    udg.export_glb(out, SCRIPT, INPUTS)


main()
