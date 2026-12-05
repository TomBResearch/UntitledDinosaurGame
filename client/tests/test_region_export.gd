extends GutTest
## The region exporter's pure parts (client/tools/region_export.gd): number formatting, the
## deterministic JSON writer, and building the region file from an in-memory scene.

const SpawnPointScript := preload("res://regions/markers/spawn_point.gd")
const RespawnPointScript := preload("res://regions/markers/respawn_point.gd")
const ResourceNodeScript := preload("res://regions/markers/resource_node.gd")
const EntryPointScript := preload("res://regions/markers/entry_point.gd")
const RegionExitScript := preload("res://regions/markers/region_exit.gd")
const BankMarkerScript := preload("res://regions/markers/bank_marker.gd")
const NpcMarkerScript := preload("res://regions/markers/npc_marker.gd")
const QuestTriggerScript := preload("res://regions/markers/quest_trigger.gd")


func test_numbers_are_millimetres_with_fixed_decimals() -> void:
	assert_eq(RegionExport.format_number(1.0), "1.000")
	assert_eq(RegionExport.format_number(1.23456), "1.235")
	assert_eq(RegionExport.format_number(-2.5), "-2.500")
	assert_eq(RegionExport.format_number(12.0004), "12.000")


func test_negative_zero_is_written_as_zero() -> void:
	assert_eq(RegionExport.format_number(-0.0), "0.000")
	assert_eq(RegionExport.format_number(-0.0002), "0.000")


func test_json_sorts_keys_and_types_numbers() -> void:
	var text := RegionExport.to_json({"b": 1, "a": 2.5, "c": "x\"y", "d": true, "e": null})
	assert_eq(text, '{\n  "a": 2.500,\n  "b": 1,\n  "c": "x\\"y",\n  "d": true,\n  "e": null\n}\n')


func test_json_expands_lists_of_containers_and_inlines_the_rest() -> void:
	var data := {
		"navmesh": {"vertices": [[0.0, 1.0, 2.0], [3.0, 4.0, 5.0]], "polygons": [[0, 1, 2]]},
		"spawns": [{"pos": [1.0, 2.0, 3.0]}],
		"empty": [],
		"none": {},
	}
	var want := "\n".join([
		"{",
		'  "empty": [],',
		'  "navmesh": {',
		'    "polygons": [',
		"      [0,1,2]",
		"    ],",
		'    "vertices": [',
		"      [0.000,1.000,2.000],",
		"      [3.000,4.000,5.000]",
		"    ]",
		"  },",
		'  "none": {},',
		'  "spawns": [',
		'    {"pos":[1.000,2.000,3.000]}',
		"  ]",
		"}",
		"",
	])
	assert_eq(RegionExport.to_json(data), want)


func test_json_is_deterministic() -> void:
	var a := {"z": [1.0, 2.0], "a": {"y": 1, "x": 2}}
	var b := {"a": {"x": 2, "y": 1}, "z": [1.0, 2.0]}
	assert_eq(RegionExport.to_json(a), RegionExport.to_json(b))


