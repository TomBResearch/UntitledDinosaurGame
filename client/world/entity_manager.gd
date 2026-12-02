class_name EntityManager
extends Node3D
## Keeps a view for every entity the server says is in view, and moves each one to its place on
## the estimated server clock every frame (docs/architecture/networking.md, "Clock sync" and
## "Movement playback"):
## - your own character at the current estimated tick, so your movement shows as soon as the path
##   arrives;
## - everyone else INTERPOLATION_DELAY_MS in the past, which absorbs jitter and lets their repaths
##   take over exactly on their start tick.

signal self_spawned(view: PlayerView)

const PLAYER_SCENE := preload("res://entities/player/player_view.tscn")
## How far behind the current estimate other entities are drawn.
const INTERPOLATION_DELAY_MS := 100.0

var net: NetClient = null
var self_view: PlayerView = null
var _views: Dictionary[int, PlayerView] = {}
## Resource nodes in view, by entity id. They never move.
var _nodes: Dictionary[int, ResourceNodeView] = {}
var nodes_catalog: NodeCatalog = null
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


## Removes every view (on welcome and on disconnect).
func clear() -> void:
	for v: PlayerView in _views.values():
		v.queue_free()
	_views.clear()
	for n: ResourceNodeView in _nodes.values():
		n.queue_free()
	_nodes.clear()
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
		v.update_view(t, dt)


func _on_welcomed(_w: Proto.Welcome) -> void:
	clear()


func _on_entity_entered(m: Proto.EntityEnter) -> void:
	if m.kind == Proto.EntityKind.RESOURCE_NODE:
		_add_node(m)
		return
	if m.kind != Proto.EntityKind.PLAYER:
		return  # Creatures and NPCs arrive in later milestones.
	_remove(m.entity)
	var v: PlayerView = PLAYER_SCENE.instantiate()
	v.setup(m, _tick_hz(), net != null and m.entity == net.entity_id)
	add_child(v)
	_views[m.entity] = v
	v.update_view(draw_tick(m.entity, net.server_tick_now()), 0.0)
	if v.is_self:
		self_view = v
		self_spawned.emit(v)


func _on_entity_left(m: Proto.EntityLeave) -> void:
	_remove(m.entity)


func _on_path_started(m: Proto.PathStarted) -> void:
	var v := view(m.entity)
	if v == null:
		return
	v.apply_path(PathPlayback.from_proto(m.path, _tick_hz()), draw_tick(m.entity, net.server_tick_now()))


func _on_path_stopped(m: Proto.PathStopped) -> void:
	var v := view(m.entity)
	if v == null:
		return
	var still := PathPlayback.stationary(m.position, m.tick, _tick_hz())
	v.apply_path(still, draw_tick(m.entity, net.server_tick_now()))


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


func _on_node_state(m: Proto.NodeState) -> void:
	var n := node_view(m.entity)
	if n != null:
		n.set_depleted(m.depleted)


func _on_gather_started(m: Proto.GatherStarted) -> void:
	var v := view(m.entity)
	if v == null:
		return
	var n := node_view(m.node)
	v.set_gathering(true, n.position if n != null else v.position)


func _on_gather_stopped(m: Proto.GatherStopped) -> void:
	var v := view(m.entity)
	if v != null:
		v.set_gathering(false, Vector3.ZERO)


func _remove(entity: int) -> void:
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
