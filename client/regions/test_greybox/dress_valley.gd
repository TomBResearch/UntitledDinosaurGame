extends SceneTree
## Dresses region.tscn as the starting valley (M7): the ground's palette colours and paths, the
## built models in place of the greybox shapes (boulders, Grug's cave, the Stash Cave), the spawn
## camp, Grug's bed, the matriarch's lair, rocks on the plateau's cliff and the scattered scenery
## (background trees, cycads, bushes, ferns, grass, flowers, pebbles, reeds).
##
##   /Applications/Godot.app/Contents/MacOS/Godot --headless --path client \
##       -s res://regions/test_greybox/dress_valley.gd
##   tools/export-regions.sh test_greybox
##
## It is visual only and moves nothing: every collider, obstacle, marker and spawn stays where it
## is, nothing it adds has a collider, and the navmesh is baked from static colliders only, so the
## navmesh and the exported region are unchanged (no re-bake). It can be run again: it replaces what
## it added before. The scatter is seeded, so a run gives the same scene. Once the valley is being
## dressed by hand in the editor, stop using this and treat the scene as the only source.
##
## The rules for where scenery may go (kept off paths, water, steep ground, gathering spots and
## other markers, creature spawns and the landmarks) are below; see docs/design/art.md.

const SCENE_PATH := "res://regions/test_greybox/region.tscn"
const PALETTE := "res://assets/models/palette.tres"
const SEED := 7001

const WATER_Y := -0.6
const HALF_SIZE_M := 97.0

## The paths, as (x, z) points a smooth curve passes through: from the spawn camp to the Stash Cave,
## the grove, the ford and the far bank, the quarry and the deep pool, the dig sites to the south,
## the river's shallows, and north past Grug's cave and up the ramp to the matriarch's lair.
var _paths: Array[PackedVector2Array] = [
	PackedVector2Array([Vector2(-1, 17.5), Vector2(-6, 13), Vector2(-11, 9), Vector2(-14, 6.8)]),
	PackedVector2Array([Vector2(-11, 9), Vector2(-18, 7), Vector2(-25, 4)]),
	PackedVector2Array([Vector2(1.5, 15.5), Vector2(9, 10), Vector2(14, 8), Vector2(22, 9), Vector2(29, 9), Vector2(36, 9), Vector2(55, 15)]),
	PackedVector2Array([Vector2(9, 10), Vector2(7.5, 3), Vector2(10.5, -3), Vector2(11, -9), Vector2(14, -11.5)]),
	PackedVector2Array([Vector2(-1, 20.5), Vector2(-4, 26), Vector2(-5, 33), Vector2(-8, 45)]),
	PackedVector2Array([Vector2(5.5, 20), Vector2(12, 21), Vector2(18, 21.5)]),
	PackedVector2Array([Vector2(-11, 9), Vector2(-12, 0), Vector2(-14, -12)]),
	PackedVector2Array([Vector2(-14, -12), Vector2(-30, -12), Vector2(-42, -13), Vector2(-50.5, -15.5)]),
	PackedVector2Array([Vector2(-14, -12), Vector2(-10, -25), Vector2(-8, -38), Vector2(-10, -52), Vector2(-20, -56), Vector2(-32, -57), Vector2(-39, -58)]),
	PackedVector2Array([Vector2(-42, -58), Vector2(-50, -62), Vector2(-60, -68), Vector2(-64, -70)]),
]
## Bare earth: Grug's cave floor (out to the walls' outsides, so no grass shows at their feet) and
## the trampled ground of the spawn camp.
const EARTH: Array[Rect2] = [Rect2(-67, -48, 24, 32), Rect2(-6.5, 16, 15, 9.5)]

## Kept clear of everything scattered: Grug's cave (walls, roof and floor) and its mouth.
const CAVE := Rect2(-68, -50, 26, 40)
## Kept clear of tall scenery (trees, cycads, bushes): (x, z, radius) around the landmarks and the
## creature spawns, so players see the creatures and can click them.
const TALL_CLEAR: Array[Vector3] = [
	Vector3(0, 21, 14), # spawn camp
	Vector3(-14, 3, 7), # Stash Cave
	Vector3(-68, -72, 16), # the matriarch's lair, where she fights
	Vector3(-18, 40, 12), # raptors
	Vector3(-16, -22, 14), # protoceratops
	Vector3(-50, -10, 9), # in front of Grug's cave
	Vector3(-43, -58, 5), # the lair camp fire
]
## Kept clear of ground cover (grass, flowers): the lair's nest and the fires.
const GROUND_CLEAR: Array[Vector3] = [Vector3(-68, -72, 5), Vector3(-1, 19, 1.8), Vector3(20, 22.5, 1.8)]


