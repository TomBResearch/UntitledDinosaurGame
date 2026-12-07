@tool
class_name PropModel
extends Node3D
## One mesh from a built model (ModelLibrary), placed in a region or a station scene: a station's
## model, the Stash Cave, a piece of Grug's cave, a tent. It draws the mesh with an internal
## MeshInstance3D that is never saved into the scene, so the scene names the model and mesh rather
## than carrying the mesh, and it shows in the editor too. Cosmetic only: it has no collider, so it
## never changes the navmesh or what clicks hit.

## The model file: res://assets/models/<model>.glb ("landmarks").
@export var model: String = "":
	set(value):
		model = value
		_rebuild()
## The mesh in it ("stash_cave").
@export var mesh_name: String = "":
	set(value):
		mesh_name = value
		_rebuild()
## Whether it casts a shadow. Off for flat or small things, which saves a draw per shadow cascade.
@export var cast_shadow: bool = true:
	set(value):
		cast_shadow = value
		_rebuild()
## Drawn with this instead of the palette (the camp fire's glowing flames).
@export var material: Material = null:
	set(value):
		material = value
		_rebuild()

var _view: MeshInstance3D = null


func _ready() -> void:
	_rebuild()


## The MeshInstance3D drawing it (null before it's in the tree).
func view() -> MeshInstance3D:
	return _view


func _rebuild() -> void:
	if not is_inside_tree():
		return
	if _view == null:
		_view = MeshInstance3D.new()
		_view.name = "View"
		add_child(_view, false, Node.INTERNAL_MODE_FRONT)
	_view.mesh = ModelLibrary.mesh(model, mesh_name)
	_view.cast_shadow = GeometryInstance3D.SHADOW_CASTING_SETTING_ON if cast_shadow else GeometryInstance3D.SHADOW_CASTING_SETTING_OFF
	_view.material_override = material
