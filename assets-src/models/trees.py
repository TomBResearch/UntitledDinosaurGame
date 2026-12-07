"""The trees players chop, one for each wood tier, and their stumps (docs/design/art.md, trees.png).

Run by tools/build-models.py in headless Blender; writes client/assets/models/trees.glb with a mesh
for every Lumberjacking node in data/nodes/lumberjacking.json, named by its id (fern_tree), and its
used-up look, <id>__depleted (a stump with chips). The client shows the one or the other as the
server says (ResourceNodeView); the server decides when a tree is chopped down.

Sizes follow the concept: a fern tree a head taller than the caveman, up to a redwood about five
times his height. Each trunk stays inside about 0.8 m of the middle at the ground, so a player
chopping from 1.2 m stands clear of it.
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
from mathutils import Vector  # noqa: E402
from props import V, blob, by_height, column, cone, frond, limb, pebbles  # noqa: E402
from udg_blender import MeshBuilder  # noqa: E402

SCRIPT = Path(__file__).resolve()
INPUTS = ["data/nodes/lumberjacking.json", props.INPUT]
NODES = json.loads((udg.REPO / "data" / "nodes" / "lumberjacking.json").read_text())["nodes"]


def roots(mb: MeshBuilder, r: float, count: int, length: float, height: float, cell: str, seed: int) -> None:
    """Buttress roots: low wedges flaring out from the trunk's foot."""
    rnd = random.Random(seed)
    for i in range(count):
        a = 2.0 * math.pi * (i + rnd.uniform(-0.2, 0.2)) / count
        d = Vector((math.cos(a), math.sin(a), 0.0))
        side = Vector((-d.y, d.x, 0.0))
        w = r * 0.38
        base = d * r * 0.6
        tip = d * (r + length * rnd.uniform(0.8, 1.15)) - Vector((0.0, 0.0, 0.05))
        top = d * r * 0.75 + Vector((0.0, 0.0, height * rnd.uniform(0.8, 1.2)))
        a1 = mb.vert(base + side * w - Vector((0, 0, 0.05)), {})
        a2 = mb.vert(base - side * w - Vector((0, 0, 0.05)), {})
        t = mb.vert(tip, {})
        h = mb.vert(top, {})
        centre = base * 0.5
        mb.face([a1, t, h], cell, centre - side)
        mb.face([a2, h, t], cell, centre + side)


def chips(mb: MeshBuilder, r: float, cell: str, seed: int) -> None:
    """Wood chips around a stump."""
    pebbles(mb, (0, 0, 0), 4, r + 0.5, 0.07, cell, random.Random(seed), min_r=r + 0.15)


def stump(mb: MeshBuilder, r: float, h: float, bark, cut: str, ring: str, n_roots: int, seed: int,
          sides: int = 8) -> None:
    """A chopped stump: a short trunk with a cut top showing its rings, roots and chips."""
    column(mb, (0, 0, -0.1), r, h + 0.1, sides, bark, None, taper=0.92)
    rnd = random.Random(seed)
    # The cut is a little slanted and shows a ring.
    top = []
    inner = []
    for k in range(sides):
        t = 2.0 * math.pi * k / sides
        z = h + 0.04 * math.cos(t)
        top.append(mb.vert(V((r * 0.92 * math.cos(t), r * 0.92 * math.sin(t), z)), {}))
        inner.append(mb.vert(V((r * 0.5 * math.cos(t), r * 0.5 * math.sin(t), z + 0.005)), {}))
    up = V((0, 0, 1))
    for k in range(sides):
        k2 = (k + 1) % sides
        mb.face_out([top[k], top[k2], inner[k2], inner[k]], cut, up)
    mb.face_out(inner, ring, up)
    roots(mb, r, n_roots, r * 0.7, h * 0.45, bark if isinstance(bark, str) else "bark_dark", seed + 1)
    chips(mb, r, cut, seed + 2)
    del rnd


# --- Fern tree: a tree fern, a scaly trunk with a crown of drooping fronds ------------------

