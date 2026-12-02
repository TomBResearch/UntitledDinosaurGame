extends GutTest
## Items in the client: the catalog from data/items.json, your inventory and equipment as the
## server sends them, the panels and their menus, refusals in the chat box, and what players are
## drawn wearing. The client decides nothing: every action becomes an intent.

const INVENTORY := preload("res://ui/inventory/inventory_panel.tscn")
const EQUIPMENT := preload("res://ui/equipment/equipment_panel.tscn")
const PLAYER := preload("res://entities/player/player_view.tscn")
const CAVEMAN := preload("res://entities/player/caveman.tscn")
const GAME := preload("res://screens/game/game.tscn")


func _inv(pairs: Array) -> Proto.InventoryChanged:
	var m := Proto.InventoryChanged.new()
	for p: Array in pairs:
		var s := Proto.InventorySlot.new()
		s.slot = p[0]
		s.item_id = p[1]
		s.qty = p[2]
		m.slots.append(s)
	return m


func _equip(pairs: Array) -> Proto.EquipmentChanged:
	var m := Proto.EquipmentChanged.new()
	for p: Array in pairs:
		var s := Proto.EquipmentSlot.new()
		s.slot = p[0]
		s.item_id = p[1]
		s.qty = p[2]
		m.slots.append(s)
	return m


func test_the_catalog_reads_the_item_data() -> void:
	var c := ItemCatalog.shared()
	assert_true(c.has("pelt_loincloth"))
	assert_eq(c.name_of("pelt_loincloth"), "Pelt loincloth")
	assert_ne(c.examine_of("pelt_loincloth"), "")
	assert_eq(c.options_of("pelt_loincloth"), ["equip", "drop", "examine"] as Array[String])
	assert_true(c.is_stackable("shells"))
	assert_false(c.is_stackable("pelt_loincloth"))
	assert_eq(c.starting_worn, ["pelt_loincloth"] as Array[String])
	assert_eq(c.skill_name("defence"), "Defence")
	assert_eq(c.name_of("from_the_future"), "from_the_future", "an unknown item shows its id")
	assert_eq(ItemCatalog.SLOT_IDS.size(), PlayerItems.EQUIPMENT_SIZE)
	assert_eq(ItemCatalog.SLOT_IDS[Proto.EquipSlot.MAIN_HAND], "main_hand")


func test_player_items_follow_the_changed_slots() -> void:
	var items := PlayerItems.new()
	watch_signals(items)
	items.apply_inventory(_inv([[0, "shells", 500], [7, "pelt_loincloth", 1]]))
	items.apply_inventory(_inv([[0, "", 0], [3, "shells", 500]]))
	assert_eq(items.inventory_ids[0], "")
	assert_eq(items.inventory_ids[3], "shells")
	assert_eq(items.inventory_qty[3], 500)
	assert_eq(items.inventory_ids[7], "pelt_loincloth", "slots not in a change stay as they were")
	items.apply_equipment(_equip([[Proto.EquipSlot.LEGS, "pelt_loincloth", 1]]))
	assert_eq(items.equipment_ids[Proto.EquipSlot.LEGS], "pelt_loincloth")
	assert_signal_emit_count(items, "changed", 3)
	items.clear()
	assert_eq(items.inventory_ids[3], "")
	assert_eq(items.equipment_ids[Proto.EquipSlot.LEGS], "")


func test_item_messages_are_dispatched_typed() -> void:
	var net: NetClient = autofree(NetClient.new())
	watch_signals(net)
	var refused := Proto.ItemRefused.new()
	refused.reason = Proto.ItemRefusal.NO_ROOM
	var worn := Proto.WornChanged.new()
	worn.entity = 5
	worn.worn = ["pelt_loincloth"]
	var w := Proto.Writer.new()
	for m: Proto.Message in [_inv([[0, "shells", 1]]), _equip([[4, "pelt_loincloth", 1]]), refused, worn]:
		assert_true(Proto.encode_into(w, m))
	assert_true(net.handle_frame(w.buf, 0.0))
	var inv: Proto.InventoryChanged = get_signal_parameters(net, "inventory_changed", 0)[0]
	assert_eq(inv.slots[0].item_id, "shells")
	var eq: Proto.EquipmentChanged = get_signal_parameters(net, "equipment_changed", 0)[0]
	assert_eq(eq.slots[0].slot, Proto.EquipSlot.LEGS)
	var r: Proto.ItemRefused = get_signal_parameters(net, "item_refused", 0)[0]
	assert_eq(r.reason, Proto.ItemRefusal.NO_ROOM)
	var wc: Proto.WornChanged = get_signal_parameters(net, "worn_changed", 0)[0]
	assert_eq(wc.worn, ["pelt_loincloth"] as Array[String])


