class_name EquipmentPanel
extends ItemPanel
## What you're wearing: the eleven equipment slots, laid out roughly like a body (head at the top,
## feet at the bottom, hands either side). Left click takes an item off; right click offers Remove
## and Examine. An empty slot shows its name.

const REMOVE := "remove"
## The grid, three wide, by Proto.EquipSlot; -1 is a gap.
const LAYOUT: Array[int] = [
	-1, Proto.EquipSlot.HEAD, -1,
	Proto.EquipSlot.BACK, Proto.EquipSlot.NECK, Proto.EquipSlot.AMMO,
	Proto.EquipSlot.MAIN_HAND, Proto.EquipSlot.BODY, Proto.EquipSlot.OFF_HAND,
	-1, Proto.EquipSlot.LEGS, -1,
	Proto.EquipSlot.HANDS, Proto.EquipSlot.FEET, Proto.EquipSlot.RING,
]

## Views by Proto.EquipSlot.
var _slots: Array[ItemSlotView] = []

@onready var _grid: GridContainer = $Box/Grid


func _ready() -> void:
	super()
	_slots.resize(PlayerItems.EQUIPMENT_SIZE)
	for s in LAYOUT:
		if s < 0:
			var gap := Control.new()
			gap.custom_minimum_size = ItemSlotView.SIZE
			gap.mouse_filter = Control.MOUSE_FILTER_IGNORE
			_grid.add_child(gap)
			continue
		var v := ItemSlotView.new()
		v.slot = s
		v.activated.connect(func(i: int) -> void: activate(i, _slots[i].item_id))
		v.menu_requested.connect(func(i: int, at: Vector2) -> void: open_menu(i, _slots[i].item_id, at))
		_grid.add_child(v)
		_slots[s] = v


func refresh() -> void:
	if items == null or _slots.is_empty():
		return
	for i in _slots.size():
		var id := items.equipment_ids[i]
		if id == "":
			_slots[i].show_empty(ItemCatalog.SLOT_NAMES[i])
		else:
			_slots[i].show_item(id, items.equipment_qty[i], catalog)


func container() -> Proto.ItemContainer:
	return Proto.ItemContainer.EQUIPMENT


func options_for(_slot: int, _item_id: String) -> Array[String]:
	return [REMOVE, EXAMINE]


func slot_view(s: int) -> ItemSlotView:
	return _slots[s]
