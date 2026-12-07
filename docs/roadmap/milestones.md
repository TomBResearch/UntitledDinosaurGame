# Milestones

Each milestone ends with something **playable on the test server**. Tasks inside a milestone are split into branches by the agent or owner doing the work. Each milestone's acceptance criteria are the definition of done.

## M0: Foundations

**Goal:** two people in two browsers walk around a test region together and chat. Everything is deployed.

| Task | Done when |
|---|---|
| Repo skeleton **(done)** | `client/`, `server/`, `data/` and `tools/` exist (`protocol/`, `infra/` and `assets-src/` arrive with the tasks that need them). `.gitignore`, `.gitattributes` (LFS for `assets-src/`), and `.mcp.json` for the Godot and Blender MCPs are in place. Go 1.27 is installed (`brew install go`). |
| Fast check and CI **(done)** | `tools/check.sh` and the CI fast lane run in under 2 minutes. Docs-only changes skip CI. The nightly slow-lane workflow exists ([ADR 0009](../decisions/0009-fast-ci.md)). |
| Protocol generator **(done)** | A schema with `hello`, `welcome`, `ping`, `pong`, `move_to`, `path_started`, `path_stopped`, `entity_enter`, `entity_leave`, `chat_say` and `chat` (and `kick`, added by the world server core). Codecs are generated for Go and GDScript, and round-trip tests pass on both sides. |
| Test region and export **(done)** | A greybox region (about 200 m × 200 m: hills, a river, rocks, a cave mouth) with a baked navmesh. `export_region.gd` writes the region file, and the staleness check works. |
| Navmesh pathfinding (Go) **(done)** | Load, A*, funnel and raycast, with unit tests on fixture meshes. A path in the test region takes under 0.2 ms. |
| World server core **(done)** | Tick loop, region inbox, `Step()`, spatial grid, interest management, movement along paths. Tick-stepped tests cover: walk, repath, stop, entity enter and leave. |
| Client core **(done)** | Connect with a **dev ticket** (no platform login yet), clock sync, click-to-move, path playback for you and others, third-person camera, click marker. |
| Local chat **(done)** | Within 40 m, rate limited, shown in a chat box and as a speech bubble. |
| Streaming spike **(done)** | Chunked loading measured on the web, with and without threads. An ADR records the choice. |
| Static site for the wiki and docs **(done)** | A generator is chosen (with an ADR) and builds `/wiki/` (published pages only) and `/dev/` (behind a password). |
| Deploy **(done)** | DNS, the nginx file, the certificate, `/opt/udg`, `tools/deploy.sh`. The game is live at `https://dinosaur.untitledgames.co.uk`, with the racing site and other sites unaffected. |

**Acceptance:** you and one other person open the URL, each get a dev character, see each other moving smoothly with no visible jitter at 150 ms of latency, and chat. The world server's p99 tick time is under 2 ms with 50 bots walking around (nightly bot test).

## M1: Accounts, characters and worlds

