extends GutTest
## Orbit camera input: middle-drag orbits (right-drag doesn't), and the arrow keys orbit smoothly.

const FRAME := 1.0 / 60.0


func _make_camera() -> OrbitCamera:
	var rig := OrbitCamera.new()
	var cam := Camera3D.new()
	cam.name = "Camera3D"
	rig.add_child(cam)
	add_child_autofree(rig)
	return rig


func _press(button: MouseButton, pressed: bool) -> InputEventMouseButton:
	var e := InputEventMouseButton.new()
	e.button_index = button
	e.pressed = pressed
	return e


func _drag(dx: float, dy: float) -> InputEventMouseMotion:
	var e := InputEventMouseMotion.new()
	e.relative = Vector2(dx, dy)
	return e


func test_middle_drag_orbits() -> void:
	var rig := _make_camera()
	var yaw := rig.yaw
	rig._unhandled_input(_press(MOUSE_BUTTON_MIDDLE, true))
	rig._unhandled_input(_drag(-50.0, 0.0))
	assert_gt(rig.yaw, yaw, "dragging left turns the camera")
	rig._unhandled_input(_press(MOUSE_BUTTON_MIDDLE, false))
	var after := rig.yaw
	rig._unhandled_input(_drag(-50.0, 0.0))
	assert_eq(rig.yaw, after, "releasing the button stops orbiting")


func test_right_drag_does_not_orbit() -> void:
	var rig := _make_camera()
	var yaw := rig.yaw
	var pitch := rig.pitch
	rig._unhandled_input(_press(MOUSE_BUTTON_RIGHT, true))
	rig._unhandled_input(_drag(80.0, 40.0))
	rig._unhandled_input(_press(MOUSE_BUTTON_RIGHT, false))
	assert_eq(rig.yaw, yaw, "right click is kept for the context menu")
	assert_eq(rig.pitch, pitch)


func test_left_arrow_turns_the_same_way_as_dragging_left() -> void:
	var keys := _make_camera()
	var mouse := _make_camera()
	var start := keys.yaw
	for i in 30:
		keys.key_orbit(Vector2(-1, 0), FRAME)
	mouse.orbit(Vector2(-50, 0))
	assert_gt(keys.yaw, start)
	assert_gt(mouse.yaw, start)


func test_up_arrow_raises_the_camera_and_down_lowers_it() -> void:
	var rig := _make_camera()
	var start := rig.pitch
	for i in 10:
		rig.key_orbit(Vector2(0, -1), FRAME)
	assert_gt(rig.pitch, start, "up looks down more")
	var raised := rig.pitch
	for i in 40:
		rig.key_orbit(Vector2(0, 1), FRAME)
	assert_lt(rig.pitch, raised, "down lowers it")


func test_arrow_orbit_eases_in() -> void:
	var rig := _make_camera()
	var steps: Array[float] = []
	var last := rig.yaw
	for i in 30:
		rig.key_orbit(Vector2(1, 0), FRAME)
		steps.append(absf(rig.yaw - last))
		last = rig.yaw
	assert_lt(steps[0], steps[5], "starts slowly")
	assert_lt(steps[5], steps[29] + 1e-9, "keeps speeding up until full speed")
	var full := deg_to_rad(OrbitCamera.KEY_YAW_SPEED_DEG) * FRAME
	assert_almost_eq(steps[29], full, full * 0.02, "reaches full speed within half a second")


func test_arrow_orbit_eases_out_and_stops() -> void:
	var rig := _make_camera()
	for i in 30:
		rig.key_orbit(Vector2(1, 0), FRAME)
	var held := rig.yaw
	rig.key_orbit(Vector2.ZERO, FRAME)
	assert_lt(rig.yaw, held, "glides on briefly after release")
	for i in 120:
		rig.key_orbit(Vector2.ZERO, FRAME)
	var settled := rig.yaw
	rig.key_orbit(Vector2.ZERO, FRAME)
	assert_eq(rig.yaw, settled, "then stops completely")


func test_arrow_pitch_is_clamped() -> void:
	var rig := _make_camera()
	for i in 600:
		rig.key_orbit(Vector2(0, -1), FRAME)
	assert_almost_eq(rig.pitch, deg_to_rad(OrbitCamera.MAX_PITCH_DEG), 1e-6)
	for i in 600:
		rig.key_orbit(Vector2(0, 1), FRAME)
	assert_almost_eq(rig.pitch, deg_to_rad(OrbitCamera.MIN_PITCH_DEG), 1e-6)


func test_diagonal_keys_are_not_faster() -> void:
	var rig := _make_camera()
	for i in 60:
		rig.key_orbit(Vector2(1, 1), FRAME)
	var before := rig.yaw
	rig.key_orbit(Vector2(1, 1), FRAME)
	var step := absf(rig.yaw - before)
	assert_lt(step, deg_to_rad(OrbitCamera.KEY_YAW_SPEED_DEG) * FRAME, "held diagonally, each axis is a bit slower")


## A box of cave rock in the cutaway group.
func _rock(at: Vector3, size: Vector3) -> StaticBody3D:
	var rock := StaticBody3D.new()
	rock.position = at
	var shape := CollisionShape3D.new()
	var box := BoxShape3D.new()
	box.size = size
	shape.shape = box
	rock.add_child(shape)
	rock.add_to_group(OrbitCamera.CUTAWAY_GROUP)
	add_child_autofree(rock)
	return rock


