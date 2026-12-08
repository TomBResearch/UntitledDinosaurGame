class_name CreatureView
extends Node3D
## A creature as the client draws it: its model (CreatureModel: its data's shape, in its data's
## colour and size, animated for what it's doing), its name and combat level over its head, and an
## HP bar while it's hurt. Like a player, it never decides where it is: its position is its
## MotionTrack at the tick the entity manager passes in, plus any ErrorBlend correction. It has a
## click shape on the node click layer, so a click finds it and the camera ignores it.
##
## The animation is chosen here from what the server last said (animation_for): dead (it falls and
## lies there until the server removes it), a move of its own (the matriarch's pounce, tail sweep
## and call), a bite, a flinch from a hit, walking or running along a path, or standing. It's all
## cosmetic (rule 2): the server says when it attacks, is hit, casts a ground attack (ground_shape's
## source and attack) or calls (creature_call), and this shows it.

const SPLAT_HEIGHT_M := 1.0
const NAME_COLOR := Color(1.0, 1.0, 0.55)
## How fast it turns to face where it's going, in radians a second.
const TURN_SPEED := 10.0
## A bite this soon after one doesn't restart it.
const ATTACK_REPEAT_S := 0.3
## How far into the pounce (as a share of the time to its landing) it leaves the ground: the leap's
## path is drawn held back until then and caught up by the landing, so it crouches where it stands
## and flies the whole way (CreatureModel.MODELS moves).
const POUNCE_TAKEOFF := 0.4

var entity_id: int = 0
var creature_id: String = ""
var dead: bool = false
## Who it's attacking (0: nobody), to face them while standing.
var target: int = 0
## Whether it was walking along a path when last drawn.
var moving: bool = false
var track := MotionTrack.new()
var blend := ErrorBlend.new()
var bar := HpBar.new()

var _model: CreatureModel = null
var _info: Dictionary = {}
var _size: float = 1.0
var _label := Label3D.new()
var _yaw: float = 0.0
var _target_yaw: float = 0.0
## Cycles of its walk or run since it last stood still.
var _stride: float = 0.0
## The one-off animation playing (an attack, a flinch or one of its moves), and how long since it
## started (seconds). A move shown with a ground shape plays its part up to the landing over
## _land_s (when the shape lands) rather than at its own pace, then the rest at its own pace.
var _action: String = ""
var _action_s: float = 0.0
var _land_at: float = -1.0
var _land_s: float = -1.0
## Where a pounce took off from (drawn), while it's in the air.
var _leap_from: Variant = null
var _dead_s: float = 0.0
var _idle_s: float = 0.0
## Bound (rooted): a ring of glowing glyphs at its feet while it lasts.
var _root: MeshInstance3D = null
var _root_s: float = 0.0

## The bind's ring (cosmetic).
const ROOT_COLOUR := Color(0.6, 0.35, 0.95, 0.75)
const ROOT_RADIUS_M := 0.8


## Sets the creature up from its entity_enter, so it can be drawn from the first frame.
func setup(enter: Proto.EntityEnter, tick_hz: int, catalog: CreatureCatalog) -> void:
	entity_id = enter.entity
	creature_id = enter.type_id
	name = "Creature%d" % enter.entity
	if enter.path != null:
		track.add(PathPlayback.from_proto(enter.path, tick_hz))
	else:
		track.add(PathPlayback.stationary(enter.position, 0, tick_hz))
	_size = catalog.scale_of(creature_id)
	var shape := catalog.shape_of(creature_id)
	_info = CreatureModel.info(shape)
	_model = CreatureModel.make(shape, catalog.colour_of(creature_id), _size)
	add_child(_model)
	_label.name = "Name"
	_label.text = "%s (level %d)" % [catalog.name_of(creature_id), enter.combat_level]
	_label.modulate = NAME_COLOR
	_label.outline_modulate = Color.BLACK
	_label.outline_size = 8
	_label.font_size = 28
	_label.pixel_size = 0.005
	_label.billboard = BaseMaterial3D.BILLBOARD_ENABLED
	_label.position.y = (_info["label"] as float) * _size
	add_child(_label)
	bar.position.y = (_info["bar"] as float) * _size
	add_child(bar)
	bar.set_hp(enter.hp, false)
	_add_click((_info["click"] as Vector3) * _size)
	set_dead(enter.dead, true)


