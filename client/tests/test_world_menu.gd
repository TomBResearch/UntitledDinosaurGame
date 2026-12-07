extends GutTest
## The world's right-click menu lists every option for everything under the mouse, not just the
## topmost thing: the click ray goes on through things you can click and stops at the ground, the
## entries come in order (actions topmost first, Walk here, players' options, Examines, Cancel) with exact duplicates
## shown once, and a left click still acts on the topmost thing only.

const GAME := preload("res://screens/game/game.tscn")
## welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"
const RAPTOR := 7
const BONES := 9
const HIDE := 10
const MORE_BONES := 11


## A NetClient that records the intents a menu entry can send instead of opening a socket.
class FakeNet:
	extends NetClient
	var sent: Array[String] = []
	var moves: Array[Vector3i] = []

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK

	func send_move_to(position_cm: Vector3i) -> void:
		sent.append("move_to")
		moves.append(position_cm)

	func send_attack(entity: int) -> void:
		sent.append("attack %d" % entity)

	func send_ground_take(entity: int) -> void:
		sent.append("ground_take %d" % entity)


func _frame(messages: Array) -> PackedByteArray:
	var w := Proto.Writer.new()
	for m: Proto.Message in messages:
		assert_true(Proto.encode_into(w, m))
	return w.buf


func _game() -> Array:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var net: FakeNet = autofree(FakeNet.new())
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	return [g, net]


func _item(g: GameScreen, entity: int, item_id: String, at: Vector3) -> void:
	var m := Proto.GroundItem.new()
	m.entity = entity
	m.item_id = item_id
	m.qty = 1
	m.position = Vector3i((at * 100.0).round())
	g.ground_items().add_item(m)


func _raptor(at: Vector3) -> Proto.EntityEnter:
	var m := Proto.EntityEnter.new()
	m.entity = RAPTOR
	m.kind = Proto.EntityKind.CREATURE
	m.type_id = "small_raptor"
	m.name = "Small raptor"
	m.combat_level = 6
	m.position = Vector3i((at * 100.0).round())
	m.hp = 255
	return m


func _right_click(at: Vector2) -> InputEventMouseButton:
	var e := InputEventMouseButton.new()
	e.button_index = MOUSE_BUTTON_RIGHT
	e.pressed = true
	e.position = at
	return e


func _thing(action: String, examine: String) -> WorldMenu.Thing:
	return WorldMenu.Thing.new(action, examine, GameScreen.Picked.new())


func _labels(entries: Array[WorldMenu.Entry]) -> PackedStringArray:
	var out := PackedStringArray()
	for e: WorldMenu.Entry in entries:
		out.append(e.label)
	return out


func test_entries_come_actions_first_then_walk_then_examines() -> void:
	var things: Array[WorldMenu.Thing] = [
		_thing("Attack Small raptor (level 6)", "Examine Small raptor"),
		_thing("Take Bones", "Examine Bones"),
		_thing("Take Protoceratops hide", "Examine Protoceratops hide"),
	]
	var walk := GameScreen.Picked.new()
	var entries := WorldMenu.arrange(things, walk)
	assert_eq(_labels(entries), PackedStringArray([
		"Attack Small raptor (level 6)", "Take Bones", "Take Protoceratops hide", "Walk here",
		"Examine Small raptor", "Examine Bones", "Examine Protoceratops hide", "Cancel",
	]))
	assert_eq(entries[0].kind, WorldMenu.Kind.ACTION)
	assert_eq(entries[0].target, things[0].target, "the first entry is the topmost thing's")
	assert_eq(entries[3].kind, WorldMenu.Kind.WALK)
	assert_eq(entries[3].target, walk)
	assert_eq(entries[4].kind, WorldMenu.Kind.EXAMINE)
	assert_eq(entries[7].kind, WorldMenu.Kind.CANCEL)


