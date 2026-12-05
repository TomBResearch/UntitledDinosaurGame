class_name QuestCatalog
extends RefCounted
## The quests from data/quests/ (generated into res://data/quests.json): each quest's name, the text
## the journal shows, what it needs and what it gives. What moves a stage on stays on the server
## (CLAUDE.md rule 2): the client only knows a kill stage's count, to show progress ("2/3").

const PATH := "res://data/quests.json"

## Quest id -> its Dictionary from the file, and the ids in file order (by id).
var _quests: Dictionary[String, Dictionary] = {}
var _ids: PackedStringArray = PackedStringArray()

static var _shared: QuestCatalog = null


## The catalog from the game's data, loaded once.
static func shared() -> QuestCatalog:
	if _shared == null:
		var text := FileAccess.get_file_as_string(PATH)
		assert(text != "", "Missing %s: run tools/check.sh (it generates client data)" % PATH)
		var parsed: Variant = JSON.parse_string(text)
		_shared = from_dict(parsed as Dictionary if parsed is Dictionary else {})
	return _shared


## A catalog from quests.json, already parsed.
static func from_dict(d: Dictionary) -> QuestCatalog:
	var c := QuestCatalog.new()
	var list: Variant = d.get("quests", [])
	if list is Array:
		for v: Variant in list:
			if v is Dictionary:
				var id := JsonRead.text(v as Dictionary, "id")
				if id != "" and not c._quests.has(id):
					c._quests[id] = v as Dictionary
					c._ids.append(id)
	return c


## Every quest id, in file order.
func ids() -> PackedStringArray:
	return _ids


func has(id: String) -> bool:
	return _quests.has(id)


func name_of(id: String) -> String:
	return JsonRead.text(_quest(id), "name", id)


func is_premium(id: String) -> bool:
	var v: Variant = _quest(id).get("premium", false)
	return v is bool and v


## The text before a quest is started: who to see and why.
func start_text(id: String) -> String:
	return JsonRead.text(_quest(id), "start")


## The text once it's complete.
func complete_text(id: String) -> String:
	return JsonRead.text(_quest(id), "complete")


func stage_count(id: String) -> int:
	return _stages(id).size()


## A stage's journal text (stages count from 1), or "".
func journal(id: String, stage: int) -> String:
	var s := _stage(id, stage)
	return JsonRead.text(s, "journal")


## How many kills a stage needs, or 0 if it isn't a kill stage.
func kill_count(id: String, stage: int) -> int:
	return JsonRead.whole(_stage(id, stage), "count")


func quest_points(id: String) -> int:
	return JsonRead.whole(JsonRead.object(_quest(id), "rewards"), "quest_points")


## The skill levels a quest needs: [{"skill": id, "level": n}, …].
func skill_requirements(id: String) -> Array[Dictionary]:
	return _list(JsonRead.object(_quest(id), "requirements"), "skills")


## The quests that must be complete first (ids).
func quest_requirements(id: String) -> PackedStringArray:
	var out := PackedStringArray()
	var v: Variant = JsonRead.object(_quest(id), "requirements").get("quests", [])
	if v is Array:
		for q: Variant in v:
			if q is String:
				out.append(q as String)
	return out


## The XP a quest gives: [{"skill": id, "xp": n}, …].
func xp_rewards(id: String) -> Array[Dictionary]:
	return _list(JsonRead.object(_quest(id), "rewards"), "xp")


## The items a quest gives: [{"item": id, "qty": n}, …].
func item_rewards(id: String) -> Array[Dictionary]:
	return _list(JsonRead.object(_quest(id), "rewards"), "items")


## The rewards as lines to show ("200 Crafting XP", "Shell necklace", "2 × Lungfish",
## "1 quest point"). skill_name turns a skill id into its name, items names items.
func reward_lines(id: String, skill_name: Callable, items: ItemCatalog) -> PackedStringArray:
	var out := PackedStringArray()
	for r: Dictionary in xp_rewards(id):
		out.append("%s %s XP" % [PlayerSkills.group_digits(JsonRead.whole(r, "xp")), skill_name.call(JsonRead.text(r, "skill"))])
	for r: Dictionary in item_rewards(id):
		var qty := JsonRead.whole(r, "qty", 1)
		var item_name := items.name_of(JsonRead.text(r, "item"))
		out.append(item_name if qty == 1 else "%d × %s" % [qty, item_name])
	var points := quest_points(id)
	if points > 0:
		out.append("%d quest point%s" % [points, "" if points == 1 else "s"])
	return out


func _quest(id: String) -> Dictionary:
	return _quests[id] if _quests.has(id) else {}


func _stages(id: String) -> Array:
	var v: Variant = _quest(id).get("stages", [])
	return v as Array if v is Array else []


func _stage(id: String, stage: int) -> Dictionary:
	var stages := _stages(id)
	if stage < 1 or stage > stages.size() or not stages[stage - 1] is Dictionary:
		return {}
	return stages[stage - 1] as Dictionary


static func _list(d: Dictionary, key: String) -> Array[Dictionary]:
	var out: Array[Dictionary] = []
	var v: Variant = d.get(key, [])
	if v is Array:
		for e: Variant in v:
			if e is Dictionary:
				out.append(e as Dictionary)
	return out
