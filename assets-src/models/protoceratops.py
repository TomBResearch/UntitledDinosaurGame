"""The Protoceratops (docs/design/art.md#the-dinosaurs), from assets-src/concept/protoceratops.png.

Run by tools/build-models.py in headless Blender; writes client/assets/models/protoceratops.glb: one
skinned mesh (body) on a four-legged skeleton and its animations. A sheep-sized grazer: a round
body on short thick legs, a big head with a hooked beak, and a wide frill with a dark rim. Its body
colours come from the palette's creature row, drawn in the colour from
data/creatures/protoceratops.json.
"""

import math
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))

import udg_blender as udg  # noqa: E402
import udg_creature as cr  # noqa: E402
from mathutils import Vector  # noqa: E402
from udg_blender import Bone, MeshBuilder, Section  # noqa: E402
from udg_creature import SIDES, W, mirror, paint, pose, s  # noqa: E402

SCRIPT = Path(__file__).resolve()
V = Vector

# --- The skeleton (Blender: Z up, facing +Y), at scale 1 ------------------------------------------

HIP = V((0.16, -0.24, 0.47))
KNEE = V((0.19, -0.13, 0.27))
HOCK = V((0.2, -0.27, 0.1))
BACK_BALL = V((0.2, -0.21, 0.03))
BACK_TOE = V((0.2, -0.11, 0.03))
SHOULDER = V((0.16, 0.27, 0.44))
ELBOW = V((0.19, 0.23, 0.25))
WRIST = V((0.19, 0.29, 0.08))
FRONT_BALL = V((0.19, 0.32, 0.03))
FRONT_TOE = V((0.19, 0.42, 0.03))
NECK_TOP = V((0.0, 0.48, 0.55))
# The bones on the ground, from the ball of each foot to its toes.
FEET = ("toe_r", "toe_l", "front_toe_r", "front_toe_l")


def bones() -> list:
    out = [
        Bone("root", (0, 0, 0), (0, 0.25, 0), None, deform=False),
        Bone("hips", (0, -0.26, 0.49), (0, 0.04, 0.5), "root"),
        Bone("chest", (0, 0.04, 0.5), (0, 0.32, 0.49), "hips"),
        Bone("neck", (0, 0.32, 0.49), NECK_TOP, "chest"),
        Bone("head", NECK_TOP, (0, 0.76, 0.48), "neck"),
        Bone("jaw", (0, 0.53, 0.46), (0, 0.8, 0.39), "head"),
        Bone("tail_1", (0, -0.26, 0.49), (0, -0.6, 0.42), "hips"),
        Bone("tail_2", (0, -0.6, 0.42), (0, -0.98, 0.34), "tail_1"),
    ]
    for n, side in SIDES:
        out += [
            Bone(f"thigh_{n}", s(HIP, side), s(KNEE, side), "hips"),
            Bone(f"shin_{n}", s(KNEE, side), s(HOCK, side), f"thigh_{n}"),
            Bone(f"foot_{n}", s(HOCK, side), s(BACK_BALL, side), f"shin_{n}"),
            Bone(f"toe_{n}", s(BACK_BALL, side), s(BACK_TOE, side), f"foot_{n}"),
            Bone(f"upperarm_{n}", s(SHOULDER, side), s(ELBOW, side), "chest"),
            Bone(f"forearm_{n}", s(ELBOW, side), s(WRIST, side), f"upperarm_{n}"),
            Bone(f"hand_{n}", s(WRIST, side), s(FRONT_BALL, side), f"forearm_{n}"),
            Bone(f"front_toe_{n}", s(FRONT_BALL, side), s(FRONT_TOE, side), f"hand_{n}"),
        ]
    return out


# --- The mesh ----------------------------------------------------------------------------------------

