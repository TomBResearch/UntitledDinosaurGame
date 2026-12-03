class_name AbilityCatalog
extends RefCounted
## The abilities' names and descriptions, from res://data/abilities.json (a copy of
## data/abilities.json), for the ability bar. What's on each key, its cooldown and everything it
## does are the server's: it says so in abilities (CLAUDE.md rule 2).

const PATH := "res://data/abilities.json"

## id -> the ability's Dictionary from the file.
var _abilities: Dictionary[String, Dictionary] = {}

static var _shared: AbilityCatalog = null


## The catalog from the game's data, loaded once.
static func shared() -> AbilityCatalog:
	if _shared == null:
		var text := FileAccess.get_file_as_string(PATH)
		assert(text != "", "Missing %s: run tools/check.sh (it generates client data)" % PATH)
		var parsed: Variant = JSON.parse_string(text)
		_shared = from_dict(parsed as Dictionary if parsed is Dictionary else {})
	return _shared


## A catalog from abilities.json, already parsed.
static func from_dict(d: Dictionary) -> AbilityCatalog:
	var c := AbilityCatalog.new()
	var list: Variant = d.get("abilities", [])
	if list is Array:
		for v: Variant in list:
			if v is Dictionary:
				c._abilities[JsonRead.text(v as Dictionary, "id")] = v as Dictionary
	return c


func has(id: String) -> bool:
	return _abilities.has(id)


func _def(id: String) -> Dictionary:
	if _abilities.has(id):
		return _abilities[id]
	return {}


## The ability's name ("Dash"), or its id if this client doesn't know it.
func name_of(id: String) -> String:
	return JsonRead.text(_def(id), "name", id)


func description_of(id: String) -> String:
	return JsonRead.text(_def(id), "description", "")
