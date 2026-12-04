extends GutTest
## Abilities in the client: the ability bar shows what the server says is on keys 1-4 and when each
## is ready, keys and clicks (or taps) only send use_ability, Dash aims at the ground, and attacks'
## shapes are drawn on the ground until they land. The client decides nothing.

const GAME := preload("res://screens/game/game.tscn")
## welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"
const GRUG := 1048577


## A NetClient that records use_ability instead of opening a socket.
class FakeNet:
	extends NetClient
	## [key, target, position] for each use_ability.
	var uses: Array[Array] = []

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK

	func send_use_ability(key: int, target: int, point: Vector3i) -> void:
		uses.append([key, target, point])


func _frame(messages: Array) -> PackedByteArray:
	var w := Proto.Writer.new()
	for m: Proto.Message in messages:
		assert_true(Proto.encode_into(w, m))
	return w.buf


func _keys(ready_tick: int, special: String, armed: bool = false) -> Proto.Abilities:
	var m := Proto.Abilities.new()
	var list: Array[Proto.AbilityKey] = []
	for i in 4:
		var k := Proto.AbilityKey.new()
		k.key = i + 1
		k.ability = ["dash", "leap", "brace", special][i]
		k.cooldown_ticks = [160, 240, 400, 300][i]
		k.ready_tick = ready_tick if i == 0 else 0
		k.armed = armed and i == 3
		list.append(k)
	m.keys = list
	return m


func _key(code: Key) -> InputEventKey:
	var e := InputEventKey.new()
	e.keycode = code
	e.pressed = true
	return e


func _game() -> Array:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var net: FakeNet = autofree(FakeNet.new())
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	return [g, net]


func test_the_catalog_has_names_and_descriptions() -> void:
	var c := AbilityCatalog.shared()
	for id: String in ["dash", "leap", "brace", "bleed", "knockback", "bind", "blast"]:
		assert_true(c.has(id), id)
		assert_ne(c.description_of(id), "", id)
	assert_eq(c.name_of("dash"), "Dash")
	assert_eq(c.name_of("brace"), "Brace")
	assert_eq(c.name_of("bleed"), "Bleed")
	assert_eq(c.name_of("knockback"), "Knockback shot")
	assert_eq(c.name_of("bind"), "Bind")
	assert_eq(c.name_of("blast"), "Blast")
	assert_eq(c.name_of("frenzy"), "frenzy", "an unknown one shows its id")


func test_the_bar_shows_the_keys_and_their_cooldowns() -> void:
	var bar := AbilityBar.new()
	add_child_autofree(bar)
	bar.bind(AbilityCatalog.shared())
	var now := [1000.0]
	bar.tick_source = func() -> float: return now[0]
	bar.tick_hz = 20
	for k in 4:
		assert_true(bar.button(k + 1).disabled, "nothing on any key until the server says")
	bar.set_keys(_keys(1080, ""))
	assert_eq(bar.key_text(1), "1\nDash")
	assert_eq(bar.key_text(2), "2\nLeap")
	assert_eq(bar.key_text(3), "3\nBrace")
	assert_eq(bar.key_text(4), "4\n-", "no special with this weapon")
	assert_true(bar.button(4).disabled)
	assert_false(bar.button(1).disabled, "cooling down, but still clickable: the server says no")
	assert_string_contains(bar.button(1).tooltip_text, AbilityCatalog.shared().description_of("dash"))
	# Dash: ready at 1080, 80 ticks (4 s) away, half of its 160.
	assert_almost_eq(bar.seconds_left(1), 4.0, 0.001)
	assert_almost_eq(bar.fraction_left(1), 0.5, 0.001)
	var shade: ColorRect = bar.button(1).get_node("Cooldown")
	var secs: Label = bar.button(1).get_node("Seconds")
	assert_true(shade.visible)
	assert_almost_eq(shade.anchor_top, 0.5, 0.001)
	assert_eq(secs.text, "4")
	assert_eq(bar.seconds_left(3), 0.0, "ready")
	assert_false((bar.button(3).get_node("Cooldown") as ColorRect).visible)
	now[0] = 1079.0
	bar.refresh()
	assert_eq(secs.text, "1", "rounded up")
	now[0] = 1080.0
	bar.refresh()
	assert_false(shade.visible, "ready")
	assert_false(secs.visible)
	# The dagger's special, armed.
	bar.set_keys(_keys(0, "bleed", true))
	assert_eq(bar.key_text(4), "4\nBleed")
	assert_false(bar.button(4).disabled)
	assert_true(bar.is_armed(4))
	assert_eq(bar.button(4).modulate, AbilityBar.ARMED_COLOR)
	# Clicking (or tapping) a key only asks.
	watch_signals(bar)
	bar.button(3).pressed.emit()
	assert_signal_emitted_with_parameters(bar, "key_pressed", [3])
	assert_eq(bar.button(1).focus_mode, Control.FOCUS_NONE, "the keys never take keyboard focus")


