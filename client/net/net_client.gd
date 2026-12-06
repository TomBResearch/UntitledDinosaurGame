class_name NetClient
extends Node
## The connection to a world server (docs/architecture/networking.md): a WebSocketPeer carrying
## binary frames of messages from the generated codec (res://net/proto/messages.gd), decoded and
## passed on as typed signals. Pings double as clock sync (ClockSync).
##
## The client only sends intents (hello, ping, move_to, chat_say, item_action, item_move).
## Everything it shows comes from these signals.

signal state_changed(state: State)
signal welcomed(msg: Proto.Welcome)
signal entity_entered(msg: Proto.EntityEnter)
signal entity_left(msg: Proto.EntityLeave)
signal path_started(msg: Proto.PathStarted)
signal path_stopped(msg: Proto.PathStopped)
signal chat_received(msg: Proto.Chat)
## A line of game text for the chat box (e.g. "you're muted").
signal system_message_received(msg: Proto.SystemMessage)
## Your XP in every skill, sent once after welcome.
signal skills_received(msg: Proto.Skills)
## You gained XP in a skill.
signal xp_gained(msg: Proto.XPGained)
## You reached a new level in a skill (after its xp_gained).
signal levelled_up(msg: Proto.LevelUp)
## Your inventory or equipment slots that changed (all filled ones just after welcome).
signal inventory_changed(msg: Proto.InventoryChanged)
signal equipment_changed(msg: Proto.EquipmentChanged)
## An item action you asked for was refused.
signal item_refused(msg: Proto.ItemRefused)
## A player in view changed what they're wearing.
signal worn_changed(msg: Proto.WornChanged)
## Your bank opened (with everything in it), changed while open, or closed.
signal bank_opened(msg: Proto.BankOpened)
signal bank_changed(msg: Proto.BankChanged)
signal bank_closed
## An item on the ground came into view (only your own). entity_left removes it.
signal ground_item_entered(msg: Proto.GroundItem)
## A resource node in view was used up or came back.
signal node_state_changed(msg: Proto.NodeState)
## A player in view started or stopped gathering.
signal gather_started(msg: Proto.GatherStarted)
signal gather_stopped(msg: Proto.GatherStopped)
## Why your gathering didn't start or stopped.
signal gather_message(msg: Proto.GatherMessage)
## You reached a station you used: what you could make there (the make-X dialogue).
signal make_menu(msg: Proto.MakeMenu)
## A player in view started or stopped making something at a station.
signal make_started(msg: Proto.MakeStarted)
signal make_stopped(msg: Proto.MakeStopped)
## How a make action went, or why making didn't start or stopped.
signal make_message(msg: Proto.MakeMessage)
## You ate something.
signal ate(msg: Proto.Ate)
## You drank something (a tonic).
signal drank(msg: Proto.Drank)
## Every boost you have now (after drinking, when one wears off, or when you die).
signal boosts(msg: Proto.Boosts)
## A boost wore off, or a drink was refused because you already have a bigger boost.
signal boost_message(msg: Proto.BoostMessage)
## Someone in view was hit (amount 0: a miss).
signal hit(msg: Proto.Hit)
## Someone in view's HP changed other than by a hit (healed, or full again).
signal hp_changed(msg: Proto.HPChanged)
## Your exact HP and maximum HP.
signal own_hp(msg: Proto.OwnHP)
## Someone in view started (or stopped: target 0) attacking someone.
signal combat_target(msg: Proto.CombatTarget)
## Someone in view died.
signal died(msg: Proto.Died)
## A player who died is back, at a respawn point.
signal respawned(msg: Proto.Respawned)
## Whether your auto-retaliate is on (after welcome, and when it changes).
signal auto_retaliate_changed(msg: Proto.AutoRetaliateChanged)
## Your combat stance (after welcome, and when it changes).
signal stance_changed(msg: Proto.StanceChanged)
## A player in view's combat level changed.
signal combat_level_changed(msg: Proto.CombatLevel)
## Why your attack didn't start or stopped.
signal combat_message(msg: Proto.CombatMessage)
## Someone in view fired a ranged weapon or cast with a staff at someone (draw the shot flying).
signal projectile(msg: Proto.Projectile)
## Why your ranged or voodoo attack didn't start or stopped (no ammo, the wrong ammo, or ammo too good
## for the weapon).
signal ranged_message(msg: Proto.RangedMessage)
## A creature in view was bound: it can't move until until_tick (rooted).
signal rooted(msg: Proto.Rooted)
## Someone in view used Blast on a target: draw the burst (blast).
signal blast(msg: Proto.Blast)
## New starting gear was added to your inventory.
signal kit_added(msg: Proto.KitAdded)
## A creature you killed dropped something rare (it's on the ground with the rest of its drop).
signal rare_drop(msg: Proto.RareDrop)
## A boss in view called for help (the creatures it called follow as entity_enter).
signal creature_call(msg: Proto.CreatureCall)
## Your Hunting task and Hunt points (after your skills on join, and whenever they change).
signal hunt_state(msg: Proto.HuntState)
## A Hunting action's result or refusal, for the chat box (hunt_message).
signal hunt_message(msg: Proto.HuntMessage)
## The server is closing the connection for this reason. disconnected follows.
## What's on your ability keys and when each is ready (abilities, after welcome and on any change).
signal abilities(msg: Proto.Abilities)
## Someone in view used an ability (ability_used).
signal ability_used(msg: Proto.AbilityUsed)
## Why an ability key of yours did nothing (ability_message).
signal ability_message(msg: Proto.AbilityMessage)
## An attack is coming down on the ground: show its shape until it lands (ground_shape).
signal ground_shape(msg: Proto.GroundShape)
## A line of the conversation you're in: show the dialogue box (dialogue).
signal dialogue(msg: Proto.Dialogue)
## Your conversation ended: close the dialogue box (dialogue_closed).
signal dialogue_closed
## Why talking or an answer did nothing (dialogue_message).
signal dialogue_message(msg: Proto.DialogueMessage)
## Which way an NPC in view faces, straight after its entity_enter (npc_facing).
signal npc_facing(msg: Proto.NPCFacing)
## Every quest you've started or finished, and your quest points (on joining).
signal quests_received(msg: Proto.Quests)
## A quest was started, moved on a stage, counted a kill, or was finished.
signal quest_changed(msg: Proto.QuestChanged)
## A quest was finished: show its rewards (quest_complete).
signal quest_completed(msg: Proto.QuestComplete)
## Using an item on something did nothing (quest_message).
signal quest_message(msg: Proto.QuestMessage)
## Your role on the account platform (own_role, on joining): staff options show for moderators and up.
signal own_role(role: Proto.Role)
## The staff menu for a player you asked about (staff_panel).
signal staff_panel(msg: Proto.StaffPanel)
## A player's items, read-only, for staff (staff_items).
signal staff_items(msg: Proto.StaffItems)
## What came of a staff action you asked for (staff_result).
signal staff_result(msg: Proto.StaffResult)
## You've been muted or unmuted, or you're still muted (mute_state).
signal mute_state(msg: Proto.MuteState)
## What came of a report you sent (report_result).
signal report_result(msg: Proto.ReportResult)
signal kicked(reason: Proto.KickReason)
## The connection is gone. kicked is true if a kick explained it first.
signal disconnected(detail: String, was_kicked: bool)

