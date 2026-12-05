-- M6 quests (docs/design/quests.md; docs/architecture/world-server.md, "Quests"): each character's
-- progress in every quest it has started, and its quest points. The world servers read them when a
-- character joins and write them when it's saved, like XP.
--
-- stage is 1..50 while the quest is in progress (a quest has at most 50 stages) and 255 once it's
-- complete, which is exactly when completed_at is set (the world's clock, the first save that saw it
-- complete). progress counts towards the current stage (kills so far). flags are small numbers the
-- quest's dialogue keeps (a JSON object of names to integers). A quest that's no longer in data/ keeps
-- its row: the world never deletes one.
CREATE TABLE character_quests (
    character_id uuid        NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    quest_id     text        NOT NULL,
    stage        smallint    NOT NULL CHECK (stage BETWEEN 1 AND 50 OR stage = 255),
    progress     integer     NOT NULL DEFAULT 0 CHECK (progress >= 0),
    flags        jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(flags) = 'object'),
    completed_at timestamptz,
    PRIMARY KEY (character_id, quest_id),
    CONSTRAINT character_quests_completed CHECK ((stage = 255) = (completed_at IS NOT NULL))
);

-- Quest points: the sum of the rewards of the quests completed, kept with the character.
ALTER TABLE characters ADD COLUMN quest_points integer NOT NULL DEFAULT 0 CHECK (quest_points >= 0);

-- The world reads a character's quests, adds rows and changes them. It can't delete rows or move
-- them to another character or quest (ADR 0017).
GRANT SELECT (character_id, quest_id, stage, progress, flags, completed_at) ON character_quests TO udg_world;
GRANT INSERT (character_id, quest_id, stage, progress, flags, completed_at) ON character_quests TO udg_world;
GRANT UPDATE (stage, progress, flags, completed_at) ON character_quests TO udg_world;
GRANT SELECT (quest_points), UPDATE (quest_points) ON characters TO udg_world;