func test_keys_and_the_bar_only_send_use_ability() -> void:
	var gn := _game()
	var g: GameScreen = gn[0]
	var net: FakeNet = gn[1]
	net.handle_frame(_frame([_keys(0, "bleed")]), NetClient.now_ms())
	assert_eq(g.ability_bar.ability_on(4), "bleed", "the bar follows abilities")
	g._unhandled_input(_key(KEY_3))
	g._unhandled_input(_key(KEY_4))
	g._unhandled_input(_key(KEY_KP_2)) # the mouse isn't over the world: the one you're attacking
	assert_eq(net.uses, [[3, 0, Vector3i.ZERO], [4, 0, Vector3i.ZERO], [2, 0, Vector3i.ZERO]] as Array[Array])
	var held := _key(KEY_3)
	held.echo = true
	g._unhandled_input(held)
	assert_eq(net.uses.size(), 3, "holding a key down doesn't repeat it")
	g.ability_bar.button(2).pressed.emit()
	assert_eq(net.uses[3], [2, 0, Vector3i.ZERO])

	# Dash from the bar (or a touch): aim, then the next click or tap says where.
	g.ability_bar.button(1).pressed.emit()
	assert_true(g.aiming_dash)
	assert_true((g.get_node("Hud/AimLabel") as Label).visible)
	assert_eq(net.uses.size(), 4, "nothing sent yet")
	g._unhandled_input(_key(KEY_ESCAPE))
	assert_false(g.aiming_dash, "Escape stops aiming")
	g._unhandled_input(_key(KEY_1)) # the mouse isn't over the world: aim too
	assert_true(g.aiming_dash)
	g.dash_towards(Vector3(-6.004, 1.25, 18.2))
	assert_eq(net.uses[4], [1, 0, Vector3i(-600, 125, 1820)], "dash sends the point in centimetres")
	var right := InputEventMouseButton.new()
	right.button_index = MOUSE_BUTTON_RIGHT
	right.pressed = true
	right.position = Vector2(5, 5)
	g._unhandled_input(right)
	assert_false(g.aiming_dash, "a right click cancels aiming")
	assert_eq(net.uses.size(), 5)


func test_an_aimed_dash_goes_where_you_click() -> void:
	var gn := _game()
	var g: GameScreen = gn[0]
	var net: FakeNet = gn[1]
	await wait_physics_frames(3)
	var centre := g.get_viewport().get_visible_rect().size / 2.0
	var p := g.pick(centre)
	assert_not_null(p, "the ground is under the middle of the screen")
	if p == null:
		return
	g.begin_dash_aim()
	assert_eq(g.hover_text(p), "Dash here")
	var click := InputEventMouseButton.new()
	click.button_index = MOUSE_BUTTON_LEFT
	click.pressed = true
	click.position = centre
	g._unhandled_input(click)
	assert_false(g.aiming_dash)
	assert_eq(net.uses.size(), 1)
	if net.uses.size() == 1:
		var use: Array = net.uses[0]
		var key: int = use[0]
		var at: Vector3i = use[2]
		assert_eq(key, 1)
		assert_eq(at, Vector3i((p.point * 100.0).round()))


