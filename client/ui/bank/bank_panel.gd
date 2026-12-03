class_name BankPanel
extends PanelContainer
## Your bank while it's open (docs/design/items-and-bank.md, "Bank"): a scrollable grid of every
## item in it, the amount buttons (1, 5, 10, X, All), and Deposit inventory and Deposit worn. A
## left click on a bank item withdraws the chosen amount; a right click offers every amount and
## Examine. While it's open, inventory items are deposited the same way (the game screen asks
## amount() and deposit_options()). Nothing changes until the server answers.

## Take amount of the item in a bank slot (PlayerBank.ALL for all of it).
signal withdraw_requested(slot: int, item_id: String, amount: int)
## Put the whole inventory (Proto.ItemContainer.INVENTORY) or everything worn into the bank.
signal deposit_all_requested(container: Proto.ItemContainer)
signal examine_requested(item_id: String)
## The player closed the panel.
signal close_requested

const COLUMNS := 8
const AMOUNTS: PackedStringArray = ["1", "5", "10", "x", "all"]
const EXAMINE := "examine"

var bank: PlayerBank = null
var catalog: ItemCatalog = null
## The amount button that's down: "1", "5", "10", "x" or "all".
var mode: String = "1"
## The last amount typed for X (0 until one is).
var x_amount: int = 0

var _views: Array[ItemSlotView] = []
var _menu := ContextMenu.new()
var _entries: Array[Array] = []
var _buttons: Dictionary[String, Button] = {}

@onready var _grid: GridContainer = $Box/Scroll/Grid
@onready var _used: Label = $Box/Header/Used
@onready var _x_edit: LineEdit = $Box/Amounts/XEdit


func _ready() -> void:
	_grid.columns = COLUMNS
	_menu.id_pressed.connect(_on_menu_id)
	add_child(_menu)
	var group := ButtonGroup.new()
	for a in AMOUNTS:
		var b: Button = get_node("Box/Amounts/Amount_%s" % a)
		b.button_group = group
		b.toggled.connect(func(on: bool) -> void:
			if on:
				_choose_mode(a))
		_buttons[a] = b
	_buttons[mode].set_pressed_no_signal(true)
	_x_edit.text_submitted.connect(_on_x_submitted)
	($Box/Header/Close as Button).pressed.connect(func() -> void: close_requested.emit())
	($Box/Deposit/Inventory as Button).pressed.connect(func() -> void:
		deposit_all_requested.emit(Proto.ItemContainer.INVENTORY))
	($Box/Deposit/Worn as Button).pressed.connect(func() -> void:
		deposit_all_requested.emit(Proto.ItemContainer.EQUIPMENT))


## Starts drawing a bank with names from catalog.
func bind(player_bank: PlayerBank, item_catalog: ItemCatalog) -> void:
	bank = player_bank
	catalog = item_catalog
	bank.changed.connect(refresh)
	refresh()


## Redraws every filled slot (the bank has no gaps, so the grid shows exactly those).
func refresh() -> void:
	if bank == null or _grid == null:
		return
	var used := bank.used()
	while _views.size() < used:
		var v := ItemSlotView.new()
		v.slot = _views.size()
		v.activated.connect(func(s: int) -> void: withdraw(s, _views[s].item_id, amount()))
		v.menu_requested.connect(func(s: int, at: Vector2) -> void: open_menu(s, _views[s].item_id, at))
		_grid.add_child(v)
		_views.append(v)
	for i in _views.size():
		var shown := i < used
		_views[i].visible = shown
		if shown:
			_views[i].show_item(bank.ids[i], bank.qty[i], catalog)
	_used.text = "%d / %d" % [used, PlayerBank.SIZE]


## The amount the buttons say: 1, 5, 10, the last X, or PlayerBank.ALL.
func amount() -> int:
	return amount_of(mode, x_amount)


## An amount button's amount, given the last X.
static func amount_of(button: String, x: int) -> int:
	match button:
		"x":
			return maxi(x, 1)
		"all":
			return PlayerBank.ALL
	return button.to_int()


## The right-click options for a bank item, in menu order: "withdraw_1" ... "withdraw_all", examine.
func options_for(_slot: int, _item_id: String) -> Array[String]:
	return _with_amounts("withdraw")


## The options inventory items get while the bank is open.
func deposit_options() -> Array[String]:
	return _with_amounts("deposit")


func _with_amounts(verb: String) -> Array[String]:
	var out: Array[String] = []
	for a in AMOUNTS:
		if a != "x" or x_amount > 0:
			out.append("%s_%s" % [verb, a])
	out.append(EXAMINE)
	return out


## A menu label: "Withdraw-5 Shells", "Deposit-All Flint", "Examine Shells".
func label_for(option: String, item_id: String) -> String:
	var parts := option.split("_")
	if parts.size() != 2:
		return "%s %s" % [ItemCatalog.option_label(option), catalog.name_of(item_id)]
	var n := "All" if parts[1] == "all" else str(amount_of(parts[1], x_amount))
	return "%s-%s %s" % [parts[0].capitalize(), n, catalog.name_of(item_id)]


## The amount a "withdraw_5"-style option asks for.
func amount_for(option: String) -> int:
	var parts := option.split("_")
	return amount_of(parts[1], x_amount) if parts.size() == 2 else 0


func withdraw(slot: int, item_id: String, n: int) -> void:
	if item_id != "":
		withdraw_requested.emit(slot, item_id, n)


func menu_labels(slot: int, item_id: String) -> PackedStringArray:
	var out := PackedStringArray()
	for o in options_for(slot, item_id):
		out.append(label_for(o, item_id))
	out.append("Cancel")
	return out


func open_menu(slot: int, item_id: String, at: Vector2) -> void:
	_menu.clear()
	_entries.clear()
	var opts := options_for(slot, item_id)
	var labels := menu_labels(slot, item_id)
	for i in labels.size():
		_menu.add_item(labels[i], i)
		_entries.append([slot, item_id, opts[i]] if i < opts.size() else [])
	_menu.reset_size()
	_menu.popup(Rect2i(Vector2i(at), Vector2i.ZERO))


## Does a bank item's menu option.
func choose(slot: int, item_id: String, option: String) -> void:
	if option == EXAMINE:
		examine_requested.emit(item_id)
	else:
		withdraw(slot, item_id, amount_for(option))


func slot_view(i: int) -> ItemSlotView:
	return _views[i]


func shown_count() -> int:
	var n := 0
	for v in _views:
		if v.visible:
			n += 1
	return n


func _choose_mode(a: String) -> void:
	if a == "x":
		_x_edit.visible = true
		_x_edit.text = str(x_amount) if x_amount > 0 else ""
		_x_edit.grab_focus()
		if x_amount == 0:
			return # the mode changes once an amount is typed
	mode = a


## The amount typed for X: a whole number from 1 up.
func set_x(n: int) -> void:
	x_amount = clampi(n, 1, PlayerBank.ALL)
	mode = "x"
	_buttons["x"].set_pressed_no_signal(true)
	_x_edit.visible = false


func _on_x_submitted(text: String) -> void:
	var t := text.strip_edges()
	if t.is_valid_int() and t.to_int() > 0:
		set_x(t.to_int())
	else:
		_x_edit.visible = false
		_buttons[mode].set_pressed_no_signal(true)


func _on_menu_id(id: int) -> void:
	if id < 0 or id >= _entries.size() or _entries[id].is_empty():
		return
	var e: Array = _entries[id]
	var slot: int = e[0]
	var item_id: String = e[1]
	var option: String = e[2]
	choose(slot, item_id, option)
