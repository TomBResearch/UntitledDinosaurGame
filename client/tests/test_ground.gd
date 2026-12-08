extends GutTest
## Ground: things are drawn on the ground you see, not at the navmesh's height a little above it.

## The terrain's node sits this far up, so the tests also check frames are converted.
const LIFT := 2.0


## A 3 by 3 terrain 2 m apart (x and z from -2 to 2), flat at 1 m in its own frame except for a hole
## at (2, 2) that dips under the water (at -0.6), placed LIFT up in the world.
func _terrain() -> HeightmapTerrain:
	var hm := HeightMapShape3D.new()
	hm.map_width = 3
	hm.map_depth = 3
	var heights := PackedFloat32Array([1, 1, 1, 1, 1, 1, 1, 1, -3])
	hm.map_data = heights
	var t := HeightmapTerrain.new()
	t.heightmap = hm
	t.spacing_m = 2.0
	var holder := Node3D.new()
	holder.position = Vector3(0, LIFT, 0)
	holder.add_child(t)
	add_child_autofree(holder)
	return t


func after_each() -> void:
	Ground.set_terrain(null)


func test_with_no_terrain_points_stay_where_they_are() -> void:
	Ground.set_terrain(null)
	assert_eq(Ground.under(Vector3(1, 2.3, 4)), Vector3(1, 2.3, 4))


func test_the_terrain_registers_itself_while_in_the_tree() -> void:
	var t := _terrain()
	assert_eq(Ground.terrain(), t)
	t.get_parent().remove_child(t)
	assert_null(Ground.terrain(), "gone once it leaves")
	t.free()


func test_a_point_a_little_above_the_ground_is_drawn_on_it() -> void:
	_terrain()
	assert_almost_eq(Ground.under(Vector3(0, 1.0 + LIFT + 0.33, 0)), Vector3(0, 1.0 + LIFT, 0), Vector3.ONE * 0.001)
	assert_almost_eq(Ground.under(Vector3(0.5, 1.0 + LIFT - 0.2, -1)), Vector3(0.5, 1.0 + LIFT, -1), Vector3.ONE * 0.001)


func test_over_water_things_stand_on_the_surface() -> void:
	var t := _terrain()
	assert_lt(t.height_at(2, 2), t.water_y)
	var on := Ground.under(Vector3(2, t.water_y + LIFT + 0.4, 2))
	assert_almost_eq(on.y, t.water_y + LIFT, 0.001)


func test_a_point_far_from_the_ground_is_left_alone() -> void:
	_terrain()
	var high := Vector3(0, 1.0 + LIFT + Ground.MAX_SNAP_M + 0.5, 0)
	assert_eq(Ground.under(high), high, "standing on something else")


func test_a_ground_item_lies_on_the_ground() -> void:
	_terrain()
	var m := Proto.GroundItem.new()
	m.entity = 7
	m.item_id = "shells"
	m.qty = 1
	m.position = Vector3i(0, int((1.0 + LIFT + 0.3) * 100), 0)
	var v := GroundItemView.new()
	v.setup(m, ItemCatalog.shared())
	autofree(v)
	assert_almost_eq(v.position.y, 1.0 + LIFT, 0.001)
