class_name GameScreen
extends Node3D
## The in-world screen: the region, every entity in view (players and resource nodes), your items
## on the ground, your camera and the click marker, plus a HUD with connection status, the chat box,
## the inventory, equipment, skills and combat panels, your HP, the bank panel, the make-X dialogue
## and XP drops. It sends intents (move_to, gather, attack, set_stance, chat_say, item_action,
## item_move, the bank's, ground_take, station_use, make) and draws what the server sends; nothing
## here decides an outcome (CLAUDE.md rule 2).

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
## A node menu entry: gather from it (what a left click does), or examine it.
const NODE_GATHER := 0
const NODE_EXAMINE := 1
## A station menu entry: use it (what a left click does), or examine it.
const STATION_USE := 0
const STATION_EXAMINE := 1
## A creature menu entry: attack it (what a left click does), or examine it.
const CREATURE_ATTACK := 0
const CREATURE_EXAMINE := 1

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
var _run_time: float = 0.0
var _overlay_action: Callable = Callable()
## Your XP in every skill, as the server sends it (shown in the skills panel).
var skills: PlayerSkills = null
var _rng := RandomNumberGenerator.new()
## Your inventory and equipment, as the server sent them.
var items := PlayerItems.new()
## Your bank, while it's open.
var bank := PlayerBank.new()
## The ground item menu: Take, Examine, Cancel (entries: [entity, item id, option]).
var _ground_menu := ContextMenu.new()
var _ground_entries: Array[Array] = []
## The right-click menu for a resource node, and the node it's open for.
var _node_menu := ContextMenu.new()
var _menu_node: int = 0
## The right-click menu for a station, and the station it's open for (its Proto.StationKind and its
## number among that kind).
var _station_menu := ContextMenu.new()
var _menu_station_kind: int = -1
var _menu_station: int = -1
## "Use" picked on an inventory item: the slot and item, until the next click uses it on something
## (-1 and "": not using anything).
var use_slot: int = -1
var use_item: String = ""
## The make-X dialogue, and the line saying what you're using.
var make_dialog := MakeDialog.new()
var _use_label := Label.new()
## The right-click menu for a creature, and the creature it's open for.
var _creature_menu := ContextMenu.new()
var _menu_creature: int = 0
## Your HP and maximum, as the server last said.
var hp: int = 0
var max_hp: int = 0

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
@onready var _hp_label: Label = $Hud/Items/HP
@onready var _boosts_label: Label = $Hud/Items/Boosts
@onready var _xp_drops: XPDrops = $Hud/XPDrops


func _ready() -> void:
	_overlay_button.pressed.connect(func() -> void: _overlay_action.call())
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
	_bank_panel.bind(bank, catalog)
	_bank_panel.withdraw_requested.connect(_on_withdraw)
	_bank_panel.deposit_all_requested.connect(_on_deposit_all)
	_bank_panel.examine_requested.connect(func(id: String) -> void: _chat.add_info(catalog.examine_of(id)))
	_bank_panel.close_requested.connect(bank.close)
	bank.opened.connect(_on_bank_opened)
	bank.closed.connect(_on_bank_closed)
	_ground_menu.name = "GroundMenu"
	_node_menu.name = "NodeMenu"
	_creature_menu.name = "CreatureMenu"
	_ground_menu.id_pressed.connect(_on_ground_menu_id)
	$Hud.add_child(_ground_menu)
	_node_menu.name = "NodeMenu"
	_node_menu.id_pressed.connect(func(id: int) -> void: choose_node_option(_menu_node, id))
	$Hud.add_child(_node_menu)
	_station_menu.name = "StationMenu"
	_station_menu.id_pressed.connect(func(id: int) -> void: choose_station_option(_menu_station_kind, _menu_station, id))
	$Hud.add_child(_station_menu)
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
	_creature_menu.id_pressed.connect(func(id: int) -> void: choose_creature_option(_menu_creature, id))
	$Hud.add_child(_creature_menu)


