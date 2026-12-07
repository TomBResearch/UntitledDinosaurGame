# Content pipeline

## Models

Every model is built by a Python script run by headless Blender, exported as `.glb` and committed ([ADR 0025](../decisions/0025-scripted-blender-models.md)). The look, the budgets, scale and naming are in [art.md](../design/art.md).

| Where | What |
|---|---|
| `assets-src/models/<id>.py` | A model's script: builds `client/assets/models/<id>.glb` |
| `assets-src/models/lib/udg_blender.py` | Shared helpers: palette squares, `MeshBuilder` (flat-shaded faces, each on one palette square, with bone weights), shapes (tubes, ellipsoids, spikes, strips), the armature, keyframing from poses, the export and preview renders |
| `assets-src/models/lib/udg_creature.py` | The dinosaurs' helpers: the raptor skeleton, meshes and animations (`RaptorSpec` builds the small raptor or the matriarch), planted actions (each frame's lowest foot put on the ground), stride measuring, and preview renders on a ground plane ([art.md](../design/art.md#the-dinosaurs)) |
| `assets-src/models/valley/props.py` | Shapes shared by the valley's models (blobs, prisms, cones, fronds, discs, mounds, the cave's rock boxes) and their preview renders. Only the valley scripts read it (each lists it as an input), so changing it doesn't make the caveman stale. |
| `assets-src/models/palette.json` | The shared palette: each colour's name and square, the tint row and the creature row |
| `assets-src/concept/` | The concept sheets, for reference only ([art.md](../design/art.md#concept-sheets)) |
| `client/assets/models/` | The built `.glb` files, `palette.png`, `palette.tres` (a matte material on the palette, for props) and `palette_glow.tres` (the palette unlit, for the camp fire's flames) |

**Building:**

```
tools/build-models.py                  # the palette and every model
tools/build-models.py caveman          # the palette and one model
tools/build-models.py --preview DIR    # also render preview PNGs into DIR
tools/build-models.py --check          # is everything committed up to date? (writes nothing)
```

- It needs Blender **5.3** at `/Applications/Blender.app` (or `BLENDER=…`). The palette needs only Python.
- Each script runs from a factory-fresh Blender (`--factory-startup -b --python-exit-code 1`), so no add-on or preference changes the result. A Python error fails the build.
- The output is deterministic: no timestamps, nothing random, and every animation is sampled the same way. A rebuild gives the same bytes.
- Each `.glb` records a SHA-256 of what it was built from (its script, the helpers, `palette.json`, and any `data/` file it reads) in its scene extras (`udg_source_hash`, `udg_source_files`).
- **The fast check** (`tools/check.sh`, Go lane) runs `--check`. It fails if `palette.png` doesn't match `palette.json`, a script has no `.glb` or a `.glb` no script, or a `.glb`'s recorded hash doesn't match its sources. Where Blender 5.3 is installed it also rebuilds every model into a scratch folder and compares bytes (about 2.5 s for the caveman). CI has no Blender, so it checks the hashes only and says so.
- Previews (`--preview`) render each model from the front, side and back, and each animation's key poses, with EEVEE. They're for reviewing, not committed.

**Writing a model script:**
1. Start with `udg.reset_scene()`, make the palette (`udg.Palette()`) and the one material (`udg.palette_material()`).
2. Build each mesh with a `MeshBuilder`: add vertices with their bone weights and faces with a palette colour name (`mb.face(…, "bone")`). Faces are flat-shaded. Keep each mesh's triangle count in the budget; `mb.triangles()` gives it, and the build prints them.
3. For an animated model, make the armature with `udg.armature()` (Blender +Y is the model's front, which is Godot's -Z), then key each animation with `udg.action()` from poses at times. Poses are Euler degrees per bone; the helper turns them into each bone's rest axes, samples a smooth curve through them every frame at 30 fps, and keys only the bones that move. A looping animation keys its closing frame too, so its length is exact.
4. Finish with `udg.export_glb(out, __file__, extra_inputs)`, listing any other file the script reads in `extra_inputs`, so the staleness check covers it.

**In Godot:**
- The `.glb` imports with tangents, LODs and shadow meshes off (`caveman.glb.import`, `items.glb.import`, and the same for each creature). Flat shading needs no tangents, and the caveman's parts are merged at run time. Godot writes a new model's `.import` with them on, so set them off before committing it.
- **Node extras** (custom properties on a Blender object, such as `obj["udg_covers"] = "hands"`) are exported to glTF and imported by Godot as the node's `extras` metadata (`node.get_meta("extras")`), which is how a model tells the client things like what a worn piece covers ([art.md](../design/art.md#naming)).
- `items.glb` has no armature: held items are static meshes the client binds to the caveman's hand itself, and ground items are drawn as they are with `palette.tres`.
- Don't set loop modes or materials in the `.import` file's `_subresources`: Godot then writes every unused slice setting for every animation, about 600 KB of text. The client sets loops in code (`CavemanModel.LOOPING`, `CreatureModel.LOOPING`).
- Godot imports the caveman's 1.5 MB `.glb` to about 320 KB, and `items.glb` (0.67 MB) to about 164 KB, which is what the web download carries.
- **Static models** (the valley's: `trees`, `rocks`, `gathering_spots`, `stations`, `landmarks`, `scenery`) map their one `palette` material to `res://assets/models/palette.tres` in the `.import` file's `_subresources`, so every mesh shares one material. With no animations that entry stays small (each `.import` is about 1.3 KB). Together they import to about 270 KB.
- **Using a model's meshes:** `ModelLibrary` (`client/core/model_library.gd`) loads a `.glb` once and hands out its meshes by name, so a mesh drawn a hundred times is in memory once. In a scene, a `PropModel` (`client/regions/props/prop_model.gd`) shows one mesh by model and name, and a `Scatter` draws many copies with instancing ([The test region](#the-test-region-test_greybox)). Both build their mesh nodes at load time and never save them, so a scene names its meshes rather than carrying them.

**Third-party assets:** none. Every model is made here. Anything from outside would need its source and licence recorded in `assets-src/LICENSES.md` and a new decision.

## Building a region (Godot)

A region is a folder in `client/regions/<region_id>/`. The folder name is the region id.

| Node or scene | Purpose |
|---|---|
| `chunks/chunk_<x>_<z>.tscn` | 64 m terrain and props. The client streams these. *(Comes with the real chunk streaming, after the M0 spike ([ADR 0013](../decisions/0013-region-streaming-web-threads.md)); `test_greybox` is a single scene for now. Keep chunks light: one `MultiMeshInstance3D` per repeated prop mesh, shared meshes and materials in their own files.)* |
| `region.tscn` | Authoring root: instances every chunk, plus the nodes below |
| `NavigationRegion3D` (exactly one) | Baked navmesh. Agent radius 0.4 m, height 1.8 m, max climb 0.4 m, max slope 40°; cell size and height 0.2 m (the project's navigation map uses the same). Parse **static colliders** only. |
| `SpawnPoint` markers | `client/regions/markers/spawn_point.gd`. Kind Player, or Creature with `creature_id` (from `data/creatures/`), count, and its own wander radius and respawn time, where 0 (the default) uses the creature's. Put creature spawns on open ground away from the player spawn; the greybox's raptors are at (-18, 40), its Protoceratops herd at (-16, -22), and the Raptor matriarch's lair on the plateau at (-68, 12, -72), with its camp fire and `RespawnPoint` at the top of the ramp (-42, 12, -58). |
| `RespawnPoint` markers | Where players reappear after dying (the nearest one is used) |
| `ResourceNode` markers | `node_id` from `data/nodes/`. The visual comes from the node definition. Put them on open, walkable ground: players walk to 1.2 m from one. A fishing spot goes on the water just off the bank (about 0.8 m from the water's edge, at the water's height): players walk to the nearest bank and fish from within 2 m. |
| `StationMarker` markers | A station: `station_id` from `data/stations.json`. Instance its scene from `client/regions/markers/`. Each shows its model from `stations.glb` with a `PropModel` (`camp_fire.tscn` also has its unlit flame and a flickering light). Each has a click shape on the node click layer. Put them on the ground, under `Markers`, not under `NavigationRegion3D`: they don't block walking. Players walk to 1.2 m from one to use it. Exported as `stations` with their kind, each kind numbered in scene-tree order; `station_use` names one by its kind and that number. Put camp fires where players rest (respawn points are near them). A new kind of station is a `stations.json` entry, a `StationKind` value and a scene whose root is a `StationMarker`: no exporter or server change. |
| `RegionExit` areas | Target region and entry point id. One `CollisionShape3D` child with a `BoxShape3D`, rotated about +Y only. |
| `EntryPoint` markers | Named arrival points (`entry_id`, unique in the region) for exits and teleports. Yaw is the arrival facing. |
| `NpcMarker` markers | An NPC (`client/regions/markers/npc_marker.gd`): `npc_id` from `data/npcs/`. Put it on the navmesh, under `Markers`; its yaw (rotation about +Y) is the way it faces. Exported as `npcs`. Players talk from within 2 m. |
| `BankMarker` markers | A bank (a Stash Cave). The marker is where a player stands to use it, on the navmesh; put the cave's visual, with a collider, under it, so a click on it finds the bank. Banks are numbered in scene-tree order, by the exporter and the client alike, and `bank_open` names one by that number. |
| `QuestTrigger` areas | `client/regions/markers/quest_trigger.gd`: an `Area3D` with an `area_id` (lower-case, unique across every region) that quests name for a `reach` stage, a kill stage's area or a `use` on the ground ([Quests](#quests)). One `CollisionShape3D` child, a `BoxShape3D` (rotated about +Y only) or a `CylinderShape3D` (upright), not scaled. Exported as `quest_areas` (`{"id", "shape": "box", "pos", "size", "yaw"}` or `{"id", "shape": "cylinder", "pos", "radius", "height"}`); the server checks positions against them. They don't block walking or clicks. |

Marker scripts live in `client/regions/markers/`. Place them anywhere under `region.tscn`.

**Navmesh tips:**

- Water and other no-go ground: a `NavigationObstacle3D` with **Affect Navigation Mesh** and **Carve Navigation Mesh** on. Keep its height range to the water, so banks above it stay walkable. Each obstacle's outline must be convex, so use several along a river.
- Recast doesn't fill closed shapes. Ground enclosed by a box wall or a boulder bakes as a walkable island *inside* it. Put an obstacle with **Affect Navigation Mesh** on (carve off) over the footprint, from below the ground to just above it.
- Flat-topped props taller than 0.4 m become unreachable islands on top. Use pointed or sloped tops, or let the top join walkable ground, like the cave outcrop in `test_greybox`.

### Export

`tools/export-regions.sh [--bake] [region_id ...]` runs `client/tools/export_region.gd` headless and writes `data/regions/<region_id>.region.json` ([ADR 0004](../decisions/0004-navmesh-baked-in-godot.md)). With no ids, it exports every region. The exporter only reads the baked navmesh. After changing level geometry, either bake in the editor (select `NavigationRegion3D`, then **Bake NavigationMesh**, then save) or pass `--bake`, which bakes headless and saves the scene. Commit the scene and its export together.

The exporter refuses a region with no player spawn, no respawn point, an empty navmesh, a navmesh baked for a different agent, markers missing their ids, two `QuestTrigger`s with one `area_id`, or a `QuestTrigger` whose shape isn't one box or upright cylinder.

**Staleness:** each export records `source_hash`, the SHA-256 of `region.tscn`'s bytes. The fast check recomputes it (it hashes only, with no bake or export) and fails if they differ, if a scene has no export, or if an export has no scene. Opening and re-saving the scene in the editor changes the hash even if nothing moved, so re-export after any save. The hash covers `region.tscn` only. When chunks arrive, the hash must cover them too. If you change a marker script in a way that changes the export, re-export every region.

**Region file, format 2:** the full layout and the loader's validation rules are in [world-server.md](world-server.md#region-file-format-2). The exporter writes Godot axes (+Y up) in metres, every number with 3 decimals (millimetres), sorted keys, and markers in scene-tree order, so re-exporting an unchanged scene gives a byte-identical file. `polygons` come straight from `NavigationMesh.get_polygon(i)`; Godot builds them from Recast's detail mesh, so in practice they're all triangles whose vertex heights follow the ground.

### The test region (`test_greybox`)

The M0 greybox, dressed in M7 as the starting valley ([art.md](../design/art.md#the-starting-valley)). It's 200 m × 200 m with:
- rolling hills, the tallest about 15 m
- a 12 m plateau in the north-west, with a cliff on its south side and a walkable ramp on its east
- Grug's cave in the cliff: 15 m wide and 24 m deep inside, with its roof 9 m up and its top level with the plateau (walkable as part of it). Its `Roof`, `WallWest` and `WallEast` are in the `camera_cutaway` group, so inside it the camera cuts away whichever is in its way ([client.md](client.md#camera-orbitcamera)). It's also the future exit to a cave region.
- a river running north to south, with one ford near the middle
- 32 boulders
- M2's trees, rocks and dig sites, and a Stash Cave near the spawn
- M3's fishing spots (two Muddy shallows on the west bank east of the spawn, a Deep pool downstream of the ford) and two camp fires (one beside the spawn, one by the shallows); M4's Knapping stone, 5 m from the spawn fire
- M6's Grug's Cave Problem, under `Markers/GrugsCave`: Grug (an `NpcMarker`) just outside the cave mouth at (-50.5, -14), east of the middle and facing south; 3 small raptors spawned in the middle of the cave at (-55, -29), wandering 6 m; and the `QuestTrigger` `grugs_cave`, a 15 × 10 × 26 m box that is the inside of the cave and stops at the mouth

The navmesh is one connected piece. The terrain is a `HeightMapShape3D`; `HeightmapTerrain` (`heightmap_terrain.gd`) draws it at load time, so the heights are stored once: one mesh on the palette material, coloured by what the ground is (grass in patches, cliff rock on slopes over 40°, sandy banks within 0.5 m of the water, bare earth in its `earth_areas`), with its `paths` laid on top as sandy ribbons and the water's surface (at -0.6 m) wherever the ground dips below it. `height_at(x, z)` gives the ground's height on the collision shape's own triangles.

**How it was dressed.** `client/regions/test_greybox/dress_valley.gd` is a headless tool that loads `region.tscn`, dresses it and saves it:

```
/Applications/Godot.app/Contents/MacOS/Godot --headless --path client -s res://regions/test_greybox/dress_valley.gd
tools/export-regions.sh test_greybox
```

- It sets the ground's palette material, paths and earth areas, and drops the old flat water plane (the ground's mesh draws the water).
- The boulders' cylinder meshes become three boulder models drawn by the `Scatter`, each stretched to its rock's collider and turned as the rock is.
- Grug's cave's walls and roof, and the Stash Cave, become their models (`PropModel`s under the same bodies, so the colliders, the cutaway group, the bank marker and its sign stay).
- It adds `Valley` at the scene's root: the spawn camp (two tents, a drying rack, log seats), the lair (the nest under the matriarch's spawn, a claw stone, standing stones, bones) and the `Scatter`: rocks along the plateau's cliffs, background conifers, cycads, bushes, ferns, grass, flowers, pebbles and reeds, placed by seeded rules ([art.md](../design/art.md#the-starting-valley)).
- It's visual only and moves nothing: every collider, obstacle and marker is where it was, nothing it adds has a collider, and the navmesh is baked from static colliders, so **the navmesh wasn't re-baked** and the export changed only its `source_hash`. It can be run again (it replaces what it added, and the scatter is seeded), but once the valley is dressed by hand in the editor, the scene is the only source.

`Scatter` (`client/regions/props/scatter.gd`) draws each `ScatterLayer` (a mesh and its places as x, z, yaw and scale, standing on the terrain) as one `MultiMeshInstance3D` per 64 m square, or per 32 m square with a visibility range for ground cover (grass and flowers stop drawing beyond 40 m), so a square off screen or out of range costs nothing.

`client/regions/test_greybox/build_greybox.gd` generated the original greybox and *overwrites* the scene when run, dressing included. Don't run it again.

## Content data (`data/`)

[ADR 0011](../decisions/0011-content-as-json-data.md). Items are `data/items.json` (the fields and checks are in [world-server.md](world-server.md#items)). An example item:

```json
{
  "id": "bone_club",
  "name": "Bone club",
  "examine": "A heavy femur. Still smells of raptor.",
  "stackable": false,
  "tradeable": true,
  "options": ["equip", "drop", "examine"],
  "equip": {
    "slot": "main_hand",
    "two_handed": false,
    "requirements": { "strength": 5 }
  }
}
```

A weapon adds a `weapon` block to `equip` (`style`: crush, stab or slash, or `ranged` (a slingshot) or `voodoo` (a staff); `attack_speed_ms`; and for a ranged or voodoo weapon `range_m`, 2–20, and `ammo_tier`, the best ammo of its class it fires), and anything worn can have `bonuses` (`accuracy`, `strength` and `defence`, each by class: `melee`, `ranged`, `voodoo`; zeros left out):

```json
"equip": {
  "slot": "main_hand",
  "weapon": { "style": "crush", "attack_speed_ms": 2400 },
  "bonuses": { "accuracy": { "melee": 8 }, "strength": { "melee": 8 } }
}
```

A weapon's `weapon.special` names its key-4 ability in `data/abilities.json` (the Sharp-tooth dagger's `bleed` and the Raptor's eye staff's `blast`), and anything worn can have `modifiers`, each `{ "ability": "dash", "stat": "distance_pct", "value": 100 }` (no item has one yet). The abilities themselves, and the shortest ground-shape warning, are `data/abilities.json`, which the client also gets for the names and descriptions ([world-server.md](world-server.md#abilities)).

Ammo has an `ammo` block (`class`: `ranged` for shot, `voodoo` for charm stones; `tier`: shot 1 stone to 5 obsidian, charm stones 1 bone, 2 shell, 3 tooth), is stackable and is worn in the `ammo` slot; only ammo goes there. A weapon fires only ammo of its own class. `dataval` checks every ranged and voodoo weapon has some ammo it can fire:

```json
"equip": { "slot": "ammo", "requirements": { "ranged": 20 }, "bonuses": { "strength": { "ranged": 17 } } },
"ammo": { "class": "ranged", "tier": 2 }
```

`start.top_ups` lists later additions to the starting kit by version ([world-server.md](world-server.md#starting-kit-top-ups)). `renames` moves saved items to new ids, by version ([world-server.md](world-server.md#item-renames), [ADR 0021](../decisions/0021-item-renames-on-load.md)): to rename an item, change its id, add a new version mapping the old id to the new one, and update anything else that names it (recipes, drops, the kit).

`options` is the right-click menu in order; the first is what a left click does (never a drop: that examines instead). Later milestones add more fields as they need them, for example `icon`, `model` and `premium`. Until then the loader refuses them, like any unknown field.

**Drawing items:** a worn item is drawn from `gear__<item id>__<body type>` in `caveman.glb`, a held weapon or tool from `held__<item id>` in `items.glb`, and an item on the ground from `ground__<item id>` in `items.glb` ([art.md](../design/art.md#gear)). A new item needs its models added to `assets-src/models/caveman.py` or `items.py`; `tests/test_gear.gd` fails until every equippable item has its model and every item its ground model.

A gathering node, in `data/nodes/<skill>.json` (one file per gathering skill, named after it; the fields and checks are in [world-server.md](world-server.md#gathering)):

```json
{
  "skill": "lumberjacking",
  "action": "Chop",
  "tool": "axe",
  "nodes": [
    {
      "id": "fern_tree",
      "name": "Fern tree",
      "examine": "A tall tree fern. The trunk splits nicely.",
      "level": 1,
      "xp": 25,
      "attempt_ms": 2400,
      "chance": { "base_pct": 45, "per_level_pct": 2, "max_pct": 95 },
      "gives": [{ "item": "logs", "qty": 1, "weight": 1 }],
      "yield": { "min": 3, "max": 6 },
      "respawn_ms": 12000,
      "model": { "shape": "tree", "colour": "#3f7d33", "depleted_colour": "#6b4a2b" }
    }
  ]
}
```

A tool is an item with a `tool` block: `"tool": { "skill": "lumberjacking", "tier": 3, "level": 30, "speed_pct": 150 }`. If it can be wielded, its equip requirement is the same level.

Food is an item with the `eat` option and a `food` block: `"food": { "heal": 30 }`. An item with the `use` option can be used on a station (raw fish on a camp fire, a herb on a brewing pot).

A potion is an item with the `drink` option and a `potion` block: each boost raises a skill by `levels` plus `pct`% of the drinker's level, for `duration_ms` ([herbology.md](../design/herbology.md), [world-server.md](world-server.md#boosts-herbology)):

```json
"potion": { "duration_ms": 300000, "boosts": [{ "skill": "strength", "levels": 2, "pct": 10 }] }
```

A nodes file without a `tool` has nodes picked by hand: `data/nodes/herbology.json` (herb patches, the `herb_patch` shape).

A recipe, in `data/recipes/<skill>.json` (one file per processing skill, named after it; the fields and checks are in [world-server.md](world-server.md#making-things-cooking)). Stations are listed in `data/stations.json`, in the protocol's `StationKind` order:

```json
{
  "skill": "cooking",
  "action": "Cook",
  "recipes": [
    {
      "id": "lungfish",
      "station": "camp_fire",
      "level": 1,
      "xp": 30,
      "action_ms": 2400,
      "inputs": [{ "item": "raw_lungfish", "qty": 1 }],
      "outputs": [{ "item": "lungfish", "qty": 1 }],
      "fail": {
        "chance": { "base_pct": 50, "per_level_pct": 2.5, "min_pct": 0 },
        "outputs": [{ "item": "burnt_fish", "qty": 1 }]
      }
    }
  ]
}
```

The format is meant for M4's Crafting and Weapon-Crafting too: several inputs and outputs (up to 8 each), a workbench station, and no `fail` block (it never fails). Tools a recipe needs but doesn't use up (a knife) can be added as a `tools` list when the first recipe needs one.

A drop table:

A creature, `data/creatures/<id>.json` (one per file, named after its id; the fields and checks are in `server/internal/combat/creature.go`, the behaviour in [world-server.md](world-server.md#combat)). Only its id, name, examine text, combat level and `model` reach the client, through the generated `creatures.json`; its stats stay on the server:

```json
{
  "id": "small_raptor",
  "name": "Small raptor",
  "examine": "Knee-high and all teeth. It minds its own business, unless you don't.",
  "hitpoints": 30,
  "attack": { "level": 2, "accuracy": 0, "max_hit": 6, "style": "slash", "speed_ms": 2400 },
  "defence": { "level": 1, "melee": 0, "ranged": 0, "voodoo": 0 },
  "walk_speed_m_s": 2.0,
  "run_speed_m_s": 4.0,
  "wander": { "radius_m": 6, "min_ms": 4000, "max_ms": 12000 },
  "leash_m": 14,
  "respawn_ms": 30000,
  "xp_pct": 100,
  "drops": "small_raptor",
  "model": { "shape": "small_raptor", "colour": "#8a7a3f", "scale": 1.0 }
}
```

Two optional fields make a creature more than a wanderer: `aggressive_m` (above 0, it attacks any player who comes that close; under `leash_m`) and a `boss` block (the checks are in `server/internal/combat/boss.go`, the behaviour in [world-server.md](world-server.md#bosses)). The Raptor matriarch's, in short:

```json
"aggressive_m": 8,
"boss": {
  "attacks": [
    { "id": "pounce", "at": "target", "leap": true, "range_m": 12,
      "shape": { "kind": "circle", "radius_m": 2.5 },
      "warn_ms": 1000, "damage": 20, "every_ms": 10000, "first_ms": 3000,
      "repeat": { "below_hp_pct": 50, "times": 2, "gap_ms": 1200 } },
    { "id": "tail_sweep", "at": "self", "range_m": 4.5,
      "shape": { "kind": "ring", "inner_m": 1.0, "radius_m": 4.5 },
      "warn_ms": 1400, "damage": 30, "every_ms": 15000, "first_ms": 7000 }
  ],
  "call": { "below_hp_pct": 50, "creature": "small_raptor", "count": 2 }
}
```

Each attack: `at` is `target` (the shape goes where the target stands; `leap` makes the boss jump onto it, landing as it lands) or `self` (round the boss; a cone or line faces the target); it's only cast while the target is within `range_m`; `shape` is a ground shape's kind and sizes (`radius_m`, `inner_m`, `angle_deg`, `length_m`, `width_m`); `warn_ms` must be at least `abilities.json`'s `ground_shapes.min_warn_ms` (checked by `content`); `damage` is fixed; `every_ms` (longer than `warn_ms`) and `first_ms` time it from the start of a fight; `repeat` casts it `times` times in a row, `gap_ms` apart, at or below `below_hp_pct` of its HP. `call` brings `count` of an ordinary creature (not a boss), once a fight. Shapes are server-only, like the rest of a creature's stats.

`model.shape` is the model the client draws, `client/assets/models/<shape>.glb`: `small_raptor`, `protoceratops` or `raptor_matriarch` (`creatureShapes` in `server/internal/combat/creature.go`, `CreatureModel.MODELS` on the client). `colour` colours its body through the palette's creature row, and `scale` sizes it ([art.md](../design/art.md#the-dinosaurs)). A boss's attack ids are also the names of the model's animations for them (`pounce`, `tail_sweep`). `drops` names the creature's drop table in `data/drops/` (leave it out for a creature that drops nothing). The combat rules themselves are `data/combat.json`, which is server-only ([world-server.md](world-server.md#combat)).

### Quests

A quest, `data/quests/<id>.json` (one per file, named after its id; the checks are in `server/internal/quest/quest.go`, the behaviour in [world-server.md](world-server.md#quests) and the design in [quests.md](../design/quests.md)). This one is the test quest `test_den` (`server/internal/quest/testdata/quests/`), the shape of the first real quest, `data/quests/grugs_cave_problem.json`:

```json
{
  "id": "test_den",
  "name": "Test den",
  "premium": false,
  "start": "Someone at the test camp wants raptors cleared out.",
  "requirements": { "skills": [{ "skill": "lumberjacking", "level": 5 }], "quests": [] },
  "stages": [
    { "journal": "Kill the 3 small raptors in the test den.",
      "until": { "kill": { "creature": "small_raptor", "count": 3, "area": "test_den" } } },
    { "journal": "The den is clear. Bring Test Grug 3 bones.",
      "until": { "bring": { "npc": "test_grug", "items": [{ "item": "bones", "qty": 3 }] } } }
  ],
  "complete": "Test Grug was pleased with the bones.",
  "rewards": { "xp": [{ "skill": "crafting", "xp": 200 }], "items": [{ "item": "shell_necklace", "qty": 1 }], "quest_points": 1 }
}
```

- `name` is 1–40 characters; `start`, `complete` and each stage's `journal` 1–600. 1–50 stages, at most 400 quests, and at most 65,535 quest points in all.
- `requirements.skills` are base levels (1–100); `requirements.quests` must exist, can't loop back to the quest itself, and a free quest can't need a premium one.
- `until` has exactly one of:
  - `talk`: `{ "npc", "option"? }`. With no option, moves on when you start talking to that NPC. With one (an option id in that NPC's dialogue, or its number if it has none), moves on only when you pick it.
  - `kill`: `{ "creature", "count", "area"? }`. `count` 1–1,000; `area` a `QuestTrigger` id.
  - `bring`: `{ "npc", "items" }`. Starting to talk to the NPC with all the items takes them and moves on, before their first line is chosen.
  - `have`: `{ "items" }`. Moves on when you hold them all (nothing is taken).
  - `reach`: `{ "area" }`.
  - `use`: `{ "item", "npc" | "creature" | "node" | "area", "consume"? }`. Exactly one target; `area` means the ground inside it. `consume` uses one up.
  - Leave `until` out for a stage only dialogue moves on.
- NPC and option ids are lower-case ids (`^[a-z][a-z0-9_]{1,47}$`) (an option with no id is named by its number); NPCs must be in `data/npcs/`. `items` lists have each item once, `qty` at least 1, and at most 30 of an item that doesn't stack (it must fit in the inventory).
- `rewards`: `xp` (1 up to the XP cap each), up to 10 `items`, and `quest_points` 0–50.
- `dataval` checks every reference (skills, items, creatures, nodes, NPCs, quest areas in some region, and a talk stage's option in that NPC's dialogue), that a quest area id is in only one region, and that every quest a dialogue names (`data/dialogue/`: a quest condition, `start_quest` or `set_stage`) is in `data/quests/`.
- **The client copy**, `client/data/quests.json`, has each quest's id, name, premium flag, start and complete text, requirements, rewards, and each stage's journal text with only a kill stage's `count`: the journal shows progress ("2/3"), and nothing else about what moves a stage on leaves the server (rule 2).

### Drop tables

A drop table, `data/drops/<id>.json` (one per file, named after its id; server-only, the checks are in `server/internal/drops`, the behaviour in [world-server.md](world-server.md#drop-tables), and [ADR 0020](../decisions/0020-drop-tables-and-rare-drop-audit.md)):

```json
{
  "id": "small_raptor",
  "always": [{ "item": "bones", "qty": 1 }],
  "rolls": 1,
  "out_of": 100,
  "table": [
    { "item": "shells", "qty": [3, 12], "weight": 40 },
    { "item": "small_tooth", "qty": [1, 2], "weight": 25 },
    { "item": "flint", "qty": 1, "weight": 14 },
    { "nothing": true, "weight": 20 },
    { "item": "razor_sharp_tooth", "qty": 1, "weight": 1 }
  ]
}
```

- `always` drops on every kill. Then `table` is rolled `rolls` times (1–10): each roll picks one entry, an entry with weight `w` on `w` in `out_of` rolls. **The weights must add up to `out_of` exactly**; give the rest to a `nothing` entry (which has only a weight). The razor-sharp tooth above is 1 in 100.
- `qty` is a number or `[min, max]`, picked evenly. At least 1; an item that doesn't stack can drop at most 30 (each lands as its own ground item).
- **Rare** isn't written down: an entry that comes, on average, once in 100 kills or fewer (`rolls × weight × 100 <= out_of`) is rare, and gets the announcement and audit row.
- `dataval` refuses an unknown item, an impossible quantity, weights that don't add up, a creature naming a table that doesn't exist, and a table no creature uses.
- The wiki shows each creature's table on its page (`wiki/<id with hyphens>.md`, between `drop-table` markers), generated by `tools/emit-wiki.sh`, with rarity in words: Always, Common (1 in 10 kills or better), Uncommon, Rare (1 in 100 or rarer). The exact chances stay here.

### Hunting tasks

`data/hunting.json` (server-only; the checks are in `server/internal/hunting`, the behaviour in [world-server.md](world-server.md#hunting)):

```json
{
  "points": { "per_task": 10, "streak_every": 10, "streak_task": 50, "skip_cost": 30 },
  "tasks": [
    { "creature": "small_raptor", "hunting_level": 1, "combat_level": 1, "min_kills": 15, "max_kills": 30 }
  ]
}
```

- `tasks` are the creatures a Hunting task can name. A player qualifies for one at that Hunting level **and** combat level, and gets `min_kills` to `max_kills` kills, picked evenly. Each kill gives Hunting XP equal to the creature's `hitpoints`, so there's no XP number here.
- `points`: `per_task` for finishing a task, `streak_task` instead for every `streak_every`-th task in a row, and `skip_cost` to skip one (which resets the streak).
- A creature file can set `hunting_level`: the Hunting level a player needs to damage it at all (0 or left out: none; at most `max_level`). A task can't name a creature for less than its `hunting_level`.
- `dataval` refuses an unknown creature, one listed twice, levels outside 1 to the cap (combat level up to 300), an empty or backwards kill range, negative points, and a `skills.json` without a `hunting` skill.
- The wiki's `hunting.md` shows the tasks (`hunting-tasks` markers, with each creature's Hunting XP) and the points (`hunting-points`), generated by `tools/emit-wiki.sh`.

### NPCs and dialogue

An NPC type is `data/npcs/<id>.json`, and its conversation `data/dialogue/<id>.json` (one per file, named after its id; the checks are in `server/internal/dialogue`, the behaviour in [world-server.md](world-server.md#npcs-and-dialogue)). Grug, of Grug's Cave Problem:

```json
{
  "id": "grug",
  "name": "Grug",
  "examine": "A sleepy caveman with a sore toe. His cave is just behind him.",
  "dialogue": "grug",
  "model": {
    "shape": "caveman",
    "look": { "bodyType": "broad", "skinTone": "tone_3", "hairStyle": "shaggy", "hairColour": "black", "beard": "short" },
    "worn": ["pelt_loincloth", "fur_cape"]
  }
}
```

`model` is the placeholder look: the `caveman` shape, `data/appearance.json` ids (a part left out is the default) and worn item ids. The client gets the name, examine text and look in `client/data/npcs.json`.

A dialogue is a start node and a map of nodes, each a line (`text`, then `options` or `next`) or a `branch`. Part of Grug's (`data/dialogue/grug.json`):

```json
{
  "id": "grug",
  "start": "start",
  "nodes": {
    "start": { "branch": [
      { "if": [{ "quest": "grugs_cave_problem", "stage": 1 }], "node": "fish" },
      { "if": [{ "quest": "grugs_cave_problem", "min": 255 }], "node": "done" },
      { "node": "hello" }
    ] },
    "hello": {
      "text": "Raptors in Grug's cave! Grug no sleep!",
      "options": [
        { "id": "help", "text": "I'll clear them out for you.", "if": [{ "quest": "grugs_cave_problem", "stage": 0 }],
          "do": [{ "start_quest": "grugs_cave_problem" }], "next": "plan" },
        { "text": "Bye." }
      ]
    },
    "done": {
      "text": "Cave quiet. Grug sleep like rock.",
      "options": [
        { "text": "I lost my fur cape.", "if": [{ "item": "fur_cape", "qty": 1, "anywhere": true, "not": true }],
          "do": [{ "give": "fur_cape" }], "next": "new_cape" },
        { "text": "Bye." }
      ]
    }
  }
}
```

- **Conditions** (`if`, on an option or a branch target), each one of: `{"quest": id, "stage": n}` or `{"quest": id, "min": a, "max": b}` (0 is not started; `max` 0 means no limit), `{"item": id, "qty": n, "anywhere": true}` (inventory, or with `anywhere` also equipment and the bank), `{"skill": id, "level": n}`, `{"check": name}`. Add `"not": true` to turn one round.
- **Effects** (`do`, on an option; all or nothing), each one of: `{"give": id, "qty": n}`, `{"take": id, "qty": n}`, `{"start_quest": id}`, `{"set_stage": id, "stage": n}`, `{"action": name}`. `qty` defaults to 1.
- **Options** can have an `id`, which the quest engine sees when it's picked (its number if not set). An option with no `next`, or a line with no options and no `next`, ends the conversation.
- `check`, `action` and `{name}` placeholders other than `{player}` are hooks another engine registers (Hunting's, in wave 2); the world refuses to start if a dialogue uses one nobody registered.
- `dataval` refuses unknown fields, ids, items and skills, a branch whose last target has conditions or whose other targets have none, branch loops, nodes nothing reaches, a line over 400 characters or an option over 80, more than 4 options, a line with both options and `next`, an NPC naming a dialogue that doesn't exist, and a dialogue no NPC uses.

## Sound

Every sound is ours, synthesised from a text recipe; there's no recorded or downloaded audio, and no music yet ([ADR 0024](../decisions/0024-synthesised-sound.md)).

1. Write or change a recipe: `assets-src/audio/<id>.json`.
2. Run `tools/synth-audio.py` (or `tools/synth-audio.py <id> ...` for some). It writes `client/assets/audio/<id>.wav` with nothing but the Python 3 standard library.
3. Commit the recipe and the `.wav` together. Godot imports the `.wav` on its own (QOA compressed, its default; commit the `.wav.import` it makes for a new sound).
4. A new sound also needs its id in `SoundMap` (`client/audio/sound_map.gd`) and something that plays it ([client.md](client.md#sound)). A test fails if a `.wav` isn't in `SoundMap.ALL`, or an id in it has no file.

The fast check runs `tools/synth-audio.py --check`: it builds every sound in memory and fails if any committed `.wav` differs from its recipe by a single byte, is missing, or has no recipe. The output is deterministic: random numbers come from a generator seeded from the sound id, the layer and its `seed`.

**Output:** mono, 16-bit PCM WAV at the recipe's `rate`, peak-normalised so the loudest sample is at `peak_db`. Keep sounds short: the whole set is about 550 KB of WAV and 113 KB in the web download.

### Recipe format

A recipe is a JSON object. Unknown fields are refused, so a typo fails the check.

| Field | Meaning | Default |
|---|---|---|
| `about` | What the sound is (required) | |
| `length_s` | Length in seconds (0.01 to 20) | required |
| `rate` | Sample rate (Hz). 22,050 suits effects; the ambient loop uses 16,000 to stay small. | 22050 |
| `peak_db` | The loudest sample, in dB below full scale. This sets how loud each sound is next to the others: effects −3 to −12, the ambient loop −17. | −1 |
| `loop` | Make a seamless loop: the sound is rendered `crossfade_s` longer, and the extra tail is faded over the start. The `.wav` gets a `smpl` loop chunk, which Godot plays as a forward loop. | false |
| `crossfade_s` | The loop's crossfade | 0.5 |
| `layers` | The parts of the sound, mixed together (below) | required |

Each **layer**:

| Field | Meaning |
|---|---|
| `about` | A note on what the layer is for |
| `wave` | `sine`, `triangle`, `square`, `saw` or `noise` |
| `noise` | For `noise`: `white`, `pink` (softer) or `brown` (deep rumble). Default `white`. |
| `hz`, `to_hz` | The pitch, gliding (exponentially) to `to_hz` over the layer if given. Not for noise. |
| `start_s`, `length_s` | When the layer starts, and how long it lasts. By default it lasts as long as its envelope, or to the end. |
| `gain_db` | The layer's level against the others. Default 0. |
| `env` | `{attack_s, hold_s, decay_s}`: a straight rise over `attack_s` (default 0.002), full level for `hold_s`, then a fall to −60 dB over `decay_s`. No `env` means full level throughout. |
| `filter` | `{type, hz, to_hz, q, lfo_hz, lfo_depth}`: a `lowpass`, `highpass` or `bandpass` filter at `hz`, gliding to `to_hz`, with resonance `q` (default 0.707), wobbling ±`lfo_depth` of its frequency `lfo_hz` times a second. |
| `tremolo` | `{hz, depth}`: the level dips by up to `depth` (0 to 1), `hz` times a second |
| `vibrato` | `{hz, depth}`: the pitch wavers by ±`depth` (a fraction), `hz` times a second |
| `hits` | Play the layer several times: a list of `{at_s, hz, gain_db}`, each a start time with an optional pitch (for notes of a tune) and level |
| `scatter` | Play the layer `count` times at random times between `from_s` and `to_s`, each pitch shifted by up to ±`hz_jitter` (a fraction) and up to `gain_jitter_db` quieter: birdsong, bubbles |
| `seed` | Change it to get different random noise and scatter for the same recipe |

For example, the footstep:

```json
{
  "about": "One footstep on earth and grass: a soft low thump with a little crunch on top.",
  "length_s": 0.16,
  "peak_db": -8,
  "layers": [
    { "about": "The heel landing", "wave": "noise", "noise": "brown", "env": { "attack_s": 0.003, "decay_s": 0.1 }, "filter": { "type": "lowpass", "hz": 700, "to_hz": 220 } },
    { "about": "Grass and grit", "wave": "noise", "gain_db": -16, "env": { "attack_s": 0.002, "decay_s": 0.045 }, "filter": { "type": "bandpass", "hz": 2600, "q": 1.2 } }
  ]
}
```

### The sounds

| Id | What it is | Plays for |
|---|---|---|
| `step` | A footstep on earth | Each footfall of a walking player in range |
| `hit`, `miss` | A thud with a crack; a whoosh | `hit` (amount above 0, or 0) |
| `death` | A falling groan and the body landing | `died`, for players and creatures |
| `chop`, `mine`, `dig`, `splash`, `pick` | An axe in wood; a pick on stone; a shovel in earth; a splash with bubbles; leaves rustling and a stem snapping | Each gathering swing: Lumberjacking, Excavating, Digging, Angling (every third swing) and Herbology |
| `eat` | Three crunchy bites | `ate` |
| `level_up` | A rising xylophone and flute jingle | `level_up` |
| `click` | A tiny wooden tick | Every button and menu choice |
| `ambient_valley` | Wind, insects and the odd bird, looped every 8 s | Always, in the starting valley |

## Generated outputs

| Output | Made by | Committed? |
|---|---|---|
| `client/data/*.json`, `client/data/nodes/*.json` and `client/data/recipes/*.json` (client-safe subset), `client/data/creatures.json` (each creature's id, name, examine text, combat level and look) and `client/data/npcs.json` (each NPC's id, name, examine text and look; never dialogue) | `dataval --emit-client` | No, built in check and export |
| `client/net/proto/*.gd`, `server/internal/proto/*.go` | `protogen` | Yes, checked for staleness |
| `data/regions/*.region.json` | `export_region.gd` | Yes, checked for staleness |
| `client/assets/audio/*.wav` (every sound, from `assets-src/audio/*.json`) | `tools/synth-audio.py` | Yes, checked for staleness (rebuilt and compared byte for byte) |
| `client/assets/models/*.glb` (every model, from `assets-src/models/*.py`) and `palette.png` (from `palette.json`) | `tools/build-models.py` | Yes, checked for staleness (source hashes everywhere; rebuilt and compared byte for byte where Blender 5.3 is installed) |
| The XP table in `wiki/levels-and-xp.md` (between its `xp-table` marker comments), the nodes and tools tables on each gathering skill's page (`wiki/<skill>.md`, between its `gathering-tables` markers), the recipe table on each processing skill's page (`recipe-table`; a skill's page is its display name in lower case, so Weapon-Crafting's is `wiki/weapon-crafting.md`), the melee weapons a processing skill makes, with their style, speed, melee bonuses and wield levels (`weapon-table`, only on pages that have the markers' skill making weapons), the slingshots and shot it makes (`slingshot-table` and `shot-table`, with what each slingshot fires up to and what fires each shot), the same two tables for every slingshot and shot on `wiki/ranged.md` (markers naming only `data/items.json`), the food table in `wiki/cooking.md` (`food-table`), the Hunting task and points tables in `wiki/hunting.md` (`hunting-tasks`, `hunting-points`), and the drop table on each creature's page (`wiki/<creature id with hyphens>.md`, between its `drop-table` markers) | `tools/emit-wiki.sh` (`dataval -emit-wiki`) | Yes, checked for staleness (`dataval -check-wiki` in the fast check) |
