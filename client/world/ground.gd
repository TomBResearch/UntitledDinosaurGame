class_name Ground
## Where things stand: the drawn ground under a point, so cavemen, creatures, NPCs, resource nodes,
## items and attack warnings are drawn on the ground you see rather than where the server's numbers
## put them.
##
## The server keeps positions on the navmesh, and Godot bakes a navmesh a little above the surface it
## was baked from (about 0.3 m in the valley, up to 0.8 m on slopes), so drawing things at the
## server's height leaves them floating. This only moves what's drawn, and only up or down: the
## server still decides where everything is (rule 1), and nothing here is a game rule.
##
## The ground is the region's HeightmapTerrain, which registers itself while it's in the tree, on the
## same triangles it draws (HeightmapTerrain.height_at), or the water's surface where that is higher
## (fishing spots sit on the water). With no terrain (a greybox, tests) points are left as they are.

## A point further than this above or below the ground is left where it is: it stands on something
## that isn't the terrain.
const MAX_SNAP_M := 1.0

static var _terrain: HeightmapTerrain


## Called by the terrain as it enters and leaves the tree.
static func set_terrain(terrain: HeightmapTerrain) -> void:
	_terrain = terrain


static func terrain() -> HeightmapTerrain:
	if _terrain != null and not is_instance_valid(_terrain):
		_terrain = null
	return _terrain


## p (in the world's frame) moved up or down onto the ground, or p itself if there is no terrain or
## the ground is more than MAX_SNAP_M away.
static func under(p: Vector3) -> Vector3:
	var t := terrain()
	if t == null or not t.is_inside_tree():
		return p
	var local := t.to_local(p)
	var y := t.surface_at(local.x, local.z)
	var on := t.to_global(Vector3(local.x, y, local.z))
	if absf(on.y - p.y) > MAX_SNAP_M:
		return p
	return Vector3(p.x, on.y, p.z)