enum State { IDLE, CONNECTING, IN_WORLD, CLOSED }

const CONTENT_HASH_PATH := "res://data/content_hash.txt"
## Pings at connect, a second apart, so the clock settles quickly (the server allows 1/s, burst 3).
const WARMUP_PINGS := 4
const WARMUP_INTERVAL_S := 1.0
## Clock-sync pings. The server's own WebSocket pings keep the connection alive (the browser
## answers them even in a background tab), so these can pause with the game.
const PING_INTERVAL_S := 5.0
## Receive buffer. In a background tab the browser pauses the game loop but keeps receiving, so
## frames queue here until the tab comes back; if it fills, frames are lost and what's on screen
## goes wrong. 8 MB and 65,536 frames hold about an hour of a quiet area (about 2 KB/s, at most
## one frame per tick at 20 Hz) and several minutes of a very busy one. The defaults (64 KB, 4,096
## frames) would fill in about 30 seconds.
const INBOUND_BUFFER_BYTES := 8 * 1024 * 1024
const INBOUND_MAX_FRAMES := 65536

var state: State = State.IDLE
var clock := ClockSync.new()
## From welcome.
var entity_id: int = 0
var region: String = ""
var tick_hz: int = 0
## Frames and bytes received (debug overlay).
var frames_in: int = 0
var bytes_in: int = 0
## Testing aid: adds this much round-trip latency, half each way (LaunchOptions "lag").
var sim_latency_ms: float = 0.0

