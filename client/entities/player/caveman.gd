class_name CavemanModel
extends Node3D
## The caveman (entities/player/caveman.tscn): the model built by assets-src/models/caveman.py
## (client/assets/models/caveman.glb, docs/design/art.md#the-caveman), drawn from a look and what
## he's wearing. Used by PlayerView in the world, NpcView for Grug and Krag, and the character
## screens' preview.
##
## The .glb holds every option at once, each its own skinned mesh under the one skeleton:
## body__<body type> (torso, arms and head), legs__, hands__ and feet__<body type>,
## hair__<hair style> and hair__<hair style>__capped (cut short under a cap), beard__<beard> and
## gear__<item id>__<body type>. A look shows one body with its legs, hands and feet, one hair style
## and one beard (none for "bald" and "none", which have no mesh), and the worn items that have a
## model for that body type. A worn piece can cover a body part (its node extra udg_covers): gloves
## take the hands' place, boots the feet's, leggings the legs', and a cap swaps the hair for its
## capped cut. Weapons and tools in his hands come from items.glb (ItemModels), bound to the hand
## at his body type's grip socket. Those parts are merged into one mesh, made once per set of parts
## and shared by every caveman showing it, so each caveman is one draw (and one more for his shadow)
## however much he wears and holds. Skin and hair are coloured from the look's
## ids in data/appearance.json through the shader's tint row, never from the art. A body type's
## width is built into its mesh; its height stretches the model here.
##
## Which animation plays, and where in it, is PlayerView's choice (animate); left alone (the
## preview, NPCs) he idles. Holding something long (a spear, staff, fishing spear or shovel) he
## stands, walks and runs with it upright: idle, walk and run play as their _carry versions.

const SHADER := preload("res://entities/player/caveman.gdshader")
const PALETTE := preload("res://assets/models/palette.png")
## The tint row of the palette, square by square (assets-src/models/palette.json "tints"): how far
## the skin tone goes towards the hair colour, then times, then towards white. A test checks these
## match the palette file.
const TINTS: Array[Vector3] = [
	Vector3(0.0, 1.0, 0.0), # skin
	Vector3(0.0, 0.8, 0.0), # skin_shade
	Vector3(1.0, 1.0, 0.0), # hair
	Vector3(1.0, 0.72, 0.0), # hair_shade
	Vector3(0.45, 0.92, 0.0), # stubble
	Vector3(1.0, 1.0, 0.18), # hair_light
	Vector3(0.0, 0.45, 0.0), # skin_dark
]
## Squares across the palette (palette.json "cells").
const PALETTE_CELLS := 16

## The animations in the model. The looping ones are set to loop when the first caveman is ready
## (setting it in caveman.glb.import makes Godot write 600 KB of unused slice settings there).
const IDLE := "idle"
const WALK := "walk"
const RUN := "run"
const HIT := "hit"
const DIE := "die"
const CAST := "cast"
const LOOPING: PackedStringArray = ["idle", "walk", "run", "idle_carry", "walk_carry", "run_carry",
		"chop", "mine", "dig", "fish", "pick", "make"]
const ANIMATIONS: PackedStringArray = ["idle", "walk", "run", "idle_carry", "walk_carry",
		"run_carry", "attack_punch", "attack_club", "attack_spear", "attack_dagger",
		"attack_slingshot", "attack_staff", "cast", "hit", "die", "chop", "mine", "dig", "fish",
		"pick", "make"]
## What idle, walk and run play as while he holds something upright (ItemModels.is_upright). The
## carry versions are the same length, so a stride still matches his speed.
const CARRIED: Dictionary[String, String] = {"idle": "idle_carry", "walk": "walk_carry", "run": "run_carry"}
## The body parts a worn piece can cover (its udg_covers): the ones shown per body type.
const BODY_GROUPS: PackedStringArray = ["legs", "hands", "feet"]
## The bone each hand's held item is bound to.
const HAND_BONES: Dictionary[String, String] = {"main_hand": "hand_r", "off_hand": "hand_l"}
## How long one animation takes to blend into the next (seconds).
const BLEND_S := 0.15

## The gear sockets in the skeleton (bones named socket_<name>), and which hold each equipment
## slot's model (data/items.json; hands and feet have one each side). Ammo isn't drawn.
const SLOT_SOCKETS: Dictionary[String, PackedStringArray] = {
	"head": ["head"],
	"neck": ["neck"],
	"back": ["back"],
	"body": ["body"],
	"legs": ["legs"],
	"hands": ["hands_l", "hands_r"],
	"feet": ["feet_l", "feet_r"],
	"ring": ["ring"],
	"main_hand": ["main_hand"],
	"off_hand": ["off_hand"],
}

