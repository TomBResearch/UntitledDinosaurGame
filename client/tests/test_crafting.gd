extends GutTest
## Crafting on the client: the workbench and its recipes, the new items' names and menus, and the
## workbench marker in the greybox. The server decides everything; these only check what's shown.


func test_the_catalogs_read_the_crafting_data() -> void:
	var r := RecipeCatalog.shared()
	assert_eq(r.station_id(Proto.StationKind.WORKBENCH), "workbench")
	assert_eq(r.station_menu_labels(Proto.StationKind.WORKBENCH)[0], "Craft Workbench")
	assert_ne(r.station_examine(Proto.StationKind.WORKBENCH), "")
	assert_eq(r.action_of("hide_tunic"), "Craft")
	assert_eq(r.skill_of("stone_axe"), "crafting")
	assert_eq(r.level_of("basalt_pick"), 40)
	var items := ItemCatalog.shared()
	assert_eq(items.name_of("stone_axe"), "Stone axe")
	assert_eq(items.name_of("wooden_fishing_spear"), "Wooden fishing spear")
	assert_false(items.has("antler_pick"), "the old starter id is gone")
	for id: String in ["protoceratops_hide", "small_tooth"]:
		assert_eq(items.options_of(id)[0], "use", "%s can be used on the workbench" % id)
	assert_eq(items.options_of("shells")[0], "drop", "shells, the money, keep their menu: click the workbench instead")
	for id: String in ["hide_cap", "shell_ring", "tooth_necklace", "granite_shovel"]:
		assert_eq(items.options_of(id)[0], "equip", "a left click on %s wears it" % id)


func test_the_greybox_has_a_workbench() -> void:
	var region: Node = autofree((load("res://regions/test_greybox/region.tscn") as PackedScene).instantiate())
	var benches := StationMarker.all_in(region, "workbench")
	assert_eq(benches.size(), 1)
	assert_not_null(benches[0].get_node_or_null("Click"), "the workbench can be clicked")


func test_crafting_messages_are_worded_from_the_data() -> void:
	var m := Proto.MakeMessage.new()
	m.recipe = "hide_tunic"
	m.note = Proto.MakeNote.MADE
	assert_eq(ChatLog.make_text(m, RecipeCatalog.shared(), ItemCatalog.shared()), "You craft a hide tunic.")
	m.recipe = "obsidian_axe"
	m.note = Proto.MakeNote.LEVEL_TOO_LOW
	m.level = 50
	m.skill = "crafting"
	assert_eq(ChatLog.make_text(m, RecipeCatalog.shared(), ItemCatalog.shared()), "You need level 50 Crafting to craft that.")