var _socket: WebSocketPeer = null
var _ticket: String = ""
var _hello_sent_ms: float = 0.0
var _hello_sent: bool = false
var _ping_timer_s: float = 0.0
var _pings_sent: int = 0
var _kicked: bool = false
var _error: String = ""
## Frames held back by sim_latency_ms, with the client time each is due.
var _in_frames: Array[PackedByteArray] = []
var _in_due: PackedFloat64Array = PackedFloat64Array()
var _out_frames: Array[PackedByteArray] = []
var _out_due: PackedFloat64Array = PackedFloat64Array()


## Opens a connection to url (e.g. ws://127.0.0.1:8090/w/dev) and joins with ticket.
func connect_to_world(url: String, ticket: String) -> Error:
	close()
	_reset_session()
	_ticket = ticket
	_socket = WebSocketPeer.new()
	_socket.inbound_buffer_size = INBOUND_BUFFER_BYTES
	_socket.max_queued_packets = INBOUND_MAX_FRAMES
	var err := _socket.connect_to_url(url)
	if err != OK:
		_socket = null
		_set_state(State.CLOSED)
		disconnected.emit("can't connect to %s (%s)" % [url, error_string(err)], false)
		return err
	_set_state(State.CONNECTING)
	return OK


## Closes the connection, if any, without waiting for the server.
func close() -> void:
	if _socket != null:
		_socket.close()
		_socket = null
	if state == State.CONNECTING or state == State.IN_WORLD:
		_set_state(State.CLOSED)


## Asks to walk to a point, in whole centimetres.
func send_move_to(position_cm: Vector3i) -> void:
	var m := Proto.MoveTo.new()
	m.position = position_cm
	_send(m)


func send_chat(text: String) -> void:
	var m := Proto.ChatSay.new()
	m.text = text
	_send(m)


## Asks to do something with an item: container is Proto.ItemContainer, slot an inventory slot
## (0-29) or a Proto.EquipSlot, item_id what the client shows there, option a Proto.ItemOption.
func send_item_action(container: Proto.ItemContainer, slot: int, item_id: String, option: Proto.ItemOption) -> void:
	var m := Proto.ItemAction.new()
	m.container = container
	m.slot = slot
	m.item_id = item_id
	m.option = option
	_send(m)


## Asks to use an inventory item on an NPC, creature or resource node in view (its entity id), or on
## the ground where you stand (target 0).
func send_item_use_on(slot: int, item_id: String, target: int) -> void:
	var m := Proto.ItemUseOn.new()
	m.slot = slot
	m.item_id = item_id
	m.target = target
	_send(m)


## Asks to move an inventory item to another slot (swapping).
func send_item_move(from: int, to: int) -> void:
	var m := Proto.ItemMove.new()
	m.from = from
	m.to = to
	_send(m)


## Asks to use bank number `bank` (in scene-tree order): the server walks you there and opens it.
func send_bank_open(bank: int) -> void:
	var m := Proto.BankOpen.new()
	m.bank = bank
	_send(m)


## Asks to take up to qty of the item in a bank slot (BANK_ALL for all of it).
func send_bank_withdraw(slot: int, item_id: String, qty: int) -> void:
	var m := Proto.BankWithdraw.new()
	m.slot = slot
	m.item_id = item_id
	m.qty = qty
	_send(m)


## Asks to put up to qty of the item in an inventory slot into the bank (BANK_ALL for all of it).
func send_bank_deposit(slot: int, item_id: String, qty: int) -> void:
	var m := Proto.BankDeposit.new()
	m.slot = slot
	m.item_id = item_id
	m.qty = qty
	_send(m)


## Asks to put your whole inventory, or everything you wear, into the bank.
func send_bank_deposit_all(container: Proto.ItemContainer) -> void:
	var m := Proto.BankDepositAll.new()
	m.container = container
	_send(m)


