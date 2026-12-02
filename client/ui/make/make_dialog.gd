class_name MakeDialog
extends PanelContainer
## The make-X dialogue (docs/design/skills.md, "Processing"): shown when the server sends
## make_menu at a station you used. One row per recipe it listed, with the output's name and
## buttons to make 1, 5, All or X of it. A recipe above your level is greyed out with the level it
## needs. Choosing sends make and closes it; the server decides everything else.

## Make up to count of recipe (ALL for as many as you can).
signal make_requested(recipe: String, count: int)

## "All", as the protocol says it.
const ALL := 2147483647
const AMOUNTS: PackedStringArray = ["1", "5", "All", "X"]

## The recipes shown, in order.
var recipes: Array[String] = []

var _catalog: RecipeCatalog = null
var _items: ItemCatalog = null
var _skills: PlayerSkills = null
var _title := Label.new()
var _rows := VBoxContainer.new()
var _x_box := HBoxContainer.new()
var _x_edit := LineEdit.new()
## The recipe whose X button was pressed, waiting for a number.
var _x_recipe: String = ""


func _ready() -> void:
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
	close.pressed.connect(close_dialog)
	header.add_child(close)
	box.add_child(_rows)
	var ask := Label.new()
	ask.text = "How many?"
	_x_box.add_child(ask)
	_x_edit.custom_minimum_size.x = 80
	_x_edit.max_length = 10
	_x_edit.text_submitted.connect(_on_x_submitted)
	_x_box.add_child(_x_edit)
	_x_box.visible = false
	box.add_child(_x_box)
	visible = false


## Opens the dialogue for a make_menu.
func open(menu: Proto.MakeMenu, catalog: RecipeCatalog, items: ItemCatalog, skills: PlayerSkills) -> void:
	_catalog = catalog
	_items = items
	_skills = skills
	recipes.assign(menu.recipes)
	_x_recipe = ""
	_x_box.visible = false
	var verb := catalog.action_of(recipes[0]) if not recipes.is_empty() else "Make"
	_title.text = "What would you like to %s?" % verb.to_lower()
	for c in _rows.get_children():
		_rows.remove_child(c)
		c.free() # never called from a row's own button (the server's make_menu opens it)
	for r in recipes:
		_rows.add_child(_row(r))
	visible = true
	reset_size()


func close_dialog() -> void:
	visible = false
	_x_recipe = ""


## Whether the player has the level for a recipe.
func can_make(recipe: String) -> bool:
	if _skills == null:
		return true
	var skill := _skills.ids.find(_catalog.skill_of(recipe))
	return skill < 0 or _skills.level(skill) >= _catalog.level_of(recipe)


## A row's label: the output's name, and the level needed if the player doesn't have it.
func label_for(recipe: String) -> String:
	var name_text := _items.name_of(_catalog.output_of(recipe))
	if can_make(recipe):
		return name_text
	return "%s (level %d %s)" % [name_text, _catalog.level_of(recipe), _items.skill_name(_catalog.skill_of(recipe))]


## Presses an amount button for a recipe: "1", "5", "All" or "X".
func press(recipe: String, amount: String) -> void:
	match amount:
		"All":
			choose(recipe, ALL)
		"X":
			_x_recipe = recipe
			_x_box.visible = true
			_x_edit.text = ""
			if is_inside_tree():
				_x_edit.grab_focus()
		_:
			choose(recipe, amount.to_int())


## Asks to make count of a recipe and closes.
func choose(recipe: String, count: int) -> void:
	if count < 1 or not recipes.has(recipe):
		return
	close_dialog()
	make_requested.emit(recipe, mini(count, ALL))


func _on_x_submitted(text: String) -> void:
	if _x_recipe != "" and text.is_valid_int():
		choose(_x_recipe, text.to_int())


func _row(recipe: String) -> HBoxContainer:
	var row := HBoxContainer.new()
	row.name = "Row_%s" % recipe
	var label := Label.new()
	label.text = label_for(recipe)
	label.custom_minimum_size.x = 200
	var ok := can_make(recipe)
	if not ok:
		label.modulate = Color(1, 1, 1, 0.45)
	row.add_child(label)
	for a in AMOUNTS:
		var b := Button.new()
		b.name = a
		b.text = a
		b.disabled = not ok
		b.pressed.connect(press.bind(recipe, a))
		row.add_child(b)
	return row
