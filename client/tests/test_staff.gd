extends GutTest
## Staff tools in the client (docs/architecture/client.md, "Staff tools"): a moderator or above gets
## "Staff menu <name>" when right-clicking another player, which asks the server for the staff
## window; its buttons only ask (the server checks every one); results, mutes and the kick reason
## are explained in words. A normal player never sees the option.

const GAME := preload("res://screens/game/game.tscn")
## welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"
const UGG := 2097152


## A NetClient that records the staff intents instead of opening a socket.
class FakeNet:
	extends NetClient
	var sent: Array[String] = []

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK

	func send_move_to(_position_cm: Vector3i) -> void:
		sent.append("move_to")

	func send_staff_open(entity: int) -> void:
		sent.append("staff_open %d" % entity)

	func send_staff_mute(entity: int, length: Proto.MuteLength) -> void:
		sent.append("staff_mute %d %d" % [entity, length])

	func send_staff_kick(entity: int) -> void:
		sent.append("staff_kick %d" % entity)

	func send_staff_teleport(entity: int) -> void:
		sent.append("staff_teleport %d" % entity)

	func send_staff_view_items(entity: int) -> void:
		sent.append("staff_view_items %d" % entity)


func _frame(messages: Array) -> PackedByteArray:
	var w := Proto.Writer.new()
	for m: Proto.Message in messages:
		assert_true(Proto.encode_into(w, m))
	return w.buf


func _game(role: Proto.Role) -> Array:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var net: FakeNet = autofree(FakeNet.new())
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	var r := Proto.OwnRole.new()
	r.role = role
	net.handle_frame(_frame([r]), NetClient.now_ms())
	return [g, net]


func _right_click(at: Vector2) -> InputEventMouseButton:
	var e := InputEventMouseButton.new()
	e.button_index = MOUSE_BUTTON_RIGHT
	e.pressed = true
	e.position = at
	return e


func _panel(muted: bool, permanent: bool = false, seconds: int = 0) -> Proto.StaffPanel:
	var m := Proto.StaffPanel.new()
	m.entity = UGG
	m.name = "Ugg"
	m.role = Proto.Role.PREMIUM
	m.muted = muted
	m.mute_permanent = permanent
	m.mute_seconds = seconds
	return m


func test_other_players_have_a_click_box_and_you_dont() -> void:
	var g: GameScreen = _game(Proto.Role.NORMAL)[0]
	var ugg := g.entities().view(UGG)
	var me := g.entities().self_view
	assert_not_null(ugg.get_node_or_null("Click"), "other players are on the click layer")
	assert_eq(PlayerView.entity_of(ugg.get_node("Click")), UGG)
	assert_null(me.get_node_or_null("Click"), "you never right-click yourself")


func test_staff_get_the_staff_menu_on_another_player() -> void:
	var made := _game(Proto.Role.MODERATOR)
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	assert_true(g.is_staff())
	await wait_physics_frames(3)
	var centre := g.get_viewport().get_visible_rect().size / 2.0
	var picks := g.pick_all(centre)
	var players := picks.filter(func(p: GameScreen.Picked) -> bool: return p.player != 0)
	assert_eq(players.size(), 1, "Ugg stands at the spawn, under the middle of the screen")
	assert_eq(g.pick(centre).player, 0, "a left click goes through players")
	g._unhandled_input(_right_click(centre))
	var labels := g.world_menu.labels()
	assert_eq(labels, PackedStringArray(["Walk here", "Staff menu Ugg", "Report Ugg", "Cancel"]))
	g.world_menu.id_pressed.emit(1)
	assert_eq(net.sent, ["staff_open %d" % UGG] as Array[String], "it only asks: the server answers with the window")
	g.world_menu.hide()