var look: Dictionary = {}
## The item ids he's wearing. Until apply_worn is called (the creation preview), he wears a new
## character's starting kit (ItemCatalog.starting_worn); the world sets it from entity_enter.worn.
var worn: Array[String] = []
var _worn_set: bool = false
## Whether something else (PlayerView) chooses his animation; otherwise he idles by himself.
var driven: bool = false

var _material: ShaderMaterial = null
## The one mesh drawn: the parts showing, merged.
var _drawn: MeshInstance3D = null
## The parts showing, by name, in alphabetical order.
var _shown: Array[String] = []
var _showing: Dictionary[String, String] = {"hair": "", "beard": ""}
var _sockets: Dictionary[String, BoneAttachment3D] = {}
## Whether he holds something upright (the _carry animations).
var _carrying: bool = false
var _playing: String = ""
var _idle_s: float = 0.0

## One material per pair of colours, shared by every caveman with them.
static var _materials: Dictionary[String, ShaderMaterial] = {}
## Every part's mesh by name, and the skin that binds them all to the skeleton (from the first
## caveman made; every one is the same .glb).
static var _parts: Dictionary[String, ArrayMesh] = {}
static var _skin: Skin = null
## What each part covers when worn (its node extra udg_covers: "hair", "hands", "feet" or "legs").
static var _covers: Dictionary[String, String] = {}
## The merged mesh for each set of parts (their names joined by "+").
static var _merged: Dictionary[String, ArrayMesh] = {}

@onready var _rig: Node3D = $Rig
@onready var _skeleton: Skeleton3D = $Rig/Armature/Skeleton3D
@onready var _anim: AnimationPlayer = $Rig/AnimationPlayer


func _ready() -> void:
	_anim.callback_mode_process = AnimationMixer.ANIMATION_CALLBACK_MODE_PROCESS_MANUAL
	for anim in LOOPING:
		if _anim.has_animation(anim):
			_anim.get_animation(anim).loop_mode = Animation.LOOP_LINEAR
	for child in _skeleton.get_children():
		var part := child as MeshInstance3D
		if part == null:
			continue
		if not _parts.has(String(part.name)):
			_parts[String(part.name)] = part.mesh as ArrayMesh
			var extras: Variant = part.get_meta("extras", {})
			if extras is Dictionary and (extras as Dictionary).has("udg_covers"):
				_covers[String(part.name)] = str((extras as Dictionary)["udg_covers"])
			if _skin == null:
				_skin = part.skin
		_skeleton.remove_child(part)
		part.free()
	_drawn = MeshInstance3D.new()
	_drawn.name = "Drawn"
	_drawn.skin = _skin
	_skeleton.add_child(_drawn)
	_drawn.skeleton = NodePath("..")
	apply(look if not look.is_empty() else AppearanceCatalog.shared().default_look)
	apply_worn(worn if _worn_set else ItemCatalog.shared().starting_worn)
	animate(IDLE, 0.0, 0.0)
	set_process(not driven)


## Draws a look ({bodyType, skinTone, hairStyle, hairColour, beard}). Unknown ids draw as the
## default (AppearanceCatalog.resolve).
func apply(new_look: Dictionary, catalog: AppearanceCatalog = null) -> void:
	if catalog == null:
		catalog = AppearanceCatalog.shared()
	look = catalog.resolve(new_look)
	if not is_node_ready():
		return
	var size := catalog.body_scale(JsonRead.text(look, "bodyType"))
	scale = Vector3(1.0, size.y, 1.0)
	_showing["hair"] = JsonRead.text(look, "hairStyle")
	_showing["beard"] = JsonRead.text(look, "beard")
	_material = material_for(catalog.colour_of("skinTone", JsonRead.text(look, "skinTone")),
			catalog.colour_of("hairColour", JsonRead.text(look, "hairColour")))
	_drawn.material_override = _material
	_show_parts()


## Draws what he's wearing: each worn item with a model for his body type shows, and the weapon or
## tool in each hand.
func apply_worn(ids: Array[String]) -> void:
	worn = ids.duplicate()
	_worn_set = true
	if is_node_ready():
		_show_parts()


func _show_parts() -> void:
	var body := JsonRead.text(look, "bodyType")
	var covered: Dictionary[String, bool] = {}
	for id in worn:
		var part := "gear__%s__%s" % [id, body]
		if _covers.has(part):
			covered[_covers[part]] = true
	var want: Dictionary[String, bool] = {
		"body__" + body: true,
		"beard__" + _showing["beard"]: true,
	}
	want["hair__" + _showing["hair"] + ("__capped" if covered.has("hair") else "")] = true
	for group in BODY_GROUPS:
		if not covered.has(group):
			want["%s__%s" % [group, body]] = true
	_carrying = false
	for id in worn:
		want["gear__%s__%s" % [id, body]] = true
		var held := held_part(id, body, _skeleton)
		if held != "":
			want[held] = true
			_carrying = _carrying or ItemModels.is_upright(id)
	var shown: Array[String] = []
	for part_name: String in want:
		if _parts.has(part_name):
			shown.append(part_name)
	shown.sort()
	_shown = shown
	_drawn.mesh = merged(shown)


