class_name PlayerView
extends Node3D
## A player as the client draws it: the caveman (CavemanModel, in their look and what they're
## wearing, animated for what they're doing), a name label with their combat level, and an HP bar
## while they're hurt. It never decides where it is: its position is its MotionTrack at the tick the
## entity manager passes in, plus any ErrorBlend correction still running. Its height comes from
## the path's waypoints (the server sends y), so it follows the navmesh up slopes and steps.
##
## The animation is chosen here from what the server last said (animation_for): dead, an attack or
## a cast, a flinch from a hit, gathering, walking or running along a path, or standing. It's all
## cosmetic (rule 2).

## A foot lands (each step of the walk or run: half a stride, at the foot's contact in the
## animation): the footstep sound.
signal stepped
## The gathering swing reached its strike (STRIKE_AT of the way through each swing): the chop,
## strike, dig or splash. swing counts from 0 each time gathering starts.
signal struck(swing: int)

## How fast the model turns to face where it's going, in radians a second (cosmetic).
const TURN_SPEED := 12.0
## Walking or running: a path at RUN_FROM_M_S or faster runs (players move at 4 m/s,
## data/progression.json, so they run). A step (one foot down) covers WALK_STEP_M or RUN_STEP_M;
## the walk and run animations are one stride (two steps) long, and these are how far the
## caveman's planted foot travels in them, so his feet don't slide (tests/test_caveman.gd).
const RUN_FROM_M_S := 2.6
const WALK_STEP_M := 0.53
const RUN_STEP_M := 0.7
const SELF_NAME_COLOR := Color(1.0, 0.9, 0.45)
## One gathering swing (the chop, mine, dig, fish, pick and make animations are this long).
const GATHER_SWING_S := 0.9
## How far through each gathering swing it strikes (where the animations strike).
const STRIKE_AT := 0.5
## Where the HP bar (between the head and the name) and hit splats go over a player (metres).
const BAR_HEIGHT_M := 1.9
const SPLAT_HEIGHT_M := 1.3
## The box a click on another player hits (for the right-click menu's player options).
const CLICK_SIZE := Vector3(0.8, 1.9, 0.8)
## The attack for each weapon style (data/items.json equip.weapon.style); "" is bare hands.
const ATTACKS: Dictionary[String, String] = {
	"": "attack_punch",
	"crush": "attack_club",
	"stab": "attack_spear",
	"slash": "attack_dagger",
	"ranged": "attack_slingshot",
	"voodoo": "attack_staff",
}
## The gathering animation for each node's skill; "" is making things at a station.
const GATHERS: Dictionary[String, String] = {
	"": "make",
	"lumberjacking": "chop",
	"excavating": "mine",
	"digging": "dig",
	"angling": "fish",
	"herbology": "pick",
}
## Abilities shown as a cast (the staff held high): Bind and Blast.
const CAST_ABILITIES: PackedStringArray = ["bind", "blast"]
## A second attack this soon after one doesn't restart it (a shot's projectile and its hit).
const ATTACK_REPEAT_S := 0.5

var entity_id: int = 0
var is_self: bool = false
var track := MotionTrack.new()
var blend := ErrorBlend.new()

var _yaw: float = 0.0
var _target_yaw: float = 0.0
## Strides walked since they last stood still (one stride is two steps).
var _stride: float = 0.0
## The style of the weapon in their main hand ("" for none), for the attack animation.
var weapon_style: String = ""
## The one-off animation playing (an attack, a cast or a flinch), and how far into it.
var _action: String = ""
var _action_s: float = 0.0
var _dead_s: float = 0.0
var _idle_s: float = 0.0
## Whether they were walking along a path when last drawn.
var moving: bool = false
## The tool shown in their hand while gathering ("" for none: what they wear shows).
var gather_tool: String = ""
## What they wear (item ids), as the server last said.
var _worn: Array[String] = []
## Whether the player is gathering (gather_started until gather_stopped), and for how long.
var gathering: bool = false
var _gather_s: float = 0.0
## The skill of the node being gathered from, for its sound ("" while making things at a station).
var gather_skill: String = ""
var player_name: String = ""
var combat_level: int = 0
var dead: bool = false
## Who they're attacking (0: nobody), to face them while standing.
var target: int = 0
var bar := HpBar.new()
## The ring at their feet while an ability's effect lasts (show_ability), and how long it has left.
var _aura: MeshInstance3D = null
var _aura_s: float = 0.0

