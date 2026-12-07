"""Items: what the caveman holds and what lies on the ground (docs/design/art.md#items).

Run by tools/build-models.py in headless Blender; writes client/assets/models/items.glb with:
- held__<item id>: each weapon and tool, under an empty named for the hand that holds it
  (main_hand or off_hand). It's built in the hand's grip space: the origin is the middle of his
  fist and, as he stands, +Y (Blender; Godot's -Z) points forward out of the fist, +Z up and +X to
  his right. The client merges it into the caveman's one mesh, bound to that hand
  (client/entities/player/caveman.gd).
- ground__<item id>: every item as it lies on the ground, its origin under its middle on the
  ground. A held item's ground model is its held mesh laid flat.

One shape per kind of item (club, spear, dagger, slingshot, staff, axe, pick, shovel, fishing
spear, ...), coloured by its tier's material or wood from the palette (materials.png): not one
model per item. The table ITEMS says what each item is; a GUT test checks every item in
data/items.json has its models.
"""

import math
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))

import udg_blender as udg  # noqa: E402
from mathutils import Matrix, Vector  # noqa: E402
from udg_blender import MeshBuilder, Section  # noqa: E402

SCRIPT = Path(__file__).resolve()
V = Vector
NONE: dict = {}

# --- Tiers (materials.png; the colours are the palette's) ---------------------------------------

# A stone or bone: (main colour, second colour: chipped faces, cortex, speckle or glint).
MATERIALS = {
    "stone": ("stone", "stone_light"),
    "bone": ("bone", "bone_shade"),
    "flint": ("flint", "flint_cortex"),
    "granite": ("granite", "granite_grey"),
    "basalt": ("basalt", "basalt_light"),
    "obsidian": ("obsidian", "obsidian_glint"),
}
# How much of a material shows its second colour.
ACCENT = {"stone": 0.3, "bone": 0.35, "flint": 0.25, "granite": 0.45, "basalt": 0.3, "obsidian": 0.2}
# A wood: (bark or staff colour, its accent: moss, knots or olive bark, its cut end).
WOODS = {
    "fern": ("fern_wood", "fern_moss", "fern_cut"),
    "hardwood": ("hardwood", "wood_dark", "hardwood_cut"),
    "pine": ("pine_wood", "wood", "pine_cut"),
    "hornbeam": ("hornbeam", "ginkgo_bark", "hornbeam_cut"),
    "ginkgo": ("ginkgo_wood", "ginkgo_bark", "ginkgo_cut"),
    "redwood": ("redwood", "wood_dark", "redwood_cut"),
}
WOOD_ACCENT = {"fern": 0.35, "hardwood": 0.2, "pine": 0.15, "hornbeam": 0.15, "ginkgo": 0.3, "redwood": 0.2}


def rnd(*v: float) -> float:
    """A fixed pseudo-random number in [0, 1) from coordinates (the same every build)."""
    x = math.sin(sum(a * k for a, k in zip(v, (12.9898, 78.233, 37.719, 19.19))) + 0.5) * 43758.5453
    return x - math.floor(x)


def speckle(main: str, accent: str, amount: float, salt: float = 0.0):
    """A cell function: each face is the accent colour with chance `amount`, by its position."""
    return lambda p: accent if rnd(p.x * 7.0 + salt, p.y * 7.0, p.z * 7.0) < amount else main


def material_cells(m: str, salt: float = 0.0):
    main, accent = MATERIALS[m]
    return speckle(main, accent, ACCENT[m], salt)


# --- Shapes -------------------------------------------------------------------------------------

def rod(mb: MeshBuilder, a, b, r0: float, r1: float, cell, sides: int = 6, segs: int = 3,
        knobbly: float = 0.0, bend=(0.0, 0.0, 0.0), caps=(True, True), salt: float = 0.0) -> None:
    """A tapered stick from a to b, in segs pieces, a little uneven if knobbly, bowed by bend at
    its middle. cell is a colour or a function (segment, side) -> colour."""
    a, b = V(a), V(b)
    secs = []
    for i in range(segs + 1):
        t = i / segs
        c = a.lerp(b, t) + V(bend) * math.sin(math.pi * t)
        r = r0 + (r1 - r0) * t
        if knobbly and 0 < i < segs:
            r *= 1.0 + knobbly * (rnd(i, salt, 1.0) - 0.4)
        secs.append(Section(c, r, r, NONE))
    udg.tube(mb, secs, sides, cell, cap_start=caps[0], cap_end=caps[1], ref=(0, 0, 1),
             phase=math.radians(180.0 / sides))


def wrap(mb: MeshBuilder, c, axis, r: float, width: float = 0.03, cell: str = "sinew", sides: int = 6) -> None:
    """A sinew binding round a stick: a short band."""
    c, axis = V(c), V(axis).normalized()
    udg.tube(mb, [Section(c - axis * width / 2, r, r, NONE), Section(c + axis * width / 2, r, r, NONE)],
             sides, cell, cap_start=False, cap_end=False, ref=(0, 0, 1), phase=math.radians(180.0 / sides))


def lump(mb: MeshBuilder, c, r, cell, segs: int = 6, rings: int = 4, rough: float = 0.18,
         salt: float = 0.0, deform=None) -> None:
    """A faceted stone: an ellipsoid with its vertices pushed in and out a little."""
    c = V(c)

    def shape(p: Vector) -> Vector:
        d = p - c
        k = 1.0 + rough * (rnd(round(d.x, 3) * 31 + salt, round(d.y, 3) * 17, round(d.z, 3) * 23) - 0.5)
        q = c + d * k
        return deform(q) if deform else q

    udg.ellipsoid(mb, c, r, segs, rings, NONE, cell, deform=shape, phase=math.radians(15))


def blade(mb: MeshBuilder, base, tip, width: float, thick: float, cell, widest: float = 0.38,
          across=(1.0, 0.0, 0.0)) -> None:
    """A knapped leaf-shaped point from base to tip: widest `widest` of the way up, flat
    across `across`."""
    base, tip = V(base), V(tip)
    axis = (tip - base).normalized()
    u = V(across)
    u = (u - axis * axis.dot(u)).normalized()
    v = axis.cross(u)
    mid = base.lerp(tip, widest)
    upper = base.lerp(tip, widest + (1.0 - widest) * 0.5)
    rings = [[mid + u * width, mid + v * thick, mid - u * width, mid - v * thick],
             [upper + u * width * 0.6, upper + v * thick * 0.8, upper - u * width * 0.6, upper - v * thick * 0.8]]
    ids = [[mb.vert(p, NONE) for p in ring] for ring in rings]
    b = mb.vert(base, NONE)
    t = mb.vert(tip, NONE)
    cell_of = cell if callable(cell) else (lambda p: cell)
    centre = base.lerp(tip, 0.5)
    for k in range(4):
        k2 = (k + 1) % 4
        tri = [b, ids[0][k2], ids[0][k]]
        mb.face(tri, cell_of(_mid(mb, tri)), centre)
        quad = [ids[0][k], ids[0][k2], ids[1][k2], ids[1][k]]
        mb.face(quad, cell_of(_mid(mb, quad)), centre)
        tri = [ids[1][k], ids[1][k2], t]
        mb.face(tri, cell_of(_mid(mb, tri)), centre)