## A 20 x 2 x 20 m roof whose underside is 4 m up, over the origin.
func _roof() -> StaticBody3D:
	return _rock(Vector3(0, 5, 0), Vector3(20, 2, 20))


## The wall along the roof's +X side, 4 m thick and 6 m tall.
func _wall() -> StaticBody3D:
	return _rock(Vector3(12, 3, 0), Vector3(4, 6, 20))


func _target(at: Vector3) -> Node3D:
	var t := Node3D.new()
	add_child_autofree(t)
	t.global_position = at
	return t


func test_under_a_roof_means_inside_its_footprint_and_below_it() -> void:
	var roof := _roof()
	assert_true(OrbitCamera.is_under(roof, Vector3(0, 1, 0)))
	assert_true(OrbitCamera.is_under(roof, Vector3(9.5, 3.9, -9.5)), "near a corner, just below")
	assert_false(OrbitCamera.is_under(roof, Vector3(10.5, 1, 0)), "beside it")
	assert_false(OrbitCamera.is_under(roof, Vector3(0, 7, 0)), "on top of it")
	assert_false(OrbitCamera.is_under(roof, Vector3(0, 5, 0)), "inside it")


func test_a_roof_over_the_target_is_cut_away_and_comes_back() -> void:
	var roof := _roof()
	var rig := _make_camera()
	var target := _target(Vector3.ZERO)
	rig.follow(target)
	assert_false(roof.visible, "hidden while the target is under it")
	assert_eq(roof.collision_layer, 0, "off the layers: no pulling the camera in, no catching clicks")
	target.global_position = Vector3(30, 0, 0)
	rig.follow(target)
	assert_true(roof.visible, "back when the target walks out")
	assert_eq(roof.collision_layer, 1, "with its layer back")


func test_the_camera_is_not_pulled_under_a_cut_away_roof() -> void:
	var roof := _roof()
	var rig := _make_camera()
	var outside := _target(Vector3(14, 0, 0)) # beside the roof, so the camera ray meets it
	rig.yaw = -PI / 2.0 # looking from -X: back over the roof
	rig.follow(outside)
	await wait_physics_frames(2)
	rig.follow(outside)
	assert_true(roof.visible)
	var pulled := rig.camera.global_position.distance_to(outside.global_position + Vector3.UP * OrbitCamera.FOCUS_HEIGHT_M)
	assert_lt(pulled, rig.distance - 1.0, "a roof that's there pulls the camera in")
	var under := _target(Vector3.ZERO)
	rig.follow(under)
	await wait_physics_frames(2)
	rig.follow(under)
	var free := rig.camera.global_position.distance_to(under.global_position + Vector3.UP * OrbitCamera.FOCUS_HEIGHT_M)
	assert_almost_eq(free, rig.distance, 0.01, "under it, the camera sits at its full distance")


func test_crosses_is_a_segment_through_the_box() -> void:
	var roof := _roof()
	assert_true(OrbitCamera.crosses(roof, Vector3(0, 1, 0), Vector3(0, 9, 0)), "up through it")
	assert_false(OrbitCamera.crosses(roof, Vector3(0, 1, 0), Vector3(0, 3.9, 0)), "stopping short")
	assert_false(OrbitCamera.crosses(roof, Vector3(0, 1, 0), Vector3(15, 1, 0)), "out sideways under it")
	assert_true(OrbitCamera.crosses(roof, Vector3(-30, 5, 1), Vector3(30, 5, 1)), "right through")


func test_under_a_roof_a_wall_in_the_way_is_cut_away_and_one_out_of_it_stays() -> void:
	var roof := _roof()
	var wall := _wall()
	var rig := _make_camera()
	var target := _target(Vector3(8, 0, 0)) # under the roof, 2 m from the wall
	rig.yaw = PI / 2.0 # the camera off to +X: beyond the wall
	rig.follow(target)
	assert_false(wall.visible, "the wall the camera is behind is cut away")
	assert_eq(wall.collision_layer, 0)
	assert_true(roof.visible, "the line leaves under the roof's edge, so the roof stays")
	rig.yaw = -PI / 2.0 # off to -X, away from the wall
	rig.follow(target)
	assert_true(wall.visible, "a wall out of the way stays")
	assert_eq(wall.collision_layer, 1)


func test_walls_stay_when_the_target_is_not_under_the_roof() -> void:
	_roof()
	var wall := _wall()
	var rig := _make_camera()
	var outside := _target(Vector3(8, 0, 25)) # off the roof's footprint
	rig.yaw = PI / 2.0
	rig.follow(outside)
	outside.global_position = Vector3(8, 0, 0)
	assert_true(wall.visible, "nothing is cut away out in the open")


func test_a_low_camera_under_the_roof_keeps_it() -> void:
	var roof := _roof()
	var rig := _make_camera()
	rig.pitch = deg_to_rad(OrbitCamera.MIN_PITCH_DEG)
	rig.distance = 6.0 # 1.25 m higher than the focus: still under the roof
	rig.follow(_target(Vector3.ZERO))
	assert_true(roof.visible, "the roof isn't in the way, so you see it")
