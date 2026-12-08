class_name ItemSlotView
extends PanelContainer
## One slot of the inventory or equipment panel. There are no item icons yet, so a filled slot
## shows the item's name in small type, and the quantity in the corner for a stack. Left click
## activates it, right click asks for its menu, and inventory items can be dragged to another
## inventory slot. On a touch screen a tap activates it and a tap and hold (TouchGestures.HOLD_S,
## finger kept still) asks for its menu.

signal activated(slot: int)
signal menu_requested(slot: int, at: Vector2)
## An inventory item was dragged from slot from onto this slot.
signal dropped(from: int, to: int)

const SIZE := Vector2(58, 52)
const FILLED := Color(0.36, 0.27, 0.17, 0.95)
const EMPTY := Color(0.16, 0.12, 0.08, 0.7)
const EMPTY_TEXT := Color(1, 1, 1, 0.35)
const STACK_TEXT := Color(1.0, 0.9, 0.45)

var slot: int = 0
## Whether items can be dragged from and dropped onto this slot (inventory slots).
var draggable: bool = false
var item_id: String = ""
var qty: int = 0

## A finger is down on this slot and hasn't moved: how long for (seconds), or -1 if none is.
var _touch_s: float = -1.0
var _touch_at := Vector2.ZERO
var _touch_down_ms: int = 0
## The finger down now was held long enough to ask for the menu, so lifting it does nothing.
var _touch_held := false

var _style := StyleBoxFlat.new()
var _name := Label.new()
var _qty := Label.new()


func _init() -> void:
	custom_minimum_size = SIZE
	mouse_filter = Control.MOUSE_FILTER_STOP
	set_process(false) # only while a finger is down on it
	_style.set_corner_radius_all(4)
	_style.set_content_margin_all(3)
	add_theme_stylebox_override("panel", _style)
	for l: Label in [_name, _qty]:
		l.mouse_filter = Control.MOUSE_FILTER_IGNORE
		l.add_theme_font_size_override("font_size", 11)
		l.add_theme_constant_override("outline_size", 3)
		l.add_theme_color_override("font_outline_color", Color(0, 0, 0, 0.8))
		add_child(l)
	_name.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_name.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	_name.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_qty.size_flags_vertical = Control.SIZE_SHRINK_BEGIN
	_qty.size_flags_horizontal = Control.SIZE_SHRINK_BEGIN
	_qty.add_theme_color_override("font_color", STACK_TEXT)
	show_empty("")


## Shows an item: its name, and the quantity if it's a stack.
func show_item(id: String, amount: int, catalog: ItemCatalog) -> void:
	item_id = id
	qty = amount
	_style.bg_color = FILLED
	_name.text = catalog.name_of(id)
	_name.remove_theme_color_override("font_color")
	_qty.text = quantity_text(amount) if catalog.is_stackable(id) else ""
	tooltip_text = catalog.name_of(id)


## Shows an empty slot, with a label (the equipment slot's name) or nothing.
func show_empty(label: String) -> void:
	item_id = ""
	qty = 0
	_style.bg_color = EMPTY
	_name.text = label
	_name.add_theme_color_override("font_color", EMPTY_TEXT)
	_qty.text = ""
	tooltip_text = ""


func is_empty() -> bool:
	return item_id == ""


func shown_name() -> String:
	return _name.text


func shown_quantity() -> String:
	return _qty.text


## A stack's quantity as shown in the corner: 999, 12K, 3M.
static func quantity_text(amount: int) -> String:
	if amount >= 10_000_000:
		return "%dM" % (amount / 1_000_000)
	if amount >= 100_000:
		return "%dK" % (amount / 1000)
	return str(amount)


func _gui_input(event: InputEvent) -> void:
	var m := event as InputEventMouseMotion
	if m != null and _touch_s >= 0.0 and m.global_position.distance_to(_touch_at) >= TouchGestures.DRAG_START_PX:
		_touch_s = -1.0 # a drag, not a hold
		return
	var b := event as InputEventMouseButton
	if b == null or is_empty():
		return
	var touch := b.device == InputEvent.DEVICE_ID_EMULATION
	if b.button_index == MOUSE_BUTTON_LEFT and b.pressed and touch:
		_touch_s = 0.0
		_touch_down_ms = Time.get_ticks_msec()
		_touch_at = b.global_position
		_touch_held = false
		set_process(true)
	elif b.button_index == MOUSE_BUTTON_LEFT and not b.pressed:
		advance_touch(0.0) # a slow frame may not have seen the hold yet
		_touch_s = -1.0
		if not _touch_held:
			activated.emit(slot)
		_touch_held = false
		accept_event()
	elif b.button_index == MOUSE_BUTTON_RIGHT and b.pressed:
		menu_requested.emit(slot, b.global_position)
		accept_event()


func _process(delta: float) -> void:
	advance_touch(delta)


## Time passes for a finger held on the slot: at TouchGestures.HOLD_S it asks for the menu, as a
## right click does.
func advance_touch(delta: float) -> void:
	if _touch_s < 0.0:
		set_process(false)
		return
	# The engine caps each frame's delta, so take the real time if that's longer.
	_touch_s = maxf(_touch_s + delta, (Time.get_ticks_msec() - _touch_down_ms) / 1000.0)
	if _touch_s >= TouchGestures.HOLD_S:
		_touch_s = -1.0
		_touch_held = true
		if not is_empty():
			menu_requested.emit(slot, _touch_at)


func _get_drag_data(_at: Vector2) -> Variant:
	var data: Variant = drag_data()
	if data == null:
		return null
	var preview := Label.new()
	preview.text = _name.text
	preview.add_theme_constant_override("outline_size", 4)
	preview.add_theme_color_override("font_outline_color", Color(0, 0, 0, 0.8))
	set_drag_preview(preview)
	return data


## What dragging this slot carries ({"item_slot": slot}), or null if it can't be dragged.
func drag_data() -> Variant:
	if not draggable or is_empty():
		return null
	return {"item_slot": slot}


func _can_drop_data(_at: Vector2, data: Variant) -> bool:
	return draggable and data is Dictionary and (data as Dictionary).has("item_slot")


func _drop_data(_at: Vector2, data: Variant) -> void:
	var from: int = (data as Dictionary)["item_slot"]
	if from != slot:
		dropped.emit(from, slot)