## Asks to pick up an item on the ground: the server walks you there and takes it.
func send_ground_take(entity: int) -> void:
	var m := Proto.GroundTake.new()
	m.entity = entity
	_send(m)


## Asks to gather from a resource node in view (its entity id).
func send_gather(entity: int) -> void:
	var m := Proto.Gather.new()
	m.entity = entity
	_send(m)


## Uses a station (camp fire `index`): the server walks you there and sends make_menu. With item_id
## set, it's the inventory item in slot used on it.
func send_station_use(station: Proto.StationKind, index: int, slot: int = 0, item_id: String = "") -> void:
	var m := Proto.StationUse.new()
	m.station = station
	m.index = index
	m.slot = slot
	m.item_id = item_id
	_send(m)


## Makes up to count of a recipe at the station whose make_menu arrived last.
func send_make(recipe: String, count: int) -> void:
	var m := Proto.Make.new()
	m.recipe = recipe
	m.count = count
	_send(m)


## Asks to attack a creature in view (its entity id): the server walks you there and fights.
## Uses ability key 1-4: target is the creature for key 2 (0: the one you're attacking), and point
## (centimetres) the ground to dash towards for key 1.
func send_use_ability(key: int, target: int, point: Vector3i) -> void:
	var m := Proto.UseAbility.new()
	m.key = key
	m.target = target
	m.position = point
	_send(m)


func send_attack(entity: int) -> void:
	var m := Proto.Attack.new()
	m.entity = entity
	_send(m)


## Asks to talk to an NPC in view (its entity id): the server walks you there and opens the
## conversation with dialogue.
func send_talk_to(entity: int) -> void:
	var m := Proto.TalkTo.new()
	m.entity = entity
	_send(m)


## Answers the dialogue line with this step: option 0 continues a line with no options, 1-4 picks an
## option; close ends the conversation (Esc).
func send_dialogue_reply(step: int, option: int, close: bool = false) -> void:
	var m := Proto.DialogueReply.new()
	m.step = step
	m.option = option
	m.close = close
	_send(m)


## Staff only (the server checks your role on every one): open the staff menu for a player in view.
func send_staff_open(entity: int) -> void:
	var m := Proto.StaffOpen.new()
	m.entity = entity
	_send(m)


## Staff only: mute a player for length, or lift their mute (Proto.MuteLength.UNMUTE).
func send_staff_mute(entity: int, length: Proto.MuteLength) -> void:
	var m := Proto.StaffMute.new()
	m.entity = entity
	m.length = length
	_send(m)


## Staff only: disconnect a player.
func send_staff_kick(entity: int) -> void:
	var m := Proto.StaffKick.new()
	m.entity = entity
	_send(m)


## Staff only: teleport to where a player stands.
func send_staff_teleport(entity: int) -> void:
	var m := Proto.StaffTeleport.new()
	m.entity = entity
	_send(m)


## Staff only: see a player's inventory, equipment and bank.
func send_staff_view_items(entity: int) -> void:
	var m := Proto.StaffViewItems.new()
	m.entity = entity
	_send(m)


## Reports a player to staff (anyone may): entity if they're in view (0 if not), and their name as
## shown. The server finds them, sends the report with the chat you were sent, and answers with
## report_result.
func send_report_player(entity: int, player_name: String, reason: Proto.ReportReason, details: String) -> void:
	var m := Proto.ReportPlayer.new()
	m.entity = entity
	m.name = player_name
	m.reason = reason
	m.details = details
	_send(m)


## Asks to turn auto-retaliate on or off.
func send_set_auto_retaliate(on: bool) -> void:
	var m := Proto.SetAutoRetaliate.new()
	m.on = on
	_send(m)


## Asks for a combat stance.
func send_set_stance(stance: Proto.Stance) -> void:
	var m := Proto.SetStance.new()
	m.stance = stance
	_send(m)


## The estimated server time now, in fractional ticks.
func server_tick_now() -> float:
	return clock.server_tick_at(now_ms())


static func now_ms() -> float:
	return float(Time.get_ticks_usec()) / 1000.0


