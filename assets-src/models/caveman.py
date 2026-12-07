"""The caveman: every player, Grug and Hunt Master Krag (docs/design/art.md#the-caveman).

Run by tools/build-models.py in headless Blender; writes client/assets/models/caveman.glb with:
- one armature (Armature) of 17 deforming bones and the gear sockets (socket_<slot>),
- a body for each body type in data/appearance.json (body__<id>), its girth from the type's width,
- each hair style (hair__<id>) and beard (beard__<id>) that isn't "nothing" (bald, none),
- the worn items that have a model yet, fitted to each body type (gear__<item id>__<body type>),
- every animation (see ANIMATIONS at the bottom).

Skin and hair are drawn from the palette's tint row, so the client colours them from the look.
Only one body, one hair style, one beard and the worn gear show at once.
"""

import json
import math
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))

import udg_blender as udg  # noqa: E402
from mathutils import Vector  # noqa: E402
from udg_blender import Bone, MeshBuilder, Section, mix  # noqa: E402

SCRIPT = Path(__file__).resolve()
INPUTS = ["data/appearance.json"]
APPEARANCE = json.loads((udg.REPO / "data" / "appearance.json").read_text())

V = Vector
SIDES = (("r", 1.0), ("l", -1.0))  # his right hand is on +X

# --- The skeleton (Blender: Z up, facing +Y) --------------------------------------------------
# Chunky and friendly, as caveman-body.png: a head a quarter of his height, a broad chest, thick
# arms with big hands, and short, sturdy legs on big feet.

HIP_Z = 0.62
SPINE_Z = 0.76
CHEST_Z = 0.94
NECK_Z = 1.2
HEAD_Z = 1.3
SHOULDER = V((0.3, -0.01, 1.13))
ELBOW = V((0.375, -0.04, 0.875))
WRIST = V((0.42, 0.0, 0.665))
HAND_END = V((0.44, 0.02, 0.47))
HIP = V((0.125, 0.0, 0.6))
KNEE = V((0.135, 0.02, 0.335))
ANKLE = V((0.135, -0.01, 0.115))
TOE = V((0.135, 0.2, 0.035))
HEAD_C = V((0.0, 0.035, 1.515))
HEAD_R = V((0.225, 0.215, 0.235))
# Hair and beard sizes were first made for a head 0.2 tall: this scales them to the head.
HS = HEAD_R.z / 0.2


def s(v: Vector, side: float) -> Vector:
    return V((v.x * side, v.y, v.z))


def bones(shapes: list) -> list[Bone]:
    out = [
        Bone("root", (0, 0, 0), (0, 0, 0.25), None, deform=False),
        Bone("hips", (0, 0, HIP_Z), (0, 0, SPINE_Z), "root"),
        Bone("spine", (0, 0, SPINE_Z), (0, 0, CHEST_Z), "hips"),
        Bone("chest", (0, 0, CHEST_Z), (0, 0, NECK_Z), "spine"),
        Bone("neck", (0, 0, NECK_Z), (0, 0.01, HEAD_Z), "chest"),
        Bone("head", (0, 0.01, HEAD_Z), (0, 0.01, HEAD_C.z + HEAD_R.z), "neck"),
    ]
    for n, side in SIDES:
        out += [
            Bone(f"upperarm_{n}", s(SHOULDER, side), s(ELBOW, side), "chest"),
            Bone(f"forearm_{n}", s(ELBOW, side), s(WRIST, side), f"upperarm_{n}"),
            Bone(f"hand_{n}", s(WRIST, side), s(HAND_END, side), f"forearm_{n}"),
            Bone(f"thigh_{n}", s(HIP, side), s(KNEE, side), "hips"),
            Bone(f"shin_{n}", s(KNEE, side), s(ANKLE, side), f"thigh_{n}"),
            Bone(f"foot_{n}", s(ANKLE, side), s(TOE, side), f"shin_{n}"),
        ]
    return out + sockets() + grips(shapes)


# The middle of his right fist, where a held item's grip goes.
GRIP = V((0.43, 0.04, 0.555))


def sockets() -> list[Bone]:
    """Where gear goes (docs/design/art.md#attach-points): one non-deforming bone per worn slot in
    data/items.json, plus the off hand. A held item's grip sits at the socket's head with its
    length along the socket (+Y in Godot's bone space)."""
    grip_r = GRIP
    grip_l = s(grip_r, -1.0)
    top = HEAD_C.z + HEAD_R.z
    return [
        Bone("socket_main_hand", grip_r, grip_r + V((0, 0.12, 0)), "hand_r", deform=False),
        Bone("socket_off_hand", grip_l, grip_l + V((0, 0.12, 0)), "hand_l", deform=False),
        Bone("socket_head", (0, 0.035, top - 0.05), (0, 0.035, top + 0.07), "head", deform=False),
        Bone("socket_neck", (0, 0.0, NECK_Z - 0.02), (0, 0.0, NECK_Z + 0.08), "chest", deform=False),
        Bone("socket_body", (0, 0.03, 0.98), (0, 0.03, 1.1), "chest", deform=False),
        Bone("socket_back", (0, -0.19, 1.07), (0, -0.19, 1.19), "chest", deform=False),
        Bone("socket_legs", (0, 0.0, 0.75), (0, 0.0, 0.87), "hips", deform=False),
        Bone("socket_hands_r", s(WRIST, 1.0), s(WRIST, 1.0) + V((0, 0, -0.12)), "hand_r", deform=False),
        Bone("socket_hands_l", s(WRIST, -1.0), s(WRIST, -1.0) + V((0, 0, -0.12)), "hand_l", deform=False),
        Bone("socket_feet_r", s(ANKLE, 1.0), s(ANKLE, 1.0) + V((0, 0.12, 0)), "foot_r", deform=False),
        Bone("socket_feet_l", s(ANKLE, -1.0), s(ANKLE, -1.0) + V((0, 0.12, 0)), "foot_l", deform=False),
        Bone("socket_ring", grip_l + V((0.0, 0.07, -0.03)), grip_l + V((0.0, 0.07, -0.15)), "hand_l", deform=False),
    ]


def grips(shapes: list) -> list[Bone]:
    """Each body type's own main- and off-hand sockets (socket_main_hand__<body type>): a wider
    body hangs its hands further out (Shape.arm_out), so a held item goes in that body's fist."""
    out = []
    for sh in shapes:
        for n, side, name in (("r", 1.0, "main_hand"), ("l", -1.0, "off_hand")):
            g = s(GRIP + V((sh.arm_out, 0.0, 0.0)), side)
            out.append(Bone(f"socket_{name}__{sh.id}", g, g + V((0, 0.12, 0)), f"hand_{n}", deform=False))
    return out


# --- Body shapes ------------------------------------------------------------------------------

# How each body type differs beyond its width: Broad has bigger shoulders and limbs, Lean a
# narrower waist and slimmer (still chunky) limbs (art only; the width itself comes from
# data/appearance.json).
SHAPES = {
    "sturdy": dict(chest=1.0, belly=1.06, shoulder=1.0, waist=1.0, arm=1.0, leg=1.0, hand=1.0),
    "lean": dict(chest=1.0, belly=0.92, shoulder=1.04, waist=0.94, arm=0.9, leg=0.9, hand=0.94),
    "broad": dict(chest=1.04, belly=0.98, shoulder=1.08, waist=0.94, arm=1.1, leg=1.04, hand=1.08),
}


class Shape:
    """One body type: its girth (from data/appearance.json's width) and SHAPES entry."""

    def __init__(self, body: dict) -> None:
        self.id: str = body["id"]
        width: float = body["width"]
        self.across = width  # side to side
        self.deep = 1.0 + (width - 1.0) * 0.7  # front to back grows less
        self.limb = 1.0 + (width - 1.0) * 0.8
        self.k = SHAPES.get(self.id, SHAPES["sturdy"])
        # The skeleton is shared, so a wider body hangs its arms and legs further out (and a
        # narrower one further in): the mesh, not the bones, moves.
        self.arm_out = (width - 1.0) * 0.32
        self.leg_out = (width - 1.0) * 0.12

    def torso(self) -> list[tuple]:
        """The torso's rings: (z, half width, half depth, forward shift, weights, region)."""
        H = {"hips": 1.0}
        return [
            (0.5, 0.15, 0.12, 0.0, H, "waist"),
            (0.6, 0.225, 0.16, 0.0, H, "waist"),
            (0.72, 0.235, 0.17, 0.012, mix(H, {"spine": 1.0}, 0.5), "waist"),
            (0.83, 0.245, 0.185, 0.03, {"spine": 1.0}, "belly"),
            (0.94, 0.262, 0.19, 0.028, {"spine": 0.5, "chest": 0.5}, "belly"),
            (1.04, 0.29, 0.19, 0.02, {"chest": 1.0}, "chest"),
            (1.13, 0.3, 0.17, 0.0, {"chest": 1.0}, "shoulder"),
            (1.22, 0.235, 0.15, -0.015, {"chest": 0.7, "neck": 0.3}, "shoulder"),
            (1.28, 0.16, 0.125, 0.0, {"neck": 1.0}, "neck"),
            (1.34, 0.12, 0.105, 0.01, {"neck": 0.3, "head": 0.7}, "neck"),
        ]

    def ring(self, row: tuple, grow: float = 0.0) -> Section:
        z, rx, ry, fwd, w, region = row
        k = 1.0 if region == "neck" else self.k[region]
        across = 1.0 if region == "neck" else self.across
        deep = 1.0 if region == "neck" else self.deep
        return Section((0.0, fwd * deep, z), rx * across * k + grow, ry * deep * k + grow, w)


TORSO_PHASE = math.radians(18.0)  # a vertex at the very front and back, so it's symmetrical


