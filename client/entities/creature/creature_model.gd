class_name CreatureModel
extends Node3D
## A creature's model (docs/design/art.md#the-dinosaurs): client/assets/models/<shape>.glb, built by
## assets-src/models/<shape>.py, where the shape is the creature's data model.shape. One skinned
## mesh on one skeleton, so each creature is one draw (and one more for its shadow). Its body is
## coloured from its data colour through the shader's creature row, never from the art, and its
## data scale sizes this node.
##
## Which animation plays, and where in it, is CreatureView's choice (animate); left alone (tests)
## it shows its first pose.

const SHADER := preload("res://entities/creature/creature.gdshader")
const PALETTE := preload("res://assets/models/palette.png")
## Squares across the palette (palette.json "cells").
const PALETTE_CELLS := 16
## The palette's creature row, square by square (palette.json's colours with a creature_tint):
## the data colour times x, then towards white by y. A test checks these match the palette file.
const TINT_ROW := 6
const TINTS: Array[Vector2] = [
	Vector2(1.0, 0.0), # creature
	Vector2(0.8, 0.0), # creature_shade
	Vector2(0.62, 0.0), # creature_stripe
	Vector2(0.45, 0.0), # creature_dark
	Vector2(1.0, 0.55), # creature_belly
	Vector2(1.0, 0.28), # creature_light
]

const IDLE := "idle"
const WALK := "walk"
const RUN := "run"
const ATTACK := "attack"
const HIT := "hit"
const DIE := "die"
## The animations every creature has, and the ones that loop (set when the first model is ready,
## as the caveman's are: content-pipeline.md#models).
const ANIMATIONS: PackedStringArray = ["idle", "walk", "run", "attack", "hit", "die"]
const LOOPING: PackedStringArray = ["idle", "walk", "run"]
## How long one animation takes to blend into the next (seconds).
const BLEND_S := 0.15

## Each model, at scale 1 (data's model.scale multiplies every length):
## - walk, run: how far it moves in one cycle of its walk or run (two steps). The planted foot travels
##   back that far through the cycle, so CreatureView moves the cycle on by the distance it covers
##   and the feet don't slide (tests/test_creatures.gd measures them).
## - run_from: the path speed (m/s, in the world) from which it runs rather than walks. Its data walk
##   and run speeds are server-only; this sits between them.
## - feet: the bones on the ground (toes); the stride is measured on the first pair (the back feet).
## - label, bar: the heights of its name and HP bar; click: its click box (width, height, length).
## - moves: its own animations beyond ANIMATIONS (the matriarch's), each with where it lands (seconds
##   in) if it's shown with a ground shape, or -1. CreatureView times the part before that to the
##   shape's land tick.
const MODELS: Dictionary[String, Dictionary] = {
	"small_raptor": {
		"walk": 1.152, "run": 1.321, "run_from": 3.0, "feet": ["toe_r", "toe_l"],
		"label": 1.5, "bar": 1.33, "click": Vector3(0.7, 1.2, 1.9), "moves": {},
	},
	"protoceratops": {
		"walk": 0.499, "run": 0.756, "run_from": 2.25, "feet": ["toe_r", "toe_l", "front_toe_r", "front_toe_l"],
		"label": 1.3, "bar": 1.14, "click": Vector3(0.8, 1.0, 1.6), "moves": {},
	},
	"raptor_matriarch": {
		"walk": 1.174, "run": 1.342, "run_from": 3.5, "feet": ["toe_r", "toe_l"],
		"label": 1.45, "bar": 1.32, "click": Vector3(0.75, 1.2, 1.8),
		"moves": {"pounce": 1.0, "tail_sweep": 1.4, "call": -1.0},
	},
}
## The model drawn for a shape this client doesn't know.
const FALLBACK := "small_raptor"

var shape: String = FALLBACK

var _rig: Node3D = null
var _skeleton: Skeleton3D = null
var _anim: AnimationPlayer = null
var _drawn: MeshInstance3D = null
var _playing: String = ""

## One material per colour, shared by every creature in it.
static var _materials: Dictionary[String, ShaderMaterial] = {}
static var _scenes: Dictionary[String, PackedScene] = {}


