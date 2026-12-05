extends GutTest
## Quests in the client: the catalog from quests.json, PlayerQuests and its journal text, the journal
## panel, the "Quest complete!" message, the quest messages' dispatch, and the game screen putting
## them together. The quests here have the shape of the server's test quests
## (server/internal/quest/testdata): data/quests/ has none yet.

const PANEL := preload("res://ui/quests/quest_panel.tscn")
const GAME := preload("res://screens/game/game.tscn")

const DATA := {
	"quests": [
		{
			"id": "test_den", "name": "Test den", "premium": false,
			"start": "Someone at the test camp wants raptors cleared out.",
			"requirements": {"skills": [], "quests": []},
			"stages": [
				{"journal": "Kill the 3 small raptors in the test den.", "count": 3},
				{"journal": "The den is clear. Bring Test Grug 3 bones."},
			],
			"complete": "Test Grug was pleased with the bones.",
			"rewards": {"xp": [{"skill": "crafting", "xp": 200}], "items": [{"item": "shell_necklace", "qty": 1}], "quest_points": 1},
		},
		{
			"id": "test_errand", "name": "Test [errand]", "premium": false,
			"start": "Test Grug has errands.",
			"requirements": {"skills": [{"skill": "lumberjacking", "level": 5}], "quests": ["test_den"]},
			"stages": [{"journal": "Ask Test Grug about the glade."}, {"journal": "Go to the glade."}],
			"complete": "Errands done.",
			"rewards": {"xp": [{"skill": "lumberjacking", "xp": 1500}], "items": [{"item": "logs", "qty": 5}], "quest_points": 2},
		},
		{
			"id": "test_premium", "name": "Test premium", "premium": true,
			"start": "A premium test.",
			"requirements": {"skills": [], "quests": []},
			"stages": [{"journal": "Talk to Test Grug."}],
			"complete": "Done.",
			"rewards": {"xp": [], "items": [], "quest_points": 1},
		},
	],
}

var catalog: QuestCatalog


func before_each() -> void:
	catalog = QuestCatalog.from_dict(DATA)


func _state(id: String, stage: int, progress: int = 0) -> Proto.QuestState:
	var q := Proto.QuestState.new()
	q.quest_id = id
	q.stage = stage
	q.progress = progress
	return q


func _states(list: Array) -> Array[Proto.QuestState]:
	var out: Array[Proto.QuestState] = []
	for q: Proto.QuestState in list:
		out.append(q)
	return out


func _skill_name(id: String) -> String:
	return id.capitalize()


func test_the_catalog_reads_journal_text_requirements_and_rewards() -> void:
	assert_eq(catalog.ids(), PackedStringArray(["test_den", "test_errand", "test_premium"]))
	assert_eq(catalog.name_of("test_den"), "Test den")
	assert_eq(catalog.stage_count("test_den"), 2)
	assert_eq(catalog.journal("test_den", 2), "The den is clear. Bring Test Grug 3 bones.")
	assert_eq(catalog.journal("test_den", 3), "", "past the end")
	assert_eq(catalog.kill_count("test_den", 1), 3)
	assert_eq(catalog.kill_count("test_den", 2), 0)
	assert_true(catalog.is_premium("test_premium"))
	assert_eq(catalog.quest_requirements("test_errand"), PackedStringArray(["test_den"]))
	var rewards := catalog.reward_lines("test_errand", _skill_name, ItemCatalog.shared())
	assert_eq(rewards, PackedStringArray(["1,500 Lumberjacking XP", "5 × Logs", "2 quest points"]))
	assert_eq(catalog.reward_lines("test_den", _skill_name, ItemCatalog.shared())[2], "1 quest point")
	assert_eq(QuestCatalog.from_dict({}).ids().size(), 0, "no quests file content: no quests")


func test_the_game_data_has_a_quest_catalog() -> void:
	# data/quests/ may be empty, but the generated file is always there.
	assert_not_null(QuestCatalog.shared())