| Task | Done when |
|---|---|
| Platform login on the landing page ([ADR 0015](../decisions/0015-login-on-the-landing-page.md)) **(done, live)** | `web/js/auth.js` turned on: log in, sign up, password reset, resend verification and the account card on `/`. The game at `/play/` refreshes its own session (one refresh at a time) through `JavaScriptBridge` fetch, sends players with no session back to `/`, and logs out. |
| Platform config **(done, live 2026-11-25; racing login re-checked by the owner 2026-12-02)** | `ALLOWED_ORIGINS`, `SERVICE_KEYS` and `DELETION_HOOKS` additions, first in the racing repo ([racing PR #47](https://github.com/TomBResearch/UntitledRacingGame/pull/47)). The platform has since moved to its own stack and repo, `TomBResearch/UntitledAccountSystem` ([accounts.md](../architecture/accounts.md)). Racing login is re-checked. |
| `cmd/api` **(done)** | JWKS check, service API client, worlds, character CRUD (3 slots, name rules), join tickets, deleted-accounts list |
| Character creation **(done, live)** | Name, appearance (body type, skin tone, hair style, hair colour, beard; S2, answered 2026-11-25), starting gear (pelt loincloth) |
| World select **(done, live)** | World 1 (free) and World 2 (premium only), with tests for premium refused and allowed |
| Persistence **(done, live)** | Position, region and HP saved. Online lease. Graceful shutdown saves everyone. Idle logout after 15 minutes with no input, with a 1-minute warning (S4). |
| Deletion hook **(done, live)** | `/internal/players/:id` is live and in the platform's `DELETION_HOOKS`, with an end-to-end deletion test. Deleting an account is done on the untitledgames.co.uk website, not in the game. |

**Status:** done. The owner played the acceptance test on the live site on 2026-12-02, and racing login still works.

**Acceptance:** register on the platform, log in, create up to 3 characters, join either world (premium only if flagged), log out and back in where you left off, and delete your account with your characters gone too. The racing game is unaffected throughout.

## M2: Items and gathering

| Task | Done when |
|---|---|
| XP, levels and skills UI **(done, live; [#33](https://github.com/TomBResearch/UntitledDinosaurGame/pull/33))** | XP stored per skill and levels worked out from it, capped at 100 (XP at 200M). `grantXP` and `levelOf` for other systems. Skills panel, XP drops, level-up lines. The XP table in the wiki is generated from `data/progression.json`. |
| Items, inventory and equipment **(done, live; [#34](https://github.com/TomBResearch/UntitledDinosaurGame/pull/34))** | Item data and validation, 30 inventory slots and 11 equipment slots, equip level checks, worn items shown on the caveman, the item invariant test ([ADR 0018](../decisions/0018-item-module-and-saved-items.md)). |
| Bank and ground items **(done, live; [#35](https://github.com/TomBResearch/UntitledDinosaurGame/pull/35))** | The Stash Cave (400 slots, saved straight away), drop and take (visible only to you for 120 s), and the loot hook for M3's creature drops. |
| Gathering and tools **(done, live; [#36](https://github.com/TomBResearch/UntitledDinosaurGame/pull/36))** | Lumberjacking, Excavating and Digging nodes in `data/nodes/`, tier 1 and obsidian tools, and the starting kit (Flint axe, Antler pick, Bone shovel; answered 2026-12-02). |

**Status:** done. The owner played the acceptance test on the live site on 2026-12-02. XP rates, chances and respawn times are first guesses, to be tuned against the pacing targets.

**Acceptance:** chop, mine and dig, level up, fill your inventory, bank it, log out, and find everything still there.

## M3: Combat

Melee (Strength), equipment bonuses and requirements, creature AI (small raptor), HP, hit splats, safe death and respawn, drop tables (including a 1/100 rare drop), Cooking and Angling (food heals).

| Task | Done when |
|---|---|
| Melee, creatures, HP and death **(done, live; [#40](https://github.com/TomBResearch/UntitledDinosaurGame/pull/40))** | The small raptor (passive, wanders, fights back, leashes home and heals), melee with weapon speed, style and bonuses from item data, HP and `heal`, combat level and the Attack/Defend stances (owner, 2026-12-02), hit splats and HP bars, death and respawn at the nearest respawn point with nothing lost, the Bone club and versioned starting-kit top-ups, the loot hook stub ([world-server.md](../architecture/world-server.md#combat), [ADR 0019](../decisions/0019-combat-data-and-kit-top-ups.md)). |
| HP regeneration and auto-retaliate **(done, live; [#41](https://github.com/TomBResearch/UntitledDinosaurGame/pull/41))** | C5 and C6, answered 2026-12-02: 1 HP every 6 s out of combat, and auto-retaliate on by default with a toggle. |
| Angling, Cooking and eating **(done, live; [#39](https://github.com/TomBResearch/UntitledDinosaurGame/pull/39))** | Fishing spots (Muddy shallows, Deep pool) and fishing spears, camp fires placed in the region, the make-X dialogue and recipes in `data/recipes/` (burning falls with level), food that heals through `heal` with an eat delay that also delays the next swing, and the Bone fishing spear as starting-kit top-up 2 (answered 2026-12-02). |
| Drop tables **(done, live; [#42](https://github.com/TomBResearch/UntitledDinosaurGame/pull/42))** | Drop tables in `data/drops/` with the 1/100 Razor-sharp tooth, rare-drop announcements and audit rows (`rare_drops`, insert-only for the world), through the loot hook ([world-server.md](../architecture/world-server.md#drop-tables), [ADR 0020](../decisions/0020-drop-tables-and-rare-drop-audit.md)). |

**Acceptance:** fight raptors with a bone club, eat cooked fish to survive, get drops including the rare tooth over time, die and respawn with nothing lost.

**Status:** done. Deployed on 2026-12-03 and the owner played the acceptance test on the live site the same day. Damage, XP, regen, burn and drop rates are first guesses, to be tuned against the pacing targets.

## M4: Processing

Crafting, Weapon-Crafting and Herbology (potions), stations, "make X", recipe data, wiki pages generated for recipes.

Planned with the owner on 2026-12-03: one station per skill (Knapping stone, Brewing pot, Workbench), hides from a new creature (the Protoceratops), and herb patches with timed boost tonics ([open-questions.md](../open-questions.md#answered)).

| Task | Done when |
|---|---|
| Weapon-Crafting **(done, live; [#48](https://github.com/TomBResearch/UntitledDinosaurGame/pull/48))** | Generic stations and the Knapping stone ([#46](https://github.com/TomBResearch/UntitledDinosaurGame/pull/46): region format 2, `StationMarker`), the owner's 13 melee weapons, from the Wooden spear (1) to the Obsidian club (55) and including the Sharp-tooth dagger, in `data/recipes/weaponcrafting.json`, never failing, with wield levels from item data; Pine, Hornbeam, Ginkgo and Redwood trees and Granite and Basalt rocks, with Hardwood, Flint and Obsidian moved to fit and the obsidian tools to level 50 (owner, 2026-12-03; [skills.md](../design/skills.md#weapon-crafting-in-m4)); and wiki recipe and weapon tables generated from `data/recipes/` (Cooking included). Ranged ammo, slingshots and staffs wait for M5. |
| Herbology **(done, live; [#47](https://github.com/TomBResearch/UntitledDinosaurGame/pull/47))** | Herb patches picked by hand (Horsetail patch, Ginkgo sapling, Magnolia bush), the Brewing pot (StationKind 2) in the greybox, the Strength, Defence and Battle tonics brewed through the recipe engine, and timed boosts that combat reads through an effective level, shown in the skills panel and beside HP. All accepted as proposed by the owner, 2026-12-03 ([herbology.md](../design/herbology.md), [world-server.md](../architecture/world-server.md#boosts-herbology)). |
| The Protoceratops **(done, live; [#45](https://github.com/TomBResearch/UntitledDinosaurGame/pull/45))** | A passive, herding herbivore that fights back when attacked, always drops bones and a Protoceratops hide, and has a wiki page with its drop table. Built as approved (owner, 2026-12-03): a herd of four in the greybox, a little tougher and slower than the raptor (level 8, 40 HP, every 3.0 s), only the one you hit fights back, no rare drop ([combat.md](../design/combat.md#the-protoceratops-owner-2026-12-03)). |
| Crafting **(done, live; [#49](https://github.com/TomBResearch/UntitledDinosaurGame/pull/49))** | The Workbench (StationKind 3) in the greybox; every gathering tool made there through the recipe engine (`data/recipes/crafting.json`), up the owner's [tool ladder](../design/skills.md#material-tiers-and-the-tool-ladder) from Stone and wood (1) to Obsidian (50); hide armour, the basic tier-10 armour (Defence 10 to wear), from Protoceratops hides; and shell jewellery with very tiny bonuses plus the Tooth necklace. Nothing fails. The starters are renamed in place to Stone and wood, with saved items moved to the new ids on load ([ADR 0021](../decisions/0021-item-renames-on-load.md)). Generated wiki recipe, tool and gear tables. Accepted by the owner, 2026-12-03, with the tier-10 armour wording and tinier jewellery bonuses ([skills.md](../design/skills.md#crafting-in-m4)). Higher tiers of armour and jewellery come later ([open-questions.md](../open-questions.md) I1). |

**Acceptance:** gather, then make a weapon, armour and a tonic; equip and drink them and fight better for it; each recipe has a generated wiki table.

**Status:** done. Deployed on 2026-12-03 and the owner played the acceptance test on the live site the same day. Recipe XP, tool speeds, armour and jewellery bonuses and boost sizes are first guesses, to be tuned against the pacing targets.

## M5: Abilities, Ranged and Voodoo

Abilities 1–4 with gear modifiers, ground telegraphs, the first mini-boss with dodgeable attacks, Ranged (slingshot and ammo) and Voodoo (staffs and charm stones).

Planned with the owner on 2026-12-03 ([open-questions.md](../open-questions.md#answered)): the abilities as designed in [combat.md](../design/combat.md#abilities-keys-14), slingshots firing knapped shot by rock tier, Voodoo casting with bone, shell and tooth charm stones from the Workbench, and a Raptor matriarch as the first mini-boss. Every task proposes its names and numbers to the owner before building.

| Task | Done when |
|---|---|
| Abilities and telegraphs **(done, live; [#54](https://github.com/TomBResearch/UntitledDinosaurGame/pull/54))** | Built as the owner answered on 2026-12-03 ([combat.md](../design/combat.md#abilities-keys-14)): keys 1–4 on the server with cooldowns from `data/abilities.json` (8, 12, 20 and 15 s, none shared): Dash towards the mouse with 0.3 s of invulnerability, the melee Leap (a gap-closer only), Brace (half damage for 2 s) and the Sharp-tooth dagger's Bleed special (craftable weapons have none; the club stun is dropped); the ability bar (keys, clicks and taps, with cooldowns); gear modifiers in the engine, proved with test data only; and the ground-shape engine (circle, cone, line, ring, shown at least 600 ms, checked against every player on the tick it lands, dodged by dashing), proved by tick-stepped tests and the dev-only `::shape`. Protocol: client 50, server 140–143; no migration. |
| Ranged **(done, live; [#53](https://github.com/TomBResearch/UntitledDinosaurGame/pull/53))** | The Ranged skill in combat: slingshots by wood tier and knapped shot by rock tier (stone 1, flint 20, granite 30, basalt 40, obsidian 50) made with Weapon-Crafting, the ammo slot, range and line of sight, shot used up with some left on the ground to pick up, and wiki tables. Built as approved by the owner (2026-12-03, [combat.md](../design/combat.md#ranged-owner-2026-12-03)): six slingshots (Fern 1 to Redwood 52), each firing shot only up to its own tier, 10 m with navmesh line of sight, 1 rock makes 15 shot, 40% recovered into one pile per kind, and a Fern slingshot with 50 stone shot for everyone (top-up 3). Key 2's knockback shot has its hook (`loose` and `landShot`) for the Voodoo task. |
| Voodoo **(done, live; [#56](https://github.com/TomBResearch/UntitledDinosaurGame/pull/56))** | Staffs and the Voodoo skill in combat, built on Ranged's range and line of sight; bone, shell and tooth charm stones from the Workbench (1 Stone + 1 secondary makes 20), one used per cast; and key 2's ranged knockback and Voodoo root on the ability engine. Built as approved by the owner (2026-12-03, [combat.md](../design/combat.md#voodoo-owner-2026-12-03)): six staffs from 3 logs (Fern 1 to Redwood 54), two-handed, every 2.4 s, 8 m, each casting charm stones only up to its tier; charm stones at Crafting 1, 15 and 30, never recovered; shot and charms kept apart by an ammo class; a Fern staff with 50 bone charm stones for everyone (top-up 4); the **Knockback shot** (3 m) and **Bind** (a 2 s root) on key 2, 12 s each, with normal leash rules and no immunity; the **Raptor's eye staff** (Weapon-Crafting 36 from a Raptor's eye and 3 hornbeam logs) with its key 4 **Blast** (125% to the target, 50% to everything within 2 m, 15 s); a glowing cast, a root ring and a blast burst in the client; and the Voodoo, Weapon-Crafting, Crafting and Abilities wiki pages. Protocol: server 160 (`rooted`) and 161 (`blast`), no new client message; `make_menu` lists up to 64 recipes; no migration. The Raptor's eye comes from the matriarch's drop table. |
| The Raptor matriarch **(done, live; [#55](https://github.com/TomBResearch/UntitledDinosaurGame/pull/55))** | A mini-boss in a lair in the greybox: pounces that land in circles, a tail sweep ring and a call for two small raptors, all shown as ground shapes you can dash out of, with its own drop table and wiki page. Built as approved by the owner (2026-12-03, [combat.md](../design/combat.md#the-raptor-matriarch-owner-2026-12-03)): level 80 (400 HP), aggressive within 8 m, leash 18 m, respawn 2 min, a data-driven `boss` block (a 1 s pounce circle she leaps onto, doubled below half HP, and a 1.4 s tail-sweep ring, 4.5 m so one dash clears it), the call at half HP for two small raptors that drop nothing and go when her fight ends, her lair on the north-west plateau with a camp fire and respawn point at the top of the ramp, and her drops with the 1/100 Raptor's eye (the Voodoo task's Raptor's Eye Staff uses it). Proved by tick-stepped tests, including a tier-20 player beating her by dashing out of everything she shows. Protocol: server 170 (`creature_call`); no migration. |

**Acceptance:** fight with melee, a slingshot and a staff, use all four ability keys, and beat the Raptor matriarch by dashing out of its telegraphed attacks.

**Status:** done. Deployed on 2026-12-04 and the owner played the acceptance test on the live site the same day. Ability cooldowns, ranged and Voodoo damage, charm and shot numbers and the matriarch's stats are first guesses, to be tuned against the pacing targets.

## M6: Quests and Hunting

Dialogue system, quest engine, journal, "Grug's Cave Problem", Hunt Masters and tasks.

Planned with the owner on 2026-12-04 ([open-questions.md](../open-questions.md#answered)): Grug's Cave Problem as proposed but rewarding a Fur cape and 200 Crafting XP, Hunting as proposed ([skills.md](../design/skills.md#hunting)), and dialogue in a box at the bottom of the screen ([quests.md](../design/quests.md#dialogue)). The first quest series opener moves to a later milestone.

Wave 1 builds the three engines in parallel; wave 2 puts the content on them once they're merged. Protocol numbers: NPCs and dialogue client 60–61 and server 180–183, quests client 62–63 and server 185–189, Hunting client 70–71 and server 190–194. Migrations: quests and Hunting each start as 0009 on their branch, and whichever merges second renumbers its file to 0010.

| Task | Done when |
|---|---|
| NPCs and dialogue **(done, live; [#60](https://github.com/TomBResearch/UntitledDinosaurGame/pull/60))** | NPCs placed in Godot scenes and exported with the region (rule 4), shown in the client with a name and a left-click Talk-to (the hover label shows it). Dialogue is data: a small graph of NPC lines and player options, where options check conditions (quest stage, items, levels) and run effects (give or take items, set a quest stage) through hooks the quest engine fills. The server runs the conversation and the client only shows it: a box at the bottom of the screen with the NPC's name and line, options clicked or pressed 1–4, Space to continue, and walking away or Esc to close. Proved with a test NPC and tick-stepped tests. |
| Quest engine and journal **(done, live; [#61](https://github.com/TomBResearch/UntitledDinosaurGame/pull/61))** | Quests as `data/quests/<id>.json` ([quests.md](../design/quests.md)): requirements, numbered stages with journal text, moving on when you talk to an NPC, kill N of a creature (optionally inside an area), bring items, reach a `QuestTrigger` area placed in Godot, or use an item on something; rewards of XP, items and quest points. Saved in `character_quests` (migration 0009). A journal panel listing quests not started, in progress and complete, with the text so far, and your quest points. Wired to dialogue (talk, bring and starting quests through real conversations), with `dataval` checking quests and dialogue against each other. Proved with test quests and a test NPC. |
| Hunting tasks **(done, live; [#59](https://github.com/TomBResearch/UntitledDinosaurGame/pull/59))** | The Hunting skill as approved ([skills.md](../design/skills.md#hunting)): one task at a time picked from `data/hunting.json` by Hunting and combat level, Hunting XP equal to the creature's max HP for each task kill (to whoever gets the drops), 10 Hunt points a task and 50 for every 10th in a row, skipping for 30 points (resetting the streak), a small task tracker, and creatures that need a Hunting level to damage, proved with test data only. Saved by migration 0010. Hunting wiki page. |
| Grug's Cave Problem **(done, live; [#63](https://github.com/TomBResearch/UntitledDinosaurGame/pull/63))** | The first quest, as approved ([quests.md](../design/quests.md#grugs-cave-problem-owner-2026-12-04)): Grug at the greybox cave mouth, three small raptors spawned inside his cave, bring him 3 bones, rewards of 200 Crafting XP, a Fur cape and 1 quest point. Its wiki page. Built as `data/quests/grugs_cave_problem.json`, Grug and his dialogue, the `fur_cape` item and `Markers/GrugsCave` in the greybox (a cave 15 m wide and 24 m deep, whose rock the camera cuts away when it's in the way); the Dev Elder is gone. |
| Hunt Master Krag **(done, live; [#62](https://github.com/TomBResearch/UntitledDinosaurGame/pull/62))** | Krag at the spawn camp, giving, checking and skipping Hunting tasks through dialogue. |

**Acceptance:** finish Grug's Cave Problem from talking to Grug to wearing the Fur cape, see it complete in the journal, and finish a Hunting task from Krag.

**Status:** done. Deployed on 2026-12-05 and accepted by the owner on 2026-12-06. Before merging, Grug's cave was made about three times wider (15 m by 24 m inside, a 9 m roof) at the owner's request, and the camera cuts away its roof and any wall in its way. The Fur cape's +1 defence and the Hunting XP, task sizes and points are first guesses, to be tuned against the pacing targets.

## M7: Playtest readiness

Art and audio pass for the starting region, performance budgets met, staff tools (mute, kick, teleport) with rank tests, reports with chat context, a nightly 300-bot load test, and a backup routine.

Planned with the owner on 2026-12-06 ([open-questions.md](../open-questions.md#answered)):
- **Art:** the greybox is dressed as the starting valley, keeping its layout and everything placed in it. Models are made by us in Blender, with no downloaded packs.
- **Sound:** synthesised by our own script. There's no music yet.
- **Staff tools:** a right-click "Staff menu Player123" option, for staff only, opens a small popup with every staff action. Mutes last 1 hour, 24 hours, 7 days or for good, and can be lifted.
- **Reports:** made from a right-click "Report Player123" option or by clicking a name in the chat box.
- **Backups:** for now, a script the owner runs on the Mac. Automated off-site backups wait until there are real users (P3).

Wave 1 starts four tasks in parallel. Wave 2 builds on the art pipeline and the world's service API client once they're merged, and wave 3 measures the finished valley.
- **Protocol numbers:** message ids are shared by both directions, and 80–84 were already server messages, so staff tools use client 40–44 and server 200–204. Reports use client 45 (`report_player`) and server 205 (`report_result`); 46 and 206 are still free.
- **Migration:** staff tools' is 0011.
- **Blender:** there's one live Blender for the Blender MCP, so art tasks build their models from Python scripts in `assets-src/` run by headless Blender (`blender -b --python`). Only one session at a time uses the live Blender to look at its work.

| Task | Done when |
|---|---|
| Art pipeline and the caveman **(wave 1, done: [#72](https://github.com/TomBResearch/UntitledDinosaurGame/pull/72))** | The look and the pipeline are set, in a new `docs/design/art.md`, with the pipeline itself in [content-pipeline.md](../architecture/content-pipeline.md):<ul><li>Low-poly and flat-shaded, with one shared palette texture.</li><li>Models are built by scripts in `assets-src/`, run by headless Blender, and exported as `.glb` to `client/assets/`. Git LFS is used only for any `.blend` sources.</li></ul>The caveman is made and replaces the capsule:<ul><li>Every appearance option from character creation: body type, skin tone, hair style, hair colour and beard.</li><li>Animations: idle, walk, run, attack for each weapon style, hit, die, gather (chop, mine, dig, fish) and cast.</li><li>Attach points for held and worn gear.</li><li>Within the 3k-triangle budget.</li></ul>Grug and Krag use it with their own looks. |
| Staff tools **(wave 1, done: [#69](https://github.com/TomBResearch/UntitledDinosaurGame/pull/69))** | Staff tools, as listed in [security.md](../architecture/security.md#staff-actions):<ul><li>The world servers get the service key and look up the actor's fresh role (cached at most 30 s).</li><li>Right-clicking a player shows **"Staff menu Player123"** to moderators and up only.</li><li>It opens a popup to Mute (1 hour, 24 hours, 7 days or permanent, or Unmute), Kick, Teleport to them, and view their items (inventory, equipment and bank, read-only).</li><li>Strict rank: nobody acts on an equal or higher rank.</li><li>Mutes are kept on the account in this game. A muted player is told how long the mute lasts.</li><li>Every attempt, allowed or refused, is audited in the database (migration 0011).</li><li>Rule 8: a test for each action proves every lower rank and an equal rank are refused.</li></ul> |
| 300-bot load test **(wave 1, done: [#68](https://github.com/TomBResearch/UntitledDinosaurGame/pull/68))** | A nightly test in `tools/slow-tests.sh`: 300 bots walk, chat, fight and gather on `test_greybox`. It fails if the p99 tick goes over 10 ms (a fifth of the 50 ms tick) or a player's download goes over the [bandwidth budget](../architecture/networking.md#bandwidth-budget). The results are kept with the nightly run. Built as `BenchmarkLoad300` ([world-server.md](../architecture/world-server.md#bot-tests)). First run: p99 tick 0.33 ms, and the busiest player averaged 6.6 KB/s with a 41.5 KB peak second. |
| Backup script **(wave 1, done: [#67](https://github.com/TomBResearch/UntitledDinosaurGame/pull/67))** | `tools/backup.sh`, run by hand on the owner's Mac:<ul><li>It dumps the live database over SSH (`pg_dump` in the Postgres container) into a folder on the Mac, and deletes dumps older than 30 days.</li><li>`--check` restores the newest dump into a throwaway local Postgres and counts the characters.</li></ul>A restore guide is in [backups.md](../operations/backups.md). Nothing scheduled, and no cloud account. |
| Dinosaurs **(wave 2, done: [#73](https://github.com/TomBResearch/UntitledDinosaurGame/pull/73))** | The small raptor, the Protoceratops and the Raptor matriarch are modelled in Blender and replace their placeholders, within budget (about 2k triangles, and 8k for the matriarch). Each has idle, walk, run, attack, hit and die. The matriarch also has her pounce, tail sweep and call. |
| The starting valley **(wave 2, done: [#74](https://github.com/TomBResearch/UntitledDinosaurGame/pull/74))** | The greybox is dressed as the starting valley, keeping its layout and placed content (rule 4; re-exported, never hand-edited):<ul><li>Terrain colour and paths, a tree for each wood tier, a rock for each rock tier, and the river.</li><li>Grug's cave, the matriarch's plateau and lair, and the spawn camp.</li><li>The stations, the Stash Cave, and the fishing, herb and digging spots.</li></ul>Within the rendering budgets. |
| Gear and items **(wave 2, after the pipeline, done: [#75](https://github.com/TomBResearch/UntitledDinosaurGame/pull/75))** | Held weapons (each weapon style and the slingshot and staff tiers), worn armour, capes and necklaces on the caveman, and models for items on the ground. All are made in Blender to the shared palette. |
| Reports **(wave 2, after staff tools, done: [#70](https://github.com/TomBResearch/UntitledDinosaurGame/pull/70))** | Players can report someone two ways: right-click "Report Player123", or click a name in the chat box.<ul><li>Both open a popup with the platform's reasons (cheating, harassment, offensive name, inappropriate chat, other) and optional details.</li><li>The world server sends it to `POST /service/reports` with the world, the reporter and up to 50 chat lines that player was sent.</li><li>Limited to 10 an hour, like the platform. You can't report yourself.</li><li>Staff read reports through the platform's admin tools.</li></ul>Built as described in [security.md](../architecture/security.md#reports): the world keeps the hourly limit itself (the platform applies it only to players' own reports), and the chat lines are kept in memory only. |
| Sound **(wave 2, done: [#71](https://github.com/TomBResearch/UntitledDinosaurGame/pull/71))** | A synthesiser script in `tools/` makes every sound from recipes in `assets-src/audio/`, so the sounds are ours and can be rebuilt.<ul><li>Sounds: footsteps, hits and misses, death, chopping, mining, digging, fishing splashes, eating, the level-up jingle, UI clicks, and an ambient valley loop.</li><li>The client plays them for what the server sends, positioned in 3D within range.</li><li>A volume slider and mute are saved in the browser.</li><li>No music.</li></ul> |
| Performance pass **(wave 3)** | The finished valley meets the [rendering budgets](../architecture/client.md#rendering-budgets-desktop-browser-first-target) in a web build: 60 fps on an M1 Mac in Chrome with 100 characters on screen, simpler models beyond 30 m, under 400 draw calls and 400k triangles, and under 25 MB before the login screen. The measurements are recorded in [client.md](../architecture/client.md). |

**Acceptance:** On the live site:
- A tester logs in to the dressed starting valley, with real models and sound, and plays through the M2–M6 content.
- A moderator mutes, kicks, teleports to and views the items of a normal player from the Staff menu, while a normal player doesn't see it and the server refuses them.
- Reports from the right-click menu and from the chat box reach the platform with chat lines.
- The nightly 300-bot test passes.
- `tools/backup.sh` saves a dump to the Mac that restores.

## Later (not scheduled)

Trading, the marketplace, PvP minigames, premium expansions, the website's Premium purchase, splitting regions across processes, Steam and desktop clients, hiscores, clans, mobile browser support (if chosen).