## The model for a shape, in a colour, at a scale (data/creatures/*.json model).
static func make(model_shape: String, colour: Color, size: float) -> CreatureModel:
	var m := CreatureModel.new()
	m.name = "Model"
	m.shape = model_shape if MODELS.has(model_shape) else FALLBACK
	m.scale = Vector3.ONE * size
	if not _scenes.has(m.shape):
		_scenes[m.shape] = load("res://assets/models/%s.glb" % m.shape) as PackedScene
	m._rig = _scenes[m.shape].instantiate() as Node3D
	m._rig.name = "Rig"
	m.add_child(m._rig)
	m._skeleton = m._rig.get_node("Armature/Skeleton3D") as Skeleton3D
	m._anim = m._rig.get_node("AnimationPlayer") as AnimationPlayer
	m._anim.callback_mode_process = AnimationMixer.ANIMATION_CALLBACK_MODE_PROCESS_MANUAL
	for anim in LOOPING:
		if m._anim.has_animation(anim):
			m._anim.get_animation(anim).loop_mode = Animation.LOOP_LINEAR
	m._drawn = m._skeleton.get_node("body") as MeshInstance3D
	m._drawn.material_override = material_for(colour)
	m.animate(IDLE, 0.0, 0.0)
	return m


## What's known about a shape's model (MODELS), or the fallback's.
static func info(model_shape: String) -> Dictionary:
	return MODELS.get(model_shape, MODELS[FALLBACK])


## The material for a body colour (shared between creatures in the same colour).
static func material_for(colour: Color) -> ShaderMaterial:
	var key := colour.to_html(false)
	if _materials.has(key):
		return _materials[key]
	var mat := ShaderMaterial.new()
	mat.shader = SHADER
	mat.set_shader_parameter("palette", PALETTE)
	mat.set_shader_parameter("body_colour", colour)
	mat.set_shader_parameter("cells", float(PALETTE_CELLS))
	mat.set_shader_parameter("tint_row", float(TINT_ROW))
	var tints := PackedVector2Array()
	for t in TINTS:
		tints.append(t)
	while tints.size() < 8:
		tints.append(Vector2(1.0, 0.0))
	mat.set_shader_parameter("tints", tints)
	_materials[key] = mat
	return mat


## Shows an animation at `at` seconds into it, `dt_s` after the last call (the blend from the last
## animation moves on by that much). Looping animations wrap round; the others stop on their last
## frame (a death stays down).
func animate(anim: String, at: float, dt_s: float) -> void:
	if _anim == null or not _anim.has_animation(anim):
		return
	var looping := LOOPING.has(anim)
	var length := _anim.get_animation(anim).length
	var to := fposmod(at, length) if looping else clampf(at, 0.0, length - 0.001)
	var step := maxf(dt_s, 0.0) if looping else minf(maxf(dt_s, 0.0), to)
	if anim != _playing:
		_anim.play(anim, BLEND_S if _playing != "" and dt_s > 0.0 else 0.0)
		_playing = anim
	var from := to - step
	if looping:
		from = fposmod(from, length)
	_anim.seek(from, false)
	_anim.advance(step)


## The animation showing.
func animation() -> String:
	return _playing


## How far into it (tests).
func animation_position() -> float:
	return _anim.current_animation_position if _anim != null and _anim.current_animation != "" else 0.0


## How long an animation is, in seconds (0 if the model has no such animation).
func animation_length(anim: String) -> float:
	if _anim == null or not _anim.has_animation(anim):
		return 0.0
	return _anim.get_animation(anim).length


func has_animation(anim: String) -> bool:
	return _anim != null and _anim.has_animation(anim)


## Every animation in the model (tests).
func animation_names() -> PackedStringArray:
	return _anim.get_animation_list() if _anim != null else PackedStringArray()


func animation_player() -> AnimationPlayer:
	return _anim


func skeleton() -> Skeleton3D:
	return _skeleton


## The mesh drawn (tests).
func drawn() -> MeshInstance3D:
	return _drawn


## Triangles in the mesh drawn (tests: the budget).
func triangles() -> int:
	var mesh := _drawn.mesh as ArrayMesh if _drawn != null else null
	if mesh == null or mesh.get_surface_count() == 0:
		return 0
	var n := 0
	for s in mesh.get_surface_count():
		n += mesh.surface_get_array_index_len(s) / 3
	return n


func body_colour() -> Color:
	var mat := _drawn.material_override as ShaderMaterial if _drawn != null else null
	return mat.get_shader_parameter("body_colour") if mat != null else Color.WHITE
