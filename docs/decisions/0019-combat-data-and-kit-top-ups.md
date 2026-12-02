# 0019: Server-only combat rules, a client subset of creatures, and kit top-ups saved with the items

**Status:** Proposed (2026-12-02)

## Context

M3 adds combat. Three technical questions came with it:
- **Where the formulas live.** Combat numbers belong in `data/` (CLAUDE.md rule 3), but the formulas are private ([ADR 0008](0008-public-wiki-private-docs.md)), and until now every file the client needs was copied to it whole.
- **What the client knows about creatures.** It needs a creature's name, look and combat level to draw it, but not its HP, max hit, defence or leash.
- **Adding to the starting kit after characters exist.** The owner wants new kit items (the Bone club now, a Bone fishing spear next) given once to characters made before them, when they have room. That needs a per-character record of which additions it has had, saved so it can't disagree with the items.

## Decision

- **`data/combat.json` is server-only**, like `chat_filter.json`: it's loaded, validated and part of the content hash, but `dataval -emit-client` never copies it. It holds the formulas' constants (accuracy and max hit offsets, XP per damage and the Hitpoints share, HP per level, start level, melee range, bare hands, death timings). The formulas themselves are Go in `server/internal/combat`, which keeps no state and rolls no dice, so its numbers are unit-tested.
- **Creatures are `data/creatures/<id>.json`, server-side whole.** `dataval -emit-client` writes a generated `client/data/creatures.json` with only each creature's id, name, examine text, combat level and `model`. A test checks it holds no stats.
- **Item combat data stays in `data/items.json`** (`equip.weapon` and `equip.bonuses`): gear bonuses are things players will see on items, not formulas.
- **Kit top-ups are versioned and saved inside `characters.items`.** `items.json` `start.top_ups` is a list of `{version, inventory}` counting up from 1. The item `Holder` carries the version it has had, saved as `"kit": N` in the same jsonb value as the items, so no migration is needed and the items and the version are written together. `Catalog.TopUp` adds each missing version in order, all or nothing, stopping at one that doesn't fit; the world calls it when it loads a saved character, and tells the player with `kit_added`.

## Consequences

- The client can't show its own hit chances or max hits; anything like that has to come from the server later (for example an equipment stats panel the server fills in).
- A new client-facing creature field means changing the generated subset in `content.EmitClient`, not just the data.
- A top-up is given once even if the player banked or dropped the item; that's intended (it's a gift, not a guarantee). Removing a top-up later would need a new version rather than editing an old one, and `Load` refuses a saved kit version newer than the data has.
- The stance, unlike the kit version, is a column of its own (`characters.stance`, migration `0006`), since it isn't about items.
