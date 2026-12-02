class_name GroundItemView
extends StaticBody3D
## An item lying on the ground (only your own: the server sends no one else's). There are no item
## models yet, so it's a small bundle with its name floating over it. It has a collider so a
## click can find it: left click takes it, right click offers Take and Examine.

const BUNDLE_SIZE := Vector3(0.36, 0.22, 0.3)
const BUNDLE_COLOUR := Color(0.55, 0.4, 0.22)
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
	position = Vector3(m.position) / 100.0
	name = "GroundItem%d" % m.entity
	var mesh := BoxMesh.new()
	mesh.size = BUNDLE_SIZE
	var mat := StandardMaterial3D.new()
	mat.albedo_color = BUNDLE_COLOUR
	mesh.material = mat
	var mi := MeshInstance3D.new()
	mi.mesh = mesh
	mi.position.y = BUNDLE_SIZE.y / 2.0
	add_child(mi)
	var shape := BoxShape3D.new()
	shape.size = BUNDLE_SIZE * 1.6 # a little bigger than it looks, so it's easy to click
	var col := CollisionShape3D.new()
	col.shape = shape
	col.position = mi.position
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


func shown_text() -> String:
	return _label.text
