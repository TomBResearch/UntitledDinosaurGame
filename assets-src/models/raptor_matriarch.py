"""The Raptor matriarch (docs/design/art.md#the-dinosaurs), from assets-src/concept/raptor-matriarch.png.

Run by tools/build-models.py in headless Blender; writes client/assets/models/raptor_matriarch.glb:
one skinned mesh (body) on the raptor skeleton (lib/udg_creature.py), reshaped from the small
raptor's (SPEC): long strong legs, a deep chest, an S-curved neck, long clawed arms, a big head, a
mane lying back along her neck, and scars. She has every animation the small raptor has plus her
three moves: pounce, tail_sweep and call (docs/design/combat.md). Her body colours come from the
palette's creature row, drawn in the colour from data/creatures/raptor_matriarch.json; data's
model.scale (1.8) sizes her, with SPEC's size keeping her head about 2 m up.
"""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))

import udg_blender as udg  # noqa: E402
import udg_creature as cr  # noqa: E402
from udg_blender import MeshBuilder  # noqa: E402
from udg_creature import STAND, arms, pose, tail  # noqa: E402

SCRIPT = Path(__file__).resolve()

# Long strong legs (thick thighs, long shins, big sickle claws), a slim deep chest, an S-curved neck
# held up, long arms reaching forward with big claws, and a mane lying back along her neck. size
# keeps her head about 2 m up at the data's model.scale (1.8): docs/design/art.md#the-dinosaurs.
SPEC = cr.RaptorSpec(girth=1.15, head=1.6, sides=12, limb_sides=8, crest_cell="creature_dark", mane=True,
                     scars=True, teeth=5, stripes=0.1, brow_cell="creature_stripe", chest=1.6, chest_width=0.0,
                     chest_profile=(0.7, 1.0, 0.75, 0.3, 0.1), neck=1.5, neck_top=(0.0, 0.56, 1.12), jaw=1.5,
                     stripe_cell="creature_dark", mane_size=1.15, leg_girth=1.45, thigh=1.3, arm_girth=1.3, legs=1.3,
                     arm_length=1.45, arm_reach=25.0, claws=1.7, tail_length=1.3, size=0.78)

# Her moves land (the pounce's landing, the sweep's strike) this far in; CreatureView plays the part
# before it at whatever pace brings it to the ground shape's land tick.
POUNCE_LAND_S = 1.0
SWEEP_LAND_S = 1.4


def pounce() -> list:
    """A low crouch on bent legs, head down and forward and tail up, a leap (the server moves her
    along the path to where she lands) and a landing in a crouch on POUNCE_LAND_S, as the circle
    lands."""
    crouch = pose(STAND, arms((40, 20, 0), (-40, 0, 0)), tail(-12, 0, (0.5, 1.0, 1.3, 1.6)), hips=(-8, 0, 0),
                  chest=(-6, 0, 0), neck=(-24, 0, 0), head=(26, 0, 0), thigh_r=(44, 0, 0), thigh_l=(44, 0, 0),
                  shin_r=(-76, 0, 0), shin_l=(-76, 0, 0), foot_r=(36, 0, 0), foot_l=(36, 0, 0),
                  toe_r=(-4, 0, 0), toe_l=(-4, 0, 0))
    launch = pose(arms((80, 20, 0), (-10, 0, 0)), tail(-6, 0), hips=(-6, 0, 0), neck=(-26, 0, 0),
                  head=(22, 0, 0), jaw=(-30, 0, 0), thigh_r=(-34, 0, 0), thigh_l=(-30, 0, 0),
                  shin_r=(-8, 0, 0), shin_l=(-10, 0, 0), foot_r=(-10, 0, 0), foot_l=(-10, 0, 0),
                  toe_r=(30, 0, 0), toe_l=(30, 0, 0), root_at=(0, 0, 0.28))
    flight = pose(arms((95, 25, 0), (0, 0, 0)), tail(2, 0), hips=(-6, 0, 0), neck=(-30, 0, 0), head=(24, 0, 0),
                  jaw=(-38, 0, 0), thigh_r=(58, 0, 0), thigh_l=(54, 0, 0), shin_r=(-70, 0, 0),
                  shin_l=(-66, 0, 0), foot_r=(20, 0, 0), foot_l=(20, 0, 0), root_at=(0, 0, 0.36))
    land = pose(crouch, arms((60, 20, 0), (-30, 0, 0)), jaw=(6, 0, 0))
    return [(0.0, STAND), (0.22, crouch), (0.42, launch), (0.7, flight), (POUNCE_LAND_S, land), (1.3, STAND)]


