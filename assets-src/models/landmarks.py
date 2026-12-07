"""The valley's landmarks: the Stash Cave, Grug's cave, the spawn camp and the matriarch's lair
(docs/design/art.md, landmarks.png).

Run by tools/build-models.py in headless Blender; writes client/assets/models/landmarks.glb. The
region scene places each mesh with a PropModel node (client/regions/props/prop_model.gd):

- stash_cave: a mossy rock dome with a dark mouth, a hide curtain, baskets and ochre hand prints.
  Its origin is the middle of the Stash Cave's rock collider, and its mouth faces -Y (Godot +Z),
  towards the bank marker.
- grugs_cave__wall_west, grugs_cave__wall_east, grugs_cave__roof: craggy rock filling exactly the
  boxes of the cave's colliders (each origin is its box's middle), so the camera's cutaway hides
  the right piece. Their tops stay level with the plateau, which players walk on.
  grugs_cave__back closes the cave's far end in darkness; grugs_cave__bed is Grug's bedding.
- tent, drying_rack, log_seat: the spawn camp.
- lair_nest, claw_stone, standing_stone, bones: the matriarch's lair on the plateau.
- cliff_rock_a, cliff_rock_b: big craggy rocks for the plateau's cliff faces (scattered).

None of them has a collider: the navmesh is the greybox's, and the region scene keeps them where
players don't walk (or inside the colliders that are already there).
"""

import math
import random
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))
sys.path.insert(0, str(Path(__file__).resolve().parent / "valley"))

import props  # noqa: E402
import udg_blender as udg  # noqa: E402
from props import V, blob, by_height, column, cone, disc, double_sided, frond, limb, pebbles, rock_box, shard, torus  # noqa: E402
from udg_blender import MeshBuilder  # noqa: E402

SCRIPT = Path(__file__).resolve()
INPUTS = [props.INPUT]

# Grug's cave's collider boxes (client/regions/test_greybox/region.tscn), in each box's own frame:
# half sizes in Godot x, y (up), z. Blender's Y is Godot's -Z, so the mouth (Godot +Z) is Blender -Y.
WALL_HALF = (2.0, 6.325918, 16.0)
ROOF_HALF = (7.5, 1.0, 16.0)
BACK_HALF = (7.5, 4.826, 1.25)
# How much of each box is outside the cliff: from the mouth (Blender y = -16) to y = 8 is in the
# open (the cliff's foot is 24 m in); the rest is buried in the plateau.
BURIED_Y = 9.0


def rock_cells(seed: int):
    """Cliff rock: lit and shaded faces by which way they face, speckled a little."""
    rnd = random.Random(seed)

    def cell(normal, _centre):
        if normal.z < -0.5:
            return "cliff_dark"
        lit = normal.x * 0.4 - normal.y * 0.6 + normal.z
        return "cliff" if lit + rnd.uniform(-0.4, 0.4) > 0.0 else "cliff_dark"
    return cell


def moss_top(lit: str, dark: str, moss: str, c, moss_z: float):
    cz = V(c).z

    def cell(p):
        if p.z >= moss_z:
            return moss
        return lit if p.z >= cz else dark
    return cell


# --- The Stash Cave --------------------------------------------------------------------------

