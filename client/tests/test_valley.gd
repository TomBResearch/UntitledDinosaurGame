extends GutTest
## The starting valley's art (M7): a model and a used-up look for every resource node in data/, the
## station and landmark models, the per-model budgets (docs/design/art.md#budgets), the ground's
## palette squares, and the dressed test region (client/regions/test_greybox/region.tscn): the
## models in place of the greybox shapes, the scatter, and nothing cosmetic that could collide.

const REGION := "res://regions/test_greybox/region.tscn"
const PALETTE_JSON := "res://../assets-src/models/palette.json"
const PALETTE := "res://assets/models/palette.tres"
const STATIONS: Dictionary[String, String] = {
	"camp_fire": "res://regions/markers/camp_fire.tscn",
	"knapping_stone": "res://regions/markers/knapping_stone.tscn",
	"brewing_pot": "res://regions/markers/brewing_pot.tscn",
	"workbench": "res://regions/markers/workbench.tscn",
}
## Most triangles any one mesh of each model may have (docs/design/art.md#budgets).
const BUDGETS: Dictionary[String, int] = {
	"trees": 1200, "rocks": 800, "gathering_spots": 800, "stations": 800, "scenery": 800, "landmarks": 1500,
}
## Every copy in the region's scatter together, over the whole map (instanced, so it's triangles,
## not draws; ground cover only draws near the camera, so a frame shows a fraction of it).
const MAX_SCATTERED_TRIANGLES := 180000
## The scatter's MultiMeshes over the whole map: each is a draw (and more for shadows) only while
## it's on screen and in range. Ground cover is in 32 m cells, so most are small and out of range.
const MAX_SCATTER_INSTANCES := 280


static func _triangles(mesh: Mesh) -> int:
	var n := 0
	for s in mesh.get_surface_count():
		var arrays := mesh.surface_get_arrays(s)
		var index: Variant = arrays[Mesh.ARRAY_INDEX]
		if index is PackedInt32Array and (index as PackedInt32Array).size() > 0:
			n += (index as PackedInt32Array).size() / 3
		else:
			n += (arrays[Mesh.ARRAY_VERTEX] as PackedVector3Array).size() / 3
	return n


func _region() -> Node3D:
	var region: Node3D = (load(REGION) as PackedScene).instantiate()
	add_child_autofree(region)
	return region


func test_every_resource_node_has_a_model_and_a_used_up_look() -> void:
	var ids := NodeCatalog.shared().ids()
	assert_gt(ids.size(), 15)
	for id in ids:
		var full := ResourceNodeView.model_mesh(id, false)
		var used := ResourceNodeView.model_mesh(id, true)
		assert_not_null(full, "%s has a model" % id)
		assert_not_null(used, "%s has a used-up model" % id)
		assert_ne(full, used, "%s looks different used up" % id)


func test_a_node_view_shows_its_model_and_swaps_it_when_used_up() -> void:
	var e := Proto.EntityEnter.new()
	e.entity = 9
	e.kind = Proto.EntityKind.RESOURCE_NODE
	e.type_id = "granite_rock"
	var v: ResourceNodeView = ResourceNodeView.new()
	v.setup(e, NodeCatalog.shared())
	add_child_autofree(v)
	assert_true(v.has_model())
	var body := v.get_node("Body") as MeshInstance3D
	assert_eq(body.mesh, ResourceNodeView.model_mesh("granite_rock", false))
	v.set_depleted(true)
	assert_eq(body.mesh, ResourceNodeView.model_mesh("granite_rock", true))
	v.set_depleted(false)
	assert_eq(body.mesh, ResourceNodeView.model_mesh("granite_rock", false))


func test_every_model_keeps_to_its_budget_and_the_palette() -> void:
	var palette := load(PALETTE)
	for model: String in BUDGETS:
		var meshes := ModelLibrary.meshes(model)
		assert_gt(meshes.size(), 0, "%s.glb has meshes" % model)
		for mesh_name: String in meshes:
			var mesh: Mesh = meshes[mesh_name]
			var tris := _triangles(mesh)
			assert_between(tris, 1, BUDGETS[model], "%s/%s: %d triangles" % [model, mesh_name, tris])
			assert_eq(mesh.get_surface_count(), 1, "%s/%s is one draw" % [model, mesh_name])
			assert_eq(mesh.surface_get_material(0), palette, "%s/%s is on the palette" % [model, mesh_name])