def torso(mb: MeshBuilder, sh: Shape) -> None:
    udg.tube(mb, [sh.ring(r) for r in sh.torso()], 10, "skin", phase=TORSO_PHASE)


def arm_sections(sh: Shape, n: str, side: float, grow: float = 0.0) -> list[Section]:
    g = sh.limb * sh.k["arm"]
    out = s(V((sh.arm_out, 0.0, 0.0)), side)
    sho, elb, wri = s(SHOULDER, side) + out, s(ELBOW, side) + out, s(WRIST, side) + out
    ua, fa, hd = f"upperarm_{n}", f"forearm_{n}", f"hand_{n}"
    return [
        Section(sho + V((0, 0, 0.03)), 0.105 * g + grow, 0.11 * g + grow, {"chest": 0.5, ua: 0.5}),
        Section(sho.lerp(elb, 0.25), 0.112 * g + grow, 0.108 * g + grow, {ua: 1.0}),
        Section(sho.lerp(elb, 0.65), 0.094 * g + grow, 0.094 * g + grow, {ua: 1.0}),
        Section(elb, 0.08 * g + grow, 0.082 * g + grow, {ua: 0.5, fa: 0.5}),
        Section(elb.lerp(wri, 0.38), 0.097 * g + grow, 0.092 * g + grow, {fa: 1.0}),
        Section(wri, 0.072 * g + grow, 0.064 * g + grow, {fa: 0.3, hd: 0.7}),
    ]


def arm(mb: MeshBuilder, sh: Shape, n: str, side: float) -> None:
    g = sh.limb * sh.k["arm"]
    out = s(V((sh.arm_out, 0.0, 0.0)), side)
    ua = f"upperarm_{n}"
    udg.tube(mb, arm_sections(sh, n, side), 8, "skin", phase=math.radians(22.5))
    # A big round deltoid over the top of the arm.
    sho = s(SHOULDER, side) + out
    udg.ellipsoid(mb, sho + s(V((0.012, 0.0, -0.02)), side), (0.125 * g, 0.12 * g, 0.13 * g), 6, 4,
                  {"chest": 0.3, ua: 0.7}, "skin", phase=math.radians(30))


def fist_centre(sh: Shape, side: float) -> Vector:
    """The middle of a hand's palm block (rest pose)."""
    return s(GRIP, side) + s(V((sh.arm_out, 0.0, 0.0)), side) + V((0.01 * side, -0.01, 0.02))


def hand(mb: MeshBuilder, sh: Shape, n: str, side: float) -> None:
    """A big mitt of a hand, palm to the thigh: a block of a palm, a row of fat fingers curled
    under it and a thumb in front. Its own part (hands__<body>), so gloves can take its place."""
    hd = f"hand_{n}"
    gh = sh.limb * sh.k["hand"]
    c = fist_centre(sh, side)
    udg.ellipsoid(mb, c, (0.1 * gh, 0.12 * gh, 0.12 * gh), 6, 4, {hd: 1.0}, "skin",
                  phase=math.radians(30))
    for k, dy in enumerate((-0.075, -0.025, 0.025, 0.075)):
        f = c + s(V((-0.01, dy * gh, -0.12 * gh)), side)
        udg.ellipsoid(mb, f, (0.064 * gh, 0.031 * gh, 0.068 * gh), 4, 3, {hd: 1.0}, "skin",
                      phase=math.radians(45))
    udg.spike(mb, c + s(V((-0.04, 0.08 * gh, 0.02)), side), c + s(V((-0.06, 0.155 * gh, -0.06)), side),
              0.042 * gh, 5, {hd: 1.0}, "skin")


def leg_sections(sh: Shape, n: str, side: float, grow: float = 0.0) -> list[Section]:
    g = sh.limb * sh.k["leg"]
    out = s(V((sh.leg_out, 0.0, 0.0)), side)
    hip, knee, ank = s(HIP, side) + out, s(KNEE, side) + out, s(ANKLE, side) + out
    th, sn, ft = f"thigh_{n}", f"shin_{n}", f"foot_{n}"
    return [
        Section(hip + V((0, 0, 0.05)), 0.15 * g + grow, 0.16 * g + grow, {"hips": 0.6, th: 0.4}),
        Section(hip.lerp(knee, 0.3), 0.155 * g + grow, 0.158 * g + grow, {th: 1.0}),
        Section(hip.lerp(knee, 0.78), 0.128 * g + grow, 0.13 * g + grow, {th: 1.0}),
        Section(knee, 0.125 * g + grow, 0.128 * g + grow, {th: 0.5, sn: 0.5}),
        Section(knee.lerp(ank, 0.35), 0.138 * g + grow, 0.145 * g + grow, {sn: 1.0}, shift=(0.0, 0.015)),
        Section(knee.lerp(ank, 0.8), 0.112 * g + grow, 0.114 * g + grow, {sn: 1.0}),
        Section(ank, 0.102 * g + grow, 0.104 * g + grow, {sn: 0.5, ft: 0.5}),
    ]


def leg(mb: MeshBuilder, sh: Shape, n: str, side: float) -> None:
    udg.tube(mb, leg_sections(sh, n, side), 8, "skin", phase=math.radians(22.5))


def foot_centre(sh: Shape, side: float) -> Vector:
    return s(V((ANKLE.x, 0.07, 0.06)), side) + s(V((sh.leg_out, 0.0, 0.0)), side)


def on_ground(p: Vector) -> Vector:
    return V((p.x, p.y, max(p.z, 0.0)))


def foot(mb: MeshBuilder, sh: Shape, n: str, side: float) -> None:
    """A big, broad, flat foot with fat toes. Its heel is a little behind the ankle and its sole
    flat on the ground (udg.action plants it). Its own part (feet__<body>), so boots can take its
    place."""
    g = sh.limb * sh.k["leg"]
    ft = f"foot_{n}"
    c = foot_centre(sh, side)
    udg.ellipsoid(mb, c, (0.112 * g, 0.165, 0.078), 8, 4, {ft: 1.0}, "skin", deform=on_ground,
                  phase=math.radians(22.5))
    for k, dx in enumerate((-0.055, 0.0, 0.055)):
        t = c + s(V((dx * g, 0.145 - abs(dx) * 0.4, -0.028)), side)
        r = 0.04 if k == 0 else 0.034
        udg.ellipsoid(mb, t, (r, 0.04, 0.032), 5, 3, {ft: 1.0}, "skin", deform=on_ground)


# --- The head ----------------------------------------------------------------------------------

def head_deform(p: Vector) -> Vector:
    """Shapes the head ellipsoid as the heads sheet: a broad, square jaw and chin, full cheeks
    and a flatter back."""
    q = V(p)
    rel = (p.z - HEAD_C.z) / HEAD_R.z  # -1 bottom .. 1 top
    if rel < 0.2:
        k = (0.2 - rel) / 1.2
        q.x = HEAD_C.x + (p.x - HEAD_C.x) * (1.0 + 0.16 * k)
        if p.y > HEAD_C.y:
            q.y = p.y + 0.045 * k
    if rel < -0.6:
        # Square off the bottom of the jaw.
        q.z = p.z + (-0.6 - rel) * HEAD_R.z * 0.35
    if p.y < HEAD_C.y:
        q.y = HEAD_C.y + (p.y - HEAD_C.y) * 0.9
    return q


def head_point(theta_deg: float, rel_z: float, out: float = 0.0) -> Vector:
    """A point on the (shaped) head: theta round from the right (+X; 90 is the face), rel_z from
    -1 (bottom) to 1 (top), pushed out by `out` metres."""
    t = math.radians(theta_deg)
    rr = math.sqrt(max(0.0, 1.0 - rel_z * rel_z))
    p = HEAD_C + V((HEAD_R.x * rr * math.cos(t), HEAD_R.y * rr * math.sin(t), HEAD_R.z * rel_z))
    p = head_deform(p)
    n = (p - HEAD_C)
    n = V((n.x / HEAD_R.x ** 2, n.y / HEAD_R.y ** 2, n.z / HEAD_R.z ** 2)).normalized()
    return p + n * out


HEAD = {"head": 1.0}


def smile(mb: MeshBuilder, out: float, width: float = 0.1) -> None:
    """A simple, wide smile as the heads sheet: a dark line curving gently up at the corners."""
    mouth = head_point(90, -0.46, out)
    curve = lambda p: p + V((0.0, -abs(p.x - mouth.x) * 0.6, (p.x - mouth.x) ** 2 * 2.6))  # noqa: E731
    udg.ellipsoid(mb, mouth, (width, 0.013, 0.011), 10, 3, HEAD, "skin_dark", deform=curve)


def head(mb: MeshBuilder) -> None:
    udg.ellipsoid(mb, HEAD_C, HEAD_R, 12, 8, HEAD, "skin", deform=head_deform, phase=math.radians(15))
    # Big ears, set a little back.
    for side in (1.0, -1.0):
        e = head_point(90 - 97 * side, -0.02, -0.004)
        udg.ellipsoid(mb, e, (0.034, 0.05, 0.066), 6, 3, HEAD, "skin_shade", phase=math.radians(30))
    # Eyes: big, dark, friendly ovals, each with a glint.
    for side in (1.0, -1.0):
        e = head_point(90 - 25 * side, 0.08, 0.004)
        udg.ellipsoid(mb, e, (0.03, 0.015, 0.043), 6, 4, HEAD, "eye")
        g = e + V((0.009 * -side, 0.011, 0.016))
        udg.ellipsoid(mb, g, (0.008, 0.005, 0.009), 4, 2, HEAD, "bone")
    # A big, broad, round nose.
    nose = head_point(90, -0.16, 0.022)
    udg.ellipsoid(mb, nose, (0.058, 0.046, 0.05), 8, 4, HEAD, "skin", phase=math.radians(22.5))
    udg.ellipsoid(mb, nose + V((0, -0.022, 0.048)), (0.03, 0.022, 0.045), 5, 3, HEAD, "skin")
    smile(mb, 0.008)
    # Heavy brows, in the hair colour, a little raised in the middle: friendly, not cross.
    for side in (1.0, -1.0):
        b = head_point(90 - 26 * side, 0.36, 0.014)
        udg.ellipsoid(mb, b, (0.062, 0.024, 0.024), 6, 3, HEAD, "hair",
                      deform=lambda p, b=b, side=side: p + V((0.0, 0.0, 0.0 * side - (p.x - b.x) ** 2 * 4.0)))