func _inventory_panel() -> Array:
	var panel: InventoryPanel = INVENTORY.instantiate()
	add_child_autofree(panel)
	var items := PlayerItems.new()
	panel.bind(items, ItemCatalog.shared())
	items.apply_inventory(_inv([[0, "pelt_loincloth", 1], [4, "shells", 123456]]))
	watch_signals(panel)
	return [panel, items]


func test_the_inventory_panel_draws_the_slots() -> void:
	var panel: InventoryPanel = _inventory_panel()[0]
	assert_eq(panel.slot_view(0).shown_name(), "Pelt loincloth")
	assert_eq(panel.slot_view(0).shown_quantity(), "", "no quantity on an unstackable item")
	assert_eq(panel.slot_view(4).shown_name(), "Shells")
	assert_eq(panel.slot_view(4).shown_quantity(), "123K")
	assert_true(panel.slot_view(1).is_empty())
	assert_eq(ItemSlotView.quantity_text(99_999), "99999")
	assert_eq(ItemSlotView.quantity_text(25_000_000), "25M")


func test_inventory_menus_come_from_the_item_data() -> void:
	var panel: InventoryPanel = _inventory_panel()[0]
	assert_eq(panel.menu_labels(0, "pelt_loincloth"),
		PackedStringArray(["Equip Pelt loincloth", "Drop Pelt loincloth", "Examine Pelt loincloth", "Cancel"]))
	assert_eq(panel.menu_labels(4, "shells"), PackedStringArray(["Drop Shells", "Examine Shells", "Cancel"]))
	panel.choose(4, "shells", "drop")
	assert_signal_emitted_with_parameters(panel, "action_requested", [Proto.ItemContainer.INVENTORY, 4, "shells", "drop"])
	panel.choose(4, "shells", "examine")
	assert_signal_emitted_with_parameters(panel, "examine_requested", ["shells"])


func test_a_left_click_does_the_first_option_but_never_drops() -> void:
	var panel: InventoryPanel = _inventory_panel()[0]
	var click := InputEventMouseButton.new()
	click.button_index = MOUSE_BUTTON_LEFT
	click.pressed = false
	panel.slot_view(0)._gui_input(click)
	assert_signal_emitted_with_parameters(panel, "action_requested", [Proto.ItemContainer.INVENTORY, 0, "pelt_loincloth", "equip"])
	panel.slot_view(4)._gui_input(click)
	assert_signal_emit_count(panel, "action_requested", 1, "shells' first option is drop")
	assert_signal_emitted_with_parameters(panel, "examine_requested", ["shells"])
	panel.slot_view(9)._gui_input(click)
	assert_signal_emit_count(panel, "action_requested", 1, "an empty slot does nothing")


func test_dragging_an_item_asks_to_move_it() -> void:
	var panel: InventoryPanel = _inventory_panel()[0]
	var data: Dictionary = panel.slot_view(4).drag_data()
	assert_eq(data, {"item_slot": 4})
	assert_true(panel.slot_view(20)._can_drop_data(Vector2.ZERO, data))
	panel.slot_view(20)._drop_data(Vector2.ZERO, data)
	assert_signal_emitted_with_parameters(panel, "move_requested", [4, 20])
	var nothing: Variant = panel.slot_view(1).drag_data()
	assert_true(nothing == null, "nothing to drag from an empty slot")


func test_the_equipment_panel_shows_what_you_wear() -> void:
	var panel: EquipmentPanel = EQUIPMENT.instantiate()
	add_child_autofree(panel)
	var items := PlayerItems.new()
	panel.bind(items, ItemCatalog.shared())
	items.apply_equipment(_equip([[Proto.EquipSlot.LEGS, "pelt_loincloth", 1]]))
	watch_signals(panel)
	assert_eq(panel.slot_view(Proto.EquipSlot.LEGS).shown_name(), "Pelt loincloth")
	assert_eq(panel.slot_view(Proto.EquipSlot.MAIN_HAND).shown_name(), "Main hand", "an empty slot shows its name")
	assert_eq(panel.menu_labels(Proto.EquipSlot.LEGS, "pelt_loincloth"),
		PackedStringArray(["Remove Pelt loincloth", "Examine Pelt loincloth", "Cancel"]))
	panel.activate(Proto.EquipSlot.LEGS, "pelt_loincloth")
	assert_signal_emitted_with_parameters(panel, "action_requested",
		[Proto.ItemContainer.EQUIPMENT, Proto.EquipSlot.LEGS, "pelt_loincloth", "remove"])


