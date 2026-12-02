class_name CreatureView
extends Node3D
## A creature as the client draws it: a greybox raptor in its data's colour and size, its name and
## combat level over its head, and an HP bar while it's hurt. Like a player, it never decides where
## it is: its position is its MotionTrack at the tick the entity manager passes in, plus any
## ErrorBlend correction. It has a click shape on the node click layer, so a click finds it and the
## camera ignores it. A dead creature lies on its side until the server removes it.

## Greybox sizes at scale 1, in metres (cosmetic).
const BODY_SIZE := Vector3(0.45, 0.45, 1.0)
const BODY_HEIGHT_M := 0.75
const NECK_LENGTH_M := 0.45
const HEAD_SIZE := Vector3(0.28, 0.28, 0.45)
const TAIL_LENGTH_M := 1.1
const LEG_LENGTH_M := 0.6
const LABEL_HEIGHT_M := 1.75
const BAR_HEIGHT_M := 1.55
const SPLAT_HEIGHT_M := 1.0
const NAME_COLOR := Color(1.0, 1.0, 0.55)
## How fast it turns to face where it's going, in radians a second.
const TURN_SPEED := 10.0
## The attack lunge and the fall when it dies (cosmetic).
const LUNGE_S := 0.35
const LUNGE_M := 0.35
const FALL_S := 0.4

var entity_id: int = 0
var creature_id: String = ""
var dead: bool = false
## Who it's attacking (0: nobody), to face them while standing.
var target: int = 0
var track := MotionTrack.new()
var blend := ErrorBlend.new()
var bar := HpBar.new()

var _model := Node3D.new()
var _label := Label3D.new()
var _yaw: float = 0.0
var _target_yaw: float = 0.0
var _lunge_s: float = -1.0
var _fall_s: float = 0.0


## Sets the creature up from its entity_enter, so it can be drawn from the first frame.
func setup(enter: Proto.EntityEnter, tick_hz: int, catalog: CreatureCatalog) -> void:
	entity_id = enter.entity
	creature_id = enter.type_id
	name = "Creature%d" % enter.entity
	if enter.path != null:
		track.add(PathPlayback.from_proto(enter.path, tick_hz))
	else:
		track.add(PathPlayback.stationary(enter.position, 0, tick_hz))
	var s := catalog.scale_of(creature_id)
	_model.name = "Model"
	_model.scale = Vector3.ONE * s
	add_child(_model)
	_build_raptor(catalog.colour_of(creature_id))
	_label.name = "Name"
	_label.text = "%s (level %d)" % [catalog.name_of(creature_id), enter.combat_level]
	_label.modulate = NAME_COLOR
	_label.outline_modulate = Color.BLACK
	_label.outline_size = 8
	_label.font_size = 28
	_label.pixel_size = 0.005
	_label.billboard = BaseMaterial3D.BILLBOARD_ENABLED
	_label.position.y = LABEL_HEIGHT_M * s
	add_child(_label)
	bar.position.y = BAR_HEIGHT_M * s
	add_child(bar)
	bar.set_hp(enter.hp, false)
	_add_click(s)
	set_dead(enter.dead, true)


func label_text() -> String:
	return _label.text


func _build_raptor(colour: Color) -> void:
	var m := StandardMaterial3D.new()
	m.albedo_color = colour
	m.roughness = 0.9
	var parts: Array[Array] = [
		# name, mesh size, position, rotation about x
		["Body", BODY_SIZE, Vector3(0, BODY_HEIGHT_M, 0), 0.0],
		["Neck", Vector3(0.2, NECK_LENGTH_M, 0.2), Vector3(0, BODY_HEIGHT_M + 0.25, -0.5), -0.6],
		["Head", HEAD_SIZE, Vector3(0, BODY_HEIGHT_M + 0.45, -0.78), 0.0],
		["Tail", Vector3(0.18, 0.18, TAIL_LENGTH_M), Vector3(0, BODY_HEIGHT_M + 0.05, BODY_SIZE.z / 2 + TAIL_LENGTH_M / 2 - 0.1), -0.15],
		["LegLeft", Vector3(0.12, LEG_LENGTH_M, 0.12), Vector3(-0.15, LEG_LENGTH_M / 2, 0.05), 0.0],
		["LegRight", Vector3(0.12, LEG_LENGTH_M, 0.12), Vector3(0.15, LEG_LENGTH_M / 2, 0.05), 0.0],
	]
	for p: Array in parts:
		var box := BoxMesh.new()
		box.size = p[1]
		var mi := MeshInstance3D.new()
		mi.name = p[0]
		mi.mesh = box
		mi.material_override = m
		mi.position = p[2]
		mi.rotation.x = p[3]
		_model.add_child(mi)


func _add_click(s: float) -> void:
	var click := StaticBody3D.new()
	click.name = "Click"
	click.collision_layer = 1 << (ResourceNodeView.CLICK_LAYER - 1)
	click.collision_mask = 0
	click.set_meta("entity_id", entity_id)
	click.set_meta("creature", true)
	var shape := CollisionShape3D.new()
	var box := BoxShape3D.new()
	box.size = Vector3(0.9, 1.4, 2.0) * s
	shape.shape = box
	shape.position.y = 0.7 * s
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


## Plays its attack lunge.
func lunge() -> void:
	_lunge_s = 0.0


## Lies down dead, or gets up. instant skips the fall (it entered view already dead).
func set_dead(on: bool, instant: bool = false) -> void:
	dead = on
	bar.set_dead(on)
	_fall_s = FALL_S if on and instant else 0.0
	if not on:
		_model.rotation.z = 0.0


## The lunge's forward offset at a time into it, in metres: out and back.
static func lunge_offset(seconds: float) -> float:
	if seconds < 0.0 or seconds >= LUNGE_S:
		return 0.0
	return sin(seconds / LUNGE_S * PI) * LUNGE_M


## Moves the view to tick t. dt_ms is the real time since the last frame. face is where its target
## stands (or null), to turn towards while it isn't walking.
func update_view(t: float, dt_ms: float, face: Variant = null) -> void:
	var dt_s := dt_ms / 1000.0
	blend.advance(dt_ms)
	position = _drawn_at(t)
	var heading := track.heading_at(t)
	if heading == Vector3.ZERO and face is Vector3:
		heading = (face as Vector3) - position
		heading.y = 0.0
	if heading.length_squared() > 0.0001:
		_target_yaw = atan2(-heading.x, -heading.z)
	_yaw = lerp_angle(_yaw, _target_yaw, minf(TURN_SPEED * dt_s, 1.0))
	_model.rotation.y = _yaw
	_model.position = Vector3.ZERO
	if _lunge_s >= 0.0:
		_lunge_s += dt_s
		_model.position = Vector3(-sin(_yaw), 0.0, -cos(_yaw)) * lunge_offset(_lunge_s)
		if _lunge_s >= LUNGE_S:
			_lunge_s = -1.0
	if dead:
		_fall_s = minf(_fall_s + dt_s, FALL_S)
		_model.rotation.z = PI / 2.0 * _fall_s / FALL_S
	bar.advance(dt_s)
	track.prune(t)


func _drawn_at(t: float) -> Vector3:
	return track.position_at(t) + blend.offset()