func test_the_grounds_squares_match_the_palette_file() -> void:
	var parsed: Variant = JSON.parse_string(FileAccess.get_file_as_string(ProjectSettings.globalize_path(PALETTE_JSON)))
	assert_true(parsed is Dictionary)
	if not parsed is Dictionary:
		return
	var at: Dictionary[String, Vector2i] = {}
	for c: Dictionary in (parsed as Dictionary)["colours"]:
		var xy: Array = c["at"]
		var x: float = xy[0]
		var y: float = xy[1]
		at[JsonRead.text(c, "id")] = Vector2i(int(x), int(y))
	assert_eq(JsonRead.number(parsed as Dictionary, "cells"), float(HeightmapTerrain.PALETTE_CELLS))
	for id: String in HeightmapTerrain.CELLS:
		assert_true(at.has(id), "%s is in the palette" % id)
		var want: Vector2i = at.get(id, Vector2i(-1, -1))
		var have: Vector2i = HeightmapTerrain.CELLS[id]
		assert_eq(have, want, "%s is where the palette has it" % id)


func test_each_station_shows_its_model() -> void:
	for id: String in STATIONS:
		var station: Node3D = (load(STATIONS[id]) as PackedScene).instantiate()
		add_child_autofree(station)
		var model := station.get_node("Model") as PropModel
		assert_eq(model.view().mesh, ModelLibrary.mesh("stations", id), "%s shows its model" % id)
		assert_not_null(station.get_node_or_null("Click"), "%s can be clicked" % id)


func test_the_region_draws_the_valley_ground_with_paths_and_water() -> void:
	var region := _region()
	var terrain := region.get_node("NavigationRegion3D/Terrain/Visual") as HeightmapTerrain
	assert_eq(terrain.view().material_override, load(PALETTE), "the ground is on the palette")
	assert_gt(terrain.paths.size(), 5, "paths")
	assert_gt(terrain.view().mesh.get_aabb().size.x, 190.0)
	assert_null(region.get_node_or_null("Water"), "the water is part of the ground's mesh")
	# The drawn ground is where feet are: on the collision heightmap's own triangles.
	var hm := terrain.heightmap
	for p: Vector2i in [Vector2i(0, 0), Vector2i(10, 37), Vector2i(60, 80), Vector2i(99, 99)]:
		var x := (p.x - 50) * terrain.spacing_m
		var z := (p.y - 50) * terrain.spacing_m
		assert_almost_eq(terrain.height_at(x, z), hm.map_data[p.y * hm.map_width + p.x], 0.001)


func test_the_regions_props_have_models_and_no_colliders() -> void:
	var region := _region()
	var props := region.find_children("*", "PropModel", true, false)
	assert_gt(props.size(), 15)
	for p: Node in props:
		assert_not_null((p as PropModel).view().mesh, "%s has a mesh" % p.name)
	for piece: String in ["WallWest", "WallEast", "Roof"]:
		var body := region.get_node("NavigationRegion3D/Cave/" + piece)
		assert_true(body.is_in_group(&"camera_cutaway"), "%s is still cut away by the camera" % piece)
		assert_not_null((body.get_node("Model") as PropModel).view().mesh, "%s is drawn as rock" % piece)
	assert_not_null((region.get_node("NavigationRegion3D/StashCave/Model") as PropModel).view().mesh)
	assert_eq(region.get_node("Valley").find_children("*", "CollisionObject3D", true, false).size(), 0,
		"nothing cosmetic collides")
	for rock: Node in region.get_node("NavigationRegion3D/Rocks").get_children():
		assert_eq(rock.find_children("*", "MeshInstance3D", true, false).size(), 0,
			"%s is drawn by the scatter, not its own mesh" % rock.name)


func test_the_scatter_is_instanced_and_within_budget() -> void:
	var region := _region()
	var scatter := region.get_node("Valley/Scatter") as Scatter
	var instances := scatter.instances()
	assert_between(instances.size(), 10, MAX_SCATTER_INSTANCES, "%d MultiMeshes" % instances.size())
	var tris := 0
	var copies := 0
	for mmi in instances:
		assert_not_null(mmi.multimesh.mesh)
		copies += mmi.multimesh.instance_count
		tris += mmi.multimesh.instance_count * _triangles(mmi.multimesh.mesh)
	var placed := 0
	for layer in scatter.layers:
		assert_not_null(ModelLibrary.mesh(layer.model, layer.mesh_name), "%s/%s exists" % [layer.model, layer.mesh_name])
		placed += layer.points.size()
	assert_eq(copies, placed, "every place is drawn once")
	assert_lte(tris, MAX_SCATTERED_TRIANGLES, "%d scattered triangles" % tris)
	gut.p("scatter: %d copies, %d triangles, %d MultiMeshes" % [copies, tris, instances.size()])
