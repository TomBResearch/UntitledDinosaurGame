# 0022: Dialogue as a server-only data graph, with named hooks the other engines register

**Status:** Proposed (2026-12-05)

## Context

M6 needs NPCs that talk: Grug gives the first quest, and Hunt Master Krag gives Hunting tasks ([quests.md](../design/quests.md#dialogue), [milestones.md](../roadmap/milestones.md)). Three engines are built in parallel (dialogue, quests, Hunting), so dialogue has to reach quests and Hunting without depending on code that doesn't exist yet. The server is the authority for quest state and items (rule 1), and content is data (rule 3).

## Decision

- **Dialogue is data**, `data/dialogue/<id>.json`: a graph of line nodes (text, up to 4 options or a `next`) and branch nodes (the first target whose conditions hold; the last has none). Options have conditions (`if`) and effects (`do`). NPC types are `data/npcs/<id>.json`, placed by `NpcMarker`s in region scenes (rule 4).
- **Only the server reads it.** The client gets each line as it's shown (`dialogue`, with a step number) and answers with the step and the option's number among those offered. Options whose conditions fail are never sent, so the client can't see or pick them, and every answer is checked again.
- **Effects are all or nothing:** every quest start and named action is asked whether it can happen first, then all items move in one `item.Holder.Make` (reason `dialogue`), then the quest changes and actions run.
- **Other engines join through named hooks** (`region.DialogueHooks`): a `QuestHooks` interface (stage, can start, start, set stage), listeners for "talked to NPC X" and "chose option Y", and maps of named checks, actions and text placeholders. Dialogue data names them (`{"check": "hunting_has_task"}`, `{"action": "hunting_assign"}`, `{hunting_task}`), and the region refuses to start if a dialogue uses one nobody registered.
- **An NPC's facing is its own message** (`npc_facing`, straight after `entity_enter`) rather than a new `entity_enter` field.

## Consequences

- Quests and Hunting each plug in with a few lines (an adapter from their region methods to `QuestHooks`, and their checks and actions), and tests use fakes. Wave 2's content is data only.
- A typo in a hook name fails at startup, in the fast check's content load and in the region's tests, not in front of a player.
- Dialogue text isn't localisable yet: lines are English in the data. When localisation comes, lines get keys.
- Conditions are evaluated on the tick goroutine each time a line is shown or answered; hooks must be cheap.

## Rejected

- **Quest logic inside dialogue files** (stages and rewards defined in the dialogue): mixes two engines' data, and Hunting would need its own copy. The quest engine owns quests; dialogue only asks and tells.
- **Sending the whole dialogue to the client:** shows hidden branches (spoilers) and puts conversation rules in the client (rule 2).
- **Scripted dialogue (Lua or GDScript):** more power than needed, harder to validate, and a second language on the server.
- **A field for facing in `entity_enter`:** changes every entity's message and the shared test vectors for something only NPCs need, while two other sessions are also editing the schema.