def _mid(mb: MeshBuilder, idx) -> Vector:
    return sum((mb.verts[i] for i in idx), V()) / len(idx)


def curved(mb: MeshBuilder, base, direction, length: float, r: float, curl, cell, sides: int = 5,
           segs: int = 3, tip_r: float = 0.002) -> None:
    """A curved horn or tooth: from base along direction, curling towards curl, to a point."""
    base, d, k = V(base), V(direction).normalized(), V(curl)
    secs = []
    for i in range(segs + 1):
        t = i / segs
        c = base + d * length * t + k * (length * t * t)
        secs.append(Section(c, r + (tip_r - r) * t, r + (tip_r - r) * t, NONE))
    udg.tube(mb, secs, sides, cell, cap_start=True, cap_end=False, ref=(1, 0, 0))


def slab(mb: MeshBuilder, outline, thickness: float, cell, back=None, z: float = 0.0) -> None:
    """A flat plate lying on the ground: outline (x, y) points, its top at z + thickness."""
    pts = [V((x, y, z + thickness)) for x, y in outline]
    udg.slab(mb, pts, thickness, V((0, 0, 1)), lambda p: NONE, cell, back_cell=back)


# --- Held items (grip space: +Y forward from the fist as he stands, +Z up) ----------------------

def handle(mb: MeshBuilder, lo: float, hi: float, cell: str = "wood", r: float = 0.026, salt: float = 0.0) -> None:
    rod(mb, (0, lo, 0), (0, hi, 0), r * 1.15, r, cell, sides=6, segs=3, knobbly=0.25, salt=salt)


def club(mb: MeshBuilder, m: str) -> None:
    """A wooden handle with a stone head lashed on (stone, granite, basalt and obsidian)."""
    handle(mb, -0.12, 0.42, salt=1.0)
    lump(mb, (0, 0.46, 0.0), (0.085, 0.12, 0.085), material_cells(m, 3.0), segs=6, rings=4, salt=2.0)
    wrap(mb, (0, 0.335, 0), (0, 1, 0), 0.04, 0.035)
    if m == "obsidian":
        wrap(mb, (0, 0.29, 0), (0, 1, 0), 0.034, 0.02, "gold_band")


def bone_club(mb: MeshBuilder) -> None:
    """A big femur: a thick bone with knuckles at both ends."""
    rod(mb, (0, -0.08, 0), (0, 0.46, 0), 0.032, 0.042, lambda i, k: "bone_shade" if k % 3 == 0 else "bone",
        sides=6, segs=3, knobbly=0.1)
    for x in (-0.04, 0.04):
        udg.ellipsoid(mb, V((x, 0.52, 0.0)), (0.055, 0.06, 0.055), 6, 3, NONE, "bone", phase=math.radians(30))
    udg.ellipsoid(mb, V((0, -0.1, 0)), (0.045, 0.04, 0.045), 6, 3, NONE, "bone_shade")


def hardwood_bone_club(mb: MeshBuilder) -> None:
    """A heavy hardwood club, thick at the end, with bone spikes driven in."""
    rod(mb, (0, -0.12, 0), (0, 0.22, 0), 0.03, 0.038, "hardwood", sides=6, segs=2)
    udg.ellipsoid(mb, V((0, 0.4, 0)), (0.07, 0.2, 0.07), 6, 4, NONE,
                  speckle("hardwood", "wood_dark", 0.25), phase=math.radians(30))
    for i, (x, z, y) in enumerate(((0.06, 0.03, 0.42), (-0.05, 0.05, 0.47), (0.0, -0.07, 0.38), (0.02, 0.06, 0.33))):
        b = V((x * 0.9, y, z * 0.9))
        udg.spike(mb, b, b + V((x, 0.02, z)).normalized() * 0.07 + V((0, 0.01, 0)), 0.016, 4, NONE,
                  ("bone", "bone_shade")[i % 2])


def spear(mb: MeshBuilder, head: str | None, shaft: str = "wood", length: float = 0.92) -> None:
    """A long shaft, held a third of the way up, with a knapped head lashed on (or, with no
    head, a sharpened, fire-hardened point)."""
    rod(mb, (0, -0.8, 0), (0, length, 0), 0.022, 0.019, shaft, sides=5, segs=4, knobbly=0.15,
        bend=(0.008, 0, 0.006), caps=(True, head is not None))
    if head is None:
        udg.spike(mb, V((0, length, 0)), V((0, length + 0.17, 0)), 0.021, 5, NONE, "wood_dark",
                  ref=(0, 0, 1), phase=math.radians(36))
        wrap(mb, (0, length - 0.05, 0), (0, 1, 0), 0.025, 0.03)
        return
    cells = "bone" if head == "bone" else material_cells(head, 5.0)
    blade(mb, (0, length - 0.03, 0), (0, length + 0.24, 0), 0.05, 0.018, cells)
    wrap(mb, (0, length - 0.02, 0), (0, 1, 0), 0.028, 0.045)


def fishing_spear(mb: MeshBuilder, head: str | None) -> None:
    """A thin spear with a barbed point."""
    top = 0.86
    rod(mb, (0, -0.78, 0), (0, top, 0), 0.018, 0.016, "wood", sides=5, segs=3, knobbly=0.12,
        bend=(0.006, 0, 0.0))
    main, accent = ("wood_dark", "wood") if head is None else (
        ("bone", "bone_shade") if head == "bone" else MATERIALS[head])
    udg.spike(mb, V((0, top - 0.01, 0)), V((0, top + 0.21, 0)), 0.022, 4, NONE, main, ref=(0, 0, 1),
              phase=math.radians(45), tip_cell=accent)
    udg.spike(mb, V((0, top + 0.09, 0.008)), V((0, top + 0.03, 0.05)), 0.012, 3, NONE, main, ref=(1, 0, 0))
    wrap(mb, (0, top - 0.01, 0), (0, 1, 0), 0.022, 0.03)


