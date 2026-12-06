class_name PlayerView
extends Node3D
## A player as the client draws it: the placeholder caveman (CavemanModel, in what they're wearing),
## a name label with their combat level, and an HP bar while they're hurt. It never decides where it is: its position is its MotionTrack at the tick the
## entity manager passes in, plus any ErrorBlend correction still running. Its height comes from
## the path's waypoints (the server sends y), so it follows the navmesh up slopes and steps.

## A foot lands (once per bob of the walk, every BOB_STRIDE_M walked): the footstep sound.
signal stepped
## The gathering swing reached the bottom of its lean (STRIKE_AT of the way through each swing):
## the chop, strike, dig or splash. swing counts from 0 each time gathering starts.
signal struck(swing: int)

## How fast the model turns to face where it's going, in radians a second (cosmetic).
const TURN_SPEED := 12.0
## A small up-and-down bob while walking, so you can see who is moving (cosmetic).
const BOB_HEIGHT_M := 0.05
const BOB_STRIDE_M := 0.9
const SELF_NAME_COLOR := Color(1.0, 0.9, 0.45)
## The gathering animation: a lean forward and back, like a chop or a dig (cosmetic).
const GATHER_SWING_S := 0.9
const GATHER_LEAN_RAD := 0.35
## How far through each gathering swing it strikes: where the lean is deepest.
const STRIKE_AT := 0.5
## Where the HP bar (between the head and the name) and hit splats go over a player (metres).
const BAR_HEIGHT_M := 1.9
const SPLAT_HEIGHT_M := 1.3
## The attack swing and the fall when they die (cosmetic).
## The box a click on another player hits (for the right-click menu's player options).
const CLICK_SIZE := Vector3(0.8, 1.9, 0.8)
const SWING_S := 0.4
const SWING_LEAN_RAD := 0.5
const FALL_S := 0.5

var entity_id: int = 0
var is_self: bool = false
var track := MotionTrack.new()
var blend := ErrorBlend.new()

var _yaw: float = 0.0
var _target_yaw: float = 0.0
var _walked_m: float = 0.0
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
var _swing_s: float = -1.0
var _fall_s: float = 0.0
## The ring at their feet while an ability's effect lasts (show_ability), and how long it has left.
var _aura: MeshInstance3D = null
var _aura_s: float = 0.0

@onready var _model: CavemanModel = $Model
@onready var _label: Label3D = $Name
@onready var _bubble: SpeechBubble = $Bubble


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
	_fall_s = FALL_S if enter.dead else 0.0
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


## They used an ability whose effect lasts `seconds`: a coloured ring at their feet until then.
func show_ability(id: String, seconds: float) -> void:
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


## Plays the attack swing.
func swing() -> void:
	_swing_s = 0.0


## Lies down dead, or gets up (respawned).
func set_dead(on: bool) -> void:
	dead = on
	bar.set_dead(on)
	_fall_s = 0.0
	if not on and _model != null:
		_model.rotation.z = 0.0


## The swing's forward lean at a time into it, in radians: forward and back.
static func swing_lean(seconds: float) -> float:
	if seconds < 0.0 or seconds >= SWING_S:
		return 0.0
	return sin(seconds / SWING_S * PI) * SWING_LEAN_RAD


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
	_model.apply_worn(ids)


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
## strike's sound); making things at a station has none.
func set_gathering(on: bool, target: Vector3, skill: String = "") -> void:
	gathering = on
	gather_skill = skill if on else ""
	_gather_s = 0.0
	if on:
		face_point(target)
	elif _model != null:
		_model.rotation.x = 0.0


## How many gathering strikes have happened by a time into gathering.
static func strikes_by(seconds: float) -> int:
	return floori(seconds / GATHER_SWING_S - STRIKE_AT) + 1


## The gathering lean at a time into the swing, in radians: 0 at the start of each swing.
static func gather_lean(seconds: float) -> float:
	return sin(fposmod(seconds, GATHER_SWING_S) / GATHER_SWING_S * TAU - PI / 2.0) * GATHER_LEAN_RAD / 2.0 + GATHER_LEAN_RAD / 2.0


## Moves the view to tick t. dt_ms is the real time since the last frame. face is where their
## target stands (or null), to turn towards while they aren't walking.
func update_view(t: float, dt_ms: float, face: Variant = null) -> void:
	blend.advance(dt_ms)
	var before := position
	position = _drawn_at(t)
	var heading := track.heading_at(t)
	if heading == Vector3.ZERO and face is Vector3:
		var dir := (face as Vector3) - position
		dir.y = 0.0
		if dir.length_squared() > 0.0001:
			_target_yaw = _yaw_of(dir)
	if heading != Vector3.ZERO:
		_target_yaw = _yaw_of(heading)
		var moved := before.distance_to(position)
		var strides := floori(_walked_m / BOB_STRIDE_M)
		_walked_m += moved
		if floori(_walked_m / BOB_STRIDE_M) > strides:
			stepped.emit()
	else:
		_walked_m = 0.0
	_yaw = lerp_angle(_yaw, _target_yaw, minf(TURN_SPEED * dt_ms / 1000.0, 1.0))
	_model.rotation.y = _yaw
	_model.position.y = absf(sin(_walked_m * PI / BOB_STRIDE_M)) * BOB_HEIGHT_M
	if gathering:
		var swings := strikes_by(_gather_s)
		_gather_s += dt_ms / 1000.0
		_model.rotation.x = -gather_lean(_gather_s)
		var now := strikes_by(_gather_s)
		if now > swings:
			struck.emit(now - 1)
	elif _swing_s >= 0.0:
		_swing_s += dt_ms / 1000.0
		_model.rotation.x = -swing_lean(_swing_s)
		if _swing_s >= SWING_S:
			_swing_s = -1.0
			_model.rotation.x = 0.0
	if dead:
		_fall_s = minf(_fall_s + dt_ms / 1000.0, FALL_S)
		_model.rotation.z = PI / 2.0 * _fall_s / FALL_S
	if _aura != null and _aura.visible:
		_aura_s -= dt_ms / 1000.0
		_aura.visible = _aura_s > 0.0
	bar.advance(dt_ms / 1000.0)
	track.prune(t)


func _drawn_at(t: float) -> Vector3:
	return track.position_at(t) + blend.offset()


## The yaw that points the model's front (−Z) along dir.
static func _yaw_of(dir: Vector3) -> float:
	return atan2(-dir.x, -dir.z)