def body(mb: MeshBuilder, sh: Shape) -> None:
    """His torso, arms and head. His legs, hands and feet are their own parts (legs__<body>,
    hands__<body>, feet__<body>), so gear that covers them can take their place (COVERS)."""
    torso(mb, sh)
    for n, side in SIDES:
        arm(mb, sh, n, side)
    head(mb)


def legs(mb: MeshBuilder, sh: Shape) -> None:
    for n, side in SIDES:
        leg(mb, sh, n, side)


def hands(mb: MeshBuilder, sh: Shape) -> None:
    for n, side in SIDES:
        hand(mb, sh, n, side)


def feet(mb: MeshBuilder, sh: Shape) -> None:
    for n, side in SIDES:
        foot(mb, sh, n, side)


# --- Hair ---------------------------------------------------------------------------------------

def cap(mb: MeshBuilder, grow: float, bottom: float, cell: str = "hair") -> None:
    """A skull cap of hair: the head's top, `grow` bigger, cut at `bottom` (-1 to 1)."""
    grow *= HS
    r = (HEAD_R.x + grow, HEAD_R.y + grow, HEAD_R.z + grow)
    udg.ellipsoid(mb, HEAD_C + V((0, -0.01, 0.0)), r, 12, 4, HEAD, cell, top=1.0, bottom=bottom,
                  deform=head_deform, phase=math.radians(15))


def tuft(mb: MeshBuilder, theta: float, rel: float, length: float, droop: float, radius: float,
         cell: str, lift: float = 0.0) -> None:
    """A spiky tuft growing out of the head at (theta, rel), `length` long, bent down by droop."""
    length, droop, radius, lift = length * HS, droop * HS, radius * HS, lift * HS
    base = head_point(theta, rel, 0.0)
    out = (base - HEAD_C).normalized()
    tip = base + out * length + V((0, 0, -droop + lift))
    udg.spike(mb, base, tip, radius, 4, HEAD, cell, phase=math.radians(45), tip_cell="hair_shade")


def hair_shaggy(mb: MeshBuilder) -> None:
    cap(mb, 0.022, 0.22)
    back_shell(mb, 0.018, -0.75, "hair_shade")
    cells = ("hair", "hair_shade", "hair_light")
    k = 0
    for row, (rel, length, droop, count, offset) in enumerate((
            (0.3, 0.11, 0.07, 14, 0.0), (0.0, 0.1, 0.08, 9, 0.5), (0.62, 0.1, 0.0, 10, 0.25),
            (0.88, 0.07, -0.02, 5, 0.0))):
        for i in range(count):
            theta = 360.0 * (i + offset) / count
            front = math.sin(math.radians(theta))
            if row == 1 and front > -0.05:
                continue  # only round the back and sides low down: the face stays clear
            if row == 0 and front > 0.6:
                # The fringe: shorter tufts falling forward over the brow.
                tuft(mb, theta, 0.42, 0.06, 0.06, 0.065, cells[k % 3])
            else:
                tuft(mb, theta, rel, length * 0.85, droop, 0.08, cells[k % 3])
            k += 1


def back_shell(mb: MeshBuilder, out: float, bottom: float, cell: str, top: float = 0.32,
               rows: int = 3, segs: int = 10) -> None:
    """Hair hugging the back and sides of the head, `out` metres off the skin, from rel `top`
    (under the cap's edge) down to rel `bottom`, round the back from just in front of one ear to
    the other, so the scalp never shows between the cap and the nape."""
    grid = []
    out *= HS
    for j in range(rows + 1):
        rel = top + (bottom - top) * j / rows
        grid.append([mb.vert(head_point(192.0 + 156.0 * k / segs, rel, out), HEAD) for k in range(segs + 1)])
    for j in range(rows):
        for k in range(segs):
            mb.face([grid[j][k], grid[j][k + 1], grid[j + 1][k + 1], grid[j + 1][k]], cell, HEAD_C)


def hair_short(mb: MeshBuilder) -> None:
    cap(mb, 0.014, 0.25)
    cells = ("hair", "hair_shade")
    k = 0
    for rel, count, offset in ((0.32, 14, 0.0), (0.66, 9, 0.5), (0.92, 3, 0.0)):
        for i in range(count):
            theta = 360.0 * (i + offset) / count
            tuft(mb, theta, rel, 0.045, 0.02, 0.045, cells[k % 2])
            k += 1
    # Short at the back and sides, down to the ears.
    back_shell(mb, 0.012, -0.5, "hair_shade")


def hair_long(mb: MeshBuilder) -> None:
    cap(mb, 0.024, 0.15)
    # A curtain falling from the crown, round the sides and back, to the shoulders.
    top, bottom = [], []
    n = 11
    for i in range(n):
        theta = 200.0 + 140.0 * i / (n - 1) - 180.0 + 180.0  # from his left cheek round the back to his right
        theta = -20.0 - 140.0 * i / (n - 1) + 360.0
        t = math.radians(theta)
        top.append(head_point(theta, 0.2, 0.02 * HS))
        flare = HEAD_R.x * 1.3 + (0.02 if i % 2 else 0.0)
        z = NECK_Z + 0.03 + (0.06 if i % 2 else 0.0)
        bottom.append(HEAD_C + V((math.cos(t) * flare, math.sin(t) * flare * 0.85 - 0.02, z - HEAD_C.z)))
    udg.strip(mb, top, bottom, 0.035 * HS, lambda p: HEAD, "hair", HEAD_C + V((0, 0, -0.1)),
              inner_cell="hair_shade")
    cells = ("hair", "hair_shade", "hair_light")
    for i in range(12):
        theta = 360.0 * i / 12
        front = math.sin(math.radians(theta))
        rel = 0.42 if front > 0.6 else 0.55
        tuft(mb, theta, rel, 0.08, 0.05, 0.06, cells[i % 3])


def hair_topknot(mb: MeshBuilder) -> None:
    cap(mb, 0.012, 0.2)
    back_shell(mb, 0.01, -0.6, "hair_shade", top=0.28)
    k = HS
    bun = HEAD_C + V((0.0, -0.03, HEAD_R.z + 0.045 * k))
    udg.ellipsoid(mb, bun, (0.065 * k, 0.065 * k, 0.055 * k), 8, 4, HEAD, "hair", phase=math.radians(22.5))
    udg.tube(mb, [Section(bun + V((0, 0, -0.05 * k)), 0.052 * k, 0.052 * k, HEAD),
                  Section(bun + V((0, 0, -0.025 * k)), 0.052 * k, 0.052 * k, HEAD)],
             8, "pelt_dark", cap_start=False)
    for i in range(5):
        t = math.radians(72.0 * i + 10)
        b = bun + V((math.cos(t) * 0.03 * k, math.sin(t) * 0.03 * k, 0.03 * k))
        udg.spike(mb, b, b + V((math.cos(t) * 0.04 * k, math.sin(t) * 0.04 * k, 0.07 * k)), 0.03 * k, 4, HEAD,
                  ("hair", "hair_shade")[i % 2], phase=math.radians(45))
    # The bone pin through the bun, with knobbly ends.
    a, b = bun + V((-0.12 * k, 0.0, -0.005)), bun + V((0.12 * k, 0.0, -0.005))
    udg.tube(mb, [Section(a, 0.014 * k, 0.014 * k, HEAD), Section(b, 0.014 * k, 0.014 * k, HEAD)], 6, "bone",
             ref=(0, 0, 1))
    for end in (a, b):
        udg.ellipsoid(mb, end, (0.022 * k, 0.028 * k, 0.028 * k), 6, 3, HEAD, "bone")


HAIR = {"shaggy": hair_shaggy, "short": hair_short, "long": hair_long, "topknot": hair_topknot}


# Under a cap (a worn item in the head slot) a hair style shows only what hangs below the cap's
# rim: hair__<style>__capped. The cap's rim is at CAP_RIM_BACK behind and CAP_RIM_FRONT over the brow.
CAP_RIM_BACK = 0.08
CAP_RIM_FRONT = 0.46


def hair_shaggy_capped(mb: MeshBuilder) -> None:
    back_shell(mb, 0.018, -0.75, "hair_shade", top=0.16)
    cells = ("hair", "hair_shade", "hair_light")
    for i in range(14):
        theta = 360.0 * i / 14
        front = math.sin(math.radians(theta))
        if front > 0.3:
            continue  # the face stays clear
        rel = CAP_RIM_BACK + 0.04 if front < -0.3 else 0.18
        tuft(mb, theta, rel, 0.1, 0.09, 0.08, cells[i % 3])
    for i in range(9):
        theta = 360.0 * (i + 0.5) / 9
        if math.sin(math.radians(theta)) > -0.05:
            continue
        tuft(mb, theta, -0.1, 0.085, 0.08, 0.08, cells[(i + 1) % 3])


def hair_short_capped(mb: MeshBuilder) -> None:
    back_shell(mb, 0.012, -0.5, "hair_shade", top=0.16)