func test_a_normal_player_gets_no_staff_menu() -> void:
	var made := _game(Proto.Role.PREMIUM)
	var g: GameScreen = made[0]
	assert_false(g.is_staff())
	await wait_physics_frames(3)
	var centre := g.get_viewport().get_visible_rect().size / 2.0
	g._unhandled_input(_right_click(centre))
	assert_eq(g.world_menu.labels(), PackedStringArray(["Walk here", "Report Ugg", "Cancel"]), "everyone can report; only staff get the Staff menu")
	g.world_menu.hide()


func test_the_staff_window_offers_every_action() -> void:
	var made := _game(Proto.Role.ADMIN)
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	net.handle_frame(_frame([_panel(false)]), NetClient.now_ms())
	var w := g.staff_window
	assert_true(w.visible)
	assert_eq(w.labels(), PackedStringArray(["Mute 1 hour", "Mute 24 hours", "Mute 7 days", "Mute permanently",
		"Kick", "Teleport to them", "View items"]))
	assert_eq(w.status_text(), "Not muted")
	w.press("Mute 7 days")
	assert_false(w.visible, "picking an action closes it")
	for label: String in ["Kick", "Teleport to them", "View items", "Mute permanently"]:
		net.handle_frame(_frame([_panel(false)]), NetClient.now_ms())
		w.press(label)
	assert_eq(net.sent, ["staff_mute %d %d" % [UGG, Proto.MuteLength.WEEK], "staff_kick %d" % UGG, "staff_teleport %d" % UGG,
		"staff_view_items %d" % UGG, "staff_mute %d %d" % [UGG, Proto.MuteLength.PERMANENT]] as Array[String])

	# A muted player: Unmute instead of the lengths.
	net.sent.clear()
	net.handle_frame(_frame([_panel(true, false, 86399)]), NetClient.now_ms())
	await get_tree().process_frame
	assert_eq(w.labels(), PackedStringArray(["Unmute", "Kick", "Teleport to them", "View items"]))
	assert_eq(w.status_text(), "Muted: 23 hours 59 minutes left")
	w.press("Unmute")
	assert_eq(net.sent, ["staff_mute %d %d" % [UGG, Proto.MuteLength.UNMUTE]] as Array[String])
	net.handle_frame(_frame([_panel(true, true)]), NetClient.now_ms())
	assert_eq(w.status_text(), "Muted permanently")


func test_items_are_shown_read_only() -> void:
	var made := _game(Proto.Role.OWNER)
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	var m := Proto.StaffItems.new()
	m.entity = UGG
	m.name = "Ugg"
	var inv := Proto.InventorySlot.new()
	inv.slot = 3
	inv.item_id = "shells"
	inv.qty = 500
	m.inventory = [inv]
	var eq := Proto.EquipmentSlot.new()
	eq.slot = Proto.EquipSlot.MAIN_HAND
	eq.item_id = "bone_club"
	eq.qty = 1
	m.equipment = [eq]
	var bank := Proto.BankSlot.new()
	bank.item_id = "bones"
	bank.qty = 7
	m.bank = [bank]
	net.handle_frame(_frame([m]), NetClient.now_ms())
	var w := g.staff_items_window
	assert_true(w.visible)
	var cat := ItemCatalog.shared()
	var text := w.shown_text()
	assert_string_contains(text, "Inventory (1 of 30 slots):\n  %s × 500" % cat.name_of("shells"))
	assert_string_contains(text, "main hand: %s" % cat.name_of("bone_club"))
	assert_string_contains(text, "Bank (1 slots):\n  %s × 7" % cat.name_of("bones"))


func test_results_and_mutes_are_told_in_chat() -> void:
	var made := _game(Proto.Role.MODERATOR)
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	var r := Proto.StaffResult.new()
	r.action = Proto.StaffAction.KICK
	r.outcome = Proto.StaffOutcome.RANK
	r.name = "Ugg"
	var ms := Proto.MuteState.new()
	ms.note = Proto.MuteNote.STILL_MUTED
	ms.seconds = 3600
	net.handle_frame(_frame([r, ms]), NetClient.now_ms())
	var chat := g.chat_box().shown_text()
	assert_string_contains(chat, "You can't do that to Ugg: they rank the same as you or higher.")
	assert_string_contains(chat, "You're muted: nobody hears your chat for another 1 hour.")