func label_text() -> String:
	return _label.text


func model() -> CreatureModel:
	return _model


func _add_click(size: Vector3) -> void:
	var click := StaticBody3D.new()
	click.name = "Click"
	click.collision_layer = 1 << (ResourceNodeView.CLICK_LAYER - 1)
	click.collision_mask = 0
	click.set_meta("entity_id", entity_id)
	click.set_meta("creature", true)
	var shape := CollisionShape3D.new()
	var box := BoxShape3D.new()
	box.size = size
	shape.shape = box
	shape.position.y = size.y / 2.0
	click.add_child(shape)
	add_child(click)


## Whether a physics hit is a creature's click shape.
static func is_creature(collider: Object) -> bool:
	return collider != null and collider.has_meta("creature")


## Hands the creature a new path, drawn at tick t (see PlayerView.apply_path).
func apply_path(path: PathPlayback, t: float) -> void:
	var drawn := _drawn_at(t)
	track.add(path)
	blend.start(drawn - track.position_at(t))


## The clock estimate stepped: blend from where it was drawn to where it is now.
func absorb_time_jump(t: float) -> void:
	blend.start(position - track.position_at(t))


## Plays its bite (it hit someone). Not while one of its own moves plays, and not again if one
## only just started.
func attack() -> void:
	if dead or _is_move(_action):
		return
	if _action == CreatureModel.ATTACK and _action_s < ATTACK_REPEAT_S:
		return
	_start(CreatureModel.ATTACK)


## Flinches from a hit that hurt, unless it's busy (biting, walking, one of its moves).
func flinch() -> void:
	if dead or moving or (_action != "" and _action != CreatureModel.HIT):
		return
	_start(CreatureModel.HIT)


## Plays one of its own moves (the matriarch's pounce or tail sweep, from the ground shape she
## cast), landing land_in_s seconds from now: the part of it before its landing is stretched or
## squeezed to fit. A move this model doesn't have is ignored.
func special(move: String, land_in_s: float) -> void:
	var moves: Dictionary = _info.get("moves", {})
	if dead or not moves.has(move) or not _model.has_animation(move):
		return
	_start(move)
	var land := moves[move] as float
	if land > 0.0:
		_land_at = land
		_land_s = maxf(land_in_s, 0.0) # 0: too late for the build-up, so from the landing on
	if move == "pounce":
		_leap_from = position


## Calls for help (creature_call): its call, if it has one.
func call_out() -> void:
	special("call", -1.0)


func _start(anim: String) -> void:
	_action = anim
	_action_s = 0.0
	_land_at = -1.0
	_land_s = -1.0
	_leap_from = null


func _is_move(anim: String) -> bool:
	return anim != "" and (_info.get("moves", {}) as Dictionary).has(anim)


## Falls down dead, or gets up. instant skips the fall (it entered view already dead).
func set_dead(on: bool, instant: bool = false) -> void:
	dead = on
	bar.set_dead(on)
	_dead_s = _model.animation_length(CreatureModel.DIE) if on and instant else 0.0
	_start("")


## How far into the one-off animation playing it is (seconds of the animation): a move's
## build-up runs to its landing in the time the server gave, the rest at its own pace.
func action_position() -> float:
	if _land_at < 0.0:
		return _action_s
	if _land_s <= 0.0:
		return _land_at + _action_s
	if _action_s < _land_s:
		return _action_s / _land_s * _land_at
	return _land_at + (_action_s - _land_s)


## The animation to show now and how far into it (seconds): [name, seconds]. Dead falls and lies
## there; a move, bite or flinch plays through; then walking or running (by speed), or standing.
func animation_for(walking: bool, speed: float) -> Array:
	if dead:
		return [CreatureModel.DIE, _dead_s]
	if _action != "":
		return [_action, action_position()]
	if walking:
		var gait := gait_for(speed)
		return [gait, fposmod(_stride, 1.0) * _model.animation_length(gait)]
	return [CreatureModel.IDLE, _idle_s]