def hair_long_capped(mb: MeshBuilder) -> None:
    top, bottom = [], []
    n = 11
    for i in range(n):
        theta = -20.0 - 140.0 * i / (n - 1) + 360.0
        t = math.radians(theta)
        top.append(head_point(theta, 0.16, 0.02 * HS))
        flare = HEAD_R.x * 1.3 + (0.02 if i % 2 else 0.0)
        z = NECK_Z + 0.03 + (0.06 if i % 2 else 0.0)
        bottom.append(HEAD_C + V((math.cos(t) * flare, math.sin(t) * flare * 0.85 - 0.02, z - HEAD_C.z)))
    udg.strip(mb, top, bottom, 0.035 * HS, lambda p: HEAD, "hair", HEAD_C + V((0, 0, -0.1)),
              inner_cell="hair_shade")


def hair_topknot_capped(mb: MeshBuilder) -> None:
    back_shell(mb, 0.01, -0.6, "hair_shade", top=0.16)


HAIR_CAPPED = {"shaggy": hair_shaggy_capped, "short": hair_short_capped, "long": hair_long_capped,
               "topknot": hair_topknot_capped}


# --- Beards --------------------------------------------------------------------------------------

def jaw_band(mb: MeshBuilder, out: float, top: float, bottom: float, cell, arc=(-12.0, 192.0),
             rows: int = 3, segs: int = 10, chin: float = 0.0) -> None:
    """A shell over the jaw and cheeks, `out` metres off the skin, from rel top to rel bottom,
    round the arc of thetas (90 is the chin; the default ends just behind each ear, so nothing
    wraps round the back of his head). chin pushes the middle down and forward."""
    grid = []
    for j in range(rows + 1):
        rel = top + (bottom - top) * j / rows
        row = []
        for k in range(segs + 1):
            theta = arc[0] + (arc[1] - arc[0]) * k / segs
            p = head_point(theta, rel, out * HS)
            front = max(0.0, math.sin(math.radians(theta)))
            p += V((0.0, chin * HS * 0.4 * front ** 3 * j / rows, -chin * HS * front ** 3 * j / rows))
            row.append(mb.vert(p, HEAD))
        grid.append(row)
    cell_of = cell if callable(cell) else (lambda j, k: cell)
    for j in range(rows):
        for k in range(segs):
            idx = [grid[j][k], grid[j][k + 1], grid[j + 1][k + 1], grid[j + 1][k]]
            mb.face(idx, cell_of(j, k), HEAD_C)
    # Close the edge under the chin so no gap shows from below.
    last = grid[-1]
    centre = sum((mb.verts[i] for i in last), V()) / len(last)
    c = mb.vert(centre + V((0, -0.02, 0.01)), HEAD)
    for k in range(segs):
        mb.face_out([last[k], last[k + 1], c], cell_of(rows - 1, k), V((0, 0, -1)))


def moustache_and_mouth(mb: MeshBuilder, out: float) -> None:
    out *= HS
    smile(mb, out + 0.004, 0.065)
    for side in (1.0, -1.0):
        m = head_point(90 - 14 * side, -0.33, out + 0.004)
        udg.ellipsoid(mb, m, (0.058, 0.024, 0.022), 6, 3, HEAD, "hair_shade",
                      deform=lambda p, m=m, side=side: p + V((0.0, 0.0, -abs(p.x - m.x) * 0.5)))


def beard_stubble(mb: MeshBuilder) -> None:
    jaw_band(mb, 0.004, -0.28, -0.98, "stubble", rows=3)
    # Keep the smile showing over it.
    smile(mb, 0.004 * HS + 0.008)


def beard_short(mb: MeshBuilder) -> None:
    cells = lambda j, k: "hair" if (j + k) % 3 else "hair_shade"  # noqa: E731
    jaw_band(mb, 0.022, -0.3, -1.0, cells, rows=3, chin=0.05)
    moustache_and_mouth(mb, 0.024)
    for i, theta in enumerate((40, 65, 90, 115, 140)):
        b = head_point(theta, -0.85, 0.02 * HS)
        udg.spike(mb, b, b + V((0, 0.03, -0.07)) * HS, 0.04 * HS, 4, HEAD, ("hair_shade", "hair")[i % 2],
                  phase=math.radians(45))


def beard_long(mb: MeshBuilder) -> None:
    cells = lambda j, k: "hair" if (j + k) % 3 else "hair_shade"  # noqa: E731
    jaw_band(mb, 0.028, -0.3, -1.0, cells, rows=3, chin=0.2)
    moustache_and_mouth(mb, 0.03)
    for i, (theta, length) in enumerate(((40, 0.07), (65, 0.1), (90, 0.12), (115, 0.1), (140, 0.07))):
        front = math.sin(math.radians(theta)) ** 3
        b = head_point(theta, -0.9, 0.025 * HS) + V((0.0, 0.08 * front, -0.2 * front)) * HS
        udg.spike(mb, b, b + V((0, 0.03, -length)) * HS, 0.07 * HS, 4, HEAD, ("hair", "hair_shade")[i % 2],
                  phase=math.radians(45), tip_cell="hair_light")


BEARDS = {"stubble": beard_stubble, "short": beard_short, "long": beard_long}


# --- Gear: every worn item, fitted to each body type (gear__<item id>__<body type>) -------------
# From worn-gear.png. Each piece is weighted like the body under it, so it moves with him. A
# piece that covers a part of him (COVERS) takes its place: gloves draw instead of his hands,
# boots instead of his feet, leggings instead of his legs, and under a cap only the hair below
# its rim shows (hair__<style>__capped). That keeps the heaviest kit inside the budget and stops
# skin poking through.

COVERS = {"hide_cap": "hair", "hide_gloves": "hands", "hide_boots": "feet", "hide_leggings": "legs"}
HIPS = {"hips": 1.0}
CHEST = {"chest": 1.0}


def thigh_weights(p: Vector, top_w: dict, frac: float) -> dict:
    """Skirt weights: the hips at the top, sharing with the nearer thigh lower down."""
    if abs(p.x) < 0.03:
        return dict(top_w)
    side = "r" if p.x > 0 else "l"
    return mix(top_w, {f"thigh_{side}": 1.0}, frac)


def skirt(mb: MeshBuilder, sh: Shape, top_z: float, bottom_z: float, flare: float, jag: float,
          cell: str, inner: str, points: int = 12, thickness: float = 0.014) -> None:
    rows = sh.torso()
    waist = sh.ring(rows[2], 0.014)
    top, bottom = [], []
    for i in range(points):
        t = TORSO_PHASE + 2.0 * math.pi * i / points
        top.append(V((math.cos(t) * waist.rx, waist.c.y + math.sin(t) * waist.ry, top_z)))
        zb = bottom_z + (jag if i % 2 else 0.0)
        bottom.append(V((math.cos(t) * waist.rx * flare, waist.c.y + math.sin(t) * waist.ry * flare, zb)))
    udg.strip(mb, top, bottom, thickness,
              lambda p: thigh_weights(p, HIPS, min(1.0, max(0.0, (top_z - p.z) / (top_z - bottom_z))) * 0.7),
              cell, V((0.0, waist.c.y, (top_z + bottom_z) / 2.0)), closed=True, inner_cell=inner)


def waist_point(sh: Shape, deg: float, z: float, grow: float) -> Vector:
    w = sh.ring(sh.torso()[2], grow)
    t = math.radians(deg)
    return V((math.cos(t) * w.rx, w.c.y + math.sin(t) * w.ry, z))


def belt(mb: MeshBuilder, sh: Shape, z: float, cell: str, grow: float = 0.022, knot: float | None = None) -> None:
    """A belt round his waist; with knot, tied at that angle (90 is the front) with two ends hanging."""
    w = sh.ring(sh.torso()[2], grow)
    udg.tube(mb, [Section((0, w.c.y, z - 0.025), w.rx, w.ry, {"hips": 0.6, "spine": 0.4}),
                  Section((0, w.c.y, z + 0.025), w.rx, w.ry, {"hips": 0.6, "spine": 0.4})],
             12, cell, cap_start=False, cap_end=False, phase=TORSO_PHASE)
    if knot is None:
        return
    k = waist_point(sh, knot, z, grow + 0.012)
    udg.ellipsoid(mb, k, (0.03, 0.022, 0.03), 5, 3, HIPS, cell)
    for dx, length in ((-0.012, 0.13), (0.016, 0.1)):
        b = k + V((dx, 0.004, -0.02))
        udg.spike(mb, b, b + V((dx * 1.5, 0.012, -length)), 0.014, 3, HIPS, cell, ref=(0, 1, 0))


def flat_x(mb: MeshBuilder, c: Vector, size: float, width: float, cell: str, w: dict,
           normal=(0.0, 1.0, 0.0)) -> None:
    """A lace cross lying on a surface facing `normal`: two thin quads."""
    n = V(normal).normalized()
    across, _ = udg._frame(n, V((1.0, 0.0, 0.0)))
    up = n.cross(across)
    for a, b in ((across + up, -across - up), (across - up, -across + up)):
        a, b = a.normalized() * size, b.normalized() * size
        along = (b - a).normalized()
        side = n.cross(along) * width
        idx = [mb.vert(c + a + side, w), mb.vert(c + b + side, w), mb.vert(c + b - side, w),
               mb.vert(c + a - side, w)]
        mb.face_out(idx, cell, n)


def gear_pelt_loincloth(mb: MeshBuilder, sh: Shape) -> None:
    skirt(mb, sh, 0.77, 0.42, 1.34, 0.08, "pelt", "pelt_dark")
    belt(mb, sh, 0.755, "pelt_dark", knot=62.0)


