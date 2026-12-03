-- M3 drop tables: an audit row for every rare drop, 1 in 100 kills or rarer (docs/design/items-and-bank.md,
-- "Drops and ground items"; docs/architecture/world-server.md, "Drop tables"). Who got it, what and how
-- many, from which creature, when (the world's clock) and where. The world adds rows from its saver's
-- goroutine, never from the tick; nothing updates or deletes them. Deleting an account deletes its
-- characters, and with them their rows.
CREATE TABLE rare_drops (
    id           bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    character_id uuid        NOT NULL REFERENCES characters (id) ON DELETE CASCADE,
    item         text        NOT NULL,
    qty          integer     NOT NULL CHECK (qty > 0),
    creature     text        NOT NULL,
    world_id     integer     NOT NULL REFERENCES worlds (id),
    region       text        NOT NULL,
    dropped_at   timestamptz NOT NULL
);
CREATE INDEX rare_drops_character ON rare_drops (character_id, dropped_at);
CREATE INDEX rare_drops_item ON rare_drops (item, dropped_at);

-- The world may only add rows: it can't read, change or delete them (ADR 0017).
GRANT INSERT (character_id, item, qty, creature, world_id, region, dropped_at) ON rare_drops TO udg_world;
