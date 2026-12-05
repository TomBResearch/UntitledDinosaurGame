# Skills

Every skill goes from level 1 to **100** ([progression.md](progression.md)). The names are working names: the owner may rename them, and ids in `data/skills.json` stay stable even if display names change.

## The skill list

| Group | Skill (id) | How you train it | What it's for |
|---|---|---|---|
| Combat | **Strength** (`strength`) | Melee attacks | Melee accuracy and damage. Unlocks melee weapons. |
| Combat | **Ranged** (`ranged`) | Slingshots firing shot (M5); throwing spears and bolas later | Ranged accuracy and damage. Unlocks slingshots and better shot ([combat.md](combat.md#ranged-owner-2026-12-03)). |
| Combat | **Voodoo** (`voodoo`) | Staffs casting charm stones (M5); totems later | Voodoo accuracy and damage, and key 2's Bind. Unlocks staffs and better charm stones ([combat.md](combat.md#voodoo-owner-2026-12-03)). |
| Combat | **Defence** (`defence`) | Any combat, in the Defend stance ([combat.md](combat.md)) | Reduces enemy hit chance. Unlocks armour. |
| Combat | **Hitpoints** (`hitpoints`) | A third on top of all combat XP. Starts at level 10. | Raises your maximum HP (10 per level) |
| Gathering | **Digging** (`digging`) | Dig sites | Fossils, teeth, bones, relics |
| Gathering | **Lumberjacking** (`lumberjacking`) | Trees | Logs (crafting, weapons, fires) |
| Gathering | **Excavating** (`excavating`) | Rocks and ore | Flint, stone, obsidian and other minerals |
| Gathering | **Angling** (`angling`) | Fishing spots | Raw fish (cooking) |
| Processing | **Crafting** (`crafting`) | Making things at workbenches | Gathering tools, hide armour and shell jewellery (M4); charm stones (M5); clothing and better armour and jewellery later |
| Processing | **Weapon-Crafting** (`weaponcrafting`) | Making things at knapping stones | Clubs, spears and daggers (M4); slingshots, shot and staffs (M5) |
| Processing | **Herbology** (`herbology`) | Gathering herbs and brewing | Potions: boosts, cures, utility |
| Processing | **Cooking** (`cooking`) | Fires and cooking spots | Food, which is how you heal |
| Other | **Hunting** (`hunting`) | Tasks from Hunt Masters ([below](#hunting)) | Some creatures can only be hunted at a high enough Hunting level, and special rewards |

That's **14 skills** in total. Defence and Hitpoints were added by the owner on 2026-11-23. Combat level is the best of Strength, Ranged and Voodoo, plus Defence, plus Hitpoints (owner, 2026-12-02; [combat.md](combat.md#decided-by-the-owner-2026-12-02)).

## Shared rules for gathering and processing

- **Gathering:** click a node and your character repeats the action until your inventory is full or the node runs out. Each attempt takes `attempt_ticks`, and succeeds with a chance that rises with your level above the node's requirement. Nodes run out and respawn: a tree might last several logs, and a rock might give one ore.
- **Processing:** use an item on a station (a workbench, fire or brewing pot), or with another item. A "make X" dialogue then repeats the action. Each action takes `action_ticks`. Low-level cooking can burn food, and the chance falls as your level rises.
- **Tools:** gathering needs a tool (axe, pick, shovel, fishing spear). A better tool tier is faster, and each tier needs a level.
  - **Decided by the owner on 2026-12-02:** a tool works whether it's held in the main hand or just carried in the inventory, and the best tool you have the level for is the one used. A tool needs the same level to wield as to use.
  - **First tools (owner, 2026-12-02):** a new character starts with a Flint axe, an Antler pick, a Bone shovel and a Bone fishing spear in the inventory ([items-and-bank.md](items-and-bank.md#inventory)). The spear was added with M3's Angling. *(M4 Crafting renamed them the Stone axe, Stone pick, Stone shovel and Wooden fishing spear, the bottom of the [tool ladder](#material-tiers-and-the-tool-ladder).)*

## Gathering in M2

Accepted as proposed by the owner on 2026-12-02 (M4 added trees and rocks and moved some levels: [below](#weapon-crafting-in-m4)). The numbers are first guesses for the [pacing targets](progression.md#pacing-targets-private), tuned in `data/nodes/` and `data/items.json`.

| Skill | Nodes (level needed) | What they give | Tools (level, speed) |
|---|---|---|---|
| Lumberjacking | Fern tree (1), Hardwood tree (15; 10 from M4) | Logs, Hardwood logs | Flint axe (1), Obsidian axe (30, 1.5×; 50 from M4) |
| Excavating | Rock (1), Flint rock (10; 20 from M4), Obsidian rock (30; 50 from M4) | Stone, Flint, Obsidian | Antler pick (1), Obsidian pick (30, 1.5×; 50 from M4) |
| Digging | Bone pit (1), Fossil bed (15) | Bones and sometimes a Small tooth; Fossil fragments and sometimes an Ammonite fossil | Bone shovel (1), Obsidian shovel (30, 1.5×; 50 from M4) |

The tools are the first and last steps of the [tool ladder](#material-tiers-and-the-tool-ladder); the tiers between came with Crafting ([below](#crafting-in-m4)), which also renamed the starters to Stone and wood. A node can also need a minimum tool tier ("You need a better axe"), but none does yet.
- **XP** is given per successful action, by the amount set in `data/`.
- **Everything lives in data files:** the level needed, the XP, the timing and the items in and out (`data/nodes/`, `data/recipes/`).

## Angling and Cooking in M3

Built in the M3 task "Angling, Cooking and eating". The numbers are first guesses for the [pacing targets](progression.md#pacing-targets-private), tuned in `data/nodes/angling.json`, `data/recipes/cooking.json` and `data/items.json`.

**Decided by the owner on 2026-12-02:**
- New characters also start with a **Bone fishing spear**, the tier-1 Angling tool (starting-kit top-up 2, so characters made earlier get it too). *(Renamed the Wooden fishing spear in M4's Crafting task.)*
- The names and levels below were accepted as proposed. The numbers are still first guesses.
- **Cooking happens at fixed camp fires** placed in the region (a `CampFire` marker in Godot). Lighting your own fire from logs comes later.

**Angling** works like the other gathering skills: fishing spots are resource nodes on the water, and you fish from the bank.

| Spot (level) | What it gives | Tools (level, speed) |
|---|---|---|
| Muddy shallows (1) | Raw lungfish | Bone fishing spear (1), Obsidian fishing spear (30, 1.5×; 50 from M4) |
| Deep pool (20) | Raw coelacanth | |

A spot gives a handful of fish (6–12 in the shallows, 4–8 in the pool), then "the fish move off" for 10–20 s. The fish names follow M2's style: plain words for real prehistoric things.

**Cooking** (processing):
- **Use** a raw fish on a camp fire, or click the fire. You walk up to it and a make-X box lists what you can cook there with what you carry (only that fish, if you used one). Recipes above your level are shown greyed out with the level they need. Choose 1, 5, All or X (type a number).
- Each action takes `action_ms` (2.4 s) and uses one raw fish. It either cooks it (XP) or **burns** it (Burnt fish, no XP). The cooked or burnt fish takes the raw fish's slot.
- **The burn chance falls with your Cooking level:** `base_pct` at the recipe's level, `per_level_pct` less each level above, down to `min_pct`. Lungfish: 50% at level 1, 2.5% less a level, never from 21. Coelacanth: needs 20, 45% there, 1.5% less a level, never from 50.
- Burnt fish can't be eaten; they can only be dropped (or banked).
- You keep cooking until you've cooked as many as you chose, you run out, or you do something else.

| Recipe | Level | XP | Never burns from |
|---|---|---|---|
| Lungfish | 1 | 30 | 21 |
| Coelacanth | 20 | 70 | 50 |

**Eating** heals: Lungfish 30, Coelacanth 60 (out of 100 HP at Hitpoints 10, where everyone starts) ([combat.md](combat.md#healing)).

The recipe format (`data/recipes/`) is general: several inputs and outputs, a station, and an optional fail block, so M4's Crafting and Weapon-Crafting use the same thing at their own stations.

## Weapon-Crafting in M4

Built in the M4 task "Weapon-Crafting". The weapon list (names, levels and inputs) is the owner's; the stats, the new trees and rocks and the level moves were proposed in the task and accepted by the owner on 2026-12-03. The numbers are first guesses for the [pacing targets](progression.md#pacing-targets-private), tuned in `data/recipes/weaponcrafting.json`, `data/items.json` and `data/nodes/`.

**Decided by the owner on 2026-12-03:**
- **One station per skill.** Weapon-Crafting is done at a **Knapping stone** ("A flat anvil stone, littered with sharp flakes. Good for shaping weapons."; its option is **Make**). One sits by the spawn camp fire in the greybox.
- **Nothing fails.** With the level and the inputs, every action makes the weapon.
- **Melee only for now.** Ranged ammo, slingshots and Voodoo staffs wait for M5. *(M5 added slingshots and shot: [below](#slingshots-and-shot-in-m5).)*
- **Weapon bonuses are shown on the wiki** (the combat formulas stay private).

It works like Cooking: click the stone, or Use a material on it (logs, bones, stone, flint, granite, basalt, obsidian and the Razor-sharp tooth have a `use` option), and the make-X box lists the recipes you have the inputs for, with what each uses. Each action takes 3 s, uses up every input and gives the weapon and the XP. Spears are stab and lean to accuracy; clubs are crush and lean to strength; both swing every 2.4 s. Wielding a weapon needs Strength (`equip.requirements` in `data/items.json`), set by its material; making it needs only Weapon-Crafting.

| Weapon | Level | Inputs | XP | Style | Speed | Accuracy / strength | Strength to wield |
|---|---|---|---|---|---|---|---|
| Wooden spear | 1 | 2 Logs | 20 | Stab | 2.4 s | +6 / +3 | – |
| Bone club | 5 | 2 Bones | 30 | Crush | 2.4 s | +8 / +8 (the starter club) | – |
| Hardwood bone spear | 10 | 2 Hardwood logs, Bones | 60 | Stab | 2.4 s | +16 / +11 | 10 |
| Hardwood bone club | 15 | Hardwood logs, Bones | 50 | Crush | 2.4 s | +11 / +16 | 10 |
| Flint spear | 20 | 2 Pine logs, Flint | 85 | Stab | 2.4 s | +22 / +15 | 20 |
| Stone club | 25 | Pine logs, Stone | 75 | Crush | 2.4 s | +15 / +22 | 20 |
| Sharp-tooth dagger | 28 | Razor-sharp tooth, Bones | 110 | Slash | 1.8 s | +24 / +16 | 25 |
| Granite spear | 30 | 2 Hornbeam logs, Granite | 120 | Stab | 2.4 s | +30 / +21 | 30 |
| Granite club | 35 | Hornbeam logs, Granite | 105 | Crush | 2.4 s | +21 / +30 | 30 |
| Basalt spear | 40 | 2 Ginkgo logs, Basalt | 165 | Stab | 2.4 s | +38 / +27 | 40 |
| Basalt club | 45 | Ginkgo logs, Basalt | 145 | Crush | 2.4 s | +27 / +38 | 40 |
| Obsidian spear | 50 | 2 Redwood logs, Obsidian | 220 | Stab | 2.4 s | +48 / +34 | 50 |
| Obsidian club | 55 | Redwood logs, Obsidian | 195 | Crush | 2.4 s | +34 / +48 | 50 |

The Sharp-tooth dagger is the quick, rare one: its tooth is the small raptor's 1/100 drop, so it's a little stronger than its level.

**The gathering ladder** was extended so every input can be gathered at or before the level of the first weapon that needs it (a test checks this):

| Skill | Node | Level | XP | Per node | Respawn |
|---|---|---|---|---|---|
| Lumberjacking | Fern tree | 1 | 25 | 3–6 logs | 12 s |
| Lumberjacking | Hardwood tree | 10 (was 15) | 40 (was 50) | 4–8 | 25 s |
| Lumberjacking | Pine tree | 20 | 60 | 4–7 | 30 s |
| Lumberjacking | Hornbeam tree | 30 | 85 | 3–6 | 40 s |
| Lumberjacking | Ginkgo tree | 40 | 115 | 3–5 | 50 s |
| Lumberjacking | Redwood tree | 50 | 150 | 2–5 | 60 s |
| Excavating | Rock (Stone) | 1 | 20 | 1–2 | 5 s |
| Excavating | Flint rock | 20 (was 10) | 35 | 1–3 | 10 s |
| Excavating | Granite rock | 30 | 60 | 1–3 | 20 s |
| Excavating | Basalt rock | 40 | 90 | 1–2 | 25 s |
| Excavating | Obsidian rock | 50 (was 30) | 125 (was 80) | 1–2 | 30 s |

- **Moving Flint rock and Obsidian rock up affects live characters:** Excavating 10–19 can no longer mine flint, and 30–49 can no longer mine obsidian. Nothing they already have is taken away, flint still drops from small raptors, and obsidian had no use before M4. The changelog says so plainly.
- The Ginkgo tree shares its name with Herbology's Ginkgo sapling on purpose: the leaf and the logs come from the same plant.
- Digging and Angling get no new tiers for now.
- The obsidian tools moved from level 30 to 50, to match the Obsidian rock and the [tool ladder](#material-tiers-and-the-tool-ladder) (owner, 2026-12-03). They keep 1.5×. Nothing made or dropped them, so no character is affected. The rest of the ladder is for the Crafting task.

### Slingshots and shot in M5

Built in M5's Ranged task and approved by the owner on 2026-12-03 ([combat.md](combat.md#ranged-owner-2026-12-03) has the numbers). At the same Knapping stone, with the same 3 s actions that never fail:
- **Slingshots:** one per wood, from **2 logs** of it: Fern (1), Hardwood (12), Pine (22), Hornbeam (32), Ginkgo (42) and Redwood (52), each 2 levels above its wood's tier so they don't share a level with a spear or club. Wielding one needs Ranged at its wood's tier (Fern needs nothing).
- **Shot:** one per rock, **1 rock makes 15**: Stone (1), Flint (20), Granite (30), Basalt (40) and Obsidian (50). Firing it needs Ranged at its rock's tier.
- The Weapon-Crafting wiki page has generated slingshot and shot tables, and so does the Ranged page.

### Staffs in M5

Built in M5's Voodoo task and approved by the owner on 2026-12-03 ([combat.md](combat.md#voodoo-owner-2026-12-03) has the numbers). At the Knapping stone, with the same 3 s actions that never fail:
- **Staffs:** one per wood, from **3 logs** of it: Fern (1), Hardwood (14), Pine (24), Hornbeam (34), Ginkgo (44) and Redwood (54), each 4 levels above its wood's tier so they don't share a level with a slingshot, spear or club. Wielding one needs Voodoo at its wood's tier (Fern needs nothing).
- **The Raptor's eye staff** (Weapon-Crafting 36, 185 XP) takes a Raptor's eye and 3 hornbeam logs. It's the first recipe with a rare drop as an input.
- The Weapon-Crafting wiki page has a generated staff table, and so does the Voodoo page.

## Herbology in M4

Built in the M4 task "Herbology", accepted as proposed by the owner on 2026-12-03. The full design is in [herbology.md](herbology.md).
- **Herb patches** are gathering nodes picked by hand, with no tool, for Herbology XP: Horsetail patch (1), Ginkgo sapling (10) and Magnolia bush (25).
- **The Brewing pot** is Herbology's station (one station per skill). You brew a herb with a secondary item into a one-dose tonic. Brewing never fails.
- **Tonics:** Strength tonic (1), Defence tonic (10) and Battle tonic (25, both).
  - Each raises its skill by a few levels plus 10% for 5 minutes.
  - The boost counts only in combat. It doesn't stack, and it ends on death or logout.

## Material tiers and the tool ladder

**Decided by the owner on 2026-12-03.** Tiers go up to 50 for now, one every 10 levels. Each pairs a wood (Lumberjacking) with a stone or bone (Excavating or Digging), and the level is the one you need to gather it ([the gathering ladder](#weapon-crafting-in-m4)).

| Tier | Materials |
|---|---|
| 1 | Logs, Stone |
| 10 | Hardwood, Bone |
| 20 | Pine, Flint |
| 30 | Hornbeam, Granite |
| 40 | Ginkgo, Basalt |
| 50 | Redwood, Obsidian |

Weapon-Crafting's weapons follow it (the Bone club and Hardwood bone weapons at tier 10, though the Bone club is made from level 5), and so does Crafting's gear.

**The tool ladder** (owner, 2026-12-03), for the axe, pick, shovel and fishing spear. A tool needs the same level to use as to wield ([above](#shared-rules-for-gathering-and-processing)), and each tier is a little faster. The speeds are first guesses.

| Tier | Level | Speed |
|---|---|---|
| Stone and wood | 1 | 1.0× |
| Bone | 10 | 1.05× |
| Flint | 20 | 1.1× |
| Granite | 30 | 1.2× |
| Basalt | 40 | 1.35× |
| Obsidian | 50 | 1.5× |

- **Built:**
  - The obsidian tools moved from level 30 to 50 in M4's Weapon-Crafting task, keeping 1.5×. Nothing made or dropped them, so no character had one.
  - The rest came with M4's Crafting task ([below](#crafting-in-m4)): every tier made at the Workbench, and the starters renamed to Stone and wood.
- **Tool tiers** in `data/items.json` count 1 to 6 up the ladder (Stone and wood 1, Obsidian 6). A node can need a minimum tier, but none does yet.

## Crafting in M4

Built in the M4 task "Crafting". The tool ladder is the owner's ([above](#material-tiers-and-the-tool-ladder)). The recipes, the hide armour and the shell jewellery were proposed in the task and accepted by the owner on 2026-12-03, with the changes noted below. The numbers are first guesses for the [pacing targets](progression.md#pacing-targets-private), tuned in `data/recipes/crafting.json` and `data/items.json`.

**Decided by the owner on 2026-12-03:**
- **The Workbench** is Crafting's station (one station per skill): "A sturdy log bench, scattered with hide scraps and shell grit.", with the option **Craft**. One stands a few steps from the knapping stone in the greybox.
- **Crafting makes every gathering tool.** Making one needs only Crafting; using it needs its level in the gathering skill.
- **Nothing fails**, and every action takes 3 s.
- **Hide armour is the basic tier-10 armour.** The owner's words: it "should be tier 10 armour". It needs Defence 10 to wear, and is made from Crafting 8 to 14.
- **Shell jewellery gives only very tiny bonuses**, since it's super early-game gear (the owner cut the proposed +2 to +1). The Tooth necklace was accepted as proposed.
- **Higher tiers of armour and jewellery come later.** This is a known gap: there's nothing to wear past the hide set and the Tooth necklace ([open-questions.md](../open-questions.md)).

It works like the other processing skills: click the workbench, or Use a hide or small tooth on it, and the make-X box lists what you have the inputs for.
- **Shells have no Use option**, because they're the money and a left click on them should stay harmless (examine). Shell jewellery is made by clicking the workbench.
- Each action uses up every input and gives one item and the XP.

**Tools:** one recipe per tier for each of the axe, pick, shovel and fishing spear, made at the tier's level from that tier's materials:

| Tier | Crafting level | Inputs (each tool) | XP | Use level | Speed |
|---|---|---|---|---|---|
| Stone and wood | 1 | Logs, Stone (the Wooden fishing spear: 2 Logs) | 15 | 1 | 1.0× |
| Bone | 10 | Hardwood logs, Bones | 40 | 10 | 1.05× |
| Flint | 20 | Pine logs, Flint | 65 | 20 | 1.1× |
| Granite | 30 | Hornbeam logs, Granite | 95 | 30 | 1.2× |
| Basalt | 40 | Ginkgo logs, Basalt | 130 | 40 | 1.35× |
| Obsidian | 50 | Redwood logs, Obsidian | 175 | 50 | 1.5× |

- The tools are named after the material: Stone axe, Bone pick, Flint shovel, Granite fishing spear and so on.
- The obsidian tools had no recipe until now, so nothing could make them.

**Hide armour** (melee and ranged defence; Defence 10 to wear):

| Piece | Slot | Crafting level | Hides | XP | Defence bonus |
|---|---|---|---|---|---|
| Hide boots | feet | 8 | 1 | 25 | +2 |
| Hide gloves | hands | 9 | 1 | 25 | +2 |
| Hide cap | head | 10 | 1 | 30 | +3 |
| Hide leggings | legs | 12 | 2 | 55 | +6 |
| Hide tunic | body | 14 | 3 | 80 | +9 |

- A full set takes 8 hides and gives +22 defence. At Defence 10 that makes you about 25% harder to hit, in line with the tier-10 weapons' +16 accuracy.
- The leggings take the pelt loincloth's slot.

**Shell jewellery** (nothing needed to wear):

| Item | Slot | Crafting level | Inputs | XP | Bonuses |
|---|---|---|---|---|---|
| Shell ring | ring | 5 | 15 Shells | 20 | +1 accuracy, all classes |
| Shell necklace | neck | 12 | 30 Shells | 40 | +1 accuracy and +1 defence, all classes |
| Tooth necklace | neck | 25 | 20 Shells, 2 Small teeth | 75 | +2 accuracy (all classes), +4 melee strength |

The jewellery also takes some shells, the money, out of the game.

**The starters became Stone and wood** (owner, 2026-12-03):
- A new character gets a Stone axe, a Stone pick and a Stone shovel, and the Wooden fishing spear as top-up 2.
- Characters made earlier keep theirs, renamed. The old ids (`flint_axe`, `antler_pick`, `bone_shovel`, `bone_fishing_spear`) move to the new ones when a save is loaded, and the freed ids are the new Bone and Flint tools ([ADR 0021](../decisions/0021-item-renames-on-load.md), [world-server.md](../architecture/world-server.md#item-renames)).
- Nobody gains or loses a tool, and nobody who already had the fishing spear gets a second.

### Charm stones in M5

Built in M5's Voodoo task and approved by the owner on 2026-12-03 ([combat.md](combat.md#voodoo-owner-2026-12-03)). At the Workbench, 1 Stone and 1 secondary make **20** charm stones: bone (Bones, Crafting 1, 10 XP), shell (Shells, 15, 25 XP) and tooth (Small tooth, 30, 50 XP). Casting them needs Voodoo 15 and 30 for shell and tooth. The Workbench now has 35 recipes, so the make-X box's list was raised from 32 to 64 (`make_menu.recipes`, `recipe.MaxPerStation`). The Crafting wiki page has a generated charm stone table.

## Hunting

- A **Hunt Master** NPC gives you a task: "Hunt 25 small raptors". Which creatures you can be given depends on your Hunting level and combat levels.
- Killing a creature on your task gives Hunting XP (based on the creature's HP), on top of your normal combat XP.
- Finishing tasks earns **Hunt points**, spent on unlocks and rewards later.
- Some creatures need a Hunting level to damage at all (for example tar-pit beasts need Hunting 40). Those creatures can drop exclusive items.

### Hunting in M6 (owner, 2026-12-04)

- **Hunt Master Krag** stands at the spawn camp and gives one task at a time, at random from the creatures you qualify for, all in `data/hunting.json`:

  | Creature | Hunting | Combat level | Kills |
  |---|---|---|---|
  | Small raptor | 1 | 1 | 15–30 |
  | Protoceratops | 1 | 1 | 15–30 |
  | Raptor matriarch | 30 | 60 | 3–5 |

- Each kill on your task gives **Hunting XP equal to the creature's max HP** (raptor 30, Protoceratops 40, matriarch 400), on top of combat XP. The kill counts for whoever gets the drops.
- Finishing a task gives **10 Hunt points**, and **50** for every 10th task in a row.
- You can **skip** a task for 30 Hunt points, which resets the streak. That's the only thing points buy in M6; a points shop comes later.
- A small tracker shows the task and kills left.
- Creatures that need a Hunting level to damage are built in the engine and proved with test data only. The first real one comes with a new region.

**Built in M6's Hunting task** (2026-12-05) as above: `data/hunting.json` holds the table and the points rules, and a creature file's optional `hunting_level` is the level needed to damage it. Below it, attacking it is refused with a message giving the level. Summoned creatures (the matriarch's raptors) drop nothing and so don't count towards a task. A tracker at the top left shows the task and the kills left, with your Hunt points and streak, and is hidden without a task; the Skills panel shows the points and streak too. How it works: [world-server.md](../architecture/world-server.md#hunting).

**Hunt Master Krag built in M6 wave 2** (2026-12-05): he stands by the spawn camp fire, and his dialogue gives a task (or reminds you of yours), says how many are left, skips a task after a confirmation stating the cost and your points (refusing with too few), and explains Hunting. He's the only way to get a task: the `::task` dev command is gone. His lines are a draft for the owner to approve (`data/dialogue/krag.json`).
