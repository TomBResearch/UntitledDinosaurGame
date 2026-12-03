extends GutTest
## Ranged in the client: the shot flying from shooter to target, the chat lines for no shot and shot
## too good for the slingshot, the slingshot's line in the combat panel and the stack in the ammo
## slot. The client decides nothing: it draws the server's projectile and words its ranged_message.

const GAME := preload("res://screens/game/game.tscn")
## welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"
const GRUG := 1048577
const RAPTOR := 7


class FakeNet:
	extends NetClient

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK


func _frame(messages: Array) -> PackedByteArray:
	var w := Proto.Writer.new()
	for m: Proto.Message in messages:
		assert_true(Proto.encode_into(w, m))
	return w.buf


func _projectile(source: int, target: int, id: String) -> Proto.Projectile:
	var m := Proto.Projectile.new()
	m.source = source
	m.target = target
	m.item_id = id
	return m


func _ranged(note: Proto.RangedNote, id: String) -> Proto.RangedMessage:
	var m := Proto.RangedMessage.new()
	m.note = note
	m.item_id = id
	return m


func _raptor_enter(entity: int, at: Vector3i) -> Proto.EntityEnter:
	var m := Proto.EntityEnter.new()
	m.entity = entity
	m.kind = Proto.EntityKind.CREATURE
	m.type_id = "small_raptor"
	m.name = "Small raptor"
	m.position = at
	m.hp = 255
	m.combat_level = 6
	return m


func _equip(slots: Dictionary) -> Proto.EquipmentChanged:
	var m := Proto.EquipmentChanged.new()
	var list: Array[Proto.EquipmentSlot] = []
	for s: int in slots:
		var e := Proto.EquipmentSlot.new()
		e.slot = s as Proto.EquipSlot
		e.item_id = slots[s][0]
		e.qty = slots[s][1]
		list.append(e)
	m.slots = list
	return m


func test_ranged_messages_are_dispatched_typed() -> void:
	var net: NetClient = autofree(NetClient.new())
	watch_signals(net)
	assert_true(net.handle_frame(_frame([_projectile(1, 2, "stone_shot"),
		_ranged(Proto.RangedNote.AMMO_TOO_STRONG, "flint_shot")]), 0.0))
	var p: Proto.Projectile = get_signal_parameters(net, "projectile", 0)[0]
	assert_eq([p.source, p.target, p.item_id], [1, 2, "stone_shot"])
	var r: Proto.RangedMessage = get_signal_parameters(net, "ranged_message", 0)[0]
	assert_eq(r.note, Proto.RangedNote.AMMO_TOO_STRONG)
	assert_eq(r.item_id, "flint_shot")


func test_a_shot_flies_in_an_arc_and_is_gone_when_it_lands() -> void:
	var a: Node3D = add_child_autofree(Node3D.new())
	var b: Node3D = add_child_autofree(Node3D.new())
	b.position = Vector3(8, 0, 0)
	var s := ShotView.make(a, b)
	add_child_autofree(s)
	assert_almost_eq(s.global_position, Vector3(0, ShotView.FROM_HEIGHT_M, 0), Vector3.ONE * 0.001, "it leaves the shooter")
	s.advance(ShotView.FLIGHT_S / 2.0)
	var straight := (ShotView.FROM_HEIGHT_M + ShotView.TO_HEIGHT_M) / 2.0
	assert_almost_eq(s.global_position.x, 4.0, 0.001)
	assert_almost_eq(s.global_position.y, straight + ShotView.ARC_M, 0.001, "it arcs")
	b.position = Vector3(10, 0, 0)
	s.advance(ShotView.FLIGHT_S / 4.0)
	assert_gt(s.global_position.x, 6.0, "it follows the target")
	s.advance(ShotView.FLIGHT_S)
	assert_true(s.is_queued_for_deletion(), "gone once it lands")
	# A shot whose target has gone just disappears.
	var c: Node3D = Node3D.new()
	add_child(c)
	var t := ShotView.make(a, c)
	add_child_autofree(t)
	c.free()
	t.advance(0.01)
	assert_true(t.is_queued_for_deletion())


func test_ranged_chat_lines() -> void:
	var items := ItemCatalog.shared()
	assert_eq(ChatLog.ranged_text(_ranged(Proto.RangedNote.NO_AMMO, ""), "fern_slingshot", items), "You have no shot left.")
	assert_eq(ChatLog.ranged_text(_ranged(Proto.RangedNote.AMMO_TOO_STRONG, "flint_shot"), "fern_slingshot", items),
		"Flint shot is too good for your Fern slingshot to fire.")


func test_the_examine_text_says_what_a_slingshot_fires() -> void:
	var items := ItemCatalog.shared()
	for id: String in ["fern_slingshot", "hardwood_slingshot"]:
		assert_string_contains(items.examine_of(id), "stone shot")
	assert_string_contains(items.examine_of("pine_slingshot"), "up to flint shot")
	assert_string_contains(items.examine_of("redwood_slingshot"), "up to obsidian shot")


func test_the_game_screen_draws_shots_and_explains_ranged() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var net: FakeNet = autofree(FakeNet.new())
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	net.handle_frame(_frame([_raptor_enter(RAPTOR, Vector3i(-600, 146, 2400))]), NetClient.now_ms())
	var chat: ChatBox = g.get_node("Hud/ChatBox")

	# Wielding the slingshot with shot in the ammo slot: the combat panel and the equipment panel.
	net.handle_frame(_frame([_equip({Proto.EquipSlot.MAIN_HAND: ["fern_slingshot", 1],
		Proto.EquipSlot.AMMO: ["stone_shot", 50]})]), NetClient.now_ms())
	assert_eq(g.combat_panel().weapon_label(), "Weapon: Fern slingshot (ranged, every 2.4 s, 10 m)")
	var ammo := (g.get_node("Hud/Items/EquipmentPanel") as EquipmentPanel).slot_view(Proto.EquipSlot.AMMO)
	assert_eq(ammo.item_id, "stone_shot")
	assert_eq(ammo.qty, 50)

	# A shot flies from you to the raptor; one between two entities out of view draws nothing.
	net.handle_frame(_frame([_projectile(GRUG, RAPTOR, "stone_shot"), _projectile(GRUG, 999, "stone_shot")]),
		NetClient.now_ms())
	assert_eq(g.entities().shot_count(), 1)

	# Why you didn't fire.
	net.handle_frame(_frame([_ranged(Proto.RangedNote.AMMO_TOO_STRONG, "flint_shot")]), NetClient.now_ms())
	assert_string_contains(chat.shown_text(), "Flint shot is too good for your Fern slingshot to fire.")
	net.handle_frame(_frame([_ranged(Proto.RangedNote.NO_AMMO, "")]), NetClient.now_ms())
	assert_string_contains(chat.shown_text(), "You have no shot left.")
