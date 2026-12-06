extends GutTest
## The hover label: the words for what a left click does come from the same answer as the click
## itself, it follows the mouse and stays on screen, it hides over the ground, over panels, while a
## menu or the make-X dialogue is open, and for touches, and it doesn't raycast every frame.

const GAME := preload("res://screens/game/game.tscn")
## welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"
const TREE := 5
const RAPTOR := 7
const SHELLS := 9


## A NetClient that records every intent a left click can send instead of opening a socket.
class FakeNet:
	extends NetClient
	var sent: Array[String] = []

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK

	func send_move_to(_position_cm: Vector3i) -> void:
		sent.append("move_to")

	func send_attack(entity: int) -> void:
		sent.append("attack %d" % entity)

	func send_gather(entity: int) -> void:
		sent.append("gather %d" % entity)

	func send_ground_take(entity: int) -> void:
		sent.append("ground_take %d" % entity)

	func send_bank_open(bank: int) -> void:
		sent.append("bank_open %d" % bank)

	func send_station_use(station: Proto.StationKind, index: int, slot: int = 0, item_id: String = "") -> void:
		sent.append("station_use %d %d %d %s" % [station, index, slot, item_id])

	func send_item_use_on(slot: int, item_id: String, target: int) -> void:
		sent.append("use_on %d %s %d" % [slot, item_id, target])


func _frame(messages: Array) -> PackedByteArray:
	var w := Proto.Writer.new()
	for m: Proto.Message in messages:
		assert_true(Proto.encode_into(w, m))
	return w.buf


func _enter(entity: int, kind: Proto.EntityKind, type_id: String) -> Proto.EntityEnter:
	var m := Proto.EntityEnter.new()
	m.entity = entity
	m.kind = kind
	m.type_id = type_id
	m.position = Vector3i(-600, 146, 1600)
	m.hp = 255
	if kind == Proto.EntityKind.CREATURE:
		m.name = "Small raptor"
		m.combat_level = 6
	return m


## A game screen in the world with a fern tree, a small raptor and some shells on the ground.
func _game() -> Array:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var net: FakeNet = autofree(FakeNet.new())
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	net.handle_frame(_frame([
		_enter(TREE, Proto.EntityKind.RESOURCE_NODE, "fern_tree"),
		_enter(RAPTOR, Proto.EntityKind.CREATURE, "small_raptor"),
	]), NetClient.now_ms())
	var shells := Proto.GroundItem.new()
	shells.entity = SHELLS
	shells.item_id = "shells"
	shells.qty = 3
	shells.position = Vector3i(-500, 146, 1600)
	g.ground_items().add_item(shells)
	return [g, net]


func _picked(what: String) -> GameScreen.Picked:
	var p := GameScreen.Picked.new()
	match what:
		"tree":
			p.node = TREE
		"raptor":
			p.creature = RAPTOR
		"workbench":
			p.station_kind = Proto.StationKind.WORKBENCH
			p.station = 0
		"bank":
			p.bank = 0
	return p


func _motion(at: Vector2, device: int = 0) -> InputEventMouseMotion:
	var e := InputEventMouseMotion.new()
	e.device = device
	e.position = at
	return e


func test_the_label_is_the_first_option_of_the_menu() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var shells := _picked("")
	shells.ground_item = g.ground_items().view(SHELLS)
	assert_not_null(shells.ground_item)
	assert_eq(g.left_click_label(_picked("tree")), "Chop Fern tree")
	assert_eq(g.left_click_label(_picked("raptor")), "Attack Small raptor (level 6)")
	assert_eq(g.left_click_label(shells), "Take Shells")
	assert_eq(g.left_click_label(_picked("workbench")), "Craft Workbench")
	assert_eq(g.left_click_label(_picked("bank")), "Use Stash Cave")
	assert_eq(g.left_click_label(_picked("")), "", "plain ground: a left click just walks")
	assert_eq(g.left_click_action(_picked("")), GameScreen.LeftClick.WALK)
	# The same words as each right-click menu's first entry.
	assert_eq(g.left_click_label(_picked("tree")), NodeCatalog.shared().menu_labels("fern_tree")[0])
	assert_eq(g.left_click_label(_picked("raptor")), CreatureCatalog.shared().menu_labels("small_raptor")[0])
	assert_eq(g.left_click_label(shells), g.ground_menu_labels(shells.ground_item)[0])
	assert_eq(g.left_click_label(_picked("workbench")), RecipeCatalog.shared().station_menu_labels(Proto.StationKind.WORKBENCH)[0])
	var gone := _picked("")
	gone.node = 999
	assert_eq(g.left_click_label(gone), "", "a node that has gone out of view")


