extends GutTest
## Touch controls: a tap is a left click, a tap and hold a right click, a one-finger drag turns the
## camera and a pinch zooms. Inventory slots open their menu on a hold, and a tap on the chat hint
## opens the chat.

const GAME := preload("res://screens/game/game.tscn")
const CHAT_BOX := preload("res://ui/chat/chat_box.tscn")
## welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"


## A NetClient that opens no socket.
class FakeNet:
	extends NetClient

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK


static func _touch(index: int, at: Vector2, pressed: bool, canceled: bool = false) -> InputEventScreenTouch:
	var e := InputEventScreenTouch.new()
	e.index = index
	e.position = at
	e.pressed = pressed
	e.canceled = canceled
	return e


static func _drag(index: int, at: Vector2, relative: Vector2) -> InputEventScreenDrag:
	var e := InputEventScreenDrag.new()
	e.index = index
	e.position = at
	e.relative = relative
	return e


static func _press(at: Vector2, pressed: bool, device: int) -> InputEventMouseButton:
	var e := InputEventMouseButton.new()
	e.button_index = MOUSE_BUTTON_LEFT
	e.pressed = pressed
	e.device = device
	e.position = at
	e.global_position = at
	return e


func _gestures() -> TouchGestures:
	var g: TouchGestures = autofree(TouchGestures.new())
	watch_signals(g)
	return g


func test_a_tap_is_a_left_click_where_the_finger_lifts() -> void:
	var g := _gestures()
	g.handle(_touch(0, Vector2(100, 100), true))
	g.advance(0.2)
	g.handle(_drag(0, Vector2(105, 103), Vector2(5, 3)))
	assert_signal_not_emitted(g, "tapped", "nothing until the finger lifts")
	g.handle(_touch(0, Vector2(105, 103), false))
	assert_signal_emitted_with_parameters(g, "tapped", [Vector2(105, 103)])
	assert_signal_not_emitted(g, "held")
	assert_signal_not_emitted(g, "dragged", "a wobble isn't a drag")
	assert_eq(g.state, TouchGestures.State.IDLE)


func test_a_hold_is_a_right_click_and_lifting_after_it_does_nothing() -> void:
	var g := _gestures()
	g.handle(_touch(0, Vector2(200, 150), true))
	g.advance(TouchGestures.HOLD_S - 0.05)
	assert_signal_not_emitted(g, "held")
	g.advance(0.1)
	assert_signal_emitted_with_parameters(g, "held", [Vector2(200, 150)])
	g.advance(1.0)
	assert_signal_emit_count(g, "held", 1, "once")
	g.handle(_touch(0, Vector2(200, 150), false))
	assert_signal_not_emitted(g, "tapped")


func test_dragging_one_finger_turns_the_camera_and_is_not_a_tap() -> void:
	var g := _gestures()
	g.handle(_touch(0, Vector2(100, 100), true))
	g.handle(_drag(0, Vector2(120, 100), Vector2(20, 0)))
	assert_signal_emitted_with_parameters(g, "dragged", [Vector2(20, 0)])
	g.handle(_drag(0, Vector2(130, 90), Vector2(10, -10)))
	assert_signal_emitted_with_parameters(g, "dragged", [Vector2(10, -10)])
	g.advance(1.0)
	g.handle(_touch(0, Vector2(130, 90), false))
	assert_signal_not_emitted(g, "tapped")
	assert_signal_not_emitted(g, "held", "a moving finger is never a hold")


func test_two_fingers_pinch_to_zoom() -> void:
	var g := _gestures()
	g.handle(_touch(0, Vector2(100, 100), true))
	g.handle(_touch(1, Vector2(200, 100), true))
	g.handle(_drag(1, Vector2(300, 100), Vector2(100, 0)))
	# Spreading zooms in: half the camera's distance.
	assert_signal_emitted_with_parameters(g, "pinched", [0.5])
	g.handle(_drag(0, Vector2(200, 100), Vector2(100, 0)))
	assert_signal_emitted_with_parameters(g, "pinched", [2.0]) # closing zooms out
	g.advance(1.0)
	g.handle(_touch(0, Vector2(200, 100), false))
	g.handle(_drag(1, Vector2(250, 100), Vector2(-50, 0)))
	g.handle(_touch(1, Vector2(250, 100), false))
	assert_signal_not_emitted(g, "tapped")
	assert_signal_not_emitted(g, "held")
	assert_signal_not_emitted(g, "dragged", "the finger left after a pinch does nothing")
	assert_eq(g.state, TouchGestures.State.IDLE)