def gear_hide_tunic(mb: MeshBuilder, sh: Shape) -> None:
    rows = sh.torso()
    secs = [sh.ring(r, 0.016) for r in rows[2:8]]
    secs[-1] = sh.ring(rows[7], 0.02)
    rings = udg.tube(mb, secs, 10, "hide", cap_start=False, cap_end=False, phase=TORSO_PHASE)
    # A V at the neck: the front of the top ring comes down (vertex 2 is the very front).
    top = rings[-1]
    mb.verts[top[2]].z -= 0.075
    mb.verts[top[1]].z -= 0.025
    mb.verts[top[3]].z -= 0.025
    skirt(mb, sh, 0.79, 0.5, 1.3, 0.07, "hide", "hide_dark", points=14)
    belt(mb, sh, 0.775, "pelt_dark", 0.03)
    # Laces down each side of the chest (sinew crosses).
    for row, z in ((rows[5], 1.02), (rows[4], 0.9)):
        sec = sh.ring(row, 0.016)
        for side in (1.0, -1.0):
            x = 0.42 * sec.rx * side
            y = sec.c.y + sec.ry * math.sqrt(1.0 - 0.42 ** 2) + 0.005
            flat_x(mb, V((x, y, z)), 0.03, 0.007, "sinew", CHEST if z > 0.95 else {"spine": 0.5, "chest": 0.5})


def gear_hide_leggings(mb: MeshBuilder, sh: Shape) -> None:
    rows = sh.torso()
    udg.tube(mb, [sh.ring(r, 0.014) for r in rows[0:3]], 10, "hide_dark", cap_end=False,
             phase=TORSO_PHASE)
    for n, side in SIDES:
        sec = leg_sections(sh, n, side, 0.016)
        udg.tube(mb, sec, 8, lambda i, k: "pelt_dark" if i == len(sec) - 2 else "hide_dark",
                 cap_start=False, phase=math.radians(22.5))


