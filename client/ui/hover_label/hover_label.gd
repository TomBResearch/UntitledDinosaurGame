class_name HoverLabel
extends PanelContainer
## The small label by the mouse saying what a left click would do ("Chop Fern tree"). The game
## screen says what and where; this only draws it, just below and right of the pointer, flipping
## to the other side near the right or bottom edge so it stays on screen. It never takes clicks.

## Where the label sits from the pointer's tip, so the cursor doesn't cover it.
const OFFSET := Vector2(16, 20)
## The gap kept from the screen's edges.
const EDGE := 2.0

var _text := Label.new()


func _init() -> void:
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	visible = false
	var bg := StyleBoxFlat.new()
	bg.bg_color = Color(0, 0, 0, 0.6)
	bg.set_corner_radius_all(3)
	bg.content_margin_left = 6
	bg.content_margin_right = 6
	bg.content_margin_top = 2
	bg.content_margin_bottom = 3
	add_theme_stylebox_override("panel", bg)
	var settings := LabelSettings.new()
	settings.font_size = 14
	settings.outline_size = 3
	settings.outline_color = Color(0, 0, 0, 0.8)
	_text.label_settings = settings
	_text.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(_text)


## What the label says now ("" when hidden).
func text() -> String:
	return _text.text if visible else ""


## Shows text by the pointer at at (viewport coordinates), or hides it if text is "".
func show_text(words: String, at: Vector2) -> void:
	if words == "":
		hide_label()
		return
	if words != _text.text:
		_text.text = words
		size = Vector2.ZERO
		reset_size()
	visible = true
	follow(at)


## Moves a shown label to follow the pointer at at.
func follow(at: Vector2) -> void:
	if visible:
		position = placed(at, get_combined_minimum_size(), get_viewport_rect().size)


func hide_label() -> void:
	visible = false


## Where a label of size label goes for a pointer at at on a screen of size screen: below and
## right of it, or flipped left or up when that would run off the screen, and never off the
## top-left corner.
static func placed(at: Vector2, label: Vector2, screen: Vector2) -> Vector2:
	var p := at + OFFSET
	if p.x + label.x > screen.x - EDGE:
		p.x = at.x - OFFSET.x - label.x
	if p.y + label.y > screen.y - EDGE:
		p.y = at.y - label.y - EDGE
	return Vector2(maxf(p.x, EDGE), maxf(p.y, EDGE))
