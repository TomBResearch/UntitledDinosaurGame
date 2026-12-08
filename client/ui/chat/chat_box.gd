class_name ChatBox
extends Control
## The chat box at the bottom left: the last ChatLog.MAX_LINES lines, and a one-line input.
## Enter (or a click or tap on the "chat" hint, for a touch screen with no Enter key) opens the
## input, Enter sends, Escape cancels (or sending an empty line). While it's open, keys go to the input
## (the camera ignores the arrow keys) but clicks on the game still walk.
##
## Player text is only ever added with RichTextLabel.add_text, which never parses BBCode, so
## "[color=red]hi[/color]" shows exactly as typed. The server is the judge of what may be said;
## the input's length cap (chat.max_chars from data/) is only a convenience.

## A line to send. Already stripped, never empty.
signal submitted(text: String)
## Another player's name was clicked (to report them): their entity id when they spoke, and name.
signal name_clicked(entity: int, player_name: String)

const DATA_PATH := "res://data/progression.json"
const NAME_COLOR := Color(0.55, 0.82, 1.0)
const SELF_NAME_COLOR := Color(1.0, 0.9, 0.45)
const BADGE_COLOR := Color(1.0, 0.6, 0.3)
const SYSTEM_COLOR := Color(1.0, 0.55, 0.5)
const NOTICE_COLOR := Color(0.55, 1.0, 0.45)
const INFO_COLOR := Color(0.92, 0.88, 0.8)

var chat_log := ChatLog.new()
var is_open: bool = false

@onready var _view: RichTextLabel = $Panel/Box/Log
@onready var _input: LineEdit = $Panel/Box/Input
@onready var _hint: Label = $Panel/Box/Hint


func _ready() -> void:
	_input.max_length = max_chars_from_data()
	_input.text_submitted.connect(_on_text_submitted)
	_input.gui_input.connect(_on_input_gui_input)
	_input.focus_exited.connect(_on_input_focus_exited)
	_view.meta_underlined = false
	_view.meta_clicked.connect(_on_meta_clicked)
	_hint.mouse_filter = Control.MOUSE_FILTER_STOP
	_hint.gui_input.connect(_on_hint_gui_input)
	close()


## The longest line the server accepts, in characters (code points, like Godot's String).
static func max_chars_from_data() -> int:
	var parsed: Variant = JSON.parse_string(FileAccess.get_file_as_string(DATA_PATH))
	assert(parsed is Dictionary, "Missing %s: run tools/check.sh (it generates client data)" % DATA_PATH)
	var chat: Dictionary = (parsed as Dictionary)["chat"]
	var max_chars: float = chat["max_chars"]
	return roundi(max_chars)


## Adds a player's line. entity is the speaker's: clicking another player's name reports them.
func add_chat(speaker: String, text: String, role: Proto.Role, from_self: bool, entity: int = 0) -> void:
	var line := ChatLog.Line.new(speaker, text, role, from_self)
	line.entity = entity
	_add(line)


## Adds a line of game text (system_message).
func add_system(text: String) -> void:
	_add(ChatLog.Line.new("", text, Proto.Role.NORMAL, false))


## Adds a line of good news from the game (a level-up).
func add_notice(text: String) -> void:
	var line := ChatLog.Line.new("", text, Proto.Role.NORMAL, false)
	line.is_notice = true
	_add(line)


## Adds a line of game text that isn't a warning, like an item's examine text.
func add_info(text: String) -> void:
	var line := ChatLog.Line.new("", text, Proto.Role.NORMAL, false)
	line.is_info = true
	_add(line)


## Clicks another player's name in the newest line they said, as a click in the log does (tests).
## False if there's no such name.
func click_name(player_name: String) -> bool:
	for i in range(chat_log.size() - 1, -1, -1):
		var line := chat_log.lines[i]
		if line.name == player_name and not line.is_self:
			_on_meta_clicked(_meta(line))
			return true
	return false


## What the log shows, as plain text (for tests).
func shown_text() -> String:
	return _view.get_parsed_text()


func input_max_length() -> int:
	return _input.max_length


func open() -> void:
	is_open = true
	_hint.visible = false
	_input.visible = true
	_input.grab_focus()


func close() -> void:
	is_open = false
	_input.clear()
	_input.visible = false
	_hint.visible = true
	_input.release_focus()


func _unhandled_key_input(event: InputEvent) -> void:
	var key := event as InputEventKey
	if is_open or key == null or not key.pressed or key.echo:
		return
	if key.keycode == KEY_ENTER or key.keycode == KEY_KP_ENTER:
		open()
		get_viewport().set_input_as_handled()


func _on_hint_gui_input(event: InputEvent) -> void:
	var b := event as InputEventMouseButton
	if b != null and b.button_index == MOUSE_BUTTON_LEFT and not b.pressed and not is_open:
		open()
		_hint.accept_event()


func _on_text_submitted(text: String) -> void:
	var line := text.strip_edges()
	close()
	if line != "":
		submitted.emit(line)


func _on_input_gui_input(event: InputEvent) -> void:
	var key := event as InputEventKey
	if key != null and key.pressed and key.keycode == KEY_ESCAPE:
		close()
		_input.accept_event()


## A click on the game takes the keyboard focus away; while the input is open, take it back, so
## typing carries on going to the input (and the arrow keys don't turn the camera).
func _on_input_focus_exited() -> void:
	if is_open:
		_input.grab_focus.call_deferred()


func _add(line: ChatLog.Line) -> void:
	if chat_log.add(line):
		_redraw()
	else:
		_draw_line(line, chat_log.size() == 1)


func _redraw() -> void:
	_view.clear()
	for i in chat_log.size():
		_draw_line(chat_log.lines[i], i == 0)


func _draw_line(line: ChatLog.Line, first: bool) -> void:
	if not first:
		_view.newline()
	if line.is_system():
		_view.push_color(NOTICE_COLOR if line.is_notice else INFO_COLOR if line.is_info else SYSTEM_COLOR)
		_view.add_text(line.text)
		_view.pop()
		return
	var badge := ChatLog.badge(line.role)
	if badge != "":
		_view.push_color(BADGE_COLOR)
		_view.add_text("[%s] " % badge)
		_view.pop()
	_view.push_color(SELF_NAME_COLOR if line.is_self else NAME_COLOR)
	if line.is_self:
		_view.add_text(line.name)
	else:
		# Another player's name is a link: clicking it reports them.
		_view.push_meta(_meta(line))
		_view.add_text(line.name)
		_view.pop()
	_view.add_text(": ")
	_view.pop()
	_view.add_text(line.text)


## What a name link carries: who said it.
static func _meta(line: ChatLog.Line) -> Dictionary:
	return {"entity": line.entity, "name": line.name}


func _on_meta_clicked(meta: Variant) -> void:
	if not meta is Dictionary:
		return
	var d: Dictionary = meta
	if not d.has("name"):
		return
	var entity: int = d.get("entity", 0)
	var who: String = d["name"]
	name_clicked.emit(entity, who)
