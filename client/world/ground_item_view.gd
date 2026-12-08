class_name GroundItemView
extends StaticBody3D
## An item lying on the ground (only your own: the server sends no one else's): its ground model
## (ItemModels, items.glb) with its name floating over it. An item without one (none should be: a
## test checks) shows as a small bundle. It has a collider a little bigger than the model so a click
## can find it: left click takes it, right click offers Take and Examine.

const BUNDLE_SIZE := Vector3(0.36, 0.22, 0.3)
const BUNDLE_COLOUR := Color(0.55, 0.4, 0.22)
## The collider is at least this big, however small the item, so it's easy to click.
const MIN_CLICK_SIZE := Vector3(0.4, 0.3, 0.4)
const NAME_HEIGHT_M := 0.55

var entity_id: int = 0
var item_id: String = ""
var qty: int = 0

var _label := Label3D.new()


## Makes the view for a ground_item, named from catalog.
func setup(m: Proto.GroundItem, catalog: ItemCatalog) -> void:
	entity_id = m.entity
	item_id = m.item_id
	qty = m.qty
	position = Ground.under(Vector3(m.position) / 100.0)
	name = "GroundItem%d" % m.entity
	var mi := MeshInstance3D.new()
	mi.name = "Model"
	var model := ItemModels.ground_mesh(item_id)
	if model != null:
		mi.mesh = model
		mi.transform = ItemModels.ground_transform(item_id)
		mi.material_override = ItemModels.MATERIAL
	else:
		var box := BoxMesh.new()
		box.size = BUNDLE_SIZE
		var mat := StandardMaterial3D.new()
		mat.albedo_color = BUNDLE_COLOUR
		box.material = mat
		mi.mesh = box
		mi.position.y = BUNDLE_SIZE.y / 2.0
	add_child(mi)
	var bounds := mi.transform * mi.mesh.get_aabb()
	var shape := BoxShape3D.new()
	shape.size = (bounds.size * 1.4).max(MIN_CLICK_SIZE) # a little bigger than it looks
	var col := CollisionShape3D.new()
	col.shape = shape
	col.position = bounds.get_center()
	col.position.y = maxf(col.position.y, shape.size.y / 2.0)
	add_child(col)
	_label.text = label_text(item_id, qty, catalog)
	_label.billboard = BaseMaterial3D.BILLBOARD_ENABLED
	_label.pixel_size = 0.006
	_label.font_size = 40
	_label.outline_size = 10
	_label.modulate = Color(1.0, 0.9, 0.55)
	_label.position.y = NAME_HEIGHT_M
	add_child(_label)


## What's written over it: "Flint", or "Shells (250)" for a stack.
static func label_text(id: String, amount: int, catalog: ItemCatalog) -> String:
	if catalog.is_stackable(id):
		return "%s (%s)" % [catalog.name_of(id), ItemSlotView.quantity_text(amount)]
	return catalog.name_of(id)


## The model it's drawn with (tests).
func model() -> MeshInstance3D:
	return get_node_or_null("Model") as MeshInstance3D


func shown_text() -> String:
	return _label.text