## One kind of scattered scenery and its rules.
class Rule:
	var mesh: String
	var count: int
	## Members per clump (1: no clumps) and how far they spread from its middle.
	var clump: int = 1
	var clump_m: float = 0.0
	var spacing_m: float = 1.0
	var scale_min: float = 1.0
	var scale_max: float = 1.0
	var max_slope_deg: float = 22.0
	var path_clear_m: float = 1.4
	var marker_clear_m: float = 1.6
	var tall: bool = false
	## 0..1 chance a place is kept, from where it is (background trees thin out near the camp).
	var density: Callable = Callable()
	var reeds: bool = false
	var cast_shadow: bool = false
	var visible_within_m: float = 0.0
	var sink: float = 0.1

	func _init(m: String, n: int) -> void:
		mesh = m
		count = n


var _terrain: HeightmapTerrain
var _markers: Array[Vector2] = []
var _boulders: Array[Vector3] = []
var _rng := RandomNumberGenerator.new()


func _initialize() -> void:
	var packed := load(SCENE_PATH) as PackedScene
	var root := packed.instantiate(PackedScene.GEN_EDIT_STATE_INSTANCE) as Node3D
	# HeightmapTerrain and the props build their meshes when they enter the tree.
	get_root().add_child(root)
	_terrain = root.get_node("NavigationRegion3D/Terrain/Visual") as HeightmapTerrain
	_terrain.material = load(PALETTE) as Material
	_terrain.earth_areas = EARTH
	_terrain.paths = _paths
	_check_paths()

	var old_water := root.get_node_or_null("Water")
	if old_water != null:
		root.remove_child(old_water)
		old_water.free()
	_collect_markers(root.get_node("Markers"))
	_markers.append(Vector2(-14, 1.5)) # the Stash Cave

	var valley := root.get_node_or_null("Valley")
	if valley != null:
		root.remove_child(valley)
		valley.free()
	valley = Node3D.new()
	valley.name = "Valley"
	root.add_child(valley)
	valley.owner = root

	var scatter := Scatter.new()
	scatter.name = "Scatter"
	valley.add_child(scatter)
	scatter.owner = root
	scatter.terrain = scatter.get_path_to(_terrain)
	var layers: Array[ScatterLayer] = []
	layers.append_array(_dress_boulders(root.get_node("NavigationRegion3D/Rocks")))
	_dress_cave(root, root.get_node("NavigationRegion3D/Cave"))
	_dress_stash(root, root.get_node("NavigationRegion3D/StashCave") as Node3D)
	_dress_camp(root, valley)
	_dress_lair(root, valley)
	layers.append_array(_cliff_rocks())
	for rule in _rules():
		layers.append(_scatter(rule))
	scatter.layers = layers

	root.get_parent().remove_child(root)
	var out := PackedScene.new()
	var err := out.pack(root)
	if err == OK:
		err = ResourceSaver.save(out, SCENE_PATH)
	var copies := 0
	for layer in layers:
		copies += layer.points.size()
		print("  %-14s %5d" % [layer.mesh_name, layer.points.size()])
	print("dressed %s: %d scattered copies in %d layers (%s)" % [SCENE_PATH, copies, layers.size(), error_string(err)])
	root.free()
	quit(0 if err == OK else 1)


## Every path should run on walkable ground; prints the steepest place on each.
func _check_paths() -> void:
	for i in _paths.size():
		var steepest := 0.0
		for k in _paths[i].size() - 1:
			var a := _paths[i][k]
			var b := _paths[i][k + 1]
			var steps := ceili(a.distance_to(b))
			for s in steps:
				var p := a.lerp(b, float(s) / steps)
				steepest = maxf(steepest, _slope_deg(p.x, p.y))
		print("  path %d: steepest %.0f°" % [i, steepest])


func _collect_markers(node: Node) -> void:
	for child in node.get_children():
		if child is Marker3D:
			var p := _global(child as Node3D).origin
			_markers.append(Vector2(p.x, p.z))
		_collect_markers(child)


