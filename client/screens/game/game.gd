class_name GameScreen
extends Node3D
## The in-world screen: the region, every entity in view (players and resource nodes), your items
## on the ground, your camera and the click marker, plus a HUD with connection status, the chat box,
## the inventory, equipment, skills and combat panels, your HP, the bank panel, the make-X dialogue,
## XP drops, the ability bar, the dialogue box and attacks' shapes on the ground. It sends intents
## (move_to, gather, attack, set_stance, chat_say, item_action, item_move, the bank's, ground_take,
## station_use, make, use_ability, talk_to, dialogue_reply) and draws what the server sends; nothing here decides an outcome (CLAUDE.md rule 2).

## The server refused the dev name: main goes back to the name box with this message.
signal name_refused(message: String)
## The world refused the join ticket, or a new one couldn't be had (platform session): main goes
## back to the world list, with message if there is one.
signal ticket_refused(message: String)
## Reconnect after a drop or a restart (platform session): main asks the API for a new ticket,
## because each ticket works once, and calls reconnect_with().
signal rejoin_requested
## The player pressed Characters (platform session): main closes the connection and shows them.
signal leave_requested
## The player pressed Log out (only shown with a platform session): main ends the session.
signal log_out_requested

const REGION_PATH := "res://regions/%s/region.tscn"
## How far a ground click ray reaches.
const CLICK_RAY_M := 600.0
## Dev aids (LaunchOptions): demo walk interval and radius, screenshot interval.
const DEMO_MIN_S := 2.5
const DEMO_MAX_S := 5.0
const DEMO_RADIUS_M := 9.0
const SCREENSHOT_EVERY_S := 2.0
## How often the perf launch option prints the debug line.
const PERF_EVERY_S := 2.0
## A node menu entry: gather from it (what a left click does), or examine it.
const NODE_GATHER := 0
const NODE_EXAMINE := 1
## A station menu entry: use it (what a left click does), or examine it.
const STATION_USE := 0
const STATION_EXAMINE := 1
## A creature menu entry: attack it (what a left click does), or examine it.
const CREATURE_ATTACK := 0
const CREATURE_EXAMINE := 1
## An NPC menu entry: talk to it (what a left click does), or examine it.
const NPC_TALK := 0
const NPC_EXAMINE := 1
## The hover label looks again this often while the mouse is still, since things walk under it.
const HOVER_REFRESH_S := 0.15
## Where the Hunting task tracker sits: top left, under the debug line.
const HUNT_TRACKER_AT := Vector2(10.0, 40.0)

## What a left click does to what's under the mouse (left_click_action). The hover label's words
## come from the same answer (left_click_label), so they can't disagree.
enum LeftClick {
	WALK, ## plain ground: walk there (no hover label)
	ATTACK, ## a creature
	TALK, ## an NPC
	TAKE, ## an item on the ground
	GATHER, ## a resource node
	USE_STATION, ## a station, with nothing in hand
	OPEN_BANK, ## a Stash Cave
	USE_ITEM_ON_STATION, ## a station, after Use on an item
	USE_ITEM_ON_OTHER, ## a creature or resource node, after Use: the server says what happens
	USE_ITEM_HERE, ## the ground at your feet, after Use: the server says what happens
	USE_ITEM_ON_NOTHING, ## an item on the ground or a Stash Cave, after Use: "Nothing interesting happens."
}

## After Use on an item, a click on the ground this close to you (metres) uses it where you stand
## (for quests that want an item used in a place).
const USE_HERE_M := 2.0


## What's under a point on the screen, sorted into what the game knows about. Empty fields (0, -1,
## null) are things it isn't.
class Picked:
	extends RefCounted
	var point := Vector3.ZERO
	var creature: int = 0
	var npc: int = 0
	var node: int = 0
	var ground_item: GroundItemView = null
	var station_kind: int = -1
	var station: int = -1
	var bank: int = -1
	## Another player (their entity id). A left click goes through them (pick skips them); the
	## right-click menu lists them for their options (the Staff menu, for staff).
	var player: int = 0
	## The ray hit nothing at all (the sky): there's no point, and a left click there does nothing.
	var nothing := false

var options: LaunchOptions = null
var net: NetClient = null
## The join ticket for the next connection: a join ticket from the API (platform session), or a
## dev ticket for options.name.
var ticket: String = ""

var _region_id: String = ""
var _region: Node = null
## Estimated server tick when the last move_to was sent: an own path_stopped from before it is
## the end of an older path and leaves the marker alone.
var _click_tick: float = -INF
var _demo_timer: float = 0.0
var _shot_timer: float = 0.0
var _perf_timer: float = 0.0
var _run_time: float = 0.0
var _overlay_action: Callable = Callable()
## Your XP in every skill, as the server sends it (shown in the skills panel).
var skills: PlayerSkills = null
## Your quests, as the server sends them (shown in the quest journal).
var quests := PlayerQuests.new(QuestCatalog.shared())
## The "Quest complete!" message.
var quest_complete_box := QuestCompleteBox.new()
var _rng := RandomNumberGenerator.new()
## Your inventory and equipment, as the server sent them.
var items := PlayerItems.new()
## Your bank, while it's open.
var bank := PlayerBank.new()
## The right-click menu: every option for everything under the mouse (pick_all).
var world_menu := WorldMenu.new()
## Your role, as the server last said (own_role): moderators and up get the Staff menu option on
## other players. Only a convenience: the server checks the fresh role for every staff action.
var own_role: Proto.Role = Proto.Role.NORMAL
## The staff menu for a player, and a player's items for staff (read-only).
var staff_window := StaffWindow.new()
var staff_items_window := StaffItemsWindow.new()
## Reporting a player (anyone may): from the right-click menu or a name in the chat box.
var report_window := ReportWindow.new()
## "Use" picked on an inventory item: the slot and item, until the next click uses it on something
## (-1 and "": not using anything).
var use_slot: int = -1
var use_item: String = ""
## The make-X dialogue, and the line saying what you're using.
var make_dialog := MakeDialog.new()
var _use_label := Label.new()
## The dialogue box: the line of the conversation you're in.
var dialogue_box := DialogueBox.new()
## Your HP and maximum, as the server last said.
var hp: int = 0
var max_hp: int = 0
## The label by the mouse saying what a left click would do.
var hover_label := HoverLabel.new()
## The mouse, as the hover label last heard: where, whether it's over the world (not a panel, and
## not a touch), and whether it moved since the last look.
var _hover_at := Vector2.ZERO
var _hover_in_world := false
var _hover_moved := false
var _hover_timer: float = 0.0
var _hover_camera := Transform3D()
## How many times the hover label has raycast (tests check it doesn't every frame).
var hover_looks: int = 0
## The ability bar (keys 1-4), and attacks' shapes on the ground.
var ability_bar := AbilityBar.new()
## Sounds in the world, and the ambient loop (docs/architecture/client.md#sound).
var sounds := SoundPlayer.new()
## The Settings button at the top right, and the window it opens.
var settings_button := Button.new()
var settings_panel := SettingsPanel.new()
var ground_shapes := GroundShapes.new()
## Dash was picked from the bar (or with the mouse off the world): the next ground click or tap is
## where to dash.
var aiming_dash := false
var _aim_label := Label.new()
## Taps, holds, drags and pinches on the world (a touch screen).
var touch := TouchGestures.new()
## Whether a right-click menu was open (or closing) as the current touch landed.
var _menu_at_touch := false

@onready var _entities: EntityManager = $Entities
@onready var _ground: GroundItems = $GroundItems
@onready var _bank_panel: BankPanel = $Hud/BankPanel
@onready var _camera: OrbitCamera = $CameraRig
@onready var _marker: ClickMarker = $ClickMarker
@onready var _status: Label = $Hud/Status
@onready var _debug: Label = $Hud/Debug
@onready var _overlay: Control = $Hud/Overlay
@onready var _overlay_text: Label = $Hud/Overlay/Panel/Box/Message
@onready var _overlay_button: Button = $Hud/Overlay/Panel/Box/Button
@onready var _chat: ChatBox = $Hud/ChatBox
@onready var _log_out: Button = $Hud/LogOut
@onready var _characters: Button = $Hud/Characters
@onready var _inventory: InventoryPanel = $Hud/Items/InventoryPanel
@onready var _equipment: EquipmentPanel = $Hud/Items/EquipmentPanel
@onready var _inventory_tab: Button = $Hud/Items/Tabs/Inventory
@onready var _equipment_tab: Button = $Hud/Items/Tabs/Equipment
@onready var _skills_tab: Button = $Hud/Items/Tabs/Skills
@onready var _skills_panel: SkillsPanel = $Hud/Items/SkillsPanel
@onready var _combat_tab: Button = $Hud/Items/Tabs/Combat
@onready var _combat_panel: CombatPanel = $Hud/Items/CombatPanel
@onready var _quests_tab: Button = $Hud/Items/Tabs/Quests
@onready var _quest_panel: QuestPanel = $Hud/Items/QuestPanel
@onready var _hp_label: Label = $Hud/Items/HP
@onready var _boosts_label: Label = $Hud/Items/Boosts
@onready var _xp_drops: XPDrops = $Hud/XPDrops
## The Hunting task tracker, top left (made in _ready).
var _hunt_tracker := HuntTracker.new()


