"""Shared pieces of the creature models (docs/design/art.md#the-dinosaurs): painting faces by where
they face, poses, an action that keeps the feet planted while the whole body can still leave the
ground, and the raptor (the small raptor and the Raptor matriarch are both built from it).

A creature's body is coloured from the palette's creature row (row 6): the client draws those
squares from the creature's data colour (data/creatures/*.json model.colour), so a new colour is a
line of data. Eyes, claws, teeth and the small raptor's crest are fixed palette colours (row 7, and
bone and mouth from row 1).
"""

import math

import bpy
from mathutils import Euler, Matrix, Quaternion, Vector

import udg_blender as udg
from udg_blender import Bone, MeshBuilder, Section

V = Vector
SIDES = (("r", 1.0), ("l", -1.0))  # a creature's right is +X (it faces +Y)


def s(v, side: float) -> Vector:
    """A point on the given side (+1 right, -1 left)."""
    return V((v[0] * side, v[1], v[2]))


# --- Painting ----------------------------------------------------------------------------------

def paint(mb: MeshBuilder, start: int, fn) -> None:
    """Recolours the faces made since `start` (a count of mb.faces): fn(centre, outward normal,
    cell) -> cell."""
    for i in range(start, len(mb.faces)):
        idx, cell = mb.faces[i]
        centre = sum((mb.verts[j] for j in idx), Vector()) / len(idx)
        n = mb._normal(list(idx))
        n = n.normalized() if n.length > 1e-9 else Vector((0.0, 0.0, 1.0))
        mb.faces[i] = (idx, fn(centre, n, cell))


def faces(mb: MeshBuilder) -> int:
    return len(mb.faces)


# --- Poses -------------------------------------------------------------------------------------

def pose(*parts: dict, **bones) -> dict:
    """Poses added together; keyword bones too (name_at for a bone's "@" location)."""
    out: dict = {}
    for p in list(parts) + [{k.replace("_at", "@"): v for k, v in bones.items()}]:
        for k, v in p.items():
            out[k] = tuple(a + b for a, b in zip(out[k], v)) if k in out else tuple(v)
    return out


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
        out[name + ("@" if loc else "")] = (-v[0], v[1], v[2]) if loc else (v[0], -v[1], -v[2])
    return out


def blend(a: dict, b: dict, t: float) -> dict:
    out = {}
    for k in set(a) | set(b):
        va = a.get(k, (0, 0, 0))
        vb = b.get(k, (0, 0, 0))
        out[k] = tuple(x + (y - x) * t for x, y in zip(va, vb))
    return out


# --- Actions -------------------------------------------------------------------------------------

def action(arm, name: str, length: float, keys: list, loop: bool, feet: tuple = (),
           lift: str = "hips", air: bool = False) -> bpy.types.Action:
    """udg.action for creatures, with any number of feet: every deforming bone and root and hips
    keyed on every frame. With feet, each frame is planted (lift raised or lowered so the lowest
    sole is on the ground). With air too, root's keyed height ("root@" z) is added after planting,
    so a leap or a hop leaves the ground by exactly that much and lands on it."""
    act = bpy.data.actions.new(name)
    act.use_fake_user = True
    if arm.animation_data is None:
        arm.animation_data_create()
    arm.animation_data.action = act
    frames = round(length * udg.FPS)
    moving = ("root", "hips")
    rest = {pb.name: pb.bone.matrix_local.to_quaternion() for pb in arm.pose.bones}
    animated = [pb for pb in arm.pose.bones if pb.bone.use_deform or pb.name in moving]
    soles = []
    for n in feet:
        bone = arm.data.bones[n]
        heel = Vector((bone.head_local.x, bone.head_local.y - 0.02, 0.0))
        toe = Vector((bone.tail_local.x, bone.tail_local.y, 0.0))
        soles.append((arm.pose.bones[n], bone.matrix_local.inverted(), (heel, toe)))
    root = arm.pose.bones["root"]
    for f in range(frames + 1):
        at = f / udg.FPS
        locs = {}
        for pb in animated:
            deg = udg.sample(keys, length, loop, at, pb.name)
            q = Euler([math.radians(d) for d in deg], "XYZ").to_quaternion()
            r = rest[pb.name]
            pb.rotation_quaternion = r.inverted() @ q @ r
            if pb.name in moving:
                loc = Vector(udg.sample(keys, length, loop, at, pb.name + "@"))
                locs[pb.name] = loc
                pb.location = r.inverted() @ loc
        height = 0.0
        if soles:
            if air:
                height = locs["root"].z
                root.location = rest["root"].inverted() @ Vector((locs["root"].x, locs["root"].y, 0.0))
            bpy.context.view_layer.update()
            low = min((pb.matrix @ to_bone @ p).z for pb, to_bone, points in soles for p in points)
            pb = arm.pose.bones[lift]
            pb.location = rest[lift].inverted() @ (locs[lift] - Vector((0.0, 0.0, low)))
            if air:
                root.location = rest["root"].inverted() @ Vector((locs["root"].x, locs["root"].y, height))
        for pb in animated:
            pb.keyframe_insert("rotation_quaternion", frame=f, group=pb.name)
            if pb.name in moving:
                pb.keyframe_insert("location", frame=f, group=pb.name)
    act.frame_range = (0, frames)
    arm.animation_data.action = None
    for pb in arm.pose.bones:
        pb.rotation_quaternion = Quaternion()
        pb.location = Vector()
    return act


