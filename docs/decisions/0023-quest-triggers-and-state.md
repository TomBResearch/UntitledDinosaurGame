# 0023: Quests as data with a closed set of server-side triggers, areas from Godot, and one row per quest

**Status:** Proposed (2026-12-05)

## Context

M6 needs a quest engine ([quests.md](../design/quests.md), [milestones.md](../roadmap/milestones.md)) that wave 2's quests (Grug's Cave Problem first) can be written for as data, while dialogue and Hunting are built in parallel. Quest state is the server's (rule 1), content is data (rule 3), and places belong to Godot scenes (rule 4). Saves must never block the tick, and a quest's rewards must not be lost to a full inventory.

## Decision

- **A quest is a JSON file** (`data/quests/<id>.json`): requirements, numbered stages each with journal text and one trigger, complete text and rewards. The triggers are a **closed set** the server knows: talk (to an NPC, optionally an option), kill (N of a creature, optionally inside an area), bring (items to an NPC), have (items), reach (an area), use (an item on an NPC, creature, node or the ground in an area), or none (dialogue moves it on). `dataval` checks every reference.
- **Areas are `QuestTrigger` nodes in region scenes**, exported as `quest_areas` (a box or an upright cylinder) in the region file, and checked by the server with point-in-shape tests. Ids are unique across all regions, so quests name an area without a region.
- **Triggers are checked where the event already happens:** a creature's death (for whoever gets its drops, at the place it died), the walk-up of `item_use_on`, the dialogue engine's "talked to" event, and once a tick for players on a have or reach stage (items only when they changed). Stages only move forward, and nothing the client sends sets one.
- **The client gets journal text only:** `quests.json` has names, text, requirements, rewards and a kill stage's count (for "2/3"), and no triggers. The server sends each quest's stage and progress.
- **State is one row per quest started** (`character_quests`: stage, progress, flags as a jsonb object, completed_at), plus `characters.quest_points`. A save upserts every row of the player's quests when any changed, in the same transaction and lease check as the rest of the save; rows are never deleted. Completing a quest saves at once.
- **Rewards never fail:** all items into the inventory if they fit; else each stack to the inventory, then the bank, then the ground at the player's feet as their own ground item. The completion message says which.
- **Dialogue reaches quests through region methods** (`QuestStage`, `QuestCanStart`, `QuestStart`, `QuestSetStage`, `QuestAdvance`, `QuestFlag`, `QuestSetFlag`, and the `QuestTalked` event), which an adapter (`questDialogue`, registered in `region.New`) fits to dialogue's `QuestHooks` and `DialogueListener` ([ADR 0022](0022-dialogue-data-and-hooks.md)). Starting a conversation fires talk stages that name no option and bring stages; picking an option fires only talk stages that name it. A quest dialogue can't start tells the player why. `dataval` checks quests and dialogue against each other: quest ids in dialogue, NPC ids and talk options in quests.

## Consequences

- Wave 2's quests are data plus `QuestTrigger` nodes and dialogue files; a typo in an id fails the fast check.
- A quest that needs a new kind of step (escort, timed, collect-from-node-while-on-stage) needs server code and a new trigger. That's deliberate: each kind gets tests.
- Rows for quests removed from the data stay in the database and are ignored on load, so putting a quest back restores progress.
- Reward items can end up on the ground for 2 minutes if both the inventory and bank are full; that's visible to the player and documented on the wiki.
- `item_use_on` is a new intent, rate limited with the item intents.

## Rejected

- **Scripted quests** (Lua or GDScript on the server): far more power than wave 2 needs, hard to validate in the fast check, and a second language on the server.
- **Triggers in dialogue only** (every stage moved on by dialogue effects): kills, places and item use would each need a dialogue to notice them.
- **Quest areas as data files** (hand-written coordinates): against rule 4, and they'd drift from the scenes.
- **Quest state as one jsonb value on `characters`**, like items: simpler saves, but the API and later tools (quest completion stats, support) want queryable rows, and one row per quest keeps `completed_at` per quest.
- **Refusing to finish a quest with a full inventory:** a player could get stuck at the last step with no clue why; the bank-then-ground order never loses anything.