func _ready() -> void:
	_overlay_button.pressed.connect(func() -> void: _overlay_action.call())
	touch.name = "TouchGestures"
	add_child(touch)
	touch.touch_started.connect(func(_at: Vector2) -> void: _menu_at_touch = ContextMenu.any_open(get_tree()))
	touch.tapped.connect(func(at: Vector2) -> void:
		# A tap that closed a menu (the menu closes as the finger lands) does nothing else, as a
		# click that closes one doesn't.
		if not _menu_at_touch:
			world_click(at, false))
	touch.held.connect(func(at: Vector2) -> void: world_click(at, true))
	touch.dragged.connect(_camera.orbit)
	touch.pinched.connect(_camera.zoom)
	var catalog := ItemCatalog.shared()
	for panel: ItemPanel in [_inventory, _equipment]:
		panel.bind(items, catalog)
		panel.action_requested.connect(_on_item_action)
		panel.examine_requested.connect(func(id: String) -> void: _chat.add_info(catalog.examine_of(id)))
	_inventory.move_requested.connect(_on_item_move)
	_inventory_tab.toggled.connect(_on_tab_toggled.bind(_inventory_tab))
	_equipment_tab.toggled.connect(_on_tab_toggled.bind(_equipment_tab))
	_skills_tab.toggled.connect(_on_tab_toggled.bind(_skills_tab))
	_combat_tab.toggled.connect(_on_tab_toggled.bind(_combat_tab))
	_quests_tab.toggled.connect(_on_tab_toggled.bind(_quests_tab))
	_combat_panel.bind(catalog)
	_combat_panel.stance_requested.connect(_on_stance_requested)
	_combat_panel.retaliate_requested.connect(func(on: bool) -> void:
		if net != null and net.state == NetClient.State.IN_WORLD:
			net.send_set_auto_retaliate(on))
	items.changed.connect(func() -> void: _combat_panel.set_weapon(items.equipment_ids[Proto.EquipSlot.MAIN_HAND]))
	_draw_hp()
	skills = PlayerSkills.load_default()
	_skills_panel.bind(skills)
	_skills_panel.tick_source = _now_tick
	_quest_panel.skill_name = skill_name
	_quest_panel.bind(quests)
	_bank_panel.bind(bank, catalog)
	_bank_panel.withdraw_requested.connect(_on_withdraw)
	_bank_panel.deposit_all_requested.connect(_on_deposit_all)
	_bank_panel.examine_requested.connect(func(id: String) -> void: _chat.add_info(catalog.examine_of(id)))
	_bank_panel.close_requested.connect(bank.close)
	bank.opened.connect(_on_bank_opened)
	bank.closed.connect(_on_bank_closed)
	_hunt_tracker.position = HUNT_TRACKER_AT
	$Hud.add_child(_hunt_tracker)
	world_menu.name = "WorldMenu"
	world_menu.chosen.connect(choose_world_entry)
	$Hud.add_child(world_menu)
	make_dialog.name = "MakeDialog"
	make_dialog.set_anchors_and_offsets_preset(Control.PRESET_CENTER_TOP)
	make_dialog.position.y = 80
	make_dialog.make_requested.connect(func(recipe: String, count: int) -> void:
		if net != null and net.state == NetClient.State.IN_WORLD:
			net.send_make(recipe, count))
	$Hud.add_child(make_dialog)
	_use_label.name = "UseLabel"
	_use_label.set_anchors_and_offsets_preset(Control.PRESET_CENTER_TOP)
	_use_label.position.y = 48
	_use_label.visible = false
	$Hud.add_child(_use_label)
	hover_label.name = "HoverLabel"
	$Hud.add_child(hover_label)
	# Bottom centre, 10 px up, growing out from there to fit its keys.
	ability_bar.anchor_left = 0.5
	ability_bar.anchor_right = 0.5
	ability_bar.anchor_top = 1.0
	ability_bar.anchor_bottom = 1.0
	ability_bar.offset_top = -10.0
	ability_bar.offset_bottom = -10.0
	ability_bar.grow_horizontal = Control.GROW_DIRECTION_BOTH
	ability_bar.grow_vertical = Control.GROW_DIRECTION_BEGIN
	ability_bar.bind(AbilityCatalog.shared())
	ability_bar.tick_source = _now_tick
	ability_bar.key_pressed.connect(func(key: int) -> void: use_ability_key(key, true))
	$Hud.add_child(ability_bar)
	_aim_label.name = "AimLabel"
	_aim_label.text = "Dash: click or tap where to go"
	_aim_label.set_anchors_and_offsets_preset(Control.PRESET_CENTER_TOP)
	_aim_label.position.y = 48
	_aim_label.visible = false
	$Hud.add_child(_aim_label)
	ground_shapes.name = "GroundShapes"
	add_child(ground_shapes)
	# At the bottom, just right of the chat box (which ends at x 470) and over the ability bar (keys
	# 1-4 answer while it's open), growing up to fit. Clear of the side panels on the narrowest canvas
	# (1280 wide).
	dialogue_box.anchor_left = 0.0
	dialogue_box.anchor_right = 0.0
	dialogue_box.anchor_top = 1.0
	dialogue_box.anchor_bottom = 1.0
	dialogue_box.offset_left = 482.0
	dialogue_box.offset_right = 482.0 + DialogueBox.WIDTH
	dialogue_box.offset_top = -10.0
	dialogue_box.offset_bottom = -10.0
	dialogue_box.grow_horizontal = Control.GROW_DIRECTION_END
	dialogue_box.grow_vertical = Control.GROW_DIRECTION_BEGIN
	dialogue_box.reply_requested.connect(func(step: int, option: int) -> void:
		if net != null and net.state == NetClient.State.IN_WORLD:
			net.send_dialogue_reply(step, option))
	dialogue_box.close_requested.connect(func(step: int) -> void:
		ability_bar.visible = true
		if net != null and net.state == NetClient.State.IN_WORLD:
			net.send_dialogue_reply(step, 0, true))
	$Hud.add_child(dialogue_box)
	for w: PanelContainer in [staff_window, staff_items_window, report_window]:
		w.set_anchors_and_offsets_preset(Control.PRESET_CENTER_TOP)
		w.position.y = 80
		$Hud.add_child(w)
	staff_window.name = "StaffWindow"
	staff_items_window.name = "StaffItemsWindow"
	report_window.name = "ReportWindow"
	report_window.report_requested.connect(func(entity: int, who: String, reason: Proto.ReportReason, details: String) -> void:
		if net != null and net.state == NetClient.State.IN_WORLD:
			net.send_report_player(entity, who, reason, details))
	staff_window.mute_requested.connect(func(entity: int, length: Proto.MuteLength) -> void:
		if net != null and net.state == NetClient.State.IN_WORLD:
			net.send_staff_mute(entity, length))
	staff_window.kick_requested.connect(func(entity: int) -> void:
		if net != null and net.state == NetClient.State.IN_WORLD:
			net.send_staff_kick(entity))
	staff_window.teleport_requested.connect(func(entity: int) -> void:
		if net != null and net.state == NetClient.State.IN_WORLD:
			net.send_staff_teleport(entity))
	staff_window.view_items_requested.connect(func(entity: int) -> void:
		if net != null and net.state == NetClient.State.IN_WORLD:
			net.send_staff_view_items(entity))
	quest_complete_box.name = "QuestComplete"
	$Hud.add_child(quest_complete_box)
	quest_complete_box.place_at_top(80.0)
	sounds.name = "Sounds"
	add_child(sounds)
	settings_button.name = "Settings"
	settings_button.text = "Settings"
	settings_button.toggle_mode = true
	settings_button.focus_mode = Control.FOCUS_NONE
	settings_button.toggled.connect(func(on: bool) -> void: settings_panel.visible = on)
	$Hud.add_child(settings_button)
	settings_panel.name = "SettingsPanel"
	settings_panel.visibility_changed.connect(func() -> void:
		settings_button.set_pressed_no_signal(settings_panel.visible))
	$Hud.add_child(settings_panel)
	settings_panel.bind(Sound.settings)
	_place_top_buttons()