def measure_stride(arm, act_name: str, feet: tuple, frames: int = 120) -> float:
    """How far the planted foot (the lowest) travels backwards (-Y) through one cycle: the stride
    the client must move the creature for its feet not to slide (CreatureModel's gaits)."""
    act = bpy.data.actions[act_name]
    arm.animation_data.action = act
    start, end = act.frame_range
    scene = bpy.context.scene
    travel = 0.0

    def where(t: float):
        scene.frame_set(int(math.floor(t)), subframe=t - math.floor(t))
        pts = [arm.matrix_world @ arm.pose.bones[n].head for n in feet]
        return pts

    for k in range(frames):
        t0 = start + (end - start) * k / frames
        t1 = start + (end - start) * (k + 1) / frames
        a = where(t0)
        low = min(range(len(feet)), key=lambda i: a[i].z)
        b = where(t1)
        travel += max(0.0, a[low].y - b[low].y)
    arm.animation_data.action = None
    for pb in arm.pose.bones:
        pb.rotation_quaternion = Quaternion()
        pb.location = Vector()
    scene.frame_set(0)
    return travel


# --- The raptor ----------------------------------------------------------------------------------

class RaptorSpec:
    """How one raptor differs from another. The skeleton is the same, so the animations are too."""

    def __init__(self, **kw) -> None:
        self.girth = 1.0        # body, neck and leg thickness
        self.head = 1.2         # head size
        self.sides = 8          # vertices round the body
        self.crest_cell = "crest_rust"
        self.mane = False       # the matriarch's mane down her neck and back
        self.scars = False
        self.teeth = 3          # upper teeth each side
        self.stripes = 0.13     # stripe spacing along the back and tail (metres)
        self.limb_sides = 6     # vertices round the legs
        self.brow_cell = "creature"
        self.chest = 1.0        # how deep the chest is (the belly drops, the back stays)
        self.neck = 1.0         # neck thickness, on top of girth
        self.jaw = 1.0          # lower jaw depth
        self.stripe_cell = "creature_stripe"
        self.mane_size = 1.0    # the mane's feather length
        self.chest_width = 0.3  # how much the deeper chest widens too (0: deeper only)
        self.chest_profile = (0.5, 1.0, 1.0, 0.7, 0.3)  # how much of the chest each torso section gets
        self.neck_top = None    # where the head turns, for an S-curved neck held up (None: NECK_TOP)
        self.leg_girth = None   # leg thickness (None: girth)
        self.arm_girth = None   # arm thickness (None: girth)
        self.legs = 1.0         # leg length: stretches the legs and lifts the rest of her
        self.thigh = 1.0        # thigh thickness, on top of leg_girth
        self.tail_length = 1.0  # the tail's length, behind the hips
        self.arm_length = 1.0   # arm length, from the shoulder
        self.arm_reach = 0.0    # arms turned forward and up at the shoulder at rest (degrees)
        self.claws = 1.0        # claw size (the sickle claws and the hands')
        self.size = 1.0         # everything, after the rest (the data's model.scale is on top)
        self.__dict__.update(kw)
        self.leg_girth = self.girth if self.leg_girth is None else self.leg_girth
        self.arm_girth = self.girth if self.arm_girth is None else self.arm_girth


# The skeleton (Blender: Z up, facing +Y), at scale 1. data/creatures/*.json model.scale sizes it.
HIP_Z = 0.66
NECK_TOP = V((0.0, 0.5, 1.0))  # where the head turns
THIGH = V((0.12, 0.02, 0.62))
KNEE = V((0.14, 0.17, 0.38))
ANKLE = V((0.14, -0.04, 0.15))
BALL = V((0.14, 0.0, 0.03))
TOE_TIP = V((0.14, 0.15, 0.03))
SHOULDER = V((0.09, 0.37, 0.7))
ELBOW = V((0.15, 0.42, 0.56))
WRIST = V((0.14, 0.55, 0.54))
HAND_TIP = V((0.12, 0.63, 0.46))
TAIL = [V((0, -0.05, 0.66)), V((0, -0.38, 0.665)), V((0, -0.72, 0.645)), V((0, -1.02, 0.615)),
        V((0, -1.34, 0.58))]


def top(sp: "RaptorSpec") -> Vector:
    """Where the head turns on the neck."""
    return NECK_TOP if sp.neck_top is None else V(sp.neck_top)


TAIL_FROM = -0.1  # tail_length stretches what's behind this (y)
LEG_BONES = ("thigh_", "shin_", "foot_", "toe_")
ARM_BONES = ("upperarm_", "forearm_", "hand_")


def _share(w: dict, prefixes: tuple) -> float:
    total = sum(w.values()) or 1.0
    return sum(v for k, v in w.items() if k.startswith(prefixes)) / total


def _plain(sp: "RaptorSpec") -> bool:
    return (sp.legs == 1.0 and sp.arm_length == 1.0 and sp.arm_reach == 0.0 and sp.size == 1.0
            and sp.tail_length == 1.0)


def reshape(p, w: dict, sp: "RaptorSpec") -> Vector:
    """A point of the raptor as built (weights w) moved for the spec's proportions: an arm's
    length (from the shoulder) and reach (turned forward and up about it), longer legs (the legs
    stretched up from the ground, everything else lifted with the hips), then all of it by size."""
    p = V(p)
    a = _share(w, ARM_BONES)
    if a > 0.0 and (sp.arm_length != 1.0 or sp.arm_reach != 0.0):
        sh = s(SHOULDER, 1.0 if p.x >= 0.0 else -1.0)
        d = (p - sh) * (1.0 + (sp.arm_length - 1.0) * a)
        d = Matrix.Rotation(math.radians(sp.arm_reach * a), 3, "X") @ d
        p = sh + d
    if sp.tail_length != 1.0 and p.y < TAIL_FROM:
        p.y = TAIL_FROM + (p.y - TAIL_FROM) * sp.tail_length
    if sp.legs != 1.0:
        k = _share(w, LEG_BONES)
        p.z = p.z * sp.legs * k + (p.z + (sp.legs - 1.0) * HIP_Z) * (1.0 - k)
    return p * sp.size


