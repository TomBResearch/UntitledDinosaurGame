class_name ResourceNodeView
extends Node3D
## A tree, rock, dig site, fishing spot or herb patch as the client draws it: a greybox shape and
## colour from data/nodes/, with a used-up look (a stump, a flattened rock, a dug-out pit, still water,
## a picked-clean stub) while
## the server says it's depleted. It has a click shape on its own physics layer, so clicks can find it and the camera
## ignores it. It never moves: nodes stand where the region's markers put them.

## The physics layer of node click shapes (layer 2). The ground and props are on layer 1.
const CLICK_LAYER := 2
## Greybox sizes, in metres (cosmetic).
const TRUNK_RADIUS_M := 0.28
const TRUNK_HEIGHT_M := 3.2
const STUMP_HEIGHT_M := 0.45
const CANOPY_RADIUS_M := 1.5
const ROCK_RADIUS_M := 0.8
const ROCK_SQUASH := Vector3(1.25, 0.75, 1.0)
const ROCK_DEPLETED_SQUASH := Vector3(1.1, 0.3, 0.9)
const PIT_RADIUS_M := 1.0
const PIT_HEIGHT_M := 0.35
const PIT_DEPLETED_HEIGHT_M := 0.08
const SPOT_RADIUS_M := 0.9
const SPOT_RING_SPEED := 0.6 # ripple rings per second (cosmetic)
const HERB_RADIUS_M := 0.5
const HERB_HEIGHT_M := 0.6
const HERB_DEPLETED_HEIGHT_M := 0.12
## How far a model reaches below its marker, so it never floats where the drawn terrain dips.
const SINK_M := 0.3

var entity_id: int = 0
var node_id: String = ""
var depleted: bool = false

var _catalog: NodeCatalog = null
var _shape: String = ""
var _body: MeshInstance3D = null
var _top: MeshInstance3D = null
var _material := StandardMaterial3D.new()
var _top_material := StandardMaterial3D.new()
var _ripple: float = 0.0


## Sets the node up from its entity_enter.
func setup(enter: Proto.EntityEnter, catalog: NodeCatalog) -> void:
	entity_id = enter.entity
	node_id = enter.type_id
	_catalog = catalog
	name = "Node%d" % enter.entity
	position = Vector3(enter.position) / 100.0
	_shape = catalog.shape_of(node_id)
	_build()
	set_depleted(false)


## Shows it used up, or back.
func set_depleted(on: bool) -> void:
	depleted = on
	# A tree's trunk is always wood (its used-up colour) and its canopy the node's colour; anything
	# else is the one colour or the other.
	_material.albedo_color = _catalog.colour_of(node_id, on or _shape == "tree")
	match _shape:
		"tree":
			var trunk := _body.mesh as CylinderMesh
			var h := STUMP_HEIGHT_M if on else TRUNK_HEIGHT_M
			trunk.height = h + SINK_M
			_body.position.y = h / 2.0 - SINK_M / 2.0
			_top.visible = not on
		"rock":
			_body.scale = ROCK_DEPLETED_SQUASH if on else ROCK_SQUASH
		"fishing_spot":
			_top.visible = not on
		"herb_patch":
			var tuft := _body.mesh as CylinderMesh
			var h := HERB_DEPLETED_HEIGHT_M if on else HERB_HEIGHT_M
			tuft.height = h + SINK_M
			tuft.top_radius = HERB_RADIUS_M * (0.5 if on else 1.0)
			_body.position.y = h / 2.0 - SINK_M / 2.0
		_:
			var mound := _body.mesh as CylinderMesh
			var h := PIT_DEPLETED_HEIGHT_M if on else PIT_HEIGHT_M
			mound.height = h + SINK_M
			_body.position.y = h / 2.0 - SINK_M / 2.0


