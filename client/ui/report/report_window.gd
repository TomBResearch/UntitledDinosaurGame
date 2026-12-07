class_name ReportWindow
extends PanelContainer
## Reporting a player to staff (docs/architecture/security.md, "Reports"): opened by the right-click
## "Report <name>" or by clicking a name in the chat box. Pick one of the account platform's reasons,
## add details if you like, and Send. It only asks: the server finds the player, sends the report with
## the chat you were sent, and says what came of it (report_result, in the chat box). Sending or
## cancelling closes the window.

## Send was pressed for the player shown.
signal report_requested(entity: int, player_name: String, reason: Proto.ReportReason, details: String)

const DATA_PATH := "res://data/progression.json"
## The platform's reasons, in order: their words and the reason sent.
const REASONS: Array[Array] = [
	["Cheating", Proto.ReportReason.CHEATING],
	["Harassment", Proto.ReportReason.HARASSMENT],
	["Offensive name", Proto.ReportReason.OFFENSIVE_NAME],
	["Inappropriate chat", Proto.ReportReason.INAPPROPRIATE_CHAT],
	["Other", Proto.ReportReason.OTHER],
]

## The player shown (their entity id, 0 if not known), and their name.
var entity: int = 0
var player_name: String = ""

var _title := Label.new()
var _reasons := VBoxContainer.new()
var _group := ButtonGroup.new()
var _details := LineEdit.new()
var _send := Button.new()


func _ready() -> void:
	custom_minimum_size.x = 280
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
	close.pressed.connect(close_window)
	header.add_child(close)
	var why := Label.new()
	why.text = "Why are you reporting them?"
	box.add_child(why)
	_reasons.name = "Reasons"
	_reasons.add_theme_constant_override("separation", 2)
	box.add_child(_reasons)
	for r: Array in REASONS:
		var b := CheckBox.new()
		b.text = r[0]
		b.button_group = _group
		b.toggled.connect(func(_on: bool) -> void: _update_send())
		_reasons.add_child(b)
	_details.name = "Details"
	_details.placeholder_text = "Details (optional)"
	_details.max_length = details_max_chars_from_data()
	_details.context_menu_enabled = false
	_details.emoji_menu_enabled = false
	box.add_child(_details)
	var note := Label.new()
	note.text = "The chat you've seen goes with it."
	note.add_theme_font_size_override("font_size", 12)
	note.modulate = Color(1, 1, 1, 0.7)
	box.add_child(note)
	var buttons := HBoxContainer.new()
	buttons.alignment = BoxContainer.ALIGNMENT_END
	box.add_child(buttons)
	var cancel := Button.new()
	cancel.name = "Cancel"
	cancel.text = "Cancel"
	cancel.pressed.connect(close_window)
	buttons.add_child(cancel)
	_send.name = "Send"
	_send.text = "Send report"
	_send.pressed.connect(_on_send)
	buttons.add_child(_send)
	visible = false


## The longest details the server takes, in characters (data/progression.json
## reports.details_max_chars).
static func details_max_chars_from_data() -> int:
	var parsed: Variant = JSON.parse_string(FileAccess.get_file_as_string(DATA_PATH))
	assert(parsed is Dictionary, "Missing %s: run tools/check.sh (it generates client data)" % DATA_PATH)
	var reports: Dictionary = (parsed as Dictionary)["reports"]
	var n: float = reports["details_max_chars"]
	return roundi(n)


## Opens the window for a player, with no reason picked and no details.
func open(who_entity: int, who: String) -> void:
	entity = who_entity
	player_name = who
	_title.text = "Report %s" % who
	for b in _group.get_buttons():
		(b as BaseButton).set_pressed_no_signal(false)
	_details.clear()
	_update_send()
	visible = true
	reset_size()


func close_window() -> void:
	_details.release_focus()
	visible = false


## The reasons offered, in order (tests read these).
func reason_labels() -> PackedStringArray:
	var out := PackedStringArray()
	for c in _reasons.get_children():
		out.append((c as Button).text)
	return out


## Picks a reason by its words (tests).
func pick(label: String) -> void:
	for c in _reasons.get_children():
		var b := c as Button
		if b.text == label:
			b.button_pressed = true


func set_details(text: String) -> void:
	_details.text = text


func details_max_length() -> int:
	return _details.max_length


func title_text() -> String:
	return _title.text


func can_send() -> bool:
	return not _send.disabled


## Presses Send (tests).
func send() -> void:
	_send.pressed.emit()


func _picked() -> int:
	var b := _group.get_pressed_button()
	if b == null:
		return -1
	return b.get_index()


func _update_send() -> void:
	_send.disabled = _picked() < 0


func _on_send() -> void:
	var i := _picked()
	if i < 0:
		return
	var reason: Proto.ReportReason = REASONS[i][1]
	var details := _details.text.strip_edges()
	close_window()
	report_requested.emit(entity, player_name, reason, details)