def raptor_bones(sp: "RaptorSpec") -> list:
    out = _raptor_bones(sp)
    if not _plain(sp):
        for b in out:
            w = {b.name: 1.0}
            b.head = b.head * sp.size if b.name == "root" else reshape(b.head, w, sp)
            b.tail = b.tail * sp.size if b.name == "root" else reshape(b.tail, w, sp)
    return out


def _raptor_bones(sp: "RaptorSpec") -> list:
    out = [
        Bone("root", (0, 0, 0), (0, 0.25, 0), None, deform=False),
        Bone("hips", (0, -0.05, HIP_Z), (0, 0.18, 0.7), "root"),
        Bone("chest", (0, 0.18, 0.7), (0, 0.4, 0.78), "hips"),
        Bone("neck", (0, 0.4, 0.78), top(sp), "chest"),
        Bone("head", top(sp), H(sp, 0, 0.3, 0), "neck"),
        Bone("jaw", H(sp, 0, 0.03, -0.04), H(sp, 0, 0.3, -0.06), "head"),
    ]
    parent = "hips"
    for i in range(4):
        out.append(Bone(f"tail_{i + 1}", TAIL[i], TAIL[i + 1], parent))
        parent = f"tail_{i + 1}"
    for n, side in SIDES:
        out += [
            Bone(f"thigh_{n}", s(THIGH, side), s(KNEE, side), "hips"),
            Bone(f"shin_{n}", s(KNEE, side), s(ANKLE, side), f"thigh_{n}"),
            Bone(f"foot_{n}", s(ANKLE, side), s(BALL, side), f"shin_{n}"),
            Bone(f"toe_{n}", s(BALL, side), s(TOE_TIP, side), f"foot_{n}"),
            Bone(f"upperarm_{n}", s(SHOULDER, side), s(ELBOW, side), "chest"),
            Bone(f"forearm_{n}", s(ELBOW, side), s(WRIST, side), f"upperarm_{n}"),
            Bone(f"hand_{n}", s(WRIST, side), s(HAND_TIP, side), f"forearm_{n}"),
        ]
    return out


def W(**w) -> dict:
    return dict(w)


def _stripe(y: float, spacing: float) -> bool:
    return y < 0.34 and int(math.floor((0.34 - y) / spacing)) % 2 == 1


def raptor_body(mb: MeshBuilder, sp: RaptorSpec) -> None:
    """The torso and tail as one tube, the neck, the head with its jaw, eyes, teeth and crest, the
    legs and the arms."""
    g = sp.girth
    n = sp.sides
    phase = math.pi / 2.0  # a vertex on the top ridge and one under the belly
    start = faces(mb)

    def deep(y: float, z: float, rx: float, ry: float, w: dict, d: float) -> Section:
        """A torso section, deepened by the chest (d of it): the belly drops, the back stays."""
        ry2 = ry * (1.0 + (sp.chest - 1.0) * d)
        return Section((0, y, z - (ry2 - ry) * 0.75), rx * (1.0 + (sp.chest - 1.0) * d * sp.chest_width), ry2, w)

    cp = sp.chest_profile
    torso = [
        deep(0.47, 0.81, 0.1 * g, 0.115 * g, W(chest=1), cp[0]),
        deep(0.37, 0.765, 0.155 * g, 0.175 * g, W(chest=1), cp[1]),
        deep(0.22, 0.715, 0.18 * g, 0.2 * g, W(chest=0.6, hips=0.4), cp[2]),
        deep(0.06, 0.685, 0.17 * g, 0.19 * g, W(hips=1), cp[3]),
        deep(-0.1, 0.675, 0.135 * g, 0.15 * g, W(hips=0.7, tail_1=0.3), cp[4]),
        Section((0, -0.25, 0.67), 0.1 * g, 0.11 * g, W(tail_1=1)),
        Section((0, -0.38, 0.665), 0.08 * g, 0.085 * g, W(tail_1=0.5, tail_2=0.5)),
        Section((0, -0.52, 0.66), 0.065 * g, 0.068 * g, W(tail_2=1)),
        Section((0, -0.65, 0.652), 0.055 * g, 0.057 * g, W(tail_2=0.8, tail_3=0.2)),
        Section((0, -0.78, 0.64), 0.046 * g, 0.047 * g, W(tail_2=0.3, tail_3=0.7)),
        Section((0, -0.91, 0.628), 0.038 * g, 0.038 * g, W(tail_3=1)),
        Section((0, -1.04, 0.613), 0.03 * g, 0.03 * g, W(tail_3=0.4, tail_4=0.6)),
        Section((0, -1.17, 0.598), 0.022 * g, 0.022 * g, W(tail_4=1)),
        Section((0, -1.3, 0.585), 0.013 * g, 0.013 * g, W(tail_4=1)),
        Section((0, -1.42, 0.573), 0.004, 0.004, W(tail_4=1)),
    ]
    udg.tube(mb, torso, n, "creature", phase=phase)

    def body_cell(c, nrm, cell):
        if nrm.z < (-0.45 if sp.chest <= 1.0 else -0.7) and c.y > -0.2:
            return "creature_belly"
        if sp.chest > 1.0 and c.y > 0.3 and nrm.y > 0.75 and abs(nrm.x) < 0.3 and nrm.z < 0.2:
            return "creature_belly"  # a pale chest under the throat
        if nrm.z > (0.1 if c.y < -0.2 else 0.3) and _stripe(c.y, sp.stripes):
            return sp.stripe_cell
        return "creature"

    paint(mb, start, body_cell)

    # The neck: up from the chest to the head, its throat pale.
    start = faces(mb)
    k = g * sp.neck
    if sp.neck_top is None:
        neck = [
            Section((0, 0.38, 0.75), 0.12 * k, 0.13 * k, W(chest=1)),
            Section((0, 0.45, 0.86), 0.095 * k, 0.11 * k, W(chest=0.3, neck=0.7)),
            Section((0, 0.49, 0.95), 0.085 * k, 0.095 * k, W(neck=1)),
            Section((0, 0.51, 1.03), 0.08 * k, 0.088 * k, W(neck=0.3, head=0.7)),
        ]
    else:
        neck = [Section(neck_point(sp, t), neck_radius(sp, t), neck_radius(sp, t) * 1.08, neck_weights(t))
                for t in (0.0, 0.2, 0.4, 0.6, 0.8, 0.94)]
    udg.tube(mb, neck, n, "creature", cap_start=False, cap_end=False, phase=phase)
    paint(mb, start, lambda c, nrm, cell: "creature_belly" if nrm.y > 0.55 and nrm.z < 0.2 else cell)

    raptor_head(mb, sp)
    for name, side in SIDES:
        raptor_leg(mb, sp, name, side)
        raptor_arm(mb, sp, name, side)
    if sp.mane:
        mane(mb, sp)
    if sp.scars:
        scars(mb, sp)
    if not _plain(sp):
        for i in range(len(mb.verts)):
            mb.verts[i] = reshape(mb.verts[i], mb.weights[i], sp)


