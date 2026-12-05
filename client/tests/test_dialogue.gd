extends GutTest
## NPCs and dialogue in the client: NPCs drawn from the server's entities with their name and look,
## a left click (and the menu's Talk-to) that only sends talk_to, the hover label, and the dialogue
## box at the bottom of the screen: answers clicked or pressed 1-4, Space or a click to continue,
## Esc to close, and the server's dialogue_closed closing it. The client decides nothing.

const GAME := preload("res://screens/game/game.tscn")
## welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"
const GRUG := 11
## Grug, of Grug's Cave Problem (data/npcs/grug.json). The player in WELCOME is a caveman also
## called Grug: the NPC is entity 11.
const GRUG_ID := "grug"


## A NetClient that records the intents the game sends instead of opening a socket.
class FakeNet:
	extends NetClient
	var sent: Array[String] = []

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK

	func send_move_to(_position_cm: Vector3i) -> void:
		sent.append("move_to")

	func send_talk_to(entity: int) -> void:
		sent.append("talk_to %d" % entity)

	func send_dialogue_reply(step: int, option: int, close: bool = false) -> void:
		sent.append("reply %d %d%s" % [step, option, " close" if close else ""])

	func send_use_ability(key: int, _target: int, _point: Vector3i) -> void:
		sent.append("ability %d" % key)


func _frame(messages: Array) -> PackedByteArray:
	var w := Proto.Writer.new()
	for m: Proto.Message in messages:
		assert_true(Proto.encode_into(w, m))
	return w.buf


func _grug_enter() -> Proto.EntityEnter:
	var m := Proto.EntityEnter.new()
	m.entity = GRUG
	m.kind = Proto.EntityKind.NPC
	m.type_id = GRUG_ID
	m.name = "Grug"
	m.position = Vector3i(-600, 146, 1600)
	return m


func _facing(yaw: int) -> Proto.NPCFacing:
	var m := Proto.NPCFacing.new()
	m.entity = GRUG
	m.yaw = yaw
	return m


func _line(step: int, text: String, options: Array[String]) -> Proto.Dialogue:
	var m := Proto.Dialogue.new()
	m.npc = GRUG
	m.name = "Grug"
	m.step = step
	m.text = text
	m.options = options
	return m


func _key(code: Key) -> InputEventKey:
	var e := InputEventKey.new()
	e.keycode = code
	e.pressed = true
	return e


## A game screen in the world with Grug the NPC in view.
func _game() -> Array:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var net: FakeNet = autofree(FakeNet.new())
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	net.handle_frame(_frame([_grug_enter(), _facing(64)]), NetClient.now_ms())
	return [g, net]


func test_the_catalog_has_names_and_looks_but_no_dialogue() -> void:
	var c := NpcCatalog.shared()
	assert_true(c.has(GRUG_ID))
	assert_eq(c.name_of(GRUG_ID), "Grug")
	assert_ne(c.examine_of(GRUG_ID), "")
	assert_eq(JsonRead.text(c.look_of(GRUG_ID), "hairColour"), "black")
	assert_eq(c.worn_of(GRUG_ID), ["pelt_loincloth", "fur_cape"] as Array[String])
	assert_eq(c.menu_labels(GRUG_ID), PackedStringArray(["Talk-to Grug", "Examine Grug", "Cancel"]))
	assert_eq(c.name_of("nobody"), "nobody", "an NPC this client doesn't know is named by its id")
	var text := FileAccess.get_file_as_string(NpcCatalog.PATH)
	assert_false(text.contains("\"dialogue\""), "the client data gives away which dialogue")
	assert_false(FileAccess.file_exists("res://data/dialogue/grug.json"), "dialogue stays on the server")


func test_an_npc_view_has_a_name_a_look_and_a_click_shape() -> void:
	var v := NpcView.new()
	v.setup(_grug_enter(), NpcCatalog.shared())
	add_child_autofree(v)
	assert_eq(v.position, Vector3(-6.0, 1.46, 16.0))
	assert_eq(v.label_text(), "Grug")
	assert_eq(JsonRead.text(v.model().look, "hairColour"), "black")
	assert_eq(JsonRead.text(v.model().look, "bodyType"), "broad")
	assert_eq(v.model().gear_showing(), ["pelt_loincloth", "fur_cape"] as Array[String], "he wears his own Fur cape")
	var click: StaticBody3D = v.get_node("Click")
	assert_eq(click.collision_layer, 2, "NPCs are clicked on the node layer")
	assert_eq(ResourceNodeView.entity_of(click), GRUG)
	assert_true(NpcView.is_npc(click))
	assert_false(CreatureView.is_creature(click))
	v.set_facing(64)
	assert_almost_eq(v.facing(), PI / 2.0, 0.0001, "a quarter turn counter-clockwise")
	assert_almost_eq(NpcView.facing_radians(128), PI, 0.0001)


func test_the_entity_manager_keeps_npcs() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	var n := g.entities().npc_view(GRUG)
	assert_not_null(n)
	assert_eq(g.entities().npc_count(), 1)
	assert_almost_eq(n.facing(), PI / 2.0, 0.0001, "npc_facing turned it")
	var at: Vector3 = g.entities().position_of(GRUG)
	assert_eq(at, n.position)
	var leave := Proto.EntityLeave.new()
	leave.entity = GRUG
	net.handle_frame(_frame([leave]), NetClient.now_ms())
	assert_null(g.entities().npc_view(GRUG))


