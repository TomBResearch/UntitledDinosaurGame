# Items, inventory, equipment and bank

## Inventory

- **30 slots (a 5 × 6 grid).** Decided on 2026-11-23.
- **Currency:** **shells** (`shells`), stackable. They come from drops and from selling to NPC shops.
- Stackable items (coins, ammo, some resources) take one slot. Everything else takes one slot each.
- Right-click options come from the item's data: use, eat, equip, drop, examine, and "use on" another item or a station. A left click does the first option, but never drops: an item whose first option is Drop is examined instead. (M2 has equip, drop and examine.)
- Drag an item onto another inventory slot to move it there; it swaps with whatever is there.
- A new character starts wearing the pelt loincloth, with a Flint axe, an Antler pick and a Bone shovel in the inventory (`data/items.json` `start`), so they can chop, mine and dig straight away. Decided by the owner on 2026-12-02. A character saved before then with items keeps what it has.
- **Until ground items arrive** (the next M2 task), Drop is refused with "You can't drop things yet", so nothing can be thrown away by mistake.

## Equipment slots

Head, Neck, Back (pelts and cloaks), Body, Legs, Hands, Feet, Ring, Main hand, Off hand, Ammo.

A two-handed weapon takes both hands. Each slot's bonuses add up ([combat.md](combat.md)), and equipping an item can require skill levels.

- Equipping swaps: what was in the slot goes into the inventory, where the new item was. A two-handed weapon takes off both hands' items, and an off-hand item takes off a two-handed weapon. If they don't fit in the inventory, nothing changes.
- Removing an item puts it in the inventory; with no free slot, it stays on.
- Worn ammo stacks with more of the same ammo. Only ammo can be worn as a stack.
- Other players see what you wear (for now only the loincloth has a model).

## Bank

- Found at camps in safe areas (a "Stash Cave").
- **400 slots to start**, and everything stacks in the bank. Tabs and search come later.
- Deposit, withdraw (1, 5, 10, X or all), and deposit all of your inventory or equipment.
- A deposit or withdrawal saves the character straight away ([world-server.md](../architecture/world-server.md#saving-characters)).

## Drops and ground items

- When a creature dies, its drop table is rolled ([content-pipeline.md](../architecture/content-pipeline.md#content-data-data)). Every item lands on the ground where it died.
- **First build:** drops are visible only to the player who did the most damage, for 120 s, and then they disappear. Items you drop yourself are also visible only to you. This prevents loot stealing, and stops dropped items becoming a way to trade before trading exists. Decided on 2026-11-23; revisit when trading arrives.
- **Rare drops** (1/100 or rarer) get an announcement in your chat and an audit row.

## Trading and the marketplace

These aren't in the first build, but they're planned. To keep them easy to add later:
- Every item has a `tradeable` flag.
- Items only move between containers through the item module, which can be made transactional.