# The S-curved neck (with neck_top): out of the front of the chest, forward, then up, then forward
# again under the head, as a curve from t 0 (the chest) to 1 (the neck top).
NECK_BASE = V((0.0, 0.38, 0.75))


def _neck_controls(sp: RaptorSpec) -> list:
    t = top(sp)
    return [NECK_BASE, NECK_BASE + V((0.0, 0.15, 0.02)), t + V((0.0, -0.2, -0.12)), t]


def neck_point(sp: RaptorSpec, t: float) -> Vector:
    p0, p1, p2, p3 = _neck_controls(sp)
    u = 1.0 - t
    return p0 * u ** 3 + p1 * 3 * u * u * t + p2 * 3 * u * t * t + p3 * t ** 3


def neck_tangent(sp: RaptorSpec, t: float) -> Vector:
    """Along the neck, towards the head."""
    p0, p1, p2, p3 = _neck_controls(sp)
    u = 1.0 - t
    return ((p1 - p0) * 3 * u * u + (p2 - p1) * 6 * u * t + (p3 - p2) * 3 * t * t).normalized()


def neck_radius(sp: RaptorSpec, t: float) -> float:
    return (0.125 - 0.045 * t) * sp.girth * sp.neck


def neck_weights(t: float) -> dict:
    keys = [(0.0, W(chest=1)), (0.25, W(chest=0.5, neck=0.5)), (0.5, W(neck=1)), (0.8, W(neck=1)),
            (1.0, W(neck=0.3, head=0.7))]
    for (t0, a), (t1, b) in zip(keys, keys[1:]):
        if t <= t1:
            return udg.mix(a, b, (t - t0) / (t1 - t0))
    return keys[-1][1]


def H(sp: RaptorSpec, x: float, y: float, z: float) -> Vector:
    """A point on the head, given at head size 1 relative to the neck top."""
    return top(sp) + V((x, y, z)) * sp.head


