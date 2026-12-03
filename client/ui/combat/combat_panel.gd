class_name CombatPanel
extends PanelContainer
## The combat panel: your combat level and HP, what you're fighting with, and the stance toggle.
## The stance buttons only ask (stance_requested); the panel shows the stance the server says you
## have (CLAUDE.md rule 2). Combat level and HP are the server's numbers too.

## The player picked a stance.
signal stance_requested(stance: Proto.Stance)
## The player turned auto-retaliate on or off.
signal retaliate_requested(on: bool)

var stance: Proto.Stance = Proto.Stance.ATTACK
## Whether auto-retaliate is on, as the server says.
var retaliate: bool = true
var combat_level: int = 0
var hp: int = 0
var max_hp: int = 0
var weapon_id: String = ""
var _catalog: ItemCatalog = null

@onready var _level: Label = $Box/Level
@onready var _hp: Label = $Box/HP
@onready var _weapon: Label = $Box/Weapon
@onready var _attack: Button = $Box/Stances/Attack
@onready var _defend: Button = $Box/Stances/Defend
@onready var _retaliate: CheckButton = $Box/Retaliate


func _ready() -> void:
	var group := ButtonGroup.new()
	group.allow_unpress = false
	_attack.button_group = group
	_defend.button_group = group
	_attack.pressed.connect(func() -> void: _ask(Proto.Stance.ATTACK))
	_defend.pressed.connect(func() -> void: _ask(Proto.Stance.DEFEND))
	_retaliate.toggled.connect(func(on: bool) -> void:
		# Show the server's setting until it answers.
		_retaliate.set_pressed_no_signal(retaliate)
		retaliate_requested.emit(on))
	refresh()


func bind(catalog: ItemCatalog) -> void:
	_catalog = catalog


## The server says this is whether auto-retaliate is on.
func set_retaliate(on: bool) -> void:
	retaliate = on
	refresh()


## The server says this is your stance.
func set_stance(s: Proto.Stance) -> void:
	stance = s
	refresh()


func set_combat_level(level: int) -> void:
	combat_level = level
	refresh()


func set_hp(now: int, most: int) -> void:
	hp = now
	max_hp = most
	refresh()


## What's in your main hand ("" for nothing).
func set_weapon(item_id: String) -> void:
	weapon_id = item_id
	refresh()


func _ask(s: Proto.Stance) -> void:
	# Show the server's stance until it answers.
	refresh()
	stance_requested.emit(s)


func refresh() -> void:
	if not is_node_ready():
		return
	_level.text = "Combat level: %d" % combat_level
	_hp.text = "Hitpoints: %d / %d" % [hp, max_hp]
	_weapon.text = weapon_text(weapon_id, _catalog)
	_attack.set_pressed_no_signal(stance == Proto.Stance.ATTACK)
	_defend.set_pressed_no_signal(stance == Proto.Stance.DEFEND)
	_retaliate.set_pressed_no_signal(retaliate)


## "Weapon: Bone club (crush, every 2.4 s)", "Weapon: Fern slingshot (ranged, every 2.4 s, 10 m)",
## or "Weapon: none (unarmed)".
static func weapon_text(item_id: String, catalog: ItemCatalog) -> String:
	if item_id == "" or catalog == null:
		return "Weapon: none (unarmed)"
	var w := catalog.weapon_of(item_id)
	if w.is_empty():
		return "Weapon: %s (not a weapon)" % catalog.name_of(item_id)
	var text := "Weapon: %s (%s, every %.1f s" % [catalog.name_of(item_id), JsonRead.text(w, "style"),
		JsonRead.number(w, "attack_speed_ms") / 1000.0]
	var range_m := JsonRead.number(w, "range_m")
	if range_m > 0.0:
		text += (", %d m" % int(range_m)) if is_equal_approx(range_m, roundf(range_m)) else (", %.1f m" % range_m)
	return text + ")"


## The stance buttons' text (tests).
func attack_button() -> Button:
	return _attack


func defend_button() -> Button:
	return _defend


func retaliate_button() -> CheckButton:
	return _retaliate


func level_text() -> String:
	return _level.text


func hp_text() -> String:
	return _hp.text


func weapon_label() -> String:
	return _weapon.text
