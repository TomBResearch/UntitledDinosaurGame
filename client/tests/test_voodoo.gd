extends GutTest
## Voodoo in the client: a cast charm stone flying and glowing, the bound creature's ring, Blast's
## burst, and the chat lines for a staff. The client decides nothing: it draws the server's
## projectile, rooted and blast, and words its ranged_message.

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


func _ranged(note: Proto.RangedNote, id: String) -> Proto.RangedMessage:
	var m := Proto.RangedMessage.new()
	m.note = note
	m.item_id = id
	return m


func _rooted(entity: int, until_tick: int) -> Proto.Rooted:
	var m := Proto.Rooted.new()
	m.entity = entity
	m.until_tick = until_tick
	return m


func _blast(source: int, target: int, radius_cm: int) -> Proto.Blast:
	var m := Proto.Blast.new()
	m.source = source
	m.target = target
	m.radius = radius_cm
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


func test_rooted_and_blast_are_dispatched_typed() -> void:
	var net: NetClient = autofree(NetClient.new())
	watch_signals(net)
	assert_true(net.handle_frame(_frame([_rooted(7, 140), _blast(1, 7, 200)]), 0.0))
	var r: Proto.Rooted = get_signal_parameters(net, "rooted", 0)[0]
	assert_eq([r.entity, r.until_tick], [7, 140])
	var b: Proto.Blast = get_signal_parameters(net, "blast", 0)[0]
	assert_eq([b.source, b.target, b.radius], [1, 7, 200])


func test_a_charm_stone_glows_and_a_shot_doesnt() -> void:
	var a: Node3D = add_child_autofree(Node3D.new())
	var b: Node3D = add_child_autofree(Node3D.new())
	b.position = Vector3(6, 0, 0)
	var charm := ShotView.make(a, b, "tooth_charm_stone")
	add_child_autofree(charm)
	var mat := charm.material_override as StandardMaterial3D
	assert_true(charm.charm)
	assert_true(mat.emission_enabled, "it glows")
	assert_eq(mat.albedo_color, ShotView.CHARM_COLOURS["tooth_charm_stone"])
	charm.advance(ShotView.FLIGHT_S / 2.0)
	var straight := (ShotView.FROM_HEIGHT_M + ShotView.TO_HEIGHT_M) / 2.0
	assert_almost_eq(charm.global_position.y, straight + ShotView.CHARM_ARC_M, 0.001, "it arcs higher")
	var shot := ShotView.make(a, b, "stone_shot")
	add_child_autofree(shot)
	assert_false(shot.charm)
	assert_false((shot.material_override as StandardMaterial3D).emission_enabled)


func test_a_bound_creature_shows_a_ring_until_its_free() -> void:
	var c := CreatureView.new()
	c.setup(_raptor_enter(RAPTOR, Vector3i(0, 0, 0)), 20, CreatureCatalog.shared())
	add_child_autofree(c)
	assert_false(c.root_visible())
	c.show_root(2.0)
	assert_true(c.root_visible())
	c.advance_root(1.5)
	assert_true(c.root_visible(), "still bound")
	c.advance_root(0.6)
	assert_false(c.root_visible(), "free")


func test_a_blast_bursts_out_to_its_radius_and_fades() -> void:
	var b := BlastView.make(Vector3(1, 0, 2), 2.0)
	add_child_autofree(b)
	b.advance(BlastView.LIFE_S * 0.99)
	assert_almost_eq(b.scale.x, 2.0, 0.05, "out to the radius")
	assert_lt((b.material_override as StandardMaterial3D).albedo_color.a, 0.1, "faded")
	b.advance(BlastView.LIFE_S)
	assert_true(b.is_queued_for_deletion())


func test_voodoo_chat_lines() -> void:
	var items := ItemCatalog.shared()
	assert_eq(ChatLog.ranged_text(_ranged(Proto.RangedNote.NO_AMMO, ""), "fern_staff", items), "You have no charm stones left.")
	assert_eq(ChatLog.ranged_text(_ranged(Proto.RangedNote.AMMO_TOO_STRONG, "shell_charm_stone"), "fern_staff", items),
		"Shell charm stone is too good for your Fern staff to cast.")
	assert_eq(ChatLog.ranged_text(_ranged(Proto.RangedNote.WRONG_AMMO, "stone_shot"), "fern_staff", items),
		"Your Fern staff can't cast Stone shot.")
	assert_eq(ChatLog.ranged_text(_ranged(Proto.RangedNote.WRONG_AMMO, "bone_charm_stone"), "fern_slingshot", items),
		"Your Fern slingshot can't fire Bone charm stone.")
	assert_eq(ChatLog.ability_text(Proto.AbilityNote.BUSY), "You can't do that just now.")


func test_the_examine_text_says_what_a_staff_casts() -> void:
	var items := ItemCatalog.shared()
	assert_string_contains(items.examine_of("fern_staff"), "bone charm stones")
	assert_string_contains(items.examine_of("pine_staff"), "up to shell charm stones")
	assert_string_contains(items.examine_of("redwood_staff"), "up to tooth charm stones")
	assert_string_contains(items.examine_of("raptors_eye_staff"), "up to shell charm stones")


func test_the_game_screen_draws_casts_binds_and_blasts() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var net: FakeNet = autofree(FakeNet.new())
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	net.handle_frame(_frame([_raptor_enter(RAPTOR, Vector3i(-600, 146, 2400))]), NetClient.now_ms())
	var chat: ChatBox = g.get_node("Hud/ChatBox")
	var eq := Proto.EquipmentChanged.new()
	var slots: Array[Proto.EquipmentSlot] = []
	for pair: Array in [[Proto.EquipSlot.MAIN_HAND, "fern_staff", 1], [Proto.EquipSlot.AMMO, "bone_charm_stone", 50]]:
		var s := Proto.EquipmentSlot.new()
		s.slot = pair[0]
		s.item_id = pair[1]
		s.qty = pair[2]
		slots.append(s)
	eq.slots = slots
	net.handle_frame(_frame([eq]), NetClient.now_ms())
	assert_eq(g.combat_panel().weapon_label(), "Weapon: Fern staff (voodoo, every 2.4 s, 8 m)")

	var cast := Proto.Projectile.new()
	cast.source = GRUG
	cast.target = RAPTOR
	cast.item_id = "bone_charm_stone"
	net.handle_frame(_frame([cast, _blast(GRUG, RAPTOR, 200), _rooted(RAPTOR, 1000000)]), NetClient.now_ms())
	assert_eq(g.entities().shot_count(), 1)
	var bursts := 0
	for child in g.entities().get_children():
		if child is BlastView:
			bursts += 1
	assert_eq(bursts, 1, "a burst at the raptor")
	assert_true(g.entities().creature_view(RAPTOR).root_visible(), "the raptor shows it's bound")

	net.handle_frame(_frame([_ranged(Proto.RangedNote.NO_AMMO, "")]), NetClient.now_ms())
	assert_string_contains(chat.shown_text(), "You have no charm stones left.")