## Connects to the world with these options. join_ticket is the API's ticket for options.server_url
## (platform session); without one it's a dev ticket for options.name.
func start(opts: LaunchOptions, client: NetClient, join_ticket: String = "") -> void:
	options = opts
	net = client
	ticket = join_ticket if join_ticket != "" else LaunchOptions.dev_ticket(opts.name)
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
	net.kit_added.connect(func(m: Proto.KitAdded) -> void:
		_chat.add_notice(ChatLog.kit_added_text(m.items, ItemCatalog.shared())))
	net.rare_drop.connect(func(m: Proto.RareDrop) -> void:
		_chat.add_notice(ChatLog.rare_drop_text(m.item_id, m.qty, ItemCatalog.shared())))
	_chat.submitted.connect(_on_chat_submitted)
	net.disconnected.connect(_on_disconnected)
	_log_out.visible = opts.use_platform
	_log_out.pressed.connect(func() -> void:
		_log_out.disabled = true
		log_out_requested.emit())
	_characters.visible = opts.use_platform
	_characters.pressed.connect(func() -> void:
		_characters.disabled = true
		leave_requested.emit())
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


func _on_self_spawned(view: PlayerView) -> void:
	_camera.follow(view)


func _on_path_stopped(m: Proto.PathStopped) -> void:
	if m.entity == net.entity_id and float(m.tick) >= floorf(_click_tick):
		_marker.clear()


## A chat line: in the chat box, and over the speaker's head if they're in view.
func _on_chat(m: Proto.Chat) -> void:
	_chat.add_chat(m.name, m.text, m.role, m.entity == net.entity_id)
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
			_chat.add_info("Nothing interesting happens.")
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
		for other: Button in [_inventory_tab, _equipment_tab, _skills_tab, _combat_tab]:
			if other != tab:
				other.set_pressed_no_signal(false)
	_inventory.visible = _inventory_tab.button_pressed
	_equipment.visible = _equipment_tab.button_pressed
	_skills_panel.visible = _skills_tab.button_pressed
	_combat_panel.visible = _combat_tab.button_pressed


func _unhandled_input(event: InputEvent) -> void:
	var button := event as InputEventMouseButton
	if button == null or not button.pressed:
		return
	if button.button_index != MOUSE_BUTTON_LEFT and button.button_index != MOUSE_BUTTON_RIGHT:
		return
	if button.button_index == MOUSE_BUTTON_LEFT and ContextMenu.any_open(get_tree()):
		# A left click outside an open right-click menu only closes it: no walk, no attack.
		get_viewport().set_input_as_handled()
		return
	make_dialog.close_dialog()
	var hit := _pick(button.position)
	if hit.is_empty():
		cancel_use()
		return
	var collider: Object = hit["collider"]
	var point: Vector3 = hit["position"]
	var ground_item := GroundItems.from_collider(collider)
	var node := ResourceNodeView.entity_of(collider)
	var creature := 0
	if CreatureView.is_creature(collider):
		creature = node
		node = 0
	var station := _station_of(collider)
	var kind := RecipeCatalog.shared().kind_of(station.station_id) if station != null else -1
	var at_station := station.index_in(_region) if kind >= 0 else -1
	if use_item != "":
		# The click after Use: use the item on what was clicked. Only a station takes anything yet;
		# the ground just walks there, and a right click cancels.
		var slot := use_slot
		var used := use_item
		cancel_use()
		if button.button_index == MOUSE_BUTTON_RIGHT:
			get_viewport().set_input_as_handled()
			return
		if at_station >= 0:
			use_station(kind, at_station, point, slot, used)
			get_viewport().set_input_as_handled()
			return
		if creature != 0 or node != 0 or ground_item != null or _bank_index(collider) >= 0:
			_chat.add_info("Nothing interesting happens.")
			get_viewport().set_input_as_handled()
			return
	if button.button_index == MOUSE_BUTTON_RIGHT:
		if at_station >= 0:
			open_station_menu(kind, at_station, button.position)
			get_viewport().set_input_as_handled()
		elif creature != 0:
			open_creature_menu(creature, button.position)
			get_viewport().set_input_as_handled()
		elif ground_item != null:
			open_ground_menu(ground_item, button.position)
			get_viewport().set_input_as_handled()
		elif node != 0:
			open_node_menu(node, button.position)
			get_viewport().set_input_as_handled()
		return
	if creature != 0:
		choose_creature_option(creature, CREATURE_ATTACK)
	elif ground_item != null:
		take_ground_item(ground_item)
	elif node != 0:
		choose_node_option(node, NODE_GATHER)
	elif at_station >= 0:
		use_station(kind, at_station, point)
	elif _bank_index(collider) >= 0:
		use_bank(_bank_index(collider), point)
	else:
		click_ground(point)
	get_viewport().set_input_as_handled()