def dagger(mb: MeshBuilder) -> None:
    """A bone handle bound with sinew, and a big curved tooth for its blade."""
    rod(mb, (0, -0.07, 0), (0, 0.07, 0), 0.026, 0.024, "bone", sides=6, segs=1)
    udg.ellipsoid(mb, V((0, -0.085, 0)), (0.034, 0.026, 0.034), 6, 2, NONE, "bone_shade")
    wrap(mb, (0, 0.055, 0), (0, 1, 0), 0.03, 0.04)
    curved(mb, V((0, 0.07, 0)), (0, 1, 0), 0.24, 0.03, (0, 0, 0.12), "bone", sides=5, segs=3)


def slingshot(mb: MeshBuilder, wood: str) -> None:
    """A forked stick (held in his left hand, its fork forward) with a hide pouch on a band."""
    bark, accent, _cut = WOODS[wood]
    cells = lambda i, k: accent if (i + k) % 4 == 0 and WOOD_ACCENT[wood] > 0.18 else bark  # noqa: E731
    rod(mb, (0, -0.1, 0), (0, 0.1, 0), 0.026, 0.024, cells, sides=6, segs=2)
    for x in (-1.0, 1.0):
        tip = V((0.075 * x, 0.24, 0))
        rod(mb, (0, 0.09, 0), tip, 0.022, 0.018, bark, sides=5, segs=1, caps=(False, True))
        wrap(mb, tip - V((0.01 * x, 0.02, 0)), (0.3 * x, 1, 0), 0.023, 0.025)
    # The band, sagging back towards him, and its pouch.
    pts = [V((-0.075, 0.23, 0)), V((-0.035, 0.18, 0)), V((0.035, 0.18, 0)), V((0.075, 0.23, 0))]
    for a, b in zip(pts, pts[1:]):
        rod(mb, a, b, 0.006, 0.006, "sinew", sides=3, segs=1, caps=(False, False))
    udg.ellipsoid(mb, V((0, 0.175, 0)), (0.04, 0.012, 0.022), 5, 2, NONE, "hide")


def staff(mb: MeshBuilder, wood: str) -> None:
    """A tall knobbly staff, its top in the wood's own style (tiers.png)."""
    bark, accent, _cut = WOODS[wood]
    amount = WOOD_ACCENT[wood]
    cells = lambda i, k: accent if rnd(i, k, len(wood)) < amount else bark  # noqa: E731
    top = 0.84
    rod(mb, (0, -0.8, 0), (0, top, 0), 0.026, 0.03, cells, sides=6, segs=4, knobbly=0.3,
        bend=(0.012, 0, -0.01), salt=len(wood))
    wrap(mb, (0, top - 0.1, 0), (0, 1, 0), 0.036, 0.035)
    if wood in ("fern", "ginkgo"):
        # A forked top: a short branch off to one side.
        rod(mb, (0, top - 0.04, 0), (0.06, top + 0.1, 0.0), 0.022, 0.016, bark, sides=5, segs=1, caps=(False, True))
        udg.ellipsoid(mb, V((-0.005, top + 0.03, 0)), (0.032, 0.05, 0.032), 5, 3, NONE, bark)
        if wood == "ginkgo":
            # A ginkgo leaf on the branch.
            for k, a in enumerate((-30.0, 30.0)):
                r = math.radians(a)
                udg.ellipsoid(mb, V((0.1 + math.sin(r) * 0.05, top + 0.15 + math.cos(r) * 0.02, 0.0)),
                              (0.045, 0.035, 0.008), 6, 2, NONE, "ginkgo_leaf")
        return
    udg.ellipsoid(mb, V((0, top + 0.04, 0)), (0.05, 0.06, 0.05), 6, 3, NONE, cells(0, 1) if wood != "pine" else bark,
                  phase=math.radians(30))
    if wood == "pine":
        rod(mb, (0.02, top - 0.3, 0), (0.06, top - 0.26, 0.0), 0.014, 0.01, bark, sides=4, segs=1, caps=(False, True))
    if wood == "redwood":
        # A pale crystal held in the knob.
        for k, (x, z) in enumerate(((0.0, 0.0), (0.025, 0.02), (-0.02, -0.02))):
            b = V((x, top + 0.07, z))
            udg.spike(mb, b, b + V((x * 1.2, 0.085 - k * 0.015, z * 1.2)), 0.026, 4, NONE,
                      ("pearl", "bone")[k % 2])


def raptors_eye_staff(mb: MeshBuilder) -> None:
    """The unique staff: a pale bone shaft with two horns cradling the raptor's eye."""
    top = 0.82
    rod(mb, (0, -0.8, 0), (0, top, 0), 0.028, 0.032, lambda i, k: "bone_shade" if (i + k) % 4 == 0 else "bone",
        sides=6, segs=4, knobbly=0.25, bend=(0.02, 0, 0.01), salt=7.0)
    wrap(mb, (0, top - 0.06, 0), (0, 1, 0), 0.04, 0.05)
    for x in (-1.0, 1.0):
        curved(mb, V((0.03 * x, top, 0)), (0.6 * x, 1, 0), 0.16, 0.024, (-0.5 * x, 0.2, 0), "bone",
               sides=5, segs=3)
    eye = V((0, top + 0.09, 0))
    udg.ellipsoid(mb, eye, (0.062, 0.062, 0.062), 8, 4, NONE, "raptor_eye", phase=math.radians(22.5))
    for z in (-1.0, 1.0):
        udg.ellipsoid(mb, eye + V((0, 0, 0.058 * z)), (0.011, 0.04, 0.008), 4, 2, NONE, "eye")


def axe(mb: MeshBuilder, m: str) -> None:
    """A handle with a knapped head lashed on near its top, its edge down as he stands (the
    edge leads when he swings it down)."""
    handle(mb, -0.17, 0.42, salt=2.0)
    cells = material_cells(m, 7.0)
    c = V((0, 0.34, -0.06))

    def wedge(p: Vector) -> Vector:
        # Thin towards the edge (-Z), and a little fan-shaped.
        f = max(0.0, (c.z - p.z) / 0.1)
        return V((c.x + (p.x - c.x) * (1.0 - 0.75 * f), c.y + (p.y - c.y) * (1.0 + 0.25 * f), p.z))

    lump(mb, c, (0.035, 0.07, 0.11), cells, segs=6, rings=4, rough=0.12, salt=4.0, deform=wedge)
    wrap(mb, (0, 0.3, 0), (0, 1, 0), 0.036, 0.03)
    wrap(mb, (0, 0.38, 0), (0, 1, 0), 0.034, 0.025)
    if m == "obsidian":
        wrap(mb, (0, 0.25, 0), (0, 1, 0), 0.032, 0.02, "gold_band")