func _process(delta: float) -> void:
	if _socket == null:
		return
	_socket.poll()
	var ready := _socket.get_ready_state()
	if ready == WebSocketPeer.STATE_OPEN and not _hello_sent:
		_send_hello()
	# Read whatever has arrived even once the socket has closed: a kick is the last frame before
	# the close, and often arrives in the same poll.
	if not _receive():
		return
	if ready == WebSocketPeer.STATE_CLOSED:
		_flush_delayed(INF)
		var code := _socket.get_close_code()
		var reason := _socket.get_close_reason()
		_socket = null
		var detail := _error
		if detail == "":
			detail = "closed (%d%s)" % [code, ", " + reason if reason != "" else ""]
		_set_state(State.CLOSED)
		disconnected.emit(detail, _kicked)
		return
	if not _flush_delayed(now_ms()):
		return
	if ready == WebSocketPeer.STATE_OPEN and state == State.IN_WORLD:
		_tick_pings(delta)


## Reads every frame the socket holds. Returns false if one was bad (the connection is closing).
func _receive() -> bool:
	while _socket != null and _socket.get_available_packet_count() > 0:
		var frame := _socket.get_packet()
		if _socket.was_string_packet():
			_fail("the server sent a text frame")
			return false
		if sim_latency_ms > 0.0:
			_in_frames.append(frame)
			_in_due.append(now_ms() + sim_latency_ms / 2.0)
		elif not handle_frame(frame, now_ms()):
			return false
	return true


## Decodes one frame from the server and emits a signal per message. received_ms is the client
## time it arrived. A malformed frame closes the connection (the server would do the same), and
## returns false.
func handle_frame(frame: PackedByteArray, received_ms: float) -> bool:
	frames_in += 1
	bytes_in += frame.size()
	var decoded := Proto.decode(frame, Proto.Dir.FROM_SERVER)
	if decoded.error != "":
		_fail("bad frame from the server: %s" % decoded.error)
		return false
	for m in decoded.messages:
		_dispatch(m, received_ms)
	return true