# The cap: a dome of hide over the head from its rim up, with a bone crest at the front.
def gear_hide_cap(mb: MeshBuilder, sh: Shape) -> None:
    out = 0.034 * HS
    segs, rows = 12, 4
    grid = []
    for j in range(rows):
        row = []
        for k in range(segs):
            theta = 15.0 + 360.0 * k / segs
            front = (math.sin(math.radians(theta)) + 1.0) / 2.0
            rim = CAP_RIM_BACK + (CAP_RIM_FRONT - CAP_RIM_BACK) * front ** 1.5
            rel = rim + (0.9 - rim) * j / (rows - 1)
            row.append(mb.vert(head_point(theta, rel, out), HEAD))
        grid.append(row)
    pole = mb.vert(head_point(90.0, 1.0, out), HEAD)
    panel = lambda k: "hide_light" if (k // 2) % 2 else "hide"  # noqa: E731
    for j in range(rows - 1):
        for k in range(segs):
            k2 = (k + 1) % segs
            mb.face([grid[j][k], grid[j][k2], grid[j + 1][k2], grid[j + 1][k]], panel(k), HEAD_C)
    for k in range(segs):
        mb.face([grid[-1][k], grid[-1][(k + 1) % segs], pole], panel(k), HEAD_C)
    # A rolled rim, a little proud of the dome.
    rim = []
    for k in range(segs):
        p = mb.verts[grid[0][k]]
        d = p - HEAD_C
        d.z = 0.0
        rim.append(mb.vert(p + d.normalized() * 0.014 + V((0, 0, -0.03)), HEAD))
    for k in range(segs):
        k2 = (k + 1) % segs
        mb.face([grid[0][k], grid[0][k2], rim[k2], rim[k]], "hide_dark", HEAD_C)
    # The crest: a fan of bone blades over the brow.
    base = head_point(90.0, 0.72, out)
    for i, a in enumerate((-44.0, -22.0, 0.0, 22.0, 44.0)):
        r = math.radians(a)
        length = 0.12 if i == 2 else 0.1
        tip = base + V((math.sin(r) * length, 0.02, math.cos(r) * length))
        udg.spike(mb, base, tip, 0.032, 4, HEAD, ("bone", "bone_shade")[i % 2], ref=(1, 0, 0),
                  flat=0.35, phase=0.0)


def glove(mb: MeshBuilder, sh: Shape, n: str, side: float) -> None:
    hd, fa = f"hand_{n}", f"forearm_{n}"
    gh = sh.limb * sh.k["hand"]
    g = sh.limb * sh.k["arm"]
    c = fist_centre(sh, side)
    # A mitten: the palm and the curled fingers in one.
    udg.ellipsoid(mb, c + V((0.0, 0.0, -0.045 * gh)), (0.115 * gh, 0.134 * gh, 0.172 * gh), 6, 4,
                  {hd: 1.0}, "hide", phase=math.radians(30))
    udg.spike(mb, c + s(V((-0.045, 0.085 * gh, 0.02)), side), c + s(V((-0.068, 0.17 * gh, -0.065)), side),
              0.05 * gh, 5, {hd: 1.0}, "hide")
    out = s(V((sh.arm_out, 0.0, 0.0)), side)
    elb, wri = s(ELBOW, side) + out, s(WRIST, side) + out
    a = elb.lerp(wri, 0.6)
    udg.tube(mb, [Section(a, 0.092 * g + 0.02, 0.088 * g + 0.02, {fa: 1.0}),
                  Section(wri + V((0, 0, -0.02)), 0.085 * g + 0.02, 0.078 * g + 0.02, {fa: 0.3, hd: 0.7})],
             8, "hide", cap_start=False, cap_end=False, phase=math.radians(22.5))
    m = a.lerp(wri, 0.45)
    udg.tube(mb, [Section(m + (a - wri) * 0.12, 0.09 * g + 0.028, 0.085 * g + 0.028, {fa: 1.0}),
                  Section(m - (a - wri) * 0.12, 0.09 * g + 0.028, 0.085 * g + 0.028, {fa: 0.6, hd: 0.4})],
             8, "sinew", cap_start=False, cap_end=False, phase=0.0)


def gear_hide_gloves(mb: MeshBuilder, sh: Shape) -> None:
    for n, side in SIDES:
        glove(mb, sh, n, side)


def boot(mb: MeshBuilder, sh: Shape, n: str, side: float) -> None:
    g = sh.limb * sh.k["leg"]
    ft, sn = f"foot_{n}", f"shin_{n}"
    c = foot_centre(sh, side)
    udg.ellipsoid(mb, c + V((0.0, 0.012, 0.004)), (0.124 * g, 0.182, 0.092), 8, 4, {ft: 1.0}, "hide",
                  deform=on_ground, phase=math.radians(22.5))
    out = s(V((sh.leg_out, 0.0, 0.0)), side)
    knee, ank = s(KNEE, side) + out, s(ANKLE, side) + out
    mid = knee.lerp(ank, 0.52)
    udg.tube(mb, [Section(ank + V((0, 0.0, -0.02)), 0.118 * g + 0.012, 0.12 * g + 0.012, {sn: 0.5, ft: 0.5}),
                  Section(mid, 0.128 * g + 0.02, 0.132 * g + 0.02, {sn: 1.0}),
                  Section(mid + V((0, 0, 0.035)), 0.142 * g + 0.024, 0.146 * g + 0.024, {sn: 1.0})],
             8, lambda i, k: "hide_light" if i == 1 else "hide", cap_start=False, cap_end=False,
             phase=math.radians(22.5))
    # Sinew ties round the ankle, with a bow at the front.
    tie = ank.lerp(mid, 0.3)
    udg.tube(mb, [Section(tie + V((0, 0, -0.014)), 0.124 * g + 0.02, 0.126 * g + 0.02, {sn: 0.8, ft: 0.2}),
                  Section(tie + V((0, 0, 0.014)), 0.124 * g + 0.02, 0.126 * g + 0.02, {sn: 0.8, ft: 0.2})],
             8, "sinew", cap_start=False, cap_end=False, phase=math.radians(22.5))
    bow = tie + V((0.0, 0.126 * g + 0.022, 0.0))
    for d in (-1.0, 1.0):
        udg.spike(mb, bow, bow + V((0.04 * d, 0.012, 0.01)), 0.018, 3, {sn: 1.0}, "sinew", ref=(0, 0, 1))


def gear_hide_boots(mb: MeshBuilder, sh: Shape) -> None:
    for n, side in SIDES:
        boot(mb, sh, n, side)


# The top of the cape and its collar: on his shoulders.
CAPE_TOP = 1.2


def gear_fur_cape(mb: MeshBuilder, sh: Shape) -> None:
    rows = sh.torso()
    shoulder = sh.ring(rows[6], 0.03)
    top, bottom = [], []
    n = 9
    for i in range(n):
        t = math.radians(206.0 + 128.0 * i / (n - 1))  # round the back, shoulder to shoulder
        top.append(V((math.cos(t) * shoulder.rx * 0.92, math.sin(t) * shoulder.ry * 1.1, CAPE_TOP)))
        z = 0.34 + (0.08 if i % 2 else 0.0)
        bottom.append(V((math.cos(t) * shoulder.rx * 1.12, math.sin(t) * shoulder.ry * 2.0 - 0.04, z)))

    def weights(p: Vector) -> dict:
        f = min(1.0, max(0.0, (CAPE_TOP - p.z) / 0.8))
        return mix(CHEST, {"spine": 0.6, "hips": 0.4}, f)

    udg.strip(mb, top, bottom, 0.022, weights, "fur", V((0.0, 0.05, 0.8)), inner_cell="fur_dark")
    # Shaggy layers: rows of long tufts lying down the back, as the concept's leaves of fur.
    for f, count, phase in ((0.3, 4, 0.5), (0.62, 5, 0.0)):
        for i in range(count):
            u = (i + 0.5 + phase * 0.0) / count * (n - 1)
            a, b = int(u), min(int(u) + 1, n - 1)
            frac = u - a
            p_top = top[a].lerp(top[b], frac)
            p_bot = bottom[a].lerp(bottom[b], frac)
            base = p_top.lerp(p_bot, f)
            outward = V((base.x, base.y - 0.05, 0.0)).normalized()
            base = base + outward * 0.02
            tip = base + V((0, 0, -0.2)) + outward * 0.05
            udg.spike(mb, base, tip, 0.075, 4, weights(base), ("fur_dark", "fur")[i % 2],
                      ref=tuple(outward.cross(V((0, 0, 1)))), flat=0.35, phase=0.0)
    # A shaggy collar of fur round the shoulders.
    for i in range(11):
        t = math.radians(192.0 + 156.0 * i / 10)
        b = V((math.cos(t) * shoulder.rx * 0.85, math.sin(t) * shoulder.ry * 1.05, CAPE_TOP))
        tip = b + V((math.cos(t) * 0.11, math.sin(t) * 0.08, 0.06 if i % 2 else 0.0))
        udg.spike(mb, b, tip, 0.078, 4, CHEST, ("fur", "fur_dark")[i % 2], phase=math.radians(45))


def necklace_cord(mb: MeshBuilder, sh: Shape):
    """A cord round the neck at the back, lying on the chest (over a tunic) at the front. Returns
    a function from an angle (90 is the front) to a point on it."""
    rows = sh.torso()
    ring = sh.ring(rows[7], 0.0)
    chest = sh.ring(rows[5], 0.0)
    rx, ry = ring.rx * 0.8, chest.ry + chest.c.y - ring.c.y + 0.035

    def at(deg: float) -> Vector:
        t = math.radians(deg)
        return V((math.cos(t) * rx, ring.c.y + math.sin(t) * ry, ring.c.z - 0.16 * max(0.0, math.sin(t)) ** 2))

    cord = [Section(at(math.degrees(TORSO_PHASE) + 30.0 * i), 0.008, 0.008, CHEST) for i in range(12)]
    cord.append(cord[0])
    udg.tube(mb, cord, 3, "pelt_dark", cap_start=False, cap_end=False, ref=(0, 0, 1))
    return at


def gear_tooth_necklace(mb: MeshBuilder, sh: Shape) -> None:
    at = necklace_cord(mb, sh)
    for deg in (50, 70, 90, 110, 130):
        b = at(deg) + V((0, 0.008, 0))
        length = 0.095 if deg == 90 else 0.068
        udg.spike(mb, b, b + V((0, 0.016, -length)), 0.021, 4, CHEST, "bone", ref=(1, 0, 0))
    for deg in (60, 80, 100, 120):
        udg.ellipsoid(mb, at(deg) + V((0, 0.01, -0.004)), (0.014, 0.012, 0.014), 4, 2, CHEST, "bone_shade")


def gear_shell_necklace(mb: MeshBuilder, sh: Shape) -> None:
    at = necklace_cord(mb, sh)
    for i, deg in enumerate((54, 72, 90, 108, 126)):
        b = at(deg) + V((0, 0.012, -0.03))
        size = 1.15 if deg == 90 else 1.0
        # A scallop: a flattened fan, ridged in a darker shell.
        udg.ellipsoid(mb, b, (0.03 * size, 0.011, 0.028 * size), 6, 2, CHEST,
                      lambda p, b=b: "shell_dark" if p.y > b.y + 0.004 and abs(p.x - b.x) < 0.012 else "shell",
                      phase=math.radians(30))


def gear_shell_ring(mb: MeshBuilder, sh: Shape) -> None:
    """A pearly band on his left hand's front finger."""
    n, side = "l", -1.0
    gh = sh.limb * sh.k["hand"]
    c = fist_centre(sh, side)
    f = c + s(V((-0.01, 0.075 * gh, -0.1 * gh)), side)
    w = {f"hand_{n}": 1.0}
    udg.tube(mb, [Section(f + V((0, 0, 0.012)), 0.074 * gh, 0.04 * gh, w),
                  Section(f + V((0, 0, -0.012)), 0.074 * gh, 0.04 * gh, w)],
             8, "pearl", cap_start=False, cap_end=False, ref=(1, 0, 0), phase=math.radians(22.5))
    udg.ellipsoid(mb, f + V((0.0, 0.04 * gh + 0.008, 0.0)), (0.02, 0.012, 0.02), 4, 2, w, "shell")


GEAR = {
    "pelt_loincloth": gear_pelt_loincloth,
    "hide_cap": gear_hide_cap,
    "hide_tunic": gear_hide_tunic,
    "hide_gloves": gear_hide_gloves,
    "hide_leggings": gear_hide_leggings,
    "hide_boots": gear_hide_boots,
    "fur_cape": gear_fur_cape,
    "tooth_necklace": gear_tooth_necklace,
    "shell_necklace": gear_shell_necklace,
    "shell_ring": gear_shell_ring,
}


# --- Animations -----------------------------------------------------------------------------------

def mirror(p: dict) -> dict:
    """The same pose on the other side."""
    out = {}
    for k, v in p.items():
        name = k.rstrip("@")
        loc = k.endswith("@")
        if name.endswith("_r"):
            name = name[:-2] + "_l"
        elif name.endswith("_l"):
            name = name[:-2] + "_r"
        if loc:
            out[name + "@"] = (-v[0], v[1], v[2])
        else:
            out[name] = (v[0], -v[1], -v[2])
    return out


def pose(*parts: dict, **bones) -> dict:
    out: dict = {}
    for p in parts:
        for k, v in p.items():
            if k in out:
                out[k] = tuple(a + b for a, b in zip(out[k], v))
            else:
                out[k] = tuple(v)
    for k, v in bones.items():
        key = k.replace("_at", "@")
        if key in out:
            out[key] = tuple(a + b for a, b in zip(out[key], v))
        else:
            out[key] = tuple(v)
    return out


def arms(r=(0, 0, 0), fr=(0, 0, 0), l=(0, 0, 0), fl=(0, 0, 0)) -> dict:
    """Arm angles: x swings forward (+) or back, y out to the side (+, either arm), z twists."""
    return {"upperarm_r": (r[0], -r[1], r[2]), "forearm_r": (fr[0], -fr[1], fr[2]),
            "upperarm_l": (l[0], l[1], -l[2]), "forearm_l": (fl[0], fl[1], -fl[2])}


# Standing at ease: arms a little out, elbows and knees soft.
STAND = pose(arms((2, 9, 0), (12, 0, 0), (2, 9, 0), (12, 0, 0)),
             thigh_r=(4, 2, 0), thigh_l=(4, -2, 0), shin_r=(-7, 0, 0), shin_l=(-7, 0, 0),
             foot_r=(3, 0, 0), foot_l=(3, 0, 0), hips_at=(0, 0, -0.008), spine=(-2, 0, 0))
# Feet planted wide, knees bent: fighting and working.
WIDE = pose(thigh_r=(10, -12, 0), thigh_l=(-6, 12, 0), shin_r=(-22, 0, 0), shin_l=(-14, 0, 0),
            foot_r=(10, 10, 0), foot_l=(14, -10, 0), hips_at=(0, 0, -0.06))


def idle() -> list:
    breathe = pose(STAND, spine=(1.5, 0, 0), chest=(-2.5, 0, 0), head=(2, 0, 0),
                   upperarm_r=(0, -1.5, 0), upperarm_l=(0, 1.5, 0), hips_at=(0, 0, 0.004))
    look = pose(STAND, head=(0, 0, 6), neck=(0, 0, 3))
    return [(0.0, STAND), (1.2, breathe), (2.4, STAND), (3.2, look), (3.6, STAND)]


def walk() -> list:
    # A rolling caveman walk: contact (right heel down), passing, and the mirror of both.
    contact = pose(arms((-22, 8, 0), (14, 0, 0), (24, 8, 0), (26, 0, 0)),
                   thigh_r=(36, 0, 0), shin_r=(-6, 0, 0), foot_r=(16, 0, 0),
                   thigh_l=(-26, 0, 0), shin_l=(-14, 0, 0), foot_l=(22, 0, 0),
                   hips=(0, 0, 6), chest=(0, 0, -9), spine=(-4, 0, 0), hips_at=(0, 0, -0.03))
    passing = pose(arms((0, 8, 0), (14, 0, 0), (2, 8, 0), (16, 0, 0)),
                   thigh_r=(-2, 0, 0), shin_r=(-6, 0, 0), foot_r=(2, 0, 0),
                   thigh_l=(26, 0, 0), shin_l=(-58, 0, 0), foot_l=(-8, 0, 0),
                   hips=(0, 3, 0), spine=(-4, 0, 0), hips_at=(0, 0, 0.012))
    return [(0.0, contact), (0.25, passing), (0.5, mirror(contact)), (0.75, mirror(passing))]


def run() -> list:
    lean = dict(spine=(-10, 0, 0), chest=(-4, 0, 0), head=(10, 0, 0))
    contact = pose(arms((-38, 10, 0), (80, 0, 0), (40, 10, 0), (85, 0, 0)), lean,
                   thigh_r=(50, 0, 0), shin_r=(-18, 0, 0), foot_r=(10, 0, 0),
                   thigh_l=(-40, 0, 0), shin_l=(-40, 0, 0), foot_l=(-10, 0, 0),
                   hips=(0, 0, 9), chest=(0, 0, -14), hips_at=(0, 0, -0.06))
    flight = pose(arms((-10, 10, 0), (85, 0, 0), (14, 10, 0), (85, 0, 0)), lean,
                  thigh_r=(-20, 0, 0), shin_r=(-34, 0, 0), foot_r=(-10, 0, 0),
                  thigh_l=(64, 0, 0), shin_l=(-100, 0, 0), foot_l=(0, 0, 0),
                  hips=(0, 3, 0), hips_at=(0, 0, 0.03))
    return [(0.0, contact), (0.18, flight), (0.36, mirror(contact)), (0.54, mirror(flight))]


def attack_club() -> list:
    windup = pose(WIDE, arms((165, 14, 0), (55, 0, 0), (40, 25, 0), (40, 0, 0)),
                  spine=(8, 0, -14), chest=(4, 0, -14), head=(-4, 0, 14))
    smash = pose(WIDE, arms((55, 4, 0), (8, 0, 0), (20, 20, 0), (30, 0, 0)), hand_r=(-35, 0, 0),
                 spine=(-22, 0, 10), chest=(-10, 0, 10), head=(14, 0, -10), hips_at=(0, 0.03, -0.1))
    follow = pose(WIDE, arms((28, 2, 0), (10, 0, 0), (12, 16, 0), (24, 0, 0)), hand_r=(-28, 0, 0),
                  spine=(-26, 0, 12), chest=(-8, 0, 10), head=(18, 0, -10), hips_at=(0, 0.03, -0.1))
    return [(0.0, STAND), (0.24, windup), (0.38, smash), (0.55, follow), (0.8, STAND)]


def attack_spear() -> list:
    back = pose(WIDE, arms((-25, 18, 0), (100, 0, 0), (45, 8, 0), (50, 0, 0)), hand_r=(-70, 0, 0),
                spine=(2, 0, -18), chest=(0, 0, -12), head=(0, 0, 20))
    thrust = pose(arms((82, 2, 0), (6, 0, 0), (70, -8, 0), (30, 0, 0)), hand_r=(-62, 0, 0),
                  thigh_r=(32, -6, 0), shin_r=(-30, 0, 0), foot_r=(-2, 6, 0),
                  thigh_l=(-22, 10, 0), shin_l=(-18, 0, 0), foot_l=(28, -8, 0),
                  spine=(-16, 0, 12), chest=(-6, 0, 8), head=(16, 0, -14), hips_at=(0, 0.08, -0.08))
    return [(0.0, STAND), (0.2, back), (0.33, thrust), (0.48, thrust), (0.7, STAND)]


def attack_dagger() -> list:
    cocked = pose(WIDE, arms((95, 55, -30), (75, 0, 0), (35, 20, 0), (40, 0, 0)),
                  spine=(0, 0, -20), chest=(0, 0, -14), head=(0, 0, 18))
    slash = pose(WIDE, arms((70, -35, 20), (15, 0, 0), (20, 30, 0), (30, 0, 0)),
                 spine=(-12, 0, 18), chest=(-6, 0, 14), head=(6, 0, -14), hips_at=(0, 0.02, -0.07))
    return [(0.0, STAND), (0.13, cocked), (0.25, slash), (0.33, slash), (0.5, STAND)]


def attack_punch() -> list:
    cocked = pose(WIDE, arms((-25, 15, 0), (115, 0, 0), (40, 10, 0), (100, 0, 0)),
                  spine=(0, 0, -16), chest=(0, 0, -10), head=(0, 0, 14))
    punch = pose(WIDE, arms((85, 2, 0), (4, 0, 0), (20, 15, 0), (110, 0, 0)),
                 spine=(-10, 0, 16), chest=(-4, 0, 12), head=(8, 0, -14), hips_at=(0, 0.03, -0.07))
    return [(0.0, STAND), (0.13, cocked), (0.23, punch), (0.3, punch), (0.5, STAND)]


def attack_slingshot() -> list:
    # The left arm holds the sling out; the right draws the band back to the cheek.
    draw = pose(WIDE, arms((80, -18, 0), (130, 0, 0), (85, 12, 0), (4, 0, 0)),
                spine=(0, 0, -10), chest=(2, 0, -18), head=(0, 0, 22))
    release = pose(WIDE, arms((70, 15, 0), (75, 0, 0), (85, 12, 0), (4, 0, 0)),
                   spine=(0, 0, -10), chest=(4, 0, -20), head=(0, 0, 22))
    return [(0.0, STAND), (0.28, draw), (0.46, draw), (0.52, release), (0.65, release), (0.9, STAND)]


def attack_staff() -> list:
    raise_ = pose(WIDE, arms((130, 10, 0), (20, 0, 0), (40, 30, 0), (35, 0, 0)), hand_r=(-60, 0, 0),
                  spine=(6, 0, -6), chest=(4, 0, -6), head=(-8, 0, 4))
    point = pose(WIDE, arms((85, -4, 0), (4, 0, 0), (55, 35, 0), (12, 0, 0)), hand_r=(-58, 0, 0),
                 spine=(-12, 0, 8), chest=(-4, 0, 6), head=(6, 0, -4), hips_at=(0, 0.03, -0.07))
    return [(0.0, STAND), (0.22, raise_), (0.36, point), (0.5, point), (0.8, STAND)]


def cast() -> list:
    # The staff held high, the other hand open towards the target.
    up = pose(WIDE, arms((150, 36, 0), (0, 0, 0), (60, 45, 0), (25, 0, 0)), hand_r=(-60, 0, 0),
              spine=(8, 0, 0), chest=(6, 0, 0), head=(-14, 0, 0))
    return [(0.0, STAND), (0.3, up), (0.7, up), (1.0, STAND)]


def hit() -> list:
    flinch = pose(STAND, arms((30, 40, 0), (30, 0, 0), (30, 40, 0), (30, 0, 0)),
                  spine=(14, 0, 0), chest=(10, 0, 0), head=(18, 0, 0), hips_at=(0, -0.05, -0.02),
                  thigh_r=(8, 0, 0), shin_r=(-14, 0, 0))
    return [(0.0, STAND), (0.08, flinch), (0.2, flinch), (0.45, STAND)]


def die() -> list:
    stagger = pose(arms((30, 45, 0), (25, 0, 0), (40, 35, 0), (30, 0, 0)),
                   spine=(18, 0, 6), chest=(10, 0, 0), head=(16, 0, 0),
                   thigh_r=(30, 0, 0), shin_r=(-55, 0, 0), thigh_l=(10, 0, 0), shin_l=(-30, 0, 0),
                   hips_at=(0, -0.04, -0.12))
    falling = pose(arms((40, 60, 0), (20, 0, 0), (50, 55, 0), (25, 0, 0)),
                   root=(55, 0, 0), root_at=(0, -0.15, 0.02), spine=(8, 0, 0), head=(-10, 0, 0),
                   thigh_r=(45, 0, 0), shin_r=(-40, 0, 0), thigh_l=(30, 0, 0), shin_l=(-35, 0, 0))
    down = pose(arms((25, 72, 0), (15, 0, 0), (30, 68, 0), (25, 0, 0)),
                root=(88, 0, 0), root_at=(0, -0.28, 0.13), spine=(0, 0, 0), head=(-22, 0, 8),
                thigh_r=(38, -8, 0), shin_r=(-48, 0, 0), thigh_l=(18, 10, 0), shin_l=(-22, 0, 0),
                foot_r=(-20, 0, 0), foot_l=(-25, 0, 0))
    return [(0.0, STAND), (0.25, stagger), (0.55, falling), (0.8, down), (1.0, down)]


def gather_loop(up: dict, strike: dict, settle: dict | None = None) -> list:
    """A 0.9 s loop striking at 0.45 s (PlayerView.STRIKE_AT of PlayerView.GATHER_SWING_S)."""
    keys = [(0.0, up), (0.3, mix_pose(up, strike, 0.35)), (0.45, strike)]
    if settle:
        keys.append((0.6, settle))
    return keys


def mix_pose(a: dict, b: dict, t: float) -> dict:
    out = {}
    for k in set(a) | set(b):
        va = a.get(k, (0, 0, 0))
        vb = b.get(k, (0, 0, 0))
        out[k] = tuple(x + (y - x) * t for x, y in zip(va, vb))
    return out


def chop() -> list:
    up = pose(WIDE, arms((110, 62, 0), (50, 0, 0), (52, 6, 0), (95, 0, 0)), hand_r=(10, 0, 0),
              spine=(-6, 0, -16), chest=(0, 0, -10), head=(0, 0, 18))
    strike = pose(WIDE, arms((55, -18, 0), (10, 0, 0), (62, 25, 0), (12, 0, 0)), hand_r=(-55, 0, 0),
                  spine=(-18, 0, 18), chest=(-6, 0, 10), head=(8, 0, -24), hips_at=(0, 0.02, -0.08))
    settle = pose(WIDE, arms((50, -15, 0), (14, 0, 0), (58, 22, 0), (16, 0, 0)), hand_r=(-50, 0, 0),
                  spine=(-18, 0, 14), chest=(-6, 0, 8), head=(8, 0, -20), hips_at=(0, 0.02, -0.08))
    return gather_loop(up, strike, settle)


def mine() -> list:
    up = pose(WIDE, arms((170, 8, 0), (40, 0, 0), (165, 8, 0), (45, 0, 0)),
              spine=(8, 0, 0), chest=(4, 0, 0), head=(-6, 0, 0))
    strike = pose(WIDE, arms((48, 6, 0), (8, 0, 0), (52, 6, 0), (12, 0, 0)), hand_r=(-40, 0, 0),
                  spine=(-38, 0, 0), chest=(-8, 0, 0), head=(18, 0, 0), hips_at=(0, -0.04, -0.12))
    settle = pose(strike, spine=(4, 0, 0))
    return gather_loop(up, strike, settle)


def dig() -> list:
    up = pose(WIDE, arms((60, 14, 0), (60, 0, 0), (40, -5, 0), (75, 0, 0)),
              spine=(-14, 0, 0), head=(10, 0, 0))
    strike = pose(WIDE, arms((60, 14, 0), (70, 0, 0), (18, -5, 0), (60, 0, 0)),
                  thigh_r=(30, 0, 0), shin_r=(-30, 0, 0),
                  spine=(-34, 0, 0), chest=(-8, 0, 0), head=(20, 0, 0), hips_at=(0, -0.03, -0.14))
    return gather_loop(up, strike, pose(strike, spine=(6, 0, 0), hips_at=(0, 0, 0.03)))


def fish() -> list:
    up = pose(WIDE, arms((120, 10, 0), (0, 0, 0), (75, 10, 0), (70, 0, 0)), hand_r=(0, 0, 180),
              spine=(-6, 0, -6), head=(18, 0, 0))
    strike = pose(WIDE, arms((75, 2, 0), (55, 0, 0), (28, 15, 0), (35, 0, 0)), hand_r=(0, 0, 180),
                  spine=(-34, 0, 4), chest=(-6, 0, 0), head=(24, 0, 0), hips_at=(0, 0.02, -0.1))
    return gather_loop(up, strike, pose(strike, spine=(4, 0, 0)))


def pick() -> list:
    # Squat down and pull a herb up.
    squat = dict(thigh_r=(70, -14, 0), thigh_l=(70, 14, 0), shin_r=(-110, 0, 0), shin_l=(-110, 0, 0),
                 foot_r=(30, 10, 0), foot_l=(30, -10, 0), hips_at=(0, -0.1, -0.3), spine=(-30, 0, 0),
                 head=(20, 0, 0))
    reach = pose(squat, arms((55, 5, 0), (10, 0, 0), (35, 25, 0), (40, 0, 0)))
    pull = pose(squat, arms((35, 5, 0), (55, 0, 0), (30, 25, 0), (40, 0, 0)), spine=(6, 0, 0))
    return [(0.0, reach), (0.35, reach), (0.45, pull), (0.7, pull)]


def make() -> list:
    # Hunched over a station, knocking with the right hand.
    hunch = dict(spine=(-22, 0, 0), chest=(-8, 0, 0), head=(18, 0, 0))
    up = pose(WIDE, hunch, arms((70, 5, 0), (100, 0, 0), (50, 10, 0), (45, 0, 0)))
    strike = pose(WIDE, hunch, arms((50, 5, 0), (35, 0, 0), (50, 10, 0), (45, 0, 0)))
    return gather_loop(up, strike)


def carry(keys: list, forearm: float = 68.0) -> list:
    """The same keys with his right forearm raised in front of him, so a long item in his fist (a
    spear, staff, fishing spear or shovel) stands upright as he idles, walks and runs: the
    concept's Krag. The arm still swings a little with the stride."""
    out = []
    for t, p in keys:
        q = dict(p)
        ux = q.get("upperarm_r", (0, 0, 0))[0]
        q["upperarm_r"] = (12.0 + 0.2 * ux, -12.0, 0.0)
        q["forearm_r"] = (forearm, 0.0, 0.0)
        out.append((t, q))
    return out


# Animations whose feet leave the ground (a run's flight, a fall): every other one is planted, its
# hips moved up or down each frame so the lower foot is on the ground (udg.action's feet).
AIRBORNE = ("run", "run_carry", "die")

# name: (keys, length in seconds, loops). PlayerView (client/entities/player/player_view.gd)
# picks between them; the gathering ones are GATHER_SWING_S long and strike at STRIKE_AT.
ANIMATIONS = {
    "idle": (idle, 3.6, True),
    "walk": (walk, 1.0, True),
    "run": (run, 0.72, True),
    "idle_carry": (lambda: carry(idle()), 3.6, True),
    "walk_carry": (lambda: carry(walk()), 1.0, True),
    "run_carry": (lambda: carry(run(), 80.0), 0.72, True),
    "attack_punch": (attack_punch, 0.5, False),
    "attack_club": (attack_club, 0.8, False),
    "attack_spear": (attack_spear, 0.7, False),
    "attack_dagger": (attack_dagger, 0.5, False),
    "attack_slingshot": (attack_slingshot, 0.9, False),
    "attack_staff": (attack_staff, 0.8, False),
    "cast": (cast, 1.0, False),
    "hit": (hit, 0.45, False),
    "die": (die, 1.0, False),
    "chop": (chop, 0.9, True),
    "mine": (mine, 0.9, True),
    "dig": (dig, 0.9, True),
    "fish": (fish, 0.9, True),
    "pick": (pick, 0.9, True),
    "make": (make, 0.9, True),
}


# --- Build ----------------------------------------------------------------------------------------

def main() -> None:
    out = Path(udg.arg_value("--out", str(udg.REPO / "client" / "assets" / "models" / "caveman.glb")))
    preview = udg.arg_value("--preview")
    udg.reset_scene()
    pal = udg.Palette()
    mat = udg.palette_material(udg.REPO / "client" / "assets" / "models" / "palette.png" if preview else None)
    shapes = [Shape(b) for b in APPEARANCE["body_types"]]
    arm_obj = udg.armature("Armature", bones(shapes))
    counts: dict[str, int] = {}

    def made(mb: MeshBuilder):
        counts[mb.name] = mb.triangles()
        return mb.build(arm_obj, mat)

    for sh in shapes:
        for group, fn in (("body", body), ("legs", legs), ("hands", hands), ("feet", feet)):
            mb = MeshBuilder(f"{group}__{sh.id}", pal)
            fn(mb, sh)
            made(mb)
        for item, fn in GEAR.items():
            mb = MeshBuilder(f"gear__{item}__{sh.id}", pal)
            fn(mb, sh)
            obj = made(mb)
            if item in COVERS:
                # A node extra (Godot imports it as the part's metadata): what this piece covers.
                obj["udg_covers"] = COVERS[item]
    for hs in APPEARANCE["hair_styles"]:
        if hs["id"] in HAIR:
            mb = MeshBuilder(f"hair__{hs['id']}", pal)
            HAIR[hs["id"]](mb)
            made(mb)
            mb = MeshBuilder(f"hair__{hs['id']}__capped", pal)
            HAIR_CAPPED[hs["id"]](mb)
            made(mb)
        elif hs["id"] != "bald":
            raise SystemExit(f"caveman.py: no hair model for {hs['id']} (data/appearance.json)")
    for bd in APPEARANCE["beards"]:
        if bd["id"] in BEARDS:
            mb = MeshBuilder(f"beard__{bd['id']}", pal)
            BEARDS[bd["id"]](mb)
            made(mb)
        elif bd["id"] != "none":
            raise SystemExit(f"caveman.py: no beard model for {bd['id']} (data/appearance.json)")
    for name, (fn, length, loop) in ANIMATIONS.items():
        udg.action(arm_obj, name, length, fn(), loop, feet=() if name in AIRBORNE else ("foot_r", "foot_l"))
    for name in sorted(counts):
        print(f"udg: {name}: {counts[name]} triangles")
    if preview:
        previews(Path(preview), arm_obj)
    udg.export_glb(out, SCRIPT, INPUTS)


HIDE_SET = ["hide_cap", "hide_tunic", "hide_gloves", "hide_leggings", "hide_boots", "fur_cape",
            "tooth_necklace", "shell_ring"]


def parts_for(body_type: str, hair: str, beard: str, gear: list[str]) -> set[str]:
    """The parts a look shows, as the client picks them (CavemanModel._show_parts)."""
    covered = {COVERS[g] for g in gear if g in COVERS}
    want = {f"body__{body_type}", f"beard__{beard}"} | {f"gear__{g}__{body_type}" for g in gear}
    want |= {f"{group}__{body_type}" for group in ("legs", "hands", "feet") if group not in covered}
    want.add(f"hair__{hair}__capped" if "hair" in covered else f"hair__{hair}")
    return want


def previews(out_dir: Path, arm_obj) -> None:
    import bpy

    looks = {
        "sturdy": ("sturdy", "shaggy", "short", ["pelt_loincloth"]),
        "lean": ("lean", "long", "stubble", ["pelt_loincloth"]),
        "broad": ("broad", "topknot", "long", ["pelt_loincloth"]),
        "grug": ("broad", "shaggy", "short", ["pelt_loincloth", "fur_cape"]),
        "krag": ("broad", "topknot", "short", ["hide_tunic", "hide_leggings", "tooth_necklace"]),
        "short": ("sturdy", "short", "none", ["pelt_loincloth"]),
        "bald": ("sturdy", "bald", "none", []),
        "hide": ("sturdy", "shaggy", "short", HIDE_SET),
        "hidelean": ("lean", "long", "stubble", HIDE_SET),
        "hidebroad": ("broad", "topknot", "long", HIDE_SET),
        "shells": ("sturdy", "short", "short", ["pelt_loincloth", "shell_necklace", "shell_ring"]),
    }

    def show(fname: str) -> None:
        key = fname.split("-")[0]
        b, h, bd, gear = looks.get(key, looks["sturdy"])
        want = parts_for(b, h, bd, gear)
        for ob in bpy.data.objects:
            if ob.type == "MESH":
                ob.hide_render = ob.name not in want

    shots = []
    for key in looks:
        shots.append((f"{key}-front.png", "", 0.0, 0.0))
    for key in ("hide", "hidelean", "hidebroad", "grug"):
        shots += [(f"{key}-back.png", "", 0.0, 180.0), (f"{key}-q.png", "", 0.0, 35.0)]
    for key in ("sturdy", "lean", "broad", "krag", "short", "bald", "hide"):
        shots.append((f"{key}-head.png", "", 0.0, 25.0, 1.6, 0.7))
    for key in ("sturdy",):
        shots += [(f"{key}-side.png", "", 0.0, 90.0), (f"{key}-back.png", "", 0.0, 180.0),
                  (f"{key}-q.png", "", 0.0, 35.0)]
    for name, (fn, length, loop) in ANIMATIONS.items():
        keys = fn()
        for i, (t, _) in enumerate(keys):
            shots.append((f"hide-{name}-{i}.png", name, min(t, length - 1.0 / udg.FPS), 60.0))
    udg.render_previews(out_dir, arm_obj, shots, show)


main()