def stash_cave(mb: MeshBuilder) -> None:
    rnd = random.Random(500)
    top = moss_top("cliff", "cliff_dark", "moss", (0, 0, 0.6), 2.9)
    blob(mb, (0.0, 0.25, 0.9), (2.9, 2.6, 2.5), top, 501, segs=11, rings=6, jitter=0.1, bottom=-0.6)
    blob(mb, (-2.0, 0.6, 0.3), (1.5, 1.6, 1.4), moss_top("cliff", "cliff_dark", "moss", (0, 0, 0.3), 1.45), 502,
         segs=8, rings=4, jitter=0.12, bottom=-0.5)
    blob(mb, (2.1, 0.7, 0.4), (1.4, 1.5, 1.6), moss_top("cliff", "cliff_dark", "moss", (0, 0, 0.4), 1.7), 503,
         segs=8, rings=4, jitter=0.12, bottom=-0.5)
    blob(mb, (0.6, 1.0, 3.0), (1.3, 1.2, 0.8), "moss", 504, segs=7, rings=3, jitter=0.15, bottom=-0.3)
    # The mouth: a dark arch on a flat rock face, with a log lintel and a curtain tied back.
    face_y = -2.45
    arch = []
    for k in range(9):
        t = math.pi * k / 8
        arch.append(V((-1.0 * math.cos(t), face_y - 0.02, -0.4 + 1.95 * math.sin(t) ** 0.8)))
    frame = [V((p.x * 1.35, face_y + 0.06, -0.45 + (p.z + 0.4) * 1.18)) for p in arch]
    outer = [mb.vert(p, {}) for p in frame]
    inner = [mb.vert(p, {}) for p in arch]
    for k in range(8):
        mb.face_out([outer[k], outer[k + 1], inner[k + 1], inner[k]], "cliff_dark", V((0, -1, 0.2)))
    mb.face_out([mb.vert(p - V((0, 0.0, 0)), {}) for p in arch], "cave_dark", V((0, -1, 0)))
    limb(mb, [V((-1.45, face_y - 0.15, 1.7)), V((1.45, face_y - 0.15, 1.75))], [0.1, 0.1], 6, "wood")
    curtain = [V((-1.1, face_y - 0.22, 1.65)), V((-0.2, face_y - 0.22, 1.65)), V((-0.65, face_y - 0.3, 0.6)),
               V((-0.95, face_y - 0.28, -0.35)), V((-1.25, face_y - 0.24, -0.35))]
    double_sided(mb, [mb.vert(p, {}) for p in curtain], "curtain", "tent_dark", (0, -1, 0))
    torus(mb, (-0.85, face_y - 0.3, 0.55), 0.12, 0.035, 6, 3, "rope")
    # Baskets and a bundle just inside.
    for (x, r, h) in ((-0.05, 0.28, 0.45), (0.5, 0.24, 0.38)):
        column(mb, (x, face_y + 0.05, -0.4), r, h, 8, lambda i, k: "basket" if k % 2 else "tent_dark", "cave_dark",
               taper=1.12)
    blob(mb, (0.15, face_y + 0.3, 0.2), (0.3, 0.2, 0.2), "tent_dark", 505, segs=5, rings=3)
    # Hand prints on the rock to the right of the mouth.
    for (x, z, cell, s) in ((1.75, 1.45, "ochre", 1.0), (2.1, 0.85, "ochre_red", 0.9)):
        hand(mb, V((x, -2.05 - 0.25 * (x - 1.6), z)), s, cell)
    # Ferns on top.
    for i, (x, y, z) in enumerate(((-1.4, -0.4, 2.55), (1.5, 0.0, 2.6), (-2.5, 0.8, 1.6), (2.6, 1.0, 1.9))):
        for k in range(5):
            frond(mb, V((x, y, z)), 2 * math.pi * k / 5 + i, 0.75, 0.16, 0.25, 0.45, "frond", "frond_dark", segs=3)


def hand(mb: MeshBuilder, c, s: float, cell: str) -> None:
    """A hand print painted on a rock face facing -Y (a palm and five fingers, just off the rock)."""
    n = V((0.25, -1.0, 0.0)).normalized()
    right = V((1.0, 0.25, 0.0)).normalized()
    up = V((0, 0, 1))
    pts = []
    for k in range(6):
        t = 2 * math.pi * k / 6
        pts.append(c + right * math.cos(t) * 0.13 * s + up * math.sin(t) * 0.12 * s)
    mb.face_out([mb.vert(p, {}) for p in pts], cell, n)
    for k, ang in enumerate((-60, -25, 0, 22, 45)):
        a = math.radians(ang + 90)
        d = right * math.cos(a) + up * math.sin(a)
        base = c + d * 0.1 * s
        tip = c + d * (0.27 if k else 0.21) * s
        side = d.cross(n).normalized() * 0.03 * s
        mb.face_out([mb.vert(base + side, {}), mb.vert(tip + side, {}), mb.vert(tip - side, {}), mb.vert(base - side, {})],
                    cell, n)


# --- Grug's cave -----------------------------------------------------------------------------

def box_bounds(half, amp: float, buried: bool = True):
    """A collider box (half sizes in Godot axes) in Blender's frame, shrunk by amp at the sides
    (so the crags stay inside the collider) and stopped where it goes into the cliff."""
    hx, hy, hz = half
    lo = V((-hx + amp, -hz + amp, -hy))
    hi = V((hx - amp, min(hz, BURIED_Y) if buried else hz - amp, hy))
    return lo, hi