func _build() -> void:
	_material.roughness = 0.9
	_top_material.roughness = 0.9
	_body = MeshInstance3D.new()
	_body.name = "Body"
	add_child(_body)
	var click := StaticBody3D.new()
	click.name = "Click"
	click.collision_layer = 1 << (CLICK_LAYER - 1)
	click.collision_mask = 0
	click.set_meta("entity_id", entity_id)
	add_child(click)
	var shape := CollisionShape3D.new()
	var cylinder := CylinderShape3D.new()
	shape.shape = cylinder
	click.add_child(shape)
	match _shape:
		"tree":
			var trunk := CylinderMesh.new()
			trunk.top_radius = TRUNK_RADIUS_M * 0.8
			trunk.bottom_radius = TRUNK_RADIUS_M
			_body.mesh = trunk
			_top = MeshInstance3D.new()
			_top.name = "Canopy"
			var canopy := SphereMesh.new()
			canopy.radius = CANOPY_RADIUS_M
			canopy.height = CANOPY_RADIUS_M * 1.5
			_top.mesh = canopy
			_top.position.y = TRUNK_HEIGHT_M + CANOPY_RADIUS_M * 0.4
			_top_material.albedo_color = _catalog.colour_of(node_id, false)
			_top.material_override = _top_material
			add_child(_top)
			cylinder.radius = TRUNK_RADIUS_M * 2.5
			cylinder.height = TRUNK_HEIGHT_M + CANOPY_RADIUS_M
			shape.position.y = cylinder.height / 2.0
		"rock":
			var rock := SphereMesh.new()
			rock.radius = ROCK_RADIUS_M
			rock.height = ROCK_RADIUS_M * 2.0
			rock.radial_segments = 9
			rock.rings = 5
			_body.mesh = rock
			cylinder.radius = ROCK_RADIUS_M * ROCK_SQUASH.x
			cylinder.height = ROCK_RADIUS_M * 2.0
			shape.position.y = ROCK_RADIUS_M * 0.5
		"fishing_spot":
			# A patch of coloured water with a ripple ring spreading from it.
			var patch := CylinderMesh.new()
			patch.top_radius = SPOT_RADIUS_M
			patch.bottom_radius = SPOT_RADIUS_M
			patch.height = 0.04
			_body.mesh = patch
			_body.position.y = 0.03
			_top = MeshInstance3D.new()
			_top.name = "Ripple"
			var ring := TorusMesh.new()
			ring.inner_radius = SPOT_RADIUS_M * 0.85
			ring.outer_radius = SPOT_RADIUS_M
			ring.rings = 16
			ring.ring_segments = 4
			_top.mesh = ring
			_top.position.y = 0.06
			_top_material.albedo_color = Color(1, 1, 1, 0.6)
			_top_material.transparency = BaseMaterial3D.TRANSPARENCY_ALPHA
			_top.material_override = _top_material
			add_child(_top)
			cylinder.radius = SPOT_RADIUS_M * 1.2
			cylinder.height = 1.0
		"herb_patch":
			# A tuft that flares out from the ground; picked clean, a short stub.
			var tuft := CylinderMesh.new()
			tuft.top_radius = HERB_RADIUS_M
			tuft.bottom_radius = HERB_RADIUS_M * 0.3
			tuft.radial_segments = 7
			_body.mesh = tuft
			cylinder.radius = HERB_RADIUS_M * 1.2
			cylinder.height = 1.0
			shape.position.y = 0.4
		_:
			var mound := CylinderMesh.new()
			mound.top_radius = PIT_RADIUS_M * 0.75
			mound.bottom_radius = PIT_RADIUS_M
			_body.mesh = mound
			cylinder.radius = PIT_RADIUS_M
			cylinder.height = 1.0
			shape.position.y = 0.3
	_body.material_override = _material


func _process(delta: float) -> void:
	if _shape != "fishing_spot" or _top == null or not _top.visible:
		return
	_ripple = fmod(_ripple + delta * SPOT_RING_SPEED, 1.0)
	var grow := 0.4 + _ripple * 0.9
	_top.scale = Vector3(grow, 1.0, grow)
	_top_material.albedo_color.a = 0.6 * (1.0 - _ripple)


## Whether a physics hit is a node's click shape; its entity id, or 0.
static func entity_of(collider: Object) -> int:
	if collider != null and collider.has_meta("entity_id"):
		var id: int = collider.get_meta("entity_id")
		return id
	return 0
