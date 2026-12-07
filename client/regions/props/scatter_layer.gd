@tool
class_name ScatterLayer
extends Resource
## One kind of repeated scenery in a Scatter: a mesh from a built model and every place it stands.
## The places are (x, z, yaw in radians, scale); the height comes from the terrain, so they follow
## it if it changes.

## The model file and mesh (ModelLibrary): "scenery", "grass".
@export var model: String = ""
@export var mesh_name: String = ""
## (x, z, yaw, scale) for each copy.
@export var points: PackedVector4Array = PackedVector4Array()
## Each copy's height as a multiple of its scale (boulders stretched to their colliders), in the
## same order as points. Empty: every copy is scaled evenly.
@export var heights: PackedFloat32Array = PackedFloat32Array()
## How far below the ground each copy's origin sits, as a multiple of its scale, so it never floats
## where the ground slopes.
@export var sink: float = 0.1
@export var cast_shadow: bool = true
## Beyond this distance from the camera (metres) a cell's copies aren't drawn; 0 draws them at any
## distance. Small things (grass, flowers) only show near the camera.
@export var visible_within_m: float = 0.0