func test_after_use_the_label_says_what_it_is_used_on() -> void:
	var g: GameScreen = _game()[0]
	g.begin_use(3, "bones")
	assert_eq(g.left_click_label(_picked("workbench")), "Use Bones on Workbench")
	assert_eq(g.left_click_label(_picked("raptor")), "Use Bones on Small raptor")
	assert_eq(g.left_click_label(_picked("tree")), "Use Bones on Fern tree")
	assert_eq(g.left_click_label(_picked("bank")), "Use Bones on Stash Cave")
	assert_eq(g.left_click_label(_picked("")), "", "the ground still just walks")


func test_a_left_click_does_what_the_label_says() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	var shells := _picked("")
	shells.ground_item = g.ground_items().view(SHELLS)
	for p: GameScreen.Picked in [_picked("tree"), _picked("raptor"), shells, _picked("workbench"), _picked("bank"), _picked("")]:
		g.left_click(p)
	assert_eq(net.sent, [
		"gather %d" % TREE,
		"attack %d" % RAPTOR,
		"ground_take %d" % SHELLS,
		"station_use %d 0 0 " % Proto.StationKind.WORKBENCH,
		"bank_open 0",
		"move_to",
	] as Array[String])
	g.begin_use(3, "bones")
	g.left_click(_picked("workbench"))
	assert_eq(net.sent[net.sent.size() - 1], "station_use %d 0 3 bones" % Proto.StationKind.WORKBENCH)
	assert_eq(g.use_item, "", "the click used it")
	# Use on a creature or a node asks the server, which says what happens (quests).
	g.begin_use(3, "bones")
	assert_eq(g.hover_text(_picked("raptor")), "Use Bones on Small raptor")
	g.left_click(_picked("raptor"))
	g.begin_use(3, "bones")
	g.left_click(_picked("tree"))
	assert_eq(net.sent.slice(7), ["use_on 3 bones %d" % RAPTOR, "use_on 3 bones %d" % TREE] as Array[String])
	# On the ground at your feet: used where you stand. Further off, the click walks.
	var feet := _picked("")
	feet.point = g._entities.self_view.global_position + Vector3(1.0, 0.0, 0.5)
	g.begin_use(3, "bones")
	assert_eq(g.hover_text(feet), "Use Bones here")
	g.left_click(feet)
	assert_eq(net.sent[net.sent.size() - 1], "use_on 3 bones 0")
	var far := _picked("")
	far.point = feet.point + Vector3(5.0, 0.0, 0.0)
	g.begin_use(3, "bones")
	assert_eq(g.hover_text(far), "")
	g.left_click(far)
	assert_eq(net.sent[net.sent.size() - 1], "move_to")
	# On an item on the ground or a Stash Cave: nothing to ask.
	g.begin_use(3, "bones")
	g.left_click(shells)
	g.begin_use(3, "bones")
	g.left_click(_picked("bank"))
	assert_eq(net.sent.size(), 11, "Use on a ground item or the bank sends nothing")
	assert_string_contains((g.get_node("Hud/ChatBox") as ChatBox).shown_text(), "Nothing interesting happens.")


func test_no_label_while_a_menu_or_the_make_dialogue_is_open() -> void:
	var g: GameScreen = _game()[0]
	assert_eq(g.hover_text(_picked("tree")), "Chop Fern tree")
	assert_eq(g.hover_text(null), "", "the ray hit nothing")
	g.open_world_menu([_picked("tree")] as Array[GameScreen.Picked], Vector2(100, 100))
	assert_eq(g.hover_text(_picked("tree")), "", "a right-click menu is open")
	g.world_menu.hide()
	await get_tree().process_frame
	assert_eq(g.hover_text(_picked("tree")), "Chop Fern tree")
	g.make_dialog.visible = true
	assert_eq(g.hover_text(_picked("tree")), "", "the make-X dialogue is open")
	g.make_dialog.visible = false


