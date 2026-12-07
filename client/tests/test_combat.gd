extends GutTest
## Combat in the client: creatures drawn from the server's entities, hit splats, HP bars, deaths and
## respawns, combat levels, the creature menu, the stance toggle and the combat lines in the chat
## box. The client decides nothing: a click on a creature only sends attack, and a stance button
## only sends set_stance.

const GAME := preload("res://screens/game/game.tscn")
## welcome (Grug, entity 1048577), entity_enter Grug, entity_enter Ugg (from test_net_dispatch.gd).
const WELCOME := "40138180400c746573745f67726579626f78e90a1444150081804000000447727567af09a402f015ff000c0044150080808001000003556767af09a402f015ff000c00"
const GRUG := 1048577
const UGG := 2097152
const RAPTOR := 7


## A NetClient that records the intents the game sends instead of opening a socket.
class FakeNet:
	extends NetClient
	var attacks: Array[int] = []
	var stances: Array[int] = []
	var retaliates: Array[bool] = []

	func connect_to_world(_url: String, _ticket: String) -> Error:
		return OK

	func send_attack(entity: int) -> void:
		attacks.append(entity)

	func send_set_stance(stance: Proto.Stance) -> void:
		stances.append(stance)

	func send_set_auto_retaliate(on: bool) -> void:
		retaliates.append(on)


func _raptor_enter(entity: int, at: Vector3i, dead: bool = false) -> Proto.EntityEnter:
	var m := Proto.EntityEnter.new()
	m.entity = entity
	m.kind = Proto.EntityKind.CREATURE
	m.type_id = "small_raptor"
	m.name = "Small raptor"
	m.position = at
	m.hp = 255
	m.combat_level = 6
	m.dead = dead
	return m


func _frame(messages: Array) -> PackedByteArray:
	var w := Proto.Writer.new()
	for m: Proto.Message in messages:
		assert_true(Proto.encode_into(w, m))
	return w.buf


func _hit(target: int, source: int, amount: int, hp: int) -> Proto.Hit:
	var m := Proto.Hit.new()
	m.target = target
	m.source = source
	m.amount = amount
	m.hp = hp
	return m


func _died(entity: int) -> Proto.Died:
	var m := Proto.Died.new()
	m.entity = entity
	return m


func _splats(n: Node) -> Array[HitSplat]:
	var out: Array[HitSplat] = []
	for c in n.get_children():
		if c is HitSplat:
			out.append(c)
	return out


func test_the_catalog_has_names_levels_and_looks_but_no_stats() -> void:
	var c := CreatureCatalog.shared()
	assert_true(c.has("small_raptor"))
	assert_eq(c.name_of("small_raptor"), "Small raptor")
	assert_eq(c.level_of("small_raptor"), 6)
	assert_ne(c.examine_of("small_raptor"), "")
	assert_eq(c.shape_of("small_raptor"), "small_raptor")
	assert_eq(c.label_of("small_raptor"), "Small raptor (level 6)")
	assert_eq(c.menu_labels("small_raptor"),
		PackedStringArray(["Attack Small raptor (level 6)", "Examine Small raptor", "Cancel"]))
	var text := FileAccess.get_file_as_string(CreatureCatalog.PATH)
	for secret: String in ["max_hit", "hitpoints", "leash", "accuracy"]:
		assert_false(text.contains(secret), "the client data gives away %s" % secret)


func test_a_creature_view_has_a_label_a_bar_and_a_click_shape() -> void:
	var v := CreatureView.new()
	v.setup(_raptor_enter(RAPTOR, Vector3i(-1800, 230, 4000)), 20, CreatureCatalog.shared())
	add_child_autofree(v)
	v.update_view(0.0, 0.0)
	assert_eq(v.position, Vector3(-18.0, 2.3, 40.0))
	assert_eq(v.label_text(), "Small raptor (level 6)")
	var click: StaticBody3D = v.get_node("Click")
	assert_eq(click.collision_layer, 2, "creatures are clicked on the node layer")
	assert_eq(ResourceNodeView.entity_of(click), RAPTOR)
	assert_true(CreatureView.is_creature(click))
	assert_false(v.bar.visible, "no bar at full HP")
	v.set_dead(true)
	v.update_view(0.0, 300.0)
	assert_eq(v.model().animation(), CreatureModel.DIE, "dead: it falls")
	assert_almost_eq(v.model().animation_position(), 0.3, 0.01)
	assert_false(v.bar.visible)
	# A body that comes into view is already lying down: the end of its fall.
	var body := CreatureView.new()
	body.setup(_raptor_enter(RAPTOR + 1, Vector3i.ZERO, true), 20, CreatureCatalog.shared())
	add_child_autofree(body)
	body.update_view(0.0, 0.0)
	assert_eq(body.model().animation(), CreatureModel.DIE)
	assert_almost_eq(body.model().animation_position(), body.model().animation_length(CreatureModel.DIE), 0.01)


