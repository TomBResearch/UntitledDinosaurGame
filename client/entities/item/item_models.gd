class_name ItemModels
extends RefCounted
## The item models (client/assets/models/items.glb, built by assets-src/models/items.py;
## docs/design/art.md#items), read once and shared.
##
## Held items (weapons and tools) are held__<item id>, under an empty named for the hand that holds
## them (main_hand or off_hand), in grip space: the origin is the middle of the fist and they point
## the way the caveman's rest pose faces, so CavemanModel binds one to the hand at that body type's
## grip socket and merges it into his one mesh. A held item marked upright (a node extra) is a long
## one he carries upright when he isn't using it (the idle, walk and run _carry animations).
## Ground items are ground__<item id>: every item that can lie on the ground, sitting on the ground
## at its origin. A held item's ground model is its held mesh laid flat.

const SCENE := preload("res://assets/models/items.glb")
## The shared palette's material (every model is coloured from one square of it).
const MATERIAL := preload("res://assets/models/palette.tres")

static var _loaded: bool = false
static var _held: Dictionary[String, ArrayMesh] = {}
static var _hand: Dictionary[String, String] = {}
static var _upright: Dictionary[String, bool] = {}
static var _ground: Dictionary[String, ArrayMesh] = {}
static var _ground_at: Dictionary[String, Transform3D] = {}


static func _load() -> void:
	if _loaded:
		return
	_loaded = true
	var root := SCENE.instantiate()
	_read(root, Transform3D.IDENTITY)
	root.free()


static func _read(node: Node, at: Transform3D) -> void:
	for child in node.get_children():
		var n3 := child as Node3D
		var here := at * n3.transform if n3 != null else at
		var mi := child as MeshInstance3D
		var child_name := String(child.name)
		if mi != null and child_name.begins_with("held__"):
			var id := child_name.trim_prefix("held__")
			_held[id] = _baked(mi.mesh as ArrayMesh, n3.transform)
			_hand[id] = String(node.name)
			var extras: Variant = child.get_meta("extras", {})
			_upright[id] = extras is Dictionary and (extras as Dictionary).get("udg_carry", "") == "upright"
		elif mi != null and child_name.begins_with("ground__"):
			var id := child_name.trim_prefix("ground__")
			_ground[id] = mi.mesh as ArrayMesh
			_ground_at[id] = here
		_read(child, here)


## A mesh with a node's transform built into its vertices (a held item's, relative to its hand; the
## identity in practice, but it costs nothing to be sure).
static func _baked(mesh: ArrayMesh, xf: Transform3D) -> ArrayMesh:
	if xf.is_equal_approx(Transform3D.IDENTITY):
		return mesh
	var arrays := mesh.surface_get_arrays(0)
	var verts: PackedVector3Array = arrays[Mesh.ARRAY_VERTEX]
	var normals: PackedVector3Array = arrays[Mesh.ARRAY_NORMAL]
	for i in verts.size():
		verts[i] = xf * verts[i]
		normals[i] = (xf.basis * normals[i]).normalized()
	arrays[Mesh.ARRAY_VERTEX] = verts
	arrays[Mesh.ARRAY_NORMAL] = normals
	var out := ArrayMesh.new()
	out.add_surface_from_arrays(Mesh.PRIMITIVE_TRIANGLES, arrays)
	return out


## Every item with a held model, sorted.
static func held_ids() -> Array[String]:
	_load()
	var out: Array[String] = _held.keys()
	out.sort()
	return out


## An item's held model, in grip space; null if it has none.
static func held_mesh(id: String) -> ArrayMesh:
	_load()
	return _held.get(id)


## The hand that holds an item ("main_hand" or "off_hand"), or "" if it has no held model.
static func hand_of(id: String) -> String:
	_load()
	return _hand.get(id, "")


## Whether he carries the item upright when not using it (spears, staffs, the fishing spear and
## shovels).
static func is_upright(id: String) -> bool:
	_load()
	return _upright.get(id, false)


## Every item with a ground model, sorted.
static func ground_ids() -> Array[String]:
	_load()
	var out: Array[String] = _ground.keys()
	out.sort()
	return out


## An item's model for lying on the ground; null if it has none.
static func ground_mesh(id: String) -> ArrayMesh:
	_load()
	return _ground.get(id)


## Where the ground model sits relative to the spot it lies on (a held item's is turned to lie flat).
static func ground_transform(id: String) -> Transform3D:
	_load()
	return _ground_at.get(id, Transform3D.IDENTITY)