def body(mb: MeshBuilder) -> None:
    start = cr.faces(mb)
    udg.tube(mb, [
        Section((0, -1.02, 0.33), 0.004, 0.004, W(tail_2=1)),
        Section((0, -0.88, 0.36), 0.035, 0.04, W(tail_2=1)),
        Section((0, -0.74, 0.39), 0.065, 0.075, W(tail_2=0.7, tail_1=0.3)),
        Section((0, -0.6, 0.43), 0.1, 0.115, W(tail_1=0.6, tail_2=0.4)),
        Section((0, -0.46, 0.47), 0.15, 0.17, W(tail_1=0.7, hips=0.3)),
        Section((0, -0.32, 0.5), 0.21, 0.23, W(hips=0.8, tail_1=0.2)),
        Section((0, -0.14, 0.51), 0.25, 0.26, W(hips=1)),
        Section((0, 0.06, 0.5), 0.26, 0.265, W(hips=0.5, chest=0.5)),
        Section((0, 0.22, 0.49), 0.235, 0.245, W(chest=1)),
        Section((0, 0.34, 0.5), 0.18, 0.19, W(chest=1)),
        Section((0, 0.43, 0.53), 0.13, 0.14, W(chest=0.4, neck=0.6)),
    ], 10, "creature", phase=math.pi / 2.0)
    paint(mb, start, lambda c, n, cell: "creature_belly" if n.z < -0.5 and c.y > -0.5 else cell)
    head(mb)
    frill(mb)
    for name, side in SIDES:
        leg(mb, name, side, "thigh", "shin", "foot", [
            (s((0.11, -0.24, 0.55), side), 0.12, 0.15, {"hips": 0.6, "thigh": 0.4}),
            (s(HIP + V((0.01, 0, -0.05)), side), 0.13, 0.15, {"thigh": 1}),
            (s(KNEE, side), 0.085, 0.095, {"thigh": 0.5, "shin": 0.5}),
            (s(V((0.2, -0.21, 0.18)), side), 0.065, 0.07, {"shin": 1}),
            (s(HOCK, side), 0.055, 0.06, {"shin": 0.5, "foot": 0.5}),
            (s(V((0.2, -0.2, 0.045)), side), 0.06, 0.05, {"foot": 1}),
        ], s(BACK_TOE, side), "toe")
        leg(mb, name, side, "upperarm", "forearm", "hand", [
            (s((0.11, 0.27, 0.53), side), 0.1, 0.12, {"chest": 0.6, "upperarm": 0.4}),
            (s(SHOULDER + V((0.01, 0, -0.04)), side), 0.11, 0.12, {"upperarm": 1}),
            (s(ELBOW, side), 0.075, 0.08, {"upperarm": 0.5, "forearm": 0.5}),
            (s(V((0.19, 0.26, 0.16)), side), 0.06, 0.065, {"forearm": 1}),
            (s(WRIST, side), 0.052, 0.055, {"forearm": 0.5, "hand": 0.5}),
            (s(V((0.19, 0.32, 0.045)), side), 0.058, 0.048, {"hand": 1}),
        ], s(FRONT_TOE, side), "front_toe")


def leg(mb: MeshBuilder, n: str, side: float, upper: str, lower: str, foot: str, rings: list,
        toe: Vector, toe_bone: str) -> None:
    start = cr.faces(mb)
    udg.tube(mb, [Section(c, rx, ry, {k + ("" if k in ("hips", "chest") else f"_{n}"): v for k, v in w.items()})
                  for c, rx, ry, w in rings], 7, "creature", cap_start=False)
    paint(mb, start, lambda c, nrm, cell: "creature_shade" if nrm.x * side < -0.5 else cell)
    # A broad foot with three blunt toes.
    wf = {f"{toe_bone}_{n}": 1.0}
    last = rings[-1][0]
    udg.tube(mb, [Section(last, 0.058, 0.045, {f"{foot}_{n}": 0.5, f"{toe_bone}_{n}": 0.5}),
                  Section(toe + V((0, -0.02, 0.0)), 0.05, 0.028, wf)], 6, "creature_shade", cap_start=False)
    for dx in (-0.035, 0.0, 0.035):
        base = toe + V((dx, -0.01, 0.0))
        udg.spike(mb, base, base + V((dx * 0.4, 0.045, -0.012)), 0.018, 4, wf, "claw")


