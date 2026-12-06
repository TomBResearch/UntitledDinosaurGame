extends GutTest
## Angling, cooking and eating on the client: the recipe catalog, the fishing spot's look, the
## make-X dialogue, the chat wording, and the game screen sending station_use, make and eat and
## showing what comes back. The server decides everything; these only check what's shown and sent.

const GAME := preload("res://screens/game/game.tscn")
## A welcome to test_greybox as entity 1048577 (the same frame test_gathering.gd uses).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"
const SPOT := 7


class FakeNet:
	extends NetClient
	var station_uses: Array[Array] = []
	var makes: Array[Array] = []
	var actions: Array[Array] = []

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK

	func send_station_use(station: Proto.StationKind, index: int, slot: int = 0, item_id: String = "") -> void:
		station_uses.append([station, index, slot, item_id])

	func send_make(recipe: String, count: int) -> void:
		makes.append([recipe, count])

	func send_item_action(container: Proto.ItemContainer, slot: int, item_id: String, option: Proto.ItemOption) -> void:
		actions.append([container, slot, item_id, option])


func _frame(messages: Array) -> PackedByteArray:
	var w := Proto.Writer.new()
	for m: Proto.Message in messages:
		assert_true(Proto.encode_into(w, m))
	return w.buf


func _menu(recipes: Array[String]) -> Proto.MakeMenu:
	var m := Proto.MakeMenu.new()
	m.station = Proto.StationKind.CAMP_FIRE
	m.recipes = recipes
	return m


func _game() -> Array:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var net: FakeNet = autofree(FakeNet.new())
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	return [g, net]


func test_the_catalogs_read_the_recipe_and_angling_data() -> void:
	var r := RecipeCatalog.shared()
	assert_eq(r.station_id(Proto.StationKind.CAMP_FIRE), "camp_fire")
	assert_eq(r.station_menu_labels(Proto.StationKind.CAMP_FIRE), PackedStringArray(["Cook Camp fire", "Examine Camp fire", "Cancel"]))
	assert_ne(r.station_examine(Proto.StationKind.CAMP_FIRE), "")
	assert_eq(r.action_of("lungfish"), "Cook")
	assert_eq(r.skill_of("lungfish"), "cooking")
	assert_eq(r.output_of("lungfish"), "lungfish")
	assert_eq(r.fail_output_of("lungfish"), "burnt_fish")
	assert_eq(r.level_of("coelacanth"), 20)
	var n := NodeCatalog.shared()
	assert_eq(n.shape_of("muddy_shallows"), "fishing_spot")
	assert_eq(n.menu_labels("deep_pool")[0], "Fish Deep pool")
	var items := ItemCatalog.shared()
	assert_eq(items.options_of("raw_lungfish")[0], "use", "a left click on a raw fish picks it to use")
	assert_eq(items.options_of("lungfish")[0], "eat", "a left click on cooked fish eats it")
	assert_eq(ItemCatalog.option_label("eat"), "Eat")


func test_a_fishing_spot_ripples_until_the_fish_move_off() -> void:
	var m := Proto.EntityEnter.new()
	m.entity = SPOT
	m.kind = Proto.EntityKind.RESOURCE_NODE
	m.type_id = "muddy_shallows"
	m.position = Vector3i(2590, -60, 2050)
	var v: ResourceNodeView = autofree(ResourceNodeView.new())
	v.setup(m, NodeCatalog.shared())
	add_child(v)
	var ripple := v.get_node("Ripple") as MeshInstance3D
	assert_true(ripple.visible)
	assert_eq(ResourceNodeView.entity_of(v.get_node("Click")), SPOT)
	v.set_depleted(true)
	assert_false(ripple.visible)
	v.set_depleted(false)
	assert_true(ripple.visible)