func test_a_protoceratops_is_drawn_as_its_own_shape() -> void:
	var c := CreatureCatalog.shared()
	assert_eq(c.shape_of("protoceratops"), "protoceratops")
	assert_eq(c.label_of("protoceratops"), "Protoceratops (level 8)")
	var m := _raptor_enter(RAPTOR, Vector3i.ZERO)
	m.type_id = "protoceratops"
	m.combat_level = 8
	var v := CreatureView.new()
	v.setup(m, 20, c)
	add_child_autofree(v)
	assert_eq(v.model().shape, "protoceratops")
	assert_true(v.model().skeleton().find_bone("front_toe_l") >= 0, "it stands on four feet")
	assert_eq(v.label_text(), "Protoceratops (level 8)")
	# Lower than a raptor, so its name sits lower.
	var raptor := CreatureView.new()
	raptor.setup(_raptor_enter(RAPTOR + 1, Vector3i.ZERO), 20, c)
	add_child_autofree(raptor)
	assert_eq(raptor.model().shape, "small_raptor")
	assert_eq(raptor.model().skeleton().find_bone("front_toe_l"), -1)
	assert_lt((v.get_node("Name") as Node3D).position.y, (raptor.get_node("Name") as Node3D).position.y)


func test_hp_bars_and_hit_splats() -> void:
	var bar := HpBar.new()
	add_child_autofree(bar)
	assert_false(bar.visible)
	bar.set_hp(255)
	assert_true(bar.visible, "a hit shows the bar even at full HP")
	bar.advance(HpBar.SHOW_AFTER_HIT_S)
	assert_false(bar.visible, "and it goes again")
	bar.set_hp(128)
	assert_almost_eq(bar.full_width(), HpBar.WIDTH_M * 128.0 / 255.0, 0.001)
	bar.advance(60.0)
	assert_true(bar.visible, "hurt: the bar stays")
	bar.set_dead(true)
	assert_false(bar.visible, "never while dead")

	var hit := HitSplat.make(7, 1.0)
	add_child_autofree(hit)
	assert_eq(hit.text, "7")
	assert_eq(hit.modulate, HitSplat.DAMAGE_COLOR)
	var miss := HitSplat.make(0, 1.0)
	add_child_autofree(miss)
	assert_eq(miss.modulate, HitSplat.MISS_COLOR, "a miss is blue")
	hit.advance(HitSplat.LIFE_S / 2.0)
	assert_gt(hit.position.y, 1.0, "it rises")
	hit.advance(HitSplat.LIFE_S)
	miss.advance(HitSplat.LIFE_S)
	assert_true(hit.is_queued_for_deletion(), "and goes")


