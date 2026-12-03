class_name RecipeCatalog
extends RefCounted
## The stations from data/stations.json and the recipes from data/recipes/<skill>.json (generated
## into res://data/): names, the right-click action, each recipe's skill, level, inputs and outputs.
## The server decides what making does; the client only shows the make-X dialogue and words messages.

const STATIONS_PATH := "res://data/stations.json"
const RECIPES_DIR := "res://data/recipes/"
const SKILLS_PATH := "res://data/skills.json"

## Station id -> its Dictionary, and station ids in file order (which is Proto.StationKind).
var _stations: Dictionary[String, Dictionary] = {}
var _station_ids: PackedStringArray = PackedStringArray()
## Recipe id -> its Dictionary from its file, with the file's "skill" and "action" added.
var _recipes: Dictionary[String, Dictionary] = {}

static var _shared: RecipeCatalog = null


## The catalog from the game's data, loaded once: one recipes file per processing skill that has one.
static func shared() -> RecipeCatalog:
	if _shared == null:
		var files: Array[Dictionary] = []
		var skills: Dictionary = _read(SKILLS_PATH)
		var list: Variant = skills.get("skills", [])
		if list is Array:
			for v: Variant in list:
				if v is Dictionary and JsonRead.text(v as Dictionary, "group") == "processing":
					var path := RECIPES_DIR + JsonRead.text(v as Dictionary, "id") + ".json"
					if FileAccess.file_exists(path):
						files.append(_read(path))
		_shared = from_dicts(_read(STATIONS_PATH), files)
	return _shared


static func _read(path: String) -> Dictionary:
	var text := FileAccess.get_file_as_string(path)
	assert(text != "", "Missing %s: run tools/check.sh (it generates client data)" % path)
	var parsed: Variant = JSON.parse_string(text)
	assert(parsed is Dictionary, "%s is not a JSON object" % path)
	return parsed as Dictionary


## A catalog from stations.json and recipes files, already parsed.
static func from_dicts(stations: Dictionary, files: Array[Dictionary]) -> RecipeCatalog:
	var c := RecipeCatalog.new()
	var list: Variant = stations.get("stations", [])
	if list is Array:
		for v: Variant in list:
			if v is Dictionary:
				var id := JsonRead.text(v as Dictionary, "id")
				c._stations[id] = v as Dictionary
				c._station_ids.append(id)
	for f: Dictionary in files:
		var recipes: Variant = f.get("recipes", [])
		if not recipes is Array:
			continue
		for v: Variant in recipes:
			if v is Dictionary:
				var d: Dictionary = (v as Dictionary).duplicate()
				d["skill"] = JsonRead.text(f, "skill")
				d["action"] = JsonRead.text(f, "action")
				c._recipes[JsonRead.text(d, "id")] = d
	return c


## The station id of a Proto.StationKind ("camp_fire"), or "" if this client doesn't know it.
func station_id(kind: int) -> String:
	return _station_ids[kind] if kind >= 0 and kind < _station_ids.size() else ""


## The Proto.StationKind of a station id, or -1 if this client doesn't know it.
func kind_of(id: String) -> int:
	return _station_ids.find(id) if id != "" else -1


func _station(kind: int) -> Dictionary:
	return _stations.get(station_id(kind), {})


func station_name(kind: int) -> String:
	return JsonRead.text(_station(kind), "name", "Station")


func station_examine(kind: int) -> String:
	return JsonRead.text(_station(kind), "examine", "")


## The station's right-click option ("Cook").
func station_action(kind: int) -> String:
	return JsonRead.text(_station(kind), "action", "Use")


## The right-click menu for a station ("Cook Camp fire", "Examine Camp fire", "Cancel"). The first
## is what a left click does.
func station_menu_labels(kind: int) -> PackedStringArray:
	var n := station_name(kind)
	return PackedStringArray(["%s %s" % [station_action(kind), n], "Examine %s" % n, "Cancel"])


func has(recipe: String) -> bool:
	return _recipes.has(recipe)


func _recipe(id: String) -> Dictionary:
	return _recipes.get(id, {})


## The recipe's skill id ("cooking").
func skill_of(recipe: String) -> String:
	return JsonRead.text(_recipe(recipe), "skill", "")


## The verb for making it ("Cook").
func action_of(recipe: String) -> String:
	return JsonRead.text(_recipe(recipe), "action", "Make")


func level_of(recipe: String) -> int:
	return JsonRead.whole(_recipe(recipe), "level", 1)


## The item id of the recipe's first output: what the dialogue shows and messages name.
func output_of(recipe: String) -> String:
	var outs: Variant = _recipe(recipe).get("outputs", [])
	if outs is Array and not (outs as Array).is_empty() and (outs as Array)[0] is Dictionary:
		return JsonRead.text((outs as Array)[0] as Dictionary, "item")
	return ""


## The recipe's inputs as [item id, qty] pairs, in data order.
func inputs_of(recipe: String) -> Array[Array]:
	var out: Array[Array] = []
	var ins: Variant = _recipe(recipe).get("inputs", [])
	if ins is Array:
		for v: Variant in ins:
			if v is Dictionary:
				out.append([JsonRead.text(v as Dictionary, "item"), JsonRead.whole(v as Dictionary, "qty", 1)])
	return out


## The item id of the recipe's first fail output ("burnt_fish"), or "" if it can't fail or a
## failure gives nothing.
func fail_output_of(recipe: String) -> String:
	var fail := JsonRead.object(_recipe(recipe), "fail")
	var outs: Variant = fail.get("outputs", [])
	if outs is Array and not (outs as Array).is_empty() and (outs as Array)[0] is Dictionary:
		return JsonRead.text((outs as Array)[0] as Dictionary, "item")
	return ""
