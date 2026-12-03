# Skills

Every skill goes from level 1 to **100** ([progression.md](progression.md)). The names are working names: the owner may rename them, and ids in `data/skills.json` stay stable even if display names change.

## The skill list

| Group | Skill (id) | How you train it | What it's for |
|---|---|---|---|
| Combat | **Strength** (`strength`) | Melee attacks | Melee accuracy and damage. Unlocks melee weapons. |
| Combat | **Ranged** (`ranged`) | Slingshots, throwing spears, bolas | Ranged accuracy and damage. Unlocks ranged weapons. |
| Combat | **Voodoo** (`voodoo`) | Casting with staffs and totems | Magic accuracy and damage, plus utility spells. Unlocks staffs. |
| Combat | **Defence** (`defence`) | Any combat, in the Defend stance ([combat.md](combat.md)) | Reduces enemy hit chance. Unlocks armour. |
| Combat | **Hitpoints** (`hitpoints`) | A third on top of all combat XP. Starts at level 10. | Raises your maximum HP (10 per level) |
| Gathering | **Digging** (`digging`) | Dig sites | Fossils, teeth, bones, relics |
| Gathering | **Lumberjacking** (`lumberjacking`) | Trees | Logs (crafting, weapons, fires) |
| Gathering | **Excavating** (`excavating`) | Rocks and ore | Flint, stone, obsidian and other minerals |
| Gathering | **Angling** (`angling`) | Fishing spots | Raw fish (cooking) |
| Processing | **Crafting** (`crafting`) | Making things at workbenches | Clothing, armour, jewellery, tools |
| Processing | **Weapon-Crafting** (`weaponcrafting`) | Making things at workbenches | Clubs, spears, slingshots, voodoo staffs, ammo |
| Processing | **Herbology** (`herbology`) | Gathering herbs and brewing | Potions: boosts, cures, utility |
| Processing | **Cooking** (`cooking`) | Fires and cooking spots | Food, which is how you heal |
| Other | **Hunting** (`hunting`) | Tasks from Hunt Masters ([below](#hunting)) | Some creatures can only be hunted at a high enough Hunting level, and special rewards |

That's **14 skills** in total. Defence and Hitpoints were added by the owner on 2026-11-23. Combat level is the best of Strength, Ranged and Voodoo, plus Defence, plus Hitpoints (owner, 2026-12-02; [combat.md](combat.md#decided-by-the-owner-2026-12-02)).

## Shared rules for gathering and processing

- **Gathering:** click a node and your character repeats the action until your inventory is full or the node runs out. Each attempt takes `attempt_ticks`, and succeeds with a chance that rises with your level above the node's requirement. Nodes run out and respawn: a tree might last several logs, and a rock might give one ore.
- **Processing:** use an item on a station (a workbench, fire or brewing pot), or with another item. A "make X" dialogue then repeats the action. Each action takes `action_ticks`. Low-level cooking can burn food, and the chance falls as your level rises.
- **Tools:** gathering needs a tool (axe, pick, shovel, fishing spear). A better tool tier is faster, and each tier needs a level.
  - **Decided by the owner on 2026-12-02:** a tool works whether it's held in the main hand or just carried in the inventory, and the best tool you have the level for is the one used. A tool needs the same level to wield as to use.
  - **First tools (owner, 2026-12-02):** a new character starts with a Flint axe, an Antler pick, a Bone shovel and a Bone fishing spear in the inventory ([items-and-bank.md](items-and-bank.md#inventory)). The spear was added with M3's Angling.

## Gathering in M2

Accepted as proposed by the owner on 2026-12-02. The numbers are first guesses for the [pacing targets](progression.md#pacing-targets-private), tuned in `data/nodes/` and `data/items.json`.

| Skill | Nodes (level needed) | What they give | Tools (level, speed) |
|---|---|---|---|
| Lumberjacking | Fern tree (1), Hardwood tree (15) | Logs, Hardwood logs | Flint axe (1), Obsidian axe (30, 1.5×) |
| Excavating | Rock (1), Flint rock (10), Obsidian rock (30) | Stone, Flint, Obsidian | Antler pick (1), Obsidian pick (30, 1.5×) |
| Digging | Bone pit (1), Fossil bed (15) | Bones and sometimes a Small tooth; Fossil fragments and sometimes an Ammonite fossil | Bone shovel (1), Obsidian shovel (30, 1.5×) |

The tools are tier 1 and tier 3 of the material tiers below; tier 2 (hardwood) tools can come with crafting. A node can also need a minimum tool tier ("You need a better axe"), but none does yet.
- **XP** is given per successful action, by the amount set in `data/`.
- **Everything lives in data files:** the level needed, the XP, the timing and the items in and out (`data/nodes/`, `data/recipes/`).

## Angling and Cooking in M3

Built in the M3 task "Angling, Cooking and eating". The numbers are first guesses for the [pacing targets](progression.md#pacing-targets-private), tuned in `data/nodes/angling.json`, `data/recipes/cooking.json` and `data/items.json`.

**Decided by the owner on 2026-12-02:**
- New characters also start with a **Bone fishing spear**, the tier-1 Angling tool (starting-kit top-up 2, so characters made earlier get it too).
- The names and levels below were accepted as proposed. The numbers are still first guesses.
- **Cooking happens at fixed camp fires** placed in the region (a `CampFire` marker in Godot). Lighting your own fire from logs comes later.

**Angling** works like the other gathering skills: fishing spots are resource nodes on the water, and you fish from the bank.

| Spot (level) | What it gives | Tools (level, speed) |
|---|---|---|
| Muddy shallows (1) | Raw lungfish | Bone fishing spear (1), Obsidian fishing spear (30, 1.5×) |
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

The recipe format (`data/recipes/`) is general: several inputs and outputs, a station, and an optional fail block, so M4's Crafting and Weapon-Crafting use the same thing at workbenches.

## Herbology in M4

Built in the M4 task "Herbology", accepted as proposed by the owner on 2026-12-03. The full design is in [herbology.md](herbology.md).
- **Herb patches** are gathering nodes picked by hand, with no tool, for Herbology XP: Horsetail patch (1), Ginkgo sapling (10) and Magnolia bush (25).
- **The Brewing pot** is Herbology's station (one station per skill). You brew a herb with a secondary item into a one-dose tonic. Brewing never fails.
- **Tonics:** Strength tonic (1), Defence tonic (10) and Battle tonic (25, both).
  - Each raises its skill by a few levels plus 10% for 5 minutes.
  - The boost counts only in combat. It doesn't stack, and it ends on death or logout.

## Material tiers (working ideas)

These are flavour ideas for the first regions. They're not final, and they're tuned in `data/`.

| Tier | Level | Material | Example uses |
|---|---|---|---|
| 1 | 1 | Bone, wood, flint | Bone club, flint axe, pelt wrap |
| 2 | 15 | Hardwood, hide | Spear, leather armour |
| 3 | 30 | Obsidian | Obsidian blades, polished tools |
| 4 | 45 | Jade | Jade jewellery, totems |
| 5 | 60 | Amber | Amber-set staffs, charms |
| 6 | 75 | Dinosaur ivory and big-game parts | Tooth spears, plated armour |
| 7 | 90 | Meteorite ("sky stone") | Endgame gear |

## Hunting

- A **Hunt Master** NPC gives you a task: "Hunt 25 small raptors". Which creatures you can be given depends on your Hunting level and combat levels.
- Killing a creature on your task gives Hunting XP (based on the creature's HP), on top of your normal combat XP.
- Finishing tasks earns **Hunt points**, spent on unlocks and rewards later.
- Some creatures need a Hunting level to damage at all (for example tar-pit beasts need Hunting 40). Those creatures can drop exclusive items.
- Details are designed in M6.