def pick(mb: MeshBuilder, m: str) -> None:
    """A handle with a two-pointed head across its top."""
    handle(mb, -0.17, 0.42, salt=3.0)
    main, accent = MATERIALS[m]
    for z, cell in ((1.0, main), (-1.0, accent if ACCENT[m] > 0.28 else main)):
        udg.spike(mb, V((0, 0.37, 0.02 * z)), V((0, 0.35, 0.22 * z)), 0.034, 4, NONE, cell,
                  ref=(1, 0, 0), flat=0.75, phase=math.radians(45))
    lump(mb, (0, 0.37, 0), (0.04, 0.045, 0.045), material_cells(m, 9.0), segs=5, rings=3, rough=0.1)
    wrap(mb, (0, 0.33, 0), (0, 1, 0), 0.034, 0.03)


def shovel(mb: MeshBuilder, m: str) -> None:
    """A long handle held near its top, a flat knapped blade at its far end (below his fist as
    he carries it upright)."""
    rod(mb, (0, 0.2, 0), (0, -0.6, 0), 0.026, 0.024, "wood", sides=6, segs=3, knobbly=0.2, salt=4.0)
    udg.ellipsoid(mb, V((0, 0.215, 0)), (0.034, 0.03, 0.034), 6, 2, NONE, "wood_dark")
    outline = [(-0.085, -0.6), (0.085, -0.6), (0.1, -0.74), (0.0, -0.86), (-0.1, -0.74)]
    pts = [V((x, y, 0.014)) for x, y in outline]
    udg.slab(mb, pts, 0.028, V((0, 0, 1)), lambda p: NONE, material_cells(m, 11.0)(V((0, 0, 0))),
             back_cell=MATERIALS[m][1] if ACCENT[m] > 0.28 else MATERIALS[m][0])
    wrap(mb, (0, -0.57, 0), (0, 1, 0), 0.034, 0.05)


def tool(kind: str, m: str):
    return {"axe": axe, "pick": pick, "shovel": shovel}[kind], m


# Every held item: id -> (hand, kind, builder). The kind decides how he carries it and how it's
# laid on the ground (GROUND_LAY). Tiers come from the id's first word.
HELD: dict = {}
for m in ("stone", "bone", "flint", "granite", "basalt", "obsidian"):
    for kind in ("axe", "pick", "shovel"):
        HELD[f"{m}_{kind}"] = ("main_hand", kind, (lambda mb, k=kind, m=m: {"axe": axe, "pick": pick, "shovel": shovel}[k](mb, m)))
    HELD[f"{m}_fishing_spear"] = ("main_hand", "fishing_spear", lambda mb, m=m: fishing_spear(mb, m))
HELD["wooden_fishing_spear"] = ("main_hand", "fishing_spear", lambda mb: fishing_spear(mb, None))
del HELD["stone_fishing_spear"]
for m in ("stone", "granite", "basalt", "obsidian"):
    HELD[f"{m}_club"] = ("main_hand", "club", lambda mb, m=m: club(mb, m))
HELD["bone_club"] = ("main_hand", "club", bone_club)
HELD["hardwood_bone_club"] = ("main_hand", "club", hardwood_bone_club)
for m in ("flint", "granite", "basalt", "obsidian"):
    HELD[f"{m}_spear"] = ("main_hand", "spear", lambda mb, m=m: spear(mb, m))
HELD["wooden_spear"] = ("main_hand", "spear", lambda mb: spear(mb, None))
HELD["hardwood_bone_spear"] = ("main_hand", "spear", lambda mb: spear(mb, "bone", "hardwood"))
HELD["sharp_tooth_dagger"] = ("main_hand", "dagger", dagger)
for w in WOODS:
    HELD[f"{w}_slingshot"] = ("off_hand", "slingshot", lambda mb, w=w: slingshot(mb, w))
    HELD[f"{w}_staff"] = ("main_hand", "staff", lambda mb, w=w: staff(mb, w))
HELD["raptors_eye_staff"] = ("main_hand", "staff", raptors_eye_staff)

# Kinds he carries upright (his forearm raised: the *_carry animations), so their length stands
# up beside him instead of sticking out in front.
UPRIGHT = ("spear", "staff", "fishing_spear", "shovel")

# How a held item lies on the ground: turned about its length (degrees) so its flat side is down.
GROUND_LAY = {"axe": 90.0, "pick": 90.0, "shovel": 0.0, "club": 0.0, "spear": 90.0,
              "fishing_spear": 90.0, "dagger": 90.0, "slingshot": 90.0, "staff": 0.0}


# --- Items on the ground (origin under the middle, on the ground; sized to read from the camera) --

def logs(mb: MeshBuilder, wood: str) -> None:
    """A bundle of three logs: bark round the sides, the cut end showing its rings."""
    bark, accent, cut = WOODS[wood]
    amount = WOOD_ACCENT[wood]
    for k, (x, z, length) in enumerate(((-0.075, 0.07, 0.5), (0.075, 0.07, 0.46), (0.0, 0.19, 0.48))):
        secs = [Section((-length / 2, x, z), 0.072, 0.072, NONE), Section((length / 2, x, z), 0.072, 0.072, NONE)]
        rings = udg.tube(mb, secs, 7, lambda i, s, k=k: accent if rnd(k, s, len(wood)) < amount else bark,
                         cap_start=False, cap_end=False, ref=(0, 0, 1))
        for ring, sign in ((rings[0], -1.0), (rings[1], 1.0)):
            mb.face_out(list(ring), cut, V((sign, 0, 0)))


def rock(mb: MeshBuilder, m: str) -> None:
    """A chunk of the rock with a flake beside it (materials.png)."""
    cells = material_cells(m, 13.0)
    lump(mb, (0.0, 0.0, 0.1), (0.15, 0.12, 0.1), cells, segs=7, rings=4, rough=0.22, salt=len(m),
         deform=lambda p: V((p.x, p.y, max(p.z, 0.0))))
    blade(mb, V((0.16, -0.08, 0.015)), V((0.24, 0.07, 0.015)), 0.045, 0.012, cells, across=(0, 0, 1))


def bones_pile(mb: MeshBuilder) -> None:
    rod(mb, (-0.16, -0.05, 0.04), (0.14, 0.04, 0.04), 0.03, 0.03, "bone", sides=6, segs=1)
    for end in (V((-0.17, -0.05, 0.045)), V((0.15, 0.04, 0.045))):
        for dy in (-0.03, 0.03):
            udg.ellipsoid(mb, end + V((0, dy, 0)), (0.04, 0.035, 0.04), 5, 3, NONE, "bone")
    curved(mb, V((0.02, 0.12, 0.02)), (1, 0.4, 0), 0.16, 0.025, (0, -0.3, 0), "bone_shade", sides=4)


