---
title: Weapon-Crafting
status: draft
updated: 2026-12-04
---

# Weapon-Crafting

Turn logs, bones and stone into spears, clubs, daggers, slingshots, shot and staffs at a knapping stone. Weapon-Crafting is a [processing skill](skills.md#processing): it goes from level 1 to [level 100](levels-and-xp.md).

## How to make a weapon

1. Gather what you need: logs from [Lumberjacking](lumberjacking.md), stone, flint and other rock from [Excavating](excavating.md), and bones from [Digging](digging.md) or from creatures.
2. Find a knapping stone: a flat grey anvil stone with flakes around it. There's one a few steps from the camp fire where you start.
3. Either click the knapping stone, or right-click one of your materials, choose **Use**, then click the stone.
4. You walk up to it and a box opens showing what you can make there with what you carry, and what each one uses. Choose how many: **1**, **5**, **All**, or **X** to type a number.
5. Your character makes them one after another. Each one takes a moment, uses up its materials and gives Weapon-Crafting XP.
6. You stop when you've made as many as you asked for, when you run out of materials, or when you walk away or use an item.

Making a weapon never fails: if you have the level and the materials, you get the weapon. Shot comes 15 at a time from one rock.

<!-- recipe-table: generated from data/recipes/weaponcrafting.json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->
| Makes | From | Level | XP |
|---|---|---|---|
| Wooden spear | 2 × Logs | 1 | 20 |
| Fern slingshot | 2 × Logs | 1 | 20 |
| 15 × Stone shot | Stone | 1 | 10 |
| Fern staff | 3 × Logs | 1 | 30 |
| Bone club | 2 × Bones | 5 | 30 |
| Hardwood bone spear | 2 × Hardwood logs, Bones | 10 | 60 |
| Hardwood slingshot | 2 × Hardwood logs | 12 | 55 |
| Hardwood staff | 3 × Hardwood logs | 14 | 80 |
| Hardwood bone club | Hardwood logs, Bones | 15 | 50 |
| Flint spear | 2 × Pine logs, Flint | 20 | 85 |
| 15 × Flint shot | Flint | 20 | 30 |
| Pine slingshot | 2 × Pine logs | 22 | 80 |
| Pine staff | 3 × Pine logs | 24 | 120 |
| Stone club | Pine logs, Stone | 25 | 75 |
| Sharp-tooth dagger | Razor-sharp tooth, Bones | 28 | 110 |
| Granite spear | 2 × Hornbeam logs, Granite | 30 | 120 |
| 15 × Granite shot | Granite | 30 | 50 |
| Hornbeam slingshot | 2 × Hornbeam logs | 32 | 115 |
| Hornbeam staff | 3 × Hornbeam logs | 34 | 170 |
| Granite club | Hornbeam logs, Granite | 35 | 105 |
| Raptor's eye staff | Raptor's eye, 3 × Hornbeam logs | 36 | 185 |
| Basalt spear | 2 × Ginkgo logs, Basalt | 40 | 165 |
| 15 × Basalt shot | Basalt | 40 | 75 |
| Ginkgo slingshot | 2 × Ginkgo logs | 42 | 155 |
| Ginkgo staff | 3 × Ginkgo logs | 44 | 230 |
| Basalt club | Ginkgo logs, Basalt | 45 | 145 |
| Obsidian spear | 2 × Redwood logs, Obsidian | 50 | 220 |
| 15 × Obsidian shot | Obsidian | 50 | 105 |
| Redwood slingshot | 2 × Redwood logs | 52 | 205 |
| Redwood staff | 3 × Redwood logs | 54 | 300 |
| Obsidian club | Redwood logs, Obsidian | 55 | 195 |
<!-- /recipe-table -->

## Melee weapons

Spears stab and are the more accurate; clubs crush and hit harder. Each material makes a spear and a club. The Sharp-tooth dagger is quick, but needs a rare [razor-sharp tooth](small-raptor.md#drops). To wield a weapon you need the Strength level shown; making it only needs the Weapon-Crafting level. Click a weapon in your inventory to wield it. See [Combat](combat.md).

<!-- weapon-table: generated from data/recipes/weaponcrafting.json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->
| Weapon | Style | Swings every | Accuracy | Strength | Needs to wield |
|---|---|---|---|---|---|
| Wooden spear | Stab | 2.4 s | +6 | +3 | Nothing |
| Bone club | Crush | 2.4 s | +8 | +8 | Nothing |
| Hardwood bone spear | Stab | 2.4 s | +16 | +11 | Strength 10 |
| Hardwood bone club | Crush | 2.4 s | +11 | +16 | Strength 10 |
| Flint spear | Stab | 2.4 s | +22 | +15 | Strength 20 |
| Stone club | Crush | 2.4 s | +15 | +22 | Strength 20 |
| Sharp-tooth dagger | Slash | 1.8 s | +24 | +16 | Strength 25 |
| Granite spear | Stab | 2.4 s | +30 | +21 | Strength 30 |
| Granite club | Crush | 2.4 s | +21 | +30 | Strength 30 |
| Basalt spear | Stab | 2.4 s | +38 | +27 | Strength 40 |
| Basalt club | Crush | 2.4 s | +27 | +38 | Strength 40 |
| Obsidian spear | Stab | 2.4 s | +48 | +34 | Strength 50 |
| Obsidian club | Crush | 2.4 s | +34 | +48 | Strength 50 |
<!-- /weapon-table -->

The Sharp-tooth dagger also has a special attack on key 4, **Bleed**. The other weapons here have none. See [Abilities](abilities.md#weapon-specials).

Accuracy makes you miss less, and strength raises your best hit.

## Slingshots and shot

Slingshots are made from two logs of one wood, and shot from one rock (15 at a time). You need a [Ranged](ranged.md) level to wield a slingshot or fire shot, and each slingshot fires shot only up to its own tier. See [Ranged](ranged.md).

<!-- slingshot-table: generated from data/recipes/weaponcrafting.json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->
| Slingshot | Fires every | Range | Bonuses | Fires up to | Needs to wield |
|---|---|---|---|---|---|
| Fern slingshot | 2.4 s | 10 m | +8 ranged accuracy | Stone shot | Nothing |
| Hardwood slingshot | 2.4 s | 10 m | +14 ranged accuracy | Stone shot | Ranged 10 |
| Pine slingshot | 2.4 s | 10 m | +20 ranged accuracy | Flint shot | Ranged 20 |
| Hornbeam slingshot | 2.4 s | 10 m | +27 ranged accuracy | Granite shot | Ranged 30 |
| Ginkgo slingshot | 2.4 s | 10 m | +34 ranged accuracy | Basalt shot | Ranged 40 |
| Redwood slingshot | 2.4 s | 10 m | +43 ranged accuracy | Obsidian shot | Ranged 50 |
<!-- /slingshot-table -->

<!-- shot-table: generated from data/recipes/weaponcrafting.json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->
| Shot | Bonuses | Needs to fire | Fired from |
|---|---|---|---|
| Stone shot | +6 ranged strength | Nothing | Any slingshot |
| Flint shot | +17 ranged strength | Ranged 20 | Pine slingshot or better |
| Granite shot | +24 ranged strength | Ranged 30 | Hornbeam slingshot or better |
| Basalt shot | +30 ranged strength | Ranged 40 | Ginkgo slingshot or better |
| Obsidian shot | +38 ranged strength | Ranged 50 | Redwood slingshot |
<!-- /shot-table -->

## Staffs

Staffs are made from three logs of one wood. You need a [Voodoo](voodoo.md) level to wield one, and each staff casts charm stones only up to its own tier. Charm stones are made with [Crafting](crafting.md#charm-stones). See [Voodoo](voodoo.md).

<!-- staff-table: generated from data/recipes/weaponcrafting.json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->
| Staff | Casts every | Range | Bonuses | Casts up to | Needs to wield |
|---|---|---|---|---|---|
| Fern staff | 2.4 s | 8 m | +8 voodoo accuracy, +4 voodoo strength | Bone charm stone | Nothing |
| Hardwood staff | 2.4 s | 8 m | +14 voodoo accuracy, +8 voodoo strength | Bone charm stone | Voodoo 10 |
| Pine staff | 2.4 s | 8 m | +20 voodoo accuracy, +13 voodoo strength | Shell charm stone | Voodoo 20 |
| Hornbeam staff | 2.4 s | 8 m | +27 voodoo accuracy, +18 voodoo strength | Shell charm stone | Voodoo 30 |
| Raptor's eye staff | 2.4 s | 8 m | +31 voodoo accuracy, +21 voodoo strength | Shell charm stone | Voodoo 36 |
| Ginkgo staff | 2.4 s | 8 m | +34 voodoo accuracy, +23 voodoo strength | Tooth charm stone | Voodoo 40 |
| Redwood staff | 2.4 s | 8 m | +43 voodoo accuracy, +29 voodoo strength | Tooth charm stone | Voodoo 50 |
<!-- /staff-table -->
