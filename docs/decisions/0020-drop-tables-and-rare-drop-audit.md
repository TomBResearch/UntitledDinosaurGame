# 0020: Drop tables as weights out of a stated total, and rare drops audited by the world, insert-only

**Status:** Proposed (2026-12-02)

## Context

M3 needs creature drop tables with a 1/100 rare drop ([milestones.md](../roadmap/milestones.md#m3-combat)). Rare drops (1 in 100 or rarer) get an announcement in the killer's chat and an audit row ([items-and-bank.md](../design/items-and-bank.md#drops-and-ground-items)). That needs three choices:
- how a table states its chances, so a typo can't quietly change a rare rate;
- who writes the audit row, and with what database rights;
- what "rare" is: a flag in the data, or worked out from the chances.

## Decision

**A table is `data/drops/<id>.json`**: `always` (every kill), then `rolls` picks from `table`, each entry an item with a quantity (a number or `[min, max]`, picked evenly) or `nothing`, with a `weight`. The table states `out_of`, and **the weights must add up to it exactly**: an entry comes on `weight` in `out_of` rolls. `dataval` refuses anything else, an unknown item, an impossible quantity, a creature naming a missing table, and a table no creature uses. A creature names its table (`"drops": "small_raptor"`), so creatures can share one.

**Rare is worked out, not flagged:** an entry is rare when, on average, it comes once in 100 kills or fewer (`rolls × weight × 100 <= out_of`, `drops.RareOneIn`). Changing a weight can make an item rare or stop it being rare, and the tests and wiki follow.

**Rolling is the region's:** `drops.Table.Roll` takes the region's seeded generator, so kills are repeatable in tests and the rates are tested statistically (100,000 seeded kills). Every drop is made by `item.Spawn` with reason `loot`, through `Region.loot`, so the item invariant still covers it.

**The world writes the audit row, insert-only.** `rare_drops` (migration `0008_rare_drops.sql`): character, item, quantity, creature, world, region and time. `udg_world` gets `INSERT` on those columns and nothing else on the table: it can't read, change or delete a row, or set the id ([ADR 0017](0017-world-saves-to-postgres-directly.md)). The region hands each row to `persist.Saver` (`RecordRareDrop`, which never blocks), which stamps the world's clock and writes queued rows from its own goroutine after the character saves, in order, retrying after a failure like a save. A row for a character deleted since is skipped; deleting an account deletes its rows (`ON DELETE CASCADE`). Dev players are never saved, so they leave no rows.

## Consequences

- A table's chances read straight off the file (`"weight": 1` of `"out_of": 100` is 1 in 100), and the check catches weights that don't add up.
- A very rare entry needs a large `out_of` for the whole table (1 in 5,000 means weights out of 5,000 or more). Separate "rare tables" rolled alongside can come later if tables get unwieldy.
- The world can flood `rare_drops` if compromised, but can't hide or rewrite what's there. The audit is only as good as the world's word, which is true of everything the world is the authority for.
- Rows wait in memory while the database is down (at most `persist.MaxRareQueue`, 10,000; past that they're logged and dropped). A crash loses rows not yet written, like the positions in an unwritten save.
- The wiki shows rarity in words (Always, Common, Uncommon, Rare), generated from the tables; the exact chances stay in `data/`, which is private.
- Rare items changing owner (trading) will need their own audit when trading arrives.

## Rejected

- **Weights with no stated total** (the chance is weight over their sum): adding an entry would quietly make every other entry rarer, the rare tooth included.
- **A `rare: true` flag per entry:** it could disagree with the weights.
- **An independent roll per entry** (each its own 1 in N): kills could drop several table items at once, and the chances wouldn't add up to anything that can be checked.
- **Writing the row from the tick**, or through the API: the tick must never wait on the database, and an API hop adds a surface without taking any power from the world.
- **Logs only, no table:** an audit needs to be queried (who has had how many teeth), and logs rotate.