func test_ability_messages_and_rings() -> void:
	var gn := _game()
	var g: GameScreen = gn[0]
	var net: FakeNet = gn[1]
	var note := Proto.AbilityMessage.new()
	note.note = Proto.AbilityNote.COOLING_DOWN
	var used := Proto.AbilityUsed.new()
	used.entity = GRUG
	used.ability = "brace"
	used.until_tick = 1_000_000
	net.handle_frame(_frame([note, used]), NetClient.now_ms())
	var chat: ChatBox = g.get_node("Hud/ChatBox")
	assert_string_contains(chat.shown_text(), "That isn't ready yet.")
	assert_true(g.entities().view(GRUG).aura_visible(), "a ring while bracing")
	for n: Proto.AbilityNote in [Proto.AbilityNote.NONE, Proto.AbilityNote.NO_TARGET, Proto.AbilityNote.TOO_FAR,
			Proto.AbilityNote.TOO_CLOSE, Proto.AbilityNote.BLOCKED]:
		assert_ne(ChatLog.ability_text(n), "You can't do that right now.", "note %d has its own words" % n)


func test_ground_shapes_show_until_they_land() -> void:
	var shapes := GroundShapes.new()
	add_child_autofree(shapes)
	var now := [100.0]
	shapes.tick_source = func() -> float: return now[0]
	var m := Proto.GroundShape.new()
	m.id = 7
	m.kind = Proto.ShapeKind.CONE
	m.origin = Vector3i(-600, 125, 1400)
	m.facing = 9000 # +Z
	m.radius = 500
	m.angle = 90
	m.land_tick = 112
	shapes.add_shape(m)
	assert_eq(shapes.count(), 1)
	var node := shapes.shape_node(7)
	assert_almost_eq(node.position, Vector3(-6.0, 1.25 + GroundShapes.LIFT_M, 14.0), Vector3.ONE * 0.001)
	# The cone's middle points along +Z once turned to face it.
	var mid := node.global_transform * Vector3(1, 0, 0)
	assert_almost_eq(mid - node.global_position, Vector3(0, 0, 1), Vector3.ONE * 0.001)
	assert_almost_eq(shapes.progress(7), 0.0, 0.001)
	now[0] = 106.0
	shapes._process(0.0)
	assert_almost_eq(shapes.progress(7), 0.5, 0.001)
	assert_almost_eq((node.get_node("Fill") as Node3D).scale.x, 0.5, 0.001, "the fill grows as it nears")
	now[0] = 112.0
	shapes._process(0.0)
	assert_eq(shapes.count(), 0, "gone once it lands")

	# Every kind makes a flat mesh of the right size.
	for kind: Proto.ShapeKind in [Proto.ShapeKind.CIRCLE, Proto.ShapeKind.CONE, Proto.ShapeKind.LINE, Proto.ShapeKind.RING]:
		var s := Proto.GroundShape.new()
		s.kind = kind
		s.radius = 300
		s.inner = 100
		s.angle = 60
		s.length = 800
		s.width = 200
		var aabb := GroundShapes.mesh_of(s).get_aabb()
		assert_almost_eq(aabb.size.y, 0.0, 0.0001, "flat")
		var want_x := 8.0 if kind == Proto.ShapeKind.LINE else (3.0 if kind == Proto.ShapeKind.CONE else 6.0)
		assert_almost_eq(aabb.size.x, want_x, 0.05, "kind %d" % kind)
	var ring := Proto.GroundShape.new()
	ring.kind = Proto.ShapeKind.RING
	ring.radius = 500
	ring.inner = 200
	var faces := GroundShapes.mesh_of(ring).get_faces()
	var closest := INF
	for v in faces:
		closest = minf(closest, Vector2(v.x, v.z).length())
	assert_almost_eq(closest, 2.0, 0.001, "the ring's middle is left empty")
