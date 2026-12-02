# 0018: One item module that works on copies, and items saved as one jsonb value

**Status:** Proposed (2026-12-01)

## Context

M2 adds items: a 30-slot inventory and 11 equipment slots per player, with the bank and ground items to follow, and trading and a marketplace planned ([items-and-bank.md](../design/items-and-bank.md)). Items are what players care about most, so they must never be duplicated or lost ([world-server.md](../architecture/world-server.md#item-safety)), and they must be saved with the character.

Two choices:
- **How item operations are written** so that a refused or invalid one can't leave things half done, and so that a trade between two players can later be all or nothing.
- **How items are stored:** a row per stack in a table of its own, or one value on the character's row.

## Decision

**`server/internal/item` is the only code that changes a container.** A `Holder` is a plain value (two fixed arrays of `{item definition, quantity}`), and every operation (move, equip, unequip, add, remove) copies the containers, makes the whole change on the copy, and commits it only if every step succeeded. The commit compares the copy with the original to mark the slots that changed (sent to the client) and bump a version (so the region knows to save). Items are only created by `Add` and destroyed by `Remove`, each with a `Reason` and an optional `Ledger` hook (where audit rows will go). The invariant test and its fuzz target check, after every one of thousands of random operations, that counts only change through those two, and that a failed operation changes nothing.

**Items are saved as one `jsonb` value, `characters.items`** (migration `0004_items.sql`), written with the rest of the character's save in the same `UPDATE`:

```json
{"inventory": [{"slot": 0, "item": "shells", "qty": 250}],
 "equipment": [{"slot": "legs", "item": "pelt_loincloth", "qty": 1}]}
```

Null means never saved: the world gives the starting kit from `data/items.json`. The world loads it strictly and refuses the join (`kick(unavailable)`) if it can't load every item exactly as saved, for example an item id that's no longer in the data, rather than drop anything.

## Consequences

- Position, HP and items are saved together, in one statement, so they can't disagree after a crash. The saver's queue keeps the newest save per character, so a save never loses the items an older queued save carried.
- No new table, and the world role needs only `SELECT` and `UPDATE` on one more column.
- The format belongs to the item module (`save.go`), so the database never needs to change when the inventory does. Searching all characters for an item (staff tools, M7) is a `jsonb` query rather than a plain one; that's fine for staff tools.
- **Trading** needs two characters' items changed in one transaction. The saver already writes each batch in one transaction, but two players' saves can land in different batches, so trading will need a save that carries both (or its own write path). Working on copies makes the in-memory side easy: do both holders' operations on copies, then commit both.
- **Removing an item from the data** now needs a plan for the saved copies, since a character holding one can't log in until it's handled. That's deliberate.
- The bank (400 slots) can go in the same value or a column of its own; either fits. *(The bank task, 2026-12-02: it has its own column, `characters.bank`, migration `0005_bank.sql`, so the periodic saves don't rewrite up to 400 slots that didn't change. It's written in the same `UPDATE` as the items, so a deposit can't be saved half done. A `Bank` is a separate value from the `Holder`, behind a pointer, and deposits and withdrawals work on copies of both and commit both, as this decision describes for trading.)*