def tooth(mb: MeshBuilder, length: float, r: float) -> None:
    curved(mb, V((-length * 0.4, 0, r)), (1, 0, 0.0), length, r, (0, 0, 0.9 * length), "bone", sides=6, segs=3)
    udg.ellipsoid(mb, V((-length * 0.42, 0, r)), (r * 0.5, r, r), 6, 2, NONE, "bone_shade")


def raptors_eye(mb: MeshBuilder) -> None:
    udg.ellipsoid(mb, V((0, 0, 0.08)), (0.09, 0.09, 0.08), 8, 5, NONE, "raptor_eye",
                  deform=lambda p: V((p.x, p.y, max(p.z, 0.0))))
    udg.ellipsoid(mb, V((0, 0.0, 0.155)), (0.014, 0.06, 0.01), 4, 2, NONE, "eye")


def hide_pile(mb: MeshBuilder, cell: str, back: str, size=(0.22, 0.17), layers: int = 2) -> None:
    """Hide folded in layers, ragged at the edge."""
    w, d = size
    for k in range(layers):
        z = 0.035 * k
        s = 1.0 - 0.12 * k
        outline = []
        for i in range(10):
            t = 2.0 * math.pi * i / 10
            jag = 0.85 if i % 2 else 1.0
            outline.append((math.cos(t) * w * s * jag + 0.02 * k, math.sin(t) * d * s * jag - 0.015 * k))
        slab(mb, outline, 0.035, cell, back, z=z)


def fossil_fragment(mb: MeshBuilder) -> None:
    lump(mb, (0, 0, 0.05), (0.17, 0.13, 0.07), "sandstone", segs=7, rings=3, rough=0.2,
         deform=lambda p: V((p.x, p.y, min(max(p.z, 0.0), 0.1))))
    rod(mb, (-0.1, -0.02, 0.105), (0.1, 0.02, 0.105), 0.018, 0.015, "bone", sides=4, segs=1)
    for x, dy in ((-0.04, 0.06), (0.03, -0.06), (0.06, 0.05)):
        rod(mb, (x, 0.0, 0.105), (x + 0.02, dy, 0.105), 0.013, 0.01, "bone", sides=4, segs=1, caps=(False, True))


def ammonite(mb: MeshBuilder) -> None:
    """A spiral shell lying flat: ribs in two shades round a coil."""
    n = 14
    rings = []
    for i in range(n + 1):
        t = 2.0 * math.pi * 1.2 * i / n
        r = 0.035 + 0.13 * i / n
        thick = 0.025 + 0.05 * i / n
        c = V((math.cos(t) * r * 0.85, math.sin(t) * r * 0.85, thick))
        rings.append(Section(c, thick, thick, NONE))
    udg.tube(mb, rings, 5, lambda i, k: "ammonite_light" if i % 2 else "ammonite", ref=(0, 0, 1))


def fish(mb: MeshBuilder, body: str, belly: str, length: float = 0.42, lobed: bool = False) -> None:
    """A lungfish (or, lobed, a coelacanth) lying on its side."""
    h = length * 0.22
    secs = []
    for t, r in ((0.0, 0.18), (0.12, 0.75), (0.35, 1.0), (0.65, 0.75), (0.9, 0.3), (1.0, 0.12)):
        secs.append(Section((0, -length / 2 + length * t, h * 0.55), h * 0.45 * r, h * 0.55 * r, NONE))
    udg.tube(mb, secs, 6, lambda i, k: belly if k in (4,) else body, ref=(0, 0, 1))
    # The tail fin and the fins on top and below.
    tail = V((0, length / 2, h * 0.55))
    slab(mb, [(0, length / 2 - 0.02), (0.06, length / 2 + 0.09), (-0.06, length / 2 + 0.09)], 0.012, belly,
         z=h * 0.5)
    for side in (1.0, -1.0):
        b = V((side * h * 0.35, -length * 0.15, h * 0.3))
        udg.spike(mb, b, b + V((side * 0.07, 0.05, -0.02)), 0.025, 3, NONE, belly, ref=(0, 0, 1), flat=0.4)
        if lobed:
            b2 = V((side * h * 0.35, length * 0.15, h * 0.35))
            udg.spike(mb, b2, b2 + V((side * 0.06, 0.06, -0.02)), 0.022, 3, NONE, belly, ref=(0, 0, 1), flat=0.5)
    # An eye on the upper side.
    udg.ellipsoid(mb, V((0, -length * 0.38, h * 0.55 + h * 0.36)), (0.011, 0.011, 0.006), 4, 2, NONE, "eye")
    del tail


def horsetail(mb: MeshBuilder) -> None:
    for k, (x, a) in enumerate(((-0.05, -8.0), (0.0, 4.0), (0.05, 12.0), (0.02, -2.0))):
        r = math.radians(a)
        z = 0.025 if k < 3 else 0.06
        d = V((math.sin(r), math.cos(r), 0)) * 0.2
        c = V((x, 0, z))
        rod(mb, c - d, c + d, 0.018, 0.016, lambda i, s: "pine" if i % 2 else "horsetail", sides=5, segs=3)
    wrap(mb, (0.0, 0.0, 0.035), (0, 1, 0), 0.07, 0.03, sides=6)


def ginkgo_leaves(mb: MeshBuilder) -> None:
    for x, y, a in ((-0.07, 0.0, -20.0), (0.08, 0.04, 25.0)):
        r = math.radians(a)
        fan = [(0.0, 0.0)]
        for i in range(6):
            t = math.radians(-55.0 + 110.0 * i / 5) + r
            rr = 0.13 if i % 5 else 0.11
            fan.append((math.sin(t) * rr, math.cos(t) * rr * 0.8 + (0.01 if i in (2, 3) else 0.0)))
        slab(mb, [(x + px, y + py) for px, py in fan], 0.012, "ginkgo_leaf", "fern_moss")
        rod(mb, (x, y, 0.01), (x - math.sin(r) * 0.09, y - 0.09, 0.01), 0.006, 0.005, "fern_moss", sides=3, segs=1)


def magnolia(mb: MeshBuilder) -> None:
    for i in range(6):
        t = 2.0 * math.pi * i / 6
        b = V((math.cos(t) * 0.02, math.sin(t) * 0.02, 0.04))
        tip = V((math.cos(t) * 0.15, math.sin(t) * 0.15, 0.08 if i % 2 else 0.05))
        udg.spike(mb, b, tip, 0.05, 4, NONE, "magnolia", ref=(0, 0, 1), flat=0.35, phase=0.0)
    udg.ellipsoid(mb, V((0, 0, 0.06)), (0.035, 0.035, 0.035), 6, 3, NONE, "magnolia_centre")


