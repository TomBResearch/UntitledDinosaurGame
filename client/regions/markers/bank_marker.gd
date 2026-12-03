class_name BankMarker
extends Marker3D
## A bank (a Stash Cave): the marker is where a player stands to use it, on the navmesh, facing the
## way they face while banking. Put the cave's visual (with a collider, so it can be clicked and the
## navmesh goes round it) under the marker. Exported to the region file as `banks`
## (docs/architecture/content-pipeline.md); the server and the client both number them in
## scene-tree order, which is how bank_open names one.

## What players call a bank (the hover label says "Use Stash Cave").
const NAME := "Stash Cave"


## Every bank under root, in the order the exporter writes them (depth first, tree order).
static func all_in(root: Node) -> Array[BankMarker]:
	var out: Array[BankMarker] = []
	_collect(root, out)
	return out


static func _collect(node: Node, out: Array[BankMarker]) -> void:
	for child in node.get_children():
		if child is BankMarker:
			out.append(child as BankMarker)
		_collect(child, out)


## The bank a node belongs to (the node itself or an ancestor, up to root), or null.
static func owning(node: Node, root: Node) -> BankMarker:
	var n := node
	while n != null and n != root:
		if n is BankMarker:
			return n as BankMarker
		n = n.get_parent()
	return null