func test_builds_a_full_region() -> void:
	var root := _region()
	var result := RegionExport.build(root, "test_region", "abc123")
	assert_eq(result.errors, PackedStringArray())
	var data := result.data
	_eq(data, "format", RegionExport.FORMAT)
	_eq(data, "region_id", "test_region")
	_eq(data, "source_hash", "abc123")
	var navmesh: Dictionary = data["navmesh"]
	# The NavigationRegion3D sits 10 m east of the root, so its vertices move with it.
	_eq(navmesh, "vertices", [[10.0, 0.0, 0.0], [14.0, 0.0, 0.0], [10.0, 0.0, 4.0]])
	_eq(navmesh, "polygons", [[0, 1, 2]])
	# Markers inherit their parents' transforms.
	_eq(data, "player_spawns", [{"pos": [1.0, 2.0, 3.0]}])
	_eq(data, "respawn_points", [{"pos": [5.0, 0.0, 5.0]}])
	_eq(data, "creature_spawns", [{
		"pos": [0.0, 0.0, 0.0], "creature_id": "small_raptor", "count": 3,
		"wander_radius": 8.0, "respawn_s": 45.0,
	}])
	_eq(data, "resource_nodes", [{"pos": [0.0, 0.0, 0.0], "node_id": "oak_tree"}])
	var npcs: Array = data["npcs"]
	assert_eq(npcs.size(), 1)
	var npc: Dictionary = npcs[0]
	_eq(npc, "npc_id", "elder")
	_eq(npc, "pos", [3.0, 0.0, -2.0])
	assert_almost_eq(_at(npc, "yaw") as float, -PI / 2.0, 0.0001, "an NPC faces the way its marker turns")
	var entries: Array = data["entry_points"]
	var entry: Dictionary = entries[0]
	_eq(entry, "entry_id", "from_cave")
	assert_almost_eq(_at(entry, "yaw") as float, PI / 2.0, 0.0001)
	var exits: Array = data["exits"]
	var exit_data: Dictionary = exits[0]
	_eq(exit_data, "target_region", "cave")
	_eq(exit_data, "target_entry", "from_outside")
	_eq(exit_data, "pos", [0.0, 1.0, -20.0])
	_eq(exit_data, "size", [4.0, 2.0, 1.0])
	var areas: Array = data["quest_areas"]
	assert_eq(areas.size(), 2)
	_eq(areas[0] as Dictionary, "id", "den")
	_eq(areas[0] as Dictionary, "shape", "box")
	_eq(areas[0] as Dictionary, "pos", [-5.0, 0.5, 2.0])
	_eq(areas[0] as Dictionary, "size", [6.0, 3.0, 8.0])
	assert_almost_eq(_at(areas[0] as Dictionary, "yaw") as float, 0.5, 0.0001)
	_eq(areas[1] as Dictionary, "id", "pool")
	_eq(areas[1] as Dictionary, "shape", "cylinder")
	_eq(areas[1] as Dictionary, "pos", [3.0, 0.0, 3.0])
	_eq(areas[1] as Dictionary, "radius", 2.5)
	_eq(areas[1] as Dictionary, "height", 4.0)


func test_quest_triggers_need_an_id_a_shape_and_no_tilt() -> void:
	var root := _region()
	(root.find_child("Den", true, false) as QuestTrigger).area_id = "pool"
	var tilted := _quest_trigger("tilted", Vector3.ZERO, BoxShape3D.new())
	tilted.rotation.x = 0.3
	root.add_child(tilted)
	var shapeless := Area3D.new()
	shapeless.set_script(QuestTriggerScript)
	shapeless.set("area_id", "shapeless")
	root.add_child(shapeless)
	var nameless := _quest_trigger("", Vector3.ZERO, BoxShape3D.new())
	root.add_child(nameless)
	var errors := RegionExport.build(root, "r", "h").errors
	assert_eq(errors.size(), 4, str(errors))
	assert_string_contains(errors[0], "duplicate area_id")
	assert_string_contains(errors[1], "only be rotated about +Y")
	assert_string_contains(errors[2], "needs a CollisionShape3D")
	assert_string_contains(errors[3], "no area_id")


func test_marker_order_follows_the_scene_tree() -> void:
	var root := _region()
	var second := _marker(SpawnPointScript, Vector3(9.0, 0.0, 9.0))
	root.add_child(second)
	var data := RegionExport.build(root, "r", "h").data
	_eq(data, "player_spawns", [{"pos": [1.0, 2.0, 3.0]}, {"pos": [9.0, 0.0, 9.0]}])


func test_banks_are_exported_in_tree_order_and_found_from_their_visual() -> void:
	var root := _region()
	var first := _marker(BankMarkerScript, Vector3(2.0, 0.0, 6.0))
	first.rotation.y = PI / 2.0
	var rock := StaticBody3D.new()
	first.add_child(rock)
	var group := Node3D.new()
	group.position = Vector3(0.0, 0.0, 10.0)
	group.add_child(first)
	root.add_child(group)
	var second := _marker(BankMarkerScript, Vector3(-3.0, 1.0, 0.0))
	root.add_child(second)
	var data := RegionExport.build(root, "r", "h").data
	var banks: Array = data["banks"]
	assert_eq(banks.size(), 2)
	_eq(banks[0] as Dictionary, "pos", [2.0, 0.0, 16.0])
	assert_almost_eq(_at(banks[0] as Dictionary, "yaw") as float, PI / 2.0, 0.0001)
	_eq(banks[1] as Dictionary, "pos", [-3.0, 1.0, 0.0])
	# The client numbers them the same way, and finds the bank from a click on its visual.
	var all := BankMarker.all_in(root)
	assert_eq(all.size(), 2)
	assert_eq(all[0], first)
	assert_eq(BankMarker.owning(rock, root), first)
	assert_null(BankMarker.owning(root.get_node("Nav"), root))