def tonic(mb: MeshBuilder, colour: str) -> None:
    """A clay pot of tonic with a leaf tied over its mouth."""
    udg.ellipsoid(mb, V((0, 0, 0.1)), (0.1, 0.1, 0.1), 8, 4, NONE, colour, phase=math.radians(22.5),
                  deform=lambda p: V((p.x, p.y, max(p.z, 0.01))))
    udg.ellipsoid(mb, V((0, 0, 0.19)), (0.08, 0.08, 0.035), 7, 2, NONE, "leaf")
    wrap(mb, (0, 0, 0.175), (0, 0, 1), 0.07, 0.02, sides=7)


def shells_pile(mb: MeshBuilder) -> None:
    for c, s in ((V((-0.06, 0.0, 0.02)), 1.0), (V((0.07, 0.05, 0.02)), 0.8)):
        udg.ellipsoid(mb, c, (0.075 * s, 0.065 * s, 0.022 * s), 7, 2, NONE,
                      lambda p, c=c: "shell_dark" if int((math.atan2(p.y - c.y, p.x - c.x) + 4.0) * 2.2) % 2 else "shell",
                      phase=math.radians(10))
    udg.spike(mb, V((0.02, -0.08, 0.03)), V((0.14, -0.1, 0.03)), 0.035, 5, NONE, "bone", ref=(0, 0, 1),
              tip_cell="shell")


def shot_pile(mb: MeshBuilder, m: str) -> None:
    cells = material_cells(m, 17.0)
    for k, (x, y, z) in enumerate(((-0.05, -0.03, 0.04), (0.05, -0.03, 0.04), (0.0, 0.055, 0.04), (0.0, 0.0, 0.1))):
        lump(mb, (x * 1.3, y * 1.3, z * 1.3), (0.06, 0.06, 0.056), cells, segs=6, rings=3, rough=0.12, salt=k)


def charm(mb: MeshBuilder, kind: str) -> None:
    """A dark charm stone with a bone, shell or tooth charm bound to it."""
    lump(mb, (0, 0, 0.07), (0.1, 0.085, 0.075), "charm_stone", segs=6, rings=3, rough=0.2,
         deform=lambda p: V((p.x, p.y, max(p.z, 0.0))))
    if kind == "bone":
        rod(mb, (-0.09, -0.02, 0.14), (0.09, 0.02, 0.14), 0.02, 0.02, "bone", sides=4, segs=1)
    elif kind == "shell":
        udg.ellipsoid(mb, V((0, 0, 0.15)), (0.06, 0.052, 0.016), 6, 2, NONE, "shell")
    else:
        curved(mb, V((-0.08, 0, 0.14)), (1, 0, 0), 0.16, 0.024, (0, 0, 0.05), "bone", sides=4)
    wrap(mb, (0, 0, 0.08), (0, 1, 0), 0.095, 0.03, sides=6)
    rod(mb, (0, -0.08, 0.15), (0, -0.13, 0.21), 0.01, 0.01, "sinew", sides=3, segs=1)


def worn_tunic(mb: MeshBuilder) -> None:
    hide_pile(mb, "hide", "hide_dark", (0.2, 0.17), 2)
    rod(mb, (-0.2, 0.0, 0.075), (0.2, 0.0, 0.075), 0.018, 0.018, "pelt_dark", sides=4, segs=1)


def worn_leggings(mb: MeshBuilder) -> None:
    for x in (-0.06, 0.06):
        rod(mb, (x, 0.15, 0.04), (x * 1.6, -0.17, 0.04), 0.06, 0.05, "hide_dark", sides=6, segs=1)
    rod(mb, (-0.1, 0.17, 0.045), (0.1, 0.17, 0.045), 0.04, 0.04, "pelt_dark", sides=5, segs=1)


def worn_loincloth(mb: MeshBuilder) -> None:
    hide_pile(mb, "pelt", "pelt_dark", (0.19, 0.14), 2)
    rod(mb, (-0.19, -0.02, 0.07), (0.19, 0.02, 0.07), 0.016, 0.016, "pelt_dark", sides=4, segs=1)


def worn_cap(mb: MeshBuilder) -> None:
    udg.ellipsoid(mb, V((0, 0, 0.0)), (0.13, 0.13, 0.11), 10, 3, NONE,
                  lambda p: "hide_light" if int((math.atan2(p.y, p.x) + 4.0) * 1.6) % 2 else "hide",
                  top=1.0, bottom=0.0)
    for i, a in enumerate((-40.0, 0.0, 40.0)):
        r = math.radians(a)
        b = V((0, 0.09, 0.06))
        udg.spike(mb, b, b + V((math.sin(r) * 0.08, 0.02, math.cos(r) * 0.09)), 0.028, 4, NONE,
                  ("bone", "bone_shade")[i % 2], ref=(1, 0, 0), flat=0.35, phase=0.0)


def worn_gloves(mb: MeshBuilder) -> None:
    for x, a in ((-0.08, 15.0), (0.08, -15.0)):
        udg.ellipsoid(mb, V((x, 0.02, 0.04)), (0.065, 0.1, 0.04), 6, 3, NONE, "hide")
        udg.spike(mb, V((x - 0.04 * math.copysign(1, x), 0.04, 0.04)), V((x - 0.1 * math.copysign(1, x), 0.08, 0.04)),
                  0.025, 4, NONE, "hide", ref=(0, 0, 1))
        wrap(mb, (x, -0.08, 0.04), (0, 1, 0), 0.05, 0.03)
        del a


def worn_boots(mb: MeshBuilder) -> None:
    for x in (-0.08, 0.08):
        udg.ellipsoid(mb, V((x, 0.04, 0.0)), (0.065, 0.12, 0.06), 6, 3, NONE, "hide", top=1.0, bottom=0.0)
        rod(mb, (x, -0.03, 0.02), (x, -0.03, 0.17), 0.055, 0.06, lambda i, k: "hide", sides=6, segs=1)
        wrap(mb, (x, -0.03, 0.08), (0, 0, 1), 0.062, 0.02)


def worn_cape(mb: MeshBuilder) -> None:
    hide_pile(mb, "fur", "fur_dark", (0.24, 0.19), 2)
    for i in range(7):
        t = 2.0 * math.pi * i / 7
        b = V((math.cos(t) * 0.1, math.sin(t) * 0.08, 0.07))
        udg.spike(mb, b, b + V((math.cos(t) * 0.12, math.sin(t) * 0.1, 0.03)), 0.05, 4, NONE,
                  ("fur", "fur_dark")[i % 2], ref=(0, 0, 1), flat=0.5)


