---
title: Hunting
status: draft
updated: 2026-12-05
---

# Hunting

Take hunting tasks from a Hunt Master, track down the creatures they name, and earn Hunting XP and Hunt points. Hunting goes from level 1 to [level 100](levels-and-xp.md).

## Getting a task

**Hunt Master Krag** stands by the camp fire where you first arrive. Click him to talk, then pick **Give me a task.** He gives you one task at a time: kill a number of one kind of creature. He picks it at random from the creatures you're ready for, by your Hunting level and your [combat level](combat.md#combat-level), and tells you what and how many.

Talk to him again to:

- **Hear your task again:** ask for a task while you have one and he reminds you.
- **Check how many are left:** ask **How many are left?**
- **Skip your task:** from either of those, pick **Skip it.** He tells you the cost and how many Hunt points you have before you agree ([below](#hunt-points)).
- **Learn about Hunting:** ask **What is Hunting?**

You don't need to go back to him when you finish a task: your points come with the last kill. Go back for the next one.

<!-- hunting-tasks: generated from data/hunting.json and data/creatures/ by dataval -emit-wiki. Don't edit by hand. -->
| Creature | Hunting level | Combat level | Kills | Hunting XP a kill |
|---|---|---|---|---|
| [Small raptor](small-raptor.md) | 1 | 1 | 15–30 | 30 |
| [Protoceratops](protoceratops.md) | 1 | 1 | 15–30 | 40 |
| [Raptor matriarch](raptor-matriarch.md) | 30 | 60 | 3–5 | 400 |
<!-- /hunting-tasks -->

Your task shows in a small tracker at the top left of the screen, with the creature and the kills left. It's hidden when you don't have a task.

## Hunting XP

Every kill of your task's creature gives Hunting XP equal to its hitpoints, on top of your combat XP. Other creatures give no Hunting XP. If you fight alongside someone else, the kill counts for whoever gets the drops: the player who did the most damage.

## Hunt points

<!-- hunting-points: generated from data/hunting.json by dataval -emit-wiki. Don't edit by hand. -->
| | Hunt points |
|---|---|
| Finishing a task | 10 |
| Finishing every 10th task in a row, instead | 50 |
| Skipping a task (resets the streak) | −30 |
<!-- /hunting-points -->

The streak counts the tasks you've finished in a row. Skipping a task costs points and resets the streak to 0, and you can't skip without enough points. For now skipping is the only thing Hunt points buy.

Your Hunt points and streak show in the tracker and at the bottom of the Skills panel.

## Creatures that need a Hunting level

Some creatures can only be hurt by hunters with a high enough Hunting level. If yours is too low, you can't attack them, and the chat box tells you the level you need. None live in the world yet.
