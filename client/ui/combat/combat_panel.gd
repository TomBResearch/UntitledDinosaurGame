class_name CombatPanel
extends PanelContainer
## The combat panel: your combat level and HP, what you're fighting with, and the stance toggle.
## The stance buttons only ask (stance_requested); the panel shows the stance the server says you
## have (CLAUDE.md rule 2). Combat level and HP are the server's numbers too.

## The player picked a stance.
signal stance_requested(stance: Proto.Stance)

var stance: Proto.Stance = Proto.Stance.ATTACK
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


func _ready() -> void:
	var group := ButtonGroup.new()
	group.allow_unpress = false
	_attack.button_group = group
	_defend.button_group = group
	_attack.pressed.connect(func() -> void: _ask(Proto.Stance.ATTACK))
	_defend.pressed.connect(func() -> void: _ask(Proto.Stance.DEFEND))
	refresh()


func bind(catalog: ItemCatalog) -> void:
	_catalog = catalog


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


## "Weapon: Bone club (crush, every 2.4 s)", or "Weapon: none (unarmed)".
static func weapon_text(item_id: String, catalog: ItemCatalog) -> String:
	if item_id == "" or catalog == null:
		return "Weapon: none (unarmed)"
	var w := catalog.weapon_of(item_id)
	if w.is_empty():
		return "Weapon: %s (not a weapon)" % catalog.name_of(item_id)
	return "Weapon: %s (%s, every %.1f s)" % [catalog.name_of(item_id), JsonRead.text(w, "style"),
		JsonRead.number(w, "attack_speed_ms") / 1000.0]


## The stance buttons' text (tests).
func attack_button() -> Button:
	return _attack


func defend_button() -> Button:
	return _defend


func level_text() -> String:
	return _level.text


func hp_text() -> String:
	return _hp.text


func weapon_label() -> String:
	return _weapon.text
