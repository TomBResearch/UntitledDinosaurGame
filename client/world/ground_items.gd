class_name GroundItems
extends Node3D
## Every item on the ground you can see (ground_item adds one, entity_leave removes it), drawn
## where the server says it lies. The server decides who sees what and when it disappears.

var net: NetClient = null
var catalog: ItemCatalog = null
var _views: Dictionary[int, GroundItemView] = {}


func attach(client: NetClient, item_catalog: ItemCatalog) -> void:
	net = client
	catalog = item_catalog
	net.ground_item_entered.connect(add_item)
	net.entity_left.connect(func(m: Proto.EntityLeave) -> void: remove_item(m.entity))
	net.welcomed.connect(func(_w: Proto.Welcome) -> void: clear())


func add_item(m: Proto.GroundItem) -> void:
	remove_item(m.entity)
	var v := GroundItemView.new()
	v.setup(m, catalog)
	add_child(v)
	_views[m.entity] = v


func remove_item(entity: int) -> void:
	var v: GroundItemView = _views.get(entity, null)
	if v == null:
		return
	_views.erase(entity)
	v.queue_free()


func clear() -> void:
	for v: GroundItemView in _views.values():
		v.queue_free()
	_views.clear()


func view(entity: int) -> GroundItemView:
	return _views.get(entity, null)


func count() -> int:
	return _views.size()


## The ground item a ray hit (its collider), or null.
static func from_collider(collider: Object) -> GroundItemView:
	return collider as GroundItemView