## A node's transform in the scene's frame (the scene isn't in the tree, so no global_transform).
static func _global(node: Node3D) -> Transform3D:
	var t := node.transform
	var parent := node.get_parent()
	while parent != null:
		if parent is Node3D:
			t = (parent as Node3D).transform * t
		parent = parent.get_parent()
	return t


func _prop(root: Node, parent: Node, prop_name: String, model: String, mesh: String, at: Vector3,
		yaw: float = 0.0, shadow: bool = true) -> PropModel:
	var old := parent.get_node_or_null(prop_name)
	if old != null:
		parent.remove_child(old)
		old.free()
	var prop := PropModel.new()
	prop.name = prop_name
	prop.model = model
	prop.mesh_name = mesh
	prop.cast_shadow = shadow
	prop.position = at
	prop.rotation.y = yaw
	parent.add_child(prop)
	prop.owner = root
	return prop


func _ground(x: float, z: float) -> Vector3:
	return Vector3(x, _terrain.height_at(x, z), z)


## The yaw that turns a model's front (+Z) from (x, z) towards (tx, tz).
static func _facing(x: float, z: float, tx: float, tz: float) -> float:
	return atan2(tx - x, tz - z)


func _remove(parent: Node, child_name: String) -> void:
	var child := parent.get_node_or_null(child_name)
	if child != null:
		parent.remove_child(child)
		child.free()


## The greybox boulders become three boulder models drawn with instancing, each stretched to its
## rock's collider (a cone: its bottom radius and height) and turned as the rock is.
func _dress_boulders(rocks: Node) -> Array[ScatterLayer]:
	var layers: Array[ScatterLayer] = []
	for mesh: String in ["boulder_a", "boulder_b", "boulder_c"]:
		var layer := ScatterLayer.new()
		layer.model = "scenery"
		layer.mesh_name = mesh
		layer.sink = 0.1
		layers.append(layer)
	var n := 0
	for child in rocks.get_children():
		var body := child as StaticBody3D
		if body == null:
			continue
		_remove(body, "Mesh")
		var shape := (body.get_node("Collision") as CollisionShape3D).shape as ConvexPolygonShape3D
		var low := INF
		var high := -INF
		for p in shape.points:
			low = minf(low, p.y)
			high = maxf(high, p.y)
		var radius := 0.0
		for p in shape.points:
			if p.y < low + 0.01:
				radius = maxf(radius, Vector2(p.x, p.z).length())
		var t := _global(body)
		var yaw := atan2(t.basis.z.x, t.basis.z.z)
		var pos := t.origin
		var s := radius * 0.95
		var layer := layers[n % 3]
		layer.points.append(Vector4(pos.x, pos.z, yaw, s))
		layer.heights.append((high - low) / (1.6 * s))
		_boulders.append(Vector3(pos.x, pos.z, radius))
		n += 1
	return layers


## Grug's cave: its rock and roof drawn as models filling the colliders (which stay in the
## camera_cutaway group), the dark back wall, and Grug's bed.
func _dress_cave(root: Node, cave: Node) -> void:
	for piece: String in ["WallWest", "WallEast", "Roof"]:
		var body := cave.get_node(piece) as Node3D
		_remove(body, "Mesh")
		var mesh: String = "grugs_cave__" + piece.to_snake_case()
		_prop(root, body, "Model", "landmarks", mesh, Vector3.ZERO)
	var dark := cave.get_node_or_null("Darkness") as Node3D
	var back_at := Vector3(-55, 5.174, -40.75)
	if dark != null:
		back_at = dark.position
		cave.remove_child(dark)
		dark.free()
	_prop(root, cave, "Back", "landmarks", "grugs_cave__back", back_at, 0.0, false)
	_prop(root, cave, "Bed", "landmarks", "grugs_cave__bed", _ground(-59.0, -36.0), PI * 0.5, false)
	_prop(root, cave, "Bones", "landmarks", "bones", _ground(-51.0, -38.5), 0.7, false)


## The Stash Cave: one model in place of the greybox rock, mouth and post (the collider, the sign
## and the bank marker stay). The sign goes up above the bigger rock.
func _dress_stash(root: Node, stash: Node3D) -> void:
	var rock := stash.get_node("Rock") as Node3D
	_remove(rock, "Mesh")
	_remove(stash, "Mouth")
	_remove(stash, "Post")
	_prop(root, stash, "Model", "landmarks", "stash_cave", rock.position + Vector3(0, 1.4, 0))
	var sign_label := stash.get_node("Sign") as Label3D
	sign_label.position = Vector3(0, 6.0, -2.6)


