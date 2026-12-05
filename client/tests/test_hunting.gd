extends GutTest
## Hunting in the client: the task tracker, Hunt points in the skills panel, and the Hunting lines in
## the chat box. The client decides nothing: it shows the server's hunt_state and hunt_message.

const GAME := preload("res://screens/game/game.tscn")
## welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"


class FakeNet:
	extends NetClient

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK


func _frame(messages: Array) -> PackedByteArray:
	var w := Proto.Writer.new()
	for m: Proto.Message in messages:
		assert_true(Proto.encode_into(w, m))
	return w.buf


func _state(creature: String, kills_left: int, points: int, streak: int) -> Proto.HuntState:
	var m := Proto.HuntState.new()
	m.creature = creature
	m.kills_left = kills_left
	m.points = points
	m.streak = streak
	return m


func _note(note: Proto.HuntNote, creature: String, amount: int) -> Proto.HuntMessage:
	var m := Proto.HuntMessage.new()
	m.note = note
	m.creature = creature
	m.amount = amount
	return m


func test_hunt_messages_are_dispatched_typed() -> void:
	var net: NetClient = autofree(NetClient.new())
	watch_signals(net)
	assert_true(net.handle_frame(_frame([_state("small_raptor", 17, 40, 3), _note(Proto.HuntNote.COMPLETED, "", 10)]), 0.0))
	var st := get_signal_parameters(net, "hunt_state", 0)[0] as Proto.HuntState
	assert_eq([st.creature, st.kills_left, st.points, st.streak], ["small_raptor", 17, 40, 3])
	var m := get_signal_parameters(net, "hunt_message", 0)[0] as Proto.HuntMessage
	assert_eq([m.note, m.amount], [Proto.HuntNote.COMPLETED, 10])


func test_the_tracker_shows_the_task_and_hides_without_one() -> void:
	var t: HuntTracker = autofree(HuntTracker.new())
	assert_false(t.visible, "hidden until there's a task")
	assert_eq(t.mouse_filter, Control.MOUSE_FILTER_IGNORE, "never takes a click or a touch")
	t.show_state(_state("small_raptor", 17, 40, 3))
	assert_true(t.visible)
	assert_eq(t.shown_task(), "Small raptor: 17 left")
	assert_eq(t.shown_points(), "Hunt points: 40 · streak 3")
	t.show_state(_state("", 0, 50, 4))
	assert_false(t.visible, "the task is done")
	assert_eq(t.shown_points(), "Hunt points: 50 · streak 4")


func test_the_hunting_chat_lines() -> void:
	var c := CreatureCatalog.shared()
	assert_eq(ChatLog.hunt_text(_note(Proto.HuntNote.ASSIGNED, "protoceratops", 23), c), "New hunting task: Protoceratops, 23 to kill.")
	assert_eq(ChatLog.hunt_text(_note(Proto.HuntNote.COMPLETED, "", 50), c), "You've finished your hunting task! You earn 50 Hunt points.")
	assert_eq(ChatLog.hunt_text(_note(Proto.HuntNote.SKIPPED, "small_raptor", 30), c),
		"You skip your hunting task (Small raptor) for 30 Hunt points.")
	assert_eq(ChatLog.hunt_text(_note(Proto.HuntNote.SKIP_TOO_FEW_POINTS, "small_raptor", 30), c),
		"Skipping a hunting task costs 30 Hunt points, and you don't have enough.")
	assert_eq(ChatLog.hunt_text(_note(Proto.HuntNote.HAS_TASK, "raptor_matriarch", 4), c), "Your hunting task: Raptor matriarch, 4 left to kill.")
	assert_eq(ChatLog.hunt_text(_note(Proto.HuntNote.NO_TASK, "", 0), c), "You don't have a hunting task.")
	assert_eq(ChatLog.hunt_text(_note(Proto.HuntNote.NONE_ELIGIBLE, "", 0), c), "There's no hunting task for your level yet.")
	assert_eq(ChatLog.hunt_text(_note(Proto.HuntNote.LEVEL_TOO_LOW, "small_raptor", 40), c), "You need Hunting level 40 to hurt the small raptor.")


func test_the_game_screen_shows_the_task_and_points() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var net: FakeNet = autofree(FakeNet.new())
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	var tracker := g.hunt_tracker()
	assert_false(tracker.visible)
	assert_eq(g.skills_panel().hunt_text(), "")

	net.handle_frame(_frame([_state("protoceratops", 20, 0, 0), _note(Proto.HuntNote.ASSIGNED, "protoceratops", 20)]), NetClient.now_ms())
	assert_true(tracker.visible)
	assert_eq(tracker.shown_task(), "Protoceratops: 20 left")
	assert_eq(g.skills_panel().hunt_text(), "Hunt points: 0 · streak 0")
	var chat: ChatBox = g.get_node("Hud/ChatBox")
	assert_string_contains(chat.shown_text(), "New hunting task: Protoceratops, 20 to kill.")

	net.handle_frame(_frame([_state("", 0, 10, 1), _note(Proto.HuntNote.COMPLETED, "protoceratops", 10)]), NetClient.now_ms())
	assert_false(tracker.visible)
	assert_eq(g.skills_panel().hunt_text(), "Hunt points: 10 · streak 1")
	assert_string_contains(chat.shown_text(), "You earn 10 Hunt points.")