## Connects to the world with these options. join_ticket is the API's ticket for options.server_url
## (platform session); without one it's a dev ticket for options.name.
func start(opts: LaunchOptions, client: NetClient, join_ticket: String = "") -> void:
	options = opts
	net = client
	ticket = join_ticket if join_ticket != "" else LaunchOptions.dev_ticket(opts.name, opts.dev_role, opts.dev_look)
	net.sim_latency_ms = opts.lag_ms
	_entities.attach(net)
	_ground.attach(net, ItemCatalog.shared())
	net.bank_opened.connect(bank.apply_opened)
	net.bank_changed.connect(bank.apply_changed)
	net.bank_closed.connect(bank.close)
	_entities.self_spawned.connect(_on_self_spawned)
	net.welcomed.connect(_on_welcomed)
	net.path_stopped.connect(_on_path_stopped)
	net.kicked.connect(_on_kicked)
	net.chat_received.connect(_on_chat)
	net.system_message_received.connect(_on_system_message)
	net.skills_received.connect(_on_skills)
	net.quests_received.connect(_on_quests)
	net.quest_changed.connect(_on_quest_changed)
	net.quest_completed.connect(_on_quest_completed)
	net.quest_message.connect(_on_quest_message)
	net.xp_gained.connect(_on_xp_gained)
	net.levelled_up.connect(_on_level_up)
	net.inventory_changed.connect(items.apply_inventory)
	net.equipment_changed.connect(items.apply_equipment)
	net.item_refused.connect(func(m: Proto.ItemRefused) -> void:
		_chat.add_system(ChatLog.item_refused_text(m, ItemCatalog.shared())))
	net.gather_message.connect(_on_gather_message)
	net.make_menu.connect(func(m: Proto.MakeMenu) -> void:
		make_dialog.open(m, RecipeCatalog.shared(), ItemCatalog.shared(), skills))
	net.make_started.connect(_on_make_started)
	net.make_stopped.connect(func(m: Proto.MakeStopped) -> void:
		var v := _entities.view(m.entity)
		if v != null:
			v.set_gathering(false, Vector3.ZERO))
	net.make_message.connect(_on_make_message)
	net.ate.connect(func(m: Proto.Ate) -> void: _chat.add_info(ChatLog.ate_text(m, ItemCatalog.shared())))
	net.drank.connect(func(m: Proto.Drank) -> void: _chat.add_info(ChatLog.drank_text(m, ItemCatalog.shared())))
	net.boosts.connect(func(m: Proto.Boosts) -> void:
		skills.set_boosts(m.boosts)
		_draw_boosts())
	net.boost_message.connect(func(m: Proto.BoostMessage) -> void: _chat.add_info(ChatLog.boost_text(m, skills.names)))
	net.own_hp.connect(_on_own_hp)
	net.stance_changed.connect(func(m: Proto.StanceChanged) -> void: _combat_panel.set_stance(m.stance))
	net.auto_retaliate_changed.connect(func(m: Proto.AutoRetaliateChanged) -> void: _combat_panel.set_retaliate(m.on))
	net.combat_level_changed.connect(_on_combat_level)
	net.entity_entered.connect(_on_entity_entered)
	net.died.connect(_on_died)
	net.respawned.connect(_on_respawned)
	net.combat_message.connect(func(m: Proto.CombatMessage) -> void: _chat.add_system(ChatLog.combat_text(m.note)))
	net.ranged_message.connect(func(m: Proto.RangedMessage) -> void:
		_chat.add_system(ChatLog.ranged_text(m, items.equipment_ids[Proto.EquipSlot.MAIN_HAND], ItemCatalog.shared())))
	net.kit_added.connect(func(m: Proto.KitAdded) -> void:
		_chat.add_notice(ChatLog.kit_added_text(m.items, ItemCatalog.shared())))
	net.rare_drop.connect(func(m: Proto.RareDrop) -> void:
		_chat.add_notice(ChatLog.rare_drop_text(m.item_id, m.qty, ItemCatalog.shared())))
	net.creature_call.connect(func(m: Proto.CreatureCall) -> void:
		var c := _entities.creature_view(m.entity)
		if c != null:
			_chat.add_system(ChatLog.creature_call_text(c.creature_id, CreatureCatalog.shared())))
	net.abilities.connect(ability_bar.set_keys)
	net.ability_used.connect(_on_ability_used)
	net.rooted.connect(_on_rooted)
	net.ability_message.connect(func(m: Proto.AbilityMessage) -> void: _chat.add_system(ChatLog.ability_text(m.note)))
	net.hunt_state.connect(_on_hunt_state)
	net.hunt_message.connect(func(m: Proto.HuntMessage) -> void:
		var text := ChatLog.hunt_text(m, CreatureCatalog.shared())
		if m.note == Proto.HuntNote.COMPLETED:
			_chat.add_notice(text)
		else:
			_chat.add_system(text))
	ground_shapes.attach(net)
	net.own_role.connect(func(role: Proto.Role) -> void: own_role = role)
	net.staff_panel.connect(staff_window.open)
	net.staff_items.connect(func(m: Proto.StaffItems) -> void: staff_items_window.open(m, ItemCatalog.shared()))
	net.staff_result.connect(func(m: Proto.StaffResult) -> void: _chat.add_system(ChatLog.staff_result_text(m)))
	net.mute_state.connect(func(m: Proto.MuteState) -> void: _chat.add_system(ChatLog.mute_text(m)))
	net.report_result.connect(func(m: Proto.ReportResult) -> void:
		if m.outcome == Proto.ReportOutcome.SENT:
			_chat.add_info(ChatLog.report_result_text(m)) # not a warning
		else:
			_chat.add_system(ChatLog.report_result_text(m)))
	net.dialogue.connect(_on_dialogue)
	net.dialogue_closed.connect(close_dialogue)
	net.dialogue_message.connect(func(m: Proto.DialogueMessage) -> void:
		_chat.add_system(ChatLog.dialogue_text(m, ItemCatalog.shared())))
	_chat.submitted.connect(_on_chat_submitted)
	_chat.name_clicked.connect(open_report)
	net.disconnected.connect(_on_disconnected)
	_log_out.visible = opts.use_platform
	_log_out.pressed.connect(func() -> void:
		_log_out.disabled = true
		log_out_requested.emit())
	_characters.visible = opts.use_platform
	_characters.pressed.connect(func() -> void:
		_characters.disabled = true
		leave_requested.emit())
	_place_top_buttons()
	sounds.attach(net, _entities, _camera.camera, Sound)
	_demo_timer = DEMO_MIN_S
	_connect()


func _exit_tree() -> void:
	if net != null:
		net.close()


func _connect() -> void:
	_overlay.visible = false
	_status.text = "Connecting to %s as %s…" % [options.server_url, options.name]
	_status.visible = true
	net.connect_to_world(options.server_url, ticket)


## Connects again with a new ticket from the API (after rejoin_requested).
func reconnect_with(url: String, join_ticket: String) -> void:
	options.server_url = url
	ticket = join_ticket
	_connect()


## Shows why a rejoin failed, with a way back to the world list.
func show_rejoin_failed(message: String) -> void:
	_show_overlay(message, "Choose a world", func() -> void: ticket_refused.emit(message))


## Reconnect: a dev ticket can be used again, but a join ticket can't, so with a platform session
## main fetches a new one first.
func _reconnect() -> void:
	if options.use_platform:
		_status.text = "Reconnecting…"
		_status.visible = true
		_overlay.visible = false
		rejoin_requested.emit()
	else:
		_connect()


func _on_welcomed(w: Proto.Welcome) -> void:
	# The server sends every item straight after welcome.
	items.clear()
	bank.close()
	_status.visible = false
	_marker.clear()
	_click_tick = -INF
	# A new connection starts with no boosts (they end on logging out).
	skills.tick_hz = w.tick_hz
	ability_bar.tick_hz = w.tick_hz
	cancel_dash_aim()
	close_dialogue()
	var none: Array[Proto.Boost] = []
	skills.set_boosts(none)
	_draw_boosts()
	if w.region != _region_id:
		_load_region(w.region)


