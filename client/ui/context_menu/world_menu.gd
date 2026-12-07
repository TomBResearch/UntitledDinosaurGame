class_name WorldMenu
extends ContextMenu
## The right-click menu for the world: every option for everything under the mouse, RuneScape
## style, each entry naming its thing ("Take Hides", "Attack Small raptor (level 3)"). The game
## screen gathers what's under the mouse (GameScreen.pick_all) and says each thing's words; this
## puts them in order and tells the game which entry was picked. It decides nothing: every entry
## ends in an intent the server checks, or in examine text.
##
## Order (arrange): each thing's action, topmost first, so the first entry is what a left click
## would do; then Walk here; then each player's options (for staff, "Staff menu Grok"; then, for
## everyone, "Report Grok"); then each thing's Examine in the same order; then Cancel. Entries with
## exactly the same words are shown once (the topmost thing's).

## An entry was picked (never for Cancel, or when the menu closes without a pick).
signal chosen(entry: Entry)

## What an entry does.
enum Kind {
	ACTION, ## the thing's own action: what a left click on it does (Take, Attack, Chop, Talk-to...)
	WALK, ## walk to the ground under the mouse
	EXAMINE, ## its examine text in chat (the server isn't asked)
	STAFF, ## a player's staff menu (staff only; the server checks every action)
	REPORT, ## report a player to staff (anyone)
	CANCEL, ## nothing
}

## The most things listed: more than this under one point is a heap, and the menu stays on screen.
const MAX_THINGS := 8
const WALK_HERE := "Walk here"
const CANCEL := "Cancel"


## One thing under the mouse, as the game screen describes it: its action's words, its examine's
## words, its staff menu's words and its report's words ("" for none), and the game's own note of
## what it is (a GameScreen.Picked).
class Thing:
	extends RefCounted
	var action := ""
	var examine := ""
	var staff := ""
	var report := ""
	var target: RefCounted = null

	func _init(action_text: String = "", examine_text: String = "", what: RefCounted = null, staff_text: String = "", report_text: String = "") -> void:
		action = action_text
		examine = examine_text
		target = what
		staff = staff_text
		report = report_text


## One menu entry: its words, what it does, and the thing (or, for Walk here, the ground point) it
## does it to.
class Entry:
	extends RefCounted
	var label := ""
	var kind := Kind.CANCEL
	var target: RefCounted = null

	func _init(text: String, what: Kind, on: RefCounted) -> void:
		label = text
		kind = what
		target = on


var _entries: Array[Entry] = []


func _init() -> void:
	super()
	id_pressed.connect(_on_id_pressed)


## The entries for things (topmost first; only the first MAX_THINGS count), with Walk here to
## `walk` if it isn't null, and Cancel last.
static func arrange(things: Array[Thing], walk: RefCounted) -> Array[Entry]:
	var shown := things.slice(0, MAX_THINGS)
	var out: Array[Entry] = []
	var seen := {}
	for t: Thing in shown:
		_add(out, seen, t.action, Kind.ACTION, t.target)
	if walk != null:
		_add(out, seen, WALK_HERE, Kind.WALK, walk)
	for t: Thing in shown:
		_add(out, seen, t.staff, Kind.STAFF, t.target)
		_add(out, seen, t.report, Kind.REPORT, t.target)
	for t: Thing in shown:
		_add(out, seen, t.examine, Kind.EXAMINE, t.target)
	_add(out, seen, CANCEL, Kind.CANCEL, null)
	return out


static func _add(out: Array[Entry], seen: Dictionary, label: String, kind: Kind, target: RefCounted) -> void:
	if label == "" or seen.has(label):
		return
	seen[label] = true
	out.append(Entry.new(label, kind, target))


## Opens the menu at a screen point with these entries.
func show_entries(entries: Array[Entry], at: Vector2) -> void:
	_entries = entries
	clear()
	for i in entries.size():
		add_item(entries[i].label, i)
	reset_size()
	popup(Rect2i(Vector2i(at), Vector2i.ZERO))


## The entries now in the menu (tests read these).
func entries() -> Array[Entry]:
	return _entries


## The words of the entries now in the menu, in order.
func labels() -> PackedStringArray:
	var out := PackedStringArray()
	for e: Entry in _entries:
		out.append(e.label)
	return out


func _on_id_pressed(id: int) -> void:
	if id < 0 or id >= _entries.size() or _entries[id].kind == Kind.CANCEL:
		return
	chosen.emit(_entries[id])
