# Security

## Authority

The server decides everything that matters. The client sends **intents**, and the server checks each one against its own state:

| Intent | Server checks |
|---|---|
| `move_to` | The point is inside region bounds and within 150 m. The server finds the path itself. |
| `interact` | The target exists and is visible to you. You walk into reach first, and the action only happens once you're in reach. |
| `attack` **(M3)** | Rate limit (shared with `move_to`), the target is a creature within 150 m (a player, yourself, a node or nothing is invalid). The server walks you into range, rolls every hit, and gives XP only through `grantXP`; the dead can't attack. Line of sight comes with ranged and Voodoo ([world-server.md](world-server.md#combat)). |
| `set_stance` **(M3)** | Rate limit (shared with the item intents), and the enum is range-checked by the decoder. It only chooses which skill your combat XP goes to. |
| `set_auto_retaliate` **(M3)** | Rate limit (shared with the item intents). It only lets the server start a fight you could have started yourself, against whatever attacked you. |
| `use_ability` | The key is 1–4 (otherwise invalid). The server works out what's on it from your gear, checks its cooldown, range and target, and refuses anything else without using it up. Dash distance is the server's own number, clamped by a navmesh raycast; the client's point only gives the direction. |
| `item_action` and `item_move` | Rate limit (10 a second, shared), the slot exists and really holds the item the client named, the item's data offers that option, and you meet the requirements and have room. Only the item module changes a container ([world-server.md](world-server.md#items)). |
| `gather` | Rate limit (shared with `move_to`), the entity is a resource node within 150 m (otherwise invalid). The server walks you there; every attempt checks reach, the node, your level, your tools and your room itself, and items and XP only come through the item module and `grantXP` ([world-server.md](world-server.md#gathering)). |
| `station_use`, `make` **(M3)** | Rate limit (shared with the item intents). The station exists and is within 150 m, and an item used on it really is in the slot named and has the `use` option (otherwise invalid); you walk to it. `make` needs a known recipe and a count of at least 1 (otherwise invalid), and is refused unless you're in reach of the station whose menu you were sent, have the level and hold every input. Each action checks the inputs again, and items and XP only come through the item module and `grantXP` ([world-server.md](world-server.md#making-things-cooking)). Eating (`item_action`) needs food in the slot named, and the eat delay over. Drinking needs a potion in the slot named; its boosts are worked out on the server from the real level, and only combat reads them. |
| `bank_open`, `bank_withdraw`, `bank_deposit`, `bank_deposit_all` **(M2)** | Rate limit (shared with the item intents). The bank exists in the region; you walk to it, and it opens only once you're within reach. The others need it open (walking anywhere closes it, and reach is checked again), the slot really holds the item the client named, and the amount is at least 1 (more than you hold means all of it). Only the item module moves items ([world-server.md](world-server.md#the-bank)). |
| `ground_take` **(M2)** | Rate limit (shared). The item exists and is yours (anyone else's, or something that isn't an item, is invalid); you walk to it, and take it once you're within reach, if your inventory has room. |
| `item_use_on` **(M6)** | Rate limit (shared with the item intents). The slot really holds the item the client named, and the target is 0 (the ground where you stand) or an NPC, creature or resource node within click range (otherwise invalid); you walk to it. Only a quest's use stage for that item and target does anything, through the item module. No intent sets a quest stage: talk and bring stages move on through the server's dialogue, kill stages on kills whose drops are yours, and have and reach stages on what the server sees ([world-server.md](world-server.md#quests)). |
| `staff_open`, `staff_mute`, `staff_kick`, `staff_teleport`, `staff_view_items` **(M7)** | Rate limit (30 a minute, burst 5, over it is invalid and not audited). Then the world's staff desk re-checks the actor's fresh role and the target's with strict rank, and audits the attempt, before anything happens ([Staff actions](#staff-actions)). |
| `report_player` **(M7)** | Rate limit (6 a minute, burst 3, over it is invalid), the reason is one of the platform's, the details are cleaned like chat and at most 200 characters (over it is invalid). The target must be a real character: the player with that entity id and name, or a player here by that name, or the speaker of a chat line you were sent. Yourself is refused. Then the world's report desk keeps the limit of 10 sent an hour and sends it ([Reports](#reports)). |
| `chat_say` | Rate limit (over it is invalid), cleaned of control and invisible characters, at most 120 characters (over it is invalid), not muted, then the word filter. See [world-server.md](world-server.md#local-chat). |

**Rule:** if an intent is invalid, drop it, count it in a metric, and never crash or answer with details. If invalid intents keep coming (more than 50 a minute), disconnect the player and log it.

## Secrets

| Secret | Where |
|---|---|
| `WORLD_TICKET_KEY` | API and worlds (`/opt/udg/.env`) |
| `DINOSAUR_SERVICE_KEY` | API and worlds (the worlds look up staff roles and send reports with it, M7), plus the platform's `SERVICE_KEYS` |
| `POSTGRES_PASSWORD` | `/opt/udg/.env` (the API's database user, `udg`) |
| `WORLD_DB_PASSWORD` | `/opt/udg/.env`: the worlds' restricted database role, `udg_world` ([ADR 0017](../decisions/0017-world-saves-to-postgres-directly.md)) |

These live in environment variables only (`tools/set-secrets.sh` makes them on the server; [deploy.md](../operations/deploy.md#m1-secrets)). `.env` files are ignored by git, and gitleaks runs in CI. Logs never contain tokens, tickets, emails or service keys.

## Internal routes

The deletion hook (`DELETE /internal/players/:id`) is the only route the account platform calls on us. It's on its own listener (port 3001), which only the Docker networks reach, and it needs the service key. Caddy never proxies to it, and answers `404` for `/internal/*` ([backend.md](backend.md#deletion-hook)).

## Rate limits

- **API:** per IP and per account ([backend.md](backend.md)).
- **World:** per message type, plus a limit on bytes per second per connection (4 KB/s, burst 16 KB). The numbers and where each is checked are in [networking.md](networking.md#rate-limits).
- **Join tickets:** single use, 30 s ([backend.md](backend.md#join-tickets)).
- **Connections per IP:** at most 10 to a world.

## Staff actions

Moderators, admins and the owner can mute (1 hour, 24 hours, 7 days or permanently) and unmute a player, kick them, teleport to them, and view their items (inventory, equipment and bank, read-only). Hiding a button in the UI is never the protection: the client only shows "Staff menu" to staff to keep the menu tidy, and the server checks every action.

- **Fresh role, every action:** the world's staff desk (`internal/staff`) looks up the actor's role through the platform's service API (`GET /service/accounts/:id`, with `DINOSAUR_SERVICE_KEY`), cached for at most 30 s (`platform.Accounts`). The role on the join ticket is never used. A demotion, ban or promotion counts within 30 s. A missing, banned or unreadable account counts as a normal player. If the platform can't be reached, the action is refused (`unavailable`), never allowed.
- **Strict rank:** normal 0, premium 1, moderator 2, admin 3, owner 4. The actor needs moderator or above, and the target's fresh role must rank strictly lower: nobody acts on an equal or higher rank, so moderators can't touch each other and the owner can't be acted on.
- **Audited, or it doesn't happen:** every attempt that gets past the rate limit, allowed or refused, is a row in `staff_actions` (migration 0011): when, world, actor and target (account, name and role), action, mute length and result (`done`, `not_staff`, `rank`, `gone`, `unavailable` or `dead`). The row and the mute change are written in one transaction; if that fails the action is refused as `unavailable` and nothing changes. The worlds' role may only insert into `staff_actions`, never read, change or delete it. Audit rows outlive an account's deletion (the deletion hook removes only the mute).
- **Mutes** are kept on the account (`account_mutes`), so they follow it to every world and every character, and hold across logins until they end.
- **Dev worlds:** dev tickets may claim a role (`dev:Name#moderator`) only when `cmd/world` runs with `-dev-tickets -dev-commands` and without `WORLD_TICKET_KEY`, so never in production ([world-server.md](world-server.md#staff-actions)). Without dev roles a dev ticket's role is ignored.

## Reports

Any player can report another, from the right-click "Report Player123" or by clicking their name in the chat box. The window offers the platform's reasons (cheating, harassment, offensive name, inappropriate chat, other) and optional details. The client only sends `report_player`; staff read reports in the platform's admin tools, not in the game.

- **The world sends it, not the client:** the world's report desk (`internal/report`) POSTs `/service/reports` to the platform with `DINOSAUR_SERVICE_KEY`: `gameId` `dinosaur`, `instanceId` the world, `reporterId` and `targetId` (accounts), `reason`, `details`, and `context`, the chat lines below. The request shape is the platform's (`TomBResearch/UntitledAccountSystem`, `src/routes/service.ts`), which allows nothing else.
- **Chat context:** each player's last 50 chat lines (`reports.chat_lines`) are kept on the server, in memory only, while they're in the region: exactly the lines they were sent (their own and those within the chat radius, after the word filter), with who said them and when. They go with a report and nowhere else. Neither the lines nor the details are ever logged or saved in our database; the log says only who reported whom, the reason and how many lines went.
- **Limits:** 10 reports sent an hour per account (`reports.per_hour`), the platform's own limit for players, which it doesn't apply to service reports, so the world keeps it. It's world-wide, so leaving and joining again doesn't reset it, and a report the platform didn't take doesn't count. The `report_player` rate limit keeps a flood off the platform.
- **What the reporter is told:** sent, yourself, nobody by that name, too many reports, or it couldn't be sent (the platform down or answering an error, no service key, or a target with no account). A target whose account has gone is "nobody by that name".
- **Dev players** have no account, so a report about one can't be sent. On a dev world (dev roles' conditions: `-dev-tickets -dev-commands` and no `WORLD_TICKET_KEY`) the desk gives dev players made-up account ids from their names, so a stand-in platform can take their reports. A dev player's own reports carry no `reporterId`, and their limit is kept by name.

## Required tests

Every security-relevant change comes with negative tests:
- An invalid ticket, an expired ticket, a reused nonce, or a ticket for the wrong world is refused.
- A premium world refuses a non-premium account, and accepts a premium account and staff.
- A banned account can't get a join ticket.
- An account can't have two characters online at the same time (`internal/world/persist_test.go`, `internal/persist/persisttest`, and against Postgres in the slow lane).
- The worlds' database role can't read or change anything a world doesn't need (`TestTheWorldRoleIsRestricted`, slow lane).
- An action on an out-of-range target, a missing item, or a slot the player doesn't own changes nothing (items: `TestInvalidItemIntentsChangeNothing` in `server/internal/region/items_test.go`; the bank: `TestBadBankIntentsChangeNothing` in `bank_test.go`; someone else's ground item: `TestDroppedItemsAreSeenOnlyByTheirOwner` in `ground_test.go`).
- Combat: an `attack` naming nothing, yourself, another player, a resource node or a creature out of click range is invalid and changes nothing; a dead player's intents do nothing (`TestBadAttackIntentsAreInvalid`, `TestDeathIsSafeAndRespawnsAtTheNearestRespawnPoint` in `server/internal/region/combat_test.go`).
- Gathering: a `gather` naming nothing, a player or yourself, or a node out of click range is invalid and changes nothing; gathering without the level, a tool, a usable tool or room is refused (`TestBadGatherIntentsAreInvalid`, `TestGatheringIsRefusedWithReasons` in `server/internal/region/gather_test.go`).
- Cooking and eating: a `station_use` or `make` naming no such fire, kind or recipe, a count of 0, an item not in the slot or without `use`, or eating something that isn't food (or a worn item) is invalid; making away from the fire, without the level or without the inputs is refused (`TestBadMakeIntentsAreInvalid`, `TestClickingAFireWalksThereAndShowsWhatYouCanCook`, `TestEverythingElseStopsCooking` in `server/internal/region/cook_test.go`).
- Drinking: drinking food or a herb is invalid, and a smaller tonic is refused with nothing changed (`TestDrinkingSomethingUndrinkableIsInvalid`, `TestASmallerBoostIsRefusedAndTheDoseKept` in `server/internal/region/boost_test.go`).
- Quests: `item_use_on` with the wrong item, an empty slot, or a target that's too far, unknown or not an NPC, creature or node is invalid and changes nothing; the dialogue hooks refuse an unknown player or quest, a quest not started, and moving a stage back; dev players' quests are never saved (`TestForgedQuestMessagesAreRefused`, `TestTheHooksRefuseWhatTheyShould`, `TestDevPlayersQuestsAreNeitherLoadedNorSaved` in `server/internal/region/quests_test.go`).
- The item invariant test: random action sequences on a holder, its bank and the ground never create or destroy items except through sources and sinks (`TestItemInvariant` and `FuzzItemInvariant` in `server/internal/item`).
- Each staff action: every lower rank and an equal rank are refused, and every attempt is audited (`TestEveryStaffActionRefusesLowerAndEqualRanks`, all six actions × every actor and target role, in `server/internal/region/staff_test.go`); the role is the fresh one (`TestStaffActionsUseTheFreshRole`: demoted, banned, promoted, platform down); nothing happens unaudited (`TestNothingHappensUnaudited`, `internal/staff`); a normal player's kick sent over the wire is refused (`TestADevModeratorCanKickOverTheWire`, `internal/world`); dev roles are never on in production (`TestProductionNeverHasDevCommands`, `cmd/world`).
- Reports: you can't report yourself, an unknown target is refused, 10 an hour (and leaving doesn't reset it), the chat lines are only those the reporter was sent and at most 50, a failed send is told and not counted, and neither chat nor details reach the log (`server/internal/region/report_test.go`); the request is the platform's shape with the service key (`TestReportsPostsThePlatformsShape`, `internal/platform`); over the wire (`TestAReportOverTheWire`, `internal/world`).
- Chat: a line over the rate limit or over 120 characters is dropped and counted as invalid; a muted player's line reaches nobody; control, bidi and zero-width characters never reach other players (`server/internal/region/chat_test.go`).
- The deletion hook: a wrong or missing service key is refused, it answers `204` for an unknown account, it's idempotent, and characters are gone afterwards (`server/internal/api/internal_test.go`, `internal/joine2e/deletion_test.go`). It can't be reached through Caddy (`routing_test.go`, and `tools/deploy.sh` from outside).
