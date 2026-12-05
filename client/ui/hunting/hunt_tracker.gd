class_name HuntTracker
extends PanelContainer
## The Hunting task tracker at the top left of the screen: the task's creature and the kills left,
## and your Hunt points and streak. Hidden when you have no task. It shows what the server sends
## (hunt_state) and decides nothing (CLAUDE.md rule 2). It never takes a click or a touch, so it can't
## get in the way of moving.

const TITLE_COLOR := Color(1.0, 0.9, 0.45)
const POINTS_COLOR := Color(0.8, 0.8, 0.75)
const BACKGROUND := Color(0.08, 0.06, 0.04, 0.72)
const PADDING := 8.0
const CORNER := 6

var _task: Label
var _points: Label
var _creatures: CreatureCatalog


func _init(creatures: CreatureCatalog = null) -> void:
	_creatures = creatures if creatures != null else CreatureCatalog.shared()
	name = "HuntTracker"
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	visible = false
	var style := StyleBoxFlat.new()
	style.bg_color = BACKGROUND
	style.set_corner_radius_all(CORNER)
	style.set_content_margin_all(PADDING)
	add_theme_stylebox_override("panel", style)
	var box := VBoxContainer.new()
	box.mouse_filter = Control.MOUSE_FILTER_IGNORE
	box.add_theme_constant_override("separation", 2)
	var title := Label.new()
	title.text = "Hunting task"
	title.add_theme_color_override("font_color", TITLE_COLOR)
	_task = Label.new()
	_points = Label.new()
	_points.add_theme_color_override("font_color", POINTS_COLOR)
	for l: Label in [title, _task, _points]:
		l.mouse_filter = Control.MOUSE_FILTER_IGNORE
		box.add_child(l)
	add_child(box)


## Shows a hunt_state: the task (hidden with none) and the points.
func show_state(m: Proto.HuntState) -> void:
	visible = m.creature != "" and m.kills_left > 0
	_task.text = task_text(m, _creatures)
	_points.text = points_text(m.points, m.streak)


## The tracker's task line ("Small raptor: 17 left"), or "" for no task.
static func task_text(m: Proto.HuntState, creatures: CreatureCatalog) -> String:
	if m.creature == "" or m.kills_left <= 0:
		return ""
	return "%s: %d left" % [creatures.name_of(m.creature), m.kills_left]


## "Hunt points: 40 · streak 3", for the tracker and the skills panel.
static func points_text(points: int, streak: int) -> String:
	return "Hunt points: %d · streak %d" % [points, streak]


## The task line shown (tests).
func shown_task() -> String:
	return _task.text


## The points line shown (tests).
func shown_points() -> String:
	return _points.text