func _load_region(id: String) -> void:
	if _region != null:
		_region.queue_free()
		_region = null
	_region_id = id
	var path := REGION_PATH % id
	if not ResourceLoader.exists(path):
		_show_overlay("This client doesn't have region \"%s\". Please refresh the page." % id, "", Callable())
		return
	var scene: PackedScene = load(path)
	_region = scene.instantiate()
	add_child(_region)
	move_child(_region, 0)
	sounds.set_ambient(SoundMap.ambient_for(id))


## Puts the Settings button at the top right, left of Characters and Log out when they show, and
## its window under it.
func _place_top_buttons() -> void:
	var right := -10.0
	for b: Button in [_log_out, _characters]:
		if b.visible:
			right = minf(right, b.offset_left - 8.0)
	settings_button.anchor_left = 1.0
	settings_button.anchor_right = 1.0
	settings_button.offset_right = right
	settings_button.offset_left = right - 90.0
	settings_button.offset_top = 8.0
	settings_button.offset_bottom = 38.0
	settings_panel.anchor_left = 1.0
	settings_panel.anchor_right = 1.0
	settings_panel.offset_right = right
	settings_panel.offset_left = right - settings_panel.custom_minimum_size.x
	settings_panel.offset_top = 44.0
	settings_panel.grow_horizontal = Control.GROW_DIRECTION_BEGIN


func _on_self_spawned(view: PlayerView) -> void:
	_camera.follow(view)


func _on_path_stopped(m: Proto.PathStopped) -> void:
	if m.entity == net.entity_id and float(m.tick) >= floorf(_click_tick):
		_marker.clear()


## A chat line: in the chat box, and over the speaker's head if they're in view.
func _on_chat(m: Proto.Chat) -> void:
	_chat.add_chat(m.name, m.text, m.role, m.entity == net.entity_id, m.entity)
	var speaker := _entities.view(m.entity)
	if speaker != null:
		speaker.say(m.text)


func _on_system_message(m: Proto.SystemMessage) -> void:
	_chat.add_system(ChatLog.system_text(m.key, m.seconds))


func _on_skills(m: Proto.Skills) -> void:
	skills.set_all(m.xp)


## XP from the server: the skills panel updates, and a drop shows how much.
func _on_xp_gained(m: Proto.XPGained) -> void:
	skills.set_xp(m.skill, m.xp)
	if m.skill < skills.count():
		_xp_drops.add_drop(skills.names[m.skill], m.amount)


func _on_level_up(m: Proto.LevelUp) -> void:
	if m.skill < skills.count():
		_chat.add_notice(ChatLog.level_up_text(skills.names[m.skill], m.level))


## Opens or closes the skills panel (the Skills button in the HUD's tab bar).
func toggle_skills(on: bool) -> void:
	_skills_tab.button_pressed = on


func skills_panel() -> SkillsPanel:
	return _skills_panel


func xp_drops() -> XPDrops:
	return _xp_drops


func chat_box() -> ChatBox:
	return _chat


func _on_chat_submitted(text: String) -> void:
	if net != null and net.state == NetClient.State.IN_WORLD:
		net.send_chat(text)


## An item panel asked for an action ("equip", "drop" or "remove", or "deposit_5" and so on while
## banking): send it. The panels redraw when the server's answer arrives.
func _on_item_action(container: Proto.ItemContainer, slot: int, item_id: String, option: String) -> void:
	if net == null or net.state != NetClient.State.IN_WORLD:
		return
	if option.begins_with("deposit_"):
		net.send_bank_deposit(slot, item_id, _bank_panel.amount_for(option))
		return
	if use_item != "":
		# Using one item on another: nothing does anything with that yet.
		var used := use_item
		cancel_use()
		if container == Proto.ItemContainer.INVENTORY and not (slot == use_slot and item_id == used):
			_chat.add_info(ChatLog.NOTHING_HAPPENS)
		return
	var opt: Proto.ItemOption
	match option:
		"use":
			begin_use(slot, item_id)
			return
		"equip":
			opt = Proto.ItemOption.EQUIP
		"drop":
			opt = Proto.ItemOption.DROP
		"remove":
			opt = Proto.ItemOption.REMOVE
		"eat":
			opt = Proto.ItemOption.EAT
		"drink":
			opt = Proto.ItemOption.DRINK
		_:
			return
	net.send_item_action(container, slot, item_id, opt)


func _on_withdraw(slot: int, item_id: String, amount: int) -> void:
	if net != null and net.state == NetClient.State.IN_WORLD:
		net.send_bank_withdraw(slot, item_id, amount)


func _on_deposit_all(container: Proto.ItemContainer) -> void:
	if net != null and net.state == NetClient.State.IN_WORLD:
		net.send_bank_deposit_all(container)


## The bank opened: show it beside the inventory, and make inventory clicks deposit.
func _on_bank_opened() -> void:
	_bank_panel.visible = true
	_inventory_tab.button_pressed = true
	_inventory.banking = _bank_panel


func _on_bank_closed() -> void:
	_bank_panel.visible = false
	_inventory.banking = null


func bank_panel() -> BankPanel:
	return _bank_panel


func ground_items() -> GroundItems:
	return _ground


func _on_item_move(from: int, to: int) -> void:
	if net != null and net.state == NetClient.State.IN_WORLD:
		net.send_item_move(from, to)


## The Inventory, Equipment and Skills buttons: one panel at a time, and pressing the open one
## closes it.
func _on_tab_toggled(on: bool, tab: Button) -> void:
	if on:
		for other: Button in [_inventory_tab, _equipment_tab, _skills_tab, _combat_tab, _quests_tab]:
			if other != tab:
				other.set_pressed_no_signal(false)
	_inventory.visible = _inventory_tab.button_pressed
	_equipment.visible = _equipment_tab.button_pressed
	_skills_panel.visible = _skills_tab.button_pressed
	_combat_panel.visible = _combat_tab.button_pressed
	_quest_panel.visible = _quests_tab.button_pressed


## Every mouse motion comes here first: until _unhandled_input hears it too, the mouse is taken to
## be over a panel. A touch has no hover, so it hides the label.
func _input(event: InputEvent) -> void:
	var motion := event as InputEventMouseMotion
	if motion != null:
		_hover_at = motion.position
		_hover_in_world = false
		_hover_moved = motion.device != InputEvent.DEVICE_ID_EMULATION
		if not _hover_moved:
			hover_label.hide_label()
	elif event is InputEventScreenTouch or event is InputEventScreenDrag:
		_hover_in_world = false
		_hover_moved = false
		hover_label.hide_label()


func _notification(what: int) -> void:
	if what == NOTIFICATION_WM_MOUSE_EXIT:
		_hover_in_world = false
		hover_label.hide_label()


func _unhandled_input(event: InputEvent) -> void:
	var key := event as InputEventKey
	if key != null:
		_on_key(key)
		return
	var motion := event as InputEventMouseMotion
	if motion != null:
		# No panel took it, so the mouse is over the world (a touch never counts).
		_hover_in_world = motion.device != InputEvent.DEVICE_ID_EMULATION
		return
	var button := event as InputEventMouseButton
	if button == null or not button.pressed:
		return
	if button.button_index != MOUSE_BUTTON_LEFT and button.button_index != MOUSE_BUTTON_RIGHT:
		return
	if button.device == InputEvent.DEVICE_ID_EMULATION:
		# Made up by Godot from a touch on the world: the touch itself goes to TouchGestures,
		# which decides whether it was a tap, a hold or a drag.
		return
	if world_click(button.position, button.button_index == MOUSE_BUTTON_RIGHT):
		get_viewport().set_input_as_handled()


## A click on the world at (screen pixels), from the mouse or a touch (a tap is a left click, a
## hold a right click). True if it was used.
func world_click(at: Vector2, right: bool) -> bool:
	if not right and ContextMenu.any_open(get_tree()):
		# A left click outside an open right-click menu only closes it: no walk, no attack.
		return true
	make_dialog.close_dialog()
	hover_label.hide_label()
	_hover_moved = true # look again next frame: the click may have changed what's there
	var p := pick(at)
	if aiming_dash:
		# The click (or tap) after picking Dash says where to dash; a right click cancels it.
		cancel_dash_aim()
		if p != null and not right:
			dash_towards(p.point)
		return true
	if p == null and (not right or use_item != ""):
		cancel_use()
		return false
	if not right:
		left_click(p)
		return true
	# A right click after Use cancels it; otherwise it opens the menu of everything under the mouse.
	if use_item != "":
		cancel_use()
	else:
		open_world_menu(pick_all(at), at)
	return true


