class_name ChatLog
extends RefCounted
## The chat box's lines, newest last, trimmed to the last MAX_LINES. Pure data, so it's tested
## without a scene. The text is kept exactly as the server sent it: the chat box shows it as plain
## text, never as BBCode.

## How many lines the chat box keeps.
const MAX_LINES := 50
## What you're told when you die, and when you're back.
const DIED_TEXT := "Oh dear, you are dead!"
const RESPAWNED_TEXT := "You come round, none the worse for it."


## One line in the chat box.
class Line:
	extends RefCounted
	## The speaker's name, or "" for a game message (system_message).
	var name: String = ""
	var text: String = ""
	var role: Proto.Role = Proto.Role.NORMAL
	## The line is from you.
	var is_self: bool = false
	## Good news from the game (a level-up), shown in its own colour. Only for game messages.
	var is_notice: bool = false
	## A game line that isn't a warning (examine text): shown plainly rather than in red.
	var is_info: bool = false
	## The speaker's entity id (0 for a game message), for reporting them from their name.
	var entity: int = 0

	func _init(line_name: String, line_text: String, line_role: Proto.Role, self_line: bool) -> void:
		name = line_name
		text = line_text
		role = line_role
		is_self = self_line

	func is_system() -> bool:
		return name == ""


var max_lines: int = MAX_LINES
var lines: Array[Line] = []


## Adds a line. Returns true if the oldest line was dropped to make room.
func add(line: Line) -> bool:
	lines.append(line)
	if lines.size() <= max_lines:
		return false
	lines = lines.slice(lines.size() - max_lines)
	return true


func size() -> int:
	return lines.size()


func clear() -> void:
	lines.clear()


## The badge shown before a name for the account role ("" for normal players).
static func badge(role: Proto.Role) -> String:
	match role:
		Proto.Role.PREMIUM:
			return "Premium"
		Proto.Role.MODERATOR:
			return "Mod"
		Proto.Role.ADMIN:
			return "Admin"
		Proto.Role.OWNER:
			return "Owner"
	return ""


## The English text for an item_refused.
static func item_refused_text(m: Proto.ItemRefused, catalog: ItemCatalog) -> String:
	match m.reason:
		Proto.ItemRefusal.NO_ROOM:
			return "You don't have enough inventory space."
		Proto.ItemRefusal.LEVEL_TOO_LOW:
			return "You need level %d %s to wear that." % [m.level, catalog.skill_name(m.skill)]
		Proto.ItemRefusal.BANK_FULL:
			return "You don't have enough room in your bank."
		Proto.ItemRefusal.CANT_REACH:
			return "You can't reach that."
		Proto.ItemRefusal.GONE:
			return "Too late, it's gone."
	return "You can't do that."


## The English text for a dialogue_message.
static func dialogue_text(m: Proto.DialogueMessage, catalog: ItemCatalog) -> String:
	match m.note:
		Proto.DialogueNote.CANT_REACH:
			return "You can't reach them."
		Proto.DialogueNote.INVENTORY_FULL:
			return "You don't have enough inventory space."
		Proto.DialogueNote.MISSING_ITEMS:
			return "You don't have the %s any more." % catalog.name_of(m.item_id).to_lower()
		Proto.DialogueNote.NOT_NOW:
			return "You can't do that just now."
	return "You can't do that."


## The English text for a gather_message, worded with the node's action and tool from data/nodes/.
static func gather_text(m: Proto.GatherMessage, nodes: NodeCatalog, items: ItemCatalog) -> String:
	var verb := nodes.action_of(m.node_id).to_lower()
	var tool := nodes.tool_of(m.node_id)
	match m.note:
		Proto.GatherNote.INVENTORY_FULL:
			return "Your inventory is full."
		Proto.GatherNote.DEPLETED:
			return "There's nothing left to %s here." % verb
		Proto.GatherNote.LEVEL_TOO_LOW:
			return "You need level %d %s to %s that." % [m.level, items.skill_name(m.skill), verb]
		Proto.GatherNote.NO_TOOL:
			return "You need %s %s to %s that." % [article(tool), tool, verb]
		Proto.GatherNote.TOOL_LEVEL:
			return "You need level %d %s to use your %s." % [m.level, items.skill_name(m.skill), items.name_of(m.item_id).to_lower()]
		Proto.GatherNote.TOOL_TIER:
			return "You need a better %s to %s that." % [tool, verb]
		Proto.GatherNote.CANT_REACH:
			return "You can't reach that."
	return "You can't do that."


