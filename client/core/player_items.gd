class_name PlayerItems
extends RefCounted
## Your inventory and equipment as the server last sent them (inventory_changed and
## equipment_changed carry only the slots that changed). Nothing here changes them on its own: the
## panels draw this and send intents, and the server's answer updates it.

signal changed

## The inventory's slots (a 5 × 6 grid) and the equipment slots (Proto.EquipSlot), as the protocol
## sends them.
const INVENTORY_SIZE := 30
const EQUIPMENT_SIZE := 11

## Item id and quantity per slot; "" and 0 for an empty slot.
var inventory_ids: PackedStringArray = PackedStringArray()
var inventory_qty: PackedInt64Array = PackedInt64Array()
var equipment_ids: PackedStringArray = PackedStringArray()
var equipment_qty: PackedInt64Array = PackedInt64Array()


func _init() -> void:
	inventory_ids.resize(INVENTORY_SIZE)
	inventory_qty.resize(INVENTORY_SIZE)
	equipment_ids.resize(EQUIPMENT_SIZE)
	equipment_qty.resize(EQUIPMENT_SIZE)


## Empties everything (a new connection: the server sends it all again after welcome).
func clear() -> void:
	inventory_ids.fill("")
	inventory_qty.fill(0)
	equipment_ids.fill("")
	equipment_qty.fill(0)
	changed.emit()


func apply_inventory(m: Proto.InventoryChanged) -> void:
	for s in m.slots:
		if s.slot < INVENTORY_SIZE:
			inventory_ids[s.slot] = s.item_id
			inventory_qty[s.slot] = s.qty
	changed.emit()


func apply_equipment(m: Proto.EquipmentChanged) -> void:
	for s in m.slots:
		var i: int = s.slot
		if i < EQUIPMENT_SIZE:
			equipment_ids[i] = s.item_id
			equipment_qty[i] = s.qty
	changed.emit()
