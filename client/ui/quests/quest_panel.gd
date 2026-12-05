class_name QuestPanel
extends PanelContainer
## The quest journal: every quest in three sections (in progress, not started, complete), your quest
## points, and the journal text of the quest picked, written as far as you've got. It shows a
## PlayerQuests and redraws when it changes; it decides nothing (CLAUDE.md rule 2). Quests are picked
## with a click or a tap: nothing needs hover (touch-safe).

const SECTIONS: Array[PlayerQuests.Status] = [
	PlayerQuests.Status.IN_PROGRESS, PlayerQuests.Status.NOT_STARTED, PlayerQuests.Status.COMPLETE,
]
const SECTION_NAMES: Dictionary[PlayerQuests.Status, String] = {
	PlayerQuests.Status.IN_PROGRESS: "In progress",
	PlayerQuests.Status.NOT_STARTED: "Not started",
	PlayerQuests.Status.COMPLETE: "Complete",
}
const STATUS_COLORS: Dictionary[PlayerQuests.Status, Color] = {
	PlayerQuests.Status.IN_PROGRESS: Color(1.0, 0.9, 0.45),
	PlayerQuests.Status.NOT_STARTED: Color(1.0, 0.55, 0.45),
	PlayerQuests.Status.COMPLETE: Color(0.55, 1.0, 0.45),
}
const HEADER_COLOR := Color(0.75, 0.7, 0.6)
## Quest rows are at least this tall, so a finger can pick one.
const ROW_HEIGHT := 30.0
const NONE_TEXT := "No quests yet."
const PICK_TEXT := "Pick a quest to read its journal."

var quests: PlayerQuests = null
## Turns a skill id into its name, for requirements ("level 5 Lumberjacking").
var skill_name: Callable = func(id: String) -> String: return id
## The quest whose journal is showing ("" for none).
var selected: String = ""
var _buttons: Dictionary[String, Button] = {}
var _group := ButtonGroup.new()

@onready var _points: Label = $Box/Header/Points
@onready var _list: VBoxContainer = $Box/ListScroll/List
@onready var _journal: RichTextLabel = $Box/JournalScroll/Journal
@onready var _journal_scroll: ScrollContainer = $Box/JournalScroll


## Shows these quests (and follows their changes).
func bind(player_quests: PlayerQuests) -> void:
	if quests != null and quests.changed.is_connected(_on_changed):
		quests.changed.disconnect(_on_changed)
	quests = player_quests
	quests.changed.connect(_on_changed)
	refresh()


## Redraws the lists, the points and the journal.
func refresh() -> void:
	if quests == null or not is_node_ready():
		return
	_points.text = points_text()
	_build_list()
	_draw_journal()


## Shows a quest's journal (as a tap on its row does).
func select(id: String) -> void:
	selected = id
	if _buttons.has(id):
		_buttons[id].set_pressed_no_signal(true)
	_draw_journal()


func points_text() -> String:
	return "Quest points: %d" % (quests.points if quests != null else 0)


## The journal as shown, without its colours (tests).
func journal_text() -> String:
	return _journal.get_parsed_text()


## The quest ids listed under a section, in order (tests).
func listed(status: PlayerQuests.Status) -> PackedStringArray:
	var out := PackedStringArray()
	for id: String in _buttons:
		if _buttons[id].get_meta("status") == status:
			out.append(id)
	return out


## A quest's row (tests press it).
func row_of(id: String) -> Button:
	return _buttons.get(id)


func _build_list() -> void:
	# Freed at once (not queued): nothing redraws the list from inside a row's own signal.
	for c in _list.get_children():
		c.free()
	_buttons.clear()
	var any := false
	for status in SECTIONS:
		var ids := quests.with_status(status)
		if ids.is_empty():
			continue
		any = true
		var header := Label.new()
		header.text = "%s (%d)" % [SECTION_NAMES[status], ids.size()]
		header.add_theme_color_override("font_color", HEADER_COLOR)
		_list.add_child(header)
		for id in ids:
			_list.add_child(_row(id, status))
	if not any:
		var none := Label.new()
		none.text = NONE_TEXT
		_list.add_child(none)
	if selected != "" and _buttons.has(selected):
		_buttons[selected].set_pressed_no_signal(true)


func _row(id: String, status: PlayerQuests.Status) -> Button:
	var b := Button.new()
	b.text = quests.catalog.name_of(id) if quests.catalog.has(id) else id
	b.flat = true
	b.toggle_mode = true
	b.button_group = _group
	b.focus_mode = Control.FOCUS_NONE
	b.alignment = HORIZONTAL_ALIGNMENT_LEFT
	b.custom_minimum_size = Vector2(0, ROW_HEIGHT)
	b.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS
	for state: StringName in [&"font_color", &"font_hover_color", &"font_pressed_color", &"font_hover_pressed_color", &"font_focus_color"]:
		b.add_theme_color_override(state, STATUS_COLORS[status])
	b.set_meta("status", status)
	b.pressed.connect(select.bind(id))
	_buttons[id] = b
	return b


func _draw_journal() -> void:
	if selected == "" or quests == null:
		_journal.text = PICK_TEXT
		return
	var title := quests.catalog.name_of(selected) if quests.catalog.has(selected) else selected
	_journal.text = "[b]%s[/b]\n\n%s" % [title.replace("[", "[lb]"), quests.journal_bbcode(selected, skill_name)]
	_journal_scroll.scroll_vertical = 0


func _on_changed(_id: String) -> void:
	refresh()
