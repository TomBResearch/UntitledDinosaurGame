class_name NpcView
extends Node3D
## An NPC as the client draws it: the placeholder caveman in the look and clothes its data gives
## (data/npcs/), its name over its head, facing the way the server says (npc_facing). NPCs stand
## still where the region placed them. It has a click shape on the node click layer, so a click
## finds it and the camera ignores it; a left click is Talk-to.

const CAVEMAN_SCENE := preload("res://entities/player/caveman.tscn")
## Where the name sits, and the click box's size, in metres (cosmetic).
const LABEL_HEIGHT_M := 2.15
const CLICK_SIZE := Vector3(0.9, 1.9, 0.9)
const NAME_COLOR := Color(1.0, 1.0, 0.55)

var entity_id: int = 0
var npc_id: String = ""

var _model: CavemanModel = null
var _label := Label3D.new()


## Sets the NPC up from its entity_enter.
func setup(enter: Proto.EntityEnter, catalog: NpcCatalog) -> void:
	entity_id = enter.entity
	npc_id = enter.type_id
	name = "Npc%d" % enter.entity
	position = Ground.under(Vector3(enter.position) / 100.0)
	_model = CAVEMAN_SCENE.instantiate()
	_model.name = "Model"
	_model.look = catalog.look_of(npc_id)
	_model.apply_worn(catalog.worn_of(npc_id))
	add_child(_model)
	_label.name = "Name"
	_label.text = enter.name if enter.name != "" else catalog.name_of(npc_id)
	_label.modulate = NAME_COLOR
	_label.outline_modulate = Color.BLACK
	_label.outline_size = 12
	_label.font_size = 40
	_label.pixel_size = 0.0011
	_label.fixed_size = true
	_label.no_depth_test = true
	_label.billboard = BaseMaterial3D.BILLBOARD_ENABLED
	_label.position.y = LABEL_HEIGHT_M
	add_child(_label)
	_add_click()


## Turns it to face yaw (256ths of a turn, counter-clockwise from -Z, as npc_facing sends it).
func set_facing(yaw: int) -> void:
	_model.rotation.y = facing_radians(yaw)


## npc_facing's 256ths of a turn in radians.
static func facing_radians(yaw: int) -> float:
	return float(yaw & 0xff) / 256.0 * TAU


func facing() -> float:
	return _model.rotation.y


func label_text() -> String:
	return _label.text


func model() -> CavemanModel:
	return _model


func _add_click() -> void:
	var click := StaticBody3D.new()
	click.name = "Click"
	click.collision_layer = 1 << (ResourceNodeView.CLICK_LAYER - 1)
	click.collision_mask = 0
	click.set_meta("entity_id", entity_id)
	click.set_meta("npc", true)
	var shape := CollisionShape3D.new()
	var box := BoxShape3D.new()
	box.size = CLICK_SIZE
	shape.shape = box
	shape.position.y = CLICK_SIZE.y / 2.0
	click.add_child(shape)
	add_child(click)


## Whether a collider is an NPC's click shape.
static func is_npc(collider: Object) -> bool:
	return collider != null and collider.has_meta("npc")
