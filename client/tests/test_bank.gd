extends GutTest
## The bank and ground items in the client: your bank as the server sends it, the bank panel and
## its amounts, depositing from the inventory while it's open, items on the ground and their menu,
## and the messages arriving through NetClient. The client decides nothing: every click becomes an
## intent.

const BANK := preload("res://ui/bank/bank_panel.tscn")
const INVENTORY := preload("res://ui/inventory/inventory_panel.tscn")
const GAME := preload("res://screens/game/game.tscn")


func _slots(pairs: Array) -> Array[Proto.BankSlot]:
	var out: Array[Proto.BankSlot] = []
	for p: Array in pairs:
		var s := Proto.BankSlot.new()
		s.slot = p[0]
		s.item_id = p[1]
		s.qty = p[2]
		out.append(s)
	return out


func _opened(pairs: Array) -> Proto.BankOpened:
	var m := Proto.BankOpened.new()
	m.slots = _slots(pairs)
	return m


func _changed(pairs: Array) -> Proto.BankChanged:
	var m := Proto.BankChanged.new()
	m.slots = _slots(pairs)
	return m


func _ground(entity: int, id: String, qty: int, at: Vector3i) -> Proto.GroundItem:
	var m := Proto.GroundItem.new()
	m.entity = entity
	m.item_id = id
	m.qty = qty
	m.position = at
	return m


func _bank_panel() -> Array:
	var panel: BankPanel = BANK.instantiate()
	add_child_autofree(panel)
	var bank := PlayerBank.new()
	panel.bind(bank, ItemCatalog.shared())
	bank.apply_opened(_opened([[0, "shells", 250], [1, "pelt_loincloth", 1]]))
	watch_signals(panel)
	return [panel, bank]


func test_the_bank_follows_the_server() -> void:
	var bank := PlayerBank.new()
	watch_signals(bank)
	bank.apply_opened(_opened([[0, "shells", 250], [1, "pelt_loincloth", 3]]))
	assert_true(bank.is_open)
	assert_eq(bank.used(), 2)
	assert_signal_emit_count(bank, "opened", 1)
	# Taking the last shells moves the loincloth down a slot.
	bank.apply_changed(_changed([[0, "pelt_loincloth", 3], [1, "", 0]]))
	assert_eq(bank.ids[0], "pelt_loincloth")
	assert_eq(bank.used(), 1)
	bank.close()
	bank.close()
	assert_false(bank.is_open)
	assert_signal_emit_count(bank, "closed", 1)
	# Opening again starts from what the server sends, not what was there.
	bank.apply_opened(_opened([[0, "shells", 5]]))
	assert_eq(bank.used(), 1)
	assert_eq(bank.qty[0], 5)


func test_the_panel_draws_the_bank_and_withdraws_the_chosen_amount() -> void:
	var made := _bank_panel()
	var panel: BankPanel = made[0]
	assert_eq(panel.shown_count(), 2)
	assert_eq(panel.slot_view(0).shown_name(), "Shells")
	assert_eq(panel.slot_view(0).shown_quantity(), "250")
	# A left click withdraws the amount button's amount: 1 to start with.
	panel.slot_view(0).activated.emit(0)
	assert_signal_emitted_with_parameters(panel, "withdraw_requested", [0, "shells", 1])
	(panel.get_node("Box/Amounts/Amount_10") as Button).button_pressed = true
	assert_eq(panel.amount(), 10)
	(panel.get_node("Box/Amounts/Amount_all") as Button).button_pressed = true
	assert_eq(panel.amount(), PlayerBank.ALL)
	panel.withdraw(1, "pelt_loincloth", panel.amount())
	assert_signal_emitted_with_parameters(panel, "withdraw_requested", [1, "pelt_loincloth", PlayerBank.ALL])


func test_the_menu_offers_every_amount_and_x_once_typed() -> void:
	var panel: BankPanel = _bank_panel()[0]
	assert_eq(panel.menu_labels(0, "shells"), PackedStringArray(["Withdraw-1 Shells", "Withdraw-5 Shells",
		"Withdraw-10 Shells", "Withdraw-All Shells", "Examine Shells", "Cancel"]))
	panel.set_x(23)
	assert_eq(panel.mode, "x")
	assert_eq(panel.amount(), 23)
	assert_eq(panel.menu_labels(0, "shells")[3], "Withdraw-23 Shells")
	panel.choose(0, "shells", "withdraw_5")
	assert_signal_emitted_with_parameters(panel, "withdraw_requested", [0, "shells", 5])
	panel.choose(0, "shells", "examine")
	assert_signal_emitted_with_parameters(panel, "examine_requested", ["shells"])