def fern_tree(mb: MeshBuilder) -> None:
    h = 2.9
    rings = 6
    pts = [V((0.06 * math.sin(i * 0.9), 0.0, h * i / rings)) for i in range(rings + 1)]
    radii = [0.3 - 0.1 * i / rings for i in range(rings + 1)]
    limb(mb, pts, radii, 6, lambda i, k: "palm_trunk" if (i + k) % 2 == 0 else "palm_trunk_dark", cap_end=True)
    roots(mb, 0.3, 4, 0.3, 0.3, "palm_trunk_dark", 11)
    top = pts[-1]
    for i in range(9):
        yaw = 2.0 * math.pi * i / 9 + 0.2
        frond(mb, top + V((0, 0, 0.05)), yaw, 1.9 + 0.2 * (i % 3), 0.32, 0.55, 1.3, "frond", "frond_dark")
    cone(mb, top, 0.18, 0.45, 5, "frond")


def fern_stump(mb: MeshBuilder) -> None:
    stump(mb, 0.3, 0.5, lambda i, k: "palm_trunk" if k % 2 == 0 else "palm_trunk_dark", "wood_cut", "palm_trunk",
          4, 21, sides=6)


# --- Hardwood: a gnarled, leaning trunk and a broad green crown -----------------------------

def hardwood_tree(mb: MeshBuilder) -> None:
    trunk = [V((0, 0, -0.1)), V((0.1, 0.05, 1.0)), V((-0.15, 0.0, 2.0)), V((0.05, -0.1, 2.9)), V((0.2, 0, 3.4))]
    limb(mb, trunk, [0.5, 0.4, 0.34, 0.3, 0.24], 7, lambda i, k: "bark_brown" if k % 3 else "bark_dark")
    roots(mb, 0.45, 5, 0.45, 0.5, "bark_dark", 31)
    limb(mb, [V((-0.1, 0, 2.3)), V((-0.9, 0.2, 3.0)), V((-1.4, 0.3, 3.6))], [0.2, 0.15, 0.1], 5, "bark_brown")
    limb(mb, [V((0.0, -0.05, 2.7)), V((1.0, -0.3, 3.3)), V((1.5, -0.4, 3.8))], [0.18, 0.14, 0.09], 5, "bark_brown")
    crowns = [((0.1, 0.0, 4.4), (1.6, 1.5, 1.0)), ((-1.4, 0.4, 3.9), (1.1, 1.1, 0.8)),
              ((1.5, -0.4, 4.0), (1.1, 1.0, 0.8)), ((0.2, 1.1, 3.9), (1.0, 0.9, 0.75)),
              ((0.3, -1.2, 4.0), (1.0, 0.9, 0.7))]
    for i, (c, r) in enumerate(crowns):
        blob(mb, c, r, by_height("leaf_broad", "leaf_broad_dark", c, -0.2 * r[2]), 40 + i, segs=7, rings=4)


def hardwood_stump(mb: MeshBuilder) -> None:
    stump(mb, 0.5, 0.55, lambda i, k: "bark_brown" if k % 3 else "bark_dark", "wood_cut", "bark_brown", 5, 51, sides=7)


# --- Pine: a straight red trunk and stacked tiers of needles ---------------------------------

def pine_tree(mb: MeshBuilder) -> None:
    column(mb, (0, 0, -0.1), 0.32, 6.3, 7, lambda i, k: "bark_red" if k % 2 else "bark_dark", None, top_radius=0.07)
    roots(mb, 0.32, 5, 0.35, 0.35, "bark_dark", 61)
    tiers = [(2.1, 1.65, 1.8), (3.2, 1.35, 1.6), (4.25, 1.05, 1.45), (5.2, 0.75, 1.3)]
    rnd = random.Random(62)
    for i, (z, r, h) in enumerate(tiers):
        cone(mb, (0, 0, z), r, h, 8, lambda k: "pine_light" if k % 2 == 0 else "pine", "needle_dark",
             phase=i * 0.4, droop=0.25, rnd=rnd)