## What's under a screen point (the topmost thing, what a left click acts on), or null if the ray
## hits nothing.
func pick(screen_point: Vector2) -> Picked:
	var hits := _pick_hits(screen_point, 1)
	if hits.is_empty():
		return null
	var p := picked_from(hits[0])
	if p.player == 0:
		return p
	# Other players have nothing to left-click: the click goes through them to what's behind.
	for hit: Dictionary in _pick_hits(screen_point, WorldMenu.MAX_THINGS + 1):
		p = picked_from(hit)
		if p.player == 0:
			return p
	return null


## Everything under a screen point, nearest first: each thing the ray passes through (ground items,
## creatures, NPCs, resource nodes, stations), ending with what stops it (the ground, a prop or a
## Stash Cave), if it reaches one within WorldMenu.MAX_THINGS + 1 hits. Empty if it hits nothing.
func pick_all(screen_point: Vector2) -> Array[Picked]:
	var out: Array[Picked] = []
	for hit: Dictionary in _pick_hits(screen_point, WorldMenu.MAX_THINGS + 1):
		out.append(picked_from(hit))
	return out


## A ray hit ({position, collider}) sorted into a Picked.
func picked_from(hit: Dictionary) -> Picked:
	var collider: Object = hit["collider"]
	var p := Picked.new()
	p.point = hit["position"]
	p.ground_item = GroundItems.from_collider(collider)
	p.node = ResourceNodeView.entity_of(collider)
	p.player = PlayerView.entity_of(collider)
	if p.player != 0:
		p.node = 0
	elif CreatureView.is_creature(collider):
		p.creature = p.node
		p.node = 0
	elif NpcView.is_npc(collider):
		p.npc = p.node
		p.node = 0
	var station := _station_of(collider)
	var kind := RecipeCatalog.shared().kind_of(station.station_id) if station != null else -1
	if kind >= 0:
		p.station_kind = kind
		p.station = station.index_in(_region)
	p.bank = _bank_index(collider)
	return p


## Keys 1-4 use the abilities; Escape stops aiming a dash. While the dialogue box is open, 1-4
## answer, Space continues and Escape closes it instead. A focused chat box gets keys first, so
## typing never uses one.
func _on_key(key: InputEventKey) -> void:
	if not key.pressed or key.echo:
		return
	if dialogue_box.handle_key(key.keycode):
		get_viewport().set_input_as_handled()
		return
	var n := -1
	match key.keycode:
		KEY_1, KEY_KP_1:
			n = 1
		KEY_2, KEY_KP_2:
			n = 2
		KEY_3, KEY_KP_3:
			n = 3
		KEY_4, KEY_KP_4:
			n = 4
		KEY_ESCAPE:
			if aiming_dash:
				cancel_dash_aim()
				get_viewport().set_input_as_handled()
			return
	if n < 0:
		return
	use_ability_key(n, false)
	get_viewport().set_input_as_handled()


## Uses ability key 1-4 (from_bar: a click or tap on the bar, so the mouse isn't over the world). The
## server checks everything and answers.
## - 1, Dash: towards the ground under the mouse, or, from the bar, wherever you click or tap next.
## - 2, the utility (Leap): at the creature under the mouse, or else the one you're attacking.
## - 3, Brace, and 4, your weapon's special: no aim needed.
func use_ability_key(key: int, from_bar: bool) -> void:
	if net == null or net.state != NetClient.State.IN_WORLD:
		return
	match key:
		1:
			var p: Picked = null if from_bar or not _hover_in_world else pick(_hover_at)
			if p == null:
				begin_dash_aim()
			else:
				dash_towards(p.point)
		2:
			var target := 0
			if not from_bar and _hover_in_world:
				var p := pick(_hover_at)
				if p != null:
					target = p.creature
			net.send_use_ability(2, target, Vector3i.ZERO)
		3, 4:
			net.send_use_ability(key, 0, Vector3i.ZERO)


## Asks to dash towards a ground point.
func dash_towards(point: Vector3) -> void:
	if net == null or net.state != NetClient.State.IN_WORLD:
		return
	var me := _entities.self_view
	if me != null:
		me.face_point(point)
	net.send_use_ability(1, 0, Vector3i((point * 100.0).round()))


func begin_dash_aim() -> void:
	aiming_dash = true
	_aim_label.visible = true


func cancel_dash_aim() -> void:
	aiming_dash = false
	_aim_label.visible = false


## Someone in view used an ability: a ring at their feet while it lasts.
func _on_ability_used(m: Proto.AbilityUsed) -> void:
	var v := _entities.view(m.entity)
	if v == null:
		return
	var hz := maxi(ability_bar.tick_hz, 1)
	v.show_ability(m.ability, (float(m.until_tick + 1) - _now_tick()) / hz)
	if m.entity == net.entity_id and (m.ability == "dash" or m.ability == "leap"):
		_marker.clear()


## A creature in view was bound: a ring at its feet until it's free.
func _on_rooted(m: Proto.Rooted) -> void:
	var c := _entities.creature_view(m.entity)
	if c == null:
		return
	var hz := maxi(ability_bar.tick_hz, 1)
	c.show_root((float(m.until_tick + 1) - _now_tick()) / hz)


## What a left click on p does now (after Use on an item, it uses that item on p).
func left_click_action(p: Picked) -> LeftClick:
	if use_item != "":
		if p.station >= 0:
			return LeftClick.USE_ITEM_ON_STATION
		if p.creature != 0 or p.npc != 0 or p.node != 0:
			return LeftClick.USE_ITEM_ON_OTHER
		if p.ground_item != null or p.bank >= 0:
			return LeftClick.USE_ITEM_ON_NOTHING
		var me := _entities.self_view
		if me != null and p.point.distance_to(me.global_position) <= USE_HERE_M:
			return LeftClick.USE_ITEM_HERE
		return LeftClick.WALK
	return action_of(p)


## What p's own action is, Use aside: what a left click on it does with nothing in hand, and the
## first entry it adds to the right-click menu. WALK for plain ground.
func action_of(p: Picked) -> LeftClick:
	if p.creature != 0:
		return LeftClick.ATTACK
	if p.npc != 0:
		return LeftClick.TALK
	if p.ground_item != null:
		return LeftClick.TAKE
	if p.node != 0:
		return LeftClick.GATHER
	if p.station >= 0:
		return LeftClick.USE_STATION
	if p.bank >= 0:
		return LeftClick.OPEN_BANK
	return LeftClick.WALK


## The words for what a left click on p does: its action's entry in the right-click menu ("Chop Fern
## tree", "Attack Small raptor (level 6)"), or "Use Bones on Workbench" after Use. "" for plain
## ground, or something that has gone out of view.
func left_click_label(p: Picked) -> String:
	var action := left_click_action(p)
	match action:
		LeftClick.USE_ITEM_HERE:
			return "Use %s here" % ItemCatalog.shared().name_of(use_item)
		LeftClick.USE_ITEM_ON_STATION, LeftClick.USE_ITEM_ON_OTHER, LeftClick.USE_ITEM_ON_NOTHING:
			var target := _name_of(p)
			if target == "":
				return ""
			return "Use %s on %s" % [ItemCatalog.shared().name_of(use_item), target]
	return action_label(p)


## The words for p's own action (action_of), the first option of its catalog's menu labels: "Take
## Hides", "Talk-to Grug", "Use Stash Cave". "" for plain ground, or something gone out of view.
func action_label(p: Picked) -> String:
	match action_of(p):
		LeftClick.ATTACK:
			var c := _entities.creature_view(p.creature)
			return CreatureCatalog.shared().menu_labels(c.creature_id)[0] if c != null else ""
		LeftClick.TALK:
			var n := _entities.npc_view(p.npc)
			return NpcCatalog.shared().menu_labels(n.npc_id)[0] if n != null else ""
		LeftClick.TAKE:
			return ground_menu_labels(p.ground_item)[0] if is_instance_valid(p.ground_item) else ""
		LeftClick.GATHER:
			var n := _entities.node_view(p.node)
			return NodeCatalog.shared().menu_labels(n.node_id)[0] if n != null else ""
		LeftClick.USE_STATION:
			return RecipeCatalog.shared().station_menu_labels(p.station_kind)[0]
		LeftClick.OPEN_BANK:
			return "Use %s" % BankMarker.NAME
	return ""


## The words for examining p ("Examine Hides"), or "" if it has no examine text (plain ground, a
## Stash Cave) or has gone out of view.
func examine_label(p: Picked) -> String:
	if action_of(p) == LeftClick.OPEN_BANK:
		return ""
	var n := _name_of(p)
	return "" if n == "" else "Examine %s" % n


