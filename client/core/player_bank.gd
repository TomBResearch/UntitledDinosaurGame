class_name PlayerBank
extends RefCounted
## Your bank as the server last sent it: bank_opened sends everything in it, bank_changed the slots
## that changed while it's open, and bank_closed closes it. Nothing here changes it on its own: the
## bank panel draws this and sends intents, and the server's answer updates it.

signal changed
signal opened
signal closed

## The bank's slots (docs/design/items-and-bank.md): the protocol's list<BankSlot, 400>.
const SIZE := 400
## The quantity that asks for all of an item: the largest stack there can be (the server caps it).
const ALL := 2147483647

## Item id and quantity per slot; "" and 0 for an empty slot. Filled slots come first, with no gaps.
var ids: PackedStringArray = PackedStringArray()
var qty: PackedInt64Array = PackedInt64Array()
var is_open: bool = false


func _init() -> void:
	ids.resize(SIZE)
	qty.resize(SIZE)


## How many slots are filled.
func used() -> int:
	var n := 0
	for id in ids:
		if id != "":
			n += 1
	return n


func apply_opened(m: Proto.BankOpened) -> void:
	ids.fill("")
	qty.fill(0)
	_apply(m.slots)
	is_open = true
	opened.emit()
	changed.emit()


func apply_changed(m: Proto.BankChanged) -> void:
	_apply(m.slots)
	changed.emit()


## Closes it: the server said so, the player closed the panel, or the connection went.
func close() -> void:
	if not is_open:
		return
	is_open = false
	closed.emit()


func _apply(slots: Array[Proto.BankSlot]) -> void:
	for s in slots:
		if s.slot < SIZE:
			ids[s.slot] = s.item_id
			qty[s.slot] = s.qty
