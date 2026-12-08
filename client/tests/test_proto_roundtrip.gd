extends GutTest
## Round trips for the generated codec (res://net/proto/messages.gd). The samples here match
## samples() in server/internal/proto/proto_test.go, and both encoders must produce the bytes in
## protocol/testdata/golden.txt, so the Go and GDScript codecs provably agree.

const GOLDEN_PATH := "../protocol/testdata/golden.txt"


class Sample:
	var name: String
	var messages: Array[Proto.Message]

	func _init(n: String, m: Array[Proto.Message]) -> void:
		name = n
		messages = m


var golden: Dictionary[String, PackedByteArray] = {}


func before_all() -> void:
	var path := ProjectSettings.globalize_path("res://").path_join(GOLDEN_PATH)
	var text := FileAccess.get_file_as_string(path)
	assert(text != "", "can't read %s" % path)
	for line in text.split("\n"):
		if line == "" or line.begins_with("#"):
			continue
		var parts := line.split(" ")
		golden[parts[0]] = parts[1].hex_decode()


func test_every_sample_encodes_to_the_golden_bytes() -> void:
	var list := samples()
	assert_eq(list.size(), golden.size(), "samples and golden.txt list the same cases")
	for s in list:
		assert_true(golden.has(s.name), "golden.txt has %s" % s.name)
		var want: PackedByteArray = golden.get(s.name, PackedByteArray())
		assert_eq(_encode_all(s.messages).hex_encode(), want.hex_encode(), s.name)


func test_golden_frames_decode_and_re_encode_unchanged() -> void:
	for s in samples():
		var frame: PackedByteArray = golden[s.name]
		var got := Proto.decode(frame, s.messages[0].direction())
		assert_eq(got.error, "", s.name)
		assert_eq(got.messages.size(), s.messages.size(), s.name)
		assert_eq(_encode_all(got.messages).hex_encode(), frame.hex_encode(), s.name)


func test_decoded_fields() -> void:
	var enter := _decode_one("entity_enter_moving", Proto.Dir.FROM_SERVER) as Proto.EntityEnter
	assert_not_null(enter)
	if enter != null:
		assert_eq(enter.entity, 1)
		assert_eq(enter.kind, Proto.EntityKind.PLAYER)
		assert_eq(enter.name, "Ugg")
		assert_eq(enter.hp, 128)
		assert_true(enter.in_combat)
		assert_not_null(enter.path)
		if enter.path != null:
			assert_eq(enter.path.speed, 350)
			assert_eq(enter.path.waypoints, [Vector3i(0, 0, 0), Vector3i(100, 0, 100)] as Array[Vector3i])
		assert_not_null(enter.look)
		if enter.look != null:
			assert_eq(enter.look.body_type, "broad")
			assert_eq(enter.look.hair_style, "topknot")
			assert_eq(enter.look.beard, "none")

	var still := _decode_one("entity_enter_still", Proto.Dir.FROM_SERVER) as Proto.EntityEnter
	assert_not_null(still)
	if still != null:
		assert_null(still.path)
		assert_null(still.look, "no look for a creature")
		assert_false(still.in_combat)
		assert_eq(still.kind, Proto.EntityKind.CREATURE)

	var move := _decode_one("move_to_extremes", Proto.Dir.FROM_CLIENT) as Proto.MoveTo
	assert_not_null(move)
	if move != null:
		assert_eq(move.position, Vector3i(-2147483648, 2147483647, 0))

	var ping := _decode_one("ping_max", Proto.Dir.FROM_CLIENT) as Proto.Ping
	assert_not_null(ping)
	if ping != null:
		assert_eq(ping.client_time, 0x7fffffffffffffff)

	var say := _decode_one("chat_say", Proto.Dir.FROM_CLIENT) as Proto.ChatSay
	assert_not_null(say)
	if say != null:
		assert_eq(say.text, "Hello, world! Ugg 🦖")

	var frame := Proto.decode(golden["server_frame"], Proto.Dir.FROM_SERVER)
	assert_eq(frame.messages.size(), 3)
	if frame.messages.size() == 3:
		assert_true(frame.messages[0] is Proto.PathStopped)
		assert_true(frame.messages[1] is Proto.EntityLeave)
		assert_true(frame.messages[2] is Proto.Chat)