func test_exact_duplicates_are_shown_once_and_empty_words_not_at_all() -> void:
	var top := _thing("Take Bones", "Examine Bones")
	var things: Array[WorldMenu.Thing] = [top, _thing("Take Bones", "Examine Bones"), _thing("Use Stash Cave", "")]
	var entries := WorldMenu.arrange(things, null)
	assert_eq(_labels(entries), PackedStringArray(["Take Bones", "Use Stash Cave", "Examine Bones", "Cancel"]),
		"two piles of bones are one entry, a Stash Cave has no Examine, and no walk point means no Walk here")
	assert_eq(entries[0].target, top.target, "the topmost of the duplicates")
	assert_eq(_labels(WorldMenu.arrange([] as Array[WorldMenu.Thing], GameScreen.Picked.new())),
		PackedStringArray(["Walk here", "Cancel"]), "plain ground")


func test_a_heap_is_cut_to_max_things() -> void:
	var things: Array[WorldMenu.Thing] = []
	for i in WorldMenu.MAX_THINGS + 5:
		things.append(_thing("Take Thing %d" % i, "Examine Thing %d" % i))
	var entries := WorldMenu.arrange(things, GameScreen.Picked.new())
	assert_eq(entries.size(), WorldMenu.MAX_THINGS * 2 + 2)
	assert_eq(entries[WorldMenu.MAX_THINGS - 1].label, "Take Thing %d" % (WorldMenu.MAX_THINGS - 1))
	assert_eq(entries[WorldMenu.MAX_THINGS].label, "Walk here")


func test_the_ray_goes_through_clickable_things_and_stops_at_the_ground() -> void:
	var body := StaticBody3D.new()
	autofree(body)
	assert_false(GameScreen.see_through(body), "the ground and props (layer 1) stop the ray")
	body.collision_layer = 1 << (ResourceNodeView.CLICK_LAYER - 1)
	assert_true(GameScreen.see_through(body), "click shapes (creatures, NPCs, nodes, stations) don't")
	var item: GroundItemView = autofree(GroundItemView.new())
	var m := Proto.GroundItem.new()
	m.item_id = "bones"
	item.setup(m, ItemCatalog.shared())
	assert_true(GameScreen.see_through(item), "nor do items on the ground, though they're on layer 1")
	assert_false(GameScreen.see_through(null))


func test_bones_and_a_hide_under_a_raptor_are_all_in_the_menu() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	await wait_physics_frames(3)
	var centre := g.get_viewport().get_visible_rect().size / 2.0
	var ground := g.pick(centre)
	assert_not_null(ground, "the ground is under the middle of the screen")
	if ground == null:
		return
	# A protoceratops' drop (bones and a hide in one spot, one box drawn over the other), and a
	# raptor standing on it.
	_item(g, BONES, "bones", ground.point)
	_item(g, HIDE, "protoceratops_hide", ground.point)
	_item(g, MORE_BONES, "bones", ground.point)
	net.handle_frame(_frame([_raptor(ground.point)]), NetClient.now_ms())
	await wait_physics_frames(3)

	var picks := g.pick_all(centre)
	var found: Array[String] = []
	for p: GameScreen.Picked in picks:
		if p.creature != 0:
			found.append("raptor")
		elif p.player != 0:
			found.append("player")
		elif p.ground_item != null:
			found.append(p.ground_item.item_id)
		else:
			found.append("ground")
	found.sort()
	# Ugg (from the welcome frame) stands at the spawn too: players are on the click layer, and a
	# player who isn't staff gets only "Report Ugg" for him.
	assert_eq(found, ["bones", "bones", "ground", "player", "protoceratops_hide", "raptor"] as Array[String],
		"every thing the ray passes through, then the ground it stops at")
	assert_eq(picks[picks.size() - 1].ground_item, null, "the ground is last")
	assert_eq(picks[picks.size() - 1].creature, 0)

	# The menu: the topmost thing's action first (what a left click does), the others', Walk here,
	# Report Ugg, the Examines, Cancel; the two piles of bones are one entry.
	g._unhandled_input(_right_click(centre))
	assert_true(g.world_menu.visible)
	var labels := g.world_menu.labels()
	assert_eq(labels.size(), 9, str(labels))
	assert_eq(labels[0], g.left_click_label(g.pick(centre)))
	var actions := Array(labels.slice(0, 3))
	actions.sort()
	assert_eq(actions, ["Attack Small raptor (level 6)", "Take Bones", "Take Protoceratops hide"])
	assert_eq(labels[3], "Walk here")
	assert_eq(labels[4], "Report Ugg")
	var examines := Array(labels.slice(5, 8))
	examines.sort()
	assert_eq(examines, ["Examine Bones", "Examine Protoceratops hide", "Examine Small raptor"])
	assert_eq(labels[8], "Cancel")

	# Picking Take Protoceratops hide takes the hide, whatever is drawn on top of it.
	g.world_menu.id_pressed.emit(labels.find("Take Protoceratops hide"))
	assert_eq(net.sent, ["ground_take %d" % HIDE] as Array[String])
	g.world_menu.hide()
	await get_tree().process_frame

	# A left click still acts on the topmost thing only.
	var top := g.pick(centre)
	g.left_click(top)
	var expected := "attack %d" % RAPTOR if top.creature != 0 else "ground_take %d" % top.ground_item.entity_id
	assert_eq(net.sent[1], expected)