func test_the_deposit_buttons() -> void:
	var panel: BankPanel = _bank_panel()[0]
	(panel.get_node("Box/Deposit/Inventory") as Button).pressed.emit()
	assert_signal_emitted_with_parameters(panel, "deposit_all_requested", [Proto.ItemContainer.INVENTORY])
	(panel.get_node("Box/Deposit/Worn") as Button).pressed.emit()
	assert_signal_emitted_with_parameters(panel, "deposit_all_requested", [Proto.ItemContainer.EQUIPMENT])


func test_while_banking_inventory_clicks_deposit() -> void:
	var bank_panel: BankPanel = _bank_panel()[0]
	var inv: InventoryPanel = INVENTORY.instantiate()
	add_child_autofree(inv)
	var items := PlayerItems.new()
	inv.bind(items, ItemCatalog.shared())
	watch_signals(inv)
	inv.banking = bank_panel
	(bank_panel.get_node("Box/Amounts/Amount_5") as Button).button_pressed = true
	inv.activate(3, "shells")
	assert_signal_emitted_with_parameters(inv, "action_requested",
		[Proto.ItemContainer.INVENTORY, 3, "shells", "deposit_5"])
	assert_eq(inv.menu_labels(3, "shells")[0], "Deposit-1 Shells")
	assert_eq(bank_panel.amount_for("deposit_all"), PlayerBank.ALL)
	# Closed: back to the item's own options.
	inv.banking = null
	assert_eq(inv.menu_labels(3, "shells")[0], "Drop Shells")


func test_ground_items_come_and_go() -> void:
	var layer := GroundItems.new()
	add_child_autofree(layer)
	layer.catalog = ItemCatalog.shared()
	layer.add_item(_ground(7, "shells", 250, Vector3i(-600, 125, 1400)))
	layer.add_item(_ground(8, "pelt_loincloth", 1, Vector3i(0, 0, 0)))
	assert_eq(layer.count(), 2)
	var v := layer.view(7)
	assert_eq(v.position, Vector3(-6.0, 1.25, 14.0))
	assert_eq(v.shown_text(), "Shells (250)")
	assert_eq(layer.view(8).shown_text(), "Pelt loincloth")
	assert_eq(GroundItems.from_collider(v), v, "a click on it finds it")
	layer.remove_item(7)
	assert_null(layer.view(7))
	layer.clear()
	assert_eq(layer.count(), 0)


func test_the_game_screen_opens_and_closes_the_bank() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var inv: InventoryPanel = g.get_node("Hud/Items/InventoryPanel")
	(g.get_node("Hud/Items/Tabs/Skills") as Button).button_pressed = true
	g.bank.apply_opened(_opened([[0, "shells", 9]]))
	assert_true(g.bank_panel().visible)
	assert_true(inv.visible, "the inventory shows beside the bank, to deposit from")
	assert_eq(inv.banking, g.bank_panel())
	g.bank.close()
	assert_false(g.bank_panel().visible)
	assert_null(inv.banking)
	var v := GroundItemView.new()
	v.setup(_ground(3, "shells", 2, Vector3i.ZERO), ItemCatalog.shared())
	autofree(v)
	assert_eq(g.ground_menu_labels(v), PackedStringArray(["Take Shells", "Examine Shells", "Cancel"]))


func test_net_client_passes_bank_and_ground_messages_on() -> void:
	var net: NetClient = autofree(NetClient.new())
	watch_signals(net)
	var frame := PackedByteArray()
	frame.append_array(Proto.encode(_opened([[0, "shells", 3]])))
	frame.append_array(Proto.encode(_changed([[0, "", 0]])))
	frame.append_array(Proto.encode(Proto.BankClosed.new()))
	frame.append_array(Proto.encode(_ground(5, "shells", 3, Vector3i(1, 2, 3))))
	assert_true(net.handle_frame(frame, 0.0))
	assert_signal_emit_count(net, "bank_opened", 1)
	assert_signal_emit_count(net, "bank_changed", 1)
	assert_signal_emit_count(net, "bank_closed", 1)
	assert_signal_emit_count(net, "ground_item_entered", 1)
	var g: Proto.GroundItem = get_signal_parameters(net, "ground_item_entered", 0)[0]
	assert_eq(g.position, Vector3i(1, 2, 3))