## The plain name of what p is ("Small raptor", "Workbench"), or "".
func _name_of(p: Picked) -> String:
	if p.station >= 0:
		return RecipeCatalog.shared().station_name(p.station_kind)
	if p.creature != 0:
		var c := _entities.creature_view(p.creature)
		return CreatureCatalog.shared().name_of(c.creature_id) if c != null else ""
	if p.npc != 0:
		var n := _entities.npc_view(p.npc)
		return NpcCatalog.shared().name_of(n.npc_id) if n != null else ""
	if p.ground_item != null:
		return ItemCatalog.shared().name_of(p.ground_item.item_id) if is_instance_valid(p.ground_item) else ""
	if p.node != 0:
		var n := _entities.node_view(p.node)
		return NodeCatalog.shared().name_of(n.node_id) if n != null else ""
	if p.bank >= 0:
		return BankMarker.NAME
	return ""


## Does what a left click on p does (left_click_action says what).
func left_click(p: Picked) -> void:
	var slot := use_slot
	var used := use_item
	var action := left_click_action(p)
	cancel_use()
	match action:
		LeftClick.USE_ITEM_ON_STATION:
			use_station(p.station_kind, p.station, p.point, slot, used)
		LeftClick.USE_ITEM_ON_OTHER:
			use_item_on(slot, used, p.creature if p.creature != 0 else (p.npc if p.npc != 0 else p.node))
		LeftClick.USE_ITEM_HERE:
			use_item_on(slot, used, 0)
		LeftClick.USE_ITEM_ON_NOTHING:
			_chat.add_info(ChatLog.NOTHING_HAPPENS)
		_:
			act_on(p)


## Does p's own action (action_of): sends its intent, or walks there if it's plain ground.
func act_on(p: Picked) -> void:
	match action_of(p):
		LeftClick.ATTACK:
			choose_creature_option(p.creature, CREATURE_ATTACK)
		LeftClick.TALK:
			choose_npc_option(p.npc, NPC_TALK)
		LeftClick.TAKE:
			if is_instance_valid(p.ground_item):
				take_ground_item(p.ground_item)
		LeftClick.GATHER:
			choose_node_option(p.node, NODE_GATHER)
		LeftClick.USE_STATION:
			use_station(p.station_kind, p.station, p.point)
		LeftClick.OPEN_BANK:
			use_bank(p.bank, p.point)
		_:
			click_ground(p.point)


## Shows p's examine text in chat (the server isn't asked).
func examine(p: Picked) -> void:
	if p.station >= 0:
		choose_station_option(p.station_kind, p.station, STATION_EXAMINE)
	elif p.creature != 0:
		choose_creature_option(p.creature, CREATURE_EXAMINE)
	elif p.npc != 0:
		choose_npc_option(p.npc, NPC_EXAMINE)
	elif p.ground_item != null:
		if is_instance_valid(p.ground_item):
			_chat.add_info(ItemCatalog.shared().examine_of(p.ground_item.item_id))
	elif p.node != 0:
		choose_node_option(p.node, NODE_EXAMINE)


## The right-click menu's entries for what pick_all found (nearest first): every thing's action and
## examine, by name, and Walk here to the point where the ray stopped (WorldMenu.arrange orders them).
func world_menu_entries(picks: Array[Picked]) -> Array[WorldMenu.Entry]:
	var things: Array[WorldMenu.Thing] = []
	for p: Picked in picks:
		var action := action_label(p)
		var examine_text := examine_label(p)
		var staff_text := staff_label(p)
		var report_text := report_label(p)
		if action != "" or examine_text != "" or staff_text != "" or report_text != "":
			things.append(WorldMenu.Thing.new(action, examine_text, p, staff_text, report_text))
	# Walk here goes where the ray stopped at the moment of the right click, not wherever the mouse
	# is when it's picked. With nothing under the mouse it's still there, and does what a left click
	# there would: nothing.
	var walk := Picked.new()
	if picks.is_empty():
		walk.nothing = true
	else:
		walk.point = picks[picks.size() - 1].point
	return WorldMenu.arrange(things, walk)


## Opens the right-click menu at a screen point for what pick_all found there. With nothing there
## (plain ground, or even the sky) it still opens, with Walk here and Cancel.
func open_world_menu(picks: Array[Picked], at: Vector2) -> void:
	world_menu.show_entries(world_menu_entries(picks), at)


## Does a right-click menu entry.
func choose_world_entry(e: WorldMenu.Entry) -> void:
	var p := e.target as Picked
	if p == null:
		return
	match e.kind:
		WorldMenu.Kind.ACTION:
			act_on(p)
		WorldMenu.Kind.WALK:
			if not p.nothing:
				click_ground(p.point)
		WorldMenu.Kind.EXAMINE:
			examine(p)
		WorldMenu.Kind.STAFF:
			open_staff_menu(p.player)
		WorldMenu.Kind.REPORT:
			var v := _entities.view(p.player)
			if v != null:
				open_report(p.player, v.player_name)


## Whether you're staff (moderator or above), as your join ticket said: whether to offer the Staff
## menu. The server checks your fresh role for every staff action.
func is_staff() -> bool:
	return own_role >= Proto.Role.MODERATOR


## "Staff menu Grok" for another player under the mouse, if you're staff; "" otherwise.
func staff_label(p: Picked) -> String:
	if p.player == 0 or not is_staff():
		return ""
	var v := _entities.view(p.player)
	return "Staff menu %s" % v.player_name if v != null and not v.is_self else ""


## "Report Grok" for another player under the mouse (anyone may report); "" otherwise.
func report_label(p: Picked) -> String:
	if p.player == 0:
		return ""
	var v := _entities.view(p.player)
	return "Report %s" % v.player_name if v != null and not v.is_self else ""


## Opens the report window for a player (entity 0 if not in view). Never for yourself: the server
## refuses that too.
func open_report(entity: int, who: String) -> void:
	if who == "" or (net != null and entity != 0 and entity == net.entity_id):
		return
	report_window.open(entity, who)


## Asks the server for a player's staff menu: it answers with staff_panel (the window opens) or
## staff_result (refused).
func open_staff_menu(entity: int) -> void:
	if net != null and net.state == NetClient.State.IN_WORLD and entity != 0:
		net.send_staff_open(entity)


## What the hover label says for p: "" (hidden) when there's nothing to left-click, or while a
## right-click menu or the make-X dialogue is open.
func hover_text(p: Picked) -> String:
	if p == null or make_dialog.visible or ContextMenu.any_open(get_tree()):
		return ""
	if net == null or net.state != NetClient.State.IN_WORLD:
		return ""
	if aiming_dash:
		return "Dash here"
	return left_click_label(p)


## Keeps the hover label up to date: one raycast at most per frame, and only when the mouse moved,
## the camera moved, or HOVER_REFRESH_S has passed (something may have walked under it).
func _update_hover(delta: float) -> void:
	var in_world := net != null and net.state == NetClient.State.IN_WORLD
	if not in_world or not _hover_in_world or make_dialog.visible or ContextMenu.any_open(get_tree()):
		hover_label.hide_label()
		return
	_hover_timer -= delta
	var cam := _camera.camera.global_transform
	if not _hover_moved and _hover_timer > 0.0 and cam == _hover_camera:
		hover_label.follow(_hover_at)
		return
	_hover_moved = false
	_hover_timer = HOVER_REFRESH_S
	_hover_camera = cam
	hover_looks += 1
	hover_label.show_text(hover_text(pick(_hover_at)), _hover_at)


## Raycasts from the camera through a screen point: up to max_hits hits (position, collider, rid),
## nearest first. The ray goes on through things you can click (see_through) and stops at anything
## else, so nothing behind the ground or a wall is listed.
func _pick_hits(screen_point: Vector2, max_hits: int) -> Array[Dictionary]:
	var cam := _camera.camera
	var from := cam.project_ray_origin(screen_point)
	var to := from + cam.project_ray_normal(screen_point) * CLICK_RAY_M
	var query := PhysicsRayQueryParameters3D.create(from, to)
	var space := get_world_3d().direct_space_state
	var exclude: Array[RID] = []
	var hits: Array[Dictionary] = []
	while hits.size() < max_hits:
		query.exclude = exclude
		var hit := space.intersect_ray(query)
		if hit.is_empty():
			break
		hits.append(hit)
		var collider: Object = hit["collider"]
		if not see_through(collider):
			break
		var rid: RID = hit["rid"]
		exclude.append(rid)
	return hits


