class_name SettingsStore
extends RefCounted
## Player settings kept on this device, as text by key: the browser's localStorage on the web
## (keys prefixed "udg."), user://settings.cfg on the desktop, or memory in tests. Nothing here
## goes to the server.

enum Kind { MEMORY, FILE, WEB }

const FILE_PATH := "user://settings.cfg"
const SECTION := "settings"
const WEB_PREFIX := "udg."

var kind: Kind = Kind.MEMORY
var path: String = ""
var _values: Dictionary[String, String] = {}


## The store for this device: localStorage on the web, the settings file otherwise.
static func for_this_device() -> SettingsStore:
	if OS.has_feature("web"):
		var s := SettingsStore.new()
		s.kind = Kind.WEB
		return s
	return file(FILE_PATH)


static func memory() -> SettingsStore:
	return SettingsStore.new()


## A store in a settings file (a ConfigFile), read once now. A missing or broken file is empty.
static func file(at: String) -> SettingsStore:
	var s := SettingsStore.new()
	s.kind = Kind.FILE
	s.path = at
	var cfg := ConfigFile.new()
	if cfg.load(at) == OK and cfg.has_section(SECTION):
		for key: String in cfg.get_section_keys(SECTION):
			s._values[key] = str(cfg.get_value(SECTION, key, ""))
	return s


## The value saved for key, or fallback if there's none (or storage is blocked).
func read(key: String, fallback: String = "") -> String:
	if kind == Kind.WEB:
		var v: Variant = JavaScriptBridge.eval(
				"(function(){try{return localStorage.getItem(%s)}catch(e){return null}})()" % JSON.stringify(WEB_PREFIX + key))
		return v if v is String else fallback
	return _values.get(key, fallback)


## Saves value for key. Fails quietly if the browser blocks storage: the setting still applies
## until the page closes.
func write(key: String, value: String) -> void:
	if kind == Kind.WEB:
		JavaScriptBridge.eval("(function(){try{localStorage.setItem(%s,%s)}catch(e){}})()" % [
				JSON.stringify(WEB_PREFIX + key), JSON.stringify(value)])
		return
	_values[key] = value
	if kind == Kind.FILE:
		var cfg := ConfigFile.new()
		for k: String in _values:
			cfg.set_value(SECTION, k, _values[k])
		cfg.save(path)