def H(x: float, y: float, z: float) -> Vector:
    """A point on the head, relative to the neck top."""
    return NECK_TOP + V((x, y, z))


def head(mb: MeshBuilder) -> None:
    hw = W(head=1)
    udg.tube(mb, [
        Section((0, 0.38, 0.5), 0.13, 0.14, W(neck=1)),
        Section((0, 0.45, 0.54), 0.12, 0.13, W(neck=0.6, head=0.4)),
        Section(H(0, 0.0, 0.0), 0.11, 0.12, W(neck=0.3, head=0.7)),
    ], 8, "creature", cap_start=False, cap_end=False, phase=math.pi / 2.0)
    start = cr.faces(mb)
    udg.tube(mb, [
        Section(H(0, -0.04, 0.03), 0.1, 0.1, hw),
        Section(H(0, 0.05, 0.04), 0.135, 0.125, hw),
        Section(H(0, 0.15, 0.01), 0.12, 0.105, hw),
        Section(H(0, 0.24, -0.04), 0.085, 0.08, hw),
        Section(H(0, 0.3, -0.07), 0.065, 0.06, hw),
    ], 8, "creature", phase=math.pi / 8.0)
    paint(mb, start, lambda c, n, cell: "mouth" if n.z < -0.85 else cell)
    # Cheek horns: blunt knobs sticking out under the eyes.
    for _, side in SIDES:
        base = H(0.1 * side, 0.08, -0.04)
        udg.spike(mb, base, base + V((0.07 * side, -0.01, -0.03)), 0.04, 4, hw, "creature_shade")
    # The hooked beak, pale as bone.
    udg.tube(mb, [
        Section(H(0, 0.26, -0.035), 0.07, 0.065, hw),
        Section(H(0, 0.34, -0.06), 0.05, 0.05, hw),
        Section(H(0, 0.39, -0.1), 0.028, 0.03, hw),
        Section(H(0, 0.395, -0.15), 0.006, 0.006, hw),
    ], 6, "bone", cap_start=False, ref=(1.0, 0.0, 0.0))
    # The lower jaw: pale, with a bone beak tip.
    jw = W(jaw=1)
    start = cr.faces(mb)
    udg.tube(mb, [
        Section(H(0, 0.03, -0.06), 0.1, 0.045, jw),
        Section(H(0, 0.16, -0.08), 0.088, 0.04, jw),
        Section(H(0, 0.27, -0.105), 0.055, 0.03, jw),
        Section(H(0, 0.33, -0.125), 0.022, 0.018, jw),
    ], 6, "creature_belly", phase=0.0)
    paint(mb, start, lambda c, n, cell: "mouth" if n.z > 0.55 else ("bone" if c.y > H(0, 0.24, 0).y else cell))
    for _, side in SIDES:
        c = H(0.115 * side, 0.08, 0.05)
        udg.ellipsoid(mb, c, (0.028, 0.032, 0.03), 6, 4, hw, "raptor_eye")
        udg.ellipsoid(mb, c + V((0.022 * side, 0.006, 0.0)), (0.012, 0.014, 0.018), 5, 3, hw, "eye")
        # A nostril on each side of the beak's top.
        udg.ellipsoid(mb, H(0.045 * side, 0.27, 0.0), (0.012, 0.018, 0.012), 4, 2, hw, "creature_dark")


def frill(mb: MeshBuilder) -> None:
    """The frill: a wide half-disc behind the head, tilted back, with a darker rim behind it."""
    hw = W(head=0.85, neck=0.15)
    tilt = math.radians(28.0)
    normal = V((0.0, math.cos(tilt), math.sin(tilt)))  # faces forward and up
    up = V((0.0, -math.sin(tilt), math.cos(tilt)))  # up the frill, leaning back
    across = V((1.0, 0.0, 0.0))
    centre = H(0.0, -0.08, 0.17)

    def outline(rx: float, ry: float, below: float) -> list:
        pts = []
        for k in range(13):
            a = math.radians(-12.0 + 204.0 * k / 12)
            pts.append(centre + across * (rx * math.cos(a)) + up * (ry * math.sin(a)))
        pts.append(centre + across * (-rx * 0.45) - up * below)
        pts.append(centre + across * (rx * 0.45) - up * below)
        return pts

    udg.slab(mb, outline(0.33, 0.31, 0.14), 0.03, normal, lambda p: hw, "creature", back_cell="creature_shade")
    rim = [p - normal * 0.02 for p in outline(0.37, 0.35, 0.12)]
    udg.slab(mb, rim, 0.025, normal, lambda p: hw, "creature_dark")