func _dispatch(m: Proto.Message, received_ms: float) -> void:
	match m.message_id():
		Proto.MSG_WELCOME:
			var w := m as Proto.Welcome
			entity_id = w.entity
			region = w.region
			tick_hz = w.tick_hz
			clock.tick_hz = w.tick_hz
			clock.add_welcome(_hello_sent_ms, received_ms, w.server_tick)
			_set_state(State.IN_WORLD)
			# First warm-up ping straight away.
			_ping_timer_s = 0.0
			welcomed.emit(w)
		Proto.MSG_PONG:
			var p := m as Proto.Pong
			clock.add_pong(float(p.client_time) / 1000.0, received_ms, p.server_tick, p.tick_phase)
		Proto.MSG_ENTITY_ENTER:
			entity_entered.emit(m as Proto.EntityEnter)
		Proto.MSG_ENTITY_LEAVE:
			entity_left.emit(m as Proto.EntityLeave)
		Proto.MSG_PATH_STARTED:
			path_started.emit(m as Proto.PathStarted)
		Proto.MSG_PATH_STOPPED:
			path_stopped.emit(m as Proto.PathStopped)
		Proto.MSG_CHAT:
			chat_received.emit(m as Proto.Chat)
		Proto.MSG_SYSTEM_MESSAGE:
			system_message_received.emit(m as Proto.SystemMessage)
		Proto.MSG_SKILLS:
			skills_received.emit(m as Proto.Skills)
		Proto.MSG_XP_GAINED:
			xp_gained.emit(m as Proto.XPGained)
		Proto.MSG_LEVEL_UP:
			levelled_up.emit(m as Proto.LevelUp)
		Proto.MSG_INVENTORY_CHANGED:
			inventory_changed.emit(m as Proto.InventoryChanged)
		Proto.MSG_EQUIPMENT_CHANGED:
			equipment_changed.emit(m as Proto.EquipmentChanged)
		Proto.MSG_ITEM_REFUSED:
			item_refused.emit(m as Proto.ItemRefused)
		Proto.MSG_WORN_CHANGED:
			worn_changed.emit(m as Proto.WornChanged)
		Proto.MSG_BANK_OPENED:
			bank_opened.emit(m as Proto.BankOpened)
		Proto.MSG_BANK_CHANGED:
			bank_changed.emit(m as Proto.BankChanged)
		Proto.MSG_BANK_CLOSED:
			bank_closed.emit()
		Proto.MSG_GROUND_ITEM:
			ground_item_entered.emit(m as Proto.GroundItem)
		Proto.MSG_NODE_STATE:
			node_state_changed.emit(m as Proto.NodeState)
		Proto.MSG_GATHER_STARTED:
			gather_started.emit(m as Proto.GatherStarted)
		Proto.MSG_GATHER_STOPPED:
			gather_stopped.emit(m as Proto.GatherStopped)
		Proto.MSG_GATHER_MESSAGE:
			gather_message.emit(m as Proto.GatherMessage)
		Proto.MSG_MAKE_MENU:
			make_menu.emit(m as Proto.MakeMenu)
		Proto.MSG_MAKE_STARTED:
			make_started.emit(m as Proto.MakeStarted)
		Proto.MSG_MAKE_STOPPED:
			make_stopped.emit(m as Proto.MakeStopped)
		Proto.MSG_MAKE_MESSAGE:
			make_message.emit(m as Proto.MakeMessage)
		Proto.MSG_ATE:
			ate.emit(m as Proto.Ate)
		Proto.MSG_DRANK:
			drank.emit(m as Proto.Drank)
		Proto.MSG_BOOSTS:
			boosts.emit(m as Proto.Boosts)
		Proto.MSG_BOOST_MESSAGE:
			boost_message.emit(m as Proto.BoostMessage)
		Proto.MSG_HIT:
			hit.emit(m as Proto.Hit)
		Proto.MSG_HP_CHANGED:
			hp_changed.emit(m as Proto.HPChanged)
		Proto.MSG_OWN_HP:
			own_hp.emit(m as Proto.OwnHP)
		Proto.MSG_COMBAT_TARGET:
			combat_target.emit(m as Proto.CombatTarget)
		Proto.MSG_DIED:
			died.emit(m as Proto.Died)
		Proto.MSG_RESPAWNED:
			respawned.emit(m as Proto.Respawned)
		Proto.MSG_AUTO_RETALIATE_CHANGED:
			auto_retaliate_changed.emit(m as Proto.AutoRetaliateChanged)
		Proto.MSG_STANCE_CHANGED:
			stance_changed.emit(m as Proto.StanceChanged)
		Proto.MSG_COMBAT_LEVEL:
			combat_level_changed.emit(m as Proto.CombatLevel)
		Proto.MSG_COMBAT_MESSAGE:
			combat_message.emit(m as Proto.CombatMessage)
		Proto.MSG_ABILITIES:
			abilities.emit(m as Proto.Abilities)
		Proto.MSG_ABILITY_USED:
			ability_used.emit(m as Proto.AbilityUsed)
		Proto.MSG_ABILITY_MESSAGE:
			ability_message.emit(m as Proto.AbilityMessage)
		Proto.MSG_GROUND_SHAPE:
			ground_shape.emit(m as Proto.GroundShape)
		Proto.MSG_PROJECTILE:
			projectile.emit(m as Proto.Projectile)
		Proto.MSG_RANGED_MESSAGE:
			ranged_message.emit(m as Proto.RangedMessage)
		Proto.MSG_ROOTED:
			rooted.emit(m as Proto.Rooted)
		Proto.MSG_BLAST:
			blast.emit(m as Proto.Blast)
		Proto.MSG_KIT_ADDED:
			kit_added.emit(m as Proto.KitAdded)
		Proto.MSG_RARE_DROP:
			rare_drop.emit(m as Proto.RareDrop)
		Proto.MSG_CREATURE_CALL:
			creature_call.emit(m as Proto.CreatureCall)
		Proto.MSG_HUNT_STATE:
			hunt_state.emit(m as Proto.HuntState)
		Proto.MSG_HUNT_MESSAGE:
			hunt_message.emit(m as Proto.HuntMessage)
		Proto.MSG_DIALOGUE:
			dialogue.emit(m as Proto.Dialogue)
		Proto.MSG_DIALOGUE_CLOSED:
			dialogue_closed.emit()
		Proto.MSG_DIALOGUE_MESSAGE:
			dialogue_message.emit(m as Proto.DialogueMessage)
		Proto.MSG_NPC_FACING:
			npc_facing.emit(m as Proto.NPCFacing)
		Proto.MSG_QUESTS:
			quests_received.emit(m as Proto.Quests)
		Proto.MSG_QUEST_CHANGED:
			quest_changed.emit(m as Proto.QuestChanged)
		Proto.MSG_QUEST_COMPLETE:
			quest_completed.emit(m as Proto.QuestComplete)
		Proto.MSG_QUEST_MESSAGE:
			quest_message.emit(m as Proto.QuestMessage)
		Proto.MSG_OWN_ROLE:
			own_role.emit((m as Proto.OwnRole).role)
		Proto.MSG_STAFF_PANEL:
			staff_panel.emit(m as Proto.StaffPanel)
		Proto.MSG_STAFF_ITEMS:
			staff_items.emit(m as Proto.StaffItems)
		Proto.MSG_STAFF_RESULT:
			staff_result.emit(m as Proto.StaffResult)
		Proto.MSG_MUTE_STATE:
			mute_state.emit(m as Proto.MuteState)
		Proto.MSG_REPORT_RESULT:
			report_result.emit(m as Proto.ReportResult)
		Proto.MSG_KICK:
			_kicked = true
			kicked.emit((m as Proto.Kick).reason)


