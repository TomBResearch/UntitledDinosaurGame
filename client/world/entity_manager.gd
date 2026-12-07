class_name EntityManager
extends Node3D
## Keeps a view for every entity the server says is in view (players, creatures, resource nodes and
## NPCs), and moves each one to its place on
## the estimated server clock every frame (docs/architecture/networking.md, "Clock sync" and
## "Movement playback"):
## - your own character at the current estimated tick, so your movement shows as soon as the path
##   arrives;
## - everyone else INTERPOLATION_DELAY_MS in the past, which absorbs jitter and lets their repaths
##   take over exactly on their start tick.

signal self_spawned(view: PlayerView)
## A player's foot landed at a place (SoundPlayer plays a footstep).
signal footstep(at: Vector3)
## A player's gathering swing struck, gathering from a node of skill (SoundPlayer plays its sound).
signal gather_struck(at: Vector3, skill: String, swing: int)

const PLAYER_SCENE := preload("res://entities/player/player_view.tscn")
## How far behind the current estimate other entities are drawn.
const INTERPOLATION_DELAY_MS := 100.0

var net: NetClient = null
var self_view: PlayerView = null
var _views: Dictionary[int, PlayerView] = {}
## Resource nodes in view, by entity id. They never move.
var _nodes: Dictionary[int, ResourceNodeView] = {}
var nodes_catalog: NodeCatalog = null
## Creatures in view, by entity id.
var _creatures: Dictionary[int, CreatureView] = {}
var creatures_catalog: CreatureCatalog = null
## NPCs in view, by entity id. They never move.
var _npcs: Dictionary[int, NpcView] = {}
var npcs_catalog: NpcCatalog = null
var _last_frame_ms: float = 0.0


## Starts listening to a connection.
func attach(client: NetClient) -> void:
	net = client
	net.entity_entered.connect(_on_entity_entered)
	net.entity_left.connect(_on_entity_left)
	net.path_started.connect(_on_path_started)
	net.path_stopped.connect(_on_path_stopped)
	net.worn_changed.connect(_on_worn_changed)
	net.node_state_changed.connect(_on_node_state)
	net.gather_started.connect(_on_gather_started)
	net.gather_stopped.connect(_on_gather_stopped)
	net.welcomed.connect(_on_welcomed)
	net.hit.connect(_on_hit)
	net.hp_changed.connect(_on_hp_changed)
	net.combat_target.connect(_on_combat_target)
	net.died.connect(_on_died)
	net.respawned.connect(_on_respawned)
	net.combat_level_changed.connect(_on_combat_level)
	net.projectile.connect(_on_projectile)
	net.blast.connect(_on_blast)
	net.npc_facing.connect(_on_npc_facing)
	net.ground_shape.connect(_on_ground_shape)
	net.creature_call.connect(_on_creature_call)


## Removes every view (on welcome and on disconnect).
func clear() -> void:
	for v: PlayerView in _views.values():
		v.queue_free()
	_views.clear()
	for n: ResourceNodeView in _nodes.values():
		n.queue_free()
	_nodes.clear()
	for c: CreatureView in _creatures.values():
		c.queue_free()
	_creatures.clear()
	for npc: NpcView in _npcs.values():
		npc.queue_free()
	_npcs.clear()
	self_view = null


func view(entity: int) -> PlayerView:
	return _views.get(entity, null)


## Players in view.
func count() -> int:
	return _views.size()


## A resource node in view, or null.
func node_view(entity: int) -> ResourceNodeView:
	return _nodes.get(entity, null)


func node_count() -> int:
	return _nodes.size()


## A creature in view, or null.
func creature_view(entity: int) -> CreatureView:
	return _creatures.get(entity, null)


func creature_count() -> int:
	return _creatures.size()


## An NPC in view, or null.
func npc_view(entity: int) -> NpcView:
	return _npcs.get(entity, null)


func npc_count() -> int:
	return _npcs.size()


## Where an entity in view (player, creature or NPC) is drawn, or null.
func position_of(entity: int) -> Variant:
	var v := view(entity)
	if v != null:
		return v.position
	var c := creature_view(entity)
	if c != null:
		return c.position
	var npc := npc_view(entity)
	if npc != null:
		return npc.position
	return null


## The tick an entity is drawn at, given the current estimated tick.
func draw_tick(entity: int, now_tick: float) -> float:
	if net != null and entity == net.entity_id:
		return now_tick
	return now_tick - INTERPOLATION_DELAY_MS * float(_tick_hz()) / 1000.0


