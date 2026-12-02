-- M3 combat follow-up: whether a character fights back on its own when attacked while idle
-- (docs/design/combat.md; open question C6, answered 2026-12-02). Null until the character is
-- first saved after this migration: on, the default.
ALTER TABLE characters ADD COLUMN auto_retaliate boolean;

-- The world reads and writes it; nothing else changes for udg_world (ADR 0017).
GRANT SELECT (auto_retaliate), UPDATE (auto_retaliate) ON characters TO udg_world;