@onready var _model: CavemanModel = $Model
@onready var _label: Label3D = $Name
@onready var _bubble: SpeechBubble = $Bubble


func _ready() -> void:
	_model.drive()


## Sets the entity up from its entity_enter, so it can be drawn from the first frame.
func setup(enter: Proto.EntityEnter, tick_hz: int, self_entity: bool) -> void:
	entity_id = enter.entity
	is_self = self_entity
	name = "Player%d" % enter.entity
	player_name = enter.name
	combat_level = enter.combat_level
	dead = enter.dead
	bar.position.y = BAR_HEIGHT_M
	add_child(bar)
	bar.set_hp(enter.hp, false)
	bar.set_dead(enter.dead)
	# Already dead when they come into view: lying down, not falling.
	_dead_s = 60.0 if enter.dead else 0.0
	if enter.path != null:
		track.add(PathPlayback.from_proto(enter.path, tick_hz))
	else:
		track.add(PathPlayback.stationary(enter.position, 0, tick_hz))
	if not is_self:
		_add_click()
	var look := look_of(enter.look)
	if is_node_ready():
		_apply_label(enter.name)
		apply_look(look)
		apply_worn(enter.worn)
	else:
		ready.connect(_apply_label.bind(enter.name), CONNECT_ONE_SHOT)
		ready.connect(apply_look.bind(look), CONNECT_ONE_SHOT)
		ready.connect(apply_worn.bind(enter.worn), CONNECT_ONE_SHOT)


## Another player's click box, on the click layer, so the right-click menu can list them (it isn't
## yours: you never right-click yourself). A left click goes through it to the ground.
func _add_click() -> void:
	if has_node("Click"):
		return
	var click := StaticBody3D.new()
	click.name = "Click"
	click.collision_layer = 1 << (ResourceNodeView.CLICK_LAYER - 1)
	click.collision_mask = 0
	click.set_meta("entity_id", entity_id)
	click.set_meta("player", true)
	var shape := CollisionShape3D.new()
	var box := BoxShape3D.new()
	box.size = CLICK_SIZE
	shape.shape = box
	shape.position.y = CLICK_SIZE.y / 2.0
	click.add_child(shape)
	add_child(click)


## The player entity a physics hit is (another player's click box), or 0.
static func entity_of(collider: Object) -> int:
	if collider == null or not collider.has_meta("player"):
		return 0
	var id: int = collider.get_meta("entity_id")
	return id


func _apply_label(_unused: String = "") -> void:
	_label.text = label_text()
	if is_self:
		_label.modulate = SELF_NAME_COLOR


## "Grug (level 12)": the name with the combat level, as the label shows it.
func label_text() -> String:
	if combat_level <= 0:
		return player_name
	return "%s (level %d)" % [player_name, combat_level]


## Their combat level changed.
func set_combat_level(level: int) -> void:
	combat_level = level
	if is_node_ready():
		_apply_label()


## The ring an ability shows at their feet while its effect lasts, by ability id.
const AURA_COLORS: Dictionary[String, Color] = {
	"dash": Color(1.0, 1.0, 1.0, 0.6),
	"leap": Color(1.0, 0.6, 0.2, 0.6),
	"brace": Color(0.35, 0.65, 1.0, 0.6),
	"bleed": Color(0.85, 0.1, 0.1, 0.6),
	"knockback": Color(0.85, 0.75, 0.5, 0.6),
	"bind": Color(0.6, 0.35, 0.95, 0.6),
	"blast": Color(0.75, 0.45, 1.0, 0.6),
}
const AURA_RADIUS_M := 0.7
## The shortest time a ring shows, so an instant one is still seen.
const AURA_MIN_S := 0.3


## They used an ability whose effect lasts `seconds`: a coloured ring at their feet until then,
## and a cast for Bind and Blast.
func show_ability(id: String, seconds: float) -> void:
	if CAST_ABILITIES.has(id):
		cast()
	if _aura == null:
		_aura = MeshInstance3D.new()
		_aura.name = "Aura"
		var ring := TorusMesh.new()
		ring.inner_radius = AURA_RADIUS_M * 0.85
		ring.outer_radius = AURA_RADIUS_M
		_aura.mesh = ring
		_aura.position.y = 0.1
		var mat := StandardMaterial3D.new()
		mat.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
		mat.transparency = BaseMaterial3D.TRANSPARENCY_ALPHA
		_aura.material_override = mat
		add_child(_aura)
	(_aura.material_override as StandardMaterial3D).albedo_color = AURA_COLORS.get(id, Color(1, 1, 1, 0.6))
	_aura_s = maxf(seconds, AURA_MIN_S)
	_aura.visible = true


