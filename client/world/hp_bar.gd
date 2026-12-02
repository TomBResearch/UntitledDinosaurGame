class_name HpBar
extends Node3D
## A small HP bar over a player's or creature's head: green for what's left, red for what's gone.
## It shows while the entity is hurt or for a few seconds after any hit, and never while it's dead.
## Drawn on top of everything, facing the camera (cosmetic; the HP itself is the server's).

const WIDTH_M := 0.9
const HEIGHT_M := 0.1
## How long a hit keeps the bar up, even at full HP (a miss, or a heal back to full).
const SHOW_AFTER_HIT_S := 5.0
const FULL_COLOR := Color(0.2, 0.85, 0.25)
const LOST_COLOR := Color(0.8, 0.12, 0.1)

## HP as a fraction of maximum, 0 to 1.
var fraction: float = 1.0
var dead: bool = false
var _shown_s: float = 0.0
var _fg_mesh := QuadMesh.new()


func _init() -> void:
	name = "HpBar"
	add_child(_quad(QuadMesh.new(), LOST_COLOR, 0))
	add_child(_quad(_fg_mesh, FULL_COLOR, 1))
	_layout()
	visible = false


func _quad(mesh: QuadMesh, color: Color, priority: int) -> MeshInstance3D:
	mesh.size = Vector2(WIDTH_M, HEIGHT_M)
	var m := StandardMaterial3D.new()
	m.shading_mode = BaseMaterial3D.SHADING_MODE_UNSHADED
	m.billboard_mode = BaseMaterial3D.BILLBOARD_ENABLED
	m.no_depth_test = true
	m.albedo_color = color
	m.render_priority = priority
	var q := MeshInstance3D.new()
	q.mesh = mesh
	q.material_override = m
	q.cast_shadow = GeometryInstance3D.SHADOW_CASTING_SETTING_OFF
	return q


## Sets the HP fraction from the protocol's 0-255. A hit (or any change) shows the bar for a while.
func set_hp(hp: int, show: bool = true) -> void:
	fraction = clampf(float(hp) / 255.0, 0.0, 1.0)
	if show:
		_shown_s = SHOW_AFTER_HIT_S
	_layout()
	_update_visible()


## Hides the bar for good while dead; it comes back with the next change after respawning.
func set_dead(on: bool) -> void:
	dead = on
	if on:
		_shown_s = 0.0
	_update_visible()


## The width of the green part, in metres.
func full_width() -> float:
	return _fg_mesh.size.x


func _layout() -> void:
	var w := WIDTH_M * fraction
	_fg_mesh.size = Vector2(maxf(w, 0.001), HEIGHT_M)
	# Left-aligned: the green part shrinks towards the left end.
	_fg_mesh.center_offset = Vector3((w - WIDTH_M) / 2.0, 0.0, 0.0)


func _update_visible() -> void:
	visible = not dead and (fraction < 1.0 or _shown_s > 0.0)


## Counts the after-hit time down. The views call it each frame with the real time passed.
func advance(dt_s: float) -> void:
	if _shown_s > 0.0:
		_shown_s = maxf(_shown_s - dt_s, 0.0)
		_update_visible()
