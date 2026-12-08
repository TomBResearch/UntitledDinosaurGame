# Networking

See [ADR 0002](../decisions/0002-free-movement-server-paths.md) for the movement model and [ADR 0005](../decisions/0005-websocket-generated-protocol.md) for the transport and protocol.

## Transport

- WSS to `/w/<world-id>`: one connection per player, binary frames only. A text frame closes the connection (status 1003).
- **Server to client:** at most one frame per tick (every 50 ms), holding every event for that client from that tick. A tick with nothing new sends nothing. A `pong` goes out in its own frame as soon as the ping is read.
- **Client to server:** intents are sent as they happen. Each intent is a few bytes. A client frame may hold several messages, but it must be at most `MaxClientMessageSize` bytes (1,132, the largest `hello`): that's the server's read limit, and a bigger frame closes the connection.
- **Keepalive:** the server sends a WebSocket ping every 5 s. The connection drops after 20 s in which the server hears nothing: no message and no pong.
  - Browsers answer WebSocket pings themselves. A background tab pauses the game loop but stays connected, so switching tabs doesn't log you out.
  - The client's own `ping` every 5 s is for clock sync. It pauses with the game in a background tab, and that's fine.
  - While paused, the browser keeps receiving. Frames wait in the client's receive buffer (8 MB, 65,536 frames: about an hour of a quiet area) and are played through when the tab comes back. A longer absence can overflow it. The [idle logout](world-server.md#idle-logout) (15 minutes with no input) keeps absences shorter than that.
