class_name SoundPlayer
extends Node3D
## Sounds in the world (docs/architecture/client.md#sound): footsteps, hits and misses, deaths and
## gathering strikes, placed where they happen and heard from your character's head (turned with the
## camera), fading with distance and cut off past RANGE_M. The ambient loop plays flat for the
## region you're in, and the level-up jingle and eating play flat through the Sound autoload
## (UiSound). Everything here follows a server message or something the client already draws.

## Nothing further than this from you is played (metres).
const RANGE_M := 30.0
## Full loudness within this distance; it halves for every doubling past it (inverse distance).
const UNIT_M := 6.0
## Positional voices: at most this many world sounds at once.
const VOICES := 12
## Each world sound's pitch varies by up to this much either way, so repeats don't sound the same.
const PITCH_JITTER := 0.06
## The listener's height over your character (about head height).
const LISTENER_HEIGHT_M := 1.6
## Where sounds of a hit or death come from, over the entity's feet.
const BODY_HEIGHT_M := 1.0
## How many recent sound ids are kept (tests).
const HISTORY := 32

var net: NetClient = null
var entities: EntityManager = null
var camera: Camera3D = null
var flat: UiSound = null
## World sound ids played, newest last (tests).
var played: Array[String] = []
## The ambient loop playing, or "".
var ambient: String = ""

var _voices: Array[AudioStreamPlayer3D] = []
var _next: int = 0
var _listener := AudioListener3D.new()
var _ambient := AudioStreamPlayer.new()
var _rng := RandomNumberGenerator.new()


func _ready() -> void:
	for i in VOICES:
		var p := AudioStreamPlayer3D.new()
		p.name = "Voice%d" % i
		p.attenuation_model = AudioStreamPlayer3D.ATTENUATION_INVERSE_DISTANCE
		p.unit_size = UNIT_M
		p.max_distance = RANGE_M
		p.attenuation_filter_db = 0.0
		p.doppler_tracking = AudioStreamPlayer3D.DOPPLER_TRACKING_DISABLED
		add_child(p)
		_voices.append(p)
	_listener.name = "Listener"
	add_child(_listener)
	_listener.make_current()
	_ambient.name = "Ambient"
	add_child(_ambient)


## Starts playing for a connection. flat plays the non-positional sounds (the Sound autoload in the
## game; tests pass their own).
func attach(client: NetClient, em: EntityManager, cam: Camera3D, flat_sounds: UiSound) -> void:
	net = client
	entities = em
	camera = cam
	flat = flat_sounds
	net.hit.connect(_on_hit)
	net.died.connect(_on_died)
	net.ate.connect(func(_m: Proto.Ate) -> void: _play_flat(SoundMap.EAT))
	net.levelled_up.connect(func(_m: Proto.LevelUp) -> void: _play_flat(SoundMap.LEVEL_UP))
	em.footstep.connect(func(at: Vector3) -> void: play_at(SoundMap.STEP, at, false))
	em.gather_struck.connect(func(at: Vector3, skill: String, swing: int) -> void:
		play_at(SoundMap.for_gather(skill, swing), at))


## Plays the region's ambient loop (from the start if it changes).
func set_ambient(id: String) -> void:
	if id == ambient and _ambient.playing:
		return
	ambient = id
	_ambient.stop()
	var s := SoundMap.stream(id)
	if s == null:
		return
	_ambient.stream = s
	_ambient.play()


func ambient_playing() -> bool:
	return _ambient.playing


## Where sounds are heard from.
func listener_position() -> Vector3:
	return _listener.global_position


## Plays a sound at a place in the world, unless it's past RANGE_M from you. steal: whether it may
## cut off the oldest sound when every voice is busy (footsteps don't). Returns whether it played.
func play_at(id: String, at: Vector3, steal: bool = true) -> bool:
	if id == "":
		return false
	_follow()
	if at.distance_to(listener_position()) > RANGE_M:
		return false
	var s := SoundMap.stream(id)
	if s == null:
		return false
	var p := _free_voice(steal)
	if p == null:
		return false
	p.stream = s
	p.global_position = at
	p.pitch_scale = 1.0 + _rng.randf_range(-PITCH_JITTER, PITCH_JITTER)
	p.play()
	played.append(id)
	if played.size() > HISTORY:
		played.remove_at(0)
	return true


func _play_flat(id: String) -> void:
	if flat != null:
		flat.play(id)


func _process(_delta: float) -> void:
	_follow()


## The listener stands at your character's head and faces the way the camera does, so your own
## sounds are as loud at any zoom and left and right match the screen.
func _follow() -> void:
	var me: PlayerView = entities.self_view if entities != null else null
	var basis := camera.global_basis if camera != null and camera.is_inside_tree() else Basis.IDENTITY
	if me != null:
		_listener.global_transform = Transform3D(basis, me.global_position + Vector3.UP * LISTENER_HEIGHT_M)
	elif camera != null and camera.is_inside_tree():
		_listener.global_transform = camera.global_transform


func _free_voice(steal: bool) -> AudioStreamPlayer3D:
	for p in _voices:
		if not p.playing:
			return p
	if not steal:
		return null
	_next = (_next + 1) % _voices.size()
	return _voices[_next]


func _on_hit(m: Proto.Hit) -> void:
	var at: Variant = entities.position_of(m.target)
	if at is Vector3:
		play_at(SoundMap.for_hit(m.amount), (at as Vector3) + Vector3.UP * BODY_HEIGHT_M)


func _on_died(m: Proto.Died) -> void:
	var at: Variant = entities.position_of(m.entity)
	if at is Vector3:
		play_at(SoundMap.DEATH, (at as Vector3) + Vector3.UP * BODY_HEIGHT_M)
