# Open questions

Agents: if your task depends on one of these, **ask the owner** before building. Proposals are only suggestions until the owner answers. When a question is answered, move it to the "Answered" table with the date.

## Items and crafting

| # | Question | Proposal | Blocks |
|---|---|---|---|
| I1 | What are the **higher tiers of armour and jewellery**, past the hide set (tier 10) and the Tooth necklace? The owner said on 2026-12-03 they come later, so nothing to wear sits at tiers 20 to 50 yet. | For the owner to design. One idea: an armour material per tier from new creatures, and jewellery from rarer finds (ammonite fossils, razor-sharp teeth). | A later milestone |

## Platform and operations

| # | Question | Proposal | Blocks |
|---|---|---|---|
| P1 | Production **email** for the shared platform (still Mailpit) | **Deferred by the owner** (2026-11-23). Later: a transactional email provider (for example SES). Until then, staff verify playtesters by hand. | Public playtests |
| P3 | **Off-site backups** | Nightly `pg_dump` copied to S3, keeping 30 days | M7 |

## Answered

| Date | Question | Answer |
|---|---|---|
| 2026-12-03 | M5 Voodoo: staffs, charm stones, knockback and bind | As proposed, with one change. **Change:** the Raptor matriarch is **not** immune to the knockback or the bind; no creature is, and there's no immunity list. **As proposed:** six staffs from 3 logs of one wood at Weapon-Crafting 1, 14, 24, 34, 44 and 54 (30 to 300 XP), needing Voodoo 1, 10, 20, 30, 40 and 50 to wield, +8 to +43 voodoo accuracy and +4 to +29 voodoo strength; two-handed, every 2.4 s, 8 m with line of sight, no special. Bone, shell and tooth charm stones at Crafting 1, 15 and 30 (10, 25, 50 XP), needing Voodoo 1, 15 and 30, +2, +5 and +9 voodoo strength. Fern and Hardwood staffs cast bone; Pine and Hornbeam shell and below; Ginkgo and Redwood any. One charm per cast, in the ammo slot, none recovered. A Fern staff and 50 bone charm stones for everyone (top-up 4). Key 2 with a slingshot is the **Knockback shot** (3 m, 12 s) and with a staff **Bind** (a 2 s root, 12 s): each an immediate attack in place of the next, using one ammo, working on a hit or a miss; a bound creature still attacks; a new bind restarts it; normal leash rules. A cast visual in the client. See [design/combat.md](design/combat.md#voodoo-owner-2026-12-03). |
| 2026-12-03 | The Raptor's eye staff and Blast | A staff made at Weapon-Crafting 36 (185 XP) from 1 **Raptor's eye** (`raptors_eye`, the Raptor matriarch's 1-in-100 rare drop) and 3 hornbeam logs, never failing; two-handed, Voodoo 36, 2.4 s, 8 m, +31 voodoo accuracy and +21 voodoo strength (halfway between Hornbeam and Ginkgo), casting up to shell charm stones. Its key 4 special is **Blast**: an immediate cast in place of the next, using one charm; 125% of a normal cast's damage to the target and 50% to every other attackable creature within 2 m of it, each hit rolled like a normal cast; 15 s cooldown; a burst ring in the client. Weapons from rare drops may have specials; ordinary craftable ones still don't. Tooth charm stones (Voodoo 30) would also suit a Voodoo 36 staff: a one-number change if the owner prefers. |
| 2026-12-03 | M5 weapon specials (key 4) | Only the **Sharp-tooth dagger** has one: **Bleed**, 3 hits of a quarter of your max hit over 3 s, 15 s cooldown. It's an immediate attack in place of the next swing, and the bleed applies even on a miss. Craftable weapons (spears, clubs, and later slingshots and staffs) have no special, so key 4 is greyed out with them. The club stun is dropped. Ranged and Voodoo specials come later ([design/combat.md](design/combat.md#abilities-keys-14)). |
| 2026-12-03 | M5 gear modifiers | Both examples ("Raptor-hide sandals", "Vine bracers") are dropped. The engine supports modifiers, proved with test data only; no item has one yet. |
| 2026-12-03 | M5 Dash, leap, cooldowns and shape tests | As recommended: Dash goes towards the ground point under the mouse (on touch, tap the bar button, then the ground); the leap is a gap-closer only; cooldowns 8, 12 and 20 s with no shared cooldown; shapes proved by tick-stepped tests and a dev-only `::shape` command, with the Protoceratops unchanged. |
| 2026-12-03 | M5 key 2 by class | A gap-closer for melee, a knockback for ranged and a short root for Voodoo. Melee is built first, with clear places for the other two. |
| 2026-12-03 | M5 Ranged: slingshots, shot and their numbers | As proposed, with one change. **Change:** each slingshot fires shot only up to its own tier (Fern and Hardwood: stone; Pine: flint and below; Hornbeam: granite and below; Ginkgo: basalt and below; Redwood: obsidian and below), with a clear message when the worn shot is too good, and "fires up to" in the wiki tables and examine text. **As proposed:** six slingshots from 2 logs of one wood at Weapon-Crafting 1, 12, 22, 32, 42 and 52, needing Ranged 1, 10, 20, 30, 40 and 50 to wield, +8 to +43 ranged accuracy; two-handed, every 2.4 s, 10 m with line of sight; 1 rock makes 15 shot at 1, 20, 30, 40 and 50 (10 to 105 XP), needing the same Ranged to fire, +6 to +38 ranged strength; one shot used per attack, none stops the attack; Ranged XP as melee's; 40% of shot recovered into one pile per kind under the target, seen only by you for 120 s, going back into the ammo slot when it matches; a Fern slingshot and 50 stone shot for every character (top-up 3). See [design/combat.md](design/combat.md#ranged-owner-2026-12-03). |
| 2026-12-03 | Weapon specials | Craftable weapons have no special attacks; only the Sharp-tooth dagger has one. Slingshots have no special. Key 2 for ranged is a knockback, which the Voodoo task adds in wave 2. |
| 2026-12-03 | C4: What Voodoo uses up | **Charm stones**, one per cast. For now three kinds: bone, shell and tooth charm stones, made at the Workbench with Crafting, where 1 Stone and 1 secondary (Bones, Shells or a Small tooth) make 20 charm stones. Levels, XP and spell strengths are for the Voodoo task to propose. |
| 2026-12-03 | M5 abilities | As designed in [design/combat.md](design/combat.md#abilities-keys-14): Dash/Dodge, the style utility, the damage-reduction defensive and the weapon special, cooldowns as first guesses, with one or two example gear modifiers. |
| 2026-12-03 | M5 mini-boss | A **Raptor matriarch**: a big pack leader whose pounces land in circles, with a tail sweep in a ring, and who calls two small raptors to help. Stats, lair and drops are for the mini-boss task to propose. |
| 2026-12-03 | M5 Ranged ammo | Slingshots fire **knapped shot by rock tier**, made with Weapon-Crafting: stone 1, flint 20, granite 30, basalt 40, obsidian 50. Shot is used up, and some can be picked back up. Slingshot tiers, numbers and recovery chance are for the Ranged task to propose. |
| 2026-12-03 | Crafting in M4: the Workbench, tools, hide armour and shell jewellery | As proposed, with two changes. Accepted as proposed: the Workbench (option Craft); Crafting makes every gathering tool, one recipe per tier from that tier's wood and stone or bone, the obsidian tools included; nothing fails; 3 s per action; hide armour needs Defence 10 to wear, made from Crafting 8 to 14; the Tooth necklace (Crafting 25, +2 accuracy, +4 melee strength). **Changes:** hide armour is "the basic tier-10 armour", and shell jewellery gives only very tiny bonuses (Shell ring +1 accuracy; Shell necklace +1 accuracy and +1 defence). Higher tiers of both come later (I1). See [design/skills.md](design/skills.md#crafting-in-m4). |
| 2026-12-03 | Moving saved starters to their new ids | The old starters' saved items are renamed when they're loaded, by a rename version saved with them, not by a migration; top-up 2 now gives the Wooden fishing spear ([ADR 0021](decisions/0021-item-renames-on-load.md)). The agent's technical choice, accepted by the owner. |
| 2026-12-03 | Mobile browsers (P4) | Desktop browsers first. New UI stays touch-safe (no hover-only actions). Real mobile support is decided at M7. |
| 2026-12-03 | M4 stations | One per skill: a Knapping stone for Weapon-Crafting, a Brewing pot for Herbology and a Workbench for Crafting, all fixed in the region like camp fires. |
| 2026-12-03 | The Protoceratops's numbers, herd and drops | As proposed: level 8 (40 HP, max hit 7 every 3.0 s, Defence 2), slower than the raptor, a herd of four. **No herd defence:** only the one you hit fights back. **No rare drop:** bones and a hide always, plus one roll of shells, a small tooth or flint ([combat.md](design/combat.md#the-protoceratops-owner-2026-12-03)). |
| 2026-12-03 | Where hides come from | A new creature, the **Protoceratops**: a passive, herding, frilled herbivore that fights back when attacked and always drops bones and a Protoceratops hide. |
| 2026-12-03 | Herbology in M4 | Herb patches picked by hand for Herbology XP. A herb and a secondary item brew one-dose tonics that boost Strength or Defence by a few levels for about 5 minutes. No cures until something poisons, and no healing potions. |
| 2026-12-02 | The small raptor's rare tooth (C7) | **Razor-sharp tooth** (`razor_sharp_tooth`): a trophy for now, and a future crafting input for M4's Weapon-Crafting (for example a tooth dagger). No data hooks yet. |
| 2026-12-02 | Exact drop rates on the wiki (C8) | No: words only, Always / Common / Uncommon / Rare, generated from `data/drops/`. The small raptor's table is accepted as a first guess. |
| 2026-11-23 | Movement model | Free click-to-move. A tile grid was rejected ([ADR 0002](decisions/0002-free-movement-server-paths.md)). |
| 2026-11-23 | Server language | Go, chosen over Rust, TypeScript and headless Godot ([ADR 0003](decisions/0003-go-server.md)) |
| 2026-11-23 | Accounts | Use the shared platform, config only ([ADR 0006](decisions/0006-shared-account-platform.md)) |
| 2026-11-23 | Death penalty | None. Death is safe ([design/death.md](design/death.md)). |
| 2026-11-23 | Trading and marketplace | Both wanted, but not in the first build |
| 2026-11-23 | PvP | Not in the first build. Possibly minigames later. |
| 2026-11-23 | Bank | Yes |
| 2026-11-23 | Level cap and XP curve | Cap of 100. The curve is mine to pick and is tuned later ([design/progression.md](design/progression.md)). |
| 2026-11-23 | Seamless world or loading screens | The owner doesn't mind. Seamless inside regions, short loading at chokepoints ([ADR 0007](decisions/0007-worlds-and-regions.md)). |
| 2026-11-23 | Premium | Premium-only worlds for now with no gameplay benefits. Premium content flags are built in. Buying happens on the website. ([design/worlds-and-premium.md](design/worlds-and-premium.md)) |
| 2026-11-23 | Characters per account | 3 slots |
| 2026-11-23 | Domain | `dinosaur.untitledgames.co.uk`. Accounts stay at `accounts.untitledgames.co.uk`. |
| 2026-11-23 | Wiki | A public wiki and a private one, split decided by me ([ADR 0008](decisions/0008-public-wiki-private-docs.md)) |
| 2026-11-23 | C1: Defence and Hitpoints skills | Add both, for 14 skills in total ([design/skills.md](design/skills.md)) |
| 2026-11-23 | C3: Ability key 2 | A utility move that depends on weapon style ([design/combat.md](design/combat.md)) |
| 2026-11-23 | S1: Character names | 3–12 characters (letters, numbers, single spaces), unique, filtered, changeable once every 30 days ([architecture/backend.md](architecture/backend.md)) |
| 2026-11-23 | E1: Inventory size | 30 slots |
| 2026-11-23 | E2: Drop visibility | Only the killer, for 120 s, then they disappear (until trading exists) |
| 2026-11-23 | E3: Currency | Shells |
| 2026-11-24 | S3: Chat radius | 40 m. A whole-region "shout" may come later. |
| 2026-11-25 | S2: Appearance at creation | Body type, skin tone, hair style, hair colour and beard. More options later through items. |
| 2026-11-24 | S4: Idle logout | 15 minutes without a click, key press or chat, with a 1-minute warning. Logging out saves you where you stand. Built in M1 with persistence ([architecture/networking.md](architecture/networking.md)). |
| 2026-11-23 | P2: Platform email links | Moved to generic confirmation pages on `accounts.untitledgames.co.uk` ([architecture/accounts.md](architecture/accounts.md)) |
| 2026-12-02 | First gathering tools | New characters start with a Flint axe, an Antler pick and a Bone shovel. Tools work held or carried; the best one you have the level for is used. The gathering names, levels and tiers were accepted as proposed ([design/skills.md](design/skills.md#gathering-in-m2)). |
| 2026-12-02 | C2: Combat level | The best of Strength, Ranged and Voodoo, plus Defence, plus Hitpoints, unscaled: 12 for a new character, 300 at most. Shown next to player names and in the skills panel ([design/combat.md](design/combat.md#decided-by-the-owner-2026-12-02)). |
| 2026-12-02 | Combat stances | Two: Attack (XP to the weapon's skill) and Defend (XP to Defence). Hitpoints always gets a third on top ([design/combat.md](design/combat.md)). |
| 2026-12-02 | Starting Hitpoints | Level 10 (1,805 XP) for new characters; existing characters with less are raised to it once. 10 HP per level ([design/combat.md](design/combat.md)). |
| 2026-12-02 | Bone club and kit top-ups | New characters also get a Bone club; existing characters get later kit additions once each, when they have room ([design/items-and-bank.md](design/items-and-bank.md#inventory)). |
| 2026-12-02 | Small raptor behaviour | Passive: wanders near its spawn, fights back only when attacked, chases to its leash, then goes home and heals fully ([design/combat.md](design/combat.md)). |
| 2026-12-02 | Angling's first tool | New characters also start with a Bone fishing spear. Existing characters get it through the combat task's versioned starting-kit top-up ([items-and-bank.md](design/items-and-bank.md#inventory)). |
| 2026-12-02 | Where cooking happens | At fixed camp fires placed in the region. Lighting your own fire from logs comes later ([skills.md](design/skills.md#angling-and-cooking-in-m3)). |
| 2026-12-02 | Angling and Cooking names and levels | Accepted as proposed: Muddy shallows (level 1) and Deep pool (level 20); Raw lungfish and Lungfish; Raw coelacanth and Coelacanth (Cooking 20); one Burnt fish for every fish; the Obsidian fishing spear (level 30) ([skills.md](design/skills.md#angling-and-cooking-in-m3)). |
| 2026-12-02 | Eating at full HP | Allowed: the food is used up and heals nothing ([combat.md](design/combat.md#healing)). |
| 2026-12-02 | C5: HP regeneration | Yes, slowly out of combat: 1 HP every 6 s, from 10 s after your last attack or the last attack on you, in `data/combat.json` ([design/combat.md](design/combat.md#regeneration-and-auto-retaliate-owner-2026-12-02)) |
| 2026-12-02 | C6: Auto-retaliate | On by default, with a toggle in the combat panel: an idle player who's attacked attacks back ([design/combat.md](design/combat.md#regeneration-and-auto-retaliate-owner-2026-12-02)) |
