class_name ModelLibrary
extends RefCounted
## The meshes in the built models (res://assets/models/<model>.glb, made by assets-src/models/
## <model>.py), by name: "fern_tree", "fern_tree__depleted", "camp_fire". Each model file is
## loaded once and its meshes shared by everything that shows them (resource nodes, PropModel,
## Scatter), so a mesh drawn a hundred times is in memory once. Every mesh is on the one palette
## material (docs/design/art.md); the .glb imports map its "palette" material to
## res://assets/models/palette.tres.

const PATH := "res://assets/models/%s.glb"

## model -> {mesh name -> Mesh}
static var _models: Dictionary[String, Dictionary] = {}


## A mesh from a model, or null if the model or mesh doesn't exist.
static func mesh(model: String, mesh_name: String) -> Mesh:
	var found: Variant = meshes(model).get(mesh_name)
	return found as Mesh if found is Mesh else null


## Every mesh in a model by name (empty if there's no such model).
static func meshes(model: String) -> Dictionary:
	if not _models.has(model):
		var found := {}
		var path := PATH % model
		if model != "" and ResourceLoader.exists(path):
			var scene := load(path) as PackedScene
			if scene != null:
				var root := scene.instantiate()
				_collect(root, found)
				root.free()
		_models[model] = found
	return _models[model]


static func _collect(node: Node, out: Dictionary) -> void:
	var mi := node as MeshInstance3D
	if mi != null and mi.mesh != null:
		out[String(mi.name)] = mi.mesh
	for child in node.get_children():
		_collect(child, out)
