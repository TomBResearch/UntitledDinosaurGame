"""The valley's scenery: boulders, background trees, ferns, bushes, grass, flowers, pebbles and
reeds (docs/design/art.md, valley-mood.png).

Run by tools/build-models.py in headless Blender; writes client/assets/models/scenery.glb. The region
draws these many times over with instancing (client/regions/props/scatter.gd), one MultiMesh per
mesh and 64 m cell, so each is kept light. None can be gathered or walked into: they have no
collider and the region keeps the tall ones off the paths.

- boulder_a, boulder_b, boulder_c: about 1 m in radius at the foot and 1.5 m tall; the region
  stretches them to the size of each greybox boulder's collider.
- conifer: a tall, dark background pine, unlike the choppable pine tree; cycad: a short, fat
  fern-palm; fern: a ground fern; bush: a round bush.
- grass, flowers, pebbles, reeds: ground cover, drawn only near the camera.
"""

import math
import random
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))
sys.path.insert(0, str(Path(__file__).resolve().parent / "valley"))

import props  # noqa: E402
import udg_blender as udg  # noqa: E402
from props import V, blob, by_height, column, cone, frond, limb, pebbles  # noqa: E402
from udg_blender import MeshBuilder  # noqa: E402

SCRIPT = Path(__file__).resolve()
INPUTS = [props.INPUT]


def boulder(mb: MeshBuilder, seed: int, lumps: int) -> None:
    rnd = random.Random(seed)
    cells = lambda c: by_height("rock_light", "rock_slate", c, 0.1)  # noqa: E731
    blob(mb, (0, 0, 0.55), (1.0, 0.92, 1.0), cells((0, 0, 0.55)), seed, segs=8, rings=5, jitter=0.12, bottom=-0.6)
    for i in range(lumps):
        a = rnd.uniform(0, 2 * math.pi)
        c = (math.cos(a) * 0.7, math.sin(a) * 0.7, 0.25)
        blob(mb, c, (0.45, 0.42, 0.45), cells(c), seed + 1 + i, segs=6, rings=3, jitter=0.15, bottom=-0.6)


def conifer(mb: MeshBuilder) -> None:
    column(mb, (0, 0, -0.2), 0.3, 2.2, 6, lambda i, k: "bark_red" if k % 2 else "bark_dark", None, taper=0.7)
    rnd = random.Random(700)
    tiers = [(1.6, 1.9, 2.6), (3.2, 1.5, 2.3), (4.6, 1.15, 2.1), (5.9, 0.8, 2.0)]
    for i, (z, r, h) in enumerate(tiers):
        cone(mb, (0, 0, z), r, h, 7, lambda k: "pine" if k % 2 else "needle_dark", "needle_dark", phase=i * 0.5,
             droop=0.3, rnd=rnd)


def cycad(mb: MeshBuilder) -> None:
    limb(mb, [V((0, 0, -0.1)), V((0.05, 0, 0.5)), V((0.0, 0.0, 0.95))], [0.32, 0.28, 0.24], 6,
         lambda i, k: "palm_trunk" if (i + k) % 2 else "palm_trunk_dark")
    for i in range(8):
        frond(mb, V((0, 0, 0.95)), 2 * math.pi * i / 8 + 0.3, 1.5, 0.3, 0.5, 0.9, "frond", "frond_dark", segs=4)


def fern(mb: MeshBuilder) -> None:
    for i in range(7):
        frond(mb, V((0, 0, 0.0)), 2 * math.pi * i / 7, 0.85 + 0.12 * (i % 3), 0.2, 0.5, 0.65, "leaf", "frond_dark", segs=3,
              tilt=0.15)


def bush(mb: MeshBuilder) -> None:
    for i, (c, r) in enumerate((((0, 0, 0.45), (0.8, 0.75, 0.6)), ((0.55, 0.2, 0.3), (0.5, 0.45, 0.4)),
                                ((-0.5, -0.1, 0.3), (0.5, 0.5, 0.38)))):
        blob(mb, c, r, by_height("bush", "bush_dark", c, 0.0), 710 + i, segs=6, rings=3, jitter=0.15, bottom=-0.6)