func test_chat_words() -> void:
	var r := Proto.StaffResult.new()
	r.name = "Ugg"
	var cases := [
		[Proto.StaffAction.MUTE, Proto.StaffOutcome.DONE, Proto.MuteLength.DAY, "Muted Ugg for 24 hours."],
		[Proto.StaffAction.MUTE, Proto.StaffOutcome.DONE, Proto.MuteLength.PERMANENT, "Muted Ugg permanently."],
		[Proto.StaffAction.UNMUTE, Proto.StaffOutcome.DONE, Proto.MuteLength.UNMUTE, "Unmuted Ugg."],
		[Proto.StaffAction.KICK, Proto.StaffOutcome.DONE, Proto.MuteLength.UNMUTE, "Kicked Ugg."],
		[Proto.StaffAction.TELEPORT, Proto.StaffOutcome.DONE, Proto.MuteLength.UNMUTE, "Teleported to Ugg."],
		[Proto.StaffAction.OPEN, Proto.StaffOutcome.NOT_STAFF, Proto.MuteLength.UNMUTE, "You can't do that: you aren't staff."],
		[Proto.StaffAction.KICK, Proto.StaffOutcome.GONE, Proto.MuteLength.UNMUTE, "Ugg isn't here any more."],
		[Proto.StaffAction.KICK, Proto.StaffOutcome.UNAVAILABLE, Proto.MuteLength.UNMUTE, "That couldn't be done just now. Try again."],
		[Proto.StaffAction.TELEPORT, Proto.StaffOutcome.DEAD, Proto.MuteLength.UNMUTE, "You can't teleport while you're dead."],
	]
	for c: Array in cases:
		var action: Proto.StaffAction = c[0]
		var outcome: Proto.StaffOutcome = c[1]
		var length: Proto.MuteLength = c[2]
		var want: String = c[3]
		r.action = action
		r.outcome = outcome
		r.length = length
		assert_eq(ChatLog.staff_result_text(r), want)
	r.name = ""
	r.outcome = Proto.StaffOutcome.GONE
	assert_eq(ChatLog.staff_result_text(r), "That player isn't here any more.")

	var m := Proto.MuteState.new()
	m.note = Proto.MuteNote.MUTED
	m.seconds = 7 * 86400
	assert_eq(ChatLog.mute_text(m), "A staff member has muted you for 7 days. Nobody hears your chat until then.")
	m.permanent = true
	assert_eq(ChatLog.mute_text(m), "A staff member has muted you permanently. Nobody hears your chat until it's lifted.")
	m.note = Proto.MuteNote.UNMUTED
	assert_eq(ChatLog.mute_text(m), "A staff member has lifted your mute. You can chat again.")

	for c: Array in [[3600, "1 hour"], [86400, "24 hours"], [604800, "7 days"], [604799, "6 days 23 hours"],
			[11520, "3 hours 12 minutes"], [300, "5 minutes"], [59, "under a minute"], [90000, "1 day 1 hour"]]:
		var seconds: int = c[0]
		var words: String = c[1]
		assert_eq(ChatLog.mute_duration_text(seconds), words)


func test_a_kick_by_staff_is_explained() -> void:
	var made := _game(Proto.Role.NORMAL)
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	var k := Proto.Kick.new()
	k.reason = Proto.KickReason.KICKED
	net.handle_frame(_frame([k]), NetClient.now_ms())
	var text: Label = g.get_node("Hud/Overlay/Panel/Box/Message")
	var button: Button = g.get_node("Hud/Overlay/Panel/Box/Button")
	assert_eq(text.text, "A staff member removed you from the world. You're saved where you stood.")
	assert_eq(button.text, "Log in again")