## The spawn camp: tents, a drying rack and log seats round the fire, kept out of the way of the
## stations, the gathering spots and the paths through it.
func _dress_camp(root: Node, valley: Node) -> void:
	var camp := Node3D.new()
	camp.name = "SpawnCamp"
	valley.add_child(camp)
	camp.owner = root
	_prop(root, camp, "TentEast", "landmarks", "tent", _ground(11.5, 26.5), _facing(11.5, 26.5, 1, 21))
	_prop(root, camp, "TentWest", "landmarks", "tent", _ground(-13, 30.5), _facing(-13, 30.5, -3, 23))
	_prop(root, camp, "DryingRack", "landmarks", "drying_rack", _ground(9, 30.5), _facing(9, 30.5, 1, 21))
	_prop(root, camp, "LogSeatNorth", "landmarks", "log_seat", _ground(-3.6, 17.2), _facing(-3.6, 17.2, -1, 19), false)
	_prop(root, camp, "LogSeatWest", "landmarks", "log_seat", _ground(-4.0, 20.6), _facing(-4.0, 20.6, -1, 19), false)


## The matriarch's lair on the plateau: her nest under her spawn, a stone scored with claw marks,
## two standing stones by the way up and old bones.
func _dress_lair(root: Node, valley: Node) -> void:
	var lair := Node3D.new()
	lair.name = "Lair"
	valley.add_child(lair)
	lair.owner = root
	_prop(root, lair, "Nest", "landmarks", "lair_nest", _ground(-68, -72), 0.4, false)
	_prop(root, lair, "ClawStone", "landmarks", "claw_stone", _ground(-82, -62), _facing(-82, -62, -60, -66))
	_prop(root, lair, "StandingStoneNorth", "landmarks", "standing_stone", _ground(-54.5, -59.5), 0.3)
	_prop(root, lair, "StandingStoneSouth", "landmarks", "standing_stone", _ground(-57.5, -70.5), 1.9)
	_prop(root, lair, "BonesWest", "landmarks", "bones", _ground(-63, -76.5), 2.2, false)
	_prop(root, lair, "BonesEast", "landmarks", "bones", _ground(-72.5, -77), 4.0, false)


## Big rocks along the plateau's cliffs, nudged uphill so they lean on the face rather than stand
## in the way at its foot. Not in Grug's cave, whose rock is its own model.
func _cliff_rocks() -> Array[ScatterLayer]:
	var places: Array[Vector2] = []
	var x := -HALF_SIZE_M
	while x <= HALF_SIZE_M:
		var z := -HALF_SIZE_M
		while z <= HALF_SIZE_M:
			if _slope_deg(x, z) > 40.0 and not CAVE.grow(2.0).has_point(Vector2(x, z)):
				places.append(Vector2(x, z))
			z += 1.0
		x += 1.0
	_rng.seed = SEED
	_shuffle(places)
	var layers: Array[ScatterLayer] = []
	for mesh: String in ["cliff_rock_a", "cliff_rock_b"]:
		var layer := ScatterLayer.new()
		layer.model = "landmarks"
		layer.mesh_name = mesh
		layer.sink = 0.15
		layers.append(layer)
	var kept: Array[Vector2] = []
	for i in places.size():
		var p := places[i]
		var near := false
		for q in kept:
			if p.distance_to(q) < 4.5:
				near = true
				break
		if near:
			continue
		kept.append(p)
		var up := _uphill(p.x, p.y)
		var at := p + up * 1.5
		var s := _rng.randf_range(0.75, 1.15)
		var layer := layers[kept.size() % 2]
		layer.points.append(Vector4(at.x, at.y, atan2(-up.x, -up.y) + _rng.randf_range(-0.5, 0.5), s))
		layer.heights.append(_rng.randf_range(0.9, 1.3))
	return layers


