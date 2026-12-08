@tool
class_name HeightmapTerrain
extends Node3D
## The ground of a heightmap region, drawn from its collision heightmap when the scene loads (in the
## editor too): flat-shaded triangles coloured from the shared palette (docs/design/art.md), the
## paths laid on top as sandy ribbons, and the water's surface where the ground dips below it. All of
## it is one mesh on the palette material, so the whole ground is one draw call; it casts no shadow
## (its hills barely shade themselves from this sun) but receives every other one.
##
## The scene stores the heights once, in the HeightMapShape3D, so the drawing can't drift from what
## the navmesh was baked on, and the generated mesh is an internal child that is never saved. Colours
## are by what the ground is: grass (in patches of three shades), slopes too steep to walk (cliff
## rock), sandy banks by the water, bare earth in `earth_areas` (cave floors), and paths.

## Palette squares the ground uses, by their ids in assets-src/models/palette.json (a test checks
## they match).
const CELLS: Dictionary[String, Vector2i] = {
	"grass_light": Vector2i(0, 0),
	"grass_olive": Vector2i(1, 0),
	"path_sand": Vector2i(2, 0),
	"earth": Vector2i(3, 0),
	"water_shallow": Vector2i(4, 0),
	"water_deep": Vector2i(5, 0),
	"cliff": Vector2i(13, 10),
	"cliff_dark": Vector2i(14, 10),
	"mud_bank_dark": Vector2i(2, 11),
	"grass_mid": Vector2i(0, 13),
	"grass_dark": Vector2i(1, 13),
	"bank_sand": Vector2i(6, 13),
}
## Squares across the palette (palette.json "cells").
const PALETTE_CELLS := 16
## How far paths and the water sit above the ground they cover, in metres.
const PATH_LIFT_M := 0.07
## Paths are laid in steps of about this along their length.
const PATH_STEP_M := 0.8

## The heightmap to draw. Its cell spacing is `spacing_m` (the CollisionShape3D's x/z scale).
@export var heightmap: HeightMapShape3D:
	set(value):
		heightmap = value
		_rebuild()
@export var spacing_m: float = 2.0:
	set(value):
		spacing_m = value
		_rebuild()
## The palette material (res://assets/models/palette.tres).
@export var material: Material:
	set(value):
		material = value
		_rebuild()
## Slopes steeper than this are drawn as cliff. Matches the navmesh agent's max slope.
@export_range(0.0, 90.0) var cliff_slope_deg: float = 40.0:
	set(value):
		cliff_slope_deg = value
		_rebuild()
## Slopes steeper than this (but walkable) are drawn in the darker grass.
@export_range(0.0, 90.0) var steep_slope_deg: float = 22.0:
	set(value):
		steep_slope_deg = value
		_rebuild()
## The water's surface height. Ground cells that dip below it get a flat water surface; ground just
## above it is drawn as sandy bank.
@export var water_y: float = -0.6:
	set(value):
		water_y = value
		_rebuild()
@export var draw_water: bool = true:
	set(value):
		draw_water = value
		_rebuild()
## Ground up to this far above the water is sandy bank.
@export var bank_above_water_m: float = 0.5:
	set(value):
		bank_above_water_m = value
		_rebuild()
## Areas (x, z in the terrain's frame) drawn as bare earth: cave floors.
@export var earth_areas: Array[Rect2] = []:
	set(value):
		earth_areas = value
		_rebuild()
## The paths: each a list of (x, z) points it passes through, drawn as a smooth sandy ribbon.
@export var paths: Array[PackedVector2Array] = []:
	set(value):
		paths = value
		_rebuild()
@export var path_width_m: float = 2.2:
	set(value):
		path_width_m = value
		_rebuild()

var _view: MeshInstance3D


func _ready() -> void:
	_rebuild()


func _enter_tree() -> void:
	if not Engine.is_editor_hint():
		Ground.set_terrain(self)


func _exit_tree() -> void:
	if Ground.terrain() == self:
		Ground.set_terrain(null)


## The MeshInstance3D drawing it (null before it's in the tree).
func view() -> MeshInstance3D:
	return _view