def grugs_wall(mb: MeshBuilder, seed: int) -> None:
    lo, hi = box_bounds(WALL_HALF, 0.45)
    rock_box(mb, lo, hi, 1.9, 0.45, seed, rock_cells(seed), "moss", skip=("+y",), top_amp=0.06)
    # Moss spilling over the top edges, and a few boulders heaped against the mouth.
    rnd = random.Random(seed + 1)
    for i in range(5):
        y = -15.0 + i * 5.5 + rnd.uniform(-1, 1)
        blob(mb, (rnd.uniform(-1.0, 1.0), y, hi.z - 0.35), (1.2, 2.2, 0.4), "moss", rnd.randrange(1 << 30),
             segs=6, rings=2, jitter=0.2, top=0.2)


def grugs_roof(mb: MeshBuilder) -> None:
    lo, hi = box_bounds(ROOF_HALF, 0.4)
    # It reaches over the walls' tops a little, so there's no crack between them on top.
    lo.x, hi.x = -ROOF_HALF[0] - 0.7, ROOF_HALF[0] + 0.7
    rock_box(mb, lo, hi, 1.9, 0.4, 520, rock_cells(520), "moss", skip=("+y", "-x", "+x"), top_amp=0.06,
             bottom=True)
    # Stalactites under the mouth's lintel.
    rnd = random.Random(521)
    for i in range(7):
        x = -6.0 + i * 2.0 + rnd.uniform(-0.5, 0.5)
        y = lo.y + rnd.uniform(0.5, 3.0)
        cone(mb, (x, y, lo.z + 0.05), rnd.uniform(0.35, 0.6), -rnd.uniform(0.6, 1.4), 5, "cliff_dark")


def grugs_back(mb: MeshBuilder) -> None:
    hx, hy, hz = BACK_HALF
    rock_box(mb, (-hx, -hz, -hy), (hx, hz, hy), 1.8, 0.35, 530, lambda n, c: "cave_dark", "cave_dark", skip=("+y",))


def grugs_bed(mb: MeshBuilder) -> None:
    rnd = random.Random(540)
    for i in range(7):
        c = V((rnd.uniform(-1.4, 1.4), rnd.uniform(-0.9, 0.9), 0.12))
        blob(mb, c, (rnd.uniform(0.6, 0.9), rnd.uniform(0.5, 0.7), 0.25), by_height("bedding_light", "bedding", c, 0.05),
             rnd.randrange(1 << 30), segs=6, rings=3, jitter=0.2, bottom=-0.3)
    for k in range(4):
        a = rnd.uniform(0, 2 * math.pi)
        p = V((math.cos(a) * 2.2, math.sin(a) * 1.6, 0.06))
        q = p + V((math.cos(a + 1.3) * 0.6, math.sin(a + 1.3) * 0.6, 0.0))
        limb(mb, [p, q], [0.05, 0.05], 5, "bone")
    # A tusk or two, curving up.
    for s in (-1, 1):
        limb(mb, [V((s * 1.9, 1.4, 0.05)), V((s * 2.0, 1.5, 0.45)), V((s * 1.8, 1.55, 0.75))], [0.08, 0.06, 0.02], 5, "bone")


# --- The spawn camp --------------------------------------------------------------------------

def tent(mb: MeshBuilder) -> None:
    """A hide tent on poles, its door facing -Y (Godot +Z)."""
    rnd = random.Random(550)
    sides = 7
    r = 1.45
    h = 2.3
    ring = []
    for k in range(sides):
        t = -math.pi / 2 + 2 * math.pi * k / sides
        ring.append(V((r * math.cos(t) * (1 + rnd.uniform(-0.05, 0.05)), r * math.sin(t) * (1 + rnd.uniform(-0.05, 0.05)), -0.05)))
    tip = V((0, 0, h))
    ti = mb.vert(tip, {})
    ids = [mb.vert(p, {}) for p in ring]
    for k in range(sides):
        k2 = (k + 1) % sides
        if k == 0:
            # The door: a dark gap between flaps.
            mid_a = ring[k].lerp(ring[k2], 0.25)
            mid_b = ring[k].lerp(ring[k2], 0.75)
            up_pt = ring[k].lerp(ring[k2], 0.5).lerp(tip, 0.6)
            a, b, u = mb.vert(mid_a, {}), mb.vert(mid_b, {}), mb.vert(up_pt, {})
            mb.face([ids[k], a, u, ti], "tent", V((0, 0, 1)))
            mb.face([b, ids[k2], ti, u], "tent", V((0, 0, 1)))
            mb.face([a, b, u], "cave_dark", V((0, 0, 1)))
        else:
            mb.face([ids[k], ids[k2], ti], "tent" if k % 2 else "tent_dark", V((0, 0, 1)))
    # Seams: thin strips down from the top.
    for k in (2, 4, 6):
        p = ring[k]
        limb(mb, [tip.lerp(p, 0.08), tip.lerp(p, 1.0) + V((0, 0, 0.02))], [0.03, 0.03], 3, "tent_dark")
    # Poles crossing at the top.
    for k in range(3):
        a = 2 * math.pi * k / 3 + 0.4
        d = V((math.cos(a), math.sin(a), 0))
        limb(mb, [tip - d * 0.05 + V((0, 0, -0.15)), tip + d * 0.35 + V((0, 0, 0.55))], [0.04, 0.03], 4, "wood")
    torus(mb, (0, 0, h - 0.1), 0.12, 0.04, 6, 3, "rope")


