class_name StationMarker
extends Marker3D
## A station: a fixed thing players make things at, such as a camp fire or a knapping stone
## (data/stations.json; station_id is its id there). The marker is the station itself, on the ground;
## players walk up to it to use it. Instance one of the station scenes in res://regions/markers/
## (camp_fire.tscn, knapping_stone.tscn), which have the greybox look and a click shape on the node
## click layer, rather than adding the script to a bare marker. Exported to the region file as
## `stations` (docs/architecture/content-pipeline.md); the server and the client both number the
## stations of each kind in scene-tree order, which is how station_use names one. Keep stations out
## of NavigationRegion3D: they don't block walking.

## The station's id in data/stations.json ("camp_fire"). Its place in that file is its
## Proto.StationKind.
@export var station_id: String = ""


## Every station of one kind under root, in the order the exporter writes them (depth first, tree
## order).
static func all_in(root: Node, id: String) -> Array[StationMarker]:
	var out: Array[StationMarker] = []
	_collect(root, id, out)
	return out


static func _collect(node: Node, id: String, out: Array[StationMarker]) -> void:
	for child in node.get_children():
		if child is StationMarker and (child as StationMarker).station_id == id:
			out.append(child as StationMarker)
		_collect(child, id, out)


## The station a node belongs to (the node itself or an ancestor, up to root), or null.
static func owning(node: Node, root: Node) -> StationMarker:
	var n := node
	while n != null and n != root:
		if n is StationMarker:
			return n as StationMarker
		n = n.get_parent()
	return null


## This station's number among the stations of its kind under root (what station_use sends), or -1.
func index_in(root: Node) -> int:
	return StationMarker.all_in(root, station_id).find(self)
