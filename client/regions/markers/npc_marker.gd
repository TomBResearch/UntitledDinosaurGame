class_name NpcMarker
extends Marker3D
## A person standing in the region: an NPC type from data/npcs/ (its name, look and dialogue). The
## marker is where they stand, on the ground, and its rotation about +Y is the way they face
## (-Z forward, like every Godot node). Exported to the region file as `npcs`
## (docs/architecture/content-pipeline.md); the server makes the NPC and the client draws it from
## entity_enter, so the client never reads these markers. Keep NPCs out of NavigationRegion3D:
## they don't block walking.

## An id from data/npcs/.
@export var npc_id: String = ""
