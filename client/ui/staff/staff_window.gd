class_name StaffWindow
extends PanelContainer
## The staff menu for one player (docs/architecture/security.md, "Staff actions"): opened by the
## right-click "Staff menu <name>", once the server answers staff_open with staff_panel. It shows
## whether they're muted and offers every staff action: Mute (1 hour, 24 hours, 7 days or
## permanently), or Unmute if they're muted; Kick; Teleport to them; View items. Each button only
## asks: the server checks your role and rank every time and says what came of it (staff_result, in
## the chat box). Picking one closes the window.

## A button was pressed for the player shown (entity). length is for mute.
signal mute_requested(entity: int, length: Proto.MuteLength)
signal kick_requested(entity: int)
signal teleport_requested(entity: int)
signal view_items_requested(entity: int)

const ROLE_NAMES: Dictionary[Proto.Role, String] = {
	Proto.Role.NORMAL: "",
	Proto.Role.PREMIUM: "Premium",
	Proto.Role.MODERATOR: "Moderator",
	Proto.Role.ADMIN: "Admin",
	Proto.Role.OWNER: "Owner",
}
## The mute buttons, in order: their words and the length they ask for.
const MUTES: Array[Array] = [
	["Mute 1 hour", Proto.MuteLength.HOUR],
	["Mute 24 hours", Proto.MuteLength.DAY],
	["Mute 7 days", Proto.MuteLength.WEEK],
	["Mute permanently", Proto.MuteLength.PERMANENT],
]

## The player shown (their entity id), and their name.
var entity: int = 0
var player_name: String = ""

var _title := Label.new()
var _status := Label.new()
var _buttons := VBoxContainer.new()


func _ready() -> void:
	custom_minimum_size.x = 240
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
	_status.name = "Status"
	box.add_child(_status)
	_buttons.name = "Buttons"
	_buttons.add_theme_constant_override("separation", 4)
	box.add_child(_buttons)
	visible = false


## Shows the menu the server sent.
func open(m: Proto.StaffPanel) -> void:
	entity = m.entity
	player_name = m.name
	var role: String = ROLE_NAMES.get(m.role, "")
	_title.text = "Staff menu: %s" % m.name + (" (%s)" % role if role != "" else "")
	_status.text = mute_text(m.muted, m.mute_permanent, m.mute_seconds)
	for c in _buttons.get_children():
		_buttons.remove_child(c)
		c.queue_free()
	if m.muted:
		_add_button("Unmute", func() -> void: mute_requested.emit(entity, Proto.MuteLength.UNMUTE))
	else:
		for mute: Array in MUTES:
			var label: String = mute[0]
			var length: Proto.MuteLength = mute[1]
			_add_button(label, func() -> void: mute_requested.emit(entity, length))
	_add_button("Kick", func() -> void: kick_requested.emit(entity))
	_add_button("Teleport to them", func() -> void: teleport_requested.emit(entity))
	_add_button("View items", func() -> void: view_items_requested.emit(entity))
	visible = true
	reset_size()


func close_window() -> void:
	visible = false


## The words of the action buttons now shown, in order (tests read these).
func labels() -> PackedStringArray:
	var out := PackedStringArray()
	for c in _buttons.get_children():
		if not c.is_queued_for_deletion():
			out.append((c as Button).text)
	return out


## Presses the button with these words (tests).
func press(label: String) -> void:
	for c in _buttons.get_children():
		var b := c as Button
		if b != null and b.text == label and not b.is_queued_for_deletion():
			b.pressed.emit()
			return


func status_text() -> String:
	return _status.text


func _add_button(label: String, action: Callable) -> void:
	var b := Button.new()
	b.text = label
	b.alignment = HORIZONTAL_ALIGNMENT_LEFT
	b.pressed.connect(func() -> void:
		close_window()
		action.call())
	_buttons.add_child(b)


## "Not muted", "Muted permanently" or "Muted: 23 hours 59 minutes left".
static func mute_text(muted: bool, permanent: bool, seconds: int) -> String:
	if not muted:
		return "Not muted"
	if permanent:
		return "Muted permanently"
	return "Muted: %s left" % ChatLog.mute_duration_text(seconds)
