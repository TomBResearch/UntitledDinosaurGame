class_name UiSound
extends Node
## Sounds that aren't anywhere in the world, as the Sound autoload: the click on every button and
## menu choice, flat one-shots (the level-up jingle, eating), and the player's SoundSettings, loaded
## from this device and put on the Master bus at start.
##
## Browsers start audio suspended until the page gets a click, tap or key. Godot's web audio resumes
## it on the first input event, so nothing is lost: sounds before then are silent, and the ambient
## loop, already playing, is heard from that moment.

const VOICES := 4
## How many recent sound ids are kept (tests).
const HISTORY := 32

var settings: SoundSettings = null
## Sound ids played, newest last, at most HISTORY (tests).
var played: Array[String] = []

var _store: SettingsStore = null
var _voices: Array[AudioStreamPlayer] = []
var _next: int = 0


## store: where the settings are kept (the autoload uses this device's).
func _init(store: SettingsStore = null) -> void:
	_store = store if store != null else SettingsStore.for_this_device()
	settings = SoundSettings.loaded(_store)


func _ready() -> void:
	for i in VOICES:
		var p := AudioStreamPlayer.new()
		p.name = "Voice%d" % i
		add_child(p)
		_voices.append(p)
	settings.apply()
	get_tree().node_added.connect(_on_node_added)
	if OS.has_feature("web"):
		register_all()


## On the web, Godot plays sounds as Web Audio samples, registering each the first time it plays,
## which can make that first play late. Registering them all at start keeps the first chop on the
## swing.
static func register_all() -> void:
	for id in SoundMap.ALL:
		var s := SoundMap.stream(id)
		if s != null and not AudioServer.is_stream_registered_as_sample(s):
			AudioServer.register_stream_as_sample(s)


## Plays a sound flat (not placed in the world).
func play(id: String) -> void:
	var s := SoundMap.stream(id)
	if s == null:
		return
	_remember(id)
	if _voices.is_empty():
		return
	var p := _free_voice()
	p.stream = s
	p.play()


func click() -> void:
	play(SoundMap.CLICK)


func _remember(id: String) -> void:
	played.append(id)
	if played.size() > HISTORY:
		played.remove_at(0)


func _free_voice() -> AudioStreamPlayer:
	for p in _voices:
		if not p.playing:
			return p
	_next = (_next + 1) % _voices.size()
	return _voices[_next]


## Every button and right-click menu clicks when used.
func _on_node_added(n: Node) -> void:
	if n is BaseButton:
		(n as BaseButton).pressed.connect(click)
	elif n is PopupMenu:
		(n as PopupMenu).index_pressed.connect(func(_i: int) -> void: click())