func test_player_quests_sort_and_write_the_journal_so_far() -> void:
	var q := PlayerQuests.new(catalog)
	watch_signals(q)
	q.set_all(_states([_state("test_den", 1, 2), _state("gone_quest", 1)]), 3)
	assert_signal_emitted_with_parameters(q, "changed", [""])
	assert_eq(q.points, 3)
	assert_eq(q.status("test_den"), PlayerQuests.Status.IN_PROGRESS)
	assert_eq(q.status("test_errand"), PlayerQuests.Status.NOT_STARTED)
	assert_eq(q.with_status(PlayerQuests.Status.IN_PROGRESS), PackedStringArray(["test_den", "gone_quest"]),
		"one this client's data doesn't know still shows, by id")
	assert_eq(q.with_status(PlayerQuests.Status.NOT_STARTED), PackedStringArray(["test_errand", "test_premium"]))
	var j := q.journal_bbcode("test_den", _skill_name)
	assert_string_contains(j, "Kill the 3 small raptors in the test den. (2/3)")
	assert_false(j.contains("Bring Test Grug"), "the next stage isn't written yet")
	# Not started: the start text and what it needs.
	j = q.journal_bbcode("test_errand", _skill_name)
	assert_string_contains(j, "Test Grug has errands.")
	assert_string_contains(j, "Needs: level 5 Lumberjacking, Test den")
	assert_string_contains(q.journal_bbcode("test_premium", _skill_name), "Needs: Premium")
	# A new stage: the old one greyed, the new one written.
	assert_false(q.set_quest(_state("test_den", 2)), "not a new quest")
	j = q.journal_bbcode("test_den", _skill_name)
	assert_string_contains(j, "[color=#%s]Kill the 3 small raptors in the test den.[/color]" % PlayerQuests.DONE_COLOR.to_html(false))
	assert_string_contains(j, "Bring Test Grug 3 bones.")
	assert_false(j.contains("(2/3)"), "a finished kill stage shows no count")
	# Done: every stage, and the closing text.
	q.set_quest(_state("test_den", PlayerQuests.DONE))
	assert_eq(q.status("test_den"), PlayerQuests.Status.COMPLETE)
	j = q.journal_bbcode("test_den", _skill_name)
	assert_string_contains(j, "Test Grug was pleased with the bones.")
	assert_string_contains(j, "Quest complete!")
	assert_true(q.set_quest(_state("test_errand", 1)), "a quest not seen before was just started")


func test_journal_text_cant_open_bbcode_tags() -> void:
	var data: Dictionary = DATA.duplicate(true)
	data["quests"][0]["stages"][0]["journal"] = "Kill [b]3[/b] raptors."
	var q := PlayerQuests.new(QuestCatalog.from_dict(data))
	q.set_all(_states([_state("test_den", 1)]), 0)
	assert_string_contains(q.journal_bbcode("test_den", _skill_name), "Kill [lb]b]3[lb]/b] raptors.")


func test_the_panel_lists_quests_in_sections_and_shows_the_picked_journal() -> void:
	var panel: QuestPanel = PANEL.instantiate()
	add_child_autofree(panel)
	var q := PlayerQuests.new(catalog)
	panel.skill_name = _skill_name
	panel.bind(q)
	assert_eq(panel.listed(PlayerQuests.Status.NOT_STARTED), PackedStringArray(["test_den", "test_errand", "test_premium"]))
	assert_eq(panel.journal_text(), QuestPanel.PICK_TEXT)
	assert_eq(panel.points_text(), "Quest points: 0")
	q.set_all(_states([_state("test_den", PlayerQuests.DONE), _state("test_errand", 1)]), 1)
	assert_eq(panel.listed(PlayerQuests.Status.IN_PROGRESS), PackedStringArray(["test_errand"]))
	assert_eq(panel.listed(PlayerQuests.Status.NOT_STARTED), PackedStringArray(["test_premium"]))
	assert_eq(panel.listed(PlayerQuests.Status.COMPLETE), PackedStringArray(["test_den"]))
	assert_eq(panel.points_text(), "Quest points: 1")
	# A tap (or click) on a row shows its journal; nothing needs hover.
	var row := panel.row_of("test_errand")
	assert_eq(row.text, "Test [errand]")
	assert_gte(row.custom_minimum_size.y, 30.0, "big enough to tap")
	row.pressed.emit()
	assert_eq(panel.selected, "test_errand")
	assert_eq(panel.journal_text(), "Test [errand]\n\nAsk Test Grug about the glade.")
	# The journal follows changes to the quest picked.
	q.set_quest(_state("test_errand", 2))
	assert_eq(panel.journal_text(), "Test [errand]\n\nAsk Test Grug about the glade.\n\nGo to the glade.")
	assert_true(panel.row_of("test_errand").button_pressed, "still picked after a redraw")


func test_the_panel_says_when_there_are_no_quests() -> void:
	var panel: QuestPanel = PANEL.instantiate()
	add_child_autofree(panel)
	panel.bind(PlayerQuests.new(QuestCatalog.from_dict({})))
	assert_eq(panel.listed(PlayerQuests.Status.NOT_STARTED).size(), 0)
	var labels := panel.find_children("*", "Label", true, false)
	assert_true(labels.any(func(l: Node) -> bool: return (l as Label).text == QuestPanel.NONE_TEXT))


func test_the_quest_complete_message_shows_rewards_then_goes() -> void:
	var box: QuestCompleteBox = autofree(QuestCompleteBox.new())
	add_child(box)
	assert_false(box.visible)
	box.show_quest("Test den", PackedStringArray(["200 Crafting XP", "Shell necklace"]), true, false)
	assert_true(box.visible)
	assert_eq(box.text(), "Quest complete!\nTest den\n200 Crafting XP\nShell necklace\n" + QuestCompleteBox.BANK_NOTE)
	assert_true(box.advance(QuestCompleteBox.LIFE_S - 0.5))
	assert_almost_eq(box.modulate.a, 0.5, 0.01, "fading")
	assert_false(box.advance(1.0))
	assert_false(box.visible)
	# A click or tap closes it early.
	box.show_quest("Test den", PackedStringArray(), false, true)
	assert_string_contains(box.text(), QuestCompleteBox.GROUND_NOTE)
	var tap := InputEventScreenTouch.new()
	tap.pressed = true
	box._gui_input(tap)
	assert_false(box.visible)


