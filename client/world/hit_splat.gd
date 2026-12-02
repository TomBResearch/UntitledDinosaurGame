class_name HitSplat
extends Label3D
## A hit's damage over the entity that took it: a red number, or a blue 0 for a miss or a hit that
## did nothing. It rises and fades, then frees itself (cosmetic).

const LIFE_S := 1.0
const RISE_M := 0.6
const DAMAGE_COLOR := Color(1.0, 0.25, 0.2)
const MISS_COLOR := Color(0.35, 0.6, 1.0)

var amount: int = 0
var _age_s: float = 0.0
var _start_y: float = 0.0


## A splat for amount damage, starting at height y over the entity.
static func make(dmg: int, y: float) -> HitSplat:
	var s := HitSplat.new()
	s.amount = dmg
	s.text = str(dmg)
	s.modulate = DAMAGE_COLOR if dmg > 0 else MISS_COLOR
	s.outline_modulate = Color.BLACK
	s.outline_size = 10
	s.font_size = 48
	s.pixel_size = 0.006
	s.billboard = BaseMaterial3D.BILLBOARD_ENABLED
	s.no_depth_test = true
	s.render_priority = 2
	s.fixed_size = false
	s.position.y = y
	s._start_y = y
	return s


func _process(delta: float) -> void:
	advance(delta)


## Moves the splat on by dt_s seconds; at the end of its life it frees itself.
func advance(dt_s: float) -> void:
	_age_s += dt_s
	var t := clampf(_age_s / LIFE_S, 0.0, 1.0)
	position.y = _start_y + RISE_M * t
	modulate.a = 1.0 - t * t
	if _age_s >= LIFE_S:
		queue_free()
