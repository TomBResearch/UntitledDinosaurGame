class_name PlayerSkills
extends RefCounted
## Your XP in every skill as the server last sent it (skills on joining, then xp_gained), and the
## levels it gives, for the skills panel. Display only: the server owns XP and levels (CLAUDE.md
## rule 2); levels come from the same curve as the server's (Progression, data/progression.json).
## Skills are indexed as in data/skills.json, like the protocol. It also keeps your boosts (from
## tonics) as the server last sent them: how many levels each boosted skill counts as on top, and the
## server tick each ends on.

## A skill's XP or boost changed (skill is its index), or every skill's did (skill is -1).
signal changed(skill: int)

const DATA_PATH := "res://data/skills.json"

var ids: PackedStringArray = PackedStringArray()
var names: PackedStringArray = PackedStringArray()
var groups: PackedStringArray = PackedStringArray()
var progression: Progression
## Ticks per second, to turn a boost's end tick into time left (the server's, from welcome).
var tick_hz: int = 20
var _xp: PackedInt64Array = PackedInt64Array()
var _boost: PackedInt32Array = PackedInt32Array()
var _boost_ends: PackedInt64Array = PackedInt64Array()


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
	s._boost.resize(s.ids.size())
	s._boost.fill(0)
	s._boost_ends.resize(s.ids.size())
	s._boost_ends.fill(0)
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


## Every boost you have now (the boosts message): any skill not in the list has none.
func set_boosts(list: Array[Proto.Boost]) -> void:
	_boost.fill(0)
	_boost_ends.fill(0)
	for b in list:
		if b.skill < count():
			_boost[b.skill] = b.amount
			_boost_ends[b.skill] = b.ends_tick
	changed.emit(-1)


## How many levels a skill is boosted by (0: none).
func boost(skill: int) -> int:
	return _boost[skill]


## The level a skill counts as in combat: its level plus any boost (it can pass the maximum).
func boosted_level(skill: int) -> int:
	return level(skill) + _boost[skill]


## The server tick a skill's boost ends on (0: no boost).
func boost_ends(skill: int) -> int:
	return _boost_ends[skill]


## The skills with a boost, in data/skills.json order.
func boosted_skills() -> PackedInt32Array:
	var out := PackedInt32Array()
	for i in count():
		if _boost[i] > 0:
			out.append(i)
	return out


## How long a boost has left at server tick now_tick, as m:ss (0:00 once it's due to end).
func time_left(skill: int, now_tick: float) -> String:
	var secs := maxi(0, ceili((float(_boost_ends[skill]) - now_tick) / float(tick_hz)))
	return "%d:%02d" % [secs / 60, secs % 60]


## One line for every boost, for the HUD beside your HP: "Strength +2 4:59". "" with none.
func boosts_text(now_tick: float) -> String:
	var parts := PackedStringArray()
	for i in boosted_skills():
		parts.append("%s +%d %s" % [names[i], _boost[i], time_left(i, now_tick)])
	return "   ".join(parts)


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


## The hover text for a skill. now_tick (the server tick) is for a boost's time left.
func describe(skill: int, now_tick: float = 0.0) -> String:
	var lines := PackedStringArray([names[skill], "XP: %s" % group_digits(_xp[skill])])
	if _boost[skill] > 0:
		lines.append("Boosted to %d (+%d): %s left" % [boosted_level(skill), _boost[skill], time_left(skill, now_tick)])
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
