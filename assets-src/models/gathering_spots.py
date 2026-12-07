"""Fishing spots, dig sites and herb patches, full and used up (docs/design/art.md,
gathering-spots.png).

Run by tools/build-models.py in headless Blender; writes client/assets/models/gathering_spots.glb
with a mesh for every node in data/nodes/angling.json, digging.json and herbology.json, named by its
id (muddy_shallows, bone_pit, horsetail_patch), and <id>__depleted, its used-up look: the fish gone
from the water, the bones or fossils dug out of a pit, a patch picked down to stubs. The server
decides when; the client only shows it.

A fishing spot's origin is on the water's surface (its marker is at the water's height); the rest
sit on the ground.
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
from props import V, blob, by_height, column, disc, double_sided, limb, mound, pebbles, ring_of, torus  # noqa: E402
from udg_blender import MeshBuilder  # noqa: E402

SCRIPT = Path(__file__).resolve()
FILES = ["data/nodes/angling.json", "data/nodes/digging.json", "data/nodes/herbology.json"]
INPUTS = FILES + [props.INPUT]
NODES = [n for f in FILES for n in json.loads((udg.REPO / f).read_text())["nodes"]]


# --- Fishing spots (on the water) ------------------------------------------------------------

def muddy_shallows(mb: MeshBuilder, used: bool) -> None:
    rnd = random.Random(300)
    disc(mb, (0, 0, 0.02), 1.15, 9, "mud_water", rnd, wobble=0.15, ry=0.95)
    # Mud and reeds poking out round its edge.
    for i in range(5):
        a = 2.0 * math.pi * i / 5 + rnd.uniform(-0.3, 0.3)
        p = V((math.cos(a) * 1.15, math.sin(a) * 0.95, -0.02))
        blob(mb, p, (0.28, 0.22, 0.1), "mud_bank", rnd.randrange(1 << 30), segs=5, rings=2, jitter=0.2)
    for i in range(3):
        a = 2.0 * math.pi * i / 3 + 0.6
        base = V((math.cos(a) * 1.0, math.sin(a) * 0.85, 0.0))
        for k in range(3):
            off = V((rnd.uniform(-0.12, 0.12), rnd.uniform(-0.12, 0.12), 0.0))
            tip = base + off * 2.0 + V((rnd.uniform(-0.1, 0.1), rnd.uniform(-0.1, 0.1), rnd.uniform(0.55, 0.85)))
            limb(mb, [base + off, tip], [0.03, 0.01], 3, "horsetail_joint", cap_end=False)
    if not used:
        # A lungfish's tail wriggling up out of the mud, and a ripple round it.
        limb(mb, [V((0.1, 0.0, -0.05)), V((0.15, 0.05, 0.25)), V((0.32, 0.1, 0.42)), V((0.48, 0.1, 0.4))],
             [0.07, 0.06, 0.045, 0.02], 5, "mud_bank_dark")
        torus(mb, (0.12, 0.0, 0.03), 0.32, 0.025, 12, 3, "ripple", z_scale=0.4)


def deep_pool(mb: MeshBuilder, used: bool) -> None:
    rnd = random.Random(310)
    disc(mb, (0, 0, 0.02), 1.25, 10, "pool", rnd, wobble=0.08)
    # A ring of rocks half in the water, open on one side.
    for i in range(6):
        a = 2.0 * math.pi * (i + 0.5) / 7 + rnd.uniform(-0.1, 0.1)
        s = rnd.uniform(0.3, 0.45)
        p = V((math.cos(a) * 1.35, math.sin(a) * 1.35, 0.02))
        blob(mb, p, (s, s * 0.9, s * 0.7), by_height("rock_grey", "rock_grey_dark", p, 0.05), rnd.randrange(1 << 30),
             segs=6, rings=3, jitter=0.14)
    if not used:
        # A big fish's shadow gliding under the surface.
        body = [V((-0.55, 0.0, 0.03)), V((-0.2, 0.0, 0.03)), V((0.25, 0.0, 0.03)), V((0.55, 0.0, 0.03))]
        widths = [0.06, 0.2, 0.17, 0.04]
        left = [mb.vert(p + V((0, w, 0)), {}) for p, w in zip(body, widths)]
        right = [mb.vert(p - V((0, w, 0)), {}) for p, w in zip(body, widths)]
        for i in range(3):
            mb.face_out([left[i], left[i + 1], right[i + 1], right[i]], "pool_shadow", V((0, 0, 1)))
        tail = [mb.vert(V((-0.55, 0, 0.03)), {}), mb.vert(V((-0.8, 0.2, 0.03)), {}), mb.vert(V((-0.8, -0.2, 0.03)), {})]
        mb.face_out(tail, "pool_shadow", V((0, 0, 1)))
        torus(mb, (0.3, 0.3, 0.03), 0.25, 0.02, 12, 3, "ripple", z_scale=0.4)


# --- Dig sites (on the ground) ---------------------------------------------------------------

def bone(mb: MeshBuilder, a, b, r: float) -> None:
    """A long bone with knobbly ends."""
    a, b = V(a), V(b)
    limb(mb, [a, a + (b - a) * 0.5, b], [r, r * 0.8, r], 5, "bone")
    for end in (a, b):
        blob(mb, end, (r * 1.6, r * 1.6, r * 1.3), "bone", int((end.x + 7) * 1000) & 0xFFFF, segs=5, rings=3, jitter=0.1)


def bone_pit(mb: MeshBuilder, used: bool) -> None:
    rnd = random.Random(320)
    mound(mb, (0, 0, 0), 1.2, 0.18, 10, "dig_earth", rnd, top_frac=0.75,
          hollow=0.22 if used else 0.0, hollow_cell="dig_dark")
    pebbles(mb, (0, 0, 0), 4, 1.3, 0.1, "rock_grey", rnd, min_r=0.9)
    if used:
        return
    bone(mb, (-0.6, -0.15, 0.26), (0.5, 0.2, 0.32), 0.09)
    # Ribs: curved bones sticking up.
    for i, x in enumerate((-0.3, 0.0, 0.3)):
        limb(mb, [V((x, 0.35, 0.18)), V((x + 0.05, 0.5, 0.55)), V((x + 0.14, 0.42, 0.8))], [0.055, 0.045, 0.02], 4, "bone")
    blob(mb, (0.45, -0.45, 0.22), (0.12, 0.08, 0.05), "bone", 321, segs=5, rings=2)


def fossil(mb: MeshBuilder, c, r: float) -> None:
    """An ammonite: a ridged disc with a spiral of ribs, lying nearly flat."""
    c = V(c)
    disc(mb, c, r, 10, "fossil")
    for k in range(3):
        rr = r * (0.78 - 0.22 * k)
        torus(mb, c + V((0.03 * k, 0, 0.01)), rr, 0.025, 10, 3, "sandstone_dark" if k % 2 == 0 else "fossil", z_scale=0.8)


def fossil_bed(mb: MeshBuilder, used: bool) -> None:
    rnd = random.Random(330)
    # Layered sandstone slabs, stepping up.
    column(mb, (0.0, 0.0, -0.1), 1.25, 0.25, 9, "sandstone_dark", "sandstone_bed", taper=0.95)
    column(mb, (0.25, 0.15, 0.1), 0.85, 0.2, 7, "sandstone_dark", "sandstone_bed", taper=0.9, phase=0.4)
    column(mb, (-0.35, -0.3, 0.25), 0.45, 0.15, 6, "sandstone_dark", "sandstone_bed", taper=0.9, phase=0.2)
    pebbles(mb, (0, 0, 0), 3, 1.4, 0.1, "sandstone_bed", rnd, min_r=1.1)
    if used:
        for (x, y, z) in ((0.35, 0.2, 0.31), (-0.5, 0.45, 0.16)):
            disc(mb, (x, y, z), 0.28, 8, "sandstone_dark")
        return
    fossil(mb, (0.35, 0.2, 0.32), 0.3)
    fossil(mb, (-0.5, 0.45, 0.17), 0.22)


# --- Herb patches (on the ground) ------------------------------------------------------------

def earth_patch(mb: MeshBuilder, rnd: random.Random, r: float = 0.6) -> None:
    mound(mb, (0, 0, 0), r, 0.08, 8, "dig_earth", rnd, top_frac=0.85)
    pebbles(mb, (0, 0, 0), 3, r, 0.06, "pebble", rnd, min_r=r * 0.6)


def horsetail_patch(mb: MeshBuilder, used: bool) -> None:
    rnd = random.Random(340)
    earth_patch(mb, rnd)
    stems = [(rnd.uniform(-0.38, 0.38), rnd.uniform(-0.38, 0.38), rnd.uniform(0.6, 1.1)) for _ in range(9)]
    keep = 1 if used else len(stems)
    for i, (x, y, h) in enumerate(stems):
        if i >= keep:
            h = 0.14  # picked down to a stub
        joints = max(1, round(h / 0.25))
        for j in range(joints):
            z0 = 0.05 + h * j / joints
            column(mb, (x, y, z0), 0.045, h / joints, 5, "horsetail_stem", "horsetail_joint" if j < joints - 1 or i >= keep else None,
                   taper=0.9, phase=i * 0.3)
        if i < keep:
            limb(mb, [V((x, y, 0.05 + h)), V((x, y, 0.05 + h + 0.12))], [0.04, 0.005], 5, "horsetail_joint", cap_end=False)


def ginkgo_sapling(mb: MeshBuilder, used: bool) -> None:
    rnd = random.Random(350)
    earth_patch(mb, rnd)
    cell = "twig"
    limb(mb, [V((0, 0, 0.0)), V((0.03, 0.0, 0.7)), V((0.0, 0.02, 1.3))], [0.06, 0.045, 0.03], 5, cell)
    tips = [(-0.35, 0.1, 1.55), (0.4, 0.05, 1.5), (0.05, -0.35, 1.6), (0.0, 0.3, 1.75)]
    for (x, y, z) in tips:
        limb(mb, [V((0, 0.0, 1.0)), V((x * 0.5, y * 0.5, (1.0 + z) / 2)), V((x, y, z))], [0.03, 0.022, 0.012], 4, cell)
    if used:
        return
    for i, (x, y, z) in enumerate(tips + [(0.0, 0.0, 1.35)]):
        c = V((x * 1.1, y * 1.1, z + 0.05))
        blob(mb, c, (0.28, 0.25, 0.1), by_height("ginkgo", "ginkgo_dark", c, -0.01), 351 + i, segs=6, rings=2, jitter=0.2)


def magnolia_bush(mb: MeshBuilder, used: bool) -> None:
    rnd = random.Random(360)
    earth_patch(mb, rnd, 0.7)
    leaves = [((0.0, 0.0, 0.32), (0.55, 0.5, 0.32)), ((0.35, 0.2, 0.22), (0.35, 0.32, 0.22)),
              ((-0.35, 0.15, 0.2), (0.35, 0.3, 0.2)), ((0.05, -0.38, 0.2), (0.35, 0.3, 0.2))]
    s = 0.55 if used else 1.0
    for i, (c, r) in enumerate(leaves):
        cc = V((c[0], c[1], c[2] * s))
        blob(mb, cc, (r[0], r[1], r[2] * s), by_height("bush", "bush_dark", cc, 0.0), 361 + i, segs=7, rings=3)
    if used:
        # Bare twigs where the flowers were picked.
        for (x, y) in ((0.2, 0.1), (-0.25, 0.0), (0.0, -0.2)):
            limb(mb, [V((x * 0.5, y * 0.5, 0.2)), V((x, y, 0.55))], [0.025, 0.01], 4, "twig", cap_end=False)
        return
    for (x, y, z) in ((0.15, 0.1, 0.7), (-0.32, 0.12, 0.48), (0.25, -0.32, 0.48)):
        flower(mb, V((x, y, z)), rnd)


def flower(mb: MeshBuilder, c, rnd: random.Random) -> None:
    """A big pale magnolia flower: five cupped petals round a yellow heart."""
    for k in range(5):
        a = 2.0 * math.pi * k / 5 + rnd.uniform(-0.1, 0.1)
        d = V((math.cos(a), math.sin(a), 0.0))
        side = V((-d.y, d.x, 0.0))
        base = c + d * 0.05
        mid = c + d * 0.2 + V((0, 0, 0.09))
        tip = c + d * 0.32 + V((0, 0, 0.2))
        idx = [mb.vert(base, {}), mb.vert(mid + side * 0.13, {}), mb.vert(tip, {}), mb.vert(mid - side * 0.13, {})]
        double_sided(mb, idx, "magnolia_petal", "magnolia_petal", d * -0.3 + V((0, 0, 1)))
    blob(mb, c + V((0, 0, 0.04)), (0.08, 0.08, 0.07), "magnolia_heart", int(c.x * 1000) & 0xFFFF, segs=5, rings=2)


SPOTS = {
    "muddy_shallows": muddy_shallows,
    "deep_pool": deep_pool,
    "bone_pit": bone_pit,
    "fossil_bed": fossil_bed,
    "horsetail_patch": horsetail_patch,
    "ginkgo_sapling": ginkgo_sapling,
    "magnolia_bush": magnolia_bush,
}


def main() -> None:
    out = Path(udg.arg_value("--out", str(udg.REPO / "client" / "assets" / "models" / "gathering_spots.glb")))
    preview = udg.arg_value("--preview")
    udg.reset_scene()
    pal = udg.Palette()
    mat = udg.palette_material(udg.REPO / "client" / "assets" / "models" / "palette.png" if preview else None)
    counts: dict[str, int] = {}
    for node in NODES:
        if node["id"] not in SPOTS:
            raise SystemExit(f"gathering_spots.py: no model for {node['id']} ({', '.join(FILES)})")
        for name, used in ((node["id"], False), (node["id"] + "__depleted", True)):
            mb = MeshBuilder(name, pal)
            SPOTS[node["id"]](mb, used)
            props.build_static(mb, mat, counts)
    props.report(counts)
    if preview:
        names = [n["id"] for n in NODES]
        props.render_row(Path(preview), "spots.png", 3.0, 21.5, height=0.4, only=names, pitch=35.0)
        props.render_row(Path(preview), "spots-depleted.png", 3.0, 21.5, height=0.4,
                         only=[n + "__depleted" for n in names], pitch=35.0)
    udg.export_glb(out, SCRIPT, INPUTS)


main()
