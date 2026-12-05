# Quests

## Types

- **Side quests:** short and self-contained. Example: Grug wants the small raptors cleared out of his cave.
- **Quest series:** longer story arcs across several quests, each needing the one before. These carry the main story.

## How a quest is built (data-driven)

Each quest is a file in `data/quests/<id>.json`:
- **Requirements:** skill levels, earlier quests, and Premium for premium quests.
- **Stages:** numbered steps with journal text. Each stage moves on when something happens:
  - talk to an NPC
  - kill N of a creature
  - bring items
  - reach a place (a `QuestTrigger` area in Godot)
  - use an item on something
- **Dialogue:** a small graph of NPC lines and player options. Options can check conditions (quest stage, items, levels) and trigger effects (give or take items, set the stage).
- **Rewards:** XP in chosen skills, items, quest points, and unlocks (new areas, recipes, abilities).

The server tracks each quest's stage and flags in `character_quests`. The client only shows dialogue and the journal.

## The quest journal

A list of quests that aren't started, are in progress or are complete. Selecting one shows the journal text written so far.

## Dialogue

Decided by the owner on 2026-12-04: a box at the bottom of the screen with the NPC's name and line. Options are clicked or pressed 1–4, Space continues to the next line, and walking away or Esc closes it. The server runs the conversation; the client only shows the lines and sends the option picked.

Built in M6 wave 1: the data format (`data/dialogue/<id>.json`, with conditions and effects) is in [content-pipeline.md](../architecture/content-pipeline.md#npcs-and-dialogue), and how the server runs it, with the hooks the quest engine and Hunting fill in, in [world-server.md](../architecture/world-server.md#npcs-and-dialogue).

## Grug's Cave Problem (owner, 2026-12-04)

The first quest: a tutorial-sized side quest that teaches talking to NPCs, combat, picking up drops and eating food. Free, with no requirements.

1. Talk to **Grug** at the greybox's cave mouth, near the spawn: small raptors have moved into his cave. He gives you 2 cooked Lungfish "in case they bite", and the journal says how to eat.
2. Kill the 3 small raptors inside his cave (a spawn of 3 in the cave; kills elsewhere don't count).
3. Pick up the bones they drop and bring Grug 3 Bones.
4. Talk to Grug to finish.

**Rewards:** 200 Crafting XP, a **Fur cape** and 1 quest point. The cape goes in the Back slot with +1 defence and no requirement (a first guess). Lose it and Grug gives you another. Quest points show in the journal; nothing needs them yet.

The first quest series opener was moved to a later milestone by the owner on 2026-12-04.
