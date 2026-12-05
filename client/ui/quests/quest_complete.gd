class_name QuestCompleteBox
extends PanelContainer
## The small "Quest complete!" message at the top of the screen: the quest's name, its rewards, and a
## note if some of them went to the bank or the ground. It shows for LIFE_S seconds, or until it's
## clicked or tapped. Driven by advance(), so tests run without real time.

const LIFE_S := 8.0
const WIDTH := 320.0
## It fades out over the last FADE_S seconds.
const FADE_S := 1.0
const TITLE_COLOR := Color(1.0, 0.9, 0.45)
const BANK_NOTE := "Your inventory was full: some rewards went to your bank."
const GROUND_NOTE := "Your inventory and bank were full: some rewards are on the ground at your feet."

var _age: float = 0.0
var _title := Label.new()
var _name := Label.new()
var _rewards := Label.new()
var _note := Label.new()


func _init() -> void:
	visible = false
	mouse_filter = Control.MOUSE_FILTER_STOP
	custom_minimum_size = Vector2(WIDTH, 0)
	var style := StyleBoxFlat.new()
	style.bg_color = Color(0.08, 0.06, 0.04, 0.9)
	style.border_color = Color(TITLE_COLOR, 0.7)
	style.set_border_width_all(1)
	style.set_corner_radius_all(6)
	style.set_content_margin_all(12)
	add_theme_stylebox_override("panel", style)
	var box := VBoxContainer.new()
	box.mouse_filter = Control.MOUSE_FILTER_IGNORE
	box.add_theme_constant_override("separation", 4)
	_title.text = "Quest complete!"
	_title.add_theme_font_size_override("font_size", 20)
	_title.add_theme_color_override("font_color", TITLE_COLOR)
	for l: Label in [_title, _name, _rewards, _note]:
		l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		l.mouse_filter = Control.MOUSE_FILTER_IGNORE
		l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		# A width up front, so wrapping doesn't measure the text one word per line.
		l.custom_minimum_size = Vector2(WIDTH - 24.0, 0)
		box.add_child(l)
	_note.add_theme_color_override("font_color", Color(1.0, 0.75, 0.5))
	add_child(box)


## Puts it at the top centre of its parent, y pixels down, growing downwards to fit.
func place_at_top(y: float) -> void:
	anchor_left = 0.5
	anchor_right = 0.5
	anchor_top = 0.0
	anchor_bottom = 0.0
	offset_left = -WIDTH / 2.0
	offset_right = WIDTH / 2.0
	offset_top = y
	offset_bottom = y
	grow_horizontal = Control.GROW_DIRECTION_BOTH
	grow_vertical = Control.GROW_DIRECTION_END


## Shows it for a quest: its name, the reward lines, and where rewards went if not all fitted.
func show_quest(quest_name: String, rewards: PackedStringArray, bank: bool, ground: bool) -> void:
	_name.text = quest_name
	_rewards.text = "\n".join(rewards)
	_rewards.visible = not rewards.is_empty()
	_note.text = GROUND_NOTE if ground else (BANK_NOTE if bank else "")
	_note.visible = _note.text != ""
	_age = 0.0
	modulate.a = 1.0
	visible = true
	offset_bottom = offset_top
	reset_size()


## Moves it on by delta seconds; it hides when its time is up. Returns whether it's showing.
func advance(delta: float) -> bool:
	if not visible:
		return false
	_age += delta
	if _age >= LIFE_S:
		visible = false
		return false
	modulate.a = clampf((LIFE_S - _age) / FADE_S, 0.0, 1.0)
	return true


## Everything it says, one line each (tests).
func text() -> String:
	var parts := PackedStringArray()
	for l: Label in [_title, _name, _rewards, _note]:
		if l.visible and l.text != "":
			parts.append(l.text)
	return "\n".join(parts)


func _process(delta: float) -> void:
	advance(delta)


func _gui_input(event: InputEvent) -> void:
	var click := event is InputEventMouseButton and (event as InputEventMouseButton).pressed
	if click or event is InputEventScreenTouch and (event as InputEventScreenTouch).pressed:
		visible = false
		accept_event()
