-- M2 XP and levels: the world servers save XP. character_skills (migration 0001) already holds XP
-- per skill, and the API reads it for the total level in the character list; now udg_world reads it
-- when a character joins and writes it when the character is saved (docs/architecture/world-server.md,
-- "Saving characters", and ADR 0017). Levels are never stored: they're worked out from XP.

-- A world reads a character's XP, adds rows for skills it hasn't saved before, and changes XP. It
-- can't delete rows or move them to another character or skill.
GRANT SELECT (character_id, skill, xp) ON character_skills TO udg_world;
GRANT INSERT (character_id, skill, xp) ON character_skills TO udg_world;
GRANT UPDATE (xp) ON character_skills TO udg_world;
