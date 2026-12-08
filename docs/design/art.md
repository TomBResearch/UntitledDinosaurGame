# Art

How the game looks, and the rules every model follows. How models are built is in [content-pipeline.md](../architecture/content-pipeline.md#models); why it's done this way is in [ADR 0025](../decisions/0025-scripted-blender-models.md).

## The look

- **Chunky, friendly and low-poly.** Big hands and feet, round heads and big shapes. Nothing is realistic, gory or thin. The concept sheets in `assets-src/concept/` show the look.
- **Flat-shaded with visible facets.** Every face is one colour. There are no smooth normals, normal maps, painted detail or gradients. Light and shadow show the shape.
- **One shared palette.** Every model takes its colours from one small texture, [`client/assets/models/palette.png`](../../client/assets/models/palette.png). Each face's UVs sit in the middle of one square, so the face is that square's colour. A new colour is a new square in [`palette.json`](../../assets-src/models/palette.json), never a new texture.
- **Matte.** Roughness 1, no specular and no metal. The Compatibility renderer draws it cheaply, and it reads well at the camera's distance.
- **Readable from above.** The camera looks down from 10–20 m, so silhouettes and colour blocks matter more than small detail. A part smaller than about 3 cm is usually not worth its triangles.

## Colour

The palette is 16×16 squares of 8 px (128×128 px). It's drawn from `palette.json` by `tools/build-models.py` with no art tool.

| Rows | What |
|---|---|
| 0 | The valley's colours, sampled from the 14-colour strip on `valley-mood.png`: grass, path sand, earth, water, leaves, pine, bark, rock, sky, haze and fire. |
| 1 | The caveman's and his gear's: pelt, hide, fur, bone, sinew, wood, eyes, mouth, stone and shell. |
| 2 | The material tiers, from `materials.png` and `tiers.png`: the light stone, bone's shade, flint and its pale crust, pink and grey granite, basalt and its lit facets, obsidian and its purple glint, and the yellow band on obsidian tools. |
| 3 | The woods, from `materials.png` and `trees.png`: each wood's bark and cut end (fern with its moss, hardwood, pine, hornbeam, ginkgo, redwood), and dark wood for handles in shade. |
| 4 | Items on the ground, from `props.png`: raw, cooked and burnt fish and their bellies, the raptor's eye, horsetail, ginkgo leaves, magnolia, Protoceratops hide, fossil rock, ammonite, and the three tonic pots. |
| 5 | Gear extras: lit hide, the ring's pearl, shell ridges and charm stones. |
| 6 | **The creature row.** Like the tint row, these squares aren't drawn from the texture: a creature's shader colours them from its data colour (see [The dinosaurs](#the-dinosaurs)). |
| 7 | The dinosaurs' fixed colours: the raptors' yellow eyes, claws and the small raptor's rust crest. |
| 8 | Free for more dinosaurs. |
| 9 | The valley's woods and leaves: bark (brown, dark, grey, olive, red), cut wood, palm trunks, broad leaves, ginkgo and fronds. |
| 10 | Rock: plain and chalk, flint, granite, basalt, obsidian (with its edge and shine), the cliff's lit and shaded faces, and moss. |
| 11 | Gathering spots: muddy and pool water, ripples, mud banks, dug earth, sandstone, fossil, horsetail, magnolia and twigs. |
| 12 | The camps: flame, flame core and embers, clay, brew, tent hide, curtain, basket, ochre, bedding, rope and the cave's dark. |
| 13 | The ground and scenery: two more grass greens, bush greens, white and yellow flowers, bank sand, pebbles, nest straw, and pine highlights. |
| 14 | Free. |
| 15 | **The tint row.** These squares aren't drawn from the texture. The caveman's shader colours them from the look's skin tone and hair colour (see below). |

Unused squares are magenta, so a face with a missing colour stands out. Each colour's `id` is used once: the build stops on a repeat, because a model would silently take the later one.

**Skin and hair come from data, never from the art** (rule 3). The colours a player picks are in [`data/appearance.json`](../../data/appearance.json). The model only says which tint each face takes. Each tint mixes the skin tone towards the hair colour, scales it, then lightens it:

| Tint | Used for | Mix to hair | Scale | Lighten |
|---|---|---|---|---|
| skin | skin | 0 | 1 | 0 |
| skin_shade | ears | 0 | 0.8 | 0 |
| hair | hair, beards, brows | 1 | 1 | 0 |
| hair_shade | the hair's under-layers | 1 | 0.72 | 0 |
| stubble | stubble (hair showing skin through it) | 0.45 | 0.92 | 0 |
| hair_light | the hair's highlights | 1 | 1 | 0.18 |
| skin_dark | the smile line | 0 | 0.45 | 0 |

So a new skin tone or hair colour is a line in `appearance.json`, with no model rebuild.

## Light

Every outdoor scene and the character preview use the same daylight, from [`client/core/lighting.gd`](../../client/core/lighting.gd): a sun at energy **0.45** that casts shadows, and ambient light (0.75, 0.8, 0.85) at energy **0.25**, with no tonemapping. `tests/test_lighting.gd` checks the region and the preview use it.

**Why so low.** In the Compatibility renderer, a directional light that casts shadows is drawn in its own pass, and that pass is added to the ambient pass *after* both are turned into sRGB. So light adds up brighter than it would in linear light. Measured on the caveman's chest, turned to the game camera:

| Light | What the pale skin tone (`tone_1`, #f2d0b1) came out as |
|---|---|
| Ambient white at 1.0, no sun | #f2d0b1 exactly, as every other colour (the shader and palette are right) |
| Sun 1.0 with shadows, ambient 0.5 (before) | Washed out to near-white: about 1.37 times its brightness, clipped |
| Sun 1.0 without shadows, ambient 0.5 | 0.99 times (the extra pass is what adds it up) |
| **Sun 0.45 with shadows, ambient 0.25 (now)** | **#eed1b5, 1.0 times** |

Under the daylight, skin tones and hair colours come out at 0.83–1.04 times their data colour's brightness from the game camera, and the darkest (`tone_6`, black hair) a little darker. A face turned straight at the sun is about 1.16 times. The rest of the scene is darker than before for the same reason; its colours now read as the palette's. Check a change with a render before changing these numbers: the headless tests can't render.

## Scale

1 unit is 1 metre in Blender, Godot and the server. Blender's +Z is Godot's +Y (up). A model faces **+Y in Blender**, which the glTF exporter makes **-Z in Godot**, and his right hand is on +X.

| What | Size |
|---|---|
| The caveman (Sturdy) | 1.75 m to the top of his head, about 1.85 m with hair. His head is about 0.47 m from chin to crown, so he's about 3.7 heads tall, chunky and short-legged like the concept. The navmesh agent is 1.8 m tall and 0.4 m in radius. |
| Body types | Width and height from `appearance.json` (Lean 0.85 × 1.04, Broad 1.2 × 0.97). Width is built into each body's mesh; height stretches the whole model in the client. |
| His hand | His grip is at 0.56 m when standing. |
| Small raptor | About 0.62 m at the hip, 1.1 m to the top of its head and 2.1 m from snout to tail: up to the caveman's chest, as on its concept sheet. |
| Protoceratops | About 0.95 m to the top of its frill, 0.75 m at the hips and 1.8 m long: sheep-sized, a deep barrel body on short thick legs, with a big head and a broad frill. |
| Raptor matriarch | **About 2 m to the top of her head** (owner decision, 2026-12-07), at her data scale (1.8): about 1.2 m at the hip, 2.3 m to the top of her mane and 4.2 m from snout to tail, so she looks down on the caveman. Her concept sheet draws her bigger, about twice the caveman's height; that drawing is **not** the size to build to. Her model's `size` (0.78) keeps her head about 2 m up with her longer legs, and her data scale stays 1.8. |
| Trees | 4–8 m for the resource trees (the Redwood about 9 m), and up to 8 m for the background conifers. |
| Resource nodes and stations | Waist to head height, so the caveman reads as working on them. |

The ground is at 0. A model's origin is between its feet (or under its middle, for props).

**Props face the other way.** A prop with a front (a tent's door, the Stash Cave's mouth, the claw stone's marks) faces **-Y in Blender, +Z in Godot**, as the greybox's Stash Cave did, so a prop placed unturned shows its front to the camera's usual side. A fishing spot's origin is at the water's surface; a piece of Grug's cave has its collider box's middle as its origin.

## Budgets

These are the per-model budgets. The whole-scene ones (draw calls, triangles and download) are in [client.md](../architecture/client.md#rendering-budgets-desktop-browser-first-target).

| Model | Triangles | Draws | Notes |
|---|---|---|---|
| The caveman, with all he wears and holds | **3,000** | 1, plus 1 for his shadow | Body 912, legs 216, hands 210, feet 216; hair up to 312; beard up to 178; worn pieces 24–252; held items 55–198. Gloves, boots and leggings replace the hands, feet and legs, and the cap swaps the hair for its shorter cut, so a full hide set costs about what bare skin does. The heaviest caveman (a topknot, a long beard, the tunic, loincloth, cape, shell necklace and ring, and the Raptor's eye staff) is **2,944**. A GUT test checks every look with the heaviest kits. |
| Small creature | 2,000 | 1, plus 1 for its shadow | The small raptor 932, the Protoceratops 1,396. A GUT test checks each. |
| Large creature or boss | 8,000 | 1, plus 1 for its shadow | The Raptor matriarch 1,532. Low-poly like the rest, so she's well under. |
| Held weapon or tool | 55–200 | Merged into the caveman | |
| Item on the ground | 30–160 | 1 each | Only your own drops are on the ground, so there are never many. |
| Prop, station or resource node | 50–800 | 1 | Valley rocks 51–230, gathering spots 150–600, stations 160–480 |
| Tree | up to 1,200 | 1 | The resource trees are 80 (Pine) to 455 (Ginkgo); stumps about 100 |
| Landmark | 1,500 | 1 | A piece of Grug's cave, the Stash Cave (704), the lair's nest (974) |
| Scattered scenery | up to 200 | Instanced: one draw per cell it's in | Grass 18, pebbles 40, conifer 60, flowers 73, fern 84, bush 102, boulders 112–180 |

- **One material and one texture** per model: the palette. No other textures.
- **Animations** are 30 fps, every frame keyed. Only the bones that move are keyed.
- **A model's `.glb`** should stay under about 1.5 MB. Godot's import is about a quarter of that, and the web download is the import, compressed. The caveman, with every body's gear and the carry animations, is 1.54 MB (320 KB imported); `items.glb` is 0.67 MB (164 KB imported).

## Naming

| What | Name |
|---|---|
| Model script | `assets-src/models/<id>.py`, building `client/assets/models/<id>.glb` |
| Shared Blender helpers | `assets-src/models/lib/udg_blender.py`, and `lib/udg_creature.py` for the dinosaurs |
| Meshes in a `.glb` | `<group>__<option>` (`body__sturdy`, `legs__lean`, `hair__topknot`, `hair__topknot__capped`, `beard__long`), and `gear__<item id>__<body type>` for worn gear made for each body. In `items.glb`: `held__<item id>` (under an empty named `main_hand` or `off_hand`) and `ground__<item id>` |
| Node extras | `udg_covers` on a worn piece: the body part it takes the place of (`hair`, `hands`, `feet`, `legs`). `udg_carry: "upright"` on a held item he carries upright. Godot imports them as the node's `extras` metadata. |
| Bones | Lower case, `_r` and `_l` for his right and left: `hips`, `spine`, `chest`, `neck`, `head`, `upperarm_r`, `forearm_r`, `hand_r`, `thigh_r`, `shin_r`, `foot_r`, and the same with `_l`. The root is `root`. |
| Gear sockets | `socket_<name>`: bones that don't bend the mesh and only hold gear (see below); `socket_main_hand__<body type>` and `socket_off_hand__<body type>` for each body's grip |
| Animations | Lower case: `idle`, `walk`, `run` (and their `_carry` versions), `attack_<style>`, `hit`, `die`, `cast`, and the gathering ones by what he does (`chop`, `mine`, `dig`, `fish`, `pick`, `make`). A creature's own moves are named by its attack ids in data (`pounce`, `tail_sweep`), and `call`. |
| Palette colours | Lower case words, as in `palette.json`: `pelt`, `bone`, `rock_slate` |
| A resource node's meshes | `<node id>` and `<node id>__depleted` (`fern_tree`, `fern_tree__depleted`), in `trees.glb`, `rocks.glb` or `gathering_spots.glb` |
| A station's meshes | `<station id>` (`camp_fire`), and `<station id>__<part>` for a part drawn apart (`camp_fire__flame`, unlit) |
| Landmark and scenery meshes | `<landmark>__<part>` (`grugs_cave__wall_west`) or a plain name (`tent`, `boulder_a`) |

Ids match `data/` where there is one (item ids, appearance ids, creature ids).

## Files

- **Model scripts are the source.** A model is built by a Python script run by headless Blender, so every model can be rebuilt from the repo, and a change shows as a readable diff. The Blender MCP is for looking at the work, never for making it.
- **Built `.glb` files are committed**, and the fast check fails if one is out of date with its script.
- **Concept art** (`assets-src/concept/*.png`) is committed in plain git. It's reference only: no game file reads it.
- **Git LFS is only for `.blend` files.** None are needed yet. If a model ever needs hand modelling, its `.blend` goes in `assets-src/models/` with LFS, and a script still exports it.
- **Nothing downloaded.** Every model, texture and sound is made here. Third-party art would need a licence record and a new decision.

## The caveman

`assets-src/models/caveman.py` builds `client/assets/models/caveman.glb`: one skeleton with every option as its own skinned mesh. The client shows the parts for a look and merges them into one mesh, made once per set of parts and shared ([client.md](../architecture/client.md#the-caveman)).

**Options** (every one in `appearance.json`):
- Body types Sturdy, Lean and Broad, each with its own mesh.
- Hair styles Shaggy, Short, Long and Topknot. Bald has no mesh.
- Beards Stubble, Short and Long. None has no mesh.
- Skin tones and hair colours come from the data through the tint row.

**Parts:** each body type is a torso with arms and head (`body__`), and its own `legs__`, `hands__` and `feet__`, so worn gloves, boots and leggings can take their place.

**Proportions and face** follow the concept sheets (`caveman-body.png`, `caveman-heads.png`, `grug-krag.png`): a big head, a broad chest and shoulders, thick arms and legs, big hands and feet, and short legs. Lean is slimmer in the belly, arms and legs but still chunky; Broad has the widest shoulders and the thickest arms. The face has big dark eyes with a glint, heavy brows in the hair colour, a broad round nose and a simple smile line (the `skin_dark` tint). Hair sits on the head and frames the face; beards sit on the jaw.

### Gear

**Worn gear** is made for each body type from `worn-gear.png` and `grug-krag.png`, skinned to the same skeleton so it moves with every animation:

| Item | Model | Covers |
|---|---|---|
| Pelt loincloth | A ragged pelt skirt on a dark belt with a knot | |
| Hide tunic | Panelled hide to the hips, a V neck with sinew laces, a belt | |
| Hide leggings | Hide to the ankle with sinew ties | His legs |
| Hide cap | A panelled dome with a rim and a fan of bone spikes on top | His hair: a shorter cut shows under it (`hair__<style>__capped`), and none if he's bald |
| Hide gloves | Mittens with a thumb, a fur cuff and a sinew wrap | His hands |
| Hide boots | Hide over the foot and up the shin, ties and a bow | His feet |
| Fur cape | A fur cape round his back with leafy tufts and a collar | |
| Tooth necklace | Teeth on a cord | |
| Shell necklace | Shells on a cord | |
| Shell ring | A shell ring with a pearly shine on his left hand | |

### Items

`assets-src/models/items.py` builds `client/assets/models/items.glb`: every held weapon and tool and every item on the ground, from `weapons-tools.png`, `tiers.png`, `materials.png` and `props.png`. It doesn't read `data/items.json`, so a balance change doesn't rebuild the art; a GUT test checks every item has its models.

**Held items** are built from **one shape per kind plus the tier's materials**: a kind (club, spear, dagger, slingshot, staff, axe, pick, shovel, fishing spear) is one function, and each tier passes its colours (the stone, bone, flint, granite, basalt or obsidian head with its accent; the fern, hard, pine, hornbeam, ginkgo or redwood wood). Wooden spears get a fire-hardened point, staffs a top in their wood's style (a fork, a ginkgo leaf, a pine nub, a redwood crystal), obsidian tools a yellow band. The Raptor's eye staff is its own model. 52 in all.
- **Grip space:** each held item's origin is the middle of the fist, pointing the way he faces at rest, parented to an empty named for the hand that holds it. The client puts it at the body type's grip socket and binds it to the hand (one draw; [client.md](../architecture/client.md#the-caveman)).
- **Hands:** everything in the right hand, except slingshots, held out in the left and pulled with the right.
- **Carried upright:** spears, staffs, fishing spears and shovels are long, so he stands, walks and runs holding them upright by his side (`idle_carry`, `walk_carry`, `run_carry`), as Krag does on `grug-krag.png`.
- **Each animation** turns the wrist so the item points the right way: the club and axe come down on the strike, the spear thrusts level, the staff points, the pick and shovel strike down, and the fishing spear is turned over so its point stabs down into the water.

**Items on the ground** (`ground__<item id>`, every item) sit on the ground at their origin, sized to read from the game camera: a log bundle, a rock, a bone pile, teeth, fish, herbs, a hide, fossils, an ammonite, tonic pots, shells, a pile of shot, charm stones, and each worn piece folded or laid out. Similar items share a shape in their own colours (each wood's logs, each rock, each fish cooked or burnt). A held item's ground model is its held mesh laid flat.

**Gear sockets** are bones that hold gear. They follow the body and don't bend it:

| Socket | Slot | Where |
|---|---|---|
| `socket_main_hand` | main_hand | In his right fist, pointing forward along the grip |
| `socket_off_hand` | off_hand | In his left fist |
| `socket_main_hand__<body type>`, `socket_off_hand__<body type>` | Held items | In that body type's fist: a wider body hangs its hands further out |
| `socket_head` | head | The top of his head |
| `socket_neck` | neck | The base of his neck |
| `socket_body` | body | The middle of his chest |
| `socket_back` | back | Between his shoulder blades |
| `socket_legs` | legs | His belt |
| `socket_hands_r`, `socket_hands_l` | hands | Each wrist |
| `socket_feet_r`, `socket_feet_l` | feet | Each ankle |
| `socket_ring` | ring | His left hand's fingers |

Ammo isn't drawn.

**Animations:**

| Animation | Length | Loops | When |
|---|---|---|---|
| `idle` | 3.6 s | Yes | Standing |
| `walk` | 1.0 s (two steps) | Yes | Moving slower than 2.6 m/s |
| `run` | 0.72 s (two steps) | Yes | Moving at 2.6 m/s or faster (players move at 4 m/s) |
| `idle_carry`, `walk_carry`, `run_carry` | As `idle`, `walk`, `run` | Yes | The same, holding something long upright in his right hand |
| `attack_punch` | 0.5 s | No | Attacking with nothing in the main hand |
| `attack_club` | 0.8 s | No | Crush weapons (clubs) |
| `attack_spear` | 0.7 s | No | Stab weapons (spears) |
| `attack_dagger` | 0.5 s | No | Slash weapons (daggers) |
| `attack_slingshot` | 0.9 s | No | Slingshots (Ranged) |
| `attack_staff` | 0.8 s | No | Staffs (Voodoo) |
| `cast` | 1.0 s | No | Bind and Blast |
| `hit` | 0.45 s | No | Taking damage while standing still |
| `die` | 1.0 s | No | Dying. He stays down until he respawns. |
| `chop`, `mine`, `dig`, `fish`, `pick` | 0.9 s | Yes | Lumberjacking, Excavating, Digging, Angling and Herbology. One loop is one gathering swing, and the tool lands at 0.45 s. |
| `make` | 0.9 s | Yes | Any other skill at a node |

Walk and run land a foot at their start and halfway through, which is where the client plays footsteps. The arms swing against the legs and the hips twist with the stride.

## The dinosaurs

Each creature is a model named by its data's `model.shape`, which is its creature id: `small_raptor.py`, `protoceratops.py` and `raptor_matriarch.py` build `client/assets/models/<id>.glb`. Each is one skinned mesh (`body`) on one skeleton, so it's one draw. The raptors share their skeleton, meshes and animations (`lib/udg_creature.py`); the matriarch is the same raptor reshaped (`RaptorSpec`): long strong legs (thick thighs, long shins and big sickle claws), a slim, deep chest with a pale throat, an S-curved neck that holds her head up and forward, long arms reaching forward with big clawed hands, a long tail, a big head with a heavy jaw and more teeth, layered quills swept back from her head and lying along her neck and shoulders (dark ones between ones in her own colour) with a tuft on each cheek, dark stripes, and pale claw-slash scars on her thighs and snout. The options that lengthen her legs, arms and tail and size her move the built mesh and skeleton afterwards (`reshape`); at their defaults the small raptor is built exactly as before.

**Colour comes from data** (rule 3). A creature's body faces sit in the palette's creature row, and its shader colours them from `model.colour` in its data, so a new colour is a data change with no rebuild. Each square is the colour times a scale, then mixed towards white:

| Square | Used for | Scale | Lighten |
|---|---|---|---|
| creature | the body | 1 | 0 |
| creature_shade | inner legs, toes, the back of the frill, the mane's quill tips | 0.8 | 0 |
| creature_stripe | the small raptor's back stripes, the matriarch's brow | 0.62 | 0 |
| creature_dark | the matriarch's stripes, mane and crest, feather tips, the frill's rim, nostrils | 0.45 | 0 |
| creature_belly | the belly, throat and lower jaw | 1 | 0.55 |
| creature_light | the matriarch's scars | 1 | 0.28 |

The eyes, claws and the small raptor's crest are fixed colours in row 7. Data's `model.scale` sizes the whole model.

**Proportions** follow the concept sheets: the small raptor is lean and long-tailed with a big head, big yellow eyes, a feathered crest and forearms, and a raised sickle claw on each foot; the Protoceratops is a stocky quadruped, a deep barrel on short thick legs with round blunt-toed feet, with a big head, cheek horns, a hooked beak and a broad frill that leans back over its neck and cups round it, so it reads as a shield from the side as well as the front.

**Animations** (every creature has the first six; the matriarch also has her three moves):

| Animation | Small raptor | Protoceratops | When |
|---|---|---|---|
| `idle` | 3.6 s, loops | 3.6 s, loops (grazing) | Standing |
| `walk` | 0.8 s, loops | 0.9 s, loops | Moving slower than its run (below) |
| `run` | 0.6 s, loops | 0.6 s, loops | Moving at 3 m/s or faster (Protoceratops 2.25, the matriarch 3.5) |
| `attack` | 0.6 s (a bite) | 0.8 s (a headbutt) | It hit someone |
| `hit` | 0.45 s | 0.45 s | Taking damage while standing still |
| `die` | 1.2 s | 1.2 s | Dying. It stays down until the server removes it. |
| `pounce` | 1.3 s (the matriarch) | | Her pounce: a low crouch on bent legs with her head down and tail up, a leap and a landing at 1.0 s |
| `tail_sweep` | 2.1 s (the matriarch) | | Her tail sweep: she coils into a twist (hips one way, shoulders and head the other, tail curled round), then whips round, landing at 1.4 s |
| `call` | 1.6 s (the matriarch) | | She rears up, throws her head back and roars with her jaws wide when she calls for help |

The matriarch's other animations are the small raptor's, on her own proportions. Her pounce and tail sweep land when their ground shapes do: the client plays the build-up over the time the server gave and the rest at its own pace ([client.md](../architecture/client.md#creatures)).

**Feet stay planted.** The build puts the lowest foot on the ground in every frame of every animation but the death (and lifts the pounce off it on purpose). A walk or run cycle is one stride; the client moves through the cycle by the distance the creature covers, so the feet keep pace with the ground at any speed:

| Model | Walk stride | Run stride |
|---|---|---|
| Small raptor | 1.15 m | 1.32 m |
| Protoceratops | 0.50 m (back feet) | 0.76 m |
| Raptor matriarch | 2.11 m (1.17 at her scale of 1.8) | 2.42 m (1.34) |

GUT tests check each model's animations, budget, feet on the ground and strides.

## The starting valley

The greybox test region (`client/regions/test_greybox/`) is dressed as the starting valley with six models, each a script in `assets-src/models/`. Their shared shapes (blobs, prisms, cones, fronds, discs, mounds, the cave's rock boxes) are in `assets-src/models/valley/props.py`, which only these scripts read, so a change to it doesn't rebuild the caveman.

| Model | Meshes |
|---|---|
| `trees.glb` | A tree for each wood tier, each with its stump: Fern tree (a tree fern), Hardwood (a broad oak-like tree), Pine, Hornbeam, Ginkgo (yellow fans) and Redwood (red bark, layered crown) |
| `rocks.glb` | A rock for each rock tier, each with its mined-out look (a low scatter of chips): Rock (grey), Flint (chalk with black nodules), Granite (pink-grey), Basalt (dark columns) and Obsidian (black spikes) |
| `gathering_spots.glb` | Muddy shallows and the Deep pool (rings of stones round coloured water, at the water's surface), the Bone pit and Fossil bed (dug earth with bones or sandstone), and the herb patches (Horsetail, Ginkgo sapling, Magnolia bush), each with its used-up look |
| `stations.glb` | The camp fire (stones, logs, a spit) and its flame, the knapping stone, the brewing pot and the workbench |
| `landmarks.glb` | The Stash Cave, Grug's cave (both walls, the roof, the dark back and his bed), the spawn camp's tent, drying rack and log seat, the lair's nest, bones, claw stone and standing stones, and two big cliff rocks |
| `scenery.glb` | Scattered things: three boulders, a conifer, a cycad, a fern, a bush, grass, flowers, pebbles and reeds |

**What decides the look:** the server says whether a node is used up (`node_state`); the client only swaps its mesh for the `__depleted` one (rule 2). A fishing spot keeps its ripple ring while there are fish.

**The ground** is drawn from the region's heightmap in palette colours: sunlit grass in broad soft patches of two greens, darker grass on slopes, cliff rock on slopes too steep to walk, sandy banks by the water, bare earth on the cave floor and the camp, sandy paths, and the water's surface where the ground dips below it ([content-pipeline.md](../architecture/content-pipeline.md#the-test-region-test_greybox)).

**Where scenery goes** (`dress_valley.gd`): never on paths, in water, on steep ground, in Grug's cave, or within a metre or two of a gathering spot, station, NPC or spawn. Trees, cycads and bushes also stay clear of the spawn camp, the Stash Cave, the lair and the creatures' spawns, so players see the creatures and can click them, and background conifers grow on the hills, the plateau and the map's edges, not out in the meadows where they'd hide a player. Reeds grow only at the water's edge. Nothing scattered has a collider.

## Concept sheets

All 18 are in `assets-src/concept/`. They show shapes, proportions and mood. Colours come from the palette and data, not from the sheets.

| Sheet | What it shows | Used by |
|---|---|---|
| `caveman-body.png` | Body types, front, side and back, with the loincloth | Art pipeline and the caveman |
| `caveman-heads.png` | Hair styles, beards and the face | Art pipeline and the caveman |
| `caveman-poses.png` | Idle, walking, gathering and fighting poses | Art pipeline and the caveman (the animations) |
| `grug-krag.png` | Grug and Krag | Art pipeline and the caveman (they're cavemen with their own looks and gear) |
| `valley-mood.png` | The valley's mood, with the 14-colour palette strip | Palette row 0; The starting valley |
| `small-raptor.png` | The small raptor | Dinosaurs |
| `protoceratops.png` | The Protoceratops | Dinosaurs |
| `raptor-matriarch.png` | The Raptor matriarch | Dinosaurs |
| `trees.png` | A tree for each wood tier | The starting valley (`trees.glb`) |
| `rocks.png` | A rock for each rock tier | The starting valley |
| `gathering-spots.png` | Fishing spots, the bone pit, the fossil bed and the herb patches, full and used up | The starting valley |
| `stations.png` | The camp fire, knapping stone, brewing pot and workbench | The starting valley |
| `landmarks.png` | The spawn camp, the Stash Cave, Grug's cave and the matriarch's plateau and lair | The starting valley |
| `weapons-tools.png` | Held weapons and tools for each style | Gear and items (`items.py`'s shapes per kind) |
| `tiers.png` | The axe heads and staffs for each material tier | Gear and items (the tier colours, palette rows 2 and 3) |
| `worn-gear.png` | Worn armour, capes and necklaces | Gear and items (the worn pieces) |
| `materials.png` | Each rock and wood material, raw | Gear and items (palette rows 2 and 3, items on the ground); The starting valley |
| `props.png` | Items as they lie on the ground: logs, bones, teeth, fish, herbs, tonics, shells and shot | Gear and items (palette row 4, items on the ground) |
