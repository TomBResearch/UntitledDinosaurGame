class_name BlastView
extends MeshInstance3D
## A Blast's burst (blast): a glowing ring that grows from the target out to the blast's radius and
## fades, at the target's feet (cosmetic: the server has already decided who it hit).

## How long the burst lasts.
const LIFE_S := 0.45
const COLOUR := Color(0.75, 0.45, 1.0)

var radius_m: float = 2.0
var _age_s: float = 0.0


## A burst radius_m across round a point on the ground.
static func make(at: Vector3, radius: float) -> BlastView:
	var b := BlastView.new()
	b.radius_m = radius
	var ring := TorusMesh.new()
	ring.inner_radius = 0.85
	ring.outer_radius = 1.0
	b.mesh = ring
	var mat := StandardMaterial3D.new()
	mat.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
	mat.transparency = BaseMaterial3D.TRANSPARENCY_ALPHA
	mat.albedo_color = COLOUR
	b.material_override = mat
	b.cast_shadow = GeometryInstance3D.SHADOW_CASTING_SETTING_OFF
	b.top_level = true
	b.position = at + Vector3.UP * 0.15
	b.advance(0.0)
	return b


func _process(delta: float) -> void:
	advance(delta)


## Grows and fades the burst by dt_s seconds; when it's over it frees itself.
func advance(dt_s: float) -> void:
	_age_s += dt_s
	if _age_s >= LIFE_S:
		queue_free()
		return
	var k := _age_s / LIFE_S
	var r := maxf(radius_m * sqrt(k), 0.1)
	scale = Vector3(r, 1.0, r)
	var mat := material_override as StandardMaterial3D
	mat.albedo_color.a = 1.0 - k
