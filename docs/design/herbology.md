# Herbology

Herbology is a processing skill ([skills.md](skills.md)): you pick herbs by hand and brew them into one-dose tonics at a brewing pot. A tonic boosts Strength or Defence for a few minutes. Built in the M4 task "Herbology". The player-facing page is [wiki/herbology.md](../../wiki/herbology.md); how it's built is in [world-server.md](../architecture/world-server.md#boosts-herbology) and [client.md](../architecture/client.md#herbology-and-boosts).

## Decided by the owner (2026-12-03)

These were all accepted as proposed:
- **One station per skill:** Herbology's is the **Brewing pot**, with the action **Brew**.
- **Herbs** grow in patches. These are gathering nodes you pick by hand, with no tool, for Herbology XP.
- **Potions** are one-dose **tonics**: brew a herb with a secondary item. A tonic raises Strength or Defence by a few levels for about 5 minutes.
  - Cures wait until something poisons you.
  - There are no healing potions: food heals.
- The names, levels, inputs and numbers below.
- **Brewing never fails.** Burning is Cooking's thing, and the secondaries cost other skills' time to get.
- **The boost rules** are listed [below](#boost-rules).
- **Mobile:** desktop first, with touch-safe UI. Boost timers sit beside the HP label, so you don't need to hover to see the time left.

The owner is also adding a "Ginkgo logs" tree tier for Lumberjacking and Weapon-Crafting. Keep the names distinct: the herb is the *Ginkgo leaf* from a *Ginkgo sapling*, never a "Ginkgo tree".

## Herb patches

The numbers are first guesses for the [pacing targets](progression.md#pacing-targets-private), tuned in `data/nodes/herbology.json`.

| Patch | Level | XP | Gives | Attempt | Success | Herbs, then regrows in |
|---|---|---|---|---|---|---|
| Horsetail patch | 1 | 15 | Horsetail | 2.4 s | 50%, +2% a level, up to 95% | 3–5, 15 s |
| Ginkgo sapling | 10 | 30 | Ginkgo leaf | 2.4 s | 40%, +1.5% a level, up to 90% | 3–5, 20 s |
| Magnolia bush | 25 | 55 | Magnolia flower | 3.0 s | 35%, +1.5% a level, up to 85% | 3–5, 30 s |

All three are real plants from the age of the dinosaurs. Magnolia was one of the first flowers.

## Tonics

Brewed at a Brewing pot through the make-X dialogue, like cooking (`data/recipes/herbology.json`). Each brew takes 2.4 s. What a tonic does is its `potion` block in `data/items.json`.

| Tonic | Level | Herb | Secondary | XP | Boost | Lasts |
|---|---|---|---|---|---|---|
| Strength tonic | 1 | Horsetail | Small tooth | 25 | Strength by 2 + 10% of your level | 5 min |
| Defence tonic | 10 | Ginkgo leaf | Bones | 45 | Defence by 2 + 10% | 5 min |
| Battle tonic | 25 | Magnolia flower | Fossil fragment | 80 | Strength and Defence by 3 + 10% each | 5 min |

Picking and brewing both give Herbology XP. The percentage is of your real level, rounded down, worked out when you drink. A Strength tonic gives +2 at level 1, which takes the max hit with the Bone club from 10 to 12. It gives +4 at level 20 and +12 at level 100.

The secondaries come from other skills:
- **Small teeth:** Digging at a bone pit, or small raptor drops.
- **Bones:** bone pits and every raptor.
- **Fossil fragments:** Digging at a fossil bed, level 15.

## Boost rules

1. **Drinking again doesn't stack.** You have at most one boost per skill.
   - A tonic whose boost is the same size or bigger replaces the old one, with the full 5 minutes again.
   - If every boost it would give is smaller than what you have, you're told "You already feel stronger than that" and keep the dose.
2. **Different skills run side by side:** a Strength tonic and a Defence tonic both work. A Battle tonic is one boost on each of its two skills, so rule 1 applies to each skill separately. It's drunk if at least one of its boosts is as big as what you have, and the smaller one is skipped.
3. **Boosts end on death, logout and world switch.** They're never saved, so there's no database migration. Death ending them was already in [death.md](death.md).
4. **A boosted level can pass 100** (for example 112).
   - It counts only in combat: accuracy, max hit and the defence roll.
   - It doesn't count for wielding gear, recipe or node levels, or combat level, so nothing is taken off you when it ends.
5. **Display:**
   - The skills panel shows a boosted skill as "boosted/real" in green ("6/4"), with the time left on hover.
   - A line of timers sits by the HP label ("Strength +2 4:59").
   - The chat box says when a boost wears off ("Your Strength boost has worn off.").

Drinking has no delay, and doesn't delay your next attack (eating does). It stops gathering and making but not a fight, like any item action.

## Later

- **Cures:** when poison exists.
- **Utility potions:** for Voodoo's casting supplies, open question C4.
- Boosts to other skills: the boost system works for any skill, but only combat reads boosted levels so far.