# --- Animations ------------------------------------------------------------------------------------

def legs(fr=(0, 0, 0), ff=(0, 0, 0), fh=(0, 0, 0), fl=None, ffl=None, fhl=None,
         br=(0, 0, 0), bs=(0, 0, 0), bf=(0, 0, 0), bl=None, bsl=None, bfl=None) -> dict:
    """Leg angles (x forward): front upper arm, forearm and hand, and back thigh, shin and foot, for
    the right and (if given; else the same) the left."""
    out = {"upperarm_r": fr, "forearm_r": ff, "hand_r": fh, "thigh_r": br, "shin_r": bs, "foot_r": bf}
    out.update({"upperarm_l": fl or fr, "forearm_l": ffl or ff, "hand_l": fhl or fh,
                "thigh_l": bl or br, "shin_l": bsl or bs, "foot_l": bfl or bf})
    return out


STAND = {}


def idle() -> list:
    graze = pose(neck=(-38, 0, 0), head=(-26, 0, 0), chest=(-4, 0, 0),
                 **{k: v for k, v in legs(fr=(8, 0, 0), ff=(-12, 0, 0), fh=(4, 0, 0)).items()})
    nibble = pose(graze, jaw=(-14, 0, 0), head=(-4, 0, 0))
    look = pose(neck=(4, 0, -16), head=(6, 0, -12), tail_1=(0, 0, 8), tail_2=(0, 0, 8))
    return [(0.0, STAND), (0.8, graze), (1.2, nibble), (1.5, graze), (1.8, nibble), (2.2, graze),
            (3.0, look), (3.6, STAND)]


def gait(swing: float, lift: float, bob: float) -> list:
    """A diagonal walk or trot: the right front and left back step together, then the others."""
    fs = swing * 0.88  # the front legs are shorter: a smaller swing keeps their feet in step
    contact = pose(legs(fr=(fs, 0, 0), ff=(-4, 0, 0), fh=(-fs + 4, 0, 0),
                        fl=(-fs, 0, 0), ffl=(-8, 0, 0), fhl=(fs + 10, 0, 0),
                        br=(-swing, 0, 0), bs=(-6, 0, 0), bf=(swing + 8, 0, 0),
                        bl=(swing, 0, 0), bsl=(-4, 0, 0), bfl=(-swing + 4, 0, 0)),
                   hips=(0, -2, 3), chest=(0, 2, -3), tail_1=(0, 0, -5), tail_2=(0, 0, -6),
                   neck=(0, 0, 3), hips_at=(0, 0, -bob))
    passing = pose(legs(fr=(0, 0, 0), ff=(0, 0, 0), fh=(0, 0, 0),
                        fl=(lift * 0.35, 0, 0), ffl=(-lift * 1.6, 0, 0), fhl=(lift * 1.2, 0, 0),
                        br=(lift * 0.4, 0, 0), bs=(-lift, 0, 0), bf=(lift * 0.7, 0, 0),
                        bl=(0, 0, 0), bsl=(0, 0, 0), bfl=(0, 0, 0)),
                   neck=(-2, 0, 0), hips_at=(0, 0, bob))
    return [contact, passing, mirror(contact), mirror(passing)]


def walk() -> list:
    k = gait(28.0, 50.0, 0.012)
    return [(0.0, k[0]), (0.225, k[1]), (0.45, k[2]), (0.675, k[3])]