## Its walk or its run, for a path's speed (m/s).
func gait_for(speed: float) -> String:
	return CreatureModel.RUN if speed >= (_info["run_from"] as float) else CreatureModel.WALK


## How far one cycle of a gait takes it (metres, at its size).
func stride_m(gait: String) -> float:
	return (_info[gait] as float) * _size


## It was bound (rooted) for `seconds`: a ring of glyphs at its feet until then.
func show_root(seconds: float) -> void:
	if _root == null:
		_root = MeshInstance3D.new()
		_root.name = "Root"
		var ring := TorusMesh.new()
		ring.inner_radius = ROOT_RADIUS_M * 0.8
		ring.outer_radius = ROOT_RADIUS_M
		ring.rings = 12
		ring.ring_segments = 4
		_root.mesh = ring
		_root.position.y = 0.08
		var mat := StandardMaterial3D.new()
		mat.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
		mat.transparency = BaseMaterial3D.TRANSPARENCY_ALPHA
		mat.albedo_color = ROOT_COLOUR
		_root.material_override = mat
		add_child(_root)
	_root_s = maxf(seconds, 0.0)
	_root.visible = _root_s > 0.0


## Counts the bind's ring down by dt_s seconds, turning it slowly; it goes when the bind ends.
func advance_root(dt_s: float) -> void:
	if _root != null and _root.visible:
		_root_s -= dt_s
		_root.rotation.y += dt_s * 1.5
		_root.visible = _root_s > 0.0 and not dead


## Whether the bind's ring is showing (tests).
func root_visible() -> bool:
	return _root != null and _root.visible


## Moves the view to tick t. dt_ms is the real time since the last frame. face is where its target
## stands (or null), to turn towards while it isn't walking.
func update_view(t: float, dt_ms: float, face: Variant = null) -> void:
	var dt_s := dt_ms / 1000.0
	advance_root(dt_s)
	blend.advance(dt_ms)
	var before := position
	position = Ground.under(_drawn_at(t))
	var heading := track.heading_at(t)
	var speed := 0.0
	if heading == Vector3.ZERO and face is Vector3:
		heading = (face as Vector3) - position
		heading.y = 0.0
		moving = false
	else:
		moving = heading != Vector3.ZERO
	if heading.length_squared() > 0.0001:
		_target_yaw = atan2(-heading.x, -heading.z)
	if moving:
		speed = float(track.path_at(t).speed) / 100.0
		var travelled := Vector2(position.x - before.x, position.z - before.z).length()
		_stride += travelled / stride_m(gait_for(speed))
	else:
		_stride = 0.0
	_yaw = lerp_angle(_yaw, _target_yaw, minf(TURN_SPEED * dt_s, 1.0))
	_model.rotation.y = _yaw
	if _action != "":
		_action_s += dt_s
		if action_position() >= _model.animation_length(_action):
			_start("")
	if dead:
		_dead_s += dt_s
	_idle_s += dt_s
	_model.position = _leap_offset()
	var anim := animation_for(moving, speed)
	_model.animate(anim[0] as String, anim[1] as float, dt_s)
	bar.advance(dt_s)
	track.prune(t)


## While a pounce is in the air: how far the model is drawn from where its path has it (the path
## runs straight and steady from the cast to the landing; the model holds back while it crouches,
## then catches up as it flies, landing together).
func _leap_offset() -> Vector3:
	if _action != "pounce" or not (_leap_from is Vector3) or _land_s <= 0.0:
		return Vector3.ZERO
	var u := clampf(_action_s / _land_s, 0.0, 1.0)
	if u <= 0.0 or u >= 1.0:
		return Vector3.ZERO
	var flown := clampf((u - POUNCE_TAKEOFF) / (1.0 - POUNCE_TAKEOFF), 0.0, 1.0)
	var along := position - (_leap_from as Vector3)
	along.y = 0.0
	return along * (flown / u - 1.0)


func _drawn_at(t: float) -> Vector3:
	return track.position_at(t) + blend.offset()