def pine_stump(mb: MeshBuilder) -> None:
    stump(mb, 0.32, 0.5, lambda i, k: "bark_red" if k % 2 else "bark_dark", "wood_cut_red", "wood_cut", 5, 71, sides=7)


# --- Hornbeam: a tall grey trunk forking into a light green crown ---------------------------

def hornbeam_tree(mb: MeshBuilder) -> None:
    grey = lambda i, k: "bark_grey" if k % 3 else "rock_grey_dark"  # noqa: E731
    limb(mb, [V((0, 0, -0.1)), V((0.05, 0, 1.4)), V((0, 0.05, 2.8))], [0.42, 0.32, 0.27], 7, grey, cap_end=False)
    roots(mb, 0.4, 5, 0.45, 0.45, "bark_grey", 81)
    for (dx, dy) in ((-1.2, 0.2), (1.1, 0.4), (0.1, -1.0), (0.2, 0.9)):
        limb(mb, [V((0, 0, 2.6)), V((dx * 0.5, dy * 0.5, 3.6)), V((dx, dy, 4.6))], [0.2, 0.14, 0.09], 5, grey)
    crowns = [((0.0, 0.0, 5.6), (1.6, 1.5, 0.9)), ((-1.5, 0.3, 4.9), (1.1, 1.1, 0.8)),
              ((1.5, 0.5, 5.0), (1.1, 1.0, 0.8)), ((0.2, -1.4, 4.9), (1.0, 1.0, 0.75)),
              ((0.3, 1.3, 4.8), (1.0, 0.9, 0.7)), ((-0.6, -0.2, 6.2), (0.9, 0.9, 0.6))]
    for i, (c, r) in enumerate(crowns):
        blob(mb, c, r, by_height("leaf_light", "leaf_broad", c, -0.25 * r[2]), 90 + i, segs=7, rings=4)


def hornbeam_stump(mb: MeshBuilder) -> None:
    stump(mb, 0.42, 0.5, lambda i, k: "bark_grey" if k % 3 else "rock_grey_dark", "wood_cut", "bark_grey", 5, 101, sides=7)


# --- Ginkgo: a twisting olive trunk with fan-shaped clusters of yellow-green leaves ----------

def ginkgo_tree(mb: MeshBuilder) -> None:
    olive = lambda i, k: "bark_olive" if k % 3 else "bark_dark"  # noqa: E731
    limb(mb, [V((0, 0, -0.1)), V((0.15, 0.1, 1.2)), V((-0.1, 0.0, 2.3)), V((0.1, -0.05, 3.2))],
         [0.42, 0.34, 0.28, 0.22], 7, olive, cap_end=False)
    roots(mb, 0.4, 4, 0.4, 0.4, "bark_olive", 111)
    branches = [(-1.4, 0.3, 4.3), (1.3, 0.5, 4.6), (0.2, -1.3, 4.4), (-0.3, 1.2, 5.0), (0.3, 0.0, 5.6)]
    for (x, y, z) in branches:
        limb(mb, [V((0.1, -0.05, 3.0)), V((x * 0.5, y * 0.5, (3.0 + z) / 2.0)), V((x, y, z))], [0.17, 0.12, 0.08], 5, olive)
    rnd = random.Random(112)
    for i, (x, y, z) in enumerate(branches):
        c = V((x * 1.08, y * 1.08, z + 0.35))
        r = (0.95 + rnd.uniform(-0.1, 0.15), 0.9, 0.42)
        blob(mb, c, r, by_height("ginkgo", "ginkgo_dark", c, -0.05), 120 + i, segs=7, rings=3, jitter=0.2)
        # Fans: little flat lobes sticking out round each cluster.
        for k in range(3):
            a = rnd.uniform(0, 2 * math.pi)
            p = c + V((math.cos(a) * r[0] * 0.9, math.sin(a) * r[1] * 0.9, 0.1))
            blob(mb, p, (0.45, 0.4, 0.16), by_height("ginkgo", "ginkgo_dark", p, -0.02), 140 + i * 3 + k,
                 segs=5, rings=2, jitter=0.15)