def drying_rack(mb: MeshBuilder) -> None:
    rnd = random.Random(560)
    for s in (-1, 1):
        for f in (-1, 1):
            limb(mb, [V((s * 1.25 + f * 0.35, 0, -0.05)), V((s * 1.25 - f * 0.05, 0, 1.75))], [0.06, 0.05], 5, "wood")
        torus(mb, (s * 1.22, 0, 1.6), 0.08, 0.03, 6, 3, "rope")
    limb(mb, [V((-1.5, 0, 1.68)), V((1.5, 0, 1.68))], [0.05, 0.05], 5, "wood")
    # Hides hanging over the bar, and two tusks.
    for (x, w, h) in ((-0.6, 0.35, 0.9), (0.25, 0.3, 0.75)):
        pts = [V((x - w, 0.02, 1.68)), V((x + w, 0.02, 1.68)), V((x + w * 0.8, 0.05, 1.68 - h)),
               V((x, 0.03, 1.68 - h - 0.12)), V((x - w * 0.9, 0.05, 1.68 - h * 0.9))]
        double_sided(mb, [mb.vert(p, {}) for p in pts], "hide", "pelt", (0, -1, 0))
    for x in (0.8, 1.05):
        limb(mb, [V((x, 0, 1.62)), V((x + 0.08, 0, 1.3)), V((x - 0.06, 0, 1.05))], [0.04, 0.035, 0.012], 4, "bone")
    del rnd


def log_seat(mb: MeshBuilder) -> None:
    a, b = V((-0.85, 0, 0.2)), V((0.85, 0, 0.22))
    rings = udg.tube(mb, [udg.Section(a, 0.24, 0.22, {}), udg.Section(b, 0.22, 0.2, {})], 7,
                     lambda i, k: "bark_brown" if k % 2 else "bark_dark", cap_start=False, cap_end=False, ref=(0, 0, 1))
    mb.face_out(list(rings[0]), "wood_cut", a - b)
    mb.face_out(list(rings[-1]), "wood_cut", b - a)


# --- The matriarch's lair --------------------------------------------------------------------

def lair_nest(mb: MeshBuilder) -> None:
    rnd = random.Random(570)
    disc(mb, (0, 0, 0.05), 3.6, 14, "nest_dark", rnd, wobble=0.08, rim_drop=0.1, rim_cell="nest_dark")
    for i in range(16):
        a = 2 * math.pi * i / 16 + rnd.uniform(-0.1, 0.1)
        d = rnd.uniform(3.0, 3.7)
        c = V((math.cos(a) * d, math.sin(a) * d, 0.12))
        blob(mb, c, (0.75, 0.55, 0.3), by_height("nest", "nest_dark", c, 0.0), rnd.randrange(1 << 30), segs=6, rings=3,
             jitter=0.2, bottom=-0.3)
    for i in range(8):
        a = rnd.uniform(0, 2 * math.pi)
        d = rnd.uniform(0.5, 2.6)
        for k in range(3):
            frond(mb, V((math.cos(a) * d, math.sin(a) * d, 0.04)), a + k * 2.1, 0.8, 0.2, 0.05, 0.05, "nest", "nest_dark", segs=2)
    lair_bones(mb, rnd, 2.8, 6)


def lair_bones(mb: MeshBuilder, rnd: random.Random, spread: float, count: int) -> None:
    for i in range(count):
        a = rnd.uniform(0, 2 * math.pi)
        d = rnd.uniform(0.6, spread)
        p = V((math.cos(a) * d, math.sin(a) * d, 0.1))
        q = p + V((math.cos(a + 1.7), math.sin(a + 1.7), 0)) * rnd.uniform(0.5, 0.9)
        limb(mb, [p, q], [0.06, 0.05], 5, "bone")
        for end in (p, q):
            blob(mb, end, (0.09, 0.09, 0.07), "bone", rnd.randrange(1 << 30), segs=5, rings=2)


