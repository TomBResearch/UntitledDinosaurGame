extends GutTest
## The right-click menus close when the mouse moves off them (not on a touch screen), closing one
## picks nothing, and the left click that closes one by clicking elsewhere does nothing else.

const GAME := preload("res://screens/game/game.tscn")
## welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"


## A NetClient that records walks instead of opening a socket.
class FakeNet:
	extends NetClient
	var moves: Array[Vector3i] = []

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK

	func send_move_to(position_cm: Vector3i) -> void:
		moves.append(position_cm)


func _menu() -> ContextMenu:
	var m: ContextMenu = ContextMenu.new()
	add_child_autofree(m)
	m.add_item("Chop Fern tree", 0)
	m.add_item("Examine Fern tree", 1)
	m.add_item("Cancel", 2)
	m.reset_size()
	m.popup(Rect2i(Vector2i(100, 100), Vector2i.ZERO))
	return m


func _motion(at: Vector2, device: int = 0) -> InputEventMouseMotion:
	var e := InputEventMouseMotion.new()
	e.device = device
	e.position = at
	e.global_position = at
	return e


func _left_press() -> InputEventMouseButton:
	var e := InputEventMouseButton.new()
	e.button_index = MOUSE_BUTTON_LEFT
	e.pressed = true
	e.position = Vector2(5, 5)
	return e


func test_the_menu_stays_while_the_mouse_is_on_or_near_it() -> void:
	var m := _menu()
	var size := Vector2(m.size)
	assert_true(m.visible)
	assert_false(m.pointer_moved(Vector2(0, 0)), "where it opened (the corner under the mouse)")
	assert_false(m.pointer_moved(size / 2.0), "over an option")
	var near := ContextMenu.LEAVE_MARGIN - 1.0
	assert_false(m.pointer_moved(Vector2(-near, -near)), "a slip off the top left")
	assert_false(m.pointer_moved(size + Vector2(near, near)), "an overshoot past the bottom right")
	assert_true(m.visible)


func test_moving_off_the_menu_closes_it_and_picks_nothing() -> void:
	var m := _menu()
	watch_signals(m)
	assert_true(m.pointer_moved(Vector2(m.size.x + ContextMenu.LEAVE_MARGIN + 1.0, 5.0)))
	assert_false(m.visible)
	assert_signal_not_emitted(m, "id_pressed")
	assert_signal_not_emitted(m, "index_pressed")


func test_the_mouse_moving_off_it_in_the_game_closes_it() -> void:
	# Through Godot's own input routing (pushed in the viewport's coordinates, not the stretched
	# window's): an open popup gets every motion, in its own coordinates.
	var m := _menu()
	get_viewport().push_input(_motion(Vector2(m.position) + Vector2(m.size.x / 2.0, 4.0)), true)
	assert_true(m.visible, "moving over it")
	get_viewport().push_input(_motion(Vector2(m.position) + Vector2(m.size.x + 60.0, 4.0)), true)
	assert_false(m.visible, "moving well off it")


func test_touches_never_close_it() -> void:
	# A touch screen has no hover: Godot's mouse events made from touches don't count.
	var m := _menu()
	var far := Vector2(m.size.x + 200.0, 300.0)
	assert_false(m.pointer_moved(far, InputEvent.DEVICE_ID_EMULATION))
	get_viewport().push_input(_motion(Vector2(m.position) + far, InputEvent.DEVICE_ID_EMULATION), true)
	assert_true(m.visible)


func test_a_menu_counts_as_open_for_the_frame_it_closes_in() -> void:
	var m := _menu()
	assert_true(ContextMenu.any_open(get_tree()))
	m.hide()
	assert_true(ContextMenu.any_open(get_tree()), "closed this frame, as by a click outside")
	await get_tree().process_frame
	assert_false(ContextMenu.any_open(get_tree()))


func test_every_right_click_menu_closes_on_leaving() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	assert_true(g.get_node("Hud/WorldMenu") is ContextMenu, "the world's right-click menu")
	for path: String in ["Hud/Items/InventoryPanel", "Hud/Items/EquipmentPanel", "Hud/BankPanel"]:
		assert_true(g.get_node(path).get("_menu") is ContextMenu, path)


func test_the_click_that_closes_a_menu_does_nothing_else() -> void:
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
	var fire := GameScreen.Picked.new()
	fire.station_kind = Proto.StationKind.CAMP_FIRE
	fire.station = 0
	g.open_world_menu([fire] as Array[GameScreen.Picked], Vector2(50, 50))
	var menu: ContextMenu = g.get_node("Hud/WorldMenu")
	assert_true(menu.visible)
	g._unhandled_input(_left_press())
	assert_eq(g.use_item, "raw_lungfish", "the click only closed the menu")
	assert_eq(net.moves.size(), 0, "no walk")
	menu.hide()
	await get_tree().process_frame
	g._unhandled_input(_left_press())
	assert_eq(g.use_item, "", "with no menu open, a click reaches the world")