def worn_necklace(mb: MeshBuilder, charm_cell: str, teeth: bool) -> None:
    n = 10
    pts = [V((math.cos(2 * math.pi * i / n) * 0.13, math.sin(2 * math.pi * i / n) * 0.11, 0.012)) for i in range(n)]
    for a, b in zip(pts, pts[1:] + pts[:1]):
        rod(mb, a, b, 0.009, 0.009, "pelt_dark", sides=3, segs=1, caps=(False, False))
    for k, deg in enumerate((-60, -30, 0, 30, 60)):
        t = math.radians(deg - 90)
        b = V((math.cos(t) * 0.13, math.sin(t) * 0.11, 0.015))
        out = V((math.cos(t), math.sin(t), 0))
        if teeth:
            udg.spike(mb, b, b + out * (0.07 if deg == 0 else 0.05), 0.02, 4, NONE, charm_cell, ref=(0, 0, 1))
        else:
            udg.ellipsoid(mb, b + out * 0.02, (0.03, 0.03, 0.012), 6, 2, NONE, charm_cell)


def worn_ring(mb: MeshBuilder) -> None:
    rings = []
    for i in range(9):
        t = 2.0 * math.pi * i / 8
        rings.append(Section((math.cos(t) * 0.06, math.sin(t) * 0.06, 0.03), 0.024, 0.03, NONE))
    udg.tube(mb, rings, 4, lambda i, k: "pearl" if (i + k) % 3 else "shell", cap_start=False, cap_end=False,
             ref=(0, 0, 1), phase=math.radians(45))


GROUND = {
    "shells": shells_pile,
    "logs": lambda mb: logs(mb, "fern"),
    "bones": bones_pile,
    "small_tooth": lambda mb: tooth(mb, 0.17, 0.04),
    "razor_sharp_tooth": lambda mb: tooth(mb, 0.27, 0.05),
    "raptors_eye": raptors_eye,
    "protoceratops_hide": lambda mb: hide_pile(mb, "proto_hide", "hide", (0.22, 0.17), 3),
    "fossil_fragment": fossil_fragment,
    "ammonite_fossil": ammonite,
    "raw_lungfish": lambda mb: fish(mb, "fish_raw", "fish_belly"),
    "lungfish": lambda mb: fish(mb, "fish_cooked", "pine_cut"),
    "raw_coelacanth": lambda mb: fish(mb, "basalt_light", "fish_belly", 0.52, True),
    "coelacanth": lambda mb: fish(mb, "fish_cooked", "pine_cut", 0.52, True),
    "burnt_fish": lambda mb: fish(mb, "fish_burnt", "flint"),
    "horsetail": horsetail,
    "ginkgo_leaf": ginkgo_leaves,
    "magnolia_flower": magnolia,
    "strength_tonic": lambda mb: tonic(mb, "tonic_red"),
    "defence_tonic": lambda mb: tonic(mb, "tonic_blue"),
    "battle_tonic": lambda mb: tonic(mb, "tonic_purple"),
    "bone_charm_stone": lambda mb: charm(mb, "bone"),
    "shell_charm_stone": lambda mb: charm(mb, "shell"),
    "tooth_charm_stone": lambda mb: charm(mb, "tooth"),
    "pelt_loincloth": worn_loincloth,
    "hide_tunic": worn_tunic,
    "hide_leggings": worn_leggings,
    "hide_cap": worn_cap,
    "hide_gloves": worn_gloves,
    "hide_boots": worn_boots,
    "fur_cape": worn_cape,
    "shell_necklace": lambda mb: worn_necklace(mb, "shell", False),
    "tooth_necklace": lambda mb: worn_necklace(mb, "bone", True),
    "shell_ring": worn_ring,
}
for w in ("hardwood", "pine", "hornbeam", "ginkgo", "redwood"):
    GROUND[f"{w}_logs"] = lambda mb, w=w: logs(mb, w)
for m in ("stone", "flint", "granite", "basalt", "obsidian"):
    GROUND[m] = lambda mb, m=m: rock(mb, m)
    GROUND[f"{m}_shot"] = lambda mb, m=m: shot_pile(mb, m)


# --- Build ----------------------------------------------------------------------------------------

def lay_flat(mb: MeshBuilder, kind: str) -> Matrix:
    """A held item's transform on the ground: lying along Y, turned so its flat side is down,
    centred over the origin with its lowest point on the ground."""
    rot = Matrix.Rotation(math.radians(GROUND_LAY[kind]), 4, "Y")
    pts = [rot @ v for v in mb.verts]
    lo = V((min(p.x for p in pts), min(p.y for p in pts), min(p.z for p in pts)))
    hi = V((max(p.x for p in pts), max(p.y for p in pts), max(p.z for p in pts)))
    centre = V(((lo.x + hi.x) / 2, (lo.y + hi.y) / 2, lo.z))
    return Matrix.Translation(-centre) @ rot


def main() -> None:
    import bpy

    out = Path(udg.arg_value("--out", str(udg.REPO / "client" / "assets" / "models" / "items.glb")))
    preview = udg.arg_value("--preview")
    udg.reset_scene()
    pal = udg.Palette()
    mat = udg.palette_material(udg.REPO / "client" / "assets" / "models" / "palette.png" if preview else None)
    hands = {}
    for name in ("main_hand", "off_hand"):
        e = bpy.data.objects.new(name, None)
        bpy.context.scene.collection.objects.link(e)
        hands[name] = e
    counts = {}
    held_objs = {}
    for item in sorted(HELD):
        hand, kind, fn = HELD[item]
        mb = MeshBuilder(f"held__{item}", pal)
        fn(mb)
        counts[mb.name] = mb.triangles()
        obj = mb.build_static(mat)
        obj.parent = hands[hand]
        if kind in UPRIGHT:
            # A node extra (Godot imports it as metadata): he carries it upright.
            obj["udg_carry"] = "upright"
        held_objs[item] = obj
        g = bpy.data.objects.new(f"ground__{item}", obj.data)
        g.matrix_world = lay_flat(mb, kind)
        bpy.context.scene.collection.objects.link(g)
    for item in sorted(GROUND):
        mb = MeshBuilder(f"ground__{item}", pal)
        GROUND[item](mb)
        counts[mb.name] = mb.triangles()
        mb.build_static(mat)
    for name in sorted(counts):
        print(f"udg: {name}: {counts[name]} triangles")
    udg.export_glb(out, SCRIPT, [])
    if preview:
        previews(Path(preview), held_objs)


# --- Previews (for looking at the work; nothing committed) --------------------------------------