def raptor_head(mb: MeshBuilder, sp: RaptorSpec) -> None:
    h = sp.head
    head = W(head=1)
    start = faces(mb)
    skull = [
        Section(H(sp, 0, -0.03, 0.025), 0.075 * h, 0.07 * h, head),
        Section(H(sp, 0, 0.04, 0.04), 0.105 * h, 0.095 * h, head),
        Section(H(sp, 0, 0.12, 0.03), 0.095 * h, 0.08 * h, head),
        Section(H(sp, 0, 0.22, 0.008), 0.072 * h, 0.06 * h, head),
        Section(H(sp, 0, 0.31, -0.012), 0.052 * h, 0.045 * h, head),
        Section(H(sp, 0, 0.36, -0.022), 0.03 * h, 0.028 * h, head),
    ]
    udg.tube(mb, skull, 8, "creature", ref=(1.0, 0.0, 0.0), phase=math.pi / 8.0)

    def skull_cell(c, nrm, cell):
        if nrm.z < -0.6:
            return "mouth"
        return "creature"

    paint(mb, start, skull_cell)
    # The jaw, pale underneath, its top the inside of the mouth.
    start = faces(mb)
    jaw = W(jaw=1)
    j = sp.jaw
    jaw_s = [
        Section(H(sp, 0, 0.02, -0.035 - 0.03 * (j - 1)), 0.075 * h, 0.035 * h * j, jaw),
        Section(H(sp, 0, 0.14, -0.05 - 0.025 * (j - 1)), 0.07 * h, 0.032 * h * j, jaw),
        Section(H(sp, 0, 0.26, -0.06 - 0.015 * (j - 1)), 0.05 * h, 0.025 * h * j, jaw),
        Section(H(sp, 0, 0.33, -0.062), 0.03 * h, 0.018 * h, jaw),
    ]
    udg.tube(mb, jaw_s, 6, "creature_belly", phase=0.0)
    paint(mb, start, lambda c, nrm, cell: "mouth" if nrm.z > 0.5 else cell)
    # Eyes: big and yellow, with a dark pupil looking out and a little forward.
    for _, side in SIDES:
        c = H(sp, 0.083 * side, 0.06, 0.055)
        udg.ellipsoid(mb, c, (0.036 * h, 0.042 * h, 0.04 * h), 6, 4, head, "raptor_eye")
        udg.ellipsoid(mb, c + V((0.03 * side * h, 0.01 * h, 0.0)), (0.014 * h, 0.018 * h, 0.024 * h),
                      5, 3, head, "eye")
        # A heavy brow over it.
        udg.spike(mb, H(sp, 0.07 * side, 0.02, 0.09), H(sp, 0.08 * side, 0.14, 0.075), 0.025 * h, 3,
                  head, sp.brow_cell)
    # Teeth along the upper jaw.
    for _, side in SIDES:
        for i in range(sp.teeth):
            y = 0.15 + 0.17 * i / max(1, sp.teeth - 1)
            x = (0.06 - 0.03 * i / max(1, sp.teeth - 1)) * side
            base = H(sp, x, y, -0.03)
            udg.spike(mb, base, base + V((0, 0.005, -0.03 * h)), 0.011 * h, 3, head, "bone")
    # The crest: feathers swept back from the back of the head.
    crest = [(0.0, -0.02, 0.09, 0.0, -0.16, 0.2, 0.034), (0.045, -0.01, 0.085, 0.08, -0.13, 0.17, 0.028),
             (-0.045, -0.01, 0.085, -0.08, -0.13, 0.17, 0.028), (0.0, -0.06, 0.06, 0.0, -0.2, 0.11, 0.03),
             (0.06, -0.04, 0.05, 0.13, -0.15, 0.08, 0.024), (-0.06, -0.04, 0.05, -0.13, -0.15, 0.08, 0.024)]
    for bx, by, bz, tx, ty, tz, r in crest:
        udg.spike(mb, H(sp, bx, by, bz), H(sp, tx, ty, tz), r * h, 4, W(head=0.8, neck=0.2),
                  sp.crest_cell, flat=0.45, tip_cell="creature_dark")


def raptor_leg(mb: MeshBuilder, sp: RaptorSpec, n: str, side: float) -> None:
    g = sp.leg_girth
    c = sp.claws
    th = g * sp.thigh
    thigh, shin, foot, toe = f"thigh_{n}", f"shin_{n}", f"foot_{n}", f"toe_{n}"
    start = faces(mb)
    udg.tube(mb, [
        Section(s((0.07, 0.0, 0.72), side), 0.1 * th, 0.13 * th, W(hips=0.6, **{thigh: 0.4})),
        Section(s((0.125, 0.05, 0.6), side), 0.125 * th, 0.16 * th, {thigh: 1}),
        Section(s((0.14, 0.12, 0.47), side), 0.095 * th, 0.115 * th, {thigh: 1}),
        Section(s(KNEE, side), 0.062 * g, 0.068 * g, {thigh: 0.5, shin: 0.5}),
        Section(s((0.14, 0.07, 0.265), side), 0.052 * g, 0.058 * g, {shin: 1}),
        Section(s(ANKLE, side), 0.04 * g, 0.044 * g, {shin: 0.5, foot: 0.5}),
        Section(s((0.14, -0.02, 0.08), side), 0.032 * g, 0.034 * g, {foot: 1}),
        Section(s((0.14, 0.0, 0.04), side), 0.032 * g, 0.032 * g, {foot: 0.5, toe: 0.5}),
    ], sp.limb_sides, "creature", cap_start=False)
    paint(mb, start, lambda c, nrm, cell: "creature_shade" if nrm.x * side < -0.5 else cell)
    # Three toes forward with dark claws, and the big sickle claw held up off the ground.
    for dx, length in ((-0.04, 0.12), (0.0, 0.15), (0.04, 0.11)):
        base = s((0.14 + dx * 0.4, 0.01, 0.028), side)
        tip = s((0.14 + dx, 0.01 + length, 0.022), side)
        udg.tube(mb, [Section(base, 0.026 * g, 0.026 * g, {toe: 1}),
                      Section(tip, 0.018 * g, 0.018 * g, {toe: 1})], 4, "creature_shade", cap_start=False,
                 cap_end=False)
        udg.spike(mb, tip, tip + V((0.0, 0.05 * g, -0.018)) * c ** 0.5, 0.018 * g, 4, {toe: 1}, "claw")
    claw_base = s((0.105, 0.04, 0.05), side)
    udg.spike(mb, claw_base, claw_base + V((-0.012 * side, 0.07 * g, 0.07 * g)) * c, 0.024 * g * c ** 0.5, 4,
              {toe: 1}, "claw")


def raptor_arm(mb: MeshBuilder, sp: RaptorSpec, n: str, side: float) -> None:
    g = sp.arm_girth
    c = sp.claws
    up, fore, hand = f"upperarm_{n}", f"forearm_{n}", f"hand_{n}"
    udg.tube(mb, [
        Section(s((0.06, 0.36, 0.72), side), 0.045 * g, 0.05 * g, W(chest=0.5, **{up: 0.5})),
        Section(s(SHOULDER, side), 0.045 * g, 0.05 * g, {up: 1}),
        Section(s(ELBOW, side), 0.035 * g, 0.038 * g, {up: 0.5, fore: 0.5}),
        Section(s(WRIST, side), 0.03 * g, 0.032 * g, {fore: 0.5, hand: 0.5}),
    ], 5, "creature", cap_start=False)
    for dz, dx in ((0.0, 0.0), (0.025, 0.02), (-0.02, -0.02)):
        base = s(WRIST, side) + V((dx * side, 0.01, dz))
        tip = s(HAND_TIP, side) + V((dx * side, 0.0, dz - 0.02))
        udg.spike(mb, base, base + (tip - base) * c, 0.017 * g * c ** 0.5, 3, {hand: 1}, "claw")
    # Feathers along the back of the forearm.
    for t in (0.2, 0.6):
        base = s(ELBOW, side).lerp(s(WRIST, side), t)
        udg.spike(mb, base, base + V((0.03 * side, -0.07, -0.08)), 0.022 * g, 3, {fore: 1}, sp.crest_cell,
                  flat=0.4)


