-- M3 combat: a character's combat stance (docs/design/combat.md; docs/architecture/world-server.md,
-- "Saving characters"): 'attack' (XP to the weapon's skill) or 'defend' (XP to Defence). Null until
-- the character is first saved after this migration: attack.
ALTER TABLE characters ADD COLUMN stance text CHECK (stance IN ('attack', 'defend'));

-- The world reads and writes the stance; nothing else changes for udg_world (ADR 0017).
GRANT SELECT (stance), UPDATE (stance) ON characters TO udg_world;
