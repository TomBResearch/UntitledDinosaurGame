-- M2 bank: a character's bank (docs/design/items-and-bank.md, "Bank"; docs/architecture/world-server.md,
-- "Saving characters"). One jsonb value, written by the world's item module (server/internal/item,
-- bank.go) and read back by it, slots in order:
--   {"slots": [{"item": "shells", "qty": 250}, {"item": "logs", "qty": 40}]}
-- Null until the character first saves a bank: an empty bank. The world writes it in the same UPDATE
-- as the inventory, so a deposit or withdrawal is never saved half done.
ALTER TABLE characters ADD COLUMN bank jsonb;

-- The world reads and writes the bank; nothing else changes for udg_world (ADR 0017).
GRANT SELECT (bank), UPDATE (bank) ON characters TO udg_world;