def bones(mb: MeshBuilder) -> None:
    lair_bones(mb, random.Random(575), 1.4, 4)
    limb(mb, [V((-0.4, 0.3, 0.05)), V((-0.3, 0.45, 0.4)), V((-0.5, 0.5, 0.7))], [0.07, 0.05, 0.02], 5, "bone")


def claw_stone(mb: MeshBuilder) -> None:
    """A tall slab of rock with three deep claw marks, facing -Y."""
    rnd = random.Random(580)
    column(mb, (0, 0, -0.2), 1.25, 4.2, 6, lambda i, k: "cliff" if k % 2 else "cliff_dark", "cliff",
           top_radius=0.55, lean=(0.2, 0.15), phase=0.3)
    del rnd
    for i in range(3):
        x = -0.4 + i * 0.32
        # Just off the slab's front face (it narrows and leans back as it rises).
        top = V((x + 0.22, -0.62, 2.9 - 0.1 * i))
        bot = V((x - 0.12, -0.88, 1.5 - 0.1 * i))
        side = V((0.06, 0.0, 0.0))
        mb.face_out([mb.vert(top + side, {}), mb.vert(top - side, {}), mb.vert(bot - side * 0.5, {}), mb.vert(bot + side * 0.5, {})],
                    "ochre_red", V((0, -1, 0)))


def standing_stone(mb: MeshBuilder) -> None:
    rnd = random.Random(590)
    column(mb, (0, 0, -0.2), 0.85, 2.9, 5, lambda i, k: "cliff" if k % 2 else "cliff_dark", "cliff_dark",
           top_radius=0.3, lean=(0.15, -0.1), phase=rnd.uniform(0, 1))
    blob(mb, (0.6, 0.4, 0.1), (0.5, 0.45, 0.4), by_height("cliff", "cliff_dark", (0.6, 0.4, 0.1)), 591, segs=6, rings=3)


def cliff_rock(mb: MeshBuilder, seed: int) -> None:
    rnd = random.Random(seed)
    lumps = [((0, 0, 1.6), (2.4, 2.0, 2.2)), ((1.4, -0.6, 0.8), (1.5, 1.3, 1.3)), ((-1.5, -0.4, 0.9), (1.4, 1.4, 1.4))]
    for i, (c, r) in enumerate(lumps):
        blob(mb, c, r, moss_top("cliff", "cliff_dark", "moss", c, c[2] + r[2] * 0.75), seed + i, segs=7, rings=4,
             jitter=0.2, bottom=-0.6)
    del rnd


MODELS = [
    ("stash_cave", stash_cave),
    ("grugs_cave__wall_west", lambda mb: grugs_wall(mb, 510)),
    ("grugs_cave__wall_east", lambda mb: grugs_wall(mb, 515)),
    ("grugs_cave__roof", grugs_roof),
    ("grugs_cave__back", grugs_back),
    ("grugs_cave__bed", grugs_bed),
    ("tent", tent),
    ("drying_rack", drying_rack),
    ("log_seat", log_seat),
    ("lair_nest", lair_nest),
    ("bones", bones),
    ("claw_stone", claw_stone),
    ("standing_stone", standing_stone),
    ("cliff_rock_a", lambda mb: cliff_rock(mb, 600)),
    ("cliff_rock_b", lambda mb: cliff_rock(mb, 610)),
]


def main() -> None:
    out = Path(udg.arg_value("--out", str(udg.REPO / "client" / "assets" / "models" / "landmarks.glb")))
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
        p = Path(preview)
        props.render_row(p, "landmarks-camp.png", 4.0, 14.0, height=1.0, only=["stash_cave", "tent", "drying_rack", "log_seat"], pitch=25.0, yaw=0.0)
        props.render_row(p, "landmarks-lair.png", 6.0, 22.0, height=1.5,
                         only=["lair_nest", "claw_stone", "standing_stone", "bones", "cliff_rock_a", "cliff_rock_b"], pitch=30.0, yaw=0.0)
        props.render_row(p, "landmarks-grug.png", 0.0, 44.0, height=4.0,
                         only=["grugs_cave__wall_west", "grugs_cave__wall_east", "grugs_cave__roof", "grugs_cave__bed"],
                         pitch=20.0, yaw=-20.0, size=(1200, 800),
                         positions={"grugs_cave__wall_west": (-9.5, 0, 0), "grugs_cave__wall_east": (9.5, 0, 0),
                                    "grugs_cave__roof": (0, 0, 5.33), "grugs_cave__bed": (0, 5, -5.5)})
    udg.export_glb(out, SCRIPT, INPUTS)


main()