## The ground's height at (x, z) in this node's frame: on the same two triangles per cell that the
## collision shape uses, so it's where a player's feet are. Off the map, the nearest edge.
func height_at(x: float, z: float) -> float:
	if heightmap == null:
		return 0.0
	var w := heightmap.map_width
	var d := heightmap.map_depth
	var heights := heightmap.map_data
	if w < 2 or d < 2 or heights.size() != w * d:
		return 0.0
	var fx := clampf(x / spacing_m + (w - 1) * 0.5, 0.0, w - 1.001)
	var fz := clampf(z / spacing_m + (d - 1) * 0.5, 0.0, d - 1.001)
	var ix := floori(fx)
	var iz := floori(fz)
	var u := fx - ix
	var v := fz - iz
	var h00 := heights[iz * w + ix]
	var h10 := heights[iz * w + ix + 1]
	var h01 := heights[(iz + 1) * w + ix]
	var h11 := heights[(iz + 1) * w + ix + 1]
	if u + v <= 1.0:
		return h00 + u * (h10 - h00) + v * (h01 - h00)
	return h11 + (1.0 - u) * (h01 - h11) + (1.0 - v) * (h10 - h11)


## What things stand on at (x, z) in this node's frame: the ground, or the water's surface where the
## ground dips below it (Ground).
func surface_at(x: float, z: float) -> float:
	var h := height_at(x, z)
	return maxf(h, water_y) if draw_water else h


## The palette square a ground triangle takes, from its corners (exposed for tests).
func cell_for(a: Vector3, b: Vector3, c: Vector3) -> String:
	var normal := (c - a).cross(b - a).normalized()
	var centre := (a + b + c) / 3.0
	var low := minf(a.y, minf(b.y, c.y))
	if normal.y < cos(deg_to_rad(cliff_slope_deg)):
		# Cliff faces: lit or shaded by which way they face, broken up a little.
		var lit := normal.x * 0.5 + normal.z * 0.7 + _jitter(centre) * 0.5
		return "cliff" if lit > 0.0 else "cliff_dark"
	if maxf(a.y, maxf(b.y, c.y)) < water_y:
		return "mud_bank_dark"
	if low < water_y + bank_above_water_m:
		return "bank_sand"
	for r in earth_areas:
		if r.has_point(Vector2(centre.x, centre.z)):
			return "earth"
	if normal.y < cos(deg_to_rad(steep_slope_deg)):
		return "grass_olive"
	# Broad soft patches of two greens, the same over both triangles of a square so the meadow
	# doesn't read as a mosaic; the light does the rest.
	var q := Vector2(floorf(centre.x / spacing_m) + 0.5, floorf(centre.z / spacing_m) + 0.5) * spacing_m
	var n := 0.6 * sin(q.x * 0.045 + 1.7) * cos(q.y * 0.038 - 0.3) + 0.4 * sin((q.x - q.y) * 0.027 + 0.4)
	if n < 0.45:
		return "grass_light"
	if n < 0.8:
		return "grass_mid"
	return "grass_olive"


## A repeatable -1..1 value for a place, to break up colours (not random: the same every load).
static func _jitter(p: Vector3) -> float:
	var h := sin(p.x * 12.9898 + p.z * 78.233) * 43758.5453
	return (h - floorf(h)) * 2.0 - 1.0


static func uv_of(cell: String) -> Vector2:
	var at: Vector2i = CELLS.get(cell, Vector2i(15, 14))
	return (Vector2(at) + Vector2(0.5, 0.5)) / PALETTE_CELLS


