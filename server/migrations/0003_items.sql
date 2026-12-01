-- M2 items: a character's inventory and equipment (docs/architecture/world-server.md, "Saving
-- characters"; docs/design/items-and-bank.md). One jsonb value, written by the world's item module
-- (server/internal/item, save.go) and read back by it:
--   {"inventory": [{"slot": 0, "item": "shells", "qty": 250}],
--    "equipment": [{"slot": "legs", "item": "pelt_loincloth", "qty": 1}]}
-- Null until the character is first saved with items: the world then gives it the starting kit
-- (data/items.json start). That covers characters made before this migration too.
ALTER TABLE characters ADD COLUMN items jsonb;

-- The world reads and writes the items; nothing else changes for udg_world (ADR 0017).
GRANT SELECT (items), UPDATE (items) ON characters TO udg_world;