func _process(_delta: float) -> void:
	if net == null or net.state != NetClient.State.IN_WORLD:
		return
	var now := NetClient.now_ms()
	var dt := now - _last_frame_ms if _last_frame_ms > 0.0 else 0.0
	_last_frame_ms = now
	var jumped := net.clock.update(now)
	var now_tick := net.clock.server_tick_at(now)
	for v: PlayerView in _views.values():
		var t := draw_tick(v.entity_id, now_tick)
		if jumped:
			v.absorb_time_jump(t)
		v.update_view(t, dt, position_of(v.target) if v.target != 0 else null)
	for c: CreatureView in _creatures.values():
		var t := draw_tick(c.entity_id, now_tick)
		if jumped:
			c.absorb_time_jump(t)
		c.update_view(t, dt, position_of(c.target) if c.target != 0 else null)


func _on_welcomed(_w: Proto.Welcome) -> void:
	clear()


func _on_entity_entered(m: Proto.EntityEnter) -> void:
	if m.kind == Proto.EntityKind.RESOURCE_NODE:
		_add_node(m)
		return
	if m.kind == Proto.EntityKind.CREATURE:
		_add_creature(m)
		return
	if m.kind == Proto.EntityKind.NPC:
		_add_npc(m)
		return
	if m.kind != Proto.EntityKind.PLAYER:
		return
	_remove(m.entity)
	var v: PlayerView = PLAYER_SCENE.instantiate()
	v.setup(m, _tick_hz(), net != null and m.entity == net.entity_id)
	add_child(v)
	_views[m.entity] = v
	v.stepped.connect(func() -> void: footstep.emit(v.global_position))
	v.struck.connect(func(swing: int) -> void: gather_struck.emit(v.global_position, v.gather_skill, swing))
	v.update_view(draw_tick(m.entity, net.server_tick_now()), 0.0)
	if v.is_self:
		self_view = v
		self_spawned.emit(v)


func _on_entity_left(m: Proto.EntityLeave) -> void:
	_remove(m.entity)


func _on_path_started(m: Proto.PathStarted) -> void:
	var path := PathPlayback.from_proto(m.path, _tick_hz())
	var t := draw_tick(m.entity, net.server_tick_now())
	var v := view(m.entity)
	if v != null:
		v.apply_path(path, t)
	var c := creature_view(m.entity)
	if c != null:
		c.apply_path(path, t)


func _on_path_stopped(m: Proto.PathStopped) -> void:
	var still := PathPlayback.stationary(m.position, m.tick, _tick_hz())
	var t := draw_tick(m.entity, net.server_tick_now())
	var v := view(m.entity)
	if v != null:
		v.apply_path(still, t)
	var c := creature_view(m.entity)
	if c != null:
		c.apply_path(still, t)


func _on_worn_changed(m: Proto.WornChanged) -> void:
	var v := view(m.entity)
	if v != null:
		v.apply_worn(m.worn)


func _add_node(m: Proto.EntityEnter) -> void:
	_remove(m.entity)
	if nodes_catalog == null:
		nodes_catalog = NodeCatalog.shared()
	var n := ResourceNodeView.new()
	n.setup(m, nodes_catalog)
	add_child(n)
	_nodes[m.entity] = n


func _add_creature(m: Proto.EntityEnter) -> void:
	_remove(m.entity)
	if creatures_catalog == null:
		creatures_catalog = CreatureCatalog.shared()
	var c := CreatureView.new()
	c.setup(m, _tick_hz(), creatures_catalog)
	add_child(c)
	_creatures[m.entity] = c
	c.update_view(draw_tick(m.entity, net.server_tick_now()), 0.0)


func _add_npc(m: Proto.EntityEnter) -> void:
	_remove(m.entity)
	if npcs_catalog == null:
		npcs_catalog = NpcCatalog.shared()
	var n := NpcView.new()
	n.setup(m, npcs_catalog)
	add_child(n)
	_npcs[m.entity] = n


func _on_npc_facing(m: Proto.NPCFacing) -> void:
	var n := npc_view(m.entity)
	if n != null:
		n.set_facing(m.yaw)


## A hit: a splat and the HP bar over the target (who flinches if it hurt), and the attacker's
## attack.
func _on_hit(m: Proto.Hit) -> void:
	var v := view(m.target)
	var c := creature_view(m.target)
	if v != null:
		v.bar.set_hp(m.hp)
		v.add_child(HitSplat.make(m.amount, PlayerView.SPLAT_HEIGHT_M))
		if m.amount > 0:
			v.flinch()
	elif c != null:
		c.bar.set_hp(m.hp)
		c.add_child(HitSplat.make(m.amount, CreatureView.SPLAT_HEIGHT_M))
		if m.amount > 0:
			c.flinch()
	var attacker := view(m.source)
	if attacker != null:
		attacker.attack()
	var beast := creature_view(m.source)
	if beast != null:
		beast.attack()