## The part for an item held in his hand, made the first time it's needed: held__<item id>__<body
## type>, the item's model bound wholly to the hand's bone at that body type's grip socket
## (socket_main_hand__<body type> or socket_off_hand__<body type>). "" if it isn't held (no held
## model, or no socket for that body type).
static func held_part(id: String, body: String, skeleton: Skeleton3D) -> String:
	var part_name := "held__%s__%s" % [id, body]
	if _parts.has(part_name):
		return part_name
	var hand := ItemModels.hand_of(id)
	if hand == "" or _skin == null:
		return ""
	var socket_bone := skeleton.find_bone("socket_%s__%s" % [hand, body])
	var bone := skeleton.find_bone(HAND_BONES[hand])
	var bind := -1
	for i in _skin.get_bind_count():
		if _skin.get_bind_bone(i) == bone or _skin.get_bind_name(i) == StringName(HAND_BONES[hand]):
			bind = i
	if socket_bone < 0 or bind < 0:
		return ""
	# The item sits at the socket in the skeleton's rest pose, facing the way he faces; a vertex is
	# stored so that the skin (the hand's pose times its bind pose) puts it there at rest.
	var at_rest := Transform3D(Basis(), skeleton.get_bone_global_rest(socket_bone).origin)
	var to_mesh := (skeleton.get_bone_global_rest(bone) * _skin.get_bind_pose(bind)).affine_inverse() * at_rest
	var arrays := ItemModels.held_mesh(id).surface_get_arrays(0)
	var verts: PackedVector3Array = arrays[Mesh.ARRAY_VERTEX]
	var normals: PackedVector3Array = arrays[Mesh.ARRAY_NORMAL]
	var bones := PackedInt32Array()
	var weights := PackedFloat32Array()
	bones.resize(verts.size() * 4)
	weights.resize(verts.size() * 4)
	for i in verts.size():
		verts[i] = to_mesh * verts[i]
		normals[i] = (to_mesh.basis * normals[i]).normalized()
		bones[i * 4] = bind
		weights[i * 4] = 1.0
	var out := []
	out.resize(Mesh.ARRAY_MAX)
	out[Mesh.ARRAY_VERTEX] = verts
	out[Mesh.ARRAY_NORMAL] = normals
	out[Mesh.ARRAY_TEX_UV] = arrays[Mesh.ARRAY_TEX_UV]
	out[Mesh.ARRAY_BONES] = bones
	out[Mesh.ARRAY_WEIGHTS] = weights
	out[Mesh.ARRAY_INDEX] = arrays[Mesh.ARRAY_INDEX]
	var mesh := ArrayMesh.new()
	mesh.add_surface_from_arrays(Mesh.PRIMITIVE_TRIANGLES, out)
	_parts[part_name] = mesh
	return part_name


## The parts merged into one mesh (made the first time, then shared).
static func merged(part_names: Array[String]) -> ArrayMesh:
	var key := "+".join(part_names)
	if _merged.has(key):
		return _merged[key]
	var mesh := ArrayMesh.new()
	var out := []
	out.resize(Mesh.ARRAY_MAX)
	var flags := 0
	for part_name in part_names:
		var part := _parts[part_name]
		flags |= part.surface_get_format(0) & Mesh.ARRAY_FLAG_USE_8_BONE_WEIGHTS
		var arrays := part.surface_get_arrays(0)
		var base := 0 if out[Mesh.ARRAY_VERTEX] == null else (out[Mesh.ARRAY_VERTEX] as PackedVector3Array).size()
		for i in Mesh.ARRAY_MAX:
			if arrays[i] == null:
				continue
			if i == Mesh.ARRAY_INDEX:
				var idx: PackedInt32Array = arrays[i]
				for k in idx.size():
					idx[k] += base
				arrays[i] = idx
			if out[i] == null:
				out[i] = arrays[i]
			else:
				out[i] += arrays[i]
	if out[Mesh.ARRAY_VERTEX] != null:
		mesh.add_surface_from_arrays(Mesh.PRIMITIVE_TRIANGLES, out, [], {}, flags)
	_merged[key] = mesh
	return mesh