## Raycasts from the camera through a screen point: the hit (position, collider), or {}.
func _pick(screen_point: Vector2) -> Dictionary:
	var cam := _camera.camera
	var from := cam.project_ray_origin(screen_point)
	var to := from + cam.project_ray_normal(screen_point) * CLICK_RAY_M
	return get_world_3d().direct_space_state.intersect_ray(PhysicsRayQueryParameters3D.create(from, to))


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


## Opens the right-click menu for a station: for a camp fire "Cook Camp fire", "Examine Camp fire",
## "Cancel".
func open_station_menu(kind: int, index: int, at: Vector2) -> void:
	_menu_station_kind = kind
	_menu_station = index
	_station_menu.clear()
	var labels := RecipeCatalog.shared().station_menu_labels(kind)
	for i in labels.size():
		_station_menu.add_item(labels[i], i)
	_station_menu.reset_size()
	_station_menu.popup(Rect2i(Vector2i(at), Vector2i.ZERO))


func choose_station_option(kind: int, index: int, option: int) -> void:
	var stations := _stations(kind)
	if index < 0 or index >= stations.size():
		return
	match option:
		STATION_USE:
			use_station(kind, index, stations[index].global_position)
		STATION_EXAMINE:
			_chat.add_info(RecipeCatalog.shared().station_examine(kind))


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


## The labels a ground item's menu shows (tests read this too).
func ground_menu_labels(v: GroundItemView) -> PackedStringArray:
	var name_text := ItemCatalog.shared().name_of(v.item_id)
	return PackedStringArray(["Take %s" % name_text, "Examine %s" % name_text, "Cancel"])


func open_ground_menu(v: GroundItemView, at: Vector2) -> void:
	_ground_menu.clear()
	_ground_entries = [[v.entity_id, v.item_id, "take"], [v.entity_id, v.item_id, "examine"], []]
	var labels := ground_menu_labels(v)
	for i in labels.size():
		_ground_menu.add_item(labels[i], i)
	_ground_menu.reset_size()
	_ground_menu.popup(Rect2i(Vector2i(at), Vector2i.ZERO))


func _on_ground_menu_id(id: int) -> void:
	if id < 0 or id >= _ground_entries.size() or _ground_entries[id].is_empty():
		return
	var e: Array = _ground_entries[id]
	var entity: int = e[0]
	var item_id: String = e[1]
	var option: String = e[2]
	if option == "examine":
		_chat.add_info(ItemCatalog.shared().examine_of(item_id))
		return
	var v := _ground.view(entity)
	if v != null:
		take_ground_item(v)


## Opens the right-click menu for a node in view: "Chop Fern tree", "Examine Fern tree", "Cancel".
func open_node_menu(entity: int, at: Vector2) -> void:
	var n := _entities.node_view(entity)
	if n == null:
		return
	_menu_node = entity
	_node_menu.clear()
	var labels := NodeCatalog.shared().menu_labels(n.node_id)
	for i in labels.size():
		_node_menu.add_item(labels[i], i)
	_node_menu.reset_size()
	_node_menu.popup(Rect2i(Vector2i(at), Vector2i.ZERO))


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


## Opens the right-click menu for a creature in view: "Attack Small raptor (level 6)", "Examine
## Small raptor", "Cancel".
func open_creature_menu(entity: int, at: Vector2) -> void:
	var c := _entities.creature_view(entity)
	if c == null:
		return
	_menu_creature = entity
	_creature_menu.clear()
	var labels := CreatureCatalog.shared().menu_labels(c.creature_id)
	for i in labels.size():
		_creature_menu.add_item(labels[i], i)
	_creature_menu.reset_size()
	_creature_menu.popup(Rect2i(Vector2i(at), Vector2i.ZERO))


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
	if _boosts_label.visible:
		_draw_boosts() # the time left counts down
	if options == null:
		return
	if options.demo_walk:
		_demo_walk(delta)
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
	_debug.text = "%d fps · tick %.1f · rtt %.0f ms · offset %+.1f ms · %d in view · %.1f KB in · at %s" % [
		Engine.get_frames_per_second(), net.server_tick_now(), net.clock.best_rtt_ms(),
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


func _on_disconnected(detail: String, was_kicked: bool) -> void:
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