- **Library:** the world server uses [`github.com/coder/websocket`](https://github.com/coder/websocket) (v1.8.15), the server's first Go dependency. It's small, has no dependencies of its own, takes a `context` on every read and write (so the silence and write timeouts are plain deadlines), and is safe to close from another goroutine, which is how a slow client is dropped without the tick waiting.
- **Origins:** browsers may connect from the server's own host, plus the patterns in `-origins` (default `localhost:*,127.0.0.1:*`, for a locally served web export). Production sets it to the game's domain.

### Connection lifecycle

1. The client opens the WebSocket and sends `hello` as its first frame, within 10 s.
2. The server checks, in order:
   - `protocol_hash` (before decoding the rest, see [Protocol version](#wire-format)): a mismatch gets `kick(refresh)`.
   - `content_hash` against the server's `data/` hash (the client's `client/data/content_hash.txt`): a mismatch gets `kick(refresh)`.
   - `ticket` (see [Join tickets](#join-tickets)): refused gets `kick(bad_ticket)`.
   - For a join ticket, the character's online lease and saved state ([world-server.md](world-server.md#saving-characters)): `kick(already_online)` or `kick(unavailable)` if it can't be had.
3. Accepted: the player joins their saved region at their saved position, or the spawn region at a spawn point. The first frame back holds `welcome`, then `skills` (your XP in every skill), then `entity_enter` for **the player itself**, then `entity_enter` for everything in view.
4. After that, intents and pings flow until either side closes.

**The server closing a connection.** `kick(reason)` is always the last frame before a close the client should explain:

| Reason | When | Close status | Client should |
|---|---|---|---|
| `refresh` | stale protocol or content | 1008 | ask the player to reload the page |
| `bad_ticket` | the ticket was refused | 1008 | go back to the login or world list |
| `shutdown` | the world is stopping (SIGTERM) | 1001 | say so and offer to reconnect |
| `misbehaving` | too many invalid or rate-limited messages, or over the upload limit | 1008 | show an error |
| `idle` | no input for 15 minutes (the [idle logout](world-server.md#idle-logout)); you were saved | 1000 | say so and offer to log in again |
| `already_online` | that character, or another on the account, is online in some world (a second login, or another world took the character) | 1008 | say so, and go back to the character list |
| `unavailable` | the world couldn't load the character or its mute (its database didn't answer) | 1013 | say so and offer to try again |
| `kicked` **(M7)** | a staff member kicked you ([staff actions](world-server.md#staff-actions)); you were saved where you stood | 1008 | say a staff member removed you, and offer to log in again |

Without a `kick`, the connection was dropped: a malformed frame (status 1002), a silent or too-slow connection (no close handshake). The client may reconnect.

**Slow clients never hold up the tick.** Each session has a queue of 64 frames (3.2 s). The region hands a frame over without waiting; if the queue is full, the player is removed from the region and the connection dropped. A single frame that can't be written within 10 s also drops it.

### Join tickets

A player gets a join ticket from the backend API (`POST /api/join`) and sends it as `hello.ticket`. The format, and how the API decides to issue one, are in [backend.md](backend.md#join-tickets).

- The world accepts tickets when **`WORLD_TICKET_KEY`** is set in its environment (the same value as the API's). Without it, every ticket except a dev ticket (below) is refused.
- A ticket is accepted once only, and only if:
  - its HMAC is right (anything else is forged);
  - it hasn't expired (30 s), and its expiry isn't more than 60 s away;
  - its `worldId` is this world (`-world`);
  - its nonce hasn't been used before. The world remembers used nonces until their tickets expire.
  - With **`-premium-only`**, it says `premium` (Premium or staff).
- The ticket's `name` becomes the player's display name, its `role` the chat badge, and its `appearance` the `look` everyone gets in `entity_enter`. A look with a part that isn't shaped like an id is dropped (the player is drawn with the default) rather than refusing the ticket. Dev players have no look. Its `characterId` must be a UUID.
- The world then takes the character's online lease and loads where it was saved ([world-server.md](world-server.md#saving-characters)). So **a world that accepts tickets needs a database** (`DATABASE_URL`): without one it refuses every ticket, and `cmd/world` won't start with `WORLD_TICKET_KEY` but no `DATABASE_URL`.
- Each refusal is logged with the reason (never the ticket itself). The player is only told `kick(bad_ticket)`.
- Code: `server/internal/ticket` (checked by `ticket.Guard`), called from `server/internal/world`. Tests: forged, expired, reused, wrong world and premium worlds in `internal/ticket/ticket_test.go` and `internal/world/ticket_test.go`; the lease, a second login of the same account, and saving in `internal/world/persist_test.go`; the API and both worlds together in `internal/joine2e` ([backend.md](backend.md#tests)).
- The client gets its ticket after the player picks a character and a world, and sends it straight away (it lasts 30 s). A refused ticket (`kick(bad_ticket)`) takes the player back to the world list. Reconnecting after a drop or a restart asks the API for a new ticket, because each one works once ([client.md](client.md#characters-worlds-and-joining)).

`GET /status` on the world server answers `{world, players}` for the API's world list. Caddy doesn't route it, so it's only reachable inside Docker.

### Dev tickets

For local development (desktop runs, `?name=` and local pages), a world server can also let anyone in by name. This works exactly as in M0, alongside real tickets. The deployed client no longer uses dev tickets: it joins with the API's tickets. The live World 1 still has `-dev-tickets` on, behind the playtest gate, until the owner turns both off ([ADR 0014](../decisions/0014-playtest-gate.md)). World 2 never has it.

- Start the server with **`-dev-tickets`**: `cd server && go run ./cmd/world -dev-tickets`. It logs a warning at startup. Never use it on a public server, except the live World 1 behind the playtest gate ([ADR 0014](../decisions/0014-playtest-gate.md)).
- It listens on **`127.0.0.1:8090`** (`-addr`) and serves world **`dev`** (`-world`), so the client connects to **`ws://127.0.0.1:8090/w/dev`**.
- The client sends `hello.ticket = "dev:<name>"`. `<name>` must have the shape of a character name ([backend.md](backend.md#routes)): 3–12 characters, ASCII letters and digits with single spaces between words, no space at either end. Dev names aren't filtered or unique: two players can both be `Ugg`. Dev players have the normal role.
- A dev ticket can also carry a look, `dev:<name>/<body type>,<skin tone>,<hair style>,<hair colour>,<beard>` (the client's `look=` option), which everyone who sees the player is sent. Ids must have the shape of appearance ids, or the ticket is refused; ids the data doesn't have are drawn as the default. Without one, dev players are drawn with the default look. It's only cosmetic, so it needs no flag beyond `-dev-tickets`.
- Everyone spawns at a `player_spawns` point of `test_greybox` (`-spawn-region`), in turn. **Dev players are never saved** and need no database; the idle logout and the shutdown warning apply to them as to everyone.
- Without `-dev-tickets`, every `dev:` ticket is refused.
- `hello.content_hash` must match too, so run `tools/check.sh` (or `dataval -emit-client`) after changing `data/`, and restart the server.

### Rate limits

Checked by the server per player; a message over its limit is dropped and counted as invalid, and **more than 50 invalid messages in a minute** disconnects with `kick(misbehaving)` ([security.md](security.md)).

| What | Limit | Where |
|---|---|---|
| `move_to`, `gather`, `attack`, `use_ability` and `talk_to` | 10 a second, burst 10, shared | region, counted in ticks so tests are exact |
| `chat_say` | 1 a second, burst 3 | region. Over 120 characters once cleaned is invalid too ([world-server.md](world-server.md#local-chat)). |
| `item_action`, `item_move`, the bank intents, `ground_take`, `set_stance`, `set_auto_retaliate` and `dialogue_reply` | 10 a second, burst 10, shared | region ([world-server.md](world-server.md#items)) |
| The staff intents (`staff_open`, `staff_mute`, `staff_kick`, `staff_teleport`, `staff_view_items`) **(M7)** | 30 a minute, burst 5, shared; over it isn't audited | region ([world-server.md](world-server.md#staff-actions)) |
| `report_player` **(M7)** | 6 a minute, burst 3. Details over 200 characters once cleaned are invalid too; the 10 reports sent an hour are the report desk's ([security.md](security.md#reports)) | region |
| `ping` | 1 a second, burst 3; extra pings aren't answered | session |
| Upload | 4 KB/s, burst 16 KB; over it disconnects | session |
| `move_to` further than 150 m from you | invalid | region |

## Clock sync

Paths start at a **server tick**, so the client needs to know the server's time.
- The client sends `ping(client_time)`. The server replies `pong(client_time, server_tick, tick_phase)`: `server_tick` is the last tick the region ran, and `tick_phase` is how long ago that tick was due, in 256ths of a tick (255 if a tick is late). So the server's time is `server_tick + tick_phase / 256` ticks.
- The client keeps a smoothed offset, averaging the samples with the lowest round-trip time.
- The client renders other entities **about 100 ms in the past** (interpolation delay), which absorbs jitter. It renders **your own character at the current estimated time**, so your movement feels immediate once the path arrives.

## Movement playback

1. You click. The client shows the click marker, turns your character to face it and sends `move_to(x, y, z)`.
2. The server replies with `path_started(entity, start_tick, speed, waypoints[])`, sent to everyone who can see you, including you.
3. Each client places the entity at `distance = speed × (now − start_tick)` along the waypoints. This is the same calculation everywhere, and it finishes at the last waypoint. Exactly:
   - `distance_cm = speed × (t − start_tick) / tick_hz`, with `speed` in cm/s, `t` in ticks (fractional on the client) and `tick_hz` from `welcome`.
   - Measure it along the straight **3D** segments between consecutive waypoints, which are whole centimetres. Past the end, stay on the last waypoint.
   - The broadcast waypoints *are* the server's path: it computes its own positions from the same quantised numbers, so it never disagrees with a client by more than float rounding.
   - Walk speed is `movement.walk_speed_m_s` in `data/progression.json` (4 m/s, sent as 400 cm/s).
4. A change of path sends a new `path_started`. Its first waypoint is where the old path had the entity on the new `start_tick`, so there's no jump. Stopping sends `path_stopped(entity, tick, position)`:
   - on arrival, on the first tick at or past the end, at the last waypoint;
   - when a click finds no path, or is within 10 cm of where you are, at your current position. If you were walking, everyone who sees you gets it; if you were standing, only you do (so your client can clear the click marker).
   - Only a player's last click in a tick is walked.
5. **Correction:** if a client's drawn position ever differs from where the server's numbers place it by more than 0.5 m, for example after a lag spike, the entity blends to the correct place over 150 ms. The client blends smaller differences the same way rather than snapping, because a repath of your own character (drawn ahead of the server) moves its target by up to about 0.6 m at 150 ms of latency. See [client.md](client.md#drawing-entities).

## Message catalogue (first draft)

These are the messages for M0–M3. The schema, [`protocol/messages.schema`](../../protocol/messages.schema), is the real source; this table is for reading. Messages marked **(M0)** or **(M2)** are in the schema now. The rest are added as their milestones need them, and some messages gain fields later.

### Client → server (intents)

| Message | Fields | Limits |
|---|---|---|
| `hello` **(M0)** | protocol_hash, ticket, content_hash, client_version | Once |
| `ping` **(M0)** | client_time | 1/s |
| `move_to` **(M0)** | position (quantised) | 10/s |
| `interact` | target entity, option index | 5/s |
| `attack` **(M3)** | a creature's entity id: walk into melee range and keep attacking ([world-server.md](world-server.md#combat)) | 10/s with `move_to` |
| `set_stance` **(M3)** | `attack` or `defend` | 10/s with the item intents |
| `set_auto_retaliate` **(M3)** | on or off | 10/s with the item intents |
| `use_ability` **(M5)** | key (1–4), a creature's entity id (the leap's target; 0 for the one you're attacking) and a ground point (the dash's direction). What's on the key is the server's to work out ([world-server.md](world-server.md#abilities)). | 10/s with `move_to` |
| `item_action` **(M2)** | container (inventory or equipment), slot, the item id shown there, option (`equip`, `remove`, `drop`, `eat` **(M3)**, `drink` **(M4)**). Eating during the eat delay is ignored. A drink whose boosts are all smaller than yours is refused with `boost_message`, and you keep it. | 10/s with `item_move` |
| `item_move` **(M2)** | from and to inventory slot (swaps) | 10/s with `item_action` |
| `bank_open` **(M2)** | which bank (its index in the region, in scene-tree order). The server walks you there and sends `bank_opened` once you're in reach. | 10/s with the item intents |
| `bank_withdraw` / `bank_deposit` **(M2)** | bank slot (0–399) or inventory slot (0–29), the item id shown there, amount (2,147,483,647 for all) | 10/s with the item intents |
| `bank_deposit_all` **(M2)** | container: the inventory or everything worn | 10/s with the item intents |
| `ground_take` **(M2)** | the ground item's entity id. The server walks you there and picks it up. | 10/s with the item intents |
| `gather` **(M2)** | a resource node's entity id: walk up to it and gather until done ([world-server.md](world-server.md#gathering)) | 10/s with `move_to` |
| `station_use` **(M3)** | a station kind (`camp_fire`) and its index in the region, and optionally an inventory slot and the item id shown there (using that item on it). The server walks you there and sends `make_menu` ([world-server.md](world-server.md#making-things-cooking)). | 10/s with the item intents |
| `make` **(M3)** | a recipe id and how many (2,147,483,647 for all), at the station whose `make_menu` you got | 10/s with the item intents |
| `item_use_on` **(M6)** | inventory slot, the item id shown there, and a target: an NPC, creature or resource node entity id, or 0 for the ground where you stand. The server walks you there and says what happens (a quest stage moves on, or `quest_message`) ([world-server.md](world-server.md#quests)). | 10/s with the item intents |
| `chat_say` **(M0)** | text (up to 120 characters, counted in code points after cleaning) | 1/s, burst 3 |
| `talk_to` **(M6)** | an NPC's entity id. The server walks you up to it and starts the conversation with `dialogue` ([world-server.md](world-server.md#npcs-and-dialogue)). | 10/s with `move_to` |
| `dialogue_reply` **(M6)** | the step of the line you're answering, an option (0 to continue a line with no options, 1–4 as numbered) and close. An answer to an older step is ignored. | 10/s with the item intents |
| `staff_open` **(M7)** | a player's entity id: ask for the staff window on them. The server answers `staff_panel`, or `staff_result` if refused ([staff actions](world-server.md#staff-actions)). | 30/min with the staff intents |
| `staff_mute` **(M7)** | a player's entity id and a length: `hour`, `day`, `week`, `permanent`, or `unmute` | 30/min with the staff intents |
| `staff_kick`, `staff_teleport`, `staff_view_items` **(M7)** | a player's entity id | 30/min with the staff intents |
| `report_player` **(M7)** | report a player (anyone may): their entity id (0 if not known), their name as shown, a reason (`cheating`, `harassment`, `offensive_name`, `inappropriate_chat`, `other`) and optional details. The server answers `report_result` ([reports](security.md#reports)). | 6/min, burst 3 |
| `logout` | – | – |

### Server → client (events)

| Message | Fields |
|---|---|
| `welcome` **(M0)** | your entity id, region id, server tick, tick rate. Your character's state follows straight after it, in the same frame: `skills`, then `inventory_changed` and `equipment_changed`, `own_hp`, `stance_changed`, `auto_retaliate_changed`, `abilities`, `quests` **(M6)**, and `kit_added` if a top-up was given. |
| `region_change` | region id, entry position (the client shows a loading screen) |
| `entity_enter` **(M0)** | id, kind, type id, name, position, current path (if moving), HP fraction, in combat, look (a player's appearance ids, or none), worn (the item ids a player is wearing), combat level (players and creatures; M3), dead (M3). A fighting entity's is followed by `combat_target`. |
| `entity_leave` **(M0)** | id |
| `path_started` / `path_stopped` **(M0)** | see above |
| `attack_started` | attacker, target, attack style, impact tick (ranged and Voodoo, later: melee lands at once) |
| `hit` **(M3)** | target, source, amount (0 for a miss), the target's HP fraction after. To everyone who can see the target. |
| `hp_changed` **(M3)** | entity, HP fraction: a heal, or a creature back to full at home. To everyone who can see it. |
| `own_hp` **(M3)** | your exact HP and maximum HP. Straight after `welcome` (after your items) and on every change. |
| `combat_target` **(M3)** | attacker, target (0: stopped). To everyone who can see the attacker. |
| `died` **(M3)** | entity. To everyone who can see it. |
| `respawned` **(M3)** | entity, tick, position at the respawn point. To everyone who could see the player. |
| `stance_changed` **(M3)** | your stance. Straight after `welcome`, and after `set_stance`. |
| `auto_retaliate_changed` **(M3)** | whether your auto-retaliate is on. Straight after `welcome` (after `stance_changed`), and after `set_auto_retaliate`. |
| `combat_level` **(M3)** | a player, their new combat level. To everyone who can see them. |
| `combat_message` **(M3)** | why your attack didn't start or stopped: `cant_reach`, `already_dead`. Only to you. |
| `projectile` **(M5)** | source, target, the ammo's item id: a ranged or Voodoo attack fired one shot or cast one charm stone (the client draws it flying). To everyone who can see the shooter, before the `hit`. |
| `ranged_message` **(M5)** | why your ranged or Voodoo attack didn't start or stopped: `no_ammo`, `wrong_ammo` (shot in a staff, charm stones in a slingshot) or `ammo_too_strong` (too good for your weapon), with the ammo's id. Only to you. |
| `kit_added` **(M3)** | the item ids a [starting-kit top-up](world-server.md#starting-kit-top-ups) just put in your inventory. Only to you, after your items when you join. |
| `abilities` **(M5)** | each key 1–4: the ability on it (empty for none), the tick it's ready, its cooldown in ticks, and whether it's armed (key 4). Only to you: after joining, when your equipment changes, and after each use. |
| `ability_used` **(M5)** | entity, ability id, the tick its effect ends. To everyone who can see it (the client draws a ring). |
| `ability_message` **(M5)** | why an ability was refused: `cooling_down`, `none`, `no_target`, `too_far`, `too_close`, `blocked`, `busy`. Only to you. |
| `rooted` **(M5)** | entity, the last tick it's rooted: Bind held a creature in place. To everyone who can see it (the client draws a ring at its feet). |
| `blast` **(M5)** | source, target, radius (cm): a Blast went off round the target. To everyone who can see the target (the client draws a burst out to the radius), before the hits. |
| `ground_shape` **(M5)** | id, kind (circle, cone, line, ring), origin, facing (centidegrees from +X towards +Z), radius, inner radius, angle, length and width (cm), the tick it lands, and (M7) the creature that cast it (`source`, 0 for none) and its attack id in that creature's data (`attack`: `pounce`, `tail_sweep`; empty for none), so the client can show the creature making it. To everyone who can see the caster, when it's cast ([world-server.md](world-server.md#ground-shapes)). |
| `ground_item` **(M2)** | entity id, item id, quantity, position: an item on the ground came into view. Only its owner gets it. `entity_leave` removes it (picked up, disappeared, or out of view). |
| `inventory_changed` / `equipment_changed` **(M2)** | changed slots only (every filled slot straight after `welcome`); each slot is its number, item id (empty for an empty slot) and quantity |
| `bank_opened` / `bank_changed` / `bank_closed` **(M2)** | your bank opened (every filled slot, from 0), the slots that changed while it's open (same slot format), or it closed because you walked away. With 400 slots of the longest ids `bank_opened` is about 22 KB. |
| `item_refused` **(M2)** | why an item action was refused: `no_room`, `level_too_low` (with the skill and level), `bank_full`, `cant_reach`, `gone` |
| `worn_changed` **(M2)** | entity, the item ids it's wearing now. Sent to everyone who can see it. |
| `skills` **(M2)** | your XP in every skill, in `data/skills.json` order. Sent once, straight after `welcome`. |
| `xp_gained` **(M2)** | skill (its index in `data/skills.json`), XP added, new total XP. Only to you. |
| `level_up` **(M2)** | skill, new level. Only to you, straight after the `xp_gained` that caused it; one per gain even if it was worth several levels ([world-server.md](world-server.md#xp-and-levels)). |
| `node_state` **(M2)** | a resource node, and whether it's used up. Sent to everyone who can see it when it changes, and straight after its `entity_enter` if it's used up then. |
| `gather_started` / `gather_stopped` **(M2)** | the player, the node they're gathering from, and (M7) `tool_id`: the tool the server gathers with, picked from their main hand and inventory ("" by hand). Sent to everyone who can see them (the client plays the gathering animation with that tool in their hand), after a gathering player's `entity_enter`, and again if the tool changes while they gather (they reach the level for a better one they carry). |
| `gather_message` **(M2)** | why your gathering didn't start or stopped: `inventory_full`, `depleted`, `level_too_low` and `tool_level` (with the skill and level), `no_tool`, `tool_tier`, `cant_reach`, with the node type and the tool for the wording. Only to you. |
| `make_menu` **(M3)** | the station, and the recipe ids you have the inputs for there (at most 64). Only to you; the client shows the make-X dialogue. |
| `make_started` / `make_stopped` **(M3)** | the player (and the station and recipe). Sent to everyone who can see them, and after a cooking player's `entity_enter`. |
| `make_message` **(M3)** | how an action went (`made`, `failed`: burnt) or why making didn't start or stopped (`nothing_to_make`, `level_too_low` with the skill and level, `inventory_full`, `cant_reach`), with the recipe for the wording. Only to you. |
| `ate` **(M3)** | the item you ate and the HP it healed. Only to you. |
| `drank` **(M4)** | the item you drank (a tonic). Only to you, before its `boosts`. |
| `boosts` **(M4)** | every boost you have: each skill's index, how many levels, and the tick it ends on ([world-server.md](world-server.md#boosts-herbology)). Only to you, whenever they change: after drinking, when one wears off, and when you die. You start with none. |
| `boost_message` **(M4)** | `worn_off` (with the skill) or `already_stronger` (with the tonic you kept). Only to you. |
| `chat` **(M0)** | sender entity, name, role badge, text. Sent to every player within 40 m of the speaker, the speaker included. |
| `system_message` **(M0)** | key (the client localises it) and `seconds`, for keys that count down. Keys: `chat_muted` (no longer sent: since M7 a muted line gets `mute_state`); `idle_warning` (you'll be logged out in `seconds`); `shutdown_warning` (the world restarts in `seconds`). |
| `npc_facing` **(M6)** | an NPC, which way it faces (yaw in 256ths of a turn, 0 facing −Z, counter-clockwise). Straight after the NPC's `entity_enter`. |
| `dialogue` **(M6)** | the NPC, its name, the step, the line (up to 400 characters, placeholders filled in) and the options you can pick now (up to 4, each up to 80 characters; none: Space or a click continues). Only to you. |
| `dialogue_closed` **(M6)** | your conversation ended: it finished, you closed it, walked away or did something else. Only to you. |
| `dialogue_message` **(M6)** | why an answer didn't work: `cant_reach` (you couldn't get to the NPC), `inventory_full`, `missing_items` (with the item) or `not_now` (something changed since the line was shown). Only to you. |
| `quests` **(M6)** | every quest you've started or finished (its id, stage 1–50 or 255 for complete, and progress: kills so far on a kill stage), and your quest points. Only to you, once, after `abilities`. |
| `quest_changed` **(M6)** | one quest's id, stage and progress: it started, moved on, counted a kill, or was completed. Only to you. |
| `quest_complete` **(M6)** | the quest finished, your quest points now, and whether some reward items went to your bank or the ground (your inventory was full). Only to you, after its `quest_changed` and the rewards' `xp_gained` and `inventory_changed`. |
| `quest_message` **(M6)** | Something quest-related didn't happen. `nothing_happens`: an item you used on something wasn't wanted by any quest. Dialogue couldn't start a quest (`quest_id`): `already_started`, `needs_premium`, `needs_level` (with `skill` and `level`) or `needs_quest` (with `need`, the quest to finish first). Only to you. |
| `pong` **(M0)** | see clock sync |
| `own_role` **(M7)** | your role on the join ticket (normal, premium, moderator, admin, owner). Once, after the join messages; only so the client can show staff their menu. The server never trusts it. |
| `staff_panel` **(M7)** | the answer to `staff_open`: the player's entity, name, fresh role, and whether they're muted (permanently, or with the seconds left). Only to the staff member. |
| `staff_items` **(M7)** | the answer to `staff_view_items`: the player's entity, name, inventory, equipment and bank as they are now (same slot formats as above). Only to the staff member. The largest server message: about 24.7 KB with every slot full of the longest ids. |
| `staff_result` **(M7)** | how a staff action went: the action, the outcome (`done`, `not_staff`, `rank`, `gone`, `unavailable`, `dead`), the player's name and the mute length. Only to the staff member; a done open or view sends its window instead. |
| `mute_state` **(M7)** | `muted` (with how long, or permanent), `unmuted`, or `still_muted` (on joining while muted, and after each line you tried to say, with what's left). Only to you. |
| `report_result` **(M7)** | how a report went: `sent`, `yourself`, `unknown` (nobody by that name here or in the chat you were sent, or their account has gone), `rate_limited` (10 sent in the last hour) or `failed` (it couldn't be sent), and the name. Only to the reporter. |
| `kick` **(M0)** | reason: `refresh`, `bad_ticket`, `shutdown`, `misbehaving`, `idle`, `already_online`, `unavailable` or `kicked` (see [Connection lifecycle](#connection-lifecycle)) |

## Bandwidth budget

| | Target |
|---|---|
| Download per player, busy area (100 entities nearby) | under 15 KB/s on average, peaks under 60 KB/s |
| Upload per player | under 1 KB/s |
| World server with 1,000 players | under 15 MB/s out |

Because movement is sent only when paths change, a busy area costs a few hundred bytes per second for each moving entity in view.

## Wire format

The generator (`server/cmd/protogen`, run by `tools/protogen.sh`) turns the schema into the Go and GDScript codecs. Both follow these rules exactly, and shared test vectors in `protocol/testdata/golden.txt` prove they agree.

**Frames and messages**
- One WebSocket binary frame holds one or more messages back to back.
- Each message is its **id** (1 byte), its **body length** (varint), then the **body**. The length lets a decoder check the body size before reading it.
- By convention client messages use ids 1–63 and server messages 64 and up. Each message has one direction, and a decoder rejects a message sent the wrong way (a client can't send `welcome`).

**Inside a body**
- If a struct has `bool` or optional fields, it starts with **flag bytes**: bit *i* (lowest bit of the first byte first) is the *i*-th such field in schema order. An optional struct is present when its bit is set. Unused bits must be zero.
- Then the other fields follow in schema order, with no tags or padding.

**Field encodings**
- `u8` and `u16` are fixed width, little-endian.
- `u32` and `u64` are unsigned varints (LEB128). `u64` is capped at 2^63 − 1 so GDScript's signed 64-bit `int` can hold it.
- `i32` is a zigzag varint, so small negative numbers are small too.
- **Positions** (`pos`) are 3 × `i32` in centimetres relative to the region origin, which covers ±21 km. A typical position takes 6–9 bytes rather than 12.
- **Speeds** are centimetres per second (`u32`).
- **Strings** are UTF-8 with a varint byte length. A schema limit is in **bytes**, allowing 4 per character, so chat is `string<480>`. The 120-character limit itself is a game rule checked by the server.
- **Lists** are a varint count, then the elements. Every list has a maximum length.
- **Enums** are one byte. Values count up from 0, so a decoder can range-check them.
- **Angles** will be `u16`. **HP** shown to other players is a `u8` fraction (0–255).

**Strict decoding**
- A decoder rejects: an unknown id, the wrong direction, a truncated message, a body longer than the message can ever be, trailing bytes in a body, a non-minimal or over-long varint, a value out of range, unused flag bits, an unknown enum value, a string or list over its limit, and invalid UTF-8 (Go side).
- Any error rejects the whole frame. The world server then drops the connection.
- The encoding is canonical: anything a decoder accepts re-encodes to exactly the same bytes. The Go decoder's fuzz test checks this, as well as that it never panics.
- Every field is bounded, so the generator works out each message's largest size. `MaxClientMessageSize` (currently 1,132 bytes, for `hello`) is the read limit for client frames.

**Protocol version**
- `ProtocolHash` (`Proto.PROTOCOL_HASH`) is the first 4 bytes of the SHA-256 of the schema in a canonical form, without comments or formatting. Changing a comment doesn't change the version; changing anything else does.
- `hello` always has id 1 and starts with `protocol_hash: u32`, with no flag bytes (the generator enforces this). So the server can read an out-of-date client's hash even if the rest of its `hello` has changed shape. `proto.CheckHello` compares the hash before decoding the rest, and returns `ErrProtocolMismatch` for a stale client. The world server answers that with `kick(refresh)`.
- `client_time` in `ping` and `pong` is opaque to the server: it is echoed back unchanged, in whatever unit the client uses. `tick_phase` in `pong` is how far through the tick the server was, in 256ths.