## A recipe with several inputs (Weapon-Crafting's shape) lists them under its name, and its message
## takes "a"; a one-fish cooking recipe lists nothing.
func test_the_make_dialogue_lists_several_inputs() -> void:
	var stations := {"stations": [{"id": "camp_fire", "name": "Camp fire"}, {"id": "knapping_stone", "name": "Knapping stone", "action": "Make"}]}
	var file := {"skill": "weaponcrafting", "action": "Make", "recipes": [
		{"id": "pick_club", "station": "knapping_stone", "level": 1, "inputs": [{"item": "logs", "qty": 2}, {"item": "bones", "qty": 1}], "outputs": [{"item": "stone_pick", "qty": 1}]},
		{"id": "two_bones", "station": "knapping_stone", "level": 1, "inputs": [{"item": "bones", "qty": 2}], "outputs": [{"item": "bone_club", "qty": 1}]},
	]}
	var catalog := RecipeCatalog.from_dicts(stations, [file] as Array[Dictionary])
	assert_eq(catalog.kind_of("knapping_stone"), 1)
	assert_eq(catalog.kind_of("nowhere"), -1)
	assert_eq(catalog.inputs_of("pick_club"), [["logs", 2], ["bones", 1]] as Array[Array])
	var d: MakeDialog = autofree(MakeDialog.new())
	add_child(d)
	var menu := _menu(["pick_club", "two_bones"] as Array[String])
	menu.station = Proto.StationKind.KNAPPING_STONE
	d.open(menu, catalog, ItemCatalog.shared(), PlayerSkills.load_default())
	assert_eq(d.inputs_for("pick_club"), "2 × Logs, Bones")
	assert_eq(d.inputs_for("two_bones"), "2 × Bones")
	assert_eq((d.find_child("Row_pick_club", true, false).find_child("Uses", true, false) as Label).text, "2 × Logs, Bones")
	d.open(_menu(["lungfish"] as Array[String]), RecipeCatalog.shared(), ItemCatalog.shared(), PlayerSkills.load_default())
	assert_eq(d.inputs_for("lungfish"), "")
	assert_null(d.find_child("Row_lungfish", true, false).find_child("Uses", true, false))
	var m := Proto.MakeMessage.new()
	m.recipe = "pick_club"
	m.note = Proto.MakeNote.MADE
	assert_eq(ChatLog.make_text(m, catalog, ItemCatalog.shared()), "You make a stone pick.")


## Weapon-Crafting at the knapping stone: its menu, the game screen sending station_use for it, and
## the wording, from the real data.
func test_the_knapping_stone_makes_weapons() -> void:
	var r := RecipeCatalog.shared()
	var stone := Proto.StationKind.KNAPPING_STONE
	assert_eq(r.station_id(stone), "knapping_stone")
	assert_eq(r.station_menu_labels(stone), PackedStringArray(["Make Knapping stone", "Examine Knapping stone", "Cancel"]))
	assert_eq(r.skill_of("flint_spear"), "weaponcrafting")
	assert_eq(r.output_of("flint_spear"), "flint_spear")
	var items := ItemCatalog.shared()
	var m := Proto.MakeMessage.new()
	m.recipe = "flint_spear"
	m.note = Proto.MakeNote.MADE
	assert_eq(ChatLog.make_text(m, r, items), "You make a flint spear.")
	m.recipe = "obsidian_club"
	assert_eq(ChatLog.make_text(m, r, items), "You make an obsidian club.")
	m.note = Proto.MakeNote.LEVEL_TOO_LOW
	m.skill = "weaponcrafting"
	m.level = 55
	assert_eq(ChatLog.make_text(m, r, items), "You need level 55 Weapon-Crafting to make that.")
	var d: MakeDialog = autofree(MakeDialog.new())
	add_child(d)
	var menu := _menu(["flint_spear", "stone_club"] as Array[String])
	menu.station = stone
	d.open(menu, r, items, PlayerSkills.load_default())
	assert_eq(d.label_for("flint_spear"), "Flint spear (level 20 Weapon-Crafting)")
	assert_eq(d.inputs_for("flint_spear"), "2 × Pine logs, Flint")
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	g.choose_station_option(stone, 0, GameScreen.STATION_USE)
	assert_eq(net.station_uses, [[stone, 0, 0, ""]])
	g._on_item_action(Proto.ItemContainer.INVENTORY, 3, "flint", "use")
	g.use_station(stone, 0, Vector3.ZERO, g.use_slot, g.use_item)
	assert_eq(net.station_uses[1], [stone, 0, 3, "flint"])


func test_the_make_dialogue_greys_out_what_you_cant_make_yet() -> void:
	var d: MakeDialog = autofree(MakeDialog.new())
	add_child(d)
	var skills := PlayerSkills.load_default()
	d.open(_menu(["lungfish", "coelacanth"] as Array[String]), RecipeCatalog.shared(), ItemCatalog.shared(), skills)
	watch_signals(d)
	assert_true(d.visible)
	assert_eq(d.label_for("lungfish"), "Lungfish")
	assert_eq(d.label_for("coelacanth"), "Coelacanth (level 20 Cooking)")
	assert_false(d.can_make("coelacanth"))
	assert_true((d.find_child("Row_coelacanth", true, false).get_node("All") as Button).disabled)
	d.press("lungfish", "5")
	assert_signal_emitted_with_parameters(d, "make_requested", ["lungfish", 5])
	assert_false(d.visible, "choosing closes it")
	d.open(_menu(["lungfish"] as Array[String]), RecipeCatalog.shared(), ItemCatalog.shared(), skills)
	d.press("lungfish", "All")
	assert_signal_emitted_with_parameters(d, "make_requested", ["lungfish", MakeDialog.ALL])
	d.open(_menu(["lungfish"] as Array[String]), RecipeCatalog.shared(), ItemCatalog.shared(), skills)
	d.press("lungfish", "X")
	d._on_x_submitted("nope")
	assert_true(d.visible, "X waits for a number")
	d._on_x_submitted("7")
	assert_signal_emitted_with_parameters(d, "make_requested", ["lungfish", 7])


