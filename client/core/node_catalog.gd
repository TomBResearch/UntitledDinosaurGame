class_name NodeCatalog
extends RefCounted
## Every resource node type from data/nodes/<skill>.json (generated into res://data/nodes/):
## names, examine text, the right-click action ("Chop"), what the skill's tool is called ("axe"; ""
## for herbs, picked by hand) and the greybox look. The server decides what gathering does; the client only shows and words it.

const NODES_DIR := "res://data/nodes/"
const SKILLS_PATH := "res://data/skills.json"

## id -> the node's Dictionary from its file, with the file's "skill", "action" and "tool" added.
var _nodes: Dictionary[String, Dictionary] = {}

static var _shared: NodeCatalog = null


## The catalog from the game's data, loaded once: the nodes file of every skill that has one (the
## gathering skills, and Herbology's herb patches).
static func shared() -> NodeCatalog:
	if _shared == null:
		var files: Array[Dictionary] = []
		var skills: Dictionary = _read(SKILLS_PATH)
		var list: Variant = skills.get("skills", [])
		if list is Array:
			for v: Variant in list:
				if v is Dictionary:
					var path := NODES_DIR + JsonRead.text(v as Dictionary, "id") + ".json"
					if FileAccess.file_exists(path):
						files.append(_read(path))
		_shared = from_dicts(files)
	return _shared


static func _read(path: String) -> Dictionary:
	var text := FileAccess.get_file_as_string(path)
	assert(text != "", "Missing %s: run tools/check.sh (it generates client data)" % path)
	var parsed: Variant = JSON.parse_string(text)
	assert(parsed is Dictionary, "%s is not a JSON object" % path)
	return parsed as Dictionary


## A catalog from nodes files, already parsed.
static func from_dicts(files: Array[Dictionary]) -> NodeCatalog:
	var c := NodeCatalog.new()
	for f: Dictionary in files:
		var list: Variant = f.get("nodes", [])
		if not list is Array:
			continue
		for v: Variant in list:
			if v is Dictionary:
				var d: Dictionary = (v as Dictionary).duplicate()
				d["skill"] = JsonRead.text(f, "skill")
				d["action"] = JsonRead.text(f, "action")
				d["tool"] = JsonRead.text(f, "tool")
				c._nodes[JsonRead.text(d, "id")] = d
	return c


## Every node id, sorted.
func ids() -> PackedStringArray:
	var out := PackedStringArray(_nodes.keys())
	out.sort()
	return out


func has(id: String) -> bool:
	return _nodes.has(id)


func _def(id: String) -> Dictionary:
	if _nodes.has(id):
		return _nodes[id]
	return {}


## The node's name, or its id if this client doesn't know it.
func name_of(id: String) -> String:
	return JsonRead.text(_def(id), "name", id)


func examine_of(id: String) -> String:
	return JsonRead.text(_def(id), "examine", "")


## The right-click option that gathers from it ("Chop", "Mine", "Dig").
func action_of(id: String) -> String:
	return JsonRead.text(_def(id), "action", "Use")


## What its skill's tools are called ("axe").
func tool_of(id: String) -> String:
	return JsonRead.text(_def(id), "tool", "tool")


func skill_of(id: String) -> String:
	return JsonRead.text(_def(id), "skill", "")


## The greybox shape: "tree", "rock" or "dig_site".
func shape_of(id: String) -> String:
	return JsonRead.text(JsonRead.object(_def(id), "model"), "shape", "rock")


## Its colour, or its colour while used up.
func colour_of(id: String, depleted: bool) -> Color:
	var model := JsonRead.object(_def(id), "model")
	return Color.from_string(JsonRead.text(model, "depleted_colour" if depleted else "colour"), Color.MAGENTA)


## The right-click menu's labels ("Chop Fern tree", "Examine Fern tree", "Cancel"). The first is
## what a left click does.
func menu_labels(id: String) -> PackedStringArray:
	return PackedStringArray(["%s %s" % [action_of(id), name_of(id)], "Examine %s" % name_of(id), "Cancel"])
