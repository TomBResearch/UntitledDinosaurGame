-- M7 staff tools (docs/architecture/security.md, "Staff actions"; world-server.md, "Staff actions").
--
-- account_mutes: an account's mute in this game, one row while it lasts. ends_at null is permanent;
-- a row whose ends_at has passed is an ended mute (the world ignores it and replaces it on the next
-- mute). Unmuting deletes the row. Deleting an account deletes its mute (the API's deletion hook).
CREATE TABLE account_mutes (
    account_id uuid        PRIMARY KEY,
    ends_at    timestamptz,
    -- The staff member's account (null for a dev player, on a dev world).
    muted_by   uuid,
    muted_at   timestamptz NOT NULL
);

-- staff_actions: every staff action a world was asked for, allowed or refused, with the actor's role
-- as the account platform gave it then. A dev player (dev tickets, no account) has a null account.
-- Nothing updates or deletes rows: they're the moderation record, kept when an account is deleted.
CREATE TABLE staff_actions (
    id             bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at             timestamptz NOT NULL,
    world_id       integer     NOT NULL REFERENCES worlds (id),
    actor_account  uuid,
    actor_name     text        NOT NULL,
    -- Null when it couldn't be checked (the service API didn't answer).
    actor_role     text        CHECK (actor_role IN ('normal', 'premium', 'moderator', 'admin', 'owner')),
    action         text        NOT NULL CHECK (action IN ('open', 'mute', 'unmute', 'kick', 'teleport', 'view_items')),
    -- For mute: '1h', '24h', '7d' or 'permanent'.
    mute_length    text        CHECK (mute_length IN ('1h', '24h', '7d', 'permanent')),
    target_account uuid,
    -- Null when the target wasn't a player in the actor's region.
    target_name    text,
    target_role    text        CHECK (target_role IN ('normal', 'premium', 'moderator', 'admin', 'owner')),
    result         text        NOT NULL CHECK (result IN ('done', 'not_staff', 'rank', 'gone', 'unavailable', 'dead'))
);
CREATE INDEX staff_actions_actor ON staff_actions (actor_account, at);
CREATE INDEX staff_actions_target ON staff_actions (target_account, at);

-- The world reads and writes mutes, and may only add audit rows (ADR 0017).
GRANT SELECT, INSERT, UPDATE, DELETE ON account_mutes TO udg_world;
GRANT INSERT (at, world_id, actor_account, actor_name, actor_role, action, mute_length, target_account, target_name,
    target_role, result) ON staff_actions TO udg_world;