func test_a_cancelled_touch_or_one_that_started_on_a_panel_does_nothing() -> void:
	var g := _gestures()
	g.handle(_touch(0, Vector2(100, 100), true))
	g.handle(_touch(0, Vector2(100, 100), false, true))
	assert_false(g.handle(_touch(3, Vector2(10, 10), false)), "a lift with no landing (a panel took it)")
	assert_false(g.handle(_drag(3, Vector2(30, 10), Vector2(20, 0))))
	assert_signal_not_emitted(g, "tapped")
	assert_signal_not_emitted(g, "dragged")


func test_the_game_acts_on_gestures_not_on_the_clicks_made_up_from_touches() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var net: FakeNet = autofree(FakeNet.new())
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	await get_tree().process_frame
	# Use mode shows whether a click got through: any world click ends it.
	g.use_slot = 4
	g.use_item = "raw_lungfish"
	g._unhandled_input(_press(Vector2(400, 300), true, InputEvent.DEVICE_ID_EMULATION))
	assert_eq(g.use_item, "raw_lungfish", "Godot's made-up click from a touch is ignored")
	g.touch.handle(_touch(0, Vector2(400, 300), true))
	g.touch.handle(_touch(0, Vector2(400, 300), false))
	assert_eq(g.use_item, "", "the tap reached the world")
	# A hold opens the menu of everything there, as a right click does.
	var menu: ContextMenu = g.get_node("Hud/WorldMenu")
	assert_false(menu.visible)
	g.touch.handle(_touch(0, Vector2(640, 360), true))
	g.touch.advance(TouchGestures.HOLD_S)
	assert_true(menu.visible, "the hold opened the menu")
	g.touch.handle(_touch(0, Vector2(640, 360), false))
	menu.hide()
	# A drag turns the camera, a pinch zooms it.
	var cam: OrbitCamera = g.get_node("CameraRig")
	var yaw := cam.yaw
	g.touch.handle(_touch(0, Vector2(400, 300), true))
	g.touch.handle(_drag(0, Vector2(460, 300), Vector2(60, 0)))
	assert_ne(cam.yaw, yaw, "turned")
	var distance := cam.distance
	g.touch.handle(_touch(1, Vector2(500, 300), true))
	g.touch.handle(_drag(1, Vector2(560, 300), Vector2(60, 0)))
	assert_lt(cam.distance, distance, "zoomed in")
	g.touch.handle(_touch(0, Vector2(460, 300), false))
	g.touch.handle(_touch(1, Vector2(560, 300), false))


func test_holding_an_inventory_slot_opens_its_menu() -> void:
	var slot: ItemSlotView = autofree(ItemSlotView.new())
	slot.slot = 3
	slot.show_item("shells", 2, ItemCatalog.shared())
	watch_signals(slot)
	var touch := InputEvent.DEVICE_ID_EMULATION
	# A quick tap activates it.
	slot._gui_input(_press(Vector2(10, 10), true, touch))
	slot.advance_touch(0.1)
	slot._gui_input(_press(Vector2(10, 10), false, touch))
	assert_signal_emitted_with_parameters(slot, "activated", [3])
	assert_signal_not_emitted(slot, "menu_requested")
	# A hold asks for the menu, and lifting after it doesn't also activate it.
	slot._gui_input(_press(Vector2(12, 14), true, touch))
	slot.advance_touch(TouchGestures.HOLD_S)
	assert_signal_emitted_with_parameters(slot, "menu_requested", [3, Vector2(12, 14)])
	slot._gui_input(_press(Vector2(12, 14), false, touch))
	assert_signal_emit_count(slot, "activated", 1, "not again")
	# A mouse held down is not a hold: it activates on release, however long.
	slot._gui_input(_press(Vector2(10, 10), true, 0))
	slot.advance_touch(2.0)
	slot._gui_input(_press(Vector2(10, 10), false, 0))
	assert_signal_emit_count(slot, "activated", 2)
	assert_signal_emit_count(slot, "menu_requested", 1)


