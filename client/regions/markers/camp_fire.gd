class_name CampFire
extends Marker3D
## A camp fire: a cooking station (data/stations.json "camp_fire"). The marker is the fire itself, on
## the ground; players walk up to it to cook. Instance res://regions/markers/camp_fire.tscn, which
## has the greybox fire and a click shape on the node click layer, rather than adding the script to a
## bare marker. Exported to the region file as `camp_fires` (docs/architecture/content-pipeline.md);
## the server and the client both number them in scene-tree order, which is how station_use names one.
## Keep camp fires out of NavigationRegion3D: they don't block walking.

## How much the light flickers, and how fast (cosmetic).
const FLICKER := 0.25
const FLICKER_HZ := 3.0

var _light: OmniLight3D = null
var _base_energy: float = 0.0
var _time: float = 0.0


func _ready() -> void:
	_light = get_node_or_null("Light") as OmniLight3D
	if _light != null:
		_base_energy = _light.light_energy
	_time = randf() * 10.0


func _process(delta: float) -> void:
	if _light == null:
		return
	_time += delta
	var t := _time * TAU * FLICKER_HZ
	_light.light_energy = _base_energy * (1.0 + FLICKER * 0.5 * (sin(t) + sin(t * 2.3 + 1.0)))


## Every camp fire under root, in the order the exporter writes them (depth first, tree order).
static func all_in(root: Node) -> Array[CampFire]:
	var out: Array[CampFire] = []
	_collect(root, out)
	return out


static func _collect(node: Node, out: Array[CampFire]) -> void:
	for child in node.get_children():
		if child is CampFire:
			out.append(child as CampFire)
		_collect(child, out)


## The camp fire a node belongs to (the node itself or an ancestor, up to root), or null.
static func owning(node: Node, root: Node) -> CampFire:
	var n := node
	while n != null and n != root:
		if n is CampFire:
			return n as CampFire
		n = n.get_parent()
	return null
