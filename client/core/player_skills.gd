class_name PlayerSkills
extends RefCounted
## Your XP in every skill as the server last sent it (skills on joining, then xp_gained), and the
## levels it gives, for the skills panel. Display only: the server owns XP and levels (CLAUDE.md
## rule 2); levels come from the same curve as the server's (Progression, data/progression.json).
## Skills are indexed as in data/skills.json, like the protocol.

## A skill's XP changed (skill is its index), or every skill's did (skill is -1).
signal changed(skill: int)

const DATA_PATH := "res://data/skills.json"

var ids: PackedStringArray = PackedStringArray()
var names: PackedStringArray = PackedStringArray()
var groups: PackedStringArray = PackedStringArray()
var progression: Progression
var _xp: PackedInt64Array = PackedInt64Array()


static func load_default() -> PlayerSkills:
	var parsed: Variant = JSON.parse_string(FileAccess.get_file_as_string(DATA_PATH))
	assert(parsed is Dictionary, "Missing %s: run tools/check.sh (it generates client data)" % DATA_PATH)
	return from_data(parsed as Dictionary, Progression.load_default())


## Builds the skill list from data/skills.json's contents.
static func from_data(data: Dictionary, p: Progression) -> PlayerSkills:
	var s := PlayerSkills.new()
	s.progression = p
	var list: Variant = data.get("skills")
	if list is Array:
		for entry: Variant in list as Array:
			if entry is Dictionary:
				var d: Dictionary = entry
				s.ids.append(JsonRead.text(d, "id"))
				s.names.append(JsonRead.text(d, "name"))
				s.groups.append(JsonRead.text(d, "group"))
	s._xp.resize(s.ids.size())
	s._xp.fill(0)
	return s


func count() -> int:
	return ids.size()


## Every skill's XP, in data/skills.json order (the skills message). Missing entries are 0.
func set_all(xp_list: Array[int]) -> void:
	for i in count():
		_xp[i] = xp_list[i] if i < xp_list.size() else 0
	changed.emit(-1)


## One skill's new total XP (xp_gained). Unknown skills are ignored.
func set_xp(skill: int, total: int) -> void:
	if skill < 0 or skill >= count():
		return
	_xp[skill] = total
	changed.emit(skill)


func xp(skill: int) -> int:
	return _xp[skill]


func level(skill: int) -> int:
	return progression.level_for_xp(_xp[skill])


## The sum of every skill's level.
func total_level() -> int:
	var total := 0
	for i in count():
		total += level(i)
	return total


## The total XP for the next level, or 0 at the maximum level.
func next_level_xp(skill: int) -> int:
	var l := level(skill)
	return 0 if l >= progression.max_level else progression.xp_for_level(l + 1)


## How far through the current level, 0 to 1 (1 at the maximum level).
func progress(skill: int) -> float:
	var l := level(skill)
	if l >= progression.max_level:
		return 1.0
	var from := progression.xp_for_level(l)
	return float(_xp[skill] - from) / float(progression.xp_for_level(l + 1) - from)


## The hover text for a skill.
func describe(skill: int) -> String:
	var lines := PackedStringArray([names[skill], "XP: %s" % group_digits(_xp[skill])])
	var next := next_level_xp(skill)
	if next == 0:
		lines.append("Maximum level")
	else:
		lines.append("Level %d at: %s" % [level(skill) + 1, group_digits(next)])
		lines.append("XP to go: %s" % group_digits(next - _xp[skill]))
	return "\n".join(lines)


## 6387165 -> "6,387,165".
static func group_digits(n: int) -> String:
	var digits := str(absi(n))
	var out := ""
	for i in digits.length():
		if i > 0 and (digits.length() - i) % 3 == 0:
			out += ","
		out += digits[i]
	return ("-" if n < 0 else "") + out