def mane(mb: MeshBuilder, sp: RaptorSpec) -> None:
    """The matriarch's mane, as on raptor-matriarch.png: layered rows of broad quills swept back
    from the top of her head, lying back down her neck (with neck_top) and over her shoulders, dark
    ones between ones in her own colour, with a tuft on each cheek, and shorter feathers down her
    back."""
    g, h, m = sp.girth, sp.head, sp.mane_size
    x_axis = V((1.0, 0.0, 0.0))
    wide = (-96.0, -64.0, -32.0, 0.0, 32.0, 64.0, 96.0)
    mid = (-80.0, -48.0, -16.0, 16.0, 48.0, 80.0)
    # Rows: (centre, along the body towards the head, radius across, radius up, weights, quill
    # length, angles from the top in degrees, lift off the surface).
    skull = (H(sp, 0, 0.3, 0) - top(sp)).normalized()
    rows = [
        (H(sp, 0, 0.07, 0.03), skull, 0.06 * h, 0.06 * h, W(head=1), 0.2, (-36.0, 0.0, 36.0), 0.35),
        (H(sp, 0, 0.0, 0.015), skull, 0.085 * h, 0.075 * h, W(head=1), 0.27, (-64.0, -22.0, 22.0, 64.0), 0.3),
    ]
    for i, (t, length, lift) in enumerate(((0.96, 0.32, 0.26), (0.8, 0.34, 0.22), (0.63, 0.34, 0.18),
                                           (0.46, 0.32, 0.14), (0.29, 0.3, 0.1), (0.12, 0.27, 0.07))):
        r = neck_radius(sp, t)
        rows.append((neck_point(sp, t), neck_tangent(sp, t), r, r * 1.08, neck_weights(t), length,
                     wide if i % 2 == 0 else mid, lift))
    ahead = V((0.0, 1.0, 0.0))
    for y, z, rx, ry, w, length, angles in (
            (0.33, 0.755, 0.16, 0.185, W(chest=1), 0.24, (-56.0, -19.0, 19.0, 56.0)),
            (0.2, 0.71, 0.18, 0.2, W(chest=0.6, hips=0.4), 0.2, (-36.0, 0.0, 36.0)),
            (0.06, 0.685, 0.17, 0.19, W(hips=1), 0.15, (-14.0, 14.0)),
            (-0.1, 0.675, 0.135, 0.15, W(hips=0.7, tail_1=0.3), 0.11, (0.0,))):
        rows.append((V((0.0, y, z)), ahead, rx * g, ry * g, w, length, angles, 0.05))
    for row, (centre, along, rx, ry, w, length, angles, lift) in enumerate(rows):
        dorsal = x_axis.cross(along).normalized()
        for i, a in enumerate(angles):
            t = math.radians(a)
            out = x_axis * math.sin(t) + dorsal * math.cos(t)
            base = centre + (x_axis * math.sin(t) * rx + dorsal * math.cos(t) * ry) * 0.85
            d = (-along + out * 0.4 + dorsal * lift).normalized()
            tip = base + d * length * m * h ** 0.5
            across = x_axis * math.cos(t) - dorsal * math.sin(t)
            dark = (row + i) % 2 == 0
            udg.spike(mb, base, tip, length * m * 0.36, 4, w, "creature_dark" if dark else "creature",
                      ref=tuple(across), flat=0.25, tip_cell=None if dark else "creature_shade")
    # A tuft of feathers on each cheek, swept back.
    for _, side in SIDES:
        for dz, ln in ((0.03, 0.14), (-0.02, 0.12)):
            base = H(sp, 0.08 * side, -0.02, dz)
            tip = base + V((0.07 * side, -0.12, 0.02 + dz)) * (ln / 0.14) * h * m ** 0.5
            udg.spike(mb, base, tip, 0.035 * h, 4, W(head=1), "creature_dark", ref=(0.0, 0.0, 1.0), flat=0.3,
                      tip_cell="creature_shade")


def scars(mb: MeshBuilder, sp: RaptorSpec) -> None:
    """Pale scars: three claw slashes across each thigh and two over the snout."""
    def slash(a: Vector, b: Vector, out: Vector, w: dict) -> None:
        d = (b - a).normalized()
        across = out.cross(d).normalized() * 0.018
        pts = [a - across, b - across, b + across, a + across]
        udg.slab(mb, pts, 0.006, out, lambda p: w, "creature_light")

    for n, side in SIDES:
        c = s((0.125 + 0.125 * sp.leg_girth * sp.thigh * 0.97, 0.05, 0.6), side)
        out = V((side, 0.0, 0.0))
        w = {f"thigh_{n}": 1.0}
        for dy in (-0.05, 0.0, 0.05):
            slash(c + V((0, dy - 0.06, 0.08)), c + V((0, dy + 0.06, -0.06)), out, w)
    top = H(sp, 0.0, 0.2, 0.072)
    for dx in (-0.025, 0.02):
        slash(top + V((dx - 0.03, -0.04, 0.0)), top + V((dx + 0.03, 0.04, -0.012)), V((0, 0.2, 1)).normalized(),
              W(head=1))


