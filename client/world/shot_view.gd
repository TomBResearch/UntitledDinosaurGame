class_name ShotView
extends MeshInstance3D
## A fired shot or cast charm stone flying from the attacker to the target (projectile), in a low
## arc, then gone (cosmetic: the server has already decided the hit). It follows both ends as they
## move. A charm stone glows in its own colour and flies a little higher.

## How long a shot is in the air.
const FLIGHT_S := 0.3
## Where it leaves the shooter and reaches the target, above their feet.
const FROM_HEIGHT_M := 1.2
const TO_HEIGHT_M := 0.75
## The top of the arc, above the straight line.
const ARC_M := 0.6
const RADIUS_M := 0.06
const COLOUR := Color(0.45, 0.42, 0.38)
## Cast charm stones, by item id: a glowing ball of the charm's colour (cosmetic).
const CHARM_COLOURS: Dictionary[String, Color] = {
	"bone_charm_stone": Color(0.95, 0.92, 0.8),
	"shell_charm_stone": Color(1.0, 0.75, 0.85),
	"tooth_charm_stone": Color(1.0, 0.7, 0.25),
}
const CHARM_RADIUS_M := 0.1
const CHARM_ARC_M := 0.9

## Whether this is a charm stone (it glows).
var charm: bool = false

var _from: Node3D = null
var _to: Node3D = null
var _age_s: float = 0.0


## A shot (or charm stone: item_id) from one entity's view to another's.
static func make(from: Node3D, to: Node3D, item_id: String = "") -> ShotView:
	var s := ShotView.new()
	s._from = from
	s._to = to
	s.charm = CHARM_COLOURS.has(item_id)
	var radius := CHARM_RADIUS_M if s.charm else RADIUS_M
	var sphere := SphereMesh.new()
	sphere.radius = radius
	sphere.height = radius * 2.0
	sphere.radial_segments = 8
	sphere.rings = 4
	s.mesh = sphere
	var mat := StandardMaterial3D.new()
	mat.albedo_color = COLOUR
	if s.charm:
		var glow: Color = CHARM_COLOURS[item_id]
		mat.albedo_color = glow
		mat.emission_enabled = true
		mat.emission = glow
		mat.emission_energy_multiplier = 2.0
		mat.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
	s.material_override = mat
	s.cast_shadow = GeometryInstance3D.SHADOW_CASTING_SETTING_OFF
	s.top_level = true
	return s


func _ready() -> void:
	advance(0.0)


func _process(delta: float) -> void:
	advance(delta)


## Moves the shot on by dt_s seconds; when it arrives (or either end has gone) it frees itself.
func advance(dt_s: float) -> void:
	_age_s += dt_s
	if not is_instance_valid(_from) or not is_instance_valid(_to) or _age_s >= FLIGHT_S:
		queue_free()
		return
	global_position = point_at(_age_s / FLIGHT_S, _from.global_position + Vector3.UP * FROM_HEIGHT_M,
			_to.global_position + Vector3.UP * TO_HEIGHT_M, CHARM_ARC_M if charm else ARC_M)


## Where a shot is t of the way (0 to 1) from a to b, on an arc arc_m high.
static func point_at(t: float, a: Vector3, b: Vector3, arc_m: float = ARC_M) -> Vector3:
	return a.lerp(b, t) + Vector3.UP * (arc_m * 4.0 * t * (1.0 - t))