func test_walk_here_and_examine_from_the_menu() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	await wait_physics_frames(3)
	var centre := g.get_viewport().get_visible_rect().size / 2.0
	g._unhandled_input(_right_click(centre))
	assert_eq(g.world_menu.labels(), PackedStringArray(["Walk here", "Report Ugg", "Cancel"]), "plain ground, and Ugg")
	g.world_menu.id_pressed.emit(2)
	assert_eq(net.sent.size(), 0, "Cancel sends nothing")
	g.world_menu.hide()
	await get_tree().process_frame
	g._unhandled_input(_right_click(centre))
	g.world_menu.id_pressed.emit(0)
	assert_eq(net.sent, ["move_to"] as Array[String], "Walk here walks")
	g.world_menu.hide()

	var ground := g.pick(centre)
	_item(g, BONES, "bones", ground.point)
	var p := GameScreen.Picked.new()
	p.ground_item = g.ground_items().view(BONES)
	p.point = ground.point
	g.open_world_menu([p, ground] as Array[GameScreen.Picked], centre)
	assert_eq(g.world_menu.labels(), PackedStringArray(["Take Bones", "Walk here", "Examine Bones", "Cancel"]))
	g.world_menu.id_pressed.emit(2)
	assert_string_contains((g.get_node("Hud/ChatBox") as ChatBox).shown_text(), ItemCatalog.shared().examine_of("bones"))
	assert_eq(net.sent.size(), 1, "examine doesn't ask the server")
	g.world_menu.hide()


func test_a_right_click_after_use_only_cancels_it() -> void:
	var g: GameScreen = _game()[0]
	await wait_physics_frames(3)
	g.begin_use(3, "bones")
	g._unhandled_input(_right_click(g.get_viewport().get_visible_rect().size / 2.0))
	assert_eq(g.use_item, "")
	assert_false(g.world_menu.visible, "no menu")


