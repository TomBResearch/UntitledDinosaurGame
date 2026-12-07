extends GutTest
## Reports in the client (docs/architecture/client.md, "Reports"): everyone gets "Report <name>" when
## right-clicking another player, and clicking another player's name in the chat box opens the same
## window. The window offers the platform's reasons and optional details, and Send only asks: the
## server finds the player, sends the report and answers with report_result, told in the chat box.

const GAME := preload("res://screens/game/game.tscn")
## welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"
const GRUG := 1048577
const UGG := 2097152


## A NetClient that records the intents instead of opening a socket.
class FakeNet:
	extends NetClient
	var sent: Array[String] = []

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK

	func send_move_to(_position_cm: Vector3i) -> void:
		sent.append("move_to")

	func send_report_player(entity: int, player_name: String, reason: Proto.ReportReason, details: String) -> void:
		sent.append("report_player %d %s %d %s" % [entity, player_name, reason, details])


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


func _right_click(at: Vector2) -> InputEventMouseButton:
	var e := InputEventMouseButton.new()
	e.button_index = MOUSE_BUTTON_RIGHT
	e.pressed = true
	e.position = at
	return e


func _chat(entity: int, who: String, text: String) -> Proto.Chat:
	var m := Proto.Chat.new()
	m.entity = entity
	m.name = who
	m.text = text
	return m


func test_everyone_can_report_another_player_from_the_right_click_menu() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	assert_false(g.is_staff())
	await wait_physics_frames(3)
	var centre := g.get_viewport().get_visible_rect().size / 2.0
	g._unhandled_input(_right_click(centre))
	assert_eq(g.world_menu.labels(), PackedStringArray(["Walk here", "Report Ugg", "Cancel"]))
	g.world_menu.id_pressed.emit(1)
	g.world_menu.hide()
	var w := g.report_window
	assert_true(w.visible, "Report Ugg opens the report window")
	assert_eq(w.title_text(), "Report Ugg")
	assert_eq(w.reason_labels(), PackedStringArray(["Cheating", "Harassment", "Offensive name", "Inappropriate chat", "Other"]))
	assert_false(w.can_send(), "a reason must be picked first")
	assert_eq(w.details_max_length(), 200, "details are capped at data/progression.json reports.details_max_chars")
	w.pick("Harassment")
	assert_true(w.can_send())
	w.set_details("  keeps following me  ")
	w.send()
	assert_false(w.visible, "sending closes it")
	assert_eq(net.sent, ["report_player %d Ugg %d keeps following me" % [UGG, Proto.ReportReason.HARASSMENT]] as Array[String],
		"it only asks: the server sends the report")


func test_clicking_a_name_in_the_chat_box_opens_the_report_window() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	net.handle_frame(_frame([_chat(GRUG, "Grug", "hi"), _chat(UGG, "Ugg", "you smell")]), NetClient.now_ms())
	var chat := g.chat_box()
	assert_string_contains(chat.shown_text(), "Ugg: you smell")
	assert_false(chat.click_name("Grug"), "your own name isn't a link")
	assert_false(g.report_window.visible)
	assert_true(chat.click_name("Ugg"))
	var w := g.report_window
	assert_true(w.visible)
	assert_eq(w.entity, UGG)
	assert_eq(w.player_name, "Ugg")
	w.pick("Inappropriate chat")
	w.send()
	assert_eq(net.sent, ["report_player %d Ugg %d " % [UGG, Proto.ReportReason.INAPPROPRIATE_CHAT]] as Array[String])

	# Opening it again starts afresh, and Cancel sends nothing.
	net.sent.clear()
	chat.click_name("Ugg")
	assert_false(w.can_send(), "no reason picked")
	w.pick("Other")
	w.close_window()
	assert_false(w.visible)
	assert_eq(net.sent, [] as Array[String])


func test_a_name_link_carries_who_said_it() -> void:
	var box: ChatBox = preload("res://ui/chat/chat_box.tscn").instantiate()
	add_child_autofree(box)
	watch_signals(box)
	box.add_chat("Zog", "rawr", Proto.Role.NORMAL, false, 42)
	box.add_chat("Me", "hi", Proto.Role.NORMAL, true, 7)
	assert_true(box.click_name("Zog"))
	assert_signal_emitted_with_parameters(box, "name_clicked", [42, "Zog"])
	assert_false(box.click_name("Me"))
	assert_false(box.click_name("Nobody"))


func test_the_result_is_told_in_chat() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	var r := Proto.ReportResult.new()
	r.outcome = Proto.ReportOutcome.SENT
	r.name = "Ugg"
	net.handle_frame(_frame([r]), NetClient.now_ms())
	assert_string_contains(g.chat_box().shown_text(), "Thanks, your report about Ugg was sent. Staff will look at it.")


func test_result_words() -> void:
	var r := Proto.ReportResult.new()
	r.name = "Ugg"
	var cases := [
		[Proto.ReportOutcome.SENT, "Thanks, your report about Ugg was sent. Staff will look at it."],
		[Proto.ReportOutcome.YOURSELF, "You can't report yourself."],
		[Proto.ReportOutcome.UNKNOWN, "There's nobody called Ugg to report."],
		[Proto.ReportOutcome.RATE_LIMITED, "You've sent a lot of reports. Try again later."],
		[Proto.ReportOutcome.FAILED, "Your report couldn't be sent just now. Try again."],
	]
	for c: Array in cases:
		var outcome: Proto.ReportOutcome = c[0]
		var want: String = c[1]
		r.outcome = outcome
		assert_eq(ChatLog.report_result_text(r), want)
	r.name = ""
	r.outcome = Proto.ReportOutcome.UNKNOWN
	assert_eq(ChatLog.report_result_text(r), "There's nobody by that name to report.")


func test_you_cant_open_a_report_on_yourself() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	g.open_report(GRUG, "Grug")
	assert_false(g.report_window.visible)
	g.open_report(0, "")
	assert_false(g.report_window.visible)