## Whether an ability's ring is showing (tests).
func aura_visible() -> bool:
	return _aura != null and _aura.visible


## Plays their attack for the weapon in their hand: a hit they made, or a shot or charm stone
## they let fly. Not again if one only just started (a shot is a projectile, then its hit).
func attack() -> void:
	var anim: String = ATTACKS.get(weapon_style, ATTACKS[""])
	if _action == CavemanModel.CAST:
		return
	if _action.begins_with("attack_") and _action_s < ATTACK_REPEAT_S:
		return
	_start(anim)


## Plays the cast: the staff held high (Bind, Blast).
func cast() -> void:
	_start(CavemanModel.CAST)


## Flinches from a hit that hurt, unless they're busy (attacking, casting, gathering, walking).
func flinch() -> void:
	if dead or gathering or moving or (_action != "" and _action != CavemanModel.HIT):
		return
	_start(CavemanModel.HIT)


func _start(anim: String) -> void:
	_action = anim
	_action_s = 0.0


## Lies down dead (the fall plays), or gets up (respawned).
func set_dead(on: bool) -> void:
	dead = on
	bar.set_dead(on)
	_dead_s = 0.0
	_action = ""


## The weapon style of the main-hand item among worn ids ("" for bare hands or a tool).
static func weapon_style_of(ids: Array[String], items: ItemCatalog = null) -> String:
	if items == null:
		items = ItemCatalog.shared()
	for id in ids:
		if items.slot_of(id) == "main_hand":
			return JsonRead.text(items.weapon_of(id), "style")
	return ""


## The look in an entity_enter as the API's JSON shape, or {} (the default look) if it has none:
## dev players, and players from before looks were sent.
static func look_of(l: Proto.Look) -> Dictionary:
	if l == null:
		return {}
	return {"bodyType": l.body_type, "skinTone": l.skin_tone, "hairStyle": l.hair_style,
			"hairColour": l.hair_colour, "beard": l.beard}


## Draws the caveman with a look ({bodyType, skinTone, hairStyle, hairColour, beard}). Unknown ids
## draw as the default.
func apply_look(look: Dictionary) -> void:
	_model.apply(look)


## Draws what the player is wearing (item ids, from entity_enter and worn_changed).
func apply_worn(ids: Array[String]) -> void:
	_worn = ids.duplicate()
	weapon_style = weapon_style_of(ids)
	if _model != null:
		_model.apply_worn(held_while(ids, gather_tool))


## What the caveman shows of what he wears while gathering with a tool (gather_started.tool_id, ""
## for none): the tool takes the main hand's place until he stops.
static func held_while(ids: Array[String], tool: String, items: ItemCatalog = null) -> Array[String]:
	if tool == "":
		return ids
	if items == null:
		items = ItemCatalog.shared()
	var out: Array[String] = []
	for id in ids:
		if items.slot_of(id) != "main_hand":
			out.append(id)
	out.append(tool)
	return out


func model() -> CavemanModel:
	return _model


## Shows a chat line over the player's head for a few seconds.
func say(text: String) -> void:
	_bubble.say(text)


func bubble() -> SpeechBubble:
	return _bubble


## Hands the entity a new path, drawn at tick t. If the path has already started at t (always, for
## your own character), the jump from where it was drawn is blended out.
func apply_path(path: PathPlayback, t: float) -> void:
	var drawn := _drawn_at(t)
	track.add(path)
	blend.start(drawn - track.position_at(t))


## Puts the entity on a new path with no blend from where it was drawn (a respawn: it jumps).
func teleport(path: PathPlayback) -> void:
	track.add(path)
	blend.reset()


## The clock estimate stepped: blend from where the entity was drawn to where it is now.
func absorb_time_jump(t: float) -> void:
	blend.start(position - track.position_at(t))


