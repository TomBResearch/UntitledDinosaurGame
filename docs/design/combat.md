# Combat

This is a first draft. The numbers come later, in `data/`, and are tuned in playtests. The exact formulas are private ([ADR 0008](../decisions/0008-public-wiki-private-docs.md)).

## Basics

- **Click a creature to attack.** You walk into range: melee 1.5 m, ranged and Voodoo set by the weapon, usually 8–12 m with line of sight. Then you auto-attack until the target dies, you click elsewhere, or you're out of range.
- **Your weapon sets your attack speed** (for example a bone club hits every 2.4 s and a flint dagger every 1.8 s), along with your style (crush, stab, slash, ranged or voodoo) and your range.
- **Each hit is rolled:** a hit chance from your accuracy against the target's defence for that style, then damage from 0 up to a max hit set by your skill level and strength bonus.
- **Combat bonuses** come from every equipped item:

| Bonus | Styles |
|---|---|
| Accuracy | melee, ranged, voodoo |
| Strength (damage) | melee, ranged, voodoo |
| Defence | melee, ranged, voodoo |
| Other | ability modifiers (for example "Dash distance +100%"; supported, none on any item yet) |

- **Combat XP** is earned per point of damage dealt, and goes by **stance** (owner, 2026-12-02): **Attack** gives it to the skill matching your style (Strength for melee); **Defend** gives it to Defence instead. **Hitpoints always gets a third on top.** **Hunting** gets XP if you're on a task (M6).
- **Your maximum HP** comes from your Hitpoints level, and your chance to avoid being hit comes from Defence plus your armour bonuses. The first armour is Crafting's hide armour (M4, Defence 10 to wear, +22 melee and ranged defence for the full set; [skills.md](skills.md#crafting-in-m4)).
- **Healing** comes from eating cooked food ([below](#healing)). Eating has a short delay, which also delays your next attack.
- **Boosts** from Herbology's tonics (M4, [herbology.md](herbology.md#boost-rules)) raise Strength or Defence for 5 minutes.
  - Combat rolls use the boosted level: accuracy, max hit and the defence roll. It can go past 100.
  - Combat level, gear requirements and XP use the real level.

## Ranged (owner, 2026-12-03)

Built in M5's Ranged task. The owner approved the proposal on 2026-12-03 with one change (each slingshot fires shot only up to its own tier). The numbers are first guesses, tuned in `data/items.json`, `data/recipes/weaponcrafting.json` and `data/combat.json`.
- **Slingshots** are two-handed, fire every 2.4 s and reach **10 m** (3D), with **line of sight**: the straight line to the target must cross no edge of the navmesh. Out of range or out of sight, you walk until you're in both, then stop and fire.
- **Shot** is worn in the ammo slot. **Each attack uses one**, hit or miss. **40% land under the target** for the shooter to pick up, in one pile per kind of shot, seen only by them for the ground item time (120 s); each new shot added to a pile restarts its time. Picking up the shot you're wearing puts it straight back in the ammo slot.
- **No shot** (or running out mid-fight) stops the attack, and the chat box says "You have no shot left."
- **Each slingshot fires shot only up to its own tier** (the owner's change): Fern and Hardwood fire stone shot; Pine fires flint and below; Hornbeam granite and below; Ginkgo basalt and below; Redwood anything. Shot that's too good stops the attack with a message naming both ("Flint shot is too good for your Fern slingshot to fire."). The examine text and the wiki say what each slingshot fires up to.
- **Rolls:** the slingshot gives ranged accuracy; the shot gives ranged strength; the Ranged level rolls accuracy and the max hit. The formulas are melee's, with the ranged bonuses and the ranged defence of the target.
- **XP:** 4 per damage to **Ranged** in the Attack stance (Defence in Defend), and a third of that to Hitpoints, as in melee.
- **No special attack:** slingshots have none (owner, 2026-12-03; only weapons made from a rare drop have a weapon special). Key 2's ranged utility is the **knockback shot**, built with M5's Voodoo task ([below](#abilities-keys-14)).
- **Starting kit:** every character gets a **Fern slingshot and 50 stone shot**, as starting-kit top-up 3 for characters made earlier.

| Slingshot | Weapon-Crafting | XP | From | Ranged to wield | Ranged accuracy | Fires up to |
|---|---|---|---|---|---|---|
| Fern | 1 | 20 | 2 Logs | – | +8 | Stone shot |
| Hardwood | 12 | 55 | 2 Hardwood logs | 10 | +14 | Stone shot |
| Pine | 22 | 80 | 2 Pine logs | 20 | +20 | Flint shot |
| Hornbeam | 32 | 115 | 2 Hornbeam logs | 30 | +27 | Granite shot |
| Ginkgo | 42 | 155 | 2 Ginkgo logs | 40 | +34 | Basalt shot |
| Redwood | 52 | 205 | 2 Redwood logs | 50 | +43 | Obsidian shot |

| Shot (15 from one rock) | Weapon-Crafting | XP per action | Ranged to fire | Ranged strength |
|---|---|---|---|---|
| Stone | 1 | 10 | – | +6 |
| Flint | 20 | 30 | 20 | +17 |
| Granite | 30 | 50 | 30 | +24 |
| Basalt | 40 | 75 | 40 | +30 |
| Obsidian | 50 | 105 | 50 | +38 |

Shot does about 80–90% of the same tier's club damage, because you get hits in from range: at level 1 stone shot's max hit is 10 (the Bone club's), and at level 50 obsidian shot's is 92 (the Obsidian club's 101). Creatures are still melee: a raptor runs at you as soon as you hit it.

## Voodoo (owner, 2026-12-03)

Built in M5's Voodoo task, as proposed and approved by the owner on 2026-12-03, with the Raptor's eye staff added the same day. The numbers are first guesses, tuned in `data/items.json`, `data/recipes/weaponcrafting.json`, `data/recipes/crafting.json` and `data/combat.json`.
- **Voodoo reuses Ranged's attack:** the same range and navmesh line of sight, one ammo used per attack, the same accuracy and max-hit formulas with the voodoo bonuses and the target's voodoo defence, and the same XP (4 per damage to **Voodoo** in the Attack stance, Defence in Defend, a third on top to Hitpoints).
- **Staffs** are two-handed, cast every **2.4 s** and reach **8 m**. Each is made from 3 logs at the Knapping stone and has no special, except the Raptor's eye staff.
- **Charm stones** go in the ammo slot. **One is used per cast**, hit or miss, and **none are recovered** (`voodoo.recover_pct` 0). They're made at the Workbench with Crafting: 1 Stone and 1 secondary make 20.
- **Ammo has a class.** Shot is ranged ammo and charm stones are voodoo ammo (`ammo.class` in `items.json`); a staff won't cast shot and a slingshot won't fire charm stones ("Your Fern staff can't cast Stone shot.").
- **Each staff casts charm stones only up to its tier:** Fern and Hardwood cast bone; Pine, Hornbeam and the Raptor's eye staff cast shell and below; Ginkgo and Redwood cast any.
- **Starting kit:** every character gets a **Fern staff and 50 bone charm stones**, as starting-kit top-up 4 for characters made earlier.
- At level 1 with a Fern staff and bone charm stones the max hit is 10, as with stone shot; at level 50 with a Redwood staff and tooth charm stones it's 92, as with obsidian shot. A staff hits about as hard as a slingshot of the same tier, with 2 m less reach, and its charm stones are never recovered; Bind is its edge.

| Staff | Weapon-Crafting | XP | From | Voodoo to wield | Voodoo accuracy | Voodoo strength | Casts up to |
|---|---|---|---|---|---|---|---|
| Fern | 1 | 30 | 3 Logs | – | +8 | +4 | Bone |
| Hardwood | 14 | 80 | 3 Hardwood logs | 10 | +14 | +8 | Bone |
| Pine | 24 | 120 | 3 Pine logs | 20 | +20 | +13 | Shell |
| Hornbeam | 34 | 170 | 3 Hornbeam logs | 30 | +27 | +18 | Shell |
| Raptor's eye | 36 | 185 | 1 Raptor's eye, 3 Hornbeam logs | 36 | +31 | +21 | Shell |
| Ginkgo | 44 | 230 | 3 Ginkgo logs | 40 | +34 | +23 | Tooth |
| Redwood | 54 | 300 | 3 Redwood logs | 50 | +43 | +29 | Tooth |

| Charm stone (20 from 1 Stone and 1 secondary) | Secondary | Crafting | XP | Voodoo to cast | Voodoo strength |
|---|---|---|---|---|---|
| Bone | Bones | 1 | 10 | – | +2 |
| Shell | Shells | 15 | 25 | 15 | +5 |
| Tooth | Small tooth | 30 | 50 | 30 | +9 |

- **The Raptor's eye staff** (owner, 2026-12-03) is made at Weapon-Crafting 36 from a **Raptor's eye** (`raptors_eye`, the Raptor matriarch's 1-in-100 rare drop, [below](#the-raptor-matriarch-owner-2026-12-03)) and 3 hornbeam logs, and never fails. Its bonuses sit about halfway between the Hornbeam and Ginkgo staffs. Its key 4 special is **Blast** ([below](#abilities-keys-14)). The owner asked to cast up to shell; tooth (Voodoo 30) would also fit a staff that needs Voodoo 36, and is a one-number change (`ammo_tier` 3).

## Healing

Built in M3 (Angling, Cooking and eating). The numbers are first guesses, tuned in `data/`.
- **Eat** a cooked food item (its first option, so a left click) to heal by its `food.heal` in `data/items.json` (Lungfish 30, Coelacanth 60; HP is 10 per Hitpoints level, so 100 at the starting Hitpoints 10), never above your maximum HP. The food is used up.
- **The eat delay** is `data/progression.json` `eating.delay_ms` (1.8 s): you can't eat again until it's over, and your next attack waits until then too. Clicking food again during it does nothing.
- **Eating at full HP is allowed** (proposed in the M3 task and accepted by the owner, 2026-12-02): the food is used up and heals nothing.
- **Eating doesn't stop a fight:** you keep your target, and your next swing waits for the eat delay.
- Raw and burnt food can't be eaten.

## Decided by the owner (2026-12-02)

- **Combat level (C2):** the best of Strength, Ranged and Voodoo, **plus** Defence, **plus** Hitpoints, with no scaling. A new character is 1 + 1 + 10 = 12; the most is 300. It's shown next to player names, in the skills panel and in the combat panel. A creature's level is worked out the same way from its data: attack level + defence level + its HP over `hp_per_level`, rounded up (the small raptor is 2 + 1 + 3 = 6).
- **Stances:** two, Attack and Defend, as above. The stance only moves XP; it gives no hidden bonus. It's saved with the character.
- **Hitpoints starts at level 10** (1,805 XP). A character with less is raised to it once, when it next loads (XP never goes down, so once is automatic).
- **Starting kit:** new characters also get a **Bone club**. Characters made earlier get kit items added later once each, when they next join with room, through a versioned starting-kit top-up ([items-and-bank.md](items-and-bank.md#inventory)).
- **The small raptor is passive:** it wanders near its spawn, fights back only when attacked, chases up to its leash distance, then walks home and heals fully.

## M3 numbers (first guesses, tuned in playtests)

The formulas and numbers are in `data/combat.json`, which is server-only ([ADR 0008](../decisions/0008-public-wiki-private-docs.md)); creature numbers are in `data/creatures/`.

| | Value |
|---|---|
| Max HP | 10 per Hitpoints level (100 at level 10, 1,000 at 100) |
| XP per damage | 4 to the stance's skill, plus a third of that (1⅓) to Hitpoints. The fraction is carried from hit to hit, so none is lost to rounding. |
| Melee range | 1.5 m (3D) |
| Ranged | Slingshots reach 10 m with line of sight; 40% of shot can be picked up ([below](#ranged-owner-2026-12-03)) |
| Bare hands | Crush, every 2.4 s, no bonuses |
| Bone club | Crush, every 2.4 s, +8 melee accuracy, +8 melee strength, no level needed |
| Hit chance | attack roll = (level + 8) × (accuracy bonus + 64); defence roll = (Defence + 8) × (defence bonus + 64); if attack > defence, 1 − (defence + 2) / (2 × (attack + 1)), otherwise attack / (2 × (defence + 1)) |
| Max hit | round((Strength + 8) × (strength bonus + 64) / 64): 10 at level 1 with the club, 122 at 100 |
| Damage | evenly from 0 to the max hit, on a hit |
| Respawn | 3 s after death; a creature's body stays 2.5 s |
| Regeneration | 1 HP every 6 s, from 10 s after your last attack or the last attack on you |
| Small raptor | 30 HP, attack level 2 (max hit 6, slash, every 2.4 s), Defence 1, walks 2 m/s, runs 4 m/s, wanders 6 m every 4–12 s, leash 14 m, respawns after 30 s, drops bones plus one roll on its drop table, with a 1/100 Razor-sharp tooth ([items-and-bank.md](items-and-bank.md#drops-and-ground-items)) |

| Protoceratops | 40 HP, attack level 2 (max hit 7, crush, every 3.0 s), Defence 2, walks 1.5 m/s, runs 3 m/s, wanders 5 m every 5–15 s, leash 12 m, respawns after 40 s, drops bones and a Protoceratops hide plus one roll on its drop table, with no rare drop ([below](#the-protoceratops-owner-2026-12-03)) |

With these, a new character with the club kills a raptor in about 20–30 s and loses about 15–20 HP doing it, so a few fights in a row need food (Cooking, M3) or a death. The first kill takes Strength to level 2.

## Regeneration and auto-retaliate (owner, 2026-12-02)

- **HP regenerates slowly out of combat** (C5): once 10 s have passed since you last attacked or were attacked (a miss counts), a hurt player gets 1 HP back every 6 s (`data/combat.json` `regen`: `hp`, `every_ms`, `after_combat_ms`). That's about 10 HP a minute, so food still matters in a fight but walking around heals you slowly. The dead don't regenerate. Creatures don't either: they heal fully when they go home.
- **Auto-retaliate is on by default** (C6), with a toggle in the combat panel. If you're idle (standing still, not fighting, gathering, cooking, walking up to something or banking) and something attacks you, you attack it back. If you're busy, nothing changes. The setting is saved with the character.

## The Protoceratops (owner, 2026-12-03)

M4's hide creature. It's where Protoceratops hides come from, for Crafting's hide armour at a Workbench ([skills.md](skills.md#crafting-in-m4)). Proposed in the M4 Protoceratops task and approved by the owner as proposed:
- **A sheep-sized, frilled herbivore** that grazes in a small herd: one spawn site with four, sharing a home, in the greybox a walk north of the player spawn (away from the raptors).
- **Passive, like the raptor:** it fights back only when attacked, chases to its 12 m leash, then walks home and heals. **No herd defence:** only the one you hit fights back; the rest keep grazing.
- **A little tougher, but slower:** combat level 8 (2 + 2 + 4) against the raptor's 6, with 40 HP, Defence 2 and fewer, heavier hits (max hit 7 every 3.0 s, about the raptor's damage per second). It walks at 1.5 m/s and runs at 3 m/s, so a player outruns it. All of this is data in `data/creatures/protoceratops.json`; its AI is the raptor's.
- **Drops:** bones and a **Protoceratops hide** always, then one roll out of 100: Shells 2–8 (35), Small tooth (15), Flint (10), nothing (40). **No rare drop.**
- **Look:** a greybox `protoceratops` shape (a low, wide body on four stubby legs, a beaked head and a frill tilted back), in dusty tan `#a08c6c`.

With these, a new character with the club needs about 30–40 s a kill and loses about 15–20 HP.

## Abilities (keys 1–4)

Built in M5 (owner's answers, 2026-12-03). The numbers are in `data/abilities.json`; the engine is in [world-server.md](../architecture/world-server.md#abilities).

| Key | Ability | Cooldown | What it does |
|---|---|---|---|
| 1 | **Dash** (everyone) | 8 s | Move up to 4 m in a straight line towards the ground point under the mouse, over 0.3 s, stopping short of walls. You can't be hit for those 0.3 s. It stops attacking, like a click on the ground. On touch: tap the bar button, then tap the ground. |
| 2 | **Utility**, set by your weapon's class | 12 s | **Melee** (bare hands count): **Leap**, a gap-closer only. Jump at a creature 1.5–6 m away (the one under the mouse, or the one you're attacking) and land 1 m from it, attacking it. **Ranged:** the **Knockback shot**, pushing the creature 3 m back. **Voodoo:** **Bind**, rooting it for 2 s. |
| 3 | **Brace** (everyone) | 20 s | Take half damage for 2 s. |
| 4 | **Weapon special**, set by the main-hand weapon | per special | Only weapons made from a rare drop have one: the Sharp-tooth dagger's **Bleed** (15 s) and the Raptor's eye staff's **Blast** (15 s). Ordinary craftable weapons (spears, clubs, slingshots and staffs) have none, so key 4 is greyed out with them. |

- **No shared cooldown.** Each key has its own, kept by key, so swapping weapons doesn't reset key 4. Cooldowns aren't saved across logins.
- **Bleed:** pressing 4 arms it on the creature you're attacking. It strikes at once if you're in range (or as soon as you are), in place of your next swing, so your swing timer restarts from it. Whether that strike hits or misses, the creature bleeds 3 times, once a second, each for a quarter of your max hit (at least 1). Pressing 4 again, or changing target, disarms it.
- **Knockback shot** (owner, 2026-12-03): an immediate shot at the creature under the mouse or the one you're attacking, in place of your next one (your attack timer restarts from it), using one shot. It needs the target in range and in sight. Hit or miss, the creature is pushed **3 m** straight away from you over 0.2 s, stopping short of the navmesh edge.
- **Bind** (owner, 2026-12-03): an immediate cast the same way, using one charm stone. Hit or miss, the creature is **rooted for 2 s**: it can't move, but it still attacks anyone in its reach. A new bind restarts the 2 s. The client shows a ring at its feet.
- **Knockback, bind and the leash:** normal leash rules apply. A creature knocked or held past its leash gives up and walks home as usual; a bound creature waits until the root ends before walking home. **No creature is immune**, the Raptor matriarch included (the owner's change to the proposal). `data/abilities.json` has no immunity list; one can be added if a later boss needs it.
- **Blast** (owner, 2026-12-03; the Raptor's eye staff's special): pressing 4 arms it like Bleed. It casts at once when the target is in range and in sight, in place of your next cast, using one charm stone. The target takes **125%** of a normal cast's damage, and **every other attackable creature within 2 m** of the target takes **50%**. Each hit rolls accuracy and damage on its own, like a normal cast; each one hit is in combat with you. 15 s cooldown. The client shows a burst ring out to the radius.
- **Auto-attack timing** is unchanged by abilities, except key 2's knockback shot and bind and the specials.
- **Gear modifiers:** worn items can change an ability (`equip.modifiers` in `items.json`): its cooldown, a dash's, leap's or knockback's distance, a brace's or bind's length, a bleed's or blast's damage, or a blast's radius, each by a percentage. The engine supports them and tests prove them with test data, but no item has one yet: the "Raptor-hide sandals" and "Vine bracers" examples are dropped.
- **Dropped:** the club's stun (owner, 2026-12-03).
- All ability timing is checked and applied by the server ([ADR 0002](../decisions/0002-free-movement-server-paths.md)). The client sends only "use key N", with the creature or ground point under the mouse.

## Creatures and boss mechanics

- **Creature AI:** creatures wander near their spawn, become aggressive within a radius (some), chase up to a leash distance, then return to their spawn and heal fully.
- **Boss attacks are shown as ground shapes before they land** (circle, cone, line or ring). Each shape lasts at least 600 ms (`ground_shapes.min_warn_ms`), and longer for heavier attacks. On the tick an attack lands, the server checks every player's position against the shape. Built in M5 ([world-server.md](../architecture/world-server.md#ground-shapes)); the first creature to use them is the Raptor matriarch.
- These are positional, with no grid. Dash exists to get out of them: walking or dashing out before the land tick avoids the hit, and so does being mid-dash on that tick. Brace halves it.
- Dev players can cast test shapes with `::shape` ([world-server.md](../architecture/world-server.md#dev-commands)). The Protoceratops stays unchanged.

## The Raptor matriarch (owner, 2026-12-03)

M5's mini-boss, the first creature with ground attacks. Proposed in the M5 matriarch task and approved by the owner as proposed, with two changes (the rare drop, and how she meets the Voodoo root and knockback). The numbers are in `data/creatures/raptor_matriarch.json` and `data/drops/raptor_matriarch.json`; the engine is in [world-server.md](../architecture/world-server.md#bosses). Sized for tier-10 to tier-20 gear (Strength 10–20 with a Hardwood-bone or Stone club, Defence 10–15 in hide armour, 150–220 HP, Coelacanths).

| | |
|---|---|
| Combat level | **80**: attack 25 (accuracy +20), Defence 15 (+10 against every class), **400 HP** |
| Bite | Slash, max hit 12, every 2.4 s |
| Speed | Walks 2.5 m/s, runs 4.5 m/s |
| Behaviour | **Aggressive** within 8 m; leash 18 m; wanders 4 m; respawns after **2 minutes** |
| Lair | The top of the north-west plateau, centred at (-68, 12, -72), up the east ramp. A camp fire and respawn point at the top of the ramp (-42, 12, -58) are its entrance. |

**Her attacks** are shown as ground shapes and do fixed damage (no accuracy roll: dodging is the defence; Brace halves it). She doesn't bite or walk while one is showing.

| Attack | Shape | Warning | Damage | How often |
|---|---|---|---|---|
| Pounce | Circle, 2.5 m radius, where her target stands (within 12 m). She leaps and lands in the middle as it lands. | 1.0 s | 20 | Every 10 s, first 3 s into a fight. At or below 50% HP, twice in a row, 1.2 s apart. |
| Tail sweep | Ring round her, from 1 m to 4.5 m (cast while her target is within 4.5 m) | 1.4 s | 30 | Every 15 s, first 7 s into a fight |

- **The sweep's ring is 4.5 m, not the proposed 5.5 m** (the task's change after approval, reported to the owner): from melee range (up to 1.5 m) a 4 m dash only reached the 5.5 m edge, which counts as inside. At 4.5 m one dash from anywhere in the ring clears it.
- **Walking** (4 m/s) can just get out of either in time; **Dash** always does, but its 8 s cooldown means the two sometimes overlap, so you walk out of one or Brace it.
- **The call:** once a fight, when her HP first reaches 50% or below, she roars ("The Raptor matriarch calls for help!") and **two small raptors** appear beside her and attack her target. They have their normal stats and give XP, drop nothing, and disappear as soon as her fight ends (she dies, gives up and goes home, or her target dies or leaves). They never respawn.
- **Giving up** (leashed, or her target gone) resets her: her attacks start again from their first times next fight, and once she's healed at home she can call again.
- **The Voodoo root and knockback** (owner, 2026-12-03: she isn't immune) work on her like any creature. **What you see is what lands:** a shape already showing lands where it was drawn, even if a knockback moves her. A root stops her walking and pouncing; a pounce that comes due waits until the root ends, and she still bites and tail-sweeps where she stands.
- **Drops:** 3 bones and 25–50 shells always, then one roll out of 100: Shells 40–80 (40), Small tooth 2–4 (30), Flint ×3 (15), Razor-sharp tooth (10), nothing (4), and the **Raptor's eye** (1). The eye is her only rare drop (announced and audited), a tradeable crafting material. The owner's change: it makes the **Raptor's Eye Staff** (Weapon-Crafting 36, from the eye and 3 Hornbeam logs; Voodoo 36 to wield; stats between the tier-30 and tier-40 staffs; a **Blast** special: 125% of a normal hit on the target and 50% on everything attackable within 2 m of it), which the Voodoo task builds. The proposed sickle-claw trophy and the "Raptor-hide sandals" (Dash distance doubled) are dropped.
- **Death in her lair** wakes you at the ramp-top camp fire, the nearest respawn point.
- **Look:** the raptor shape at 1.8× size, in dark rust `#7a4630`.

With these, a tier-20 player who dodges everything beats her in about 2 minutes on one or two Coelacanths (the acceptance test); one who stands in her attacks takes 20 or 30 more each time.

## Death

See [death.md](death.md). Death is safe.