def ginkgo_stump(mb: MeshBuilder) -> None:
    stump(mb, 0.42, 0.5, lambda i, k: "bark_olive" if k % 3 else "bark_dark", "wood_cut", "bark_olive", 4, 151, sides=7)


# --- Redwood: a huge ribbed red trunk, flared at the foot, with pads of needles up top -------

def redwood_tree(mb: MeshBuilder) -> None:
    rings = 7
    h = 8.6
    pts = [V((0, 0, -0.1 + h * (i / rings) ** 1.0)) for i in range(rings + 1)]
    radii = [0.78 * (1.0 - 0.75 * (i / rings)) for i in range(rings + 1)]
    radii[0] = 0.82
    limb(mb, pts, radii, 10, lambda i, k: "bark_red" if k % 2 else "bark_dark", cap_end=True)
    roots(mb, 0.75, 7, 0.45, 0.9, "bark_red", 161)
    pads = [((0.0, 0.0, 8.9), (1.5, 1.4, 0.6)), ((-1.2, 0.3, 7.9), (1.4, 1.2, 0.5)),
            ((1.2, -0.2, 7.4), (1.5, 1.2, 0.5)), ((0.2, 1.2, 6.6), (1.3, 1.1, 0.45)),
            ((-0.4, -1.3, 6.1), (1.3, 1.0, 0.45)), ((1.1, 0.6, 5.5), (1.1, 1.0, 0.4))]
    for i, (c, r) in enumerate(pads):
        cv = V(c)
        limb(mb, [V((0, 0, cv.z - 0.3)), V((cv.x * 0.8, cv.y * 0.8, cv.z - 0.15))], [0.14, 0.09], 5, "bark_red")
        blob(mb, cv, r, by_height("leaf_broad", "leaf_broad_dark", cv, -0.1), 170 + i, segs=7, rings=3, jitter=0.18)


def redwood_stump(mb: MeshBuilder) -> None:
    stump(mb, 0.8, 0.7, lambda i, k: "bark_red" if k % 2 else "bark_dark", "wood_cut_red", "bark_red", 7, 181, sides=10)


TREES = {
    "fern_tree": (fern_tree, fern_stump),
    "hardwood_tree": (hardwood_tree, hardwood_stump),
    "pine_tree": (pine_tree, pine_stump),
    "hornbeam_tree": (hornbeam_tree, hornbeam_stump),
    "ginkgo_tree": (ginkgo_tree, ginkgo_stump),
    "redwood_tree": (redwood_tree, redwood_stump),
}


def main() -> None:
    out = Path(udg.arg_value("--out", str(udg.REPO / "client" / "assets" / "models" / "trees.glb")))
    preview = udg.arg_value("--preview")
    udg.reset_scene()
    pal = udg.Palette()
    mat = udg.palette_material(udg.REPO / "client" / "assets" / "models" / "palette.png" if preview else None)
    counts: dict[str, int] = {}
    for node in NODES:
        if node["id"] not in TREES:
            raise SystemExit(f"trees.py: no model for {node['id']} (data/nodes/lumberjacking.json)")
        full, cut = TREES[node["id"]]
        for name, fn in ((node["id"], full), (node["id"] + "__depleted", cut)):
            mb = MeshBuilder(name, pal)
            fn(mb)
            props.build_static(mb, mat, counts)
    props.report(counts)
    if preview:
        names = [n["id"] for n in NODES]
        props.render_row(Path(preview), "trees.png", 4.5, 29.0, height=4.0, only=names)
        props.render_row(Path(preview), "trees-stumps.png", 3.0, 18.5, height=0.3,
                         only=[n + "__depleted" for n in names], pitch=30.0)
    udg.export_glb(out, SCRIPT, INPUTS)


main()
