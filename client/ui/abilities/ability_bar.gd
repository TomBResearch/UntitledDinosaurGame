class_name AbilityBar
extends HBoxContainer
## The ability bar: your keys 1-4 at the bottom of the screen, each with its ability's name, a
## shade that drains as its cooldown runs out (with the seconds left), and a glow on key 4 while
## your special is armed. Press 1-4, or click or tap a key: the bar only asks (key_pressed), and
## shows what the server says is on each key and when it's ready (CLAUDE.md rule 2).

## The player clicked or tapped key 1-4.
signal key_pressed(key: int)

const KEYS := 4
const KEY_SIZE := Vector2(72, 64)
## The cooldown shade, and the armed glow.
const SHADE_COLOR := Color(0.0, 0.0, 0.0, 0.6)
const ARMED_COLOR := Color(1.0, 0.85, 0.3)
const EMPTY_TEXT := "-"

## The server tick now, for cooldowns (set by the game).
var tick_source: Callable = func() -> float: return 0.0
var tick_hz: int = 20
var _catalog: AbilityCatalog = null
## What's on each key, as the server last said (index key - 1).
var _keys: Array[Proto.AbilityKey] = []
var _buttons: Array[Button] = []
var _shades: Array[ColorRect] = []
var _seconds: Array[Label] = []


func _init() -> void:
	name = "AbilityBar"
	mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_theme_constant_override("separation", 6)
	for i in KEYS:
		var k := Proto.AbilityKey.new()
		k.key = i + 1
		_keys.append(k)
		var b := Button.new()
		b.name = "Key%d" % (i + 1)
		b.custom_minimum_size = KEY_SIZE
		b.focus_mode = Control.FOCUS_NONE # keys 1-4 must keep going to the game
		b.clip_text = true
		b.pressed.connect(func() -> void: key_pressed.emit(i + 1))
		var shade := ColorRect.new()
		shade.name = "Cooldown"
		shade.color = SHADE_COLOR
		shade.mouse_filter = Control.MOUSE_FILTER_IGNORE
		shade.set_anchors_preset(Control.PRESET_FULL_RECT)
		shade.visible = false
		b.add_child(shade)
		var secs := Label.new()
		secs.name = "Seconds"
		secs.mouse_filter = Control.MOUSE_FILTER_IGNORE
		secs.set_anchors_preset(Control.PRESET_FULL_RECT)
		secs.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		secs.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		secs.add_theme_font_size_override("font_size", 22)
		secs.visible = false
		b.add_child(secs)
		add_child(b)
		_buttons.append(b)
		_shades.append(shade)
		_seconds.append(secs)


func bind(catalog: AbilityCatalog) -> void:
	_catalog = catalog
	refresh()


## The server says this is what's on your keys.
func set_keys(m: Proto.Abilities) -> void:
	for k in m.keys:
		if k.key >= 1 and k.key <= KEYS:
			_keys[k.key - 1] = k
	refresh()


## The ability on key (1-4), or "" for none.
func ability_on(key: int) -> String:
	return _keys[key - 1].ability


func is_armed(key: int) -> bool:
	return _keys[key - 1].armed


## Seconds until key is ready (0: ready).
func seconds_left(key: int) -> float:
	var k := _keys[key - 1]
	if k.ability == "":
		return 0.0
	var now: float = tick_source.call()
	return maxf(0.0, (float(k.ready_tick) - now) / float(tick_hz))


## How much of key's cooldown is left, 0 to 1.
func fraction_left(key: int) -> float:
	var k := _keys[key - 1]
	if k.cooldown_ticks <= 0:
		return 0.0
	return clampf(seconds_left(key) * tick_hz / float(k.cooldown_ticks), 0.0, 1.0)


## What key's button says ("1\nDash").
func key_text(key: int) -> String:
	return _buttons[key - 1].text


func button(key: int) -> Button:
	return _buttons[key - 1]


func refresh() -> void:
	for i in KEYS:
		var k := _keys[i]
		var b := _buttons[i]
		var id := k.ability
		var label := _catalog.name_of(id) if _catalog != null and id != "" else EMPTY_TEXT
		b.text = "%d\n%s" % [i + 1, label]
		b.disabled = id == ""
		b.tooltip_text = "%s (%d)\n%s" % [label, i + 1, _catalog.description_of(id)] if _catalog != null and id != "" else ""
		b.modulate = ARMED_COLOR if k.armed else Color.WHITE
		var left := seconds_left(i + 1)
		var frac := fraction_left(i + 1)
		_shades[i].visible = frac > 0.0
		_shades[i].anchor_top = 1.0 - frac
		_shades[i].offset_top = 0.0
		_seconds[i].visible = left > 0.0
		_seconds[i].text = "%d" % ceili(left) if left > 0.0 else ""


func _process(_delta: float) -> void:
	refresh()