func test_rejects_malformed_frames() -> void:
	var long_ticket := PackedByteArray([1, 0x81, 0x08])
	long_ticket.resize(3 + 1025)
	long_ticket.append_array(PackedByteArray([0, 0]))
	var cases: Dictionary[String, PackedByteArray] = {
		"unknown id": PackedByteArray([0xee, 0]),
		"server message from a client": golden["welcome"],
		"id only": PackedByteArray([Proto.MSG_PING]),
		"length past the end": PackedByteArray([Proto.MSG_PING, 1]),
		"declared length over the limit": _frame(Proto.MSG_CHAT_SAY, _zeros(483)),
		"huge declared length": PackedByteArray([Proto.MSG_PING, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f]),
		"string over its limit": _frame(Proto.MSG_HELLO, long_ticket),
		"trailing bytes": _frame(Proto.MSG_MOVE_TO, PackedByteArray([0, 0, 0, 0])),
		"non-minimal varint": _frame(Proto.MSG_PING, PackedByteArray([0x80, 0x00])),
		"varint too long": _frame(Proto.MSG_HELLO, PackedByteArray([0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01])),
		"u32 overflow": _frame(Proto.MSG_HELLO, PackedByteArray([0x80, 0x80, 0x80, 0x80, 0x10, 0, 0, 0])),
	}
	for name in cases:
		var got := Proto.decode(cases[name], Proto.Dir.FROM_CLIENT)
		assert_ne(got.error, "", name)
		assert_eq(got.messages.size(), 0, name)

	var server_cases: Dictionary[String, PackedByteArray] = {
		"client message from the server": golden["move_to"],
		"unused flag bit": _frame(Proto.MSG_ENTITY_ENTER, PackedByteArray([0x08, 1, 0, 0, 0, 0, 0, 0, 0])),
		"enum out of range": _frame(Proto.MSG_ENTITY_ENTER, PackedByteArray([0, 1, 5, 0, 0, 0, 0, 0, 0])),
		"list over its limit": _frame(Proto.MSG_PATH_STARTED, PackedByteArray([1, 0, 0, 65]) + _zeros(65 * 3)),
		"list longer than the bytes left": _frame(Proto.MSG_PATH_STARTED, PackedByteArray([1, 0, 0, 10, 0, 0, 0])),
		"good message then garbage": golden["entity_leave"] + PackedByteArray([0xee]),
	}
	for name in server_cases:
		var got := Proto.decode(server_cases[name], Proto.Dir.FROM_SERVER)
		assert_ne(got.error, "", name)
		assert_eq(got.messages.size(), 0, name)


func test_every_truncation_is_rejected() -> void:
	for s in samples():
		if s.messages.size() != 1:
			continue  # a multi-message frame cut at a message boundary is valid
		var frame: PackedByteArray = golden[s.name]
		for n in range(1, frame.size()):
			var got := Proto.decode(frame.slice(0, n), s.messages[0].direction())
			assert_ne(got.error, "", "%s cut to %d bytes" % [s.name, n])


