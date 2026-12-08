"""The small raptor (docs/design/art.md#the-dinosaurs), from assets-src/concept/small-raptor.png.

Run by tools/build-models.py in headless Blender; writes client/assets/models/small_raptor.glb: one
skinned mesh (body) on the raptor skeleton (lib/udg_creature.py) and its animations. Its body
colours come from the palette's creature row, which the client draws in the colour from
data/creatures/small_raptor.json; data's model.scale sizes it.
"""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))

import udg_blender as udg  # noqa: E402
import udg_creature as cr  # noqa: E402
from udg_blender import MeshBuilder  # noqa: E402

SCRIPT = Path(__file__).resolve()

SPEC = cr.RaptorSpec()

# name: (keys, length in seconds, loops). CreatureView (client/entities/creature/) picks between
# them; the walk and run are one stride (two steps) each.
ANIMATIONS = {
    "idle": (cr.raptor_idle, 3.6, True),
    "walk": (cr.raptor_walk, 0.8, True),
    "run": (cr.raptor_run, 0.6, True),
    "attack": (cr.raptor_attack, 0.6, False),
    "hit": (cr.raptor_hit, 0.45, False),
    "die": (cr.raptor_die, 1.2, False),
}
# Animations that aren't planted (feet placed by hand).
UNPLANTED = ("die",)


def main() -> None:
    out = Path(udg.arg_value("--out", str(udg.REPO / "client" / "assets" / "models" / "small_raptor.glb")))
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
        cr.action(arm_obj, name, length, fn(), loop, feet=() if name in UNPLANTED else cr.RAPTOR_FEET)
    for gait in ("walk", "run"):
        print(f"udg: {gait} stride: {cr.measure_stride(arm_obj, gait, cr.RAPTOR_FEET):.3f} m")
    if preview:
        cr.previews(Path(preview) / "small_raptor", arm_obj, ANIMATIONS)
    udg.export_glb(out, SCRIPT, [])


main()
