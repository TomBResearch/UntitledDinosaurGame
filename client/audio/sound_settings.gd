class_name SoundSettings
extends RefCounted
## The player's sound settings: one volume for every sound and a mute, saved on this device
## (SettingsStore) and put on the Master audio bus.

signal changed

const DEFAULT_VOLUME := 0.8
const KEY_VOLUME := "sound.volume"
const KEY_MUTED := "sound.muted"
## The quietest the bus goes before it's simply muted (dB).
const SILENT_DB := -80.0

## 0 to 1, as the slider shows it. The bus gets volume², so the slider feels even to the ear.
var volume: float = DEFAULT_VOLUME
var muted: bool = false
var store: SettingsStore = null


## The settings saved in a store, or the defaults where nothing (or nothing sensible) is saved.
static func loaded(from: SettingsStore) -> SoundSettings:
	var s := SoundSettings.new()
	s.store = from
	var v := from.read(KEY_VOLUME)
	if v.is_valid_float():
		s.volume = clampf(v.to_float(), 0.0, 1.0)
	s.muted = from.read(KEY_MUTED) == "1"
	return s


func set_volume(v: float) -> void:
	v = clampf(v, 0.0, 1.0)
	if is_equal_approx(v, volume):
		return
	volume = v
	_save_and_apply()


func set_muted(on: bool) -> void:
	if on == muted:
		return
	muted = on
	_save_and_apply()


## The Master bus volume for the slider's place.
func volume_db() -> float:
	if volume <= 0.0:
		return SILENT_DB
	return maxf(linear_to_db(volume * volume), SILENT_DB)


## Whether nothing should be heard: muted, or the slider at 0.
func silent() -> bool:
	return muted or volume <= 0.0


## Puts the settings on the Master bus.
func apply() -> void:
	AudioServer.set_bus_volume_db(0, volume_db())
	AudioServer.set_bus_mute(0, silent())


func _save_and_apply() -> void:
	if store != null:
		store.write(KEY_VOLUME, str(snappedf(volume, 0.01)))
		store.write(KEY_MUTED, "1" if muted else "0")
	apply()
	changed.emit()
