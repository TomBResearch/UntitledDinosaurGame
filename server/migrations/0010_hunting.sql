-- M6 Hunting tasks (docs/design/skills.md, "Hunting"; docs/architecture/world-server.md, "Hunting"):
-- a character's current task (the creature's id in data/creatures/ and the kills left, both null for
-- no task), their Hunt points and their streak (tasks finished in a row without a skip). Points and
-- streak are null until the character is first saved after this migration: 0.
ALTER TABLE characters
    ADD COLUMN hunt_creature   text,
    ADD COLUMN hunt_kills_left integer CHECK (hunt_kills_left > 0),
    ADD COLUMN hunt_points     integer CHECK (hunt_points >= 0),
    ADD COLUMN hunt_streak     integer CHECK (hunt_streak >= 0),
    ADD CONSTRAINT characters_hunt_task CHECK ((hunt_creature IS NULL) = (hunt_kills_left IS NULL));

-- The world reads and writes them; nothing else changes for udg_world (ADR 0017).
GRANT SELECT (hunt_creature, hunt_kills_left, hunt_points, hunt_streak),
    UPDATE (hunt_creature, hunt_kills_left, hunt_points, hunt_streak) ON characters TO udg_world;
