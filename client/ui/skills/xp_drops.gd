class_name XPDrops
extends Control
## XP drops: "+25 Lumberjacking XP" rises and fades for each xp_gained, so you see XP coming in
## without opening the skills panel. Driven by advance(), so tests run without real time.

## How long a drop shows, and how far it rises in that time.
const LIFE_S := 1.6
const RISE_PX := 48.0
## A drop that arrives while the last one is still near the start goes this far below it, so
## they don't overlap.
const SPACING_PX := 22.0
const COLOR := Color(1.0, 0.9, 0.45)

var _labels: Array[Label] = []
var _ages: PackedFloat64Array = PackedFloat64Array()
var _starts: PackedFloat64Array = PackedFloat64Array()


func _ready() -> void:
	mouse_filter = Control.MOUSE_FILTER_IGNORE


func _process(delta: float) -> void:
	advance(delta)


## Shows a drop for amount XP in a skill.
func add_drop(skill_name: String, amount: int) -> void:
	var label := Label.new()
	label.text = drop_text(skill_name, amount)
	label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	label.add_theme_color_override("font_color", COLOR)
	label.add_theme_color_override("font_outline_color", Color(0, 0, 0, 0.8))
	label.add_theme_constant_override("outline_size", 4)
	label.size = Vector2(size.x, SPACING_PX)
	var start := RISE_PX
	if not _labels.is_empty():
		start = maxf(start, _y(_labels.size() - 1) + SPACING_PX)
	add_child(label)
	_labels.append(label)
	_ages.append(0.0)
	_starts.append(start)
	_place(_labels.size() - 1)


## Moves the drops on by delta seconds, removing finished ones. Returns how many are showing.
func advance(delta: float) -> int:
	var i := 0
	while i < _labels.size():
		_ages[i] += delta
		if _ages[i] >= LIFE_S:
			_labels[i].queue_free()
			_labels.remove_at(i)
			_ages.remove_at(i)
			_starts.remove_at(i)
			continue
		_place(i)
		i += 1
	return _labels.size()


func count() -> int:
	return _labels.size()


## The drops' texts, oldest first (tests).
func texts() -> PackedStringArray:
	var out := PackedStringArray()
	for l in _labels:
		out.append(l.text)
	return out


static func drop_text(skill_name: String, amount: int) -> String:
	return "+%s %s XP" % [PlayerSkills.group_digits(amount), skill_name]


func _y(i: int) -> float:
	return _starts[i] - RISE_PX * (_ages[i] / LIFE_S)


func _place(i: int) -> void:
	var t := _ages[i] / LIFE_S
	_labels[i].position = Vector2(0, _y(i))
	_labels[i].size.x = size.x
	# Fully visible for the first half, then fade out.
	_labels[i].modulate.a = clampf(2.0 - 2.0 * t, 0.0, 1.0)