# --- Raptor animations ----------------------------------------------------------------------------

def arms(r=(0, 0, 0), fr=(0, 0, 0), l=None, fl=None) -> dict:
    """Arm angles: x reaches forward (+), y out to the side (+, either arm)."""
    l = r if l is None else l
    fl = fr if fl is None else fl
    return {"upperarm_r": (r[0], -r[1], r[2]), "forearm_r": (fr[0], -fr[1], fr[2]),
            "upperarm_l": (l[0], l[1], -l[2]), "forearm_l": (fl[0], fl[1], -fl[2])}


def tail(x: float = 0.0, z: float = 0.0, spread=(1.0, 1.0, 1.0, 1.0)) -> dict:
    """The tail raised (x < 0) or lowered, and swung to her right (z > 0), each joint by a share."""
    return {f"tail_{i + 1}": (x * spread[i], 0.0, z * spread[i]) for i in range(4)}


STAND = pose(arms((8, 6, 0), (-30, 0, 0)), thigh_r=(0, 2, 0), thigh_l=(0, -2, 0))


def raptor_idle() -> list:
    breathe = pose(STAND, chest=(-2, 0, 0), neck=(3, 0, 0), head=(-2, 0, 0), hips_at=(0, 0, 0.006))
    look_r = pose(STAND, tail(0, 6), neck=(0, 0, -12), head=(0, 0, -14))
    look_l = pose(STAND, tail(0, -6), neck=(0, 0, 10), head=(4, 0, 12))
    return [(0.0, STAND), (0.8, breathe), (1.5, look_r), (2.2, breathe), (3.0, look_l), (3.6, STAND)]


def raptor_walk() -> list:
    # Contact (right foot down in front), passing, and their mirrors. The body sways, the tail
    # swings against the hips, and the head stays level.
    contact = pose(arms((10, 6, 0), (-30, 0, 0)), tail(-2, -5, (0.5, 1, 1, 1)),
                   thigh_r=(34, 0, 0), shin_r=(-6, 0, 0), foot_r=(-8, 0, 0), toe_r=(-18, 0, 0),
                   thigh_l=(-30, 0, 0), shin_l=(-20, 0, 0), foot_l=(22, 0, 0), toe_l=(26, 0, 0),
                   hips=(0, 0, 4), chest=(0, 0, -4), neck=(0, 0, -2), hips_at=(0, 0, -0.02))
    passing = pose(arms((6, 6, 0), (-30, 0, 0)), tail(0, 0),
                   thigh_r=(0, 0, 0), shin_r=(-4, 0, 0), foot_r=(4, 0, 0), toe_r=(0, 0, 0),
                   thigh_l=(34, 0, 0), shin_l=(-70, 0, 0), foot_l=(50, 0, 0), toe_l=(-20, 0, 0),
                   hips=(2, 2, 0), neck=(-2, 0, 0), hips_at=(0, 0, 0.02))
    return [(0.0, contact), (0.2, passing), (0.4, mirror(contact)), (0.6, mirror(passing))]


def raptor_run() -> list:
    lean = dict(hips=(-6, 0, 0), neck=(-4, 0, 0), head=(10, 0, 0), chest=(-2, 0, 0))
    contact = pose(arms((30, 10, 0), (-50, 0, 0)), lean, tail(-3, -6, (0.5, 1, 1, 1)),
                   thigh_r=(46, 0, 0), shin_r=(-10, 0, 0), foot_r=(-14, 0, 0), toe_r=(-22, 0, 0),
                   thigh_l=(-44, 0, 0), shin_l=(-26, 0, 0), foot_l=(36, 0, 0), toe_l=(34, 0, 0),
                   hips_at=(0, 0, -0.04))
    passing = pose(arms((26, 10, 0), (-50, 0, 0)), lean, tail(-3, 0),
                   thigh_r=(-4, 0, 0), shin_r=(-8, 0, 0), foot_r=(12, 0, 0), toe_r=(0, 0, 0),
                   thigh_l=(50, 0, 0), shin_l=(-95, 0, 0), foot_l=(60, 0, 0), toe_l=(-20, 0, 0),
                   hips_at=(0, 0, 0.03))
    return [(0.0, contact), (0.15, passing), (0.3, mirror(contact)), (0.45, mirror(passing))]


def raptor_attack() -> list:
    # A bite: a quick crouch and snap forward with the jaws open, then back.
    coil = pose(STAND, arms((20, 10, 0), (-40, 0, 0)), tail(-4, 0), hips=(-6, 0, 0), neck=(18, 0, 0),
                head=(-8, 0, 0), jaw=(-12, 0, 0), thigh_r=(14, 0, 0), thigh_l=(14, 0, 0),
                shin_r=(-24, 0, 0), shin_l=(-24, 0, 0), foot_r=(10, 0, 0), foot_l=(10, 0, 0),
                hips_at=(0, -0.04, 0))
    strike = pose(STAND, arms((70, 14, 0), (-10, 0, 0)), tail(-3, 0), hips=(-14, 0, 0), chest=(-6, 0, 0),
                  neck=(-34, 0, 0), head=(22, 0, 0), jaw=(-32, 0, 0), thigh_r=(-10, 0, 0),
                  thigh_l=(-14, 0, 0), foot_r=(14, 0, 0), foot_l=(18, 0, 0), hips_at=(0, 0.1, 0))
    snap = pose(strike, jaw=(32, 0, 0), head=(-6, 0, 0))
    return [(0.0, STAND), (0.1, coil), (0.2, strike), (0.28, snap), (0.6, STAND)]