func _send_hello() -> void:
	var h := Proto.Hello.new()
	h.protocol_hash = Proto.PROTOCOL_HASH
	h.ticket = _ticket
	h.content_hash = content_hash()
	h.client_version = str(ProjectSettings.get_setting("application/config/version", ""))
	_hello_sent = true
	_hello_sent_ms = now_ms()
	_send(h)


## The hash of the client's content data, which the server checks in hello.
static func content_hash() -> String:
	return FileAccess.get_file_as_string(CONTENT_HASH_PATH).strip_edges()


func _tick_pings(delta: float) -> void:
	_ping_timer_s -= delta
	if _ping_timer_s > 0.0:
		return
	var p := Proto.Ping.new()
	p.client_time = Time.get_ticks_usec()
	_send(p)
	_pings_sent += 1
	_ping_timer_s = WARMUP_INTERVAL_S if _pings_sent < WARMUP_PINGS else PING_INTERVAL_S


func _send(m: Proto.Message) -> void:
	if _socket == null or _socket.get_ready_state() != WebSocketPeer.STATE_OPEN:
		return
	var frame := Proto.encode(m)
	if frame.is_empty():
		push_error("can't encode %s" % m.message_name())
		return
	if sim_latency_ms > 0.0:
		_out_frames.append(frame)
		_out_due.append(now_ms() + sim_latency_ms / 2.0)
		return
	_socket.send(frame, WebSocketPeer.WRITE_MODE_BINARY)


## Releases frames held back by sim_latency_ms that are due by now. Returns false if an incoming
## frame was malformed (the connection is then closing).
func _flush_delayed(now: float) -> bool:
	while not _out_frames.is_empty() and _out_due[0] <= now and _socket != null:
		if _socket.get_ready_state() == WebSocketPeer.STATE_OPEN:
			_socket.send(_out_frames[0], WebSocketPeer.WRITE_MODE_BINARY)
		_out_frames.pop_front()
		_out_due.remove_at(0)
	while not _in_frames.is_empty() and _in_due[0] <= now:
		var frame: PackedByteArray = _in_frames.pop_front()
		_in_due.remove_at(0)
		if not handle_frame(frame, minf(now, now_ms())):
			return false
	return true


func _fail(detail: String) -> void:
	_error = detail
	push_warning(detail)
	if _socket != null:
		# 1002: protocol error. The close completes in _process, which emits disconnected.
		_socket.close(1002, "protocol error")
	else:
		_set_state(State.CLOSED)
		disconnected.emit(detail, _kicked)


func _reset_session() -> void:
	clock = ClockSync.new()
	entity_id = 0
	region = ""
	tick_hz = 0
	frames_in = 0
	bytes_in = 0
	_hello_sent = false
	_pings_sent = 0
	_ping_timer_s = 0.0
	_kicked = false
	_error = ""
	_in_frames.clear()
	_in_due.clear()
	_out_frames.clear()
	_out_due.clear()


func _set_state(s: State) -> void:
	if state == s:
		return
	state = s
	state_changed.emit(s)