## The material for a skin tone and hair colour (shared between cavemen with the same pair).
static func material_for(skin: Color, hair: Color) -> ShaderMaterial:
	var key := "%s|%s" % [skin.to_html(false), hair.to_html(false)]
	if _materials.has(key):
		return _materials[key]
	var mat := ShaderMaterial.new()
	mat.shader = SHADER
	mat.set_shader_parameter("palette", PALETTE)
	mat.set_shader_parameter("skin_colour", skin)
	mat.set_shader_parameter("hair_colour", hair)
	mat.set_shader_parameter("cells", float(PALETTE_CELLS))
	var tints := PackedVector3Array()
	for t in TINTS:
		tints.append(t)
	while tints.size() < 8:
		tints.append(Vector3(0.0, 1.0, 0.0))
	mat.set_shader_parameter("tints", tints)
	_materials[key] = mat
	return mat


## Shows an animation at `at` seconds into it, `dt_s` after the last call (the blend from the last
## animation moves on by that much). Looping animations wrap round; the others stop on their last
## frame (a death stays down).
func animate(anim: String, at: float, dt_s: float) -> void:
	if _carrying and CARRIED.has(anim):
		anim = CARRIED[anim]
	if _anim == null or not _anim.has_animation(anim):
		return
	var length := _anim.get_animation(anim).length
	var to := fposmod(at, length) if LOOPING.has(anim) else clampf(at, 0.0, length - 0.001)
	var step := minf(maxf(dt_s, 0.0), to) if not LOOPING.has(anim) else maxf(dt_s, 0.0)
	if anim != _playing:
		_anim.play(anim, BLEND_S if _playing != "" and dt_s > 0.0 else 0.0)
		_playing = anim
	var from := to - step
	if LOOPING.has(anim):
		from = fposmod(from, length)
	_anim.seek(from, false)
	_anim.advance(step)


func _process(delta: float) -> void:
	_idle_s += delta
	animate(IDLE, _idle_s, delta)


## Stops idling by himself: PlayerView animates him from now on.
func drive() -> void:
	driven = true
	set_process(false)


## The animation showing (tests).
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


## Every animation in the model (tests).
func animation_names() -> PackedStringArray:
	return _anim.get_animation_list() if _anim != null else PackedStringArray()


## A gear socket (a node that follows its bone: main_hand, hands_l, …; see SLOT_SOCKETS), made the
## first time it's asked for. null if the skeleton has no such socket.
func socket(socket_name: String) -> Node3D:
	if _sockets.has(socket_name):
		return _sockets[socket_name]
	if _skeleton == null or _skeleton.find_bone("socket_" + socket_name) < 0:
		return null
	var a := BoneAttachment3D.new()
	a.name = socket_name
	a.bone_name = "socket_" + socket_name
	_skeleton.add_child(a)
	_sockets[socket_name] = a
	return a


## The worn items that are drawn, in the order he wears them (tests).
func gear_showing() -> Array[String]:
	var out: Array[String] = []
	var body := JsonRead.text(look, "bodyType")
	for id in worn:
		if _shown.has("gear__%s__%s" % [id, body]):
			out.append(id)
	return out


## Whether he holds something upright, so idles, walks and runs carrying it.
func carrying() -> bool:
	return _carrying


## The items in his hands that are drawn (tests).
func held_showing() -> Array[String]:
	var out: Array[String] = []
	var body := JsonRead.text(look, "bodyType")
	for id in worn:
		if _shown.has("held__%s__%s" % [id, body]):
			out.append(id)
	return out


## Which hair style or beard is showing (tests): its id, including "bald" or "none".
func showing(group: String) -> String:
	return _showing.get(group, "")


## The parts showing, by name in alphabetical order (tests).
func parts_showing() -> Array[String]:
	return _shown.duplicate()


## Every part in the model by name (tests).
static func part_names() -> Array[String]:
	return _parts.keys()


## One part's mesh (tests).
static func part_mesh(part_name: String) -> ArrayMesh:
	return _parts.get(part_name)


## The mesh drawn for him (tests).
func drawn() -> MeshInstance3D:
	return _drawn


## Triangles in what's drawn (tests: the 3k budget).
func triangles_showing() -> int:
	var mesh := _drawn.mesh as ArrayMesh if _drawn != null else null
	if mesh == null or mesh.get_surface_count() == 0:
		return 0
	return mesh.surface_get_array_index_len(0) / 3


func skin_colour() -> Color:
	return _material.get_shader_parameter("skin_colour") if _material != null else Color.WHITE


func hair_colour() -> Color:
	return _material.get_shader_parameter("hair_colour") if _material != null else Color.WHITE


func skeleton() -> Skeleton3D:
	return _skeleton