def tail_sweep() -> list:
    """She coils, low and twisted (hips turned one way, shoulders and head the other, looking back
    over her shoulder, tail curled round), then spins round on her feet whipping her tail through
    the ring as it lands at SWEEP_LAND_S, and turns back to face her target."""
    low = dict(thigh_r=(34, 0, 0), thigh_l=(34, 0, 0), shin_r=(-58, 0, 0), shin_l=(-58, 0, 0),
               foot_r=(24, 0, 0), foot_l=(24, 0, 0))
    coil = pose(STAND, low, arms((35, 45, 0), (-50, 0, 0)), tail(-6, -26, (0.4, 0.9, 1.4, 1.8)), root=(0, 0, 40),
                hips=(-6, 0, 0), chest=(0, 0, -16), neck=(4, 0, -24), head=(6, 0, -20), jaw=(-14, 0, 0))
    whip = pose(STAND, low, arms((10, 40, 0), (-30, 0, 0)), tail(-6, 20), root=(0, 0, -100),
                hips=(-6, 0, 0), neck=(0, 0, 18), head=(0, 0, 10), jaw=(-24, 0, 0))
    through = pose(STAND, low, arms((10, 40, 0), (-30, 0, 0)), tail(-4, 18), root=(0, 0, -165),
                   hips=(-6, 0, 0), neck=(0, 0, 20), head=(0, 0, 10), jaw=(-16, 0, 0))
    back = pose(STAND, low, tail(-2, -6), root=(0, 0, -60), neck=(0, 0, -6))
    return [(0.0, STAND), (0.5, coil), (1.1, coil), (1.25, pose(coil, root=(0, 0, 10))), (SWEEP_LAND_S, whip),
            (1.55, through), (1.8, back), (2.1, STAND)]


def call() -> list:
    """She rears up, throws her head back and roars with her jaws wide (her call for help)."""
    rear = pose(STAND, arms((45, 30, 0), (-60, 0, 0)), tail(-9, 0, (1.0, 1.0, 0.8, 0.6)), hips=(16, 0, 0), chest=(8, 0, 0),
                neck=(4, 0, 0), jaw=(-10, 0, 0), thigh_r=(-14, 0, 0), thigh_l=(-14, 0, 0),
                foot_r=(4, 0, 0), foot_l=(4, 0, 0))
    roar = pose(rear, chest=(-2, 0, 0), neck=(8, 0, 0), head=(24, 0, 0), jaw=(-44, 0, 0))
    shake = pose(roar, neck=(-2, 0, 8), head=(-2, 0, -10))
    return [(0.0, STAND), (0.35, rear), (0.6, roar), (0.9, shake), (1.2, roar), (1.6, STAND)]


ANIMATIONS = {
    "idle": (cr.raptor_idle, 3.6, True),
    "walk": (cr.raptor_walk, 0.8, True),
    "run": (cr.raptor_run, 0.6, True),
    "attack": (cr.raptor_attack, 0.6, False),
    "hit": (cr.raptor_hit, 0.45, False),
    "die": (cr.raptor_die, 1.2, False),
    "pounce": (pounce, 1.3, False),
    "tail_sweep": (tail_sweep, 2.1, False),
    "call": (call, 1.6, False),
}
UNPLANTED = ("die",)
# Planted, but root's height leaves the ground (the leap).
AIRBORNE = ("pounce",)


def main() -> None:
    out = Path(udg.arg_value("--out", str(udg.REPO / "client" / "assets" / "models" / "raptor_matriarch.glb")))
    preview = udg.arg_value("--preview")
    udg.reset_scene()
    pal = udg.Palette()
    mat = udg.palette_material(udg.REPO / "client" / "assets" / "models" / "palette.png" if preview else None)
    arm_obj = udg.armature("Armature", cr.raptor_bones(SPEC))
    mb = MeshBuilder("body", pal)
    cr.raptor_body(mb, SPEC)
    print(f"udg: body: {mb.triangles()} triangles")
    mb.build(arm_obj, mat)
    for name, (fn, length, loop) in ANIMATIONS.items():
        cr.action(arm_obj, name, length, fn(), loop, feet=() if name in UNPLANTED else cr.RAPTOR_FEET,
                  air=name in AIRBORNE)
    for gait in ("walk", "run"):
        print(f"udg: {gait} stride: {cr.measure_stride(arm_obj, gait, cr.RAPTOR_FEET):.3f} m")
    if preview:
        cr.previews(Path(preview) / "raptor_matriarch", arm_obj, ANIMATIONS, height=0.7, size=2.8)
    udg.export_glb(out, SCRIPT, [])


main()
