class_name ItemCatalog
extends RefCounted
## Every item from data/items.json (generated into res://data/): names, examine text, right-click
## options and where each is worn, so the client can show them. The server decides what an item
## can actually do; the client only offers what the data lists.

const DATA_PATH := "res://data/items.json"
const SKILLS_PATH := "res://data/skills.json"

## The equipment slot ids in data/items.json, indexed by Proto.EquipSlot.
const SLOT_IDS: PackedStringArray = ["head", "neck", "back", "body", "legs", "hands", "feet", "ring",
		"main_hand", "off_hand", "ammo"]
## How each slot is labelled when it's empty, indexed by Proto.EquipSlot.
const SLOT_NAMES: PackedStringArray = ["Head", "Neck", "Back", "Body", "Legs", "Hands", "Feet", "Ring",
		"Main hand", "Off hand", "Ammo"]

## What a new character wears (data/items.json start.equipment): the creation preview draws it.
var starting_worn: Array[String] = []
## id -> the item's Dictionary from the file.
var _items: Dictionary[String, Dictionary] = {}
## Skill id -> name, for "you need level 5 Strength".
var _skill_names: Dictionary[String, String] = {}

static var _shared: ItemCatalog = null


## The catalog from the game's data, loaded once.
static func shared() -> ItemCatalog:
	if _shared == null:
		_shared = from_dicts(_read(DATA_PATH), _read(SKILLS_PATH))
	return _shared


static func _read(path: String) -> Dictionary:
	var text := FileAccess.get_file_as_string(path)
	assert(text != "", "Missing %s: run tools/check.sh (it generates client data)" % path)
	var parsed: Variant = JSON.parse_string(text)
	assert(parsed is Dictionary, "%s is not a JSON object" % path)
	return parsed as Dictionary


## A catalog from items.json and skills.json, already parsed.
static func from_dicts(items: Dictionary, skills: Dictionary) -> ItemCatalog:
	var c := ItemCatalog.new()
	var list: Variant = items.get("items", [])
	if list is Array:
		for v: Variant in list:
			if v is Dictionary:
				var d: Dictionary = v
				c._items[JsonRead.text(d, "id")] = d
	var worn: Dictionary = JsonRead.object(JsonRead.object(items, "start"), "equipment")
	for slot: String in SLOT_IDS:
		var id: Variant = worn.get(slot)
		if id is String:
			c.starting_worn.append(id as String)
	var skill_list: Variant = skills.get("skills", [])
	if skill_list is Array:
		for v: Variant in skill_list:
			if v is Dictionary:
				var s: Dictionary = v
				c._skill_names[JsonRead.text(s, "id")] = JsonRead.text(s, "name")
	return c


## Every item id, sorted.
func ids() -> Array[String]:
	var out: Array[String] = _items.keys()
	out.sort()
	return out


func has(id: String) -> bool:
	return _items.has(id)


## The item's entry in the file, or {} if this client doesn't know it.
func _def(id: String) -> Dictionary:
	if _items.has(id):
		return _items[id]
	return {}


## The item's name, or its id if this client doesn't know it.
func name_of(id: String) -> String:
	return JsonRead.text(_def(id), "name", id)


func examine_of(id: String) -> String:
	return JsonRead.text(_def(id), "examine", "")


## A weapon's style and speed from its equip block ({"style", "attack_speed_ms"}), or {} for
## anything that isn't a weapon.
func weapon_of(id: String) -> Dictionary:
	return JsonRead.object(JsonRead.object(_def(id), "equip"), "weapon")


## The equipment slot an item is worn in ("main_hand", "legs", …), or "" if it isn't worn.
func slot_of(id: String) -> String:
	return JsonRead.text(JsonRead.object(_def(id), "equip"), "slot")


func is_stackable(id: String) -> bool:
	return _def(id).get("stackable", false) == true


## The right-click options in menu order ("equip", "drop", "examine"); the first is the left click.
func options_of(id: String) -> Array[String]:
	var out: Array[String] = []
	var list: Variant = _def(id).get("options", [])
	if list is Array:
		for o: Variant in list:
			if o is String:
				out.append(o as String)
	return out


## A skill's name from its id, or the id if this client doesn't know it.
func skill_name(id: String) -> String:
	if _skill_names.has(id):
		return _skill_names[id]
	return id


## The words for an option in a menu ("Equip", "Remove").
static func option_label(option: String) -> String:
	return option.capitalize()