## Whether a click ray carries on past this collider: an item on the ground, or a click shape (the
## node layer: creatures, NPCs, resource nodes and stations). The ground, props and Stash Caves
## stop it.
static func see_through(collider: Object) -> bool:
	if GroundItems.from_collider(collider) != null:
		return true
	var body := collider as CollisionObject3D
	return body != null and body.get_collision_layer_value(ResourceNodeView.CLICK_LAYER)


## The first ground point straight down a ray (props and terrain only, not node click shapes).
func _ray(from: Vector3, to: Vector3) -> Variant:
	var query := PhysicsRayQueryParameters3D.create(from, to, 1)
	var hit := get_world_3d().direct_space_state.intersect_ray(query)
	if hit.is_empty():
		return null
	var point: Vector3 = hit["position"]
	return point


## Which bank (its number in the region, as bank_open names it) a collider belongs to, or -1.
func _bank_index(collider: Object) -> int:
	var node := collider as Node
	if node == null or _region == null:
		return -1
	var marker := BankMarker.owning(node, _region)
	return BankMarker.all_in(_region).find(marker) if marker != null else -1


## The station a collider belongs to, or null.
func _station_of(collider: Object) -> StationMarker:
	var node := collider as Node
	if node == null or _region == null:
		return null
	return StationMarker.owning(node, _region)


## The stations of one Proto.StationKind in this region, in the order station_use numbers them.
func _stations(kind: int) -> Array[StationMarker]:
	if _region == null:
		return [] as Array[StationMarker]
	return StationMarker.all_in(_region, RecipeCatalog.shared().station_id(kind))


## Asks to use station `index` of a kind (with the inventory item in slot, if item_id is set): the
## server walks you there and sends make_menu.
func use_station(kind: int, index: int, point: Vector3, slot: int = 0, item_id: String = "") -> void:
	cancel_use()
	if net == null or net.state != NetClient.State.IN_WORLD:
		return
	_marker.clear()
	var me := _entities.self_view
	if me != null:
		me.face_point(point)
	net.send_station_use(kind as Proto.StationKind, index, slot, item_id)


func choose_station_option(kind: int, index: int, option: int) -> void:
	var stations := _stations(kind)
	if index < 0 or index >= stations.size():
		return
	match option:
		STATION_USE:
			use_station(kind, index, stations[index].global_position)
		STATION_EXAMINE:
			_chat.add_info(RecipeCatalog.shared().station_examine(kind))


## Uses an inventory item on an entity in view (an NPC, creature or resource node), or on the ground
## where you stand (target 0). The server walks you over and says what happens.
func use_item_on(slot: int, item_id: String, target: int) -> void:
	if net == null or net.state != NetClient.State.IN_WORLD:
		return
	net.send_item_use_on(slot, item_id, target)
	if target == 0:
		_marker.clear()


## A skill's name from its id ("lumberjacking" -> "Lumberjacking"), or the id if this client doesn't
## know it.
func skill_name(id: String) -> String:
	var i := skills.ids.find(id) if skills != null else -1
	return skills.names[i] if i >= 0 else id


## The quest journal (tests).
func quest_panel() -> QuestPanel:
	return _quest_panel


## Opens or closes the quest journal (the Quests button in the HUD's tab bar).
func toggle_quests(on: bool) -> void:
	_quests_tab.button_pressed = on


func _on_quests(m: Proto.Quests) -> void:
	quests.set_all(m.quests, m.quest_points)


func _on_quest_changed(m: Proto.QuestChanged) -> void:
	if quests.set_quest(m.quest) and m.quest.stage != PlayerQuests.DONE:
		_chat.add_notice("You've started a new quest: %s." % quests.catalog.name_of(m.quest.quest_id))


func _on_quest_completed(m: Proto.QuestComplete) -> void:
	quests.set_points(m.quest_points)
	var id := m.quest_id
	var quest_name := quests.catalog.name_of(id)
	quest_complete_box.show_quest(quest_name, quests.catalog.reward_lines(id, skill_name, ItemCatalog.shared()), m.bank, m.ground)
	_chat.add_notice("Quest complete: %s! Quest points: %d." % [quest_name, m.quest_points])
	if m.ground:
		_chat.add_system(QuestCompleteBox.GROUND_NOTE)
	elif m.bank:
		_chat.add_system(QuestCompleteBox.BANK_NOTE)


## Something quest-related didn't happen: a used item nobody wanted (a plain line), or a quest
## dialogue couldn't start, and why (in the system colour, as dialogue's own refusals are).
func _on_quest_message(m: Proto.QuestMessage) -> void:
	var text := ChatLog.quest_text(m, quests.catalog, skill_name)
	if m.note == Proto.QuestNote.NOTHING_HAPPENS:
		_chat.add_info(text)
	else:
		_chat.add_system(text)


## "Use" on an inventory item: the next click uses it on something.
func begin_use(slot: int, item_id: String) -> void:
	use_slot = slot
	use_item = item_id
	_use_label.text = "Use %s on…" % ItemCatalog.shared().name_of(item_id)
	_use_label.visible = true


func cancel_use() -> void:
	use_slot = -1
	use_item = ""
	_use_label.visible = false


func _on_make_started(m: Proto.MakeStarted) -> void:
	var v := _entities.view(m.entity)
	if v == null or _region == null:
		return
	var stations := _stations(m.station)
	var at := stations[m.index].global_position if m.index < stations.size() else v.position
	v.set_gathering(true, at)


## Cooking (or burning) one is news; anything that stopped you is red.
func _on_make_message(m: Proto.MakeMessage) -> void:
	var text := ChatLog.make_text(m, RecipeCatalog.shared(), ItemCatalog.shared())
	if m.note == Proto.MakeNote.MADE or m.note == Proto.MakeNote.FAILED:
		_chat.add_info(text)
	else:
		_chat.add_system(text)


## Asks to use a bank: the server walks you there and opens it.
func use_bank(index: int, point: Vector3) -> void:
	if net == null or net.state != NetClient.State.IN_WORLD:
		return
	_marker.clear()
	var me := _entities.self_view
	if me != null:
		me.face_point(point)
	net.send_bank_open(index)


## Asks to pick up an item on the ground: the server walks you there and takes it.
func take_ground_item(v: GroundItemView) -> void:
	if net == null or net.state != NetClient.State.IN_WORLD:
		return
	_marker.clear()
	var me := _entities.self_view
	if me != null:
		me.face_point(v.position)
	net.send_ground_take(v.entity_id)


## A ground item's entries in the right-click menu: Take, Examine, Cancel (tests read this too).
func ground_menu_labels(v: GroundItemView) -> PackedStringArray:
	var name_text := ItemCatalog.shared().name_of(v.item_id)
	return PackedStringArray(["Take %s" % name_text, "Examine %s" % name_text, "Cancel"])


## Does a node menu entry: gather sends the intent (the server walks you there and decides the
## rest), examine shows the node's examine text without asking the server.
func choose_node_option(entity: int, option: int) -> void:
	var n := _entities.node_view(entity)
	if n == null:
		return
	match option:
		NODE_GATHER:
			if net == null or net.state != NetClient.State.IN_WORLD:
				return
			_marker.clear()
			var me := _entities.self_view
			if me != null:
				me.face_point(n.position)
			net.send_gather(entity)
		NODE_EXAMINE:
			_chat.add_info(NodeCatalog.shared().examine_of(n.node_id))


## A node running out is news, not a problem, so it's plain; anything else that stopped you is red.
func _on_gather_message(m: Proto.GatherMessage) -> void:
	var text := ChatLog.gather_text(m, NodeCatalog.shared(), ItemCatalog.shared())
	if m.note == Proto.GatherNote.DEPLETED:
		_chat.add_info(text)
	else:
		_chat.add_system(text)


## Does a creature menu entry: attack sends the intent (the server walks you there and fights),
## examine shows its examine text without asking the server.
func choose_creature_option(entity: int, option: int) -> void:
	var c := _entities.creature_view(entity)
	if c == null:
		return
	match option:
		CREATURE_ATTACK:
			if net == null or net.state != NetClient.State.IN_WORLD:
				return
			_marker.clear()
			var me := _entities.self_view
			if me != null:
				me.face_point(c.position)
			net.send_attack(entity)
		CREATURE_EXAMINE:
			_chat.add_info(CreatureCatalog.shared().examine_of(c.creature_id))