func _rebuild() -> void:
	if not is_inside_tree() or heightmap == null:
		return
	var w := heightmap.map_width
	var d := heightmap.map_depth
	var heights := heightmap.map_data
	if w < 2 or d < 2 or heights.size() != w * d:
		return
	if _view == null:
		_view = MeshInstance3D.new()
		_view.name = "View"
		add_child(_view, false, Node.INTERNAL_MODE_FRONT)
	# HeightMapShape3D is centred on its origin.
	var x0 := -(w - 1) * 0.5 * spacing_m
	var z0 := -(d - 1) * 0.5 * spacing_m
	var st := SurfaceTool.new()
	st.begin(Mesh.PRIMITIVE_TRIANGLES)
	for iz in d - 1:
		for ix in w - 1:
			var p00 := Vector3(x0 + ix * spacing_m, heights[iz * w + ix], z0 + iz * spacing_m)
			var p10 := Vector3(p00.x + spacing_m, heights[iz * w + ix + 1], p00.z)
			var p01 := Vector3(p00.x, heights[(iz + 1) * w + ix], p00.z + spacing_m)
			var p11 := Vector3(p10.x, heights[(iz + 1) * w + ix + 1], p01.z)
			_triangle(st, p00, p10, p01, cell_for(p00, p10, p01))
			_triangle(st, p10, p11, p01, cell_for(p10, p11, p01))
			if draw_water:
				var low := minf(minf(p00.y, p10.y), minf(p01.y, p11.y))
				if low < water_y:
					var cell := "water_deep" if low < water_y - 0.6 else "water_shallow"
					var y := water_y
					_triangle(st, Vector3(p00.x, y, p00.z), Vector3(p10.x, y, p10.z), Vector3(p01.x, y, p01.z), cell)
					_triangle(st, Vector3(p10.x, y, p10.z), Vector3(p11.x, y, p11.z), Vector3(p01.x, y, p01.z), cell)
	for i in paths.size():
		_path(st, paths[i], PATH_LIFT_M + 0.01 * i)
	_view.mesh = st.commit()
	_view.material_override = material
	_view.cast_shadow = GeometryInstance3D.SHADOW_CASTING_SETTING_OFF


func _triangle(st: SurfaceTool, a: Vector3, b: Vector3, c: Vector3, cell: String) -> void:
	var normal := (c - a).cross(b - a).normalized()
	st.set_uv(uv_of(cell))
	st.set_normal(normal)
	st.add_vertex(a)
	st.add_vertex(b)
	st.add_vertex(c)


## A path: a ribbon along a smooth curve through the points, three vertices across (so it bends
## over the ground's folds), lifted just off the ground. It isn't drawn over water: a path into a
## river stops at the bank, and one across the ford carries on, as the ford is above the water.
func _path(st: SurfaceTool, points: PackedVector2Array, lift: float) -> void:
	var curve := _smooth(points)
	if curve.size() < 2:
		return
	var half := path_width_m * 0.5
	var prev: Array[Vector3] = []
	for i in curve.size():
		var c := curve[i]
		var t := (curve[mini(i + 1, curve.size() - 1)] - curve[maxi(i - 1, 0)]).normalized()
		var side := Vector2(-t.y, t.x)
		var wobble := 1.0 + 0.12 * sin(c.x * 0.7 + c.y * 0.4)
		var row: Array[Vector3] = []
		for k: float in [-1.0, -0.3, 0.3, 1.0]:
			var p: Vector2 = c + side * half * wobble * k
			row.append(Vector3(p.x, height_at(p.x, p.y) + lift, p.y))
		var wet := false
		for p in row:
			if p.y - lift < water_y + 0.05:
				wet = true
		if wet:
			prev = []
			continue
		if not prev.is_empty():
			for k in 3:
				_triangle(st, prev[k], row[k], prev[k + 1], "path_sand")
				_triangle(st, prev[k + 1], row[k], row[k + 1], "path_sand")
		prev = row


## The points resampled every PATH_STEP_M along a Catmull-Rom curve through them.
func _smooth(points: PackedVector2Array) -> PackedVector2Array:
	var out := PackedVector2Array()
	var n := points.size()
	if n < 2:
		return out
	for i in n - 1:
		var p0 := points[maxi(i - 1, 0)]
		var p1 := points[i]
		var p2 := points[i + 1]
		var p3 := points[mini(i + 2, n - 1)]
		var steps := maxi(1, ceili(p1.distance_to(p2) / PATH_STEP_M))
		for s in steps:
			var t := float(s) / steps
			var t2 := t * t
			var t3 := t2 * t
			out.append(0.5 * ((2.0 * p1) + (-p0 + p2) * t + (2.0 * p0 - 5.0 * p1 + 4.0 * p2 - p3) * t2
				+ (-p0 + 3.0 * p1 - 3.0 * p2 + p3) * t3))
	out.append(points[n - 1])
	return out
