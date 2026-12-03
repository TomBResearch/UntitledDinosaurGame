class_name ItemPanel
extends PanelContainer
## What the inventory and equipment panels share: the right-click menu, built from the item's
## options in data/items.json ("Equip Pelt loincloth", "Drop Pelt loincloth", "Examine Pelt
## loincloth", "Cancel"), and the signals that become intents. Nothing here decides anything: the
## game screen sends the intent, and the server's answer redraws the panel.

## Do something with the item in a slot: option is "equip", "drop" or "remove". item_id is what
## the slot shows, which the server checks.
signal action_requested(container: Proto.ItemContainer, slot: int, item_id: String, option: String)
## Show an item's examine text (needs no server).
signal examine_requested(item_id: String)

const EXAMINE := "examine"
const DROP := "drop"

var items: PlayerItems = null
var catalog: ItemCatalog = null

var _menu := ContextMenu.new()
## The menu's entries: [slot, item id, option] by index; Cancel has none.
var _entries: Array[Array] = []


func _ready() -> void:
	_menu.id_pressed.connect(_on_menu_id)
	add_child(_menu)


## Starts drawing items with names from catalog.
func bind(player_items: PlayerItems, item_catalog: ItemCatalog) -> void:
	items = player_items
	catalog = item_catalog
	items.changed.connect(refresh)
	refresh()


## Redraws every slot.
func refresh() -> void:
	pass


## The container this panel shows.
func container() -> Proto.ItemContainer:
	return Proto.ItemContainer.INVENTORY


## The options for the item in a slot, in menu order.
func options_for(_slot: int, _item_id: String) -> Array[String]:
	return []


## Does an option for the item in a slot, as if picked from its menu.
func choose(slot: int, item_id: String, option: String) -> void:
	if option == EXAMINE:
		examine_requested.emit(item_id)
	else:
		action_requested.emit(container(), slot, item_id, option)


## Left click: the item's first option, except that a left click never drops anything (it
## examines instead), so a slip of the mouse can't throw an item away.
func activate(slot: int, item_id: String) -> void:
	var opts := options_for(slot, item_id)
	if opts.is_empty():
		return
	choose(slot, item_id, EXAMINE if opts[0] == DROP else opts[0])


## The menu's labels for the item in a slot (tests read this too).
func menu_labels(slot: int, item_id: String) -> PackedStringArray:
	var out := PackedStringArray()
	for o in options_for(slot, item_id):
		out.append("%s %s" % [ItemCatalog.option_label(o), catalog.name_of(item_id)])
	out.append("Cancel")
	return out


func open_menu(slot: int, item_id: String, at: Vector2) -> void:
	_menu.clear()
	_entries.clear()
	var labels := menu_labels(slot, item_id)
	var opts := options_for(slot, item_id)
	for i in labels.size():
		_menu.add_item(labels[i], i)
		_entries.append([slot, item_id, opts[i]] if i < opts.size() else [])
	_menu.reset_size()
	_menu.popup(Rect2i(Vector2i(at), Vector2i.ZERO))


func _on_menu_id(id: int) -> void:
	if id < 0 or id >= _entries.size() or _entries[id].is_empty():
		return
	var e: Array = _entries[id]
	var slot: int = e[0]
	var item_id: String = e[1]
	var option: String = e[2]
	choose(slot, item_id, option)