func test_a_left_click_talks_and_the_label_says_so() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	var p := GameScreen.Picked.new()
	p.npc = GRUG
	assert_eq(g.left_click_action(p), GameScreen.LeftClick.TALK)
	assert_eq(g.left_click_label(p), "Talk-to Grug")
	assert_eq(g.hover_text(p), "Talk-to Grug")
	g.left_click(p)
	assert_eq(net.sent, ["talk_to %d" % GRUG] as Array[String])
	g.begin_use(3, "bones")
	assert_eq(g.left_click_label(p), "Use Bones on Grug")
	g.cancel_use()

	# The right-click menu: Talk-to, Examine (no server), Cancel.
	g.open_npc_menu(GRUG, Vector2(100, 100))
	var menu: PopupMenu = g.get_node("Hud/NpcMenu")
	assert_eq(menu.item_count, 3)
	assert_eq(menu.get_item_text(0), "Talk-to Grug")
	assert_eq(menu.get_item_text(1), "Examine Grug")
	menu.id_pressed.emit(GameScreen.NPC_TALK)
	menu.hide()
	g.choose_npc_option(GRUG, GameScreen.NPC_EXAMINE)
	assert_string_contains((g.get_node("Hud/ChatBox") as ChatBox).shown_text(), NpcCatalog.shared().examine_of(GRUG_ID))
	g.choose_npc_option(999, GameScreen.NPC_TALK)
	assert_eq(net.sent, ["talk_to %d" % GRUG, "talk_to %d" % GRUG] as Array[String], "examine and an NPC out of view send nothing")


func test_the_dialogue_box_shows_lines_and_sends_answers() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	var box := g.dialogue_box
	assert_false(box.visible)
	net.handle_frame(_frame([_line(4, "Hello, Grug.", ["Who are you?", "A fish?", "Goodbye."] as Array[String])]), NetClient.now_ms())
	assert_true(box.visible)
	assert_false(g.ability_bar.visible, "keys 1-4 answer while it's open")
	assert_eq(box.name_text(), "Grug")
	assert_eq(box.line_text(), "Hello, Grug.")
	var buttons := box.option_buttons()
	assert_eq(buttons.size(), 3)
	assert_eq(buttons[0].text, "1. Who are you?")
	assert_false(box.continue_shown(), "a line with answers doesn't continue")

	# Space can't continue past answers, and 4 isn't one: nothing is sent.
	g._unhandled_input(_key(KEY_SPACE))
	g._unhandled_input(_key(KEY_4))
	assert_eq(net.sent, [] as Array[String])
	# 2 answers, and only once: a second press waits for the next line.
	g._unhandled_input(_key(KEY_2))
	g._unhandled_input(_key(KEY_2))
	assert_eq(net.sent, ["reply 4 2"] as Array[String])
	assert_true(box.visible, "it stays open until the server says what's next")

	# A line with no answers: Space, or a click (or tap) on the box, continues.
	net.handle_frame(_frame([_line(5, "Here's a lungfish.", [] as Array[String])]), NetClient.now_ms())
	assert_true(box.continue_shown())
	assert_eq(box.option_buttons().size(), 0)
	g._unhandled_input(_key(KEY_SPACE))
	net.handle_frame(_frame([_line(6, "Anything else?", [] as Array[String])]), NetClient.now_ms())
	var click := InputEventMouseButton.new()
	click.button_index = MOUSE_BUTTON_LEFT
	click.pressed = true
	box._gui_input(click)
	assert_eq(net.sent, ["reply 4 2", "reply 5 0", "reply 6 0"] as Array[String])

	# An answer button is clicked or tapped like any button.
	net.handle_frame(_frame([_line(7, "Well?", ["Yes.", "No."] as Array[String])]), NetClient.now_ms())
	box.option_buttons()[1].pressed.emit()
	assert_eq(net.sent[net.sent.size() - 1], "reply 7 2")

	# The server ends it: the box closes and the ability bar is back, and keys are abilities again.
	net.handle_frame(_frame([Proto.DialogueClosed.new()]), NetClient.now_ms())
	assert_false(box.visible)
	assert_true(g.ability_bar.visible)
	g._unhandled_input(_key(KEY_3))
	assert_eq(net.sent[net.sent.size() - 1], "ability 3")


func test_escape_or_the_close_button_ends_the_conversation() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	net.handle_frame(_frame([_line(2, "Hello.", ["Bye."] as Array[String])]), NetClient.now_ms())
	g._unhandled_input(_key(KEY_ESCAPE))
	assert_false(g.dialogue_box.visible)
	assert_true(g.ability_bar.visible)
	assert_eq(net.sent, ["reply 2 0 close"] as Array[String])
	net.handle_frame(_frame([_line(3, "Hello again.", [] as Array[String])]), NetClient.now_ms())
	(g.dialogue_box.find_child("Close", true, false) as Button).pressed.emit()
	assert_false(g.dialogue_box.visible)
	assert_eq(net.sent[net.sent.size() - 1], "reply 3 0 close")


func test_dialogue_messages_go_to_the_chat_box() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	var m := Proto.DialogueMessage.new()
	m.note = Proto.DialogueNote.MISSING_ITEMS
	m.item_id = "bones"
	var full := Proto.DialogueMessage.new()
	full.note = Proto.DialogueNote.INVENTORY_FULL
	net.handle_frame(_frame([m, full]), NetClient.now_ms())
	var shown := (g.get_node("Hud/ChatBox") as ChatBox).shown_text()
	assert_string_contains(shown, "You don't have the bones any more.")
	assert_string_contains(shown, "You don't have enough inventory space.")
	var reach := Proto.DialogueMessage.new()
	reach.note = Proto.DialogueNote.CANT_REACH
	assert_eq(ChatLog.dialogue_text(reach, ItemCatalog.shared()), "You can't reach them.")


func test_a_new_connection_closes_the_box() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	net.handle_frame(_frame([_line(2, "Hello.", [] as Array[String])]), NetClient.now_ms())
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	assert_false(g.dialogue_box.visible)