func test_stations_are_exported_in_tree_order_and_found_from_their_click_shape() -> void:
	var root := _region()
	var first := (load("res://regions/markers/camp_fire.tscn") as PackedScene).instantiate() as CampFire
	first.position = Vector3(1.0, 0.5, 2.0)
	root.add_child(first)
	var stone := (load("res://regions/markers/knapping_stone.tscn") as PackedScene).instantiate() as StationMarker
	stone.position = Vector3(5.0, 0.0, -1.0)
	root.add_child(stone)
	var second := (load("res://regions/markers/camp_fire.tscn") as PackedScene).instantiate() as CampFire
	second.position = Vector3(-4.0, 0.0, 3.0)
	root.add_child(second)
	var data := RegionExport.build(root, "r", "h").data
	var stations: Array = data["stations"]
	assert_eq(stations.size(), 3)
	_eq(stations[0] as Dictionary, "station", "camp_fire")
	_eq(stations[0] as Dictionary, "pos", [1.0, 0.5, 2.0])
	_eq(stations[1] as Dictionary, "station", "knapping_stone")
	_eq(stations[1] as Dictionary, "pos", [5.0, 0.0, -1.0])
	_eq(stations[2] as Dictionary, "station", "camp_fire")
	# The client numbers each kind the same way the server does, and finds the station from a click
	# on its shape.
	assert_eq(StationMarker.all_in(root, "camp_fire"), [first, second] as Array[StationMarker])
	assert_eq(StationMarker.all_in(root, "knapping_stone"), [stone] as Array[StationMarker])
	assert_eq(second.index_in(root), 1)
	assert_eq(stone.index_in(root), 0)
	for station: StationMarker in [first, stone]:
		var click := station.get_node("Click") as StaticBody3D
		assert_eq(click.collision_layer, 1 << (ResourceNodeView.CLICK_LAYER - 1), "stations are clicked on the node layer, not walked on")
		assert_eq(StationMarker.owning(click.get_node("Shape"), root), station)
	assert_null(StationMarker.owning(root.get_node("Nav"), root))


func test_a_station_needs_a_station_id() -> void:
	var root := _region()
	var bare := StationMarker.new()
	root.add_child(bare)
	var errors := RegionExport.build(root, "r", "h").errors
	assert_eq(errors.size(), 1, str(errors))
	assert_string_contains(errors[0], "station has no station_id")


func test_a_region_needs_a_player_spawn_and_a_respawn_point() -> void:
	var root := _region()
	for n in root.find_children("*", "Marker3D", true, false):
		if n is SpawnPoint or n is RespawnPoint:
			n.get_parent().remove_child(n)
			n.free()
	var errors := RegionExport.build(root, "r", "h").errors
	assert_eq(errors.size(), 2, str(errors))


func test_a_navmesh_baked_for_another_agent_is_refused() -> void:
	var root := _region()
	var nav := root.get_node("Nav") as NavigationRegion3D
	nav.navigation_mesh.agent_radius = 0.5
	var errors := RegionExport.build(root, "r", "h").errors
	assert_eq(errors.size(), 1)
	assert_string_contains(errors[0], "agent_radius")


func test_an_unbaked_navmesh_is_refused() -> void:
	var root := _region()
	var nav := root.get_node("Nav") as NavigationRegion3D
	nav.navigation_mesh.clear_polygons()
	var errors := RegionExport.build(root, "r", "h").errors
	assert_eq(errors.size(), 1)
	assert_string_contains(errors[0], "empty")


func test_markers_missing_ids_are_refused() -> void:
	var root := _region()
	(root.find_child("Creature", true, false) as SpawnPoint).creature_id = ""
	(root.find_child("Tree", true, false) as ResourceNode).node_id = ""
	(root.find_child("Exit", true, false) as RegionExit).target_entry = ""
	(root.find_child("Elder", true, false) as NpcMarker).npc_id = ""
	var errors := RegionExport.build(root, "r", "h").errors
	assert_eq(errors.size(), 4, str(errors))


func test_duplicate_entry_ids_are_refused() -> void:
	var root := _region()
	var copy := _marker(EntryPointScript, Vector3.ZERO)
	copy.set("entry_id", "from_cave")
	root.add_child(copy)
	var errors := RegionExport.build(root, "r", "h").errors
	assert_eq(errors.size(), 1)
	assert_string_contains(errors[0], "duplicate")


func test_yaw_is_zero_facing_minus_z_and_counter_clockwise() -> void:
	assert_almost_eq(RegionExport.yaw_of(Basis.IDENTITY), 0.0, 0.0001)
	assert_almost_eq(RegionExport.yaw_of(Basis(Vector3.UP, 0.7)), 0.7, 0.0001)
	assert_almost_eq(RegionExport.yaw_of(Basis(Vector3.UP, -2.0)), -2.0, 0.0001)


