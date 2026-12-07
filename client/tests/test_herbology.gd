extends GutTest
## Herbology on the client: the herb patch's look, the brewing pot and tonic data, the chat wording,
## boosts in PlayerSkills and the skills panel, and the game screen sending drink and showing boosts
## and their time left. The server decides everything; these only check what's shown and sent.

const GAME := preload("res://screens/game/game.tscn")
## A welcome to test_greybox as entity 1048577 (the same frame test_cooking.gd uses).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"
const PATCH := 9


class FakeNet:
	extends NetClient
	var actions: Array[Array] = []

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK

	func send_item_action(container: Proto.ItemContainer, slot: int, item_id: String, option: Proto.ItemOption) -> void:
		actions.append([container, slot, item_id, option])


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


func _boost(skill: int, amount: int, ends_tick: int) -> Proto.Boost:
	var b := Proto.Boost.new()
	b.skill = skill
	b.amount = amount
	b.ends_tick = ends_tick
	return b


func _boosts(list: Array[Proto.Boost]) -> Proto.Boosts:
	var m := Proto.Boosts.new()
	m.boosts = list
	return m


func test_the_catalogs_read_the_herbology_data() -> void:
	var r := RecipeCatalog.shared()
	assert_eq(r.station_id(Proto.StationKind.BREWING_POT), "brewing_pot")
	assert_eq(r.station_menu_labels(Proto.StationKind.BREWING_POT)[0], "Brew Brewing pot")
	assert_ne(r.station_examine(Proto.StationKind.BREWING_POT), "")
	assert_eq(r.action_of("strength_tonic"), "Brew")
	assert_eq(r.skill_of("battle_tonic"), "herbology")
	assert_eq(r.level_of("defence_tonic"), 10)
	var n := NodeCatalog.shared()
	assert_eq(n.shape_of("horsetail_patch"), "herb_patch")
	assert_eq(n.menu_labels("magnolia_bush")[0], "Pick Magnolia bush")
	var items := ItemCatalog.shared()
	assert_eq(items.options_of("horsetail")[0], "use", "a left click on a herb picks it to use")
	assert_eq(items.options_of("strength_tonic")[0], "drink", "a left click on a tonic drinks it")
	assert_eq(ItemCatalog.option_label("drink"), "Drink")


func test_the_greybox_has_a_brewing_pot() -> void:
	var region: Node = autofree((load("res://regions/test_greybox/region.tscn") as PackedScene).instantiate())
	var pots := StationMarker.all_in(region, "brewing_pot")
	assert_eq(pots.size(), 1)
	assert_not_null(pots[0].get_node_or_null("Click"), "the pot can be clicked")


func test_a_herb_patch_is_picked_down_to_a_stub() -> void:
	var m := Proto.EntityEnter.new()
	m.entity = PATCH
	m.kind = Proto.EntityKind.RESOURCE_NODE
	m.type_id = "horsetail_patch"
	var v: ResourceNodeView = autofree(ResourceNodeView.new())
	v.setup(m, NodeCatalog.shared())
	add_child(v)
	var body := v.get_node("Body") as MeshInstance3D
	var full := body.get_aabb().size.y
	assert_eq(ResourceNodeView.entity_of(v.get_node("Click")), PATCH)
	v.set_depleted(true)
	assert_lt(body.get_aabb().size.y, full, "picked down to a stub")
	v.set_depleted(false)
	assert_almost_eq(body.get_aabb().size.y, full, 0.001, "grown back")