func _rules() -> Array[Rule]:
	var rules: Array[Rule] = []
	var conifer := Rule.new("conifer", 140)
	conifer.tall = true
	conifer.spacing_m = 5.0
	conifer.scale_min = 0.8
	conifer.scale_max = 1.35
	conifer.max_slope_deg = 34.0
	conifer.path_clear_m = 4.0
	conifer.marker_clear_m = 6.0
	conifer.cast_shadow = true
	# On the hills, the plateau and the map's edges, as in the concept; not out in the meadows
	# players cross, where a tall tree would hide them.
	conifer.density = func(x: float, z: float) -> float:
		var d := Vector2(x, z).distance_to(Vector2(-4, 12))
		var hill := clampf((_terrain.height_at(x, z) - 2.0) / 3.0, 0.0, 1.0)
		var edge := clampf((maxf(absf(x), absf(z)) - 62.0) / 20.0, 0.0, 1.0)
		return clampf((d - 30.0) / 20.0, 0.0, 1.0) * maxf(hill, edge)
	rules.append(conifer)
	var cycad := Rule.new("cycad", 45)
	cycad.tall = true
	cycad.spacing_m = 4.0
	cycad.scale_min = 0.9
	cycad.scale_max = 1.4
	cycad.path_clear_m = 2.5
	cycad.marker_clear_m = 4.0
	cycad.cast_shadow = true
	cycad.density = func(x: float, z: float) -> float:
		return clampf((Vector2(x, z).distance_to(Vector2(0, 19)) - 14.0) / 10.0, 0.0, 1.0)
	rules.append(cycad)
	var bush := Rule.new("bush", 90)
	bush.clump = 3
	bush.clump_m = 2.5
	bush.tall = true
	bush.spacing_m = 1.6
	bush.scale_min = 0.7
	bush.scale_max = 1.3
	bush.path_clear_m = 2.0
	bush.marker_clear_m = 3.0
	rules.append(bush)
	var fern := Rule.new("fern", 170)
	fern.clump = 4
	fern.clump_m = 2.0
	fern.spacing_m = 1.0
	fern.scale_min = 0.7
	fern.scale_max = 1.3
	fern.max_slope_deg = 30.0
	fern.path_clear_m = 1.5
	fern.marker_clear_m = 2.0
	fern.visible_within_m = 70.0
	rules.append(fern)
	var grass := Rule.new("grass", 3000)
	grass.clump = 10
	grass.clump_m = 1.6
	grass.spacing_m = 0.35
	grass.scale_min = 0.8
	grass.scale_max = 1.5
	grass.path_clear_m = 1.3
	grass.marker_clear_m = 1.2
	grass.visible_within_m = 40.0
	grass.sink = 0.05
	grass.density = _meadow
	rules.append(grass)
	var flowers := Rule.new("flowers", 480)
	flowers.clump = 6
	flowers.clump_m = 1.4
	flowers.spacing_m = 0.5
	flowers.scale_min = 0.8
	flowers.scale_max = 1.3
	flowers.path_clear_m = 1.3
	flowers.marker_clear_m = 1.4
	flowers.visible_within_m = 40.0
	flowers.density = _meadow
	rules.append(flowers)
	var pebbles := Rule.new("pebbles", 300)
	pebbles.spacing_m = 1.0
	pebbles.scale_min = 0.8
	pebbles.scale_max = 1.8
	pebbles.max_slope_deg = 35.0
	pebbles.path_clear_m = 0.9
	pebbles.marker_clear_m = 1.2
	pebbles.visible_within_m = 50.0
	pebbles.sink = 0.2
	rules.append(pebbles)
	var reeds := Rule.new("reeds", 130)
	reeds.reeds = true
	reeds.clump = 4
	reeds.clump_m = 1.5
	reeds.spacing_m = 0.6
	reeds.scale_min = 0.8
	reeds.scale_max = 1.3
	reeds.max_slope_deg = 35.0
	reeds.path_clear_m = 2.0
	reeds.marker_clear_m = 1.8
	reeds.visible_within_m = 60.0
	reeds.sink = 0.05
	rules.append(reeds)
	return rules


## Grass and flowers grow thick in patches and thin between.
static func _meadow(x: float, z: float) -> float:
	var n := sin(x * 0.11 + 0.4) * cos(z * 0.09 - 1.1) + 0.5 * sin((x + z) * 0.05 + 2.0)
	return clampf(0.35 + n * 0.5, 0.05, 1.0)