def raptor_hit() -> list:
    flinch = pose(STAND, arms((-10, 30, 0), (-20, 0, 0)), tail(6, 8), hips=(10, 0, -6), chest=(6, 0, 0),
                  neck=(16, 0, 8), head=(10, 0, 10), jaw=(-18, 0, 0), hips_at=(0, -0.06, 0),
                  thigh_r=(-6, 0, 0), thigh_l=(-6, 0, 0))
    return [(0.0, STAND), (0.08, flinch), (0.2, flinch), (0.45, STAND)]


def raptor_die() -> list:
    """She staggers, then rolls onto her right side and lies still (not planted: hand-placed)."""
    stagger = pose(STAND, arms((-10, 40, 0), (-20, 0, 0)), tail(2, 8), hips=(8, 0, 0), neck=(20, 0, 10),
                   head=(14, 0, 0), jaw=(-20, 0, 0), thigh_r=(20, 0, 0), shin_r=(-40, 0, 0),
                   foot_r=(20, 0, 0), hips_at=(0, 0, -0.08))
    falling = pose(arms((20, 50, 0), (-20, 0, 0)), tail(0, 12), root=(0, 50, 0), root_at=(0.1, 0, 0.06),
                   neck=(0, 0, -10), head=(0, 0, -10), jaw=(-14, 0, 0), thigh_r=(30, 0, 0),
                   shin_r=(-50, 0, 0), thigh_l=(20, 0, 0), shin_l=(-40, 0, 0))
    down = pose(arms((30, 55, 0), (-30, 0, 0)), tail(0, 10, (0.5, 1, 1.4, 1.6)), root=(0, 90, 0),
                root_at=(0.0, 0, 0.17), neck=(0, 0, -8), head=(0, 0, -6), jaw=(-10, 0, 0),
                thigh_r=(40, -10, 0), shin_r=(-60, 0, 0), foot_r=(30, 0, 0),
                thigh_l=(25, 8, 0), shin_l=(-45, 0, 0), foot_l=(25, 0, 0))
    return [(0.0, STAND), (0.3, stagger), (0.65, falling), (0.95, down), (1.2, down)]


RAPTOR_FEET = ("toe_r", "toe_l")


# --- Previews (for looking at the work; nothing committed) ----------------------------------------

def previews(out_dir, arm, animations: dict, height: float = 0.6, size: float = 2.6) -> None:
    """Renders the creature from the side, front, back, three-quarters and from above as the game
    camera sees it, and each animation's key poses (from the side and from above)."""
    shots = [("side.png", "", 0.0, 90.0, 8.0), ("front.png", "", 0.0, 0.0, 8.0),
             ("back.png", "", 0.0, 180.0, 8.0), ("q.png", "", 0.0, 35.0, 8.0),
             ("game.png", "", 0.0, 40.0, 50.0)]
    for name, (fn, length, _loop) in animations.items():
        for i, (t, _) in enumerate(fn()):
            at = min(t, length - 1.0 / udg.FPS)
            shots.append((f"{name}-{i}.png", name, at, 90.0, 8.0))
            shots.append((f"{name}-{i}~top.png", name, at, 50.0, 45.0))
    render(out_dir, arm, shots, height, size)


def render(out_dir, arm, shots: list, height: float, size: float, px: int = 480) -> None:
    """udg.render_previews with the camera's elevation (degrees) as each shot's fifth item."""
    from pathlib import Path
    out_dir = Path(out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    scene = bpy.context.scene
    engines = [e.identifier for e in bpy.types.RenderSettings.bl_rna.properties["engine"].enum_items]
    for e in ("BLENDER_EEVEE", "BLENDER_EEVEE_NEXT", "BLENDER_WORKBENCH"):
        if e in engines:
            scene.render.engine = e
            break
    try:
        scene.view_settings.view_transform = "Standard"
    except TypeError:
        pass
    scene.render.resolution_x = px
    scene.render.resolution_y = px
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
    # A ground plane, so feet on (or through) the ground show.
    bpy.ops.mesh.primitive_plane_add(size=12.0, location=(0, 0, 0))
    ground = bpy.context.active_object
    gm = bpy.data.materials.new("ground")
    gm.use_nodes = True
    next(n for n in gm.node_tree.nodes if n.type == "BSDF_PRINCIPLED").inputs["Base Color"].default_value = (0.42, 0.45, 0.2, 1)
    ground.data.materials.append(gm)
    cam_data = bpy.data.cameras.new("preview")
    cam_data.type = "ORTHO"
    cam = bpy.data.objects.new("preview_camera", cam_data)
    scene.collection.objects.link(cam)
    scene.camera = cam
    for fname, act_name, seconds, yaw, elev in shots:
        cam_data.ortho_scale = size
        arm.animation_data.action = bpy.data.actions.get(act_name) if act_name else None
        if not act_name:
            for pb in arm.pose.bones:
                pb.rotation_quaternion = Quaternion()
                pb.location = Vector()
        scene.frame_set(round(seconds * udg.FPS))
        r, e = math.radians(yaw), math.radians(elev)
        target = Vector((0.0, -0.2 * size / 2.6, height))
        cam.location = target + Vector((math.sin(r) * math.cos(e), math.cos(r) * math.cos(e), math.sin(e))) * 10.0
        cam.rotation_euler = (target - cam.location).to_track_quat("-Z", "Y").to_euler()
        scene.render.filepath = str(out_dir / fname)
        bpy.ops.render.render(write_still=True)
    arm.animation_data.action = None
    bpy.data.objects.remove(cam)
    bpy.data.objects.remove(sun)
    bpy.data.objects.remove(ground)
