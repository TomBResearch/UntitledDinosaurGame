class_name DialogueBox
extends PanelContainer
## The dialogue box (docs/design/quests.md, "Dialogue"): a box at the bottom of the screen with the
## NPC's name and line, and your answers. Click or tap an answer, or press 1-4; a line with no
## answers continues with Space or a click anywhere on the box. Esc or the × closes it, and walking
## away closes it too (the server says so). The box only asks (reply_requested, close_requested);
## the server runs the conversation and sends each line (CLAUDE.md rule 2). Touch-safe: nothing here
## needs hover.

## Answer the line with this step: option 0 continues, 1-4 picks that answer.
signal reply_requested(step: int, option: int)
## The player closed the box (Esc or ×): end the conversation.
signal close_requested(step: int)

const WIDTH := 560.0
const NAME_COLOR := Color(1.0, 0.85, 0.35)
const CONTINUE_TEXT := "Click here or press Space to continue"
const MAX_OPTIONS := 4

## The NPC talking, and the step of the line shown (what an answer names).
var npc: int = 0
var step: int = 0
## The answers shown, in order.
var options: Array[String] = []

var _name := Label.new()
var _text := Label.new()
var _rows := VBoxContainer.new()
var _continue := Button.new()
## An answer has been sent for this step: more presses wait for the next line.
var _answered := false


func _init() -> void:
	name = "DialogueBox"
	visible = false
	custom_minimum_size.x = WIDTH
	mouse_filter = Control.MOUSE_FILTER_STOP
	var box := VBoxContainer.new()
	box.add_theme_constant_override("separation", 8)
	box.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(box)
	var header := HBoxContainer.new()
	header.mouse_filter = Control.MOUSE_FILTER_IGNORE
	box.add_child(header)
	_name.name = "Name"
	_name.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	_name.add_theme_color_override("font_color", NAME_COLOR)
	_name.add_theme_font_size_override("font_size", 18)
	header.add_child(_name)
	var close := Button.new()
	close.name = "Close"
	close.text = "×"
	close.focus_mode = Control.FOCUS_NONE
	close.pressed.connect(close_box)
	header.add_child(close)
	_text.name = "Text"
	_text.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_text.custom_minimum_size.x = WIDTH - 40.0
	_text.add_theme_font_size_override("font_size", 16)
	_text.mouse_filter = Control.MOUSE_FILTER_IGNORE
	box.add_child(_text)
	_rows.name = "Options"
	_rows.add_theme_constant_override("separation", 4)
	box.add_child(_rows)
	_continue.name = "Continue"
	_continue.text = CONTINUE_TEXT
	_continue.flat = true
	_continue.focus_mode = Control.FOCUS_NONE
	_continue.pressed.connect(func() -> void: choose(0))
	box.add_child(_continue)


## Shows a line the server sent.
func show_line(m: Proto.Dialogue, npc_name: String = "") -> void:
	npc = m.npc
	step = m.step
	options.assign(m.options)
	_answered = false
	_name.text = m.name if m.name != "" else npc_name
	_text.text = m.text
	for child in _rows.get_children():
		child.queue_free() # left in the tree until it goes, so it's never an orphan
	for i in mini(options.size(), MAX_OPTIONS):
		var b := Button.new()
		b.name = "Option%d" % (i + 1)
		b.text = "%d. %s" % [i + 1, options[i]]
		b.alignment = HORIZONTAL_ALIGNMENT_LEFT
		b.focus_mode = Control.FOCUS_NONE # 1-4 and Space must keep going to the game
		b.pressed.connect(choose.bind(i + 1))
		_rows.add_child(b)
	_rows.visible = not options.is_empty()
	_continue.visible = options.is_empty()
	visible = true


## Answers the line shown: 0 continues (only a line with no answers), 1-4 picks an answer shown.
## True if that was an answer it could send.
func choose(option: int) -> bool:
	if not visible or _answered:
		return false
	if option == 0 and not options.is_empty():
		return false
	if option < 0 or option > options.size():
		return false
	_answered = true
	reply_requested.emit(step, option)
	return true


## The player closed it: hides now and asks the server to end the conversation.
func close_box() -> void:
	if not visible:
		return
	visible = false
	close_requested.emit(step)


## The server ended the conversation.
func hide_box() -> void:
	visible = false
	npc = 0
	options.clear()


## A key while the box is open: 1-4 answer, Space continues, Esc closes. True if it used the key.
func handle_key(keycode: Key) -> bool:
	if not visible:
		return false
	match keycode:
		KEY_1, KEY_KP_1:
			choose(1)
		KEY_2, KEY_KP_2:
			choose(2)
		KEY_3, KEY_KP_3:
			choose(3)
		KEY_4, KEY_KP_4:
			choose(4)
		KEY_SPACE:
			choose(0)
		KEY_ESCAPE:
			close_box()
		_:
			return false
	return true


## A click or tap on the box itself (not on an answer) continues a line with no answers.
func _gui_input(event: InputEvent) -> void:
	var button := event as InputEventMouseButton
	if button != null and button.pressed and button.button_index == MOUSE_BUTTON_LEFT:
		choose(0)
		accept_event()


func name_text() -> String:
	return _name.text


func line_text() -> String:
	return _text.text


## The answer buttons (tests).
func option_buttons() -> Array[Button]:
	var out: Array[Button] = []
	for child in _rows.get_children():
		if child is Button and not child.is_queued_for_deletion():
			out.append(child as Button)
	return out


func continue_shown() -> bool:
	return _continue.visible
