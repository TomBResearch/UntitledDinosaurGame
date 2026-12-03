class_name CampFire
extends StationMarker
## A camp fire: a cooking station (data/stations.json "camp_fire"). A StationMarker whose light
## flickers. Instance res://regions/markers/camp_fire.tscn.

## How much the light flickers, and how fast (cosmetic).
const FLICKER := 0.25
const FLICKER_HZ := 3.0

var _light: OmniLight3D = null
var _base_energy: float = 0.0
var _time: float = 0.0


func _init() -> void:
	station_id = "camp_fire"


func _ready() -> void:
	_light = get_node_or_null("Light") as OmniLight3D
	if _light != null:
		_base_energy = _light.light_energy
	_time = randf() * 10.0


func _process(delta: float) -> void:
	if _light == null:
		return
	_time += delta
	var t := _time * TAU * FLICKER_HZ
	_light.light_energy = _base_energy * (1.0 + FLICKER * 0.5 * (sin(t) + sin(t * 2.3 + 1.0)))