func test_brew_drink_and_boost_messages_are_worded_from_the_data() -> void:
	var items := ItemCatalog.shared()
	var made := Proto.MakeMessage.new()
	made.recipe = "strength_tonic"
	made.note = Proto.MakeNote.MADE
	assert_eq(ChatLog.make_text(made, RecipeCatalog.shared(), items), "You brew a strength tonic.")
	var d := Proto.Drank.new()
	d.item_id = "battle_tonic"
	assert_eq(ChatLog.drank_text(d, items), "You drink the battle tonic.")
	var skills := PlayerSkills.load_default()
	var b := Proto.BoostMessage.new()
	b.note = Proto.BoostNote.WORN_OFF
	b.skill = skills.ids.find("defence")
	assert_eq(ChatLog.boost_text(b, skills.names), "Your Defence boost has worn off.")
	b.note = Proto.BoostNote.ALREADY_STRONGER
	b.item_id = "strength_tonic"
	assert_eq(ChatLog.boost_text(b, skills.names), "You already feel stronger than that.")


func test_player_skills_keep_boosts_and_their_time_left() -> void:
	var s := PlayerSkills.load_default()
	s.tick_hz = 20
	var str_i := s.ids.find("strength")
	var def_i := s.ids.find("defence")
	s.set_boosts([_boost(str_i, 2, 6000), _boost(def_i, 3, 1200)] as Array[Proto.Boost])
	assert_eq(s.boost(str_i), 2)
	assert_eq(s.boosted_level(str_i), 3)
	assert_eq(s.boosted_skills(), PackedInt32Array([str_i, def_i]))
	assert_eq(s.time_left(str_i, 0.0), "5:00")
	assert_eq(s.time_left(str_i, 5999.5), "0:01")
	assert_eq(s.time_left(def_i, 2000.0), "0:00", "never below zero")
	assert_eq(s.boosts_text(0.0), "Strength +2 5:00   Defence +3 1:00")
	assert_string_contains(s.describe(str_i, 0.0), "Boosted to 3 (+2): 5:00 left")
	s.set_boosts([] as Array[Proto.Boost])
	assert_eq(s.boost(str_i), 0)
	assert_eq(s.boosts_text(0.0), "")
	assert_false(s.describe(str_i).contains("Boosted"))


func test_the_skills_panel_shows_a_boosted_level_over_the_real_one() -> void:
	var panel: SkillsPanel = autofree((load("res://ui/skills/skills_panel.tscn") as PackedScene).instantiate())
	add_child(panel)
	var s := PlayerSkills.load_default()
	panel.bind(s)
	var str_i := s.ids.find("strength")
	assert_eq(panel.level_text(str_i), "1")
	s.set_boosts([_boost(str_i, 2, 6000)] as Array[Proto.Boost])
	assert_eq(panel.level_text(str_i), "3/1")
	assert_string_contains(panel.tooltip_of(str_i), "Boosted to 3")
	s.set_boosts([] as Array[Proto.Boost])
	assert_eq(panel.level_text(str_i), "1")


func test_the_game_screen_drinks_and_shows_boosts() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	var chat: ChatBox = g.get_node("Hud/ChatBox")
	assert_eq(g.boosts_text(), "", "no boosts on joining")
	g._on_item_action(Proto.ItemContainer.INVENTORY, 3, "strength_tonic", "drink")
	assert_eq(net.actions, [[Proto.ItemContainer.INVENTORY, 3, "strength_tonic", Proto.ItemOption.DRINK]])
	var d := Proto.Drank.new()
	d.item_id = "strength_tonic"
	var str_i := g.skills.ids.find("strength")
	var ends := int(net.server_tick_now()) + 6000
	net.handle_frame(_frame([d, _boosts([_boost(str_i, 2, ends)] as Array[Proto.Boost])]), NetClient.now_ms())
	assert_string_contains(chat.shown_text(), "You drink the strength tonic.")
	assert_string_starts_with(g.boosts_text(), "Strength +2 ")
	assert_eq(g.skills_panel().level_text(str_i), "3/1")
	var off := Proto.BoostMessage.new()
	off.note = Proto.BoostNote.WORN_OFF
	off.skill = str_i
	net.handle_frame(_frame([off, _boosts([] as Array[Proto.Boost])]), NetClient.now_ms())
	assert_string_contains(chat.shown_text(), "Your Strength boost has worn off.")
	assert_eq(g.boosts_text(), "")
	assert_eq(g.skills_panel().level_text(str_i), "1")