## Does an NPC menu entry: talk sends the intent (the server walks you there and opens the
## conversation), examine shows its examine text without asking the server.
func choose_npc_option(entity: int, option: int) -> void:
	var n := _entities.npc_view(entity)
	if n == null:
		return
	match option:
		NPC_TALK:
			if net == null or net.state != NetClient.State.IN_WORLD:
				return
			_marker.clear()
			var me := _entities.self_view
			if me != null:
				me.face_point(n.position)
			net.send_talk_to(entity)
		NPC_EXAMINE:
			_chat.add_info(NpcCatalog.shared().examine_of(n.npc_id))


## A line of the conversation you're in: the dialogue box shows it, over the ability bar.
func _on_dialogue(m: Proto.Dialogue) -> void:
	var n := _entities.npc_view(m.npc)
	dialogue_box.show_line(m, NpcCatalog.shared().name_of(n.npc_id) if n != null else "")
	ability_bar.visible = false
	make_dialog.close_dialog()


## The conversation ended (or the connection went): the box closes and the ability bar is back.
func close_dialogue() -> void:
	dialogue_box.hide_box()
	ability_bar.visible = true


func _on_stance_requested(stance: Proto.Stance) -> void:
	if net != null and net.state == NetClient.State.IN_WORLD:
		net.send_set_stance(stance)


func _on_own_hp(m: Proto.OwnHP) -> void:
	hp = m.hp
	max_hp = m.max_hp
	_draw_hp()


## The server tick now (0 before connecting), for boosts' time left.
func _now_tick() -> float:
	return net.server_tick_now() if net != null and net.state == NetClient.State.IN_WORLD else 0.0


## Your boosts beside your HP, with their time left ("Strength +2 4:59"); hidden with none.
func _draw_boosts() -> void:
	_boosts_label.text = skills.boosts_text(_now_tick())
	_boosts_label.visible = _boosts_label.text != ""


## The boosts line beside your HP (tests).
func boosts_text() -> String:
	return _boosts_label.text if _boosts_label.visible else ""


func _draw_hp() -> void:
	_hp_label.text = "HP %d / %d" % [hp, max_hp] if max_hp > 0 else ""
	_combat_panel.set_hp(hp, max_hp)


## Your own entity_enter carries your combat level.
func _on_entity_entered(m: Proto.EntityEnter) -> void:
	if net != null and m.entity == net.entity_id:
		_set_combat_level(m.combat_level)


func _on_hunt_state(m: Proto.HuntState) -> void:
	_hunt_tracker.show_state(m)
	_skills_panel.set_hunt(m.points, m.streak)


## The Hunting task tracker (tests).
func hunt_tracker() -> HuntTracker:
	return _hunt_tracker


func _on_combat_level(m: Proto.CombatLevel) -> void:
	if net != null and m.entity == net.entity_id:
		_set_combat_level(m.level)


func _set_combat_level(level: int) -> void:
	_combat_panel.set_combat_level(level)
	_skills_panel.set_combat_level(level)


func _on_died(m: Proto.Died) -> void:
	if net != null and m.entity == net.entity_id:
		_marker.clear()
		_chat.add_system(ChatLog.DIED_TEXT)


func _on_respawned(m: Proto.Respawned) -> void:
	if net != null and m.entity == net.entity_id:
		_chat.add_info(ChatLog.RESPAWNED_TEXT)


func combat_panel() -> CombatPanel:
	return _combat_panel


func hp_text() -> String:
	return _hp_label.text


func entities() -> EntityManager:
	return _entities


## Asks to walk to a ground point: shows the marker and turns to face it now, but only moves when
## the server's path_started arrives.
func click_ground(point: Vector3) -> void:
	if net == null or net.state != NetClient.State.IN_WORLD:
		return
	_marker.show_at(point)
	var me := _entities.self_view
	if me != null:
		me.face_point(point)
	_click_tick = net.server_tick_now()
	net.send_move_to(Vector3i((point * 100.0).round()))


func _process(delta: float) -> void:
	_run_time += delta
	_update_debug()
	_update_hover(delta)
	if _boosts_label.visible:
		_draw_boosts() # the time left counts down
	if options == null:
		return
	if options.demo_walk:
		_demo_walk(delta)
	if options.print_perf:
		_perf_timer -= delta
		if _perf_timer <= 0.0:
			_perf_timer = PERF_EVERY_S
			print("perf: ", _debug.text)
	if options.screenshot_path != "":
		_shot_timer -= delta
		if _shot_timer <= 0.0:
			_shot_timer = SCREENSHOT_EVERY_S
			get_viewport().get_texture().get_image().save_png(options.screenshot_path)
	if options.quit_after_s > 0.0 and _run_time >= options.quit_after_s:
		get_tree().quit()


## Dev aid: clicks a random ground point near you every few seconds.
func _demo_walk(delta: float) -> void:
	var me := _entities.self_view
	if me == null:
		return
	_demo_timer -= delta
	if _demo_timer > 0.0:
		return
	_demo_timer = _rng.randf_range(DEMO_MIN_S, DEMO_MAX_S)
	var angle := _rng.randf() * TAU
	var r := sqrt(_rng.randf()) * DEMO_RADIUS_M
	var above := me.position + Vector3(cos(angle) * r, 50.0, sin(angle) * r)
	var hit: Variant = _ray(above, above + Vector3.DOWN * 100.0)
	if hit != null:
		click_ground(hit as Vector3)


func _update_debug() -> void:
	if net == null or net.state != NetClient.State.IN_WORLD:
		_debug.text = ""
		return
	var me := _entities.self_view
	var at := "(%.0f, %.0f, %.0f)" % [me.position.x, me.position.y, me.position.z] if me != null else "-"
	var draws := RenderingServer.get_rendering_info(RenderingServer.RENDERING_INFO_TOTAL_DRAW_CALLS_IN_FRAME)
	var tris := RenderingServer.get_rendering_info(RenderingServer.RENDERING_INFO_TOTAL_PRIMITIVES_IN_FRAME)
	_debug.text = "%d fps · %d draws · %.0fk tris · tick %.1f · rtt %.0f ms · offset %+.1f ms · %d in view · %.1f KB in · at %s" % [
		Engine.get_frames_per_second(), draws, tris / 1000.0, net.server_tick_now(), net.clock.best_rtt_ms(),
		net.clock.offset_ms() - net.clock.target_offset_ms(), _entities.count(), net.bytes_in / 1024.0, at]


func _on_kicked(reason: Proto.KickReason) -> void:
	match reason:
		Proto.KickReason.REFRESH:
			_show_overlay("The game has been updated. Please refresh the page.", "Refresh", _reload_page)
		Proto.KickReason.BAD_TICKET:
			if options.use_platform:
				ticket_refused.emit("")
			else:
				name_refused.emit("The server refused that name. Use letters and digits, with single spaces between words.")
		Proto.KickReason.SHUTDOWN:
			_show_overlay("The world is restarting.", "Reconnect", _reconnect)
		Proto.KickReason.MISBEHAVING:
			_show_overlay("Disconnected: too many invalid messages.", "Reconnect", _reconnect)
		Proto.KickReason.IDLE:
			_show_overlay("You were logged out for being idle. You're saved where you stood.", "Log in again", _reconnect)
		Proto.KickReason.ALREADY_ONLINE:
			_show_overlay("That character, or another on your account, is already online.", "Try again", _reconnect)
		Proto.KickReason.UNAVAILABLE:
			_show_overlay("The world couldn't load your character just now.", "Try again", _reconnect)
		Proto.KickReason.KICKED:
			_show_overlay("A staff member removed you from the world. You're saved where you stood.", "Log in again", _reconnect)


func _on_disconnected(detail: String, was_kicked: bool) -> void:
	cancel_dash_aim()
	close_dialogue()
	staff_window.close_window()
	staff_items_window.visible = false
	report_window.close_window()
	own_role = Proto.Role.NORMAL
	_entities.clear()
	_ground.clear()
	items.clear()
	bank.close()
	_marker.clear()
	_camera.follow(null)
	if was_kicked:
		return  # The kick already explained it.
	_show_overlay("Lost the connection to the world (%s)." % detail, "Reconnect", _reconnect)


func _show_overlay(message: String, button: String, action: Callable) -> void:
	_status.visible = false
	_overlay_text.text = message
	_overlay_button.text = button
	_overlay_button.visible = button != ""
	_overlay_action = action
	_overlay.visible = true


func _reload_page() -> void:
	if OS.has_feature("web"):
		JavaScriptBridge.eval("window.location.reload()", true)
	else:
		get_tree().quit()