func test_refusals_are_explained() -> void:
	var c := ItemCatalog.shared()
	var m := Proto.ItemRefused.new()
	m.reason = Proto.ItemRefusal.LEVEL_TOO_LOW
	m.skill = "strength"
	m.level = 20
	assert_eq(ChatLog.item_refused_text(m, c), "You need level 20 Strength to wear that.")
	m.reason = Proto.ItemRefusal.NO_ROOM
	assert_eq(ChatLog.item_refused_text(m, c), "You don't have enough inventory space.")
	m.reason = Proto.ItemRefusal.BANK_FULL
	assert_eq(ChatLog.item_refused_text(m, c), "You don't have enough room in your bank.")
	m.reason = Proto.ItemRefusal.CANT_REACH
	assert_eq(ChatLog.item_refused_text(m, c), "You can't reach that.")
	m.reason = Proto.ItemRefusal.GONE
	assert_eq(ChatLog.item_refused_text(m, c), "Too late, it's gone.")


func test_the_game_screen_shows_refusals_and_examine_text() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var chat: ChatBox = g.get_node("Hud/ChatBox")
	var inv: InventoryPanel = g.get_node("Hud/Items/InventoryPanel")
	g.items.apply_inventory(_inv([[2, "shells", 5]]))
	assert_eq(inv.slot_view(2).shown_name(), "Shells", "the HUD's panel draws the game's items")
	inv.choose(2, "shells", "examine")
	assert_string_contains(chat.shown_text(), ItemCatalog.shared().examine_of("shells"))


func test_the_tabs_show_one_panel_at_a_time() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var inv: Control = g.get_node("Hud/Items/InventoryPanel")
	var eq: Control = g.get_node("Hud/Items/EquipmentPanel")
	var sk: Control = g.get_node("Hud/Items/SkillsPanel")
	var inv_tab: Button = g.get_node("Hud/Items/Tabs/Inventory")
	var eq_tab: Button = g.get_node("Hud/Items/Tabs/Equipment")
	var sk_tab: Button = g.get_node("Hud/Items/Tabs/Skills")
	assert_true(inv.visible)
	assert_false(eq.visible)
	assert_false(sk.visible)
	eq_tab.button_pressed = true
	assert_false(inv.visible)
	assert_true(eq.visible)
	assert_false(inv_tab.button_pressed)
	sk_tab.button_pressed = true
	assert_true(sk.visible)
	assert_false(eq.visible)
	assert_false(eq_tab.button_pressed)
	sk_tab.button_pressed = false
	assert_false(sk.visible, "pressing the open tab closes it")
	assert_false(inv.visible or eq.visible)


func test_the_caveman_wears_what_he_is_told() -> void:
	var model: CavemanModel = CAVEMAN.instantiate()
	add_child_autofree(model)
	assert_eq(model.gear_showing(), ["pelt_loincloth"] as Array[String], "a new character's starting kit")
	model.apply_worn([])
	assert_eq(model.gear_showing(), [] as Array[String])
	model.apply_worn(["pelt_loincloth", "not_drawn_yet"])
	assert_eq(model.gear_showing(), ["pelt_loincloth"] as Array[String])


func test_other_players_are_drawn_in_their_gear() -> void:
	var enter := Proto.EntityEnter.new()
	enter.entity = 3
	enter.kind = Proto.EntityKind.PLAYER
	enter.name = "Ugg"
	enter.worn = []
	var view: PlayerView = PLAYER.instantiate()
	view.setup(enter, 20, false)
	add_child_autofree(view)
	assert_eq(view.model().gear_showing(), [] as Array[String], "worn before ready")
	view.apply_worn(["pelt_loincloth"])
	assert_eq(view.model().gear_showing(), ["pelt_loincloth"] as Array[String])