def previews(out_dir: Path, held_objs: dict) -> None:
    """Renders the ground models in a grid, and the caveman (imported from caveman.glb) holding
    each kind of item through its animations."""
    import bpy

    out_dir.mkdir(parents=True, exist_ok=True)
    scene = bpy.context.scene
    for o in bpy.data.objects:
        if o.name.startswith("held__"):
            o.hide_render = True
    # Each ground model on its own, from the game camera's angle (about 40 degrees down), with a
    # 1 m square of ground for scale.
    grounds = sorted((o for o in bpy.data.objects if o.name.startswith("ground__")), key=lambda o: o.name)
    _render_setup(scene)
    cam = scene.camera
    floor_mb = MeshBuilder("floor", udg.Palette())
    pts = [V((-0.5, -0.5, -0.001)), V((0.5, -0.5, -0.001)), V((0.5, 0.5, -0.001)), V((-0.5, 0.5, -0.001))]
    floor_mb.face([floor_mb.vert(q, NONE) for q in pts], "grass_olive")
    floor = floor_mb.build_static(next(m for m in bpy.data.materials if m.name == "palette"))
    scene.render.resolution_x = scene.render.resolution_y = 240
    only = udg.arg_value("--ground", "")
    for o in grounds:
        o.hide_render = True
    for o in grounds:
        if only and o.name[len("ground__"):] not in only.split(","):
            continue
        o.hide_render = False
        cam.data.ortho_scale = 2.0 if o.name[8:] in HELD and HELD[o.name[8:]][1] in ("spear", "staff", "fishing_spear", "shovel") else 1.1
        cam.location = V((0, -5.0, 4.2))
        cam.rotation_euler = (V((0, 0, 0.05)) - cam.location).to_track_quat("-Z", "Y").to_euler()
        scene.render.filepath = str(out_dir / f"ground-{o.name[8:]}.png")
        bpy.ops.render.render(write_still=True)
        o.hide_render = True
    floor.hide_render = True
    # The caveman with items in his hands.
    bpy.ops.import_scene.gltf(filepath=str(udg.REPO / "client" / "assets" / "models" / "caveman.glb"))
    arm = next(o for o in bpy.data.objects if o.type == "ARMATURE")
    body_type = udg.arg_value("--body", "sturdy")
    show = {f"body__{body_type}", f"legs__{body_type}", f"hands__{body_type}", f"feet__{body_type}",
            f"hair__shaggy", f"beard__short", f"gear__pelt_loincloth__{body_type}"}
    palette_mat = next(m for m in bpy.data.materials if m.name == "palette")
    for o in bpy.data.objects:
        if o.type == "MESH" and not o.name.startswith(("held__", "ground__")):
            o.hide_render = o.name not in show
            o.data.materials.clear()
            o.data.materials.append(palette_mat)
    picks = {"club": "granite_club", "spear": "flint_spear", "dagger": "sharp_tooth_dagger",
             "slingshot": "pine_slingshot", "staff": "raptors_eye_staff", "axe": "flint_axe",
             "pick": "basalt_pick", "shovel": "granite_shovel", "fishing_spear": "bone_fishing_spear"}
    anims = {"club": ["idle", "walk", "run", "attack_club"], "spear": ["idle_carry", "walk_carry", "run_carry", "attack_spear"],
             "dagger": ["idle", "attack_dagger"], "slingshot": ["idle", "walk", "attack_slingshot"],
             "staff": ["idle_carry", "walk_carry", "attack_staff", "cast"], "axe": ["idle", "chop"],
             "pick": ["idle", "mine"], "shovel": ["idle_carry", "dig"], "fishing_spear": ["idle_carry", "fish"]}
    wanted = udg.arg_value("--kinds", ",".join(picks)).split(",")
    for kind in wanted:
        item = picks[kind]
        obj = held_objs[item]
        hand = HELD[item][0]
        if arm.animation_data:
            arm.animation_data.action = None
        for pb in arm.pose.bones:
            pb.rotation_quaternion = (1, 0, 0, 0)
            pb.rotation_euler = (0, 0, 0)
            pb.location = (0, 0, 0)
        bpy.context.view_layer.update()
        sock = f"socket_{hand}__{body_type}"
        bone = arm.pose.bones[sock]
        obj.parent = None
        obj.matrix_world = Matrix.Translation(arm.matrix_world @ arm.data.bones[sock].head_local)
        world = obj.matrix_world.copy()
        obj.parent = arm
        obj.parent_type = "BONE"
        obj.parent_bone = sock
        obj.matrix_world = world
        obj.hide_render = False
        del bone
        for anim in anims[kind]:
            act = bpy.data.actions.get(anim)
            arm.animation_data_create()
            arm.animation_data.action = act
            n = 6 if not anim.startswith("idle") else 1
            length = (act.frame_range[1] if act else 0)
            for k in range(n):
                f = round(length * k / max(n, 1)) if n > 1 else 0
                scene.frame_set(int(f))
                for yaw, tag in ((60.0, "q"), (-90.0, "s")) if not anim.startswith("idle") else ((60.0, "q"), (0.0, "f"), (90.0, "s")):
                    _aim(cam, yaw)
                    scene.render.filepath = str(out_dir / f"held-{kind}-{anim}-{k}-{tag}.png")
                    bpy.ops.render.render(write_still=True)
        obj.hide_render = True


def _render_setup(scene) -> None:
    import bpy
    engines = [e.identifier for e in bpy.types.RenderSettings.bl_rna.properties["engine"].enum_items]
    for e in ("BLENDER_EEVEE", "BLENDER_EEVEE_NEXT", "BLENDER_WORKBENCH"):
        if e in engines:
            scene.render.engine = e
            break
    try:
        scene.view_settings.view_transform = "Standard"
    except TypeError:
        pass
    world = bpy.data.worlds.new("preview")
    world.use_nodes = True
    bg = next(n for n in world.node_tree.nodes if n.type == "BACKGROUND")
    bg.inputs["Color"].default_value = (0.55, 0.6, 0.68, 1.0)
    bg.inputs["Strength"].default_value = 0.9
    scene.world = world
    sun = bpy.data.objects.new("preview_sun", bpy.data.lights.new("preview_sun", "SUN"))
    sun.data.energy = 3.5
    sun.rotation_euler = (math.radians(50), 0.0, math.radians(150))
    scene.collection.objects.link(sun)
    cam_data = bpy.data.cameras.new("preview")
    cam_data.type = "ORTHO"
    cam = bpy.data.objects.new("preview_camera", cam_data)
    scene.collection.objects.link(cam)
    scene.camera = cam


def _aim(cam, yaw: float) -> None:
    import bpy
    scene = bpy.context.scene
    scene.render.resolution_x = scene.render.resolution_y = 360
    cam.data.ortho_scale = 3.0
    r = math.radians(yaw)
    target = V((0.0, 0.0, 0.95))
    cam.location = target + V((math.sin(r) * 6.0, math.cos(r) * 6.0, 0.6))
    cam.rotation_euler = (target - cam.location).to_track_quat("-Z", "Y").to_euler()


main()
