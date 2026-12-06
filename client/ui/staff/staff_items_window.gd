class_name StaffItemsWindow
extends PanelContainer
## A player's items for staff, read-only (staff_items): their inventory, what they're wearing and
## their bank, by name and amount. Nothing here can change them.

var _title := Label.new()
var _text := RichTextLabel.new()


func _ready() -> void:
	custom_minimum_size = Vector2(320, 0)
	var box := VBoxContainer.new()
	box.add_theme_constant_override("separation", 6)
	add_child(box)
	var header := HBoxContainer.new()
	box.add_child(header)
	_title.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	header.add_child(_title)
	var close := Button.new()
	close.name = "Close"
	close.text = "×"
	close.pressed.connect(func() -> void: visible = false)
	header.add_child(close)
	_text.name = "Items"
	_text.bbcode_enabled = false
	_text.fit_content = false
	_text.scroll_active = true
	_text.custom_minimum_size = Vector2(320, 360)
	box.add_child(_text)
	visible = false


## Shows what the server sent.
func open(m: Proto.StaffItems, catalog: ItemCatalog) -> void:
	_title.text = "Items: %s (read-only)" % m.name
	_text.text = items_text(m, catalog)
	visible = true
	reset_size()


func shown_text() -> String:
	return _text.text


## The three lists as text, one item a line.
static func items_text(m: Proto.StaffItems, catalog: ItemCatalog) -> String:
	var lines := PackedStringArray()
	lines.append("Inventory (%d of 30 slots):" % m.inventory.size())
	for s: Proto.InventorySlot in m.inventory:
		lines.append("  " + _item(catalog, s.item_id, s.qty))
	lines.append("")
	lines.append("Equipment:")
	for s: Proto.EquipmentSlot in m.equipment:
		var slot := str(Proto.EquipSlot.find_key(s.slot)).to_lower().replace("_", " ")
		lines.append("  %s: %s" % [slot, _item(catalog, s.item_id, s.qty)])
	lines.append("")
	lines.append("Bank (%d slots):" % m.bank.size())
	for s: Proto.BankSlot in m.bank:
		lines.append("  " + _item(catalog, s.item_id, s.qty))
	return "\n".join(lines)


static func _item(catalog: ItemCatalog, id: String, qty: int) -> String:
	var n := catalog.name_of(id) if catalog != null else id
	return n if qty <= 1 else "%s × %d" % [n, qty]