def run() -> list:
    k = gait(42.0, 75.0, 0.03)
    lean = dict(neck=(-8, 0, 0), head=(4, 0, 0), tail_1=(-6, 0, 0))
    k = [pose(p, lean) for p in k]
    return [(0.0, k[0]), (0.15, k[1]), (0.3, k[2]), (0.45, k[3])]


def attack() -> list:
    # A head-butt: rear back, then drive the frill and beak forward and down, with a snap.
    back = pose(legs(fr=(-8, 0, 0), br=(10, 0, 0), bs=(-12, 0, 0)), neck=(18, 0, 0), head=(14, 0, 0),
                hips_at=(0, -0.07, 0), chest=(6, 0, 0))
    butt = pose(legs(fr=(16, 0, 0), ff=(-10, 0, 0), br=(-18, 0, 0), bf=(14, 0, 0)), neck=(-28, 0, 0),
                head=(-18, 0, 0), chest=(-8, 0, 0), jaw=(-22, 0, 0), hips_at=(0, 0.09, 0))
    snap = pose(butt, jaw=(22, 0, 0), head=(4, 0, 0))
    return [(0.0, STAND), (0.22, back), (0.4, butt), (0.5, snap), (0.8, STAND)]


def hit() -> list:
    flinch = pose(neck=(16, 0, 10), head=(12, 0, 8), jaw=(-14, 0, 0), hips_at=(0, -0.05, 0),
                  chest=(4, -6, 0), tail_1=(4, 0, 10))
    return [(0.0, STAND), (0.08, flinch), (0.2, flinch), (0.45, STAND)]


def die() -> list:
    """It sags, then rolls onto its right side, legs out (not planted: hand-placed)."""
    sag = pose(legs(fr=(10, 0, 0), ff=(-20, 0, 0), br=(10, 0, 0), bs=(-20, 0, 0)), neck=(-16, 0, 0),
               head=(-10, 0, 0), jaw=(-12, 0, 0), root_at=(0, 0, -0.04))
    roll = pose(legs(fr=(20, 20, 0), br=(20, 20, 0)), root=(0, 45, 0), root_at=(0.08, 0, 0.0), neck=(0, 0, -6),
                jaw=(-10, 0, 0))
    down = pose(legs(fr=(30, 10, 0), ff=(-30, 0, 0), br=(25, 10, 0), bs=(-30, 0, 0)), root=(0, 88, 0),
                root_at=(0.02, 0, 0.27), neck=(0, 0, -10), head=(0, 0, -8), jaw=(-10, 0, 0),
                tail_1=(0, 0, 8), tail_2=(0, 0, 10))
    return [(0.0, STAND), (0.35, sag), (0.7, roll), (1.0, down), (1.2, down)]


ANIMATIONS = {
    "idle": (idle, 3.6, True),
    "walk": (walk, 0.9, True),
    "run": (run, 0.6, True),
    "attack": (attack, 0.8, False),
    "hit": (hit, 0.45, False),
    "die": (die, 1.2, False),
}
UNPLANTED = ("die",)


def main() -> None:
    out = Path(udg.arg_value("--out", str(udg.REPO / "client" / "assets" / "models" / "protoceratops.glb")))
    preview = udg.arg_value("--preview")
    udg.reset_scene()
    pal = udg.Palette()
    mat = udg.palette_material(udg.REPO / "client" / "assets" / "models" / "palette.png" if preview else None)
    arm_obj = udg.armature("Armature", bones())
    mb = MeshBuilder("body", pal)
    body(mb)
    print(f"udg: body: {mb.triangles()} triangles")
    mb.build(arm_obj, mat)
    for name, (fn, length, loop) in ANIMATIONS.items():
        cr.action(arm_obj, name, length, fn(), loop, feet=() if name in UNPLANTED else FEET)
    for g in ("walk", "run"):
        # Measured on the back feet, which carry it and stay planted; the front feet swing about as far.
        print(f"udg: {g} stride: {cr.measure_stride(arm_obj, g, FEET[:2]):.3f} m")
    if preview:
        cr.previews(Path(preview) / "protoceratops", arm_obj, ANIMATIONS, height=0.4, size=2.2)
    udg.export_glb(out, SCRIPT, [])


main()
