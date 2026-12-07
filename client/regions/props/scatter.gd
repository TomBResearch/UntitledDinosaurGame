@tool
class_name Scatter
extends Node3D
## A region's repeated scenery (boulders, background trees, ferns, bushes, grass, flowers), drawn
## with instancing: for each ScatterLayer, one MultiMeshInstance3D per square cell of the region
## (cell_m on a side), holding every copy whose place is in that cell. A cell off screen is culled
## whole, and a layer with a visibility range stops drawing cells far from the camera. Copies stand
## on the terrain (HeightmapTerrain) at their (x, z).
##
## The MultiMeshes are built when the scene loads (in the editor too) as internal children that are
## never saved, so the scene stores only each layer's places. Cosmetic only: no colliders, so the
## navmesh and the server never see any of it.

## The HeightmapTerrain whose ground the copies stand on.
@export var terrain: NodePath:
	set(value):
		terrain = value
		_rebuild()
@export var layers: Array[ScatterLayer] = []:
	set(value):
		layers = value
		_rebuild()
## The cells' size in metres. Bigger cells mean fewer draw calls but less culling.
@export var cell_m: float = 64.0:
	set(value):
		cell_m = value
		_rebuild()
## Cells for layers with a visibility range (ground cover): smaller, so the range culls them finely.
@export var near_cell_m: float = 32.0:
	set(value):
		near_cell_m = value
		_rebuild()

var _built: Array[MultiMeshInstance3D] = []


func _ready() -> void:
	_rebuild()


## Every MultiMeshInstance3D drawing the layers (for tests and measuring).
func instances() -> Array[MultiMeshInstance3D]:
	return _built


func _rebuild() -> void:
	if not is_inside_tree():
		return
	for mmi in _built:
		remove_child(mmi)
		mmi.free()
	_built.clear()
	var ground := get_node_or_null(terrain) as HeightmapTerrain
	if ground == null:
		return
	for layer in layers:
		if layer != null:
			_build_layer(layer, ground)


func _build_layer(layer: ScatterLayer, ground: HeightmapTerrain) -> void:
	var mesh := ModelLibrary.mesh(layer.model, layer.mesh_name)
	if mesh == null:
		return
	var size := near_cell_m if layer.visible_within_m > 0.0 else cell_m
	# cell key -> indices into layer.points
	var cells: Dictionary[Vector2i, PackedInt32Array] = {}
	for i in layer.points.size():
		var p := layer.points[i]
		var key := Vector2i(floori(p.x / size), floori(p.y / size))
		if not cells.has(key):
			cells[key] = PackedInt32Array()
		cells[key].append(i)
	var keys := cells.keys()
	keys.sort()
	for key: Vector2i in keys:
		var idx := cells[key]
		var mm := MultiMesh.new()
		mm.transform_format = MultiMesh.TRANSFORM_3D
		mm.mesh = mesh
		mm.instance_count = idx.size()
		# Copies are placed relative to the cell's middle, so its AABB (and the visibility range,
		# which measures to it) sits where the copies are.
		var centre := Vector3((key.x + 0.5) * size, 0.0, (key.y + 0.5) * size)
		for n in idx.size():
			var p := layer.points[idx[n]]
			var s := p.w
			var h := layer.heights[idx[n]] if idx[n] < layer.heights.size() else 1.0
			var y := ground.height_at(p.x, p.y) - layer.sink * s * h
			var basis := Basis(Vector3.UP, p.z).scaled(Vector3(s, s * h, s))
			mm.set_instance_transform(n, Transform3D(basis, Vector3(p.x, y, p.y) - centre))
		var mmi := MultiMeshInstance3D.new()
		mmi.name = "%s_%d_%d" % [layer.mesh_name, key.x, key.y]
		mmi.multimesh = mm
		mmi.position = centre
		mmi.cast_shadow = GeometryInstance3D.SHADOW_CASTING_SETTING_ON if layer.cast_shadow else GeometryInstance3D.SHADOW_CASTING_SETTING_OFF
		if layer.visible_within_m > 0.0:
			mmi.visibility_range_end = layer.visible_within_m
			mmi.visibility_range_end_margin = 4.0
			mmi.visibility_range_fade_mode = GeometryInstance3D.VISIBILITY_RANGE_FADE_DISABLED
		add_child(mmi, false, Node.INTERNAL_MODE_FRONT)
		_built.append(mmi)
