---
title: Ranged
status: draft
updated: 2026-12-04
---

# Ranged

Fight from a distance with a slingshot. Ranged is a [combat skill](skills.md#combat): it goes from level 1 to [level 100](levels-and-xp.md). Higher Ranged means you hit more often and harder with a slingshot, and lets you wield better slingshots and fire better shot.

## Your first slingshot

Every character has a **Fern slingshot** and **50 stone shot**. Characters made before slingshots arrived were given them the next time they logged in with two free inventory spaces.

1. Click the slingshot in your inventory to wield it. It takes both hands, so anything in your off hand comes off.
2. Click the stone shot to put it in your **ammo** slot (the top right of the Equipment tab). More of the same shot joins the stack.
3. Click a creature. You walk until it's in range and you can see it, then fire at it every 2.4 seconds until it dies, you click somewhere else, or you do something else.

## Range and line of sight

- A slingshot reaches **10 metres**: much further than a club or spear, so you get a few shots in before a creature reaches you.
- You need a clear line to the target. If a wall or rock is in the way, you walk until you can see it.
- Creatures still chase you and fight back up close. Running away doesn't help your aim: you stop to shoot.

## Knockback shot (key 2)

With a slingshot in your hands, ability key 2 is the **Knockback shot**: you fire at once at the creature under your mouse (or the one you're attacking) and knock it **3 metres** straight back from you, whether the shot hits or misses. It uses one shot and has a 12 second cooldown. See [Abilities](abilities.md#key-2-by-weapon).

## Shot

- **Every shot uses one** from your ammo slot, hit or miss.
- **Some can be picked up again.** About 2 in every 5 shots land under the creature you fired at, in one pile for each kind of shot. Only you can see your pile, for 2 minutes. Pick it up and, if it's the shot you're wearing, it goes straight back into your ammo slot.
- **Out of shot:** your character stops and the chat box says so. Put more shot in your ammo slot and attack again.
- **Better shot hits harder.** Your slingshot's accuracy decides how often you hit; the shot's strength and your Ranged level decide how hard.
- **Every slingshot fires shot up to its own tier.** A Fern or Hardwood slingshot fires only stone shot; a Pine slingshot fires flint shot and below, and so on up to the Redwood slingshot, which fires anything. If your shot is too good for your slingshot, you don't fire and the chat box tells you. A slingshot's examine text says what it fires.

## Training

Ranged earns XP for every point of damage you do with a slingshot in the **Attack** stance (in **Defend**, your Defence gets it instead), and **Hitpoints** gets a share on top either way. See [Combat](combat.md#stances).

## Slingshots

Slingshots are made from two logs at a knapping stone with [Weapon-Crafting](weapon-crafting.md). You need the Ranged level shown to wield one.

<!-- slingshot-table: generated from data/items.json by dataval -emit-wiki. Don't edit by hand. -->
| Slingshot | Fires every | Range | Bonuses | Fires up to | Needs to wield |
|---|---|---|---|---|---|
| Fern slingshot | 2.4 s | 10 m | +8 ranged accuracy | Stone shot | Nothing |
| Hardwood slingshot | 2.4 s | 10 m | +14 ranged accuracy | Stone shot | Ranged 10 |
| Pine slingshot | 2.4 s | 10 m | +20 ranged accuracy | Flint shot | Ranged 20 |
| Hornbeam slingshot | 2.4 s | 10 m | +27 ranged accuracy | Granite shot | Ranged 30 |
| Ginkgo slingshot | 2.4 s | 10 m | +34 ranged accuracy | Basalt shot | Ranged 40 |
| Redwood slingshot | 2.4 s | 10 m | +43 ranged accuracy | Obsidian shot | Ranged 50 |
<!-- /slingshot-table -->

## Shot

Shot is knapped from rock at a knapping stone with [Weapon-Crafting](weapon-crafting.md): one rock makes 15 shot. You need the Ranged level shown to put it in your ammo slot.

<!-- shot-table: generated from data/items.json by dataval -emit-wiki. Don't edit by hand. -->
| Shot | Bonuses | Needs to fire | Fired from |
|---|---|---|---|
| Stone shot | +6 ranged strength | Nothing | Any slingshot |
| Flint shot | +17 ranged strength | Ranged 20 | Pine slingshot or better |
| Granite shot | +24 ranged strength | Ranged 30 | Hornbeam slingshot or better |
| Basalt shot | +30 ranged strength | Ranged 40 | Ginkgo slingshot or better |
| Obsidian shot | +38 ranged strength | Ranged 50 | Redwood slingshot |
<!-- /shot-table -->