## Turns to face a point straight away (your own click, before the server answers).
func face_point(point: Vector3) -> void:
	var dir := point - position
	dir.y = 0.0
	if dir.length_squared() < 0.0001:
		return
	_target_yaw = _yaw_of(dir)
	_yaw = _target_yaw
	if _model != null:
		_model.rotation.y = _yaw


## Starts or stops the gathering animation, facing the node at target. skill is the node's (for the
## strike's sound); making things at a station has none. tool is the item the server says they
## gather with (gather_started.tool_id), shown in their hand until they stop; "" shows what they
## wear. Told again while gathering the same skill (a new tool), the swing carries on.
func set_gathering(on: bool, target: Vector3, skill: String = "", tool: String = "") -> void:
	if not (on and gathering and skill == gather_skill):
		_gather_s = 0.0
	gathering = on
	gather_skill = skill if on else ""
	var holding := tool if on else ""
	if holding != gather_tool:
		gather_tool = holding
		apply_worn(_worn)
	if on:
		face_point(target)


## How many gathering strikes have happened by a time into gathering.
static func strikes_by(seconds: float) -> int:
	return floori(seconds / GATHER_SWING_S - STRIKE_AT) + 1


## Moves the view to tick t. dt_ms is the real time since the last frame. face is where their
## target stands (or null), to turn towards while they aren't walking.
func update_view(t: float, dt_ms: float, face: Variant = null) -> void:
	var dt_s := dt_ms / 1000.0
	blend.advance(dt_ms)
	var before := position
	position = Ground.under(_drawn_at(t))
	var heading := track.heading_at(t)
	var speed := 0.0
	var stepped_now := false
	if heading == Vector3.ZERO and face is Vector3:
		var dir := (face as Vector3) - position
		dir.y = 0.0
		if dir.length_squared() > 0.0001:
			_target_yaw = _yaw_of(dir)
	if heading != Vector3.ZERO:
		_target_yaw = _yaw_of(heading)
		speed = float(track.path_at(t).speed) / 100.0
		var steps := floori(_stride * 2.0)
		_stride += before.distance_to(position) / (2.0 * step_m(speed))
		stepped_now = floori(_stride * 2.0) > steps
	else:
		_stride = 0.0
	_yaw = lerp_angle(_yaw, _target_yaw, minf(TURN_SPEED * dt_s, 1.0))
	_model.rotation.y = _yaw
	if gathering:
		var swings := strikes_by(_gather_s)
		_gather_s += dt_s
		var now := strikes_by(_gather_s)
		if now > swings:
			struck.emit(now - 1)
	if _action != "":
		_action_s += dt_s
		if _action_s >= _model.animation_length(_action):
			_action = ""
	if dead:
		_dead_s += dt_s
	_idle_s += dt_s
	moving = heading != Vector3.ZERO
	var anim := animation_for(moving, speed)
	_model.animate(anim[0] as String, anim[1] as float, dt_s)
	if stepped_now:
		stepped.emit()
	if _aura != null and _aura.visible:
		_aura_s -= dt_s
		_aura.visible = _aura_s > 0.0
	bar.advance(dt_s)
	track.prune(t)


## How far one step goes at a speed (m/s): a walking step or a running one.
static func step_m(speed: float) -> float:
	return RUN_STEP_M if speed >= RUN_FROM_M_S else WALK_STEP_M


## The animation to show now and how far into it (seconds): [name, seconds]. Dead lies down; an
## attack, cast or flinch plays through; then gathering, walking or running (by speed), standing.
func animation_for(walking: bool, speed: float) -> Array:
	if dead:
		return [CavemanModel.DIE, _dead_s]
	if _action != "":
		return [_action, _action_s]
	if gathering:
		return [GATHERS.get(gather_skill, GATHERS[""]), fposmod(_gather_s, GATHER_SWING_S)]
	if walking:
		var gait := CavemanModel.RUN if speed >= RUN_FROM_M_S else CavemanModel.WALK
		return [gait, fposmod(_stride, 1.0) * _model.animation_length(gait)]
	return [CavemanModel.IDLE, _idle_s]


func _drawn_at(t: float) -> Vector3:
	return track.position_at(t) + blend.offset()


## The yaw that points the model's front (−Z) along dir.
static func _yaw_of(dir: Vector3) -> float:
	return atan2(-dir.x, -dir.z)
