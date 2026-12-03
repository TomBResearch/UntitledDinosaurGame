# 0021: Saved items move to new ids when they're loaded, by a rename version saved with them

**Status:** Proposed (2026-12-03)

## Context

M4's Crafting task builds the owner's tool ladder ([skills.md](../design/skills.md#material-tiers-and-the-tool-ladder)). The starters become the Stone and wood tier: a Stone axe, a Stone pick, a Stone shovel and a Wooden fishing spear. Bone (10) and Flint (20) become real tiers. But the starters' ids were `flint_axe`, `antler_pick`, `bone_shovel` and `bone_fishing_spear`, and every character has them saved in `characters.items` and maybe `characters.bank` (jsonb, [ADR 0018](0018-item-module-and-saved-items.md)).

The new Bone and Flint tools should have the natural ids (`bone_shovel`, `flint_axe`), so the same id now means two different items depending on when it was saved. An old save's `bone_shovel` is a starter and must become a `stone_shovel`. One saved since is the new tier-10 tool and must stay one. Getting this wrong hands out a tool nobody earned, or takes one away.

The starting-kit top-ups ([ADR 0019](0019-combat-data-and-kit-top-ups.md)) are involved too. Top-up 2 gave `bone_fishing_spear`.

## Decision

**Renames are data, applied when a save is loaded, and every save records the rename version it was written at.**
- `data/items.json` has `renames`: a list of `{version, items: {old id: new id}}`, counting up from 1.
- Version 1 is the starters' move:
  - `flint_axe` to `stone_axe`
  - `antler_pick` to `stone_pick`
  - `bone_shovel` to `stone_shovel`
  - `bone_fishing_spear` to `wooden_fishing_spear`
- `dataval` checks four things:
  - the versions;
  - every new id is an item;
  - nothing becomes itself;
  - within a version, nothing is renamed twice (a target isn't also a source).
- The old ids may be gone from the data or reused, as `flint_axe`, `bone_shovel` and `bone_fishing_spear` are.
- The saved holder (`characters.items`) and the saved bank (`characters.bank`) each carry `"ids": N`, left out for 0 (everything saved before this change).
  - `item.Catalog.Load` and `LoadBank` refuse a version the data doesn't have.
  - They map every saved id through each rename after the saved version, in order, before the strict checks.
  - The loaded holder or bank is then at the latest version, and `Marshal` writes it.
- New holders and banks start at the latest version: `Catalog.Start()`, and `Catalog.NewBank()` for a character that never saved a bank. That way, a new tool put in them is never renamed.
- **Top-ups:** renaming happens in `Load`, before the world calls `TopUp`.
  - Top-up 2 now gives `wooden_fishing_spear`. This edits the top-up in place, which ADR 0019 otherwise warns against. Here it's safe, because the old and new contents are the same item under the rename.
  - A character that had top-up 2 has a `bone_fishing_spear` saved at version 0. It loads as a Wooden fishing spear, and no second one is given.
  - A character that hadn't had it gets the Wooden fishing spear once. Nobody gets a duplicate or loses a tool.

## Consequences

- No migration and no downtime ordering.
  - A world that's still running the old build can keep saving old ids (without `"ids"`) until it stops. Those saves are renamed when they're next loaded.
  - The same goes for a save made after a database-wide rewrite would have run, which is what made a SQL migration unsafe.
- A bank that isn't used isn't rewritten (it's saved only when it changes). It stays at version 0 and is renamed again on every load, which is cheap and gives the same result.
- **Collisions are refused, not merged.**
  - A rename onto an id a save already holds would make two stacks of a stackable item, or two bank stacks. That fails the strict load, and the world refuses the join (`kick(unavailable)`), as for any unloadable save. Items are never lost or merged silently.
  - Version 1 can't collide: every target is a new id.
  - A future rename onto an existing id needs a plan for that (for example a migration that merges stacks).
- Removing an item from the data can now use a rename to its replacement instead of a migration.
- Nothing else stores item ids long-term:
  - Ground items aren't saved.
  - `rare_drops` rows are history: they keep the id the item had when it dropped, and none of these tools were ever rare drops.
- **Tests:**
  - `internal/item` (`rename_test.go`): refused rename data; chained versions; a reused id; the version saved and reloaded; banks; a refused future version; a refused collision.
  - `internal/world` (`TestAnOlderCharactersStartersMoveToTheirNewIds`): a real join with old starters worn, carried and banked, and with top-up 2 already had. It checks the renamed items, no second spear, the saved version, and a new Bone shovel staying one.
  - `internal/persist/pgpersist` (slow lane): the same saves through Postgres jsonb and back, twice.

## Rejected

- **A SQL migration (`0009`) rewriting the ids in `characters.items` and `characters.bank`.**
  - Migrations run when the API starts, while the worlds may still be running the old build. A player online through the deploy would be saved again with the old ids after the rewrite. With the new data, those ids are the new tiers: their Flint axe starter would become a tier-20 Flint axe.
  - Making it safe needs the worlds stopped before the API migrates, which ties the deploy order to a data change.
- **Load-time mapping with no saved version.**
  - It can't tell an old starter `bone_shovel` from a new tier-10 one. So the new tools would need ids other than their names (`bone_shovel_t10`), forever.
- **Never reusing ids** (leaving the starters as `flint_axe` and so on, named "Stone axe").
  - Item ids are what the wiki, logs, staff tools and future trade history show. An id that says the wrong material would mislead everyone who reads one.