## The English text for a make_message, worded with the recipe's action and output from
## data/recipes/ ("You cook the lungfish.").
static func make_text(m: Proto.MakeMessage, recipes: RecipeCatalog, items: ItemCatalog) -> String:
	var verb := recipes.action_of(m.recipe).to_lower()
	var output := items.name_of(recipes.output_of(m.recipe)).to_lower()
	match m.note:
		Proto.MakeNote.MADE:
			if recipes.skill_of(m.recipe) == "cooking":
				return "You %s the %s." % [verb, output]
			return "You %s %s %s." % [verb, article(output), output]
		Proto.MakeNote.FAILED:
			if recipes.skill_of(m.recipe) == "cooking":
				return "You accidentally burn the %s." % output
			return "You fail to %s the %s." % [verb, output]
		Proto.MakeNote.NOTHING_TO_MAKE:
			return "You don't have anything you can use here."
		Proto.MakeNote.LEVEL_TOO_LOW:
			return "You need level %d %s to %s that." % [m.level, items.skill_name(m.skill), verb]
		Proto.MakeNote.INVENTORY_FULL:
			return "Your inventory is full."
		Proto.MakeNote.CANT_REACH:
			return "You can't reach that."
	return "You can't do that."


## The English text for ate: what you ate, and how much it healed if anything.
static func ate_text(m: Proto.Ate, items: ItemCatalog) -> String:
	var text := "You eat the %s." % items.name_of(m.item_id).to_lower()
	if m.healed > 0:
		text += " It heals %d hitpoint%s." % [m.healed, "" if m.healed == 1 else "s"]
	return text


## The English text for drank: what you drank.
static func drank_text(m: Proto.Drank, items: ItemCatalog) -> String:
	return "You drink the %s." % items.name_of(m.item_id).to_lower()


## The English text for a boost_message: a boost wore off, or a drink was refused. skill_names are
## the skills' display names, in data/skills.json order.
static func boost_text(m: Proto.BoostMessage, skill_names: PackedStringArray) -> String:
	match m.note:
		Proto.BoostNote.ALREADY_STRONGER:
			return "You already feel stronger than that."
		Proto.BoostNote.WORN_OFF:
			var skill := skill_names[m.skill] if m.skill < skill_names.size() else "skill"
			return "Your %s boost has worn off." % skill
	return ""


## "an" before a vowel, "a" otherwise.
static func article(word: String) -> String:
	return "an" if word != "" and "aeiou".contains(word[0].to_lower()) else "a"


## The English text for a hunt_message: a Hunting task given, checked, finished or skipped, or why
## not, and attacks refused for your Hunting level.
static func hunt_text(m: Proto.HuntMessage, creatures: CreatureCatalog) -> String:
	var creature := creatures.name_of(m.creature)
	match m.note:
		Proto.HuntNote.ASSIGNED:
			return "New hunting task: %s, %d to kill." % [creature, m.amount]
		Proto.HuntNote.COMPLETED:
			return "You've finished your hunting task! You earn %d Hunt points." % m.amount
		Proto.HuntNote.SKIPPED:
			return "You skip your hunting task (%s) for %d Hunt points." % [creature, m.amount]
		Proto.HuntNote.SKIP_TOO_FEW_POINTS:
			return "Skipping a hunting task costs %d Hunt points, and you don't have enough." % m.amount
		Proto.HuntNote.HAS_TASK:
			return "Your hunting task: %s, %d left to kill." % [creature, m.amount]
		Proto.HuntNote.NO_TASK:
			return "You don't have a hunting task."
		Proto.HuntNote.NONE_ELIGIBLE:
			return "There's no hunting task for your level yet."
		Proto.HuntNote.LEVEL_TOO_LOW:
			return "You need Hunting level %d to hurt the %s." % [m.amount, creature.to_lower()]
	return ""


## The English text for a system_message key. seconds is the message's countdown, for the keys
## that have one.
static func system_text(key: Proto.SystemKey, seconds: int = 0) -> String:
	match key:
		Proto.SystemKey.CHAT_MUTED:
			return "You're muted, so nobody heard that."
		Proto.SystemKey.IDLE_WARNING:
			return "You've been idle for a while. You'll be logged out in %s unless you do something." % duration_text(seconds)
		Proto.SystemKey.SHUTDOWN_WARNING:
			return "The world is restarting in %s. Your progress will be saved." % duration_text(seconds)
	return "(unknown game message %d)" % key


