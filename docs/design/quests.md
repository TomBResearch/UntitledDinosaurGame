# Quests

## Types

- **Side quests:** short and self-contained. Example: Grug wants the small raptors cleared out of his cave.
- **Quest series:** longer story arcs across several quests, each needing the one before. These carry the main story.

## How a quest is built (data-driven)

Each quest is a file in `data/quests/<id>.json` (built in M6; the format is in [content-pipeline.md](../architecture/content-pipeline.md#quests)):
- **Requirements:** skill levels, earlier quests, and Premium for premium quests. Levels are base levels: a boost doesn't count. A free quest can't need a premium one.
- **Start text:** what the journal says before you start it (who to see and why).
- **Stages:** numbered steps, each with journal text and what moves it on:
  - **talk** to an NPC, optionally picking one dialogue option
  - **kill** N of a creature, optionally inside a `QuestTrigger` area
  - **bring** items to an NPC: talking to them takes the items and moves on
  - **have** items: moves on as soon as you hold them all
  - **reach** a place: a `QuestTrigger` area placed in Godot
  - **use** an item on an NPC, a creature, a resource node, or the ground inside an area, optionally using it up
  - nothing: the stage moves on only when dialogue says so (a dialogue effect)
- **Complete text:** what the journal says at the end.
- **Dialogue:** a small graph of NPC lines and player options. Options can check conditions (quest stage, items, levels) and trigger effects (give or take items, set the stage). Dialogue can also keep small numbers with a quest ("flags", for example whether you've been given the fish yet).
- **Rewards:** XP in chosen skills, items and quest points. Unlocks (new areas, recipes, abilities) come with the content that needs them.

The server tracks each quest's stage, progress and flags in `character_quests`, and your quest points. The client only shows dialogue and the journal.

## How it plays (the rules)

Built in M6 wave 1 and proved with test quests; the first real quest comes in wave 2.
- **Kills count for whoever gets the drops** (the player who did the most damage), like Hunting tasks. For a kill stage with an area, it's where the creature dies that counts.
- **Stages only move forward.** A quest is never set back a stage, and nothing you send the server can move one except doing what the stage asks.
- **Have and reach stages** are checked the moment you start them too: if you already hold the items or stand in the place, they move on at once.
- **Talking moves stages on as a conversation starts.** Talking to an NPC finishes a "talk to" stage for them, or hands over a "bring" stage's items if you have them all (taken before their first line, so they can thank you). A stage that asks you to pick a particular option moves on only when you pick it, and picking the option that starts a quest never also finishes its first step.
- **When dialogue can't start a quest** (you're missing a level, an earlier quest or Premium), the chat box says why ("You need level 5 Lumberjacking to start …") and the line stays, so you can pick something else.
- **Using an item on something:** pick Use on an item, then click an NPC, a creature or a resource node (you walk up to it first), or the ground at your feet (it's used where you stand). If no quest wants it, "Nothing interesting happens." and the item stays.
- **Rewards when your inventory is full:** each reward item goes in your inventory if it fits, then your bank, and anything your bank can't take lands on the ground at your feet, visible only to you (and gone after 2 minutes, like any dropped item). The "Quest complete!" message says if some went to the bank or the ground. Rewards are never lost to a full inventory and never refused.
- **Saving:** finishing a quest saves your character at once. Other quest progress is saved with everything else (every minute, and when you leave).
- **Dev players** (the test logins) can play quests, but nothing they do is saved.

## The quest journal

The Quests tab beside Combat. Quests are listed in three sections, **in progress**, **not started** and **complete**, coloured yellow, red and green, with your total quest points at the top. Tapping or clicking one shows its journal:
- Not started: the start text, and what it needs ("Needs: level 5 Lumberjacking, Grug's Cave Problem, Premium").
- In progress: each stage reached so far, earlier ones greyed, with kill progress on the current one ("Kill the 3 small raptors in Grug's cave. (2/3)").
- Complete: every stage, the complete text and "Quest complete!".

Starting a quest says so in chat ("You've started a new quest: …"). Finishing one shows a small "Quest complete!" box at the top of the screen with the quest's name and rewards for 8 seconds (a click or tap closes it), and a line in chat.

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

Built in M6 wave 2 (`data/quests/grugs_cave_problem.json`, `data/npcs/grug.json`, `data/dialogue/grug.json`):
- **Stage 1** moves on when you take the fish (Grug's "Thanks, Grug." option, id `take_fish`), so walking off before then leaves you on it, and a full inventory refuses the fish and keeps you there.
- **Stage 2** counts small raptors that die inside the `grugs_cave` area: the inside of the cave, up to its mouth. The raptors near the spawn don't count.
- **Stage 3** takes the 3 Bones as you start talking to Grug; **stage 4** finishes when you pick "Glad to help, Grug." in that same conversation.
- **The Fur cape** gives +1 defence against all three classes (melee, ranged and Voodoo), and isn't tradeable (a first guess: it's a quest reward Grug replaces for free).
- **A new cape** is offered once the quest is done and you have none carried, worn or in the bank. One on the ground doesn't count.

The first quest series opener was moved to a later milestone by the owner on 2026-12-04.
