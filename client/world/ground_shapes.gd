class_name GroundShapes
extends Node3D
## Attacks coming down on the ground (ground_shape): each shape (circle, cone, line or ring) is drawn
## flat at its origin from when it arrives until its land tick, a faint outline with a brighter fill
## that grows to the edge as the moment nears, then it's gone. Where it hits and who it hurts is the
## server's to decide; this only shows it (CLAUDE.md rule 2).

## Lifted a little so it doesn't z-fight with the ground.
const LIFT_M := 0.06
## Triangles round a full circle.
const SEGMENTS := 48
const AREA_COLOR := Color(0.9, 0.15, 0.1, 0.25)
const FILL_COLOR := Color(1.0, 0.3, 0.1, 0.45)

## The server tick now (set by attach, or by tests).
var tick_source: Callable = func() -> float: return 0.0

## id -> [the shape's node, its fill, the tick it arrived, its land tick, its kind].
var _shapes: Dictionary[int, Array] = {}


func attach(net: NetClient) -> void:
	tick_source = net.server_tick_now
	net.ground_shape.connect(add_shape)
	net.disconnected.connect(func(_d: String, _k: bool) -> void: clear())


func count() -> int:
	return _shapes.size()


func has_shape(id: int) -> bool:
	return _shapes.has(id)


## The shape's node (tests).
func shape_node(id: int) -> Node3D:
	return _shapes[id][0] if _shapes.has(id) else null


func clear() -> void:
	for id: int in _shapes.keys():
		_remove(id)


func add_shape(m: Proto.GroundShape) -> void:
	if _shapes.has(m.id):
		_remove(m.id)
	var root := Node3D.new()
	root.name = "Shape%d" % m.id
	root.position = Ground.under(Vector3(m.origin) / 100.0) + Vector3.UP * LIFT_M
	root.rotation.y = -deg_to_rad(m.facing / 100.0) # facing is from +X towards +Z
	var mesh := mesh_of(m)
	var area := MeshInstance3D.new()
	area.name = "Area"
	area.mesh = mesh
	area.material_override = _material(AREA_COLOR)
	root.add_child(area)
	var fill := MeshInstance3D.new()
	fill.name = "Fill"
	fill.mesh = mesh
	fill.material_override = _material(FILL_COLOR)
	fill.position.y = 0.01
	root.add_child(fill)
	add_child(root)
	var now: float = tick_source.call()
	_shapes[m.id] = [root, fill, now, float(m.land_tick), m.kind]
	_grow(m.id)


## How far from arriving to landing a shape is, 0 to 1.
func progress(id: int) -> float:
	var s: Array = _shapes[id]
	var from: float = s[2]
	var land: float = s[3]
	if land <= from:
		return 1.0
	var now: float = tick_source.call()
	return clampf((now - from) / (land - from), 0.0, 1.0)


func _process(_delta: float) -> void:
	var now: float = tick_source.call()
	for id: int in _shapes.keys():
		var land: float = _shapes[id][3]
		if now >= land:
			_remove(id)
		else:
			_grow(id)


func _grow(id: int) -> void:
	var s: Array = _shapes[id]
	var fill: MeshInstance3D = s[1]
	var p := maxf(progress(id), 0.01)
	# A line fills along its length; the rest grow out from their origin.
	fill.scale = Vector3(p, 1.0, 1.0) if s[4] == Proto.ShapeKind.LINE else Vector3(p, 1.0, p)


func _remove(id: int) -> void:
	var root: Node3D = _shapes[id][0]
	root.queue_free()
	_shapes.erase(id)


static func _material(color: Color) -> StandardMaterial3D:
	var mat := StandardMaterial3D.new()
	mat.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
	mat.transparency = BaseMaterial3D.TRANSPARENCY_ALPHA
	mat.cull_mode = BaseMaterial3D.CULL_DISABLED
	mat.albedo_color = color
	return mat


## The shape's flat mesh in metres, in its own frame: origin at 0, facing +X.
static func mesh_of(m: Proto.GroundShape) -> ArrayMesh:
	var st := SurfaceTool.new()
	st.begin(Mesh.PRIMITIVE_TRIANGLES)
	var radius := m.radius / 100.0
	match m.kind:
		Proto.ShapeKind.CIRCLE:
			_fan(st, radius, -PI, PI, SEGMENTS)
		Proto.ShapeKind.CONE:
			var half := deg_to_rad(m.angle) / 2.0
			_fan(st, radius, -half, half, maxi(4, ceili(SEGMENTS * m.angle / 360.0)))
		Proto.ShapeKind.RING:
			_band(st, m.inner / 100.0, radius)
		Proto.ShapeKind.LINE:
			var length := m.length / 100.0
			var w := m.width / 200.0
			for v: Vector3 in [Vector3(0, 0, -w), Vector3(length, 0, -w), Vector3(length, 0, w),
					Vector3(0, 0, -w), Vector3(length, 0, w), Vector3(0, 0, w)]:
				st.add_vertex(v)
	return st.commit()


## The point at angle a (from +X towards +Z) and distance r.
static func _at(a: float, r: float) -> Vector3:
	return Vector3(cos(a) * r, 0.0, sin(a) * r)


static func _fan(st: SurfaceTool, r: float, from: float, to: float, steps: int) -> void:
	for i in steps:
		var a := lerpf(from, to, float(i) / steps)
		var b := lerpf(from, to, float(i + 1) / steps)
		st.add_vertex(Vector3.ZERO)
		st.add_vertex(_at(a, r))
		st.add_vertex(_at(b, r))


static func _band(st: SurfaceTool, inner: float, outer: float) -> void:
	for i in SEGMENTS:
		var a := TAU * i / SEGMENTS
		var b := TAU * (i + 1) / SEGMENTS
		for v: Vector3 in [_at(a, inner), _at(a, outer), _at(b, outer), _at(a, inner), _at(b, outer), _at(b, inner)]:
			st.add_vertex(v)
