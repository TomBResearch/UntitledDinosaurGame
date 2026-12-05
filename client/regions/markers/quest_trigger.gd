class_name QuestTrigger
extends Area3D
## A named place for quests: "reach the cave", "kill 3 raptors inside the cave"
## (docs/design/quests.md). Needs one CollisionShape3D child with a BoxShape3D (rotated about +Y
## only) or a CylinderShape3D (upright), not scaled. Exported to the region file as `quest_areas`
## (docs/architecture/content-pipeline.md). Quests in data/quests/ name it by `area_id`; the server
## decides who is inside it. The client never uses it.

## The area's id: lower-case letters, digits and underscores, unique among every region's areas.
@export var area_id: String = ""


func _ready() -> void:
	# Only the server cares who is inside; the client needn't track it.
	monitoring = false
	monitorable = false