func test_players_show_their_combat_level() -> void:
	var net: NetClient = autofree(NetClient.new())
	var manager: EntityManager = autofree(EntityManager.new())
	add_child(manager)
	manager.attach(net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	var ugg := manager.view(UGG)
	assert_eq(ugg.label_text(), "Ugg (level 12)")
	var level := Proto.CombatLevel.new()
	level.entity = UGG
	level.level = 13
	net.handle_frame(_frame([level]), NetClient.now_ms())
	assert_eq(ugg.label_text(), "Ugg (level 13)")
	assert_eq((ugg.get_node("Name") as Label3D).text, "Ugg (level 13)")


func test_the_entity_manager_follows_a_fight() -> void:
	var net: NetClient = autofree(NetClient.new())
	var manager: EntityManager = autofree(EntityManager.new())
	add_child(manager)
	manager.attach(net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	net.handle_frame(_frame([_raptor_enter(RAPTOR, Vector3i(-600, 146, 1600))]), NetClient.now_ms())
	assert_eq(manager.creature_count(), 1)
	assert_eq(manager.count(), 2, "creatures aren't players")
	var raptor := manager.creature_view(RAPTOR)
	var grug := manager.view(GRUG)

	var target := Proto.CombatTarget.new()
	target.entity = GRUG
	target.target = RAPTOR
	net.handle_frame(_frame([target, _hit(RAPTOR, GRUG, 5, 213), _hit(GRUG, RAPTOR, 0, 255)]), NetClient.now_ms())
	assert_eq(grug.target, RAPTOR)
	assert_eq(_splats(raptor).size(), 1, "a splat over the raptor")
	assert_eq(_splats(raptor)[0].text, "5")
	assert_true(raptor.bar.visible)
	assert_almost_eq(raptor.bar.fraction, 213.0 / 255.0, 0.001)
	assert_eq(_splats(grug)[0].text, "0", "the raptor missed")

	var healed := Proto.HPChanged.new()
	healed.entity = RAPTOR
	healed.hp = 255
	net.handle_frame(_frame([healed]), NetClient.now_ms())
	assert_eq(raptor.bar.fraction, 1.0)

	net.handle_frame(_frame([_died(RAPTOR)]), NetClient.now_ms())
	assert_true(raptor.dead)
	var leave := Proto.EntityLeave.new()
	leave.entity = RAPTOR
	net.handle_frame(_frame([leave]), NetClient.now_ms())
	assert_eq(manager.creature_count(), 0, "the body goes with entity_leave")

	# A player dies and comes back at the respawn point.
	net.handle_frame(_frame([_died(UGG)]), NetClient.now_ms())
	var ugg := manager.view(UGG)
	assert_true(ugg.dead)
	var back := Proto.Respawned.new()
	back.entity = UGG
	back.tick = 0
	back.position = Vector3i(-200, 119, 2400)
	net.handle_frame(_frame([back]), NetClient.now_ms())
	assert_false(ugg.dead)
	ugg.update_view(net.server_tick_now(), 0.0)
	assert_almost_eq(ugg.position, Vector3(-2.0, 1.19, 24.0), Vector3.ONE * 0.001, "at the respawn point, no blend")
	assert_eq(ugg.bar.fraction, 1.0)


func test_combat_messages_are_dispatched_typed() -> void:
	var net: NetClient = autofree(NetClient.new())
	watch_signals(net)
	var own := Proto.OwnHP.new()
	own.hp = 87
	own.max_hp = 100
	var stance := Proto.StanceChanged.new()
	stance.stance = Proto.Stance.DEFEND
	var note := Proto.CombatMessage.new()
	note.note = Proto.CombatNote.CANT_REACH
	var kit := Proto.KitAdded.new()
	kit.items = ["bone_club"] as Array[String]
	assert_true(net.handle_frame(_frame([_hit(1, 2, 3, 4), own, stance, note, kit, _died(1)]), 0.0))
	assert_eq((get_signal_parameters(net, "hit", 0)[0] as Proto.Hit).amount, 3)
	assert_eq((get_signal_parameters(net, "own_hp", 0)[0] as Proto.OwnHP).hp, 87)
	assert_eq((get_signal_parameters(net, "stance_changed", 0)[0] as Proto.StanceChanged).stance, Proto.Stance.DEFEND)
	assert_eq((get_signal_parameters(net, "combat_message", 0)[0] as Proto.CombatMessage).note, Proto.CombatNote.CANT_REACH)
	assert_eq((get_signal_parameters(net, "kit_added", 0)[0] as Proto.KitAdded).items, ["bone_club"] as Array[String])
	assert_signal_emit_count(net, "died", 1)


func test_the_game_screen_attacks_and_shows_combat() -> void:
	var g: GameScreen = GAME.instantiate()
	add_child_autofree(g)
	var net: FakeNet = autofree(FakeNet.new())
	var opts := LaunchOptions.new()
	opts.name = "Grug"
	g.start(opts, net)
	net.handle_frame(WELCOME.hex_decode(), NetClient.now_ms())
	net.handle_frame(_frame([_raptor_enter(RAPTOR, Vector3i(-600, 146, 1600))]), NetClient.now_ms())
	var chat: ChatBox = g.get_node("Hud/ChatBox")

	# A left click (or Attack) only sends attack; examine doesn't ask the server.
	g.choose_creature_option(RAPTOR, GameScreen.CREATURE_ATTACK)
	assert_eq(net.attacks, [RAPTOR] as Array[int])
	g.choose_creature_option(RAPTOR, GameScreen.CREATURE_EXAMINE)
	assert_string_contains(chat.shown_text(), CreatureCatalog.shared().examine_of("small_raptor"))
	assert_eq(net.attacks.size(), 1)
	g.choose_creature_option(999, GameScreen.CREATURE_ATTACK)
	assert_eq(net.attacks.size(), 1, "a creature that isn't in view")
	var p := GameScreen.Picked.new()
	p.creature = RAPTOR
	g.open_world_menu([p] as Array[GameScreen.Picked], Vector2(100, 100))
	var menu: WorldMenu = g.get_node("Hud/WorldMenu")
	assert_eq(menu.labels(), PackedStringArray(["Attack Small raptor (level 6)", "Walk here", "Examine Small raptor", "Cancel"]))
	menu.id_pressed.emit(0)
	assert_eq(net.attacks, [RAPTOR, RAPTOR] as Array[int], "picking Attack from the menu")
	menu.hide()

	# Your HP, combat level and stance come from the server.
	var own := Proto.OwnHP.new()
	own.hp = 87
	own.max_hp = 100
	var stance := Proto.StanceChanged.new()
	stance.stance = Proto.Stance.ATTACK
	net.handle_frame(_frame([own, stance]), NetClient.now_ms())
	assert_eq(g.hp_text(), "HP 87 / 100")
	var panel := g.combat_panel()
	assert_eq(panel.hp_text(), "Hitpoints: 87 / 100")
	assert_eq(panel.level_text(), "Combat level: 12", "from your own entity_enter")
	assert_string_contains(g.skills_panel().total_text(), "Combat level: 12")
	assert_true(panel.attack_button().button_pressed)
	panel.defend_button().pressed.emit()
	assert_eq(net.stances, [Proto.Stance.DEFEND] as Array[int], "the Defend button only asks")
	assert_true(panel.attack_button().button_pressed, "until the server says so")
	stance.stance = Proto.Stance.DEFEND
	net.handle_frame(_frame([stance]), NetClient.now_ms())
	assert_true(panel.defend_button().button_pressed)
	assert_false(panel.attack_button().button_pressed)

	# Auto-retaliate: on by default; the toggle only asks, and shows what the server says.
	assert_true(panel.retaliate_button().button_pressed)
	panel.retaliate_button().toggled.emit(false)
	assert_eq(net.retaliates, [false] as Array[bool], "the toggle only asks")
	assert_true(panel.retaliate_button().button_pressed, "until the server says so")
	var ar := Proto.AutoRetaliateChanged.new()
	ar.on = false
	net.handle_frame(_frame([ar]), NetClient.now_ms())
	assert_false(panel.retaliate_button().button_pressed)

	# The weapon line follows your main hand.
	assert_eq(panel.weapon_label(), "Weapon: none (unarmed)")
	var equip := Proto.EquipmentChanged.new()
	var slot := Proto.EquipmentSlot.new()
	slot.slot = Proto.EquipSlot.MAIN_HAND
	slot.item_id = "bone_club"
	slot.qty = 1
	equip.slots = [slot] as Array[Proto.EquipmentSlot]
	net.handle_frame(_frame([equip]), NetClient.now_ms())
	assert_eq(panel.weapon_label(), "Weapon: Bone club (crush, every 2.4 s)")

	# Dying, coming back, and the messages.
	net.handle_frame(_frame([_died(GRUG)]), NetClient.now_ms())
	assert_string_contains(chat.shown_text(), ChatLog.DIED_TEXT)
	var back := Proto.Respawned.new()
	back.entity = GRUG
	back.position = Vector3i(-200, 119, 2400)
	net.handle_frame(_frame([back]), NetClient.now_ms())
	assert_string_contains(chat.shown_text(), ChatLog.RESPAWNED_TEXT)
	var note := Proto.CombatMessage.new()
	note.note = Proto.CombatNote.CANT_REACH
	var kit := Proto.KitAdded.new()
	kit.items = ["bone_club"] as Array[String]
	var rare := Proto.RareDrop.new()
	rare.item_id = "razor_sharp_tooth"
	rare.qty = 1
	net.handle_frame(_frame([note, kit, rare]), NetClient.now_ms())
	assert_string_contains(chat.shown_text(), "You can't reach that.")
	assert_string_contains(chat.shown_text(), "You've been given some new starting gear: Bone club.")
	assert_string_contains(chat.shown_text(), "Rare drop: Razor-sharp tooth!")
