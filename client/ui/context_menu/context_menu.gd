class_name ContextMenu
extends PopupMenu
## A right-click menu (nodes, creatures, stations, ground items, inventory, equipment and bank
## items) that closes on its own when the mouse moves off it, so you don't have to click somewhere
## else to get rid of it. Closing this way picks nothing and sends nothing.
##
## Touch-safe: a touch screen has no hover, and the mouse events Godot makes up from touches
## (device InputEvent.DEVICE_ID_EMULATION) never close it. It closes as any popup does: a tap
## outside, or Escape.

## Every ContextMenu is in this group, so the game screen can tell whether a click is closing one.
const GROUP := &"context_menus"
## How far past the menu's edge (pixels) the mouse may stray before the menu closes, so a small
## slip or an overshoot while reaching for the bottom option doesn't close it.
const LEAVE_MARGIN := 16.0

## How far (pixels) a menu opened by a held finger keeps from it (see open_at).
const FINGER_CLEAR := 24.0

## The process frame this menu last closed in (-1: never).
var _closed_frame: int = -1


func _init() -> void:
	add_to_group(GROUP)
	# An open popup gets every mouse motion, inside it or not, in its own coordinates.
	window_input.connect(_on_window_input)
	popup_hide.connect(func() -> void: _closed_frame = Engine.get_process_frames())


func _on_window_input(event: InputEvent) -> void:
	var motion := event as InputEventMouseMotion
	if motion != null:
		pointer_moved(motion.position, motion.device)


## The mouse moved to at (in the menu's own coordinates) on device: closes the menu if that's
## further than LEAVE_MARGIN off it, unless the motion came from a touch. True if it closed.
func pointer_moved(at: Vector2, device: int = 0) -> bool:
	if not visible or device == InputEvent.DEVICE_ID_EMULATION:
		return false
	if Rect2(Vector2.ZERO, Vector2(size)).grow(LEAVE_MARGIN).has_point(at):
		return false
	hide()
	return true


## Opens the menu with its top left corner at at (in the game's viewport).
##
## A tap and hold opens it while the finger is still down, and Godot picks the option under a held
## button when it's let go. A menu pushed back on screen at an edge could sit under the finger, so
## lifting it would pick an option by accident: while a finger (a touch's made-up left button) is
## down, the menu is moved clear of it, below it or else above.
func open_at(at: Vector2) -> void:
	reset_size()
	popup(Rect2i(Vector2i(at), Vector2i.ZERO))
	var parent := get_parent()
	if parent == null or not Input.is_mouse_button_pressed(MOUSE_BUTTON_LEFT):
		return
	# The viewport the menu is shown in (the game's), where the finger and the menu's position are.
	var vp := parent.get_viewport()
	var rect := Rect2(Vector2(position), Vector2(size))
	position = Vector2i(clear_of(rect, vp.get_mouse_position(), vp.get_visible_rect()))


## Where a menu at rect goes to be at least FINGER_CLEAR from finger, inside bounds: where it is if
## it already is, else just below the finger, or just above if there's no room below.
static func clear_of(rect: Rect2, finger: Vector2, bounds: Rect2) -> Vector2:
	if not rect.grow(FINGER_CLEAR).has_point(finger):
		return rect.position
	var y := finger.y + FINGER_CLEAR
	if y + rect.size.y > bounds.end.y:
		y = finger.y - FINGER_CLEAR - rect.size.y
	return Vector2(rect.position.x, maxf(y, bounds.position.y))


## Whether this menu is open, or closed during this frame (a click outside closes a popup in the
## same frame as the click reaches the game).
func open_or_just_closed() -> bool:
	return visible or _closed_frame == Engine.get_process_frames()


## Whether a click now is the one that closes a context menu, so it should do nothing else.
static func any_open(tree: SceneTree) -> bool:
	for n in tree.get_nodes_in_group(GROUP):
		var m := n as ContextMenu
		if m != null and m.open_or_just_closed():
			return true
	return false
