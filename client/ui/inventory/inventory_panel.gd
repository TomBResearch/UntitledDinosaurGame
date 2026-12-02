class_name InventoryPanel
extends ItemPanel
## Your inventory: 30 slots, five to a row (docs/design/items-and-bank.md). Left click does the
## item's first option, right click opens its menu, and dragging an item onto another slot moves
## it there (swapping with whatever is there). While the bank is open (banking is set), a left
## click deposits the bank panel's amount and the menu offers every amount instead.

## Move the item in slot from to slot to.
signal move_requested(from: int, to: int)

const COLUMNS := 5

## The open bank's panel, or null when the bank is closed.
var banking: BankPanel = null

var _slots: Array[ItemSlotView] = []

@onready var _grid: GridContainer = $Box/Grid


func _ready() -> void:
	super()
	_grid.columns = COLUMNS
	for i in PlayerItems.INVENTORY_SIZE:
		var v := ItemSlotView.new()
		v.slot = i
		v.draggable = true
		v.activated.connect(func(s: int) -> void: activate(s, _slots[s].item_id))
		v.menu_requested.connect(func(s: int, at: Vector2) -> void: open_menu(s, _slots[s].item_id, at))
		v.dropped.connect(func(from: int, to: int) -> void: move_requested.emit(from, to))
		_grid.add_child(v)
		_slots.append(v)


func refresh() -> void:
	if items == null or _slots.is_empty():
		return
	for i in _slots.size():
		var id := items.inventory_ids[i]
		if id == "":
			_slots[i].show_empty("")
		else:
			_slots[i].show_item(id, items.inventory_qty[i], catalog)


func options_for(_slot: int, item_id: String) -> Array[String]:
	if banking != null:
		return banking.deposit_options()
	return catalog.options_of(item_id)


## Left click: deposit while banking (option "deposit_<amount button>"), otherwise as ItemPanel.
func activate(slot: int, item_id: String) -> void:
	if banking != null:
		choose(slot, item_id, "deposit_" + banking.mode)
		return
	super(slot, item_id)


func menu_labels(slot: int, item_id: String) -> PackedStringArray:
	if banking == null:
		return super(slot, item_id)
	var out := PackedStringArray()
	for o in options_for(slot, item_id):
		out.append(banking.label_for(o, item_id))
	out.append("Cancel")
	return out


func slot_view(i: int) -> ItemSlotView:
	return _slots[i]
