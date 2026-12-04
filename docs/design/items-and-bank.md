# Items, inventory, equipment and bank

## Inventory

- **30 slots (a 5 × 6 grid).** Decided on 2026-11-23.
- **Currency:** **shells** (`shells`), stackable. They come from drops and from selling to NPC shops.
- Stackable items (coins, ammo, some resources) take one slot. Everything else takes one slot each.
- Right-click options come from the item's data: use, eat, equip, drop, examine, and "use on" another item or a station. A left click does the first option, but never drops: an item whose first option is Drop is examined instead. (M2 has equip, drop and examine.)
- Drag an item onto another inventory slot to move it there; it swaps with whatever is there.
- A new character starts wearing the pelt loincloth, with a Stone axe, a Stone pick, a Stone shovel, a Bone club, a Wooden fishing spear, a Fern slingshot and 50 stone shot in the inventory (`data/items.json` `start`, the club, the spear and the slingshot with its shot as top-ups 1, 2 and 3), so they can chop, mine, dig, fight and fish straight away. Decided by the owner on 2026-12-02.
  - **Changed in M4's Crafting task (owner, 2026-12-03):** the starters were a Flint axe, an Antler pick, a Bone shovel and a Bone fishing spear. They became Stone and wood, the bottom of the [tool ladder](skills.md#material-tiers-and-the-tool-ladder), because Bone and Flint are now tool tiers of their own (10 and 20). Existing characters' starters were renamed in place, so nobody lost or gained a tool. Saved items move from the old ids (`flint_axe`, `antler_pick`, `bone_shovel`, `bone_fishing_spear`) when they're loaded ([ADR 0021](../decisions/0021-item-renames-on-load.md)).
