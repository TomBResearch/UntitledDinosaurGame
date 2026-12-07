"""The four stations: the camp fire, knapping stone, brewing pot and workbench (docs/design/art.md,
stations.png).

Run by tools/build-models.py in headless Blender; writes client/assets/models/stations.glb with a
mesh for each station in data/stations.json, named by its id, plus camp_fire__flame (the flames,
drawn glowing by the client). The station scenes in client/regions/markers/ show them. Each sits on
the ground at its origin and stays within about 0.8 m of it, so a player using it from 1.2 m stands
clear.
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
from props import V, blob, by_height, column, cone, disc, double_sided, limb, pebbles, ring_of, shard, torus  # noqa: E402
from udg_blender import MeshBuilder  # noqa: E402

SCRIPT = Path(__file__).resolve()
INPUTS = ["data/stations.json", props.INPUT]
STATIONS = json.loads((udg.REPO / "data" / "stations.json").read_text())["stations"]


def log(mb: MeshBuilder, a, b, r: float, cell: str = "wood", end: str = "wood_cut") -> None:
    """A log from a to b with cut ends."""
    a, b = V(a), V(b)
    rings = udg.tube(mb, [udg.Section(a, r, r, {}), udg.Section(b, r * 0.92, r * 0.92, {})], 6,
                     lambda i, k: cell if k % 2 else "bark_dark", cap_start=False, cap_end=False, ref=(0, 0, 1))
    mb.face_out(list(rings[0]), end, a - b)
    mb.face_out(list(rings[-1]), end, b - a)


def camp_fire(mb: MeshBuilder) -> None:
    rnd = random.Random(400)
    ring_of(mb, (0, 0, 0), 9, 0.62, 0.2, by_height("rock_grey", "rock_grey_dark", (0, 0, 0.1)), rnd, height=0.75)
    for k in range(4):
        a = 2.0 * math.pi * k / 4 + 0.4
        d = V((math.cos(a), math.sin(a), 0.0))
        log(mb, d * 0.5 + V((0, 0, 0.05)), d * -0.05 + V((0, 0, 0.32)), 0.07)
    disc(mb, (0, 0, 0.03), 0.42, 7, "ember", rnd, wobble=0.1)
    pebbles(mb, (0, 0, 0.04), 5, 0.3, 0.05, "ember", rnd)
    # A spit on two forked posts across the fire.
    for s in (-1.0, 1.0):
        limb(mb, [V((s * 0.78, 0.0, -0.05)), V((s * 0.8, 0.0, 0.85))], [0.045, 0.04], 5, "wood")
        limb(mb, [V((s * 0.8, 0.0, 0.7)), V((s * 0.9, 0.0, 0.95))], [0.03, 0.02], 4, "wood")
        limb(mb, [V((s * 0.8, 0.0, 0.7)), V((s * 0.7, 0.0, 0.95))], [0.03, 0.02], 4, "wood")
    limb(mb, [V((-0.92, 0, 0.88)), V((0.92, 0, 0.88))], [0.025, 0.025], 4, "wood")


def camp_fire_flame(mb: MeshBuilder) -> None:
    rnd = random.Random(410)
    cone(mb, (0, 0, 0.12), 0.26, 0.7, 6, lambda k: "flame" if k % 2 else "fire", rnd=rnd)
    for k in range(3):
        a = 2.0 * math.pi * k / 3
        cone(mb, (math.cos(a) * 0.16, math.sin(a) * 0.16, 0.1), 0.13, 0.42, 5, "fire", rnd=rnd)
    cone(mb, (0.02, 0.0, 0.14), 0.13, 0.45, 5, "flame_core", rnd=rnd)


def knapping_stone(mb: MeshBuilder) -> None:
    rnd = random.Random(420)
    c = (0, 0, 0.22)
    blob(mb, c, (0.78, 0.62, 0.38), by_height("rock_light", "rock_grey_dark", c, 0.05), 421, segs=9, rings=4,
         jitter=0.08, bottom=-0.6)
    # Flint flakes and a half-made blade on top.
    flint = lambda k: "flint_nodule" if k % 2 else "obsidian_edge"  # noqa: E731
    for (x, y, rr, h) in ((0.1, 0.05, 0.22, 0.12), (-0.3, -0.15, 0.1, 0.05), (0.35, -0.2, 0.09, 0.05),
                          (-0.2, 0.25, 0.08, 0.04), (0.3, 0.25, 0.07, 0.04)):
        shard(mb, (x, y, 0.52), rr, h, 4, (rnd.uniform(-0.05, 0.05), rnd.uniform(-0.05, 0.05)), flint, rnd)
    # The hammerstone, at its foot.
    blob(mb, (0.55, -0.55, 0.13), (0.16, 0.14, 0.13), by_height("rock_grey", "rock_grey_dark", (0.55, -0.55, 0.13)),
         422, segs=6, rings=4, jitter=0.1)
    pebbles(mb, (0, 0, 0), 4, 1.0, 0.05, "flint_nodule", rnd, min_r=0.75)


def brewing_pot(mb: MeshBuilder) -> None:
    rnd = random.Random(430)
    ring_of(mb, (0, 0, 0), 7, 0.5, 0.2, by_height("rock_grey", "rock_grey_dark", (0, 0, 0.1)), rnd, height=0.7)
    disc(mb, (0, 0, 0.03), 0.38, 7, "ember", rnd, wobble=0.15)
    # The pot: a bellied clay tube with a lip.
    prof = [(0.22, 0.12), (0.4, 0.3), (0.5, 0.52), (0.46, 0.74), (0.35, 0.88), (0.4, 0.94)]  # (radius, height)
    sections = [udg.Section((0, 0, z), r, r, {}) for (r, z) in prof]
    rings = udg.tube(mb, sections, 10, lambda i, k: "clay" if (i + k) % 3 else "clay_dark", cap_start=True, cap_end=False)
    inner = [mb.vert(V(mb.verts[i]) * 0.86 + V((0, 0, 0.14)), {}) for i in rings[-1]]
    for k in range(10):
        k2 = (k + 1) % 10
        mb.face_out([rings[-1][k], rings[-1][k2], inner[k2], inner[k]], "clay_dark", V((0, 0, 1)))
    disc(mb, (0, 0, 0.86), 0.31, 10, "brew")
    for (x, y) in ((0.1, 0.08), (-0.12, -0.05), (0.02, -0.16)):
        blob(mb, (x, y, 0.875), (0.06, 0.06, 0.025), "ginkgo", int(x * 1000) & 0xFFFF, segs=5, rings=2)


def workbench(mb: MeshBuilder) -> None:
    rnd = random.Random(440)
    # A thick split-log top on four lashed legs.
    top_h = 0.72
    pts = []
    for k in range(10):
        t = 2.0 * math.pi * k / 10
        pts.append(V((0.85 * math.cos(t) * (1.0 + rnd.uniform(-0.04, 0.04)), 0.45 * math.sin(t), 0.0)))
    top = [mb.vert(p + V((0, 0, top_h + 0.12)), {}) for p in pts]
    bot = [mb.vert(p * 0.97 + V((0, 0, top_h)), {}) for p in pts]
    mb.face_out(top, "wood", V((0, 0, 1)))
    mb.face_out(bot, "bark_dark", V((0, 0, -1)))
    for k in range(10):
        k2 = (k + 1) % 10
        mb.face([top[k], top[k2], bot[k2], bot[k]], "bark_brown", V((0, 0, top_h)))
    for (x, y) in ((0.55, 0.25), (-0.55, 0.25), (0.55, -0.25), (-0.55, -0.25)):
        limb(mb, [V((x * 1.12, y * 1.2, -0.05)), V((x, y, top_h))], [0.075, 0.065], 6, lambda i, k: "wood" if k % 2 else "bark_brown")
        torus(mb, (x * 1.06, y * 1.1, 0.32), 0.085, 0.025, 6, 3, "rope")
    for y in (0.25, -0.25):
        limb(mb, [V((-0.62, y * 1.1, 0.3)), V((0.62, y * 1.1, 0.3))], [0.045, 0.045], 5, "wood")
    # A hide, a coil of rope, a pile of shells and a bone needle on top.
    z = top_h + 0.125
    hide = [mb.vert(V(p), {}) for p in ((-0.7, -0.25, z), (-0.2, -0.32, z + 0.01), (-0.15, 0.3, z + 0.04),
                                         (-0.55, 0.32, z + 0.02), (-0.78, 0.05, z - 0.04))]
    double_sided(mb, hide, "tent", "tent_dark", (0, 0, 1))
    torus(mb, (0.35, 0.12, z + 0.04), 0.14, 0.04, 9, 4, "rope", z_scale=0.8)
    torus(mb, (0.35, 0.12, z + 0.1), 0.1, 0.035, 8, 4, "rope", z_scale=0.8)
    pebbles(mb, (0.05, -0.15, z), 6, 0.12, 0.04, "shell", rnd)
    limb(mb, [V((0.2, -0.25, z + 0.02)), V((0.6, -0.2, z + 0.02))], [0.015, 0.005], 3, "bone")


MODELS = {
    "camp_fire": [("camp_fire", camp_fire), ("camp_fire__flame", camp_fire_flame)],
    "knapping_stone": [("knapping_stone", knapping_stone)],
    "brewing_pot": [("brewing_pot", brewing_pot)],
    "workbench": [("workbench", workbench)],
}


def main() -> None:
    out = Path(udg.arg_value("--out", str(udg.REPO / "client" / "assets" / "models" / "stations.glb")))
    preview = udg.arg_value("--preview")
    udg.reset_scene()
    pal = udg.Palette()
    mat = udg.palette_material(udg.REPO / "client" / "assets" / "models" / "palette.png" if preview else None)
    counts: dict[str, int] = {}
    for st in STATIONS:
        if st["id"] not in MODELS:
            raise SystemExit(f"stations.py: no model for {st['id']} (data/stations.json)")
        for name, fn in MODELS[st["id"]]:
            mb = MeshBuilder(name, pal)
            fn(mb)
            props.build_static(mb, mat, counts)
    props.report(counts)
    if preview:
        names = [s["id"] for s in STATIONS]
        props.render_row(Path(preview), "stations.png", 2.6, 10.5, height=0.5, only=names, pitch=30.0)
    udg.export_glb(out, SCRIPT, INPUTS)


main()