func test_tapping_the_chat_hint_opens_the_chat() -> void:
	var box: ChatBox = CHAT_BOX.instantiate()
	add_child_autofree(box)
	assert_false(box.is_open)
	var hint: Label = box.get_node("Panel/Box/Hint")
	hint.gui_input.emit(_press(Vector2(5, 5), false, InputEvent.DEVICE_ID_EMULATION))
	assert_true(box.is_open)


func test_a_menu_opened_by_a_held_finger_is_kept_clear_of_it() -> void:
	var screen := Rect2(0, 0, 1280, 720)
	var size := Vector2(170, 100)
	var clear := ContextMenu.FINGER_CLEAR
	# Away from the finger: left where it is.
	assert_eq(ContextMenu.clear_of(Rect2(Vector2(300, 300), size), Vector2(200, 200), screen), Vector2(300, 300))
	# Pushed back on screen at the right edge, so it would sit under the finger: moved below it.
	var at_edge := Rect2(Vector2(1110, 400), size)
	assert_eq(ContextMenu.clear_of(at_edge, Vector2(1200, 398), screen), Vector2(1110, 398 + clear))
	# No room below near the bottom: moved above.
	var low := Rect2(Vector2(1110, 620), size)
	assert_eq(ContextMenu.clear_of(low, Vector2(1200, 650), screen), Vector2(1110, 650 - clear - size.y))


func test_after_a_hold_the_next_drag_turns_the_camera() -> void:
	# The hold's menu gets the finger's lift, so the lift never arrives here.
	var g := _gestures()
	g.handle(_touch(101, Vector2(100, 100), true))
	g.advance(TouchGestures.HOLD_S)
	assert_signal_emitted(g, "held")
	g.handle(_touch(102, Vector2(300, 200), true))
	g.handle(_drag(102, Vector2(360, 200), Vector2(60, 0)))
	assert_signal_emitted(g, "dragged", "one finger")
	assert_signal_not_emitted(g, "pinched", "the held finger isn't still down")


func test_a_finger_whose_lift_was_lost_is_forgotten_when_a_new_touch_starts() -> void:
	var g := _gestures()
	g.handle(_touch(7, Vector2(100, 100), true))
	g.handle(_drag(7, Vector2(160, 100), Vector2(60, 0)))
	# Its lift went somewhere else. Godot knows it's up, so the next touch comes with a made-up
	# mouse press first, and that clears it.
	g._input(_press(Vector2(300, 200), true, InputEvent.DEVICE_ID_EMULATION))
	g.handle(_touch(8, Vector2(300, 200), true))
	g.handle(_drag(8, Vector2(300, 260), Vector2(0, 60)))
	assert_signal_emitted_with_parameters(g, "dragged", [Vector2(0, 60)])
	assert_signal_not_emitted(g, "pinched")
	# A real mouse press changes nothing.
	g._input(_press(Vector2(300, 200), true, 0))
	assert_eq(g.state, TouchGestures.State.DRAGGING)


func test_a_tap_that_closes_a_menu_does_nothing_else() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var net: FakeNet = autofree(FakeNet.new())
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	await get_tree().process_frame
	g.use_slot = 4
	g.use_item = "raw_lungfish"
	g.open_world_menu([] as Array[GameScreen.Picked], Vector2(50, 50))
	var menu: ContextMenu = g.get_node("Hud/WorldMenu")
	assert_true(menu.visible)
	g.touch.handle(_touch(0, Vector2(400, 300), true))
	menu.hide()
	g.touch.handle(_touch(0, Vector2(400, 300), false))
	assert_eq(g.use_item, "raw_lungfish", "the tap only closed the menu")
	await get_tree().process_frame
	g.touch.handle(_touch(1, Vector2(400, 300), true))
	g.touch.handle(_touch(1, Vector2(400, 300), false))
	assert_eq(g.use_item, "", "the next tap reaches the world")
