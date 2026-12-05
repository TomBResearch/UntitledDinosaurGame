class_name SkillsPanel
extends PanelContainer
## The skills panel: every skill with its level and a bar for progress through the level, the XP
## and XP to the next level on hover, and the total level. A boosted skill shows its boosted level
## over its real one in green ("6/4"), with the time left on hover. It shows a PlayerSkills and redraws
## when it changes; it decides nothing (CLAUDE.md rule 2). Its own scene, so it can join the
## inventory and equipment panels in one tabbed window later.

const BAR_HEIGHT := 4.0
const CELL_MIN_WIDTH := 150.0
const LEVEL_COLOR := Color(1.0, 0.9, 0.45)
const MAX_LEVEL_COLOR := Color(0.55, 1.0, 0.45)
const BOOST_COLOR := Color(0.45, 1.0, 0.55)
## How often the hover text of boosted skills is redrawn, for their time left (seconds).
const BOOST_REFRESH_S := 0.5

var skills: PlayerSkills = null
## Your combat level, as the server says (0 until it does).
var combat_level: int = 0
## The server tick now, for boosts' time left (the game sets it; without it they show from tick 0).
var tick_source: Callable = Callable()
var _since_refresh: float = 0.0
var _cells: Array[Control] = []
var _levels: Array[Label] = []
var _bars: Array[ProgressBar] = []
## Your Hunt points and streak, below the totals (made on first use).
var _hunt: Label = null

@onready var _grid: GridContainer = $Box/Grid
@onready var _total: Label = $Box/Total


## Shows these skills (and follows their changes).
func bind(player_skills: PlayerSkills) -> void:
	if skills != null and skills.changed.is_connected(_on_changed):
		skills.changed.disconnect(_on_changed)
	skills = player_skills
	_build()
	skills.changed.connect(_on_changed)
	refresh()


## Redraws every skill and the total.
func refresh() -> void:
	if skills == null:
		return
	for i in skills.count():
		_draw_skill(i)
	_draw_total()


## Shows your combat level beside the total level.
func set_combat_level(level: int) -> void:
	combat_level = level
	if skills != null and is_node_ready():
		_draw_total()


## Shows your Hunt points and Hunting streak (hunt_state) below the totals.
func set_hunt(points: int, streak: int) -> void:
	if _hunt == null:
		_hunt = Label.new()
		_hunt.name = "Hunt"
		$Box.add_child(_hunt)
	_hunt.text = HuntTracker.points_text(points, streak)


## The Hunt points line ("" before the server sends it; tests).
func hunt_text() -> String:
	return _hunt.text if _hunt != null else ""


func _draw_total() -> void:
	_total.text = "Total level: %d" % skills.total_level()
	if combat_level > 0:
		_total.text += "    Combat level: %d" % combat_level


## The text shown for a skill's level (tests).
func level_text(skill: int) -> String:
	return _levels[skill].text


## The hover text for a skill (tests).
func tooltip_of(skill: int) -> String:
	return _cells[skill].tooltip_text


func total_text() -> String:
	return _total.text


func _build() -> void:
	for c in _cells:
		c.queue_free()
	_cells.clear()
	_levels.clear()
	_bars.clear()
	for i in skills.count():
		var cell := PanelContainer.new()
		cell.custom_minimum_size = Vector2(CELL_MIN_WIDTH, 0)
		cell.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		cell.mouse_filter = Control.MOUSE_FILTER_STOP
		cell.add_theme_stylebox_override("panel", StyleBoxEmpty.new())
		var box := VBoxContainer.new()
		box.add_theme_constant_override("separation", 2)
		box.mouse_filter = Control.MOUSE_FILTER_IGNORE
		var row := HBoxContainer.new()
		row.mouse_filter = Control.MOUSE_FILTER_IGNORE
		var name_label := Label.new()
		name_label.text = skills.names[i]
		name_label.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		var level_label := Label.new()
		level_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
		var bar := ProgressBar.new()
		bar.show_percentage = false
		bar.custom_minimum_size = Vector2(0, BAR_HEIGHT)
		bar.max_value = 1.0
		bar.step = 0.0
		bar.mouse_filter = Control.MOUSE_FILTER_IGNORE
		row.add_child(name_label)
		row.add_child(level_label)
		box.add_child(row)
		box.add_child(bar)
		cell.add_child(box)
		_grid.add_child(cell)
		_cells.append(cell)
		_levels.append(level_label)
		_bars.append(bar)


func _draw_skill(i: int) -> void:
	var level := skills.level(i)
	var color := MAX_LEVEL_COLOR if level >= skills.progression.max_level else LEVEL_COLOR
	_levels[i].text = str(level)
	if skills.boost(i) > 0:
		_levels[i].text = "%d/%d" % [skills.boosted_level(i), level]
		color = BOOST_COLOR
	_levels[i].add_theme_color_override("font_color", color)
	_bars[i].value = skills.progress(i)
	_cells[i].tooltip_text = skills.describe(i, _now_tick())


func _now_tick() -> float:
	return tick_source.call() if tick_source.is_valid() else 0.0


func _process(delta: float) -> void:
	if skills == null or not visible:
		return
	_since_refresh += delta
	if _since_refresh < BOOST_REFRESH_S:
		return
	_since_refresh = 0.0
	for i in skills.boosted_skills():
		_cells[i].tooltip_text = skills.describe(i, _now_tick())


func _on_changed(skill: int) -> void:
	if skill < 0:
		refresh()
		return
	_draw_skill(skill)
	_draw_total()
