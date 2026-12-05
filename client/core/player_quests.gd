class_name PlayerQuests
extends RefCounted
## Your quests as the server sent them: each started quest's stage and progress, and your quest
## points. The server decides all of it (CLAUDE.md rule 1); this only keeps what it said, and words
## the journal from the QuestCatalog's text.

## A quest's stage when it's complete (as on the server).
const DONE := 255
## Earlier stages are greyed; the closing text is green.
const DONE_COLOR := Color(0.62, 0.58, 0.5)
const COMPLETE_COLOR := Color(0.55, 1.0, 0.45)

enum Status { NOT_STARTED, IN_PROGRESS, COMPLETE }

## Emitted when quests change: a quest id, or "" when everything did (the join list).
signal changed(quest_id: String)

var catalog: QuestCatalog = null
var points: int = 0
## Quest id -> stage (1..N, or DONE), and quest id -> progress in that stage.
var _stage: Dictionary[String, int] = {}
var _progress: Dictionary[String, int] = {}


func _init(quest_catalog: QuestCatalog = null) -> void:
	catalog = quest_catalog


## Every quest's state, from the quests message on joining.
func set_all(list: Array[Proto.QuestState], quest_points: int) -> void:
	_stage.clear()
	_progress.clear()
	for q in list:
		_stage[q.quest_id] = q.stage
		_progress[q.quest_id] = q.progress
	points = quest_points
	changed.emit("")


## One quest changed (started, a new stage, a kill counted, or done). Returns true if it was just
## started.
func set_quest(q: Proto.QuestState) -> bool:
	var started := not _stage.has(q.quest_id)
	_stage[q.quest_id] = q.stage
	_progress[q.quest_id] = q.progress
	changed.emit(q.quest_id)
	return started


## A quest was completed: your quest points now.
func set_points(quest_points: int) -> void:
	points = quest_points
	changed.emit("")


func stage(id: String) -> int:
	return _stage.get(id, 0)


func progress(id: String) -> int:
	return _progress.get(id, 0)


func status(id: String) -> Status:
	var s := stage(id)
	if s == 0:
		return Status.NOT_STARTED
	return Status.COMPLETE if s == DONE else Status.IN_PROGRESS


## The quests with a status, in the catalog's order, then any the server knows that this client's
## data doesn't (shown by id).
func with_status(want: Status) -> PackedStringArray:
	var out := PackedStringArray()
	for id in catalog.ids():
		if status(id) == want:
			out.append(id)
	for id: String in _stage:
		if not catalog.has(id) and status(id) == want:
			out.append(id)
	return out


## The journal for a quest, written so far, as BBCode: the start text for a quest not started (with
## what it needs), each stage reached (earlier ones greyed), kill progress ("2/3") on the current
## one, and the closing text once it's complete.
func journal_bbcode(id: String, skill_name: Callable) -> String:
	var lines := PackedStringArray()
	var s := stage(id)
	if s == 0:
		lines.append(_escape(catalog.start_text(id)))
		var needs := _requirements(id, skill_name)
		if not needs.is_empty():
			lines.append("[color=#%s]Needs: %s[/color]" % [DONE_COLOR.to_html(false), _escape(", ".join(needs))])
		return "\n\n".join(lines)
	var last := catalog.stage_count(id) if s == DONE else mini(s, catalog.stage_count(id))
	for i in range(1, last + 1):
		var text := _escape(catalog.journal(id, i))
		if i < s:
			lines.append("[color=#%s]%s[/color]" % [DONE_COLOR.to_html(false), text])
			continue
		var count := catalog.kill_count(id, i)
		if count > 0:
			text += " (%d/%d)" % [mini(progress(id), count), count]
		lines.append(text)
	if s == DONE:
		lines.append("[color=#%s]%s[/color]" % [COMPLETE_COLOR.to_html(false), _escape(catalog.complete_text(id))])
		lines.append("[color=#%s]Quest complete![/color]" % COMPLETE_COLOR.to_html(false))
	return "\n\n".join(lines)


func _requirements(id: String, skill_name: Callable) -> PackedStringArray:
	var out := PackedStringArray()
	for r: Dictionary in catalog.skill_requirements(id):
		out.append("level %d %s" % [JsonRead.whole(r, "level"), skill_name.call(JsonRead.text(r, "skill"))])
	for q in catalog.quest_requirements(id):
		out.append(catalog.name_of(q))
	if catalog.is_premium(id):
		out.append("Premium")
	return out


## Text made safe to put in BBCode: a "[" can't open a tag.
static func _escape(text: String) -> String:
	return text.replace("[", "[lb]")