func test_encode_rejects_out_of_range() -> void:
	var say := Proto.ChatSay.new()
	say.text = "a".repeat(481)
	var big_u8 := Proto.Welcome.new()
	big_u8.tick_hz = 256
	var big_u32 := Proto.EntityLeave.new()
	big_u32.entity = 0x100000000
	var negative := Proto.Ping.new()
	negative.client_time = -1
	var far := Proto.MoveTo.new()
	far.position = Vector3i(-2147483648, 0, 0)  # in range: fine
	var long_path := Proto.PathStarted.new()
	long_path.path.waypoints.resize(65)
	var no_path := Proto.PathStarted.new()
	no_path.path = null
	for m: Proto.Message in [say, big_u8, big_u32, negative, long_path, no_path]:
		assert_eq(Proto.encode(m).size(), 0, "%s should fail to encode" % m.message_name())
	assert_gt(Proto.encode(far).size(), 0)

	var w := Proto.Writer.new()
	assert_false(Proto.encode_into(w, say))
	assert_ne(w.error, "")
	assert_eq(w.buf.size(), 0, "a failed encode leaves the buffer unchanged")


func test_protocol_hash_is_set() -> void:
	assert_gt(Proto.PROTOCOL_HASH, 0)


# Keep in step with samples() in server/internal/proto/proto_test.go.
func samples() -> Array[Sample]:
	var hello := Proto.Hello.new()
	hello.protocol_hash = 0x12345678
	hello.ticket = "dev-ticket"
	hello.content_hash = "0123456789abcdef".repeat(4)
	hello.client_version = "0.1.0"

	var ping := Proto.Ping.new()
	ping.client_time = 1_700_000_000_123
	var ping_max := Proto.Ping.new()
	ping_max.client_time = 0x7fffffffffffffff

	var move := Proto.MoveTo.new()
	move.position = Vector3i(-1234, 56, 7890123)
	var move_ext := Proto.MoveTo.new()
	move_ext.position = Vector3i(-2147483648, 2147483647, 0)

	var say := Proto.ChatSay.new()
	say.text = "Hello, world! Ugg 🦖"

	var welcome := Proto.Welcome.new()
	welcome.entity = 42
	welcome.region = "fern_valley"
	welcome.server_tick = 123456
	welcome.tick_hz = 20

	var pong := Proto.Pong.new()
	pong.client_time = 99
	pong.server_tick = 4_000_000_000
	pong.tick_phase = 255

	var started := Proto.PathStarted.new()
	started.entity = 7
	started.path.start_tick = 1000
	started.path.speed = 400
	started.path.waypoints = [Vector3i(0, 0, 0), Vector3i(150, -20, 300), Vector3i(-5000, 100, 25000)]

	var stopped := Proto.PathStopped.new()
	stopped.entity = 7
	stopped.tick = 1234
	stopped.position = Vector3i(10, 20, 30)

	var still := Proto.EntityEnter.new()
	still.entity = 300
	still.kind = Proto.EntityKind.CREATURE
	still.type_id = "raptor"
	still.name = "Raptor"
	still.position = Vector3i(100, 0, -100)
	still.hp = 255

	var moving := Proto.EntityEnter.new()
	moving.entity = 1
	moving.kind = Proto.EntityKind.PLAYER
	moving.name = "Ugg"
	moving.path = Proto.Path.new()
	moving.path.start_tick = 5
	moving.path.speed = 350
	moving.path.waypoints = [Vector3i(0, 0, 0), Vector3i(100, 0, 100)]
	moving.hp = 128
	moving.in_combat = true
	moving.look = Proto.Look.new()
	moving.look.body_type = "broad"
	moving.look.skin_tone = "tone_4"
	moving.look.hair_style = "topknot"
	moving.look.hair_colour = "auburn"
	moving.look.beard = "none"
	moving.worn = ["pelt_loincloth", "bone_club"]

	var leave := Proto.EntityLeave.new()
	leave.entity = 300

	var chat := Proto.Chat.new()
	chat.entity = 1
	chat.name = "Ugg"
	chat.role = Proto.Role.MODERATOR
	chat.text = "Rawr"

	var chat_long := Proto.Chat.new()
	chat_long.entity = 2
	chat_long.name = "Grok"
	chat_long.role = Proto.Role.NORMAL
	chat_long.text = "a".repeat(300)

	var kick := Proto.Kick.new()
	kick.reason = Proto.KickReason.REFRESH
	var kick_misbehaving := Proto.Kick.new()
	kick_misbehaving.reason = Proto.KickReason.MISBEHAVING
	var system := Proto.SystemMessage.new()
	system.key = Proto.SystemKey.CHAT_MUTED
	var system_idle := Proto.SystemMessage.new()
	system_idle.key = Proto.SystemKey.IDLE_WARNING
	system_idle.seconds = 60
	var kick_idle := Proto.Kick.new()
	kick_idle.reason = Proto.KickReason.IDLE
	var skills := Proto.Skills.new()
	skills.xp = [0, 75, 6387165, 200000000]
	var skills_empty := Proto.Skills.new()
	var gained := Proto.XPGained.new()
	gained.skill = 6
	gained.amount = 25
	gained.xp = 1830
	var level_up := Proto.LevelUp.new()
	level_up.skill = 6
	level_up.level = 10

	var action := Proto.ItemAction.new()
	action.container = Proto.ItemContainer.EQUIPMENT
	action.slot = Proto.EquipSlot.LEGS
	action.item_id = "pelt_loincloth"
	action.option = Proto.ItemOption.REMOVE
	var item_move := Proto.ItemMove.new()
	item_move.from = 0
	item_move.to = 29
	var inv := Proto.InventoryChanged.new()
	var inv_a := Proto.InventorySlot.new()
	inv_a.slot = 0
	inv_a.item_id = "shells"
	inv_a.qty = 2147483647
	var inv_b := Proto.InventorySlot.new()
	inv_b.slot = 29
	inv.slots = [inv_a, inv_b]
	var equip := Proto.EquipmentChanged.new()
	var eq_a := Proto.EquipmentSlot.new()
	eq_a.slot = Proto.EquipSlot.LEGS
	eq_a.item_id = "pelt_loincloth"
	eq_a.qty = 1
	var eq_b := Proto.EquipmentSlot.new()
	eq_b.slot = Proto.EquipSlot.AMMO
	equip.slots = [eq_a, eq_b]
	var refused := Proto.ItemRefused.new()
	refused.reason = Proto.ItemRefusal.LEVEL_TOO_LOW
	refused.skill = "strength"
	refused.level = 100
	var worn := Proto.WornChanged.new()
	worn.entity = 9
	worn.worn = ["pelt_loincloth"]

	var b_open := Proto.BankOpen.new()
	b_open.bank = 3
	var b_withdraw := Proto.BankWithdraw.new()
	b_withdraw.slot = 399
	b_withdraw.item_id = "shells"
	b_withdraw.qty = 2147483647
	var b_deposit := Proto.BankDeposit.new()
	b_deposit.slot = 29
	b_deposit.item_id = "flint"
	b_deposit.qty = 5
	var b_all := Proto.BankDepositAll.new()
	b_all.container = Proto.ItemContainer.EQUIPMENT
	var g_take := Proto.GroundTake.new()
	g_take.entity = 1048577
	var b_opened := Proto.BankOpened.new()
	var bs_a := Proto.BankSlot.new()
	bs_a.slot = 0
	bs_a.item_id = "shells"
	bs_a.qty = 250
	var bs_b := Proto.BankSlot.new()
	bs_b.slot = 1
	bs_b.item_id = "flint"
	bs_b.qty = 1
	b_opened.slots = [bs_a, bs_b]
	var b_changed := Proto.BankChanged.new()
	var bs_c := Proto.BankSlot.new()
	bs_c.slot = 1
	b_changed.slots = [bs_c]
	var g_item := Proto.GroundItem.new()
	g_item.entity = 5
	g_item.item_id = "shells"
	g_item.qty = 100
	g_item.position = Vector3i(-600, 125, 1400)
	var gone := Proto.ItemRefused.new()
	gone.reason = Proto.ItemRefusal.GONE

	var gather := Proto.Gather.new()
	gather.entity = 1048577
	var node_state := Proto.NodeState.new()
	node_state.entity = 12
	node_state.depleted = true
	var g_started := Proto.GatherStarted.new()
	g_started.entity = 3
	g_started.node = 12
	var g_stopped := Proto.GatherStopped.new()
	g_stopped.entity = 3
	var g_message := Proto.GatherMessage.new()
	g_message.note = Proto.GatherNote.TOOL_LEVEL
	g_message.node_id = "fern_tree"
	g_message.skill = "lumberjacking"
	g_message.level = 30
	g_message.item_id = "obsidian_axe"

	var rare := Proto.RareDrop.new()
	rare.item_id = "razor_sharp_tooth"
	rare.qty = 1
	var s_use := Proto.StationUse.new()
	s_use.station = Proto.StationKind.CAMP_FIRE
	s_use.index = 1
	s_use.slot = 29
	s_use.item_id = "raw_lungfish"
	var make := Proto.Make.new()
	make.recipe = "lungfish"
	make.count = 2147483647
	var eat := Proto.ItemAction.new()
	eat.container = Proto.ItemContainer.INVENTORY
	eat.slot = 3
	eat.item_id = "lungfish"
	eat.option = Proto.ItemOption.EAT
	var m_menu := Proto.MakeMenu.new()
	m_menu.station = Proto.StationKind.CAMP_FIRE
	m_menu.index = 255
	m_menu.recipes = ["lungfish", "coelacanth"]
	var m_started := Proto.MakeStarted.new()
	m_started.entity = 3
	m_started.station = Proto.StationKind.CAMP_FIRE
	m_started.index = 0
	m_started.recipe = "lungfish"
	var m_stopped := Proto.MakeStopped.new()
	m_stopped.entity = 3
	var m_message := Proto.MakeMessage.new()
	m_message.note = Proto.MakeNote.LEVEL_TOO_LOW
	m_message.recipe = "coelacanth"
	m_message.skill = "cooking"
	m_message.level = 20
	var ate := Proto.Ate.new()
	ate.item_id = "coelacanth"
	ate.healed = 6

	var dash := Proto.UseAbility.new()
	dash.key = 1
	dash.position = Vector3i(-600, 125, 1400)
	var leap := Proto.UseAbility.new()
	leap.key = 2
	leap.target = 1048577
	var keys := Proto.Abilities.new()
	var k1 := Proto.AbilityKey.new()
	k1.key = 1
	k1.ability = "dash"
	k1.ready_tick = 4_000_000_000
	k1.cooldown_ticks = 160
	var k4 := Proto.AbilityKey.new()
	k4.key = 4
	k4.ability = "bleed"
	k4.cooldown_ticks = 300
	k4.armed = true
	var k2 := Proto.AbilityKey.new()
	k2.key = 2
	keys.keys = [k1, k4, k2]
	var used := Proto.AbilityUsed.new()
	used.entity = 7
	used.ability = "brace"
	used.until_tick = 1239
	var a_msg := Proto.AbilityMessage.new()
	a_msg.note = Proto.AbilityNote.BLOCKED
	var g_shape := Proto.GroundShape.new()
	g_shape.id = 1
	g_shape.kind = Proto.ShapeKind.RING
	g_shape.origin = Vector3i(-950, 125, 1400)
	g_shape.facing = 35999
	g_shape.radius = 500
	g_shape.inner = 200
	g_shape.angle = 360
	g_shape.length = 65535
	g_shape.width = 200
	g_shape.land_tick = 1252
	g_shape.source = 9
	g_shape.attack = "tail_sweep"
	var shot := Proto.Projectile.new()
	shot.source = 3
	shot.target = 70000
	shot.item_id = "stone_shot"
	var r_message := Proto.RangedMessage.new()
	r_message.note = Proto.RangedNote.AMMO_TOO_STRONG
	r_message.item_id = "obsidian_shot"
	var call := Proto.CreatureCall.new()
	call.entity = 70001
	var use_on := Proto.ItemUseOn.new()
	use_on.slot = 29
	use_on.item_id = "bones"
	use_on.target = 1048577
	var use_here := Proto.ItemUseOn.new()
	use_here.item_id = "shells"
	var quests := Proto.Quests.new()
	var q1 := Proto.QuestState.new()
	q1.quest_id = "grugs_cave_problem"
	q1.stage = 2
	q1.progress = 3
	var q2 := Proto.QuestState.new()
	q2.quest_id = "test_den"
	q2.stage = 255
	quests.quests = [q1, q2]
	quests.quest_points = 65535
	var q_changed := Proto.QuestChanged.new()
	q_changed.quest = Proto.QuestState.new()
	q_changed.quest.quest_id = "test_den"
	q_changed.quest.stage = 1
	q_changed.quest.progress = 1000
	var q_complete := Proto.QuestComplete.new()
	q_complete.quest_id = "test_den"
	q_complete.quest_points = 3
	q_complete.bank = true
	var q_message := Proto.QuestMessage.new()
	q_message.note = Proto.QuestNote.NOTHING_HAPPENS
	var q_why := Proto.QuestMessage.new()
	q_why.note = Proto.QuestNote.NEEDS_LEVEL
	q_why.quest_id = "test_errand"
	q_why.skill = "lumberjacking"
	q_why.level = 5
	q_why.need = "test_den"

	var s_open := Proto.StaffOpen.new()
	s_open.entity = 1048577
	var s_mute := Proto.StaffMute.new()
	s_mute.entity = 7
	s_mute.length = Proto.MuteLength.WEEK
	var s_unmute := Proto.StaffMute.new()
	s_unmute.entity = 7
	var s_kick := Proto.StaffKick.new()
	s_kick.entity = 7
	var s_teleport := Proto.StaffTeleport.new()
	s_teleport.entity = 70000
	var s_view := Proto.StaffViewItems.new()
	s_view.entity = 8
	var own_role := Proto.OwnRole.new()
	own_role.role = Proto.Role.MODERATOR
	var s_panel := Proto.StaffPanel.new()
	s_panel.entity = 7
	s_panel.name = "Grok"
	s_panel.role = Proto.Role.PREMIUM
	s_panel.muted = true
	s_panel.mute_seconds = 604800
	var s_items := Proto.StaffItems.new()
	s_items.entity = 7
	s_items.name = "Grok"
	var s_inv := Proto.InventorySlot.new()
	s_inv.slot = 29
	s_inv.item_id = "shells"
	s_inv.qty = 500
	s_items.inventory = [s_inv]
	var s_eq := Proto.EquipmentSlot.new()
	s_eq.slot = Proto.EquipSlot.MAIN_HAND
	s_eq.item_id = "flint_axe"
	s_eq.qty = 1
	s_items.equipment = [s_eq]
	var s_bank := Proto.BankSlot.new()
	s_bank.slot = 399
	s_bank.item_id = "bones"
	s_bank.qty = 4000000000
	s_items.bank = [s_bank]
	var s_result := Proto.StaffResult.new()
	s_result.action = Proto.StaffAction.MUTE
	s_result.outcome = Proto.StaffOutcome.RANK
	s_result.name = "Grok"
	s_result.length = Proto.MuteLength.PERMANENT
	var s_still := Proto.MuteState.new()
	s_still.note = Proto.MuteNote.STILL_MUTED
	s_still.permanent = true
	var s_muted := Proto.MuteState.new()
	s_muted.note = Proto.MuteNote.MUTED
	s_muted.seconds = 3600
	var s_kicked := Proto.Kick.new()
	s_kicked.reason = Proto.KickReason.KICKED

	var f_stopped := Proto.PathStopped.new()
	f_stopped.entity = 7
	f_stopped.tick = 1300
	f_stopped.position = Vector3i(1, 2, 3)
	var f_leave := Proto.EntityLeave.new()
	f_leave.entity = 8
	var f_chat := Proto.Chat.new()
	f_chat.entity = 1
	f_chat.name = "Ugg"
	f_chat.role = Proto.Role.OWNER
	f_chat.text = "bye"

	return [
		Sample.new("staff_intents", [s_open, s_mute, s_unmute, s_kick, s_teleport, s_view]),
		Sample.new("staff_events", [own_role, s_panel, s_items, s_result, s_still, s_muted, s_kicked]),
		Sample.new("hello", [hello]),
		Sample.new("ping", [ping]),
		Sample.new("ping_max", [ping_max]),
		Sample.new("move_to", [move]),
		Sample.new("move_to_extremes", [move_ext]),
		Sample.new("chat_say", [say]),
		Sample.new("welcome", [welcome]),
		Sample.new("pong", [pong]),
		Sample.new("path_started", [started]),
		Sample.new("path_stopped", [stopped]),
		Sample.new("entity_enter_still", [still]),
		Sample.new("entity_enter_moving", [moving]),
		Sample.new("entity_leave", [leave]),
		Sample.new("chat", [chat]),
		Sample.new("chat_long", [chat_long]),
		Sample.new("kick", [kick]),
		Sample.new("kick_misbehaving", [kick_misbehaving]),
		Sample.new("system_message", [system]),
		Sample.new("system_message_idle", [system_idle]),
		Sample.new("kick_idle", [kick_idle]),
		Sample.new("item_action", [action]),
		Sample.new("item_move", [item_move]),
		Sample.new("inventory_changed", [inv]),
		Sample.new("equipment_changed", [equip]),
		Sample.new("item_refused", [refused]),
		Sample.new("worn_changed", [worn]),
		Sample.new("bank_intents", [b_open, b_withdraw, b_deposit, b_all, g_take]),
		Sample.new("bank_events", [b_opened, b_changed, Proto.BankClosed.new(), g_item, gone]),
		Sample.new("gather", [gather]),
		Sample.new("node_state_gathering", [node_state, g_started, g_stopped]),
		Sample.new("gather_message", [g_message]),
		Sample.new("make_intents", [s_use, make, eat]),
		Sample.new("make_events", [m_menu, m_started, m_stopped, m_message, ate]),
		Sample.new("skills", [skills]),
		Sample.new("skills_empty", [skills_empty]),
		Sample.new("xp_gained_level_up", [gained, level_up]),
		Sample.new("rare_drop", [rare]),
		Sample.new("ability_intents", [dash, leap]),
		Sample.new("ability_events", [keys, used, a_msg, g_shape]),
		Sample.new("ranged", [shot, r_message]),
		Sample.new("creature_call", [call]),
		Sample.new("quest_intents", [use_on, use_here]),
		Sample.new("quest_events", [quests, q_changed, q_complete, q_message, q_why]),
		Sample.new("server_frame", [f_stopped, f_leave, f_chat]),
	]


func _encode_all(messages: Array[Proto.Message]) -> PackedByteArray:
	var w := Proto.Writer.new()
	for m in messages:
		assert_true(Proto.encode_into(w, m), "%s: %s" % [m.message_name(), w.error])
	return w.buf


func _decode_one(name: String, direction: Proto.Dir) -> Proto.Message:
	var got := Proto.decode(golden[name], direction)
	assert_eq(got.error, "", name)
	if got.messages.size() != 1:
		return null
	return got.messages[0]


func _frame(id: int, body: PackedByteArray) -> PackedByteArray:
	var w := Proto.Writer.new()
	w.buf.append(id)
	w.uvarint(body.size())
	w.buf.append_array(body)
	return w.buf


func _zeros(n: int) -> PackedByteArray:
	var b := PackedByteArray()
	b.resize(n)
	return b