def grass(mb: MeshBuilder) -> None:
    rnd = random.Random(720)
    for i in range(6):
        a = 2 * math.pi * i / 6 + rnd.uniform(-0.3, 0.3)
        base = V((math.cos(a) * 0.07, math.sin(a) * 0.07, -0.03))
        tip = V((math.cos(a) * 0.22, math.sin(a) * 0.22, rnd.uniform(0.3, 0.45)))
        udg.spike(mb, base, tip, 0.045, 3, {}, "grass_mid" if i % 2 else "grass_light", tip_cell="grass_olive")


def flowers(mb: MeshBuilder) -> None:
    rnd = random.Random(730)
    for i in range(4):
        a = 2 * math.pi * i / 4 + rnd.uniform(-0.4, 0.4)
        d = rnd.uniform(0.1, 0.3)
        base = V((math.cos(a) * d, math.sin(a) * d, 0.0))
        top = base + V((0, 0, rnd.uniform(0.22, 0.35)))
        limb(mb, [base, top], [0.012, 0.012], 3, "grass_olive", cap_end=False)
        head = "flower_white" if i % 2 else "flower_yellow"
        blob(mb, top, (0.06, 0.06, 0.035), head, 731 + i, segs=5, rings=2, jitter=0.1)
    grass_leaves = [(0.0, 0.0)]
    for (x, y) in grass_leaves:
        for k in range(3):
            a = 2 * math.pi * k / 3
            udg.spike(mb, V((x, y, -0.02)), V((x + math.cos(a) * 0.15, y + math.sin(a) * 0.15, 0.18)), 0.04, 3, {},
                      "grass_mid")


def pebble_cluster(mb: MeshBuilder) -> None:
    pebbles(mb, (0, 0, 0), 4, 0.35, 0.12, by_height("pebble", "rock_slate", (0, 0, 0.0), 0.03), random.Random(740))


def reeds(mb: MeshBuilder) -> None:
    rnd = random.Random(750)
    for i in range(7):
        x, y = rnd.uniform(-0.3, 0.3), rnd.uniform(-0.3, 0.3)
        h = rnd.uniform(0.7, 1.2)
        limb(mb, [V((x, y, -0.1)), V((x + rnd.uniform(-0.1, 0.1), y + rnd.uniform(-0.1, 0.1), h))], [0.03, 0.008], 3,
             "horsetail_joint" if i % 2 else "grass_olive", cap_end=False)
        if i % 3 == 0:
            blob(mb, (x, y, h * 0.8), (0.035, 0.035, 0.1), "bark_dark", 751 + i, segs=4, rings=2)


MODELS = [
    ("boulder_a", lambda mb: boulder(mb, 760, 2)),
    ("boulder_b", lambda mb: boulder(mb, 770, 3)),
    ("boulder_c", lambda mb: boulder(mb, 780, 1)),
    ("conifer", conifer),
    ("cycad", cycad),
    ("fern", fern),
    ("bush", bush),
    ("grass", grass),
    ("flowers", flowers),
    ("pebbles", pebble_cluster),
    ("reeds", reeds),
]


def main() -> None:
    out = Path(udg.arg_value("--out", str(udg.REPO / "client" / "assets" / "models" / "scenery.glb")))
    preview = udg.arg_value("--preview")
    udg.reset_scene()
    pal = udg.Palette()
    mat = udg.palette_material(udg.REPO / "client" / "assets" / "models" / "palette.png" if preview else None)
    counts: dict[str, int] = {}
    for name, fn in MODELS:
        mb = MeshBuilder(name, pal)
        fn(mb)
        props.build_static(mb, mat, counts)
    props.report(counts)
    if preview:
        props.render_row(Path(preview), "scenery.png", 2.7, 30.0, height=2.0, pitch=25.0)
    udg.export_glb(out, SCRIPT, INPUTS)


main()