func test_make_and_eat_messages_are_worded_from_the_data() -> void:
	var r := RecipeCatalog.shared()
	var items := ItemCatalog.shared()
	var m := Proto.MakeMessage.new()
	m.recipe = "lungfish"
	m.note = Proto.MakeNote.MADE
	assert_eq(ChatLog.make_text(m, r, items), "You cook the lungfish.")
	m.note = Proto.MakeNote.FAILED
	assert_eq(ChatLog.make_text(m, r, items), "You accidentally burn the lungfish.")
	m.recipe = "coelacanth"
	m.note = Proto.MakeNote.LEVEL_TOO_LOW
	m.skill = "cooking"
	m.level = 20
	assert_eq(ChatLog.make_text(m, r, items), "You need level 20 Cooking to cook that.")
	var a := Proto.Ate.new()
	a.item_id = "lungfish"
	assert_eq(ChatLog.ate_text(a, items), "You eat the lungfish.")
	a.healed = 3
	assert_eq(ChatLog.ate_text(a, items), "You eat the lungfish. It heals 3 hitpoints.")


func test_the_game_screen_cooks_and_eats() -> void:
	var made := _game()
	var g: GameScreen = made[0]
	var net: FakeNet = made[1]
	var chat: ChatBox = g.get_node("Hud/ChatBox")
	# Clicking a fire (or Cook from its menu) sends station_use with no item.
	g.choose_station_option(Proto.StationKind.CAMP_FIRE, 1, GameScreen.STATION_USE)
	assert_eq(net.station_uses, [[Proto.StationKind.CAMP_FIRE, 1, 0, ""]])
	g.choose_station_option(Proto.StationKind.CAMP_FIRE, 0, GameScreen.STATION_EXAMINE)
	assert_string_contains(chat.shown_text(), RecipeCatalog.shared().station_examine(Proto.StationKind.CAMP_FIRE))
	assert_eq(net.station_uses.size(), 1, "examine doesn't ask the server")
	var fire := GameScreen.Picked.new()
	fire.station_kind = Proto.StationKind.CAMP_FIRE
	fire.station = 0
	g.open_world_menu([fire] as Array[GameScreen.Picked], Vector2(50, 50))
	assert_eq(g.world_menu.labels(), PackedStringArray(["Cook Camp fire", "Walk here", "Examine Camp fire", "Cancel"]))
	g.world_menu.hide()
	# Use on a raw fish, then on a fire: station_use with the item.
	g._on_item_action(Proto.ItemContainer.INVENTORY, 4, "raw_lungfish", "use")
	assert_eq(g.use_item, "raw_lungfish")
	assert_eq(net.actions.size(), 0, "use doesn't ask the server")
	g.use_station(Proto.StationKind.CAMP_FIRE, 0, Vector3.ZERO, g.use_slot, g.use_item)
	assert_eq(net.station_uses[1], [Proto.StationKind.CAMP_FIRE, 0, 4, "raw_lungfish"])
	# Use on another item: nothing happens.
	g._on_item_action(Proto.ItemContainer.INVENTORY, 4, "raw_lungfish", "use")
	g._on_item_action(Proto.ItemContainer.INVENTORY, 5, "wooden_fishing_spear", "equip")
	assert_eq(g.use_item, "")
	assert_eq(net.actions.size(), 0)
	assert_string_contains(chat.shown_text(), "Nothing interesting happens.")
	# The menu arrives: the dialogue opens, and choosing sends make.
	net.handle_frame(_frame([_menu(["lungfish"] as Array[String])]), NetClient.now_ms())
	assert_true(g.make_dialog.visible)
	g.make_dialog.press("lungfish", "All")
	assert_eq(net.makes, [["lungfish", MakeDialog.ALL]])
	var burnt := Proto.MakeMessage.new()
	burnt.note = Proto.MakeNote.FAILED
	burnt.recipe = "lungfish"
	net.handle_frame(_frame([burnt]), NetClient.now_ms())
	assert_string_contains(chat.shown_text(), "You accidentally burn the lungfish.")
	# Eat sends item_action eat, and ate is shown.
	g._on_item_action(Proto.ItemContainer.INVENTORY, 6, "lungfish", "eat")
	assert_eq(net.actions, [[Proto.ItemContainer.INVENTORY, 6, "lungfish", Proto.ItemOption.EAT]])
	var ate := Proto.Ate.new()
	ate.item_id = "lungfish"
	ate.healed = 3
	net.handle_frame(_frame([ate]), NetClient.now_ms())
	assert_string_contains(chat.shown_text(), "You eat the lungfish. It heals 3 hitpoints.")