## What a mute_state says: you've been muted or unmuted, or you're still muted (on joining, and
## instead of a line you tried to say).
static func mute_text(m: Proto.MuteState) -> String:
	match m.note:
		Proto.MuteNote.MUTED:
			if m.permanent:
				return "A staff member has muted you permanently. Nobody hears your chat until it's lifted."
			return "A staff member has muted you for %s. Nobody hears your chat until then." % mute_duration_text(m.seconds)
		Proto.MuteNote.UNMUTED:
			return "A staff member has lifted your mute. You can chat again."
		Proto.MuteNote.STILL_MUTED:
			if m.permanent:
				return "You're muted: nobody hears your chat until a staff member lifts it."
			return "You're muted: nobody hears your chat for another %s." % mute_duration_text(m.seconds)
	return ""


## What came of a staff action you asked for (staff_result).
static func staff_result_text(m: Proto.StaffResult) -> String:
	var who := m.name if m.name != "" else "That player"
	match m.outcome:
		Proto.StaffOutcome.DONE:
			match m.action:
				Proto.StaffAction.MUTE:
					if m.length == Proto.MuteLength.PERMANENT:
						return "Muted %s permanently." % m.name
					return "Muted %s for %s." % [m.name, MUTE_LENGTHS.get(m.length, "a while")]
				Proto.StaffAction.UNMUTE:
					return "Unmuted %s." % m.name
				Proto.StaffAction.KICK:
					return "Kicked %s." % m.name
				Proto.StaffAction.TELEPORT:
					return "Teleported to %s." % m.name
			return "Done."
		Proto.StaffOutcome.NOT_STAFF:
			return "You can't do that: you aren't staff."
		Proto.StaffOutcome.RANK:
			return "You can't do that to %s: they rank the same as you or higher." % m.name
		Proto.StaffOutcome.GONE:
			return "%s isn't here any more." % who
		Proto.StaffOutcome.UNAVAILABLE:
			return "That couldn't be done just now. Try again."
		Proto.StaffOutcome.DEAD:
			return "You can't teleport while you're dead."
	return ""


## What came of a report you sent (report_result).
static func report_result_text(m: Proto.ReportResult) -> String:
	var who := m.name if m.name != "" else "that player"
	match m.outcome:
		Proto.ReportOutcome.SENT:
			return "Thanks, your report about %s was sent. Staff will look at it." % who
		Proto.ReportOutcome.YOURSELF:
			return "You can't report yourself."
		Proto.ReportOutcome.UNKNOWN:
			if m.name == "":
				return "There's nobody by that name to report."
			return "There's nobody called %s to report." % m.name
		Proto.ReportOutcome.RATE_LIMITED:
			return "You've sent a lot of reports. Try again later."
		Proto.ReportOutcome.FAILED:
			return "Your report couldn't be sent just now. Try again."
	return ""


## Mute lengths in words, as staff pick them.
const MUTE_LENGTHS: Dictionary[Proto.MuteLength, String] = {
	Proto.MuteLength.HOUR: "1 hour",
	Proto.MuteLength.DAY: "24 hours",
	Proto.MuteLength.WEEK: "7 days",
}


## How long a mute has left, in words: exact hours up to a day ("1 hour", "24 hours"), whole days
## ("7 days"), and otherwise roughly ("6 days 23 hours", "3 hours 12 minutes", "5 minutes", "under
## a minute").
static func mute_duration_text(seconds: int) -> String:
	var days := seconds / 86400
	var hours := (seconds % 86400) / 3600
	var minutes := (seconds % 3600) / 60
	if seconds > 0 and seconds % 3600 == 0 and seconds <= 86400:
		return _plural(seconds / 3600, "hour")
	if seconds > 0 and seconds % 86400 == 0:
		return _plural(days, "day")
	if days > 0:
		return "%s %s" % [_plural(days, "day"), _plural(hours, "hour")]
	if hours > 0:
		return "%s %s" % [_plural(hours, "hour"), _plural(minutes, "minute")]
	if minutes > 0:
		return _plural(minutes, "minute")
	return "under a minute"


static func _plural(n: int, unit: String) -> String:
	return "%d %s%s" % [n, unit, "" if n == 1 else "s"]


## The chat line for reaching a new level.
static func level_up_text(skill_name: String, level: int) -> String:
	return "Congratulations! You've reached level %d in %s." % [level, skill_name]