func test_quest_messages_are_dispatched_typed() -> void:
	var net: NetClient = autofree(NetClient.new())
	watch_signals(net)
	var all := Proto.Quests.new()
	all.quests = _states([_state("test_den", 1, 2)])
	all.quest_points = 4
	var changed := Proto.QuestChanged.new()
	changed.quest = _state("test_den", 2)
	var done := Proto.QuestComplete.new()
	done.quest_id = "test_den"
	done.quest_points = 5
	done.bank = true
	var note := Proto.QuestMessage.new()
	note.note = Proto.QuestNote.NOTHING_HAPPENS
	assert_true(net.handle_frame(Proto.encode(all) + Proto.encode(changed) + Proto.encode(done) + Proto.encode(note), 0.0))
	var a: Proto.Quests = get_signal_parameters(net, "quests_received")[0]
	assert_eq([a.quests[0].quest_id, a.quests[0].stage, a.quests[0].progress, a.quest_points], ["test_den", 1, 2, 4])
	var c: Proto.QuestChanged = get_signal_parameters(net, "quest_changed")[0]
	assert_eq(c.quest.stage, 2)
	var d: Proto.QuestComplete = get_signal_parameters(net, "quest_completed")[0]
	assert_eq([d.quest_id, d.quest_points, d.bank, d.ground], ["test_den", 5, true, false])
	assert_signal_emit_count(net, "quest_message", 1)


func test_the_game_screen_puts_quests_together() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	g.quests.catalog = catalog
	var all := Proto.Quests.new()
	all.quests = _states([_state("test_den", 1, 1)])
	all.quest_points = 0
	g._on_quests(all)
	var panel := g.quest_panel()
	assert_false(panel.visible, "the journal starts closed")
	g.toggle_quests(true)
	assert_true(panel.visible)
	assert_false(g.skills_panel().visible, "one tab at a time")
	panel.select("test_den")
	assert_string_contains(panel.journal_text(), "(1/3)")
	# A kill counted, then a new quest started.
	var changed := Proto.QuestChanged.new()
	changed.quest = _state("test_den", 1, 2)
	g._on_quest_changed(changed)
	assert_string_contains(panel.journal_text(), "(2/3)")
	changed.quest = _state("test_premium", 1)
	g._on_quest_changed(changed)
	assert_string_contains(g.chat_box().shown_text(), "You've started a new quest: Test premium.")
	# Done: the points, the message with the rewards, and a chat line.
	changed.quest = _state("test_den", PlayerQuests.DONE)
	g._on_quest_changed(changed)
	var done := Proto.QuestComplete.new()
	done.quest_id = "test_den"
	done.quest_points = 1
	g._on_quest_completed(done)
	assert_eq(panel.points_text(), "Quest points: 1")
	assert_eq(panel.listed(PlayerQuests.Status.COMPLETE), PackedStringArray(["test_den"]))
	assert_true(g.quest_complete_box.visible)
	assert_string_contains(g.quest_complete_box.text(), "200 Crafting XP")
	assert_string_contains(g.quest_complete_box.text(), "Shell necklace")
	assert_string_contains(g.chat_box().shown_text(), "Quest complete: Test den! Quest points: 1.")
	# Dialogue couldn't start a quest: why, in the chat box.
	var why := Proto.QuestMessage.new()
	why.note = Proto.QuestNote.NEEDS_LEVEL
	why.quest_id = "test_errand"
	why.skill = "lumberjacking"
	why.level = 5
	g._on_quest_message(why)
	assert_string_contains(g.chat_box().shown_text(), "You need level 5 %s to start Test [errand]." % g.skill_name("lumberjacking"))
	g.toggle_quests(false)
	assert_false(panel.visible)


func test_quest_messages_say_why() -> void:
	var m := Proto.QuestMessage.new()
	var skill_name := func(id: String) -> String: return id.capitalize()
	assert_eq(ChatLog.quest_text(m, catalog, skill_name), "Nothing interesting happens.")
	m.quest_id = "test_errand"
	for c: Array in [
		[Proto.QuestNote.ALREADY_STARTED, "You've already started Test [errand]."],
		[Proto.QuestNote.NEEDS_PREMIUM, "You need Premium to start Test [errand]."],
		[Proto.QuestNote.NEEDS_QUEST, "You need to finish Test den before starting Test [errand]."],
		[Proto.QuestNote.NEEDS_LEVEL, "You need level 5 Lumberjacking to start Test [errand]."],
	]:
		m.note = c[0] as Proto.QuestNote
		m.need = "test_den"
		m.skill = "lumberjacking"
		m.level = 5
		assert_eq(ChatLog.quest_text(m, catalog, skill_name), c[1] as String)
