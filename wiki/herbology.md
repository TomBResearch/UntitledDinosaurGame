---
title: Herbology
status: draft
updated: 2026-12-03
---

# Herbology

Pick herbs by hand, then brew them into tonics at a brewing pot. A tonic raises your Strength or Defence for a few minutes, so you hit harder or get hit less. Herbology is a processing skill: it goes from level 1 to [level 100](levels-and-xp.md).

## Picking herbs

Herbs grow in patches. Click a patch and your character picks from it until your inventory is full or the patch is picked clean. You don't need a tool. Each herb gives Herbology XP, and the higher your level, the less often you come away empty-handed. A picked-clean patch grows back after a while.

<!-- gathering-tables: generated from data/nodes/herbology.json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->
| Where | Level | XP | You get |
|---|---|---|---|
| Horsetail patch | 1 | 15 | Horsetail |
| Ginkgo sapling | 10 | 30 | Ginkgo leaf |
| Magnolia bush | 25 | 55 | Magnolia flower |
<!-- /gathering-tables -->

## Brewing

1. Find a brewing pot.
2. Either click the pot, or right-click a herb in your inventory, choose **Use**, then click the pot.
3. You walk up to the pot and a box opens showing what you can brew there. Choose how many: **1**, **5**, **All**, or **X** to type a number.
4. Your character brews them one after another. Each one uses a herb and one other item, takes a moment, and gives Herbology XP.

Brewing never fails.

<!-- recipe-table: generated from data/recipes/herbology.json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->
| Makes | From | Level | XP |
|---|---|---|---|
| Strength tonic | Horsetail, Small tooth | 1 | 25 |
| Defence tonic | Ginkgo leaf, Bones | 10 | 45 |
| Battle tonic | Magnolia flower, Fossil fragment | 25 | 80 |
<!-- /recipe-table -->

Small teeth and bones come from [Digging](digging.md) at a bone pit, or from [small raptors](small-raptor.md). Fossil fragments come from Digging at a fossil bed.

## Drinking tonics

Left-click a tonic, or right-click it and choose **Drink**. A tonic is one dose: drinking it uses it up.

<!-- potion-table: generated from data/recipes/herbology.json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->
| Potion | Raises | By | Lasts |
|---|---|---|---|
| Strength tonic | Strength | 2 + 10% of your level | 5 minutes |
| Defence tonic | Defence | 2 + 10% of your level | 5 minutes |
| Battle tonic | Strength and Defence | 3 + 10% of your level | 5 minutes |
<!-- /potion-table -->

For example, a Strength tonic raises Strength by 2 at level 1, by 4 at level 20 and by 12 at level 100.

- **What a boost does:** it counts in [combat](combat.md), for how often you hit, how hard you hit and how often you're hit. It doesn't let you wield gear you couldn't before, and it doesn't change your combat level.
- **Seeing it:** your skills panel shows a boosted skill as your boosted level over your real one, in green. Next to your health bar, a timer shows how long each boost has left. You're told in the chat box when a boost wears off.
- **Drinking another:** you have at most one boost on each skill. A tonic that gives the same boost or a bigger one starts it again, for the full time. If it would give less than you already have, you're told so and you keep the tonic. A Strength tonic and a Defence tonic work side by side.
- **Above 100:** a boost can take a skill past level 100.
- **When it ends:** a boost lasts its time, and also ends if you die, log out or switch worlds.