## A creature cast a ground attack (the matriarch's pounce or tail sweep): it makes the move,
## landing when the shape does. GroundShapes draws the shape itself.
func _on_ground_shape(m: Proto.GroundShape) -> void:
	var c := creature_view(m.source)
	if c == null or m.attack == "":
		return
	var hz := float(_tick_hz())
	c.special(m.attack, (float(m.land_tick) - draw_tick(c.entity_id, net.server_tick_now())) / hz)


## A creature calls for help (the chat says so): its call.
func _on_creature_call(m: Proto.CreatureCall) -> void:
	var c := creature_view(m.entity)
	if c != null:
		c.call_out()


## A shot fired or charm stone cast: it flies from the attacker to the target. The hit follows in its
## own message.
func _on_projectile(m: Proto.Projectile) -> void:
	var shooter := view(m.source)
	if shooter != null:
		shooter.attack()
	var from := _node_of(m.source)
	var to := _node_of(m.target)
	if from == null or to == null:
		return
	add_child(ShotView.make(from, to, m.item_id))


## A Blast: a burst round the target, out to its radius. The hits follow in their own messages.
func _on_blast(m: Proto.Blast) -> void:
	var at := _node_of(m.target)
	if at == null:
		return
	add_child(BlastView.make(at.global_position, m.radius / 100.0))


## The view of a player or creature in view, or null.
func _node_of(entity: int) -> Node3D:
	var v := view(entity)
	if v != null:
		return v
	return creature_view(entity)


## Shots in the air (tests).
func shot_count() -> int:
	var n := 0
	for child in get_children():
		if child is ShotView and not child.is_queued_for_deletion():
			n += 1
	return n


func _on_hp_changed(m: Proto.HPChanged) -> void:
	var v := view(m.entity)
	if v != null:
		v.bar.set_hp(m.hp)
	var c := creature_view(m.entity)
	if c != null:
		c.bar.set_hp(m.hp)


func _on_combat_target(m: Proto.CombatTarget) -> void:
	var v := view(m.entity)
	if v != null:
		v.target = m.target
	var c := creature_view(m.entity)
	if c != null:
		c.target = m.target


func _on_died(m: Proto.Died) -> void:
	var v := view(m.entity)
	if v != null:
		v.set_dead(true)
		v.target = 0
		v.set_gathering(false, Vector3.ZERO)
	var c := creature_view(m.entity)
	if c != null:
		c.set_dead(true)
		c.target = 0


## A player is back: they appear at the respawn point at the tick, standing, with full HP.
func _on_respawned(m: Proto.Respawned) -> void:
	var v := view(m.entity)
	if v == null:
		return
	v.set_dead(false)
	v.bar.set_hp(255, false)
	v.teleport(PathPlayback.stationary(m.position, m.tick, _tick_hz()))


func _on_combat_level(m: Proto.CombatLevel) -> void:
	var v := view(m.entity)
	if v != null:
		v.set_combat_level(m.level)


func _on_node_state(m: Proto.NodeState) -> void:
	var n := node_view(m.entity)
	if n != null:
		n.set_depleted(m.depleted)


func _on_gather_started(m: Proto.GatherStarted) -> void:
	var v := view(m.entity)
	if v == null:
		return
	var n := node_view(m.node)
	if n == null:
		v.set_gathering(true, v.position, "", m.tool_id)
		return
	if nodes_catalog == null:
		nodes_catalog = NodeCatalog.shared()
	v.set_gathering(true, n.position, nodes_catalog.skill_of(n.node_id), m.tool_id)


func _on_gather_stopped(m: Proto.GatherStopped) -> void:
	var v := view(m.entity)
	if v != null:
		v.set_gathering(false, Vector3.ZERO)


func _remove(entity: int) -> void:
	var npc := npc_view(entity)
	if npc != null:
		_npcs.erase(entity)
		npc.queue_free()
	var creature := creature_view(entity)
	if creature != null:
		_creatures.erase(entity)
		creature.queue_free()
	var node := node_view(entity)
	if node != null:
		_nodes.erase(entity)
		node.queue_free()
	var v := view(entity)
	if v == null:
		return
	_views.erase(entity)
	if v == self_view:
		self_view = null
	v.queue_free()


func _tick_hz() -> int:
	# Entities only exist after welcome, which sets tick_hz.
	return maxi(net.tick_hz, 1) if net != null else 1