- **Starting-kit top-ups** (owner, 2026-12-02): items added to the kit after characters were already made are a numbered top-up (`start.top_ups`, versions 1, 2, …; the Bone club is version 1, the Wooden fishing spear 2, and the Fern slingshot with 50 stone shot 3, from M5). A new character gets every top-up. A character made earlier gets each one it hasn't had, once, in order, when it next joins with room for all of that top-up; one that doesn't fit waits for a later join. The player is told in the chat box. Which top-up a character has had is saved with its items.
- **Use and Eat:** raw food has **Use**: pick it, then click a camp fire to cook it ([skills.md](skills.md#angling-and-cooking-in-m3)). Weapon-Crafting's materials (logs, bones, stone, flint, granite, basalt, obsidian and the Razor-sharp tooth) have **Use** too, for the knapping stone ([skills.md](skills.md#weapon-crafting-in-m4)), and so do the Protoceratops hide and the Small tooth, for the workbench ([skills.md](skills.md#crafting-in-m4)). Shells don't: a left click on the money stays harmless. Using an item on anything else does nothing yet ("Nothing interesting happens."). Cooked food has **Eat** as its first option, so a left click eats it ([combat.md](combat.md#healing)).
- **Drop** puts the whole stack on the ground where you stand ([below](#drops-and-ground-items)).

## Equipment slots

Head, Neck, Back (pelts and cloaks), Body, Legs, Hands, Feet, Ring, Main hand, Off hand, Ammo.

A two-handed weapon takes both hands. Each slot's bonuses add up ([combat.md](combat.md)), and equipping an item can require skill levels.

- Equipping swaps: what was in the slot goes into the inventory, where the new item was. A two-handed weapon takes off both hands' items, and an off-hand item takes off a two-handed weapon. If they don't fit in the inventory, nothing changes.
- Removing an item puts it in the inventory; with no free slot, it stays on.
- Worn ammo stacks with more of the same ammo. Only ammo can be worn as a stack, and only ammo goes in the ammo slot.
- **Ammo** (M5, [combat.md](combat.md#ranged-owner-2026-12-03)): shot is used up one per ranged attack. Some of it lands under the target as a ground item for the shooter, and picking up the kind you're wearing puts it straight back in the ammo slot (anything else goes in the inventory).
- Other players see what you wear (for now only the loincloth has a model).
- **Armour and jewellery** (M4 Crafting, [skills.md](skills.md#crafting-in-m4)): hide armour, the basic tier-10 armour, for the head, body, legs, hands and feet (Defence 10 to wear), and shell jewellery for the neck and ring slots, with very small bonuses. Better tiers of both come later.

## Bank

- Found at camps in safe areas (a "Stash Cave"). The test region has one near the spawn.
- **Using one:** click it and you walk up to it; it opens when you're within reach (`data/progression.json` `interact.reach_m`, 2 m). Walking anywhere closes it.
- **400 slots to start**, and everything stacks in the bank. Tabs and search come later.
- The bank has **no gaps**: a new item goes after the last one, and taking the last of an item moves the ones after it down a slot. (Rearranging, tabs and placeholders come later.)
- Deposit, withdraw (1, 5, 10, X or all), and deposit all of your inventory or equipment. One amount setting (the buttons under the bank) applies to both: a left click on a bank item withdraws that many, a left click on an inventory item deposits that many, and right click offers every amount.
- **As many as fit:** a withdrawal takes as many as the inventory has room for, and a deposit puts in as many as the bank has room for. If only some fit, they move and you're told there wasn't room for the rest; if none fit, nothing happens and you're told. Depositing an item that doesn't stack takes it from every inventory slot holding it, starting with the one clicked. *(Proposed in the bank task, 2026-12-02; to confirm with the owner.)*
- A deposit or withdrawal saves the character straight away ([world-server.md](../architecture/world-server.md#saving-characters)).

## Drops and ground items

- When a creature dies, its drop table is rolled ([content-pipeline.md](../architecture/content-pipeline.md#content-data-data)). Every item lands on the ground where it died.
- **First build:** drops are visible only to the player who did the most damage, for 120 s, and then they disappear. Items you drop yourself are also visible only to you. This prevents loot stealing, and stops dropped items becoming a way to trade before trading exists. Decided on 2026-11-23; revisit when trading arrives.
- **Dropping** puts the whole stack in the inventory slot on the ground where you stand, as one ground item. The time (120 s) is `data/progression.json` `ground_items.visible_s`.
- **Picking up:** click the item (or Take on its menu) and you walk to it; you pick it up when you're within reach, all of it, if your inventory has room. If it disappeared on the way, or you couldn't reach it, you're told.
- **Ground items aren't saved:** a world restart (or a crash) loses whatever was on the ground. Logging out and back in within the 120 s doesn't: they're still yours, and you see them again.
- **Rare drops** (1/100 or rarer) get an announcement in your chat ("Rare drop: Razor-sharp tooth!") and an audit row ([world-server.md](../architecture/world-server.md#drop-tables)). The wiki shows how often things drop in words (Always, Common, Uncommon, Rare), not exact chances (owner, 2026-12-02).
- **The small raptor** (first guesses): bones always, then one roll out of 100: Shells 3–12 (40), Small tooth 1–2 (25), Flint (14), nothing (20), and the **Razor-sharp tooth** (1, the milestone's rare tooth). Accepted by the owner on 2026-12-02. The tooth is a trophy for now and a planned crafting input for M4's Weapon-Crafting (for example a tooth dagger); it has no data hooks yet.
- **The Protoceratops** (owner, 2026-12-03): bones and a **Protoceratops hide** always, then one roll out of 100: Shells 2–8 (35), Small tooth (15), Flint (10), nothing (40). No rare drop. The hide is for Crafting's hide armour (M4) ([combat.md](combat.md#the-protoceratops-owner-2026-12-03)).
- **The Raptor matriarch** (owner, 2026-12-03): 3 bones and 25–50 shells always, then one roll out of 100: Shells 40–80 (40), Small tooth 2–4 (30), Flint ×3 (15), Razor-sharp tooth (10), nothing (4), and the **Raptor's eye** (1, rare: announced and audited). The eye is a crafting material for the Raptor's Eye Staff (Voodoo, M5). It's tradeable like everything else ([combat.md](combat.md#the-raptor-matriarch-owner-2026-12-03)).

## Trading and the marketplace

These aren't in the first build, but they're planned. To keep them easy to add later:
- Every item has a `tradeable` flag.
- Items only move between containers through the item module, which can be made transactional.
