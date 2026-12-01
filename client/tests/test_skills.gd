extends GutTest
## XP and levels in the client: PlayerSkills from data/, the skills panel, XP drops, the level-up
## line in chat, and the game screen putting them together from the server's messages.

const PANEL := preload("res://ui/skills/skills_panel.tscn")
const GAME := preload("res://screens/game/game.tscn")

var skills: PlayerSkills


func before_each() -> void:
	skills = PlayerSkills.load_default()


func _index(id: String) -> int:
	var i := skills.ids.find(id)
	assert_ne(i, -1, "no skill %s" % id)
	return i


func _xp_list(values: Dictionary) -> Array[int]:
	var out: Array[int] = []
	for i in skills.count():
		var v: int = values.get(skills.ids[i], 0)
		out.append(v)
	return out


func test_skills_come_from_data_in_order() -> void:
	assert_eq(skills.count(), 14, "docs/design/skills.md")
	assert_eq(skills.ids[0], "strength")
	assert_eq(skills.names[_index("weaponcrafting")], "Weapon-Crafting")
	assert_eq(skills.groups[_index("hunting")], "other")
	for i in skills.count():
		assert_eq(skills.level(i), 1, "everyone starts at level 1")
	assert_eq(skills.total_level(), 14)


func test_levels_progress_and_hover_text() -> void:
	var lj := _index("lumberjacking")
	skills.set_all(_xp_list({"lumberjacking": 1805, "cooking": 200000000}))
	assert_eq(skills.level(lj), 10)
	assert_eq(skills.next_level_xp(lj), 2173)
	assert_almost_eq(skills.progress(lj), 0.0, 0.0001)
	assert_eq(skills.describe(lj), "Lumberjacking\nXP: 1,805\nLevel 11 at: 2,173\nXP to go: 368")
	var cooking := _index("cooking")
	assert_eq(skills.level(cooking), 100, "levels stop at 100")
	assert_eq(skills.next_level_xp(cooking), 0)
	assert_eq(skills.progress(cooking), 1.0)
	assert_eq(skills.describe(cooking), "Cooking\nXP: 200,000,000\nMaximum level")
	assert_eq(skills.total_level(), 10 + 100 + 12)
	skills.set_xp(lj, 1989)  # halfway from 1,805 to 2,173
	assert_almost_eq(skills.progress(lj), 0.5, 0.0001)


func test_changes_are_signalled() -> void:
	watch_signals(skills)
	skills.set_all(_xp_list({}))
	assert_signal_emitted_with_parameters(skills, "changed", [-1])
	skills.set_xp(3, 75)
	assert_signal_emitted_with_parameters(skills, "changed", [3])
	skills.set_xp(99, 75)
	assert_signal_emit_count(skills, "changed", 2, "an unknown skill is ignored")


func test_group_digits() -> void:
	assert_eq(PlayerSkills.group_digits(0), "0")
	assert_eq(PlayerSkills.group_digits(368), "368")
	assert_eq(PlayerSkills.group_digits(6387165), "6,387,165")
	assert_eq(PlayerSkills.group_digits(200000000), "200,000,000")


func test_the_panel_shows_every_skill_and_the_total() -> void:
	var panel: SkillsPanel = PANEL.instantiate()
	add_child_autofree(panel)
	panel.bind(skills)
	var lj := _index("lumberjacking")
	assert_eq(panel.level_text(lj), "1")
	assert_eq(panel.total_text(), "Total level: 14")
	skills.set_all(_xp_list({"lumberjacking": 1805}))
	assert_eq(panel.level_text(lj), "10")
	assert_eq(panel.tooltip_of(lj), skills.describe(lj))
	assert_eq(panel.total_text(), "Total level: 23")
	skills.set_xp(lj, 6387165)
	assert_eq(panel.level_text(lj), "100", "one skill's change redraws it")
	assert_eq(panel.total_text(), "Total level: 113")


func test_xp_drops_rise_fade_and_go() -> void:
	var drops := XPDrops.new()
	drops.size = Vector2(300, 120)
	add_child_autofree(drops)
	drops.add_drop("Lumberjacking", 25)
	drops.add_drop("Digging", 1500)
	assert_eq(drops.texts(), PackedStringArray(["+25 Lumberjacking XP", "+1,500 Digging XP"]))
	assert_eq(drops.advance(XPDrops.LIFE_S - 0.1), 2, "still showing")
	assert_eq(drops.advance(0.2), 0, "gone after their life")


func test_the_level_up_line() -> void:
	assert_eq(ChatLog.level_up_text("Lumberjacking", 10), "Congratulations! You've reached level 10 in Lumberjacking.")


func test_net_client_dispatches_skill_messages() -> void:
	var net: NetClient = autofree(NetClient.new())
	watch_signals(net)
	var all := Proto.Skills.new()
	all.xp = [0, 75]
	var gained := Proto.XPGained.new()
	gained.skill = 6
	gained.amount = 25
	gained.xp = 1830
	var level := Proto.LevelUp.new()
	level.skill = 6
	level.level = 10
	var frame := Proto.encode(all) + Proto.encode(gained) + Proto.encode(level)
	assert_true(net.handle_frame(frame, 0.0))
	var s: Proto.Skills = get_signal_parameters(net, "skills_received")[0]
	assert_eq(s.xp, [0, 75] as Array[int])
	var g: Proto.XPGained = get_signal_parameters(net, "xp_gained")[0]
	assert_eq([g.skill, g.amount, g.xp], [6, 25, 1830])
	var l: Proto.LevelUp = get_signal_parameters(net, "levelled_up")[0]
	assert_eq([l.skill, l.level], [6, 10])


func test_the_game_screen_shows_xp_and_level_ups() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var lj := g.skills.ids.find("lumberjacking")
	var all := Proto.Skills.new()
	var xp: Array[int] = []
	xp.resize(g.skills.count())
	xp.fill(0)
	xp[lj] = 1780
	all.xp = xp
	g._on_skills(all)
	assert_eq(g.skills_panel().level_text(lj), "9")
	var gained := Proto.XPGained.new()
	gained.skill = lj
	gained.amount = 25
	gained.xp = 1805
	g._on_xp_gained(gained)
	var level := Proto.LevelUp.new()
	level.skill = lj
	level.level = 10
	g._on_level_up(level)
	assert_eq(g.skills_panel().level_text(lj), "10")
	assert_eq(g.xp_drops().texts(), PackedStringArray(["+25 Lumberjacking XP"]))
	assert_string_contains(g.chat_box().shown_text(), "Congratulations! You've reached level 10 in Lumberjacking.")
	assert_false(g.skills_panel().visible, "the panel starts closed")
	g.toggle_skills(true)
	assert_true(g.skills_panel().visible)
	g.toggle_skills(false)
	assert_false(g.skills_panel().visible)
