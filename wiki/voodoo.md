---
title: Voodoo
status: draft
updated: 2026-12-04
---

# Voodoo

Fight from a distance with a staff and charm stones. Voodoo is a [combat skill](skills.md#combat): it goes from level 1 to [level 100](levels-and-xp.md). Higher Voodoo means your casts hit more often and harder, and lets you wield better staffs and cast better charm stones.

## Your first staff

Every character has a **Fern staff** and **50 bone charm stones**. Characters made before staffs arrived were given them the next time they logged in with two free inventory spaces.

1. Click the staff in your inventory to wield it. It takes both hands, so anything in your off hand comes off.
2. Click the bone charm stones to put them in your **ammo** slot (the top right of the Equipment tab). If you were wearing shot, it goes back to your inventory.
3. Click a creature. You walk until it's in range and you can see it, then cast at it every 2.4 seconds until it dies, you click somewhere else, or you do something else.

Shot and charm stones share the ammo slot, so when you swap between a slingshot and a staff, swap your ammo too. A staff won't cast shot and a slingshot won't fire charm stones: the chat box tells you if you try.

## Range and line of sight

- A staff reaches **8 metres**: a little shorter than a slingshot, but much further than a club or spear.
- You need a clear line to the target. If a wall or rock is in the way, you walk until you can see it.
- Creatures still chase you and fight back up close. You stand still to cast.

## Charm stones

- **Every cast uses one charm stone** from your ammo slot, hit or miss. Unlike shot, charm stones can't be picked up again.
- **Out of charm stones:** your character stops and the chat box says so. Put more in your ammo slot and attack again.
- **Better charm stones hit harder.** Your staff's accuracy decides how often you hit; the staff's and the charm stone's strength and your Voodoo level decide how hard.
- **Every staff casts charm stones up to its own tier.** A Fern or Hardwood staff casts only bone charm stones; a Pine or Hornbeam staff casts shell charm stones and below; a Ginkgo or Redwood staff casts anything. If your charm stones are too good for your staff, you don't cast and the chat box tells you. A staff's examine text says what it casts.
- Charm stones are made at a workbench with [Crafting](crafting.md#charm-stones): one Stone and one Bones, Shells or Small tooth make 20.

## Bind (key 2)

With a staff in your hands, ability key 2 is **Bind**: you cast at once at the creature under your mouse (or the one you're attacking), and it's **rooted to the spot for 2 seconds**, whether your cast hits or misses. A bound creature can't walk, but it still attacks you if you're close enough, so step back and keep casting. Bind has a 12 second cooldown. See [Abilities](abilities.md#key-2-by-weapon).

## Training

Voodoo earns XP for every point of damage you do with a staff in the **Attack** stance (in **Defend**, your Defence gets it instead), and **Hitpoints** gets a share on top either way. See [Combat](combat.md#stances).

## Staffs

Staffs are made from three logs at a knapping stone with [Weapon-Crafting](weapon-crafting.md#staffs). You need the Voodoo level shown to wield one. Ordinary staffs have no special attack, so ability key 4 is greyed out with one.

The **Raptor's eye staff** is made from a Raptor's eye and three hornbeam logs. It sits between the Hornbeam and Ginkgo staffs and has a special on key 4, **Blast**: a cast at once for a quarter more damage, which also hits every other creature within 2 metres of your target for half damage, every 15 seconds. See [Abilities](abilities.md#weapon-specials). The Raptor's eye is a rare drop from the [Raptor matriarch](raptor-matriarch.md).

<!-- staff-table: generated from data/items.json by dataval -emit-wiki. Don't edit by hand. -->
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

## Charm stone list

You need the Voodoo level shown to put charm stones in your ammo slot.

<!-- charm-table: generated from data/items.json by dataval -emit-wiki. Don't edit by hand. -->
| Charm stone | Bonuses | Needs to cast | Cast from |
|---|---|---|---|
| Bone charm stone | +2 voodoo strength | Nothing | Any staff |
| Shell charm stone | +5 voodoo strength | Voodoo 15 | Pine staff or better |
| Tooth charm stone | +9 voodoo strength | Voodoo 30 | Ginkgo staff or better |
<!-- /charm-table -->