## A small region: a one-triangle navmesh plus one of each marker type, some under moved parents.
func _region() -> Node3D:
	var root := Node3D.new()
	root.name = "Region"
	root.position = Vector3(100.0, 100.0, 100.0) # the root's own transform is ignored
	add_child_autofree(root)

	var nav := NavigationRegion3D.new()
	nav.name = "Nav"
	nav.position = Vector3(10.0, 0.0, 0.0)
	var mesh := NavigationMesh.new()
	mesh.agent_radius = RegionExport.AGENT_RADIUS_M
	mesh.agent_height = RegionExport.AGENT_HEIGHT_M
	mesh.agent_max_climb = RegionExport.AGENT_MAX_CLIMB_M
	mesh.agent_max_slope = RegionExport.AGENT_MAX_SLOPE_DEG
	mesh.vertices = PackedVector3Array([Vector3(0, 0, 0), Vector3(4, 0, 0), Vector3(0, 0, 4)])
	mesh.add_polygon(PackedInt32Array([0, 1, 2]))
	nav.navigation_mesh = mesh
	root.add_child(nav)

	var group := Node3D.new()
	group.name = "Markers"
	group.position = Vector3(1.0, 0.0, 0.0)
	root.add_child(group)
	group.add_child(_marker(SpawnPointScript, Vector3(0.0, 2.0, 3.0)))
	group.add_child(_marker(RespawnPointScript, Vector3(4.0, 0.0, 5.0)))

	var creature := _marker(SpawnPointScript, Vector3.ZERO)
	creature.name = "Creature"
	creature.set("kind", SpawnPoint.Kind.CREATURE)
	creature.set("creature_id", "small_raptor")
	creature.set("count", 3)
	creature.set("wander_radius_m", 8.0)
	creature.set("respawn_s", 45.0)
	root.add_child(creature)

	var tree := _marker(ResourceNodeScript, Vector3.ZERO)
	tree.name = "Tree"
	tree.set("node_id", "oak_tree")
	root.add_child(tree)

	var elder := _marker(NpcMarkerScript, Vector3(2.0, 0.0, -2.0))
	elder.name = "Elder"
	elder.rotation.y = -PI / 2.0
	elder.set("npc_id", "elder")
	group.add_child(elder)

	var entry := _marker(EntryPointScript, Vector3(0.0, 0.0, -10.0))
	entry.rotation.y = PI / 2.0
	entry.set("entry_id", "from_cave")
	root.add_child(entry)

	var exit := Area3D.new()
	exit.name = "Exit"
	exit.set_script(RegionExitScript)
	exit.position = Vector3(0.0, 1.0, -20.0)
	exit.set("target_region", "cave")
	exit.set("target_entry", "from_outside")
	var box := CollisionShape3D.new()
	var shape := BoxShape3D.new()
	shape.size = Vector3(4.0, 2.0, 1.0)
	box.shape = shape
	exit.add_child(box)
	root.add_child(exit)

	var den_box := BoxShape3D.new()
	den_box.size = Vector3(6.0, 3.0, 8.0)
	var den := _quest_trigger("den", Vector3(-6.0, 0.5, 2.0), den_box)
	den.name = "Den"
	den.rotation.y = 0.5
	group.add_child(den)
	var pool_shape := CylinderShape3D.new()
	pool_shape.radius = 2.5
	pool_shape.height = 4.0
	root.add_child(_quest_trigger("pool", Vector3(3.0, 0.0, 3.0), pool_shape))
	return root


func _quest_trigger(id: String, at: Vector3, shape: Shape3D) -> Area3D:
	var area := Area3D.new()
	area.set_script(QuestTriggerScript)
	area.set("area_id", id)
	area.position = at
	var collision := CollisionShape3D.new()
	collision.shape = shape
	area.add_child(collision)
	return area


## A Dictionary value as a typed Variant (for casts).
func _at(d: Dictionary, key: String) -> Variant:
	return d[key]


## Asserts d[key] equals want, compared as the exporter writes them (which also tells 1 from 1.0).
## Comparing text keeps assert_eq clear of the project's unsafe-argument warnings.
func _eq(d: Dictionary, key: String, want: Variant) -> void:
	var have: Variant = d[key]
	assert_eq(RegionExport.to_json(have), RegionExport.to_json(want), key)


func _marker(script: Script, at: Vector3) -> Marker3D:
	var m := Marker3D.new()
	m.set_script(script)
	m.position = at
	return m