func _scatter(rule: Rule) -> ScatterLayer:
	_rng.seed = SEED + hash(rule.mesh)
	var layer := ScatterLayer.new()
	layer.model = "scenery"
	layer.mesh_name = rule.mesh
	layer.sink = rule.sink
	layer.cast_shadow = rule.cast_shadow
	layer.visible_within_m = rule.visible_within_m
	var placed: Dictionary[Vector2i, Array] = {}
	var tries := 0
	while layer.points.size() < rule.count and tries < rule.count * 40:
		tries += 1
		var centre := Vector2(_rng.randf_range(-HALF_SIZE_M, HALF_SIZE_M), _rng.randf_range(-HALF_SIZE_M, HALF_SIZE_M))
		if not _allowed(rule, centre):
			continue
		for k in rule.clump:
			if layer.points.size() >= rule.count:
				break
			var p := centre
			if k > 0:
				p += Vector2.from_angle(_rng.randf() * TAU) * rule.clump_m * sqrt(_rng.randf())
				if not _allowed(rule, p):
					continue
			if _crowded(placed, p, rule.spacing_m):
				continue
			var cell := Vector2i(floori(p.x / 4.0), floori(p.y / 4.0))
			if not placed.has(cell):
				placed[cell] = []
			placed[cell].append(p)
			layer.points.append(Vector4(p.x, p.y, _rng.randf() * TAU, _rng.randf_range(rule.scale_min, rule.scale_max)))
	return layer


func _allowed(rule: Rule, p: Vector2) -> bool:
	if absf(p.x) > HALF_SIZE_M or absf(p.y) > HALF_SIZE_M:
		return false
	if CAVE.has_point(p):
		return false
	var h := _terrain.height_at(p.x, p.y)
	if rule.reeds:
		if h < WATER_Y - 0.15 or h > WATER_Y + 0.35:
			return false
	elif h < WATER_Y + 0.6:
		return false
	if _slope_deg(p.x, p.y) > rule.max_slope_deg:
		return false
	if rule.density.is_valid() and _rng.randf() > (rule.density.call(p.x, p.y) as float):
		return false
	for m in _markers:
		if p.distance_to(m) < rule.marker_clear_m:
			return false
	for b in _boulders:
		if p.distance_to(Vector2(b.x, b.y)) < b.z + (1.0 if rule.tall else 0.2):
			return false
	if not rule.tall:
		for r in EARTH:
			if r.has_point(p):
				return rule.mesh == "pebbles"
		for c in GROUND_CLEAR:
			if p.distance_to(Vector2(c.x, c.y)) < c.z:
				return false
	else:
		for c in TALL_CLEAR:
			if p.distance_to(Vector2(c.x, c.y)) < c.z:
				return false
	for path in _paths:
		for k in path.size() - 1:
			if _segment_distance(p, path[k], path[k + 1]) < rule.path_clear_m + _terrain.path_width_m * 0.5:
				return false
	return true


static func _crowded(placed: Dictionary[Vector2i, Array], p: Vector2, spacing: float) -> bool:
	var cell := Vector2i(floori(p.x / 4.0), floori(p.y / 4.0))
	for dx in range(-1, 2):
		for dz in range(-1, 2):
			var near: Array = placed.get(cell + Vector2i(dx, dz), [])
			for q: Vector2 in near:
				if p.distance_to(q) < spacing:
					return true
	return false


static func _segment_distance(p: Vector2, a: Vector2, b: Vector2) -> float:
	var ab := b - a
	var t := clampf((p - a).dot(ab) / maxf(ab.length_squared(), 0.0001), 0.0, 1.0)
	return p.distance_to(a + ab * t)


func _slope_deg(x: float, z: float) -> float:
	var g := _gradient(x, z)
	return rad_to_deg(atan(g.length()))


func _gradient(x: float, z: float) -> Vector2:
	var e := 0.5
	return Vector2(
		(_terrain.height_at(x + e, z) - _terrain.height_at(x - e, z)) / (2.0 * e),
		(_terrain.height_at(x, z + e) - _terrain.height_at(x, z - e)) / (2.0 * e))


func _uphill(x: float, z: float) -> Vector2:
	var g := _gradient(x, z)
	return g.normalized() if g.length() > 0.001 else Vector2.ZERO


func _shuffle(a: Array[Vector2]) -> void:
	for i in range(a.size() - 1, 0, -1):
		var j := _rng.randi_range(0, i)
		var t := a[i]
		a[i] = a[j]
		a[j] = t