## A countdown in words: "1 minute", "2 minutes", "90 seconds", "1 second".
static func duration_text(seconds: int) -> String:
	if seconds >= 60 and seconds % 60 == 0:
		var minutes := seconds / 60
		return "1 minute" if minutes == 1 else "%d minutes" % minutes
	return "1 second" if seconds == 1 else "%d seconds" % seconds


## Why your attack didn't start or stopped.
static func combat_text(note: Proto.CombatNote) -> String:
	match note:
		Proto.CombatNote.CANT_REACH:
			return "You can't reach that."
		Proto.CombatNote.ALREADY_DEAD:
			return "It's already dead."
	return "You can't attack that."


## Why your ranged or voodoo attack didn't start or stopped: "You have no shot left.", "Flint shot is
## too good for your Fern slingshot to fire.", "Your Fern staff can't cast Stone shot." and the like
## (weapon_id is what you're wielding: a staff casts charm stones, a slingshot fires shot).
static func ranged_text(m: Proto.RangedMessage, weapon_id: String, catalog: ItemCatalog) -> String:
	var staff := weapon_id != "" and JsonRead.text(catalog.weapon_of(weapon_id), "style") == "voodoo"
	var weapon := catalog.name_of(weapon_id) if weapon_id != "" else ("staff" if staff else "slingshot")
	var verb := "cast" if staff else "fire"
	match m.note:
		Proto.RangedNote.NO_AMMO:
			return "You have no charm stones left." if staff else "You have no shot left."
		Proto.RangedNote.AMMO_TOO_STRONG:
			return "%s is too good for your %s to %s." % [catalog.name_of(m.item_id), weapon, verb]
		Proto.RangedNote.WRONG_AMMO:
			return "Your %s can't %s %s." % [weapon, verb, catalog.name_of(m.item_id)]
	return "You can't %s that." % verb


## A rare drop: "Rare drop: Razor-sharp tooth!", or "Rare drop: 2 × Razor-sharp tooth!".
## Why an ability key did nothing.
static func ability_text(note: Proto.AbilityNote) -> String:
	match note:
		Proto.AbilityNote.COOLING_DOWN:
			return "That isn't ready yet."
		Proto.AbilityNote.NONE:
			return "You have nothing on that key with what you're wielding."
		Proto.AbilityNote.NO_TARGET:
			return "Pick a creature to fight first."
		Proto.AbilityNote.TOO_FAR:
			return "That's too far away."
		Proto.AbilityNote.TOO_CLOSE:
			return "You're already close enough."
		Proto.AbilityNote.BLOCKED:
			return "Something's in the way."
		Proto.AbilityNote.BUSY:
			return "You can't do that just now."
	return "You can't do that right now."


## What using an item on something says when no quest wants it (quest_message nothing_happens, or
## the client's own answer for things no quest can want).
const NOTHING_HAPPENS := "Nothing interesting happens."


## The English text for a quest_message: nothing happened, or a quest can't be started yet (and why).
## quests names quests, skill_name turns a skill id into its name.
static func quest_text(m: Proto.QuestMessage, quests: QuestCatalog, skill_name: Callable) -> String:
	var quest := quests.name_of(m.quest_id)
	match m.note:
		Proto.QuestNote.ALREADY_STARTED:
			return "You've already started %s." % quest
		Proto.QuestNote.NEEDS_LEVEL:
			return "You need level %d %s to start %s." % [m.level, skill_name.call(m.skill), quest]
		Proto.QuestNote.NEEDS_QUEST:
			return "You need to finish %s before starting %s." % [quests.name_of(m.need), quest]
		Proto.QuestNote.NEEDS_PREMIUM:
			return "You need Premium to start %s." % quest
	return NOTHING_HAPPENS


static func rare_drop_text(id: String, qty: int, catalog: ItemCatalog) -> String:
	var item := catalog.name_of(id)
	if qty > 1:
		item = "%d × %s" % [qty, item]
	return "Rare drop: %s!" % item


## A boss called for help: "The Raptor matriarch calls for help!"
static func creature_call_text(id: String, catalog: CreatureCatalog) -> String:
	return "The %s calls for help!" % catalog.name_of(id)


## New starting gear: "You've been given some new starting gear: Bone club."
static func kit_added_text(ids: Array[String], catalog: ItemCatalog) -> String:
	var names := PackedStringArray()
	for id in ids:
		names.append(catalog.name_of(id))
	return "You've been given some new starting gear: %s." % ", ".join(names)