func test_the_label_hides_over_panels_and_for_touches() -> void:
	var g: GameScreen = _game()[0]
	g.hover_label.show_text("Chop Fern tree", Vector2(200, 200))
	# A motion a panel takes reaches _input but not _unhandled_input: over a panel, no label.
	g._input(_motion(Vector2(300, 300)))
	g._update_hover(0.016)
	assert_false(g.hover_label.visible, "over a panel")
	# A touch has no hover: it hides the label and never counts as over the world.
	g._input(_motion(Vector2(300, 300)))
	g._unhandled_input(_motion(Vector2(300, 300)))
	g.hover_label.show_text("Chop Fern tree", Vector2(300, 300))
	var touch := _motion(Vector2(320, 300), InputEvent.DEVICE_ID_EMULATION)
	g._input(touch)
	assert_false(g.hover_label.visible, "a touch hides it")
	g._unhandled_input(touch)
	var looks := g.hover_looks
	g._update_hover(0.016)
	assert_false(g.hover_label.visible)
	assert_eq(g.hover_looks, looks, "a touch doesn't raycast")
	var tap := InputEventScreenTouch.new()
	tap.pressed = true
	g.hover_label.show_text("Chop Fern tree", Vector2(300, 300))
	g._input(tap)
	assert_false(g.hover_label.visible, "a screen touch hides it")


func test_it_only_looks_when_something_may_have_changed() -> void:
	var g: GameScreen = _game()[0]
	g._input(_motion(Vector2(300, 300)))
	g._unhandled_input(_motion(Vector2(300, 300)))
	var looks := g.hover_looks
	g._update_hover(0.016)
	assert_eq(g.hover_looks, looks + 1, "the mouse moved")
	g._update_hover(0.016)
	g._update_hover(0.016)
	assert_eq(g.hover_looks, looks + 1, "nothing moved: no raycast")
	g._update_hover(GameScreen.HOVER_REFRESH_S)
	assert_eq(g.hover_looks, looks + 2, "a still mouse looks again now and then (things walk under it)")
	g._input(_motion(Vector2(310, 300)))
	g._unhandled_input(_motion(Vector2(310, 300)))
	g._input(_motion(Vector2(320, 300)))
	g._unhandled_input(_motion(Vector2(320, 300)))
	g._update_hover(0.016)
	assert_eq(g.hover_looks, looks + 3, "one raycast a frame however many motions")


func test_the_label_follows_the_mouse_and_stays_on_screen() -> void:
	var screen := Vector2(1280, 720)
	var size := Vector2(120, 24)
	assert_eq(HoverLabel.placed(Vector2(100, 100), size, screen), Vector2(100, 100) + HoverLabel.OFFSET, "below right")
	var right := HoverLabel.placed(Vector2(1250, 100), size, screen)
	assert_lt(right.x + size.x, 1250.0, "flipped left of the pointer at the right edge")
	var bottom := HoverLabel.placed(Vector2(100, 710), size, screen)
	assert_lt(bottom.y + size.y, 710.0, "flipped above the pointer at the bottom edge")
	var corner := HoverLabel.placed(Vector2(0, 0), Vector2(2000, 1000), screen)
	assert_true(corner.x >= 0.0 and corner.y >= 0.0, "never off the top left")

	var label: HoverLabel = HoverLabel.new()
	add_child_autofree(label)
	label.show_text("Chop Fern tree", Vector2(100, 100))
	assert_true(label.visible)
	assert_eq(label.text(), "Chop Fern tree")
	assert_eq(label.position, Vector2(100, 100) + HoverLabel.OFFSET)
	label.follow(Vector2(200, 150))
	assert_eq(label.position, Vector2(200, 150) + HoverLabel.OFFSET)
	assert_eq(label.mouse_filter, Control.MOUSE_FILTER_IGNORE, "it never takes a click")
	label.show_text("", Vector2(200, 150))
	assert_false(label.visible)
	assert_eq(label.text(), "")