func test_walk_here_goes_where_the_mouse_was_at_the_right_click() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	await wait_physics_frames(3)
	var centre := g.get_viewport().get_visible_rect().size / 2.0
	var at_click := g.pick(centre)
	assert_not_null(at_click)
	if at_click == null:
		return
	# The same move a left click there sends.
	g.left_click(at_click)
	assert_eq(net.moves.size(), 1)
	g._unhandled_input(_right_click(centre))
	assert_eq(g.world_menu.labels(), PackedStringArray(["Walk here", "Report Ugg", "Cancel"]))
	# The view turns (and the mouse moves) before Walk here is picked.
	var rig: OrbitCamera = g.get_node("CameraRig")
	rig.orbit(Vector2(300.0, 0.0))
	# The rig places the camera in _process: wait for process frames, as a slow machine can run
	# several physics steps in one frame.
	await wait_process_frames(3)
	var motion := InputEventMouseMotion.new()
	motion.position = centre + Vector2(120.0, 80.0)
	g._input(motion)
	var now := g.pick(centre)
	assert_true(now != null and not now.point.is_equal_approx(at_click.point), "the middle of the screen is somewhere else now")
	g.world_menu.id_pressed.emit(0)
	assert_eq(net.moves.size(), 2)
	if net.moves.size() == 2:
		assert_eq(net.moves[1], net.moves[0], "the point under the mouse at the right click, as a left click there")
	g.world_menu.hide()


func test_nothing_under_the_mouse_still_opens_walk_here_and_cancel() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	await get_tree().process_frame
	# The ray hit nothing at all (the sky): the menu still opens.
	g.open_world_menu([] as Array[GameScreen.Picked], Vector2(50, 50))
	assert_true(g.world_menu.visible)
	assert_eq(g.world_menu.labels(), PackedStringArray(["Walk here", "Cancel"]))
	g.world_menu.id_pressed.emit(0)
	assert_eq(net.sent.size(), 0, "Walk here does what a left click there would: nothing")
	g.world_menu.hide()
	await get_tree().process_frame
	g.open_world_menu([] as Array[GameScreen.Picked], Vector2(50, 50))
	g.world_menu.id_pressed.emit(1)
	assert_eq(net.sent.size(), 0, "Cancel does nothing")
	g.world_menu.hide()


func test_every_right_click_menu_ends_with_cancel() -> void:
	var g: GameScreen = _game()[0]
	var ground := GameScreen.Picked.new()
	var empty: Array[WorldMenu.Entry] = g.world_menu_entries([] as Array[GameScreen.Picked])
	var plain: Array[WorldMenu.Entry] = g.world_menu_entries([ground] as Array[GameScreen.Picked])
	assert_eq(empty[empty.size() - 1].label, "Cancel")
	assert_eq(plain[plain.size() - 1].label, "Cancel")
	var inv: InventoryPanel = g.get_node("Hud/Items/InventoryPanel")
	var worn: EquipmentPanel = g.get_node("Hud/Items/EquipmentPanel")
	var bank: BankPanel = g.get_node("Hud/BankPanel")
	for labels: PackedStringArray in [inv.menu_labels(0, "bones"), worn.menu_labels(0, "bone_club"), bank.menu_labels(0, "bones")]:
		assert_eq(labels[labels.size() - 1], "Cancel", str(labels))


func test_a_right_click_on_the_sky_opens_the_menu_too() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	var rig: OrbitCamera = g.get_node("CameraRig")
	rig.pitch = deg_to_rad(OrbitCamera.MIN_PITCH_DEG)
	await wait_physics_frames(3)
	var top := Vector2(g.get_viewport().get_visible_rect().size.x / 2.0, 1.0)
	assert_null(g.pick(top), "at the lowest pitch the top of the screen is sky")
	g._unhandled_input(_right_click(top))
	assert_true(g.world_menu.visible)
	assert_eq(g.world_menu.labels(), PackedStringArray(["Walk here", "Cancel"]))
	g.world_menu.id_pressed.emit(0)
	assert_eq(net.sent.size(), 0, "as a left click on the sky: nothing")
	g.world_menu.hide()
	await get_tree().process_frame
	var left := InputEventMouseButton.new()
	left.button_index = MOUSE_BUTTON_LEFT
	left.pressed = true
	left.position = top
	g._unhandled_input(left)
	assert_eq(net.sent.size(), 0, "a left click there sends nothing either")
