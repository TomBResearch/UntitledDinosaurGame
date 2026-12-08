class_name TouchGestures
extends Node
## Touch controls for the world, on a phone or tablet: fingers on the parts of the screen that no
## panel covers do what a mouse does there.
## - Tap: a left click (walk, attack, gather, talk, take), where the finger lifts.
## - Tap and hold (HOLD_S, finger kept still): a right click, so the menu of everything there.
## - Drag one finger: turn the camera, like a middle-button drag.
## - Pinch with two: zoom, like the mouse wheel.
##
## A tap acts when the finger lifts, not when it lands, so a drag or a hold is never also a tap.
## Panels and buttons take their own touches before this sees them (Godot makes mouse clicks from
## touches for them), and the game ignores those made-up clicks over the world, so nothing happens
## twice. A mouse is unaffected. Only intents come out of this; the server decides what they do.

## A touch was a tap: a left click at at (viewport pixels).
signal tapped(at: Vector2)
## A touch was held still for HOLD_S: a right click at at.
signal held(at: Vector2)
## One finger dragged by relative pixels: turn the camera by it.
signal dragged(relative: Vector2)
## Two fingers pinched: multiply the camera's distance by factor (under 1 when they spread).
signal pinched(factor: float)
## A first finger landed on the world at at (before it's known what it will be).
signal touch_started(at: Vector2)

## How long a finger must stay still to be a hold rather than a tap (seconds).
const HOLD_S := 0.45
## How far a finger may move (viewport pixels) and still be a tap or a hold, not a drag.
const DRAG_START_PX := 14.0

enum State {
	IDLE, ## No fingers down.
	PENDING, ## One finger down and still: a tap if it lifts now, a hold if it waits.
	DRAGGING, ## One finger moving: turning the camera.
	PINCHING, ## Two fingers down: zooming.
	DONE, ## The gesture is over (a pinch with a finger left): nothing until all lift.
}

var state := State.IDLE

## Where each finger down is now, by touch index.
var _touches: Dictionary[int, Vector2] = {}
var _start := Vector2.ZERO
var _held_s: float = 0.0
## When the finger landed (Time.get_ticks_msec), so a hold still counts if frames are slow: the
## engine caps each frame's delta, so summed deltas can fall behind the real time.
var _down_ms: int = 0
var _pinch_gap: float = 0.0


## A lift can be lost: a hold opens a menu under the finger, and the menu (a popup window) gets the
## lift, not the world. A finger left behind here would make every later touch a second finger, so
## a drag would zoom. Godot makes up a mouse press from a touch only when it knows of no other
## finger down, and sends it before the touch itself: when one comes, any finger still held here is
## stale and is forgotten.
func _input(event: InputEvent) -> void:
	var b := event as InputEventMouseButton
	if b != null and b.pressed and b.device == InputEvent.DEVICE_ID_EMULATION:
		reset()


func _unhandled_input(event: InputEvent) -> void:
	if handle(event):
		get_viewport().set_input_as_handled()


func _notification(what: int) -> void:
	# Lifts while the page is in the background never arrive.
	if what == NOTIFICATION_APPLICATION_FOCUS_OUT or what == NOTIFICATION_WM_WINDOW_FOCUS_OUT:
		reset()


## Forgets every finger: whatever they do next is ignored until they lift and land again.
func reset() -> void:
	_touches.clear()
	state = State.IDLE


func _process(delta: float) -> void:
	advance(delta)


## Takes a touch or drag event that no panel wanted. True if it was a touch this tracks.
func handle(event: InputEvent) -> bool:
	var touch := event as InputEventScreenTouch
	if touch != null:
		if touch.pressed:
			_down(touch.index, touch.position)
			return true
		return _up(touch.index, touch.position, touch.canceled)
	var drag := event as InputEventScreenDrag
	if drag != null and _touches.has(drag.index):
		_move(drag.index, drag.position, drag.relative)
		return true
	return false


## Time passes: a finger kept still for HOLD_S is a hold.
func advance(delta: float) -> void:
	if state != State.PENDING:
		return
	_held_s = maxf(_held_s + delta, _real_held_s())
	if _held_s >= HOLD_S:
		# The hold is done with its finger: the menu it opens gets the lift, so let go of it now.
		reset()
		held.emit(_start)


func _real_held_s() -> float:
	return (Time.get_ticks_msec() - _down_ms) / 1000.0


func _down(index: int, at: Vector2) -> void:
	_touches[index] = at
	match _touches.size():
		1:
			state = State.PENDING
			_start = at
			_held_s = 0.0
			_down_ms = Time.get_ticks_msec()
			touch_started.emit(at)
		2:
			# A second finger turns whatever the first was doing into a pinch.
			state = State.PINCHING
			_pinch_gap = _gap()


func _move(index: int, at: Vector2, relative: Vector2) -> void:
	_touches[index] = at
	match state:
		State.PENDING:
			if at.distance_to(_start) >= DRAG_START_PX:
				state = State.DRAGGING
				dragged.emit(at - _start)
		State.DRAGGING:
			dragged.emit(relative)
		State.PINCHING:
			var gap := _gap()
			if _pinch_gap > 0.0 and gap > 0.0:
				pinched.emit(_pinch_gap / gap)
			_pinch_gap = gap


func _up(index: int, at: Vector2, canceled: bool) -> bool:
	if not _touches.has(index):
		return false
	_touches.erase(index)
	if state == State.PENDING and not canceled:
		advance(0.0) # a slow frame may not have seen the hold yet
	if state == State.PENDING and not canceled:
		tapped.emit(at)
	state = State.IDLE if _touches.is_empty() else State.DONE
	return true


## How far apart the first two fingers are.
func _gap() -> float:
	var at := _touches.values()
	if at.size() < 2:
		return 0.0
	return (at[0] as Vector2).distance_to(at[1] as Vector2)
