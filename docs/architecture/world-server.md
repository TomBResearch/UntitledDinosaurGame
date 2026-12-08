# World server (`cmd/world`)

One process per world. Written in Go ([ADR 0003](../decisions/0003-go-server.md)).

## Process layout

```
world process
├── net: one reader and one writer goroutine per connection (WebSocket)
├── hub: routes sessions to regions, world chat, region transfers, shutdown
├── region "fern_valley": tick goroutine ─┐
├── region "tar_pits":    tick goroutine ─┼─ each owns its own entities, navmesh and spatial grid
├── region "raptor_cave": tick goroutine ─┘
└── saver: batches character saves to Postgres and renews online leases
```

The code: `server/cmd/world` (the process and its flags), `server/internal/world` (the WebSocket endpoint and sessions; the hub's job while there's one region), `server/internal/region` (the simulation) and `server/internal/persist` (the saver and the database, [below](#saving-characters)). New characters join the spawn region (`-spawn-region`); a saved character joins the region it was saved in, if the world has it. Region transfers come later.

- **Regions don't share memory.** A region only receives messages through its inbox channel (player intents, a transfer in, a shutdown) and sends them through the hub. That's what lets a region move into its own process later ([ADR 0007](../decisions/0007-worlds-and-regions.md)).
- **Inside a tick, everything is single-threaded.** No locks in game logic.

## The tick

**20 ticks per second (50 ms)**, configured in `data/progression.json` → `server.tick_hz`. All game timing is stored in **ticks**, converted from the milliseconds in `data/` at load time and rounded to the nearest tick.

Each `Region.Step()` runs these steps in order:
1. **Drain the inbox:** intents from players, and joins and leaves.
2. **Validate the intents and turn them into actions** (see [security.md](security.md)). An invalid intent is dropped and counted.
3. **Advance movement:** move each entity's position along its path by `speed × dt`. A path ends when its last waypoint is reached.
4. **Run the AI:** creatures pick targets, wander and leash.
5. **Resolve combat:** attack timers, ability effects, area attacks landing on this tick, damage, deaths.
6. **Skilling:** gathering and processing timers, success rolls, XP, depleting and respawning resource nodes.
7. **Timers:** respawns, ground item expiry, buffs.
8. **Update interest:** grid cell changes, then enter and leave events.
9. **Flush:** for each client, encode this tick's events into **one** binary frame and pass it to the writer goroutine.

**What runs now.** `Region.Step()` (`server/internal/region`) does every step:
1. **Inbox:** joins, leaves, intents and notices (the shutdown warning), in arrival order. `move_to` is rate-limited and range-checked here, and only a player's last click in the tick is kept. `chat_say` is handled here too, and its `chat` goes out in this tick's frame (see [Local chat](#local-chat)). So are `item_action` and `item_move`, with their `inventory_changed`, `equipment_changed`, `worn_changed` or `item_refused` (see [Items](#items)), and the bank intents and `ground_take`, which act at once if the player is in reach and otherwise start a walk ([Walking up to things](#walking-up-to-things)); so does `gather` ([Gathering](#gathering)), and so do `station_use` and `make` ([Making things](#making-things-cooking)), and `use_ability`, which dashes, leaps, braces or arms the special at once ([Abilities](#abilities)).
2. **Paths:** each kept click becomes a path from where the player is this tick (see [Pathfinding](#pathfinding)), or a stop.
3. **Movement:** every walking entity moves to where its quantised path puts it this tick; one at or past the end stops there.
4. **Fight** ([Combat](#combat)): first, ground shapes due this tick land on whoever is inside them ([Ground shapes](#ground-shapes)); then each creature thinks (wander, look for players if aggressive, leash, go home; a boss also casts its attacks and calls: [Bosses](#bosses)), then everyone bleeding takes a due bleed hit, and everyone with a target pursues it and swings (or strikes an armed special) if it's due. Hits, XP, deaths and drops happen here.
5. **Gathering, then making:** used-up nodes that are due come back, and due attempts are made ([Gathering](#gathering)); then due make actions (cooking) are made ([Making things](#making-things-cooking)). Players start gathering, or get their make menu, when their walk ends, in step 3.
6. **Ground items** dropped or looted this tick are placed in the world (their owner gets `ground_item`), then **creatures** that are due appear, and then those a boss called ([Bosses](#bosses)). They all wait until here because making an entity can grow the entity slice, which mustn't happen while a step holds pointers into it.
7. **Timers:** the [idle logout](#idle-logout) (a warning, then the logout), [periodic saves](#saving-characters), [ground items](#ground-items) disappearing, dead players respawning and creature bodies going.
8. **Interest:** entities that crossed a cell boundary move cells, with their enter and leave events.
9. **Flush:** each player with anything queued gets one frame. A player whose queue is full is removed afterwards (its `entity_leave` goes out with the next tick).

Within a tick a player's frame is in event order: `chat`, `system_message` and the item events from step 1, `path_started` and `path_stopped` from steps 2–3 (with whatever a player uses when their walk ends, such as `gather_started` or `bank_opened`), the combat events from step 4, the rest of the gathering events from step 5, `ground_item` from step 6, the idle warning, `respawned` and bodies' `entity_leave` from step 7, then `entity_enter` and `entity_leave`. `xp_gained` and `level_up` go where the grant happened (a dev command in step 1, combat in step 4, gathering in step 5). An entity that comes into view in the same tick as it starts a path arrives as one `entity_enter` carrying that path.

**The loop** (`Region.Run`) steps at `1 s / tick_hz`. A tick that finishes late is followed straight away by the next, so the simulation catches up; a tick over the 10 ms budget is logged. Exporting tick time as a metric comes with `/metrics`.

**Tests call `Step()` directly** with a fake clock. A whole fight or gathering session runs in milliseconds ([ADR 0009](../decisions/0009-fast-ci.md)).

**Budget:** a region's tick must finish within **10 ms at p99** with its target population. The time is exported as a metric. If the tick runs over, the loop logs it and catches up by running the next tick immediately. It never skips simulation.

### Bot tests

Both run in the slow lane (`tools/slow-tests.sh`, nightly), as benchmarks in `internal/region`, so the fast check never runs them. Each benchmark iteration is one `Step()`, and only the step is timed.

- **`BenchmarkBots`** (M0): 50 bots walk on an empty `test_greybox` for 6,000 ticks. It fails if the p99 tick is over 2 ms.
- **`BenchmarkLoad300`** (M7, `load_test.go`): 300 bots play the whole `test_greybox` (its resource nodes, creatures, quest-area raptors and NPCs) for 6,000 ticks, five minutes of play.
  - **Players:** they join one a tick over the first 15 s, each with every skill at a random level from 5 to 60, Premium, the starting kit with extra ammo, and a pack part full of logs.
  - **Behaviour:** a third wield the bone club, a third the Fern slingshot and a third the Fern staff. They only send real intents (`move_to`, `attack`, `use_ability`, `gather`, `bank_open`, `bank_deposit`, `item_action` and `chat_say`), and they read only what a client could know. They walk to random places within 60 m, sometimes changing their mind. They attack a live creature within 100 m and press ability 2 or 4 now and then, gather from a node within 100 m they have the level for, bank what they gathered when their pack is full, and chat every 20–90 s, within the rate limit.
  - **Fails if:** the p99 tick is over 10 ms, any bot is dropped, or any player's download goes over the [bandwidth budget](networking.md#bandwidth-budget): over 15 KB/s averaged over their time in the region, or over 60 KB/s in any one second, their join included.
  - **Bytes counted:** what the session's WebSocket would carry. That's each frame `Deliver` is given, plus its WebSocket header (2 bytes, or 4 from 126 bytes, since server frames are unmasked and compression is off), plus a pong every 5 s for the client's pings.
  - **Report:** p50, p99 and max tick, then the mean, median and busiest player's average KB/s and the busiest second (with and without each player's first second). It also lists the size of the largest join frame, the ten message types with the most bytes, and what the bots did. It goes to `build/load-report.md` (or `UDG_LOAD_REPORT`). The nightly job adds it to the run's summary and keeps it as the `load-report` artifact.

  First results (2026-12-06, Apple M5 Pro):
  - **Ticks:** p50 0.10 ms, p99 0.33 ms, max 1.0 ms.
  - **Download:** 5.8 KB/s per player on average, 6.6 KB/s for the busiest player. The busiest second was 41.5 KB, a join with all 300 players in view (the join frame was 32.8 KB); leaving out joins, it was 30.1 KB.
  - **Message types:** `path_started` is 71% of the bytes (about 70 B each) and `entity_enter` 23% (about 118 B each, mostly from players walking into view), with everything else under 2% each.
  - **Scale:** every bot sees most of the others, three times the 100 entities the budget assumes. A join frame grows by about 100 B for each player in view, so a join alone would reach the 60 KB peak budget at around 550 players in view.

## Entities

Plain structs in slices indexed by a per-region `EntityID` (u32, recycled with a generation counter: the slot index in the low 20 bits, so a region holds up to about a million entities, and the slot's generation in the high 12; 0 is never an id). There's no inheritance tree. Components are optional fields or side tables, checked only by the systems that need them:

| Kind | Has |
|---|---|
| Player | Position, path, combat stats, equipment bonuses, inventory, skills, session |
| Creature | Position, path, combat stats, AI state, drop table id, respawn point |
| Resource node | Position, node type, depleted-until tick |
| Ground item | Position, item id, quantity, owner, public-at tick, expires-at tick |
| NPC (talk or shop) | Position, dialogue or quest hooks |

## Pathfinding

The code is `server/internal/navmesh`. Its fixtures are in `testdata/`.

- **Loading:** the navmesh comes from `data/regions/<region>.region.json` ([ADR 0004](../decisions/0004-navmesh-baked-in-godot.md)). The file format is below.
  - Polygon adjacency is computed at load from edges that share both vertex indices, after merging vertices closer than 1 cm.
  - The loader also labels islands (connected groups of polygons) and builds a 4 m polygon lookup grid for "which polygon is this point in?".
  - A loaded `Mesh` is read-only and shared. Path search needs scratch memory, which lives in a `Pathfinder` owned by the region's tick goroutine. A warmed-up `FindPath` makes no allocations, and neither does `Raycast`.
- **`FindPath(from, to)`:**
  1. Snap `to` onto the nearest polygon within 5 m (3D distance). Further away, or on another island, means no path.
  2. If the straight line is clear (`Raycast`), walk it. Most clicks are in plain sight, so this skips A* and avoids zigzags through small polygons.
  3. Otherwise run A* over polygons, with costs through portal-edge midpoints, then the funnel algorithm (string pulling).
  4. The result is a few waypoints with heights (y). The first waypoint is the start.
  5. Extra waypoints are added where the path crosses a polygon edge and straight-line height interpolation would be more than 5 cm off the surface, for example at the top and bottom of a ramp. So a client that interpolates linearly between waypoints stays on the ground.
- **Path length cap:** 150 m, or 2,000 polygons explored.
  - A path longer than 150 m is cut at 150 m along its route.
  - If the search runs out of polygons, the path goes to the explored point nearest the target.
  - Either way the status is `Partial` and the entity walks it. A failed path (`NoPath`) stops the entity with no error message.
  - The limits are `navmesh.DefaultLimits`.
- **`Raycast(from, to)`** walks the line across the mesh in XZ and reports where the mesh edge stops it. It's used for line of sight (ranged and Voodoo attacks) and to clamp dashes (`RayHit.Pos`). A ray that runs exactly along a straight wall carries on through the vertices where polygons meet.
- **`HeightAt(p)`** gives the surface height under a point. Where levels overlap (a bridge over a path), it picks the level nearest `p.Y`.
- **Walking a path** (`server/internal/region`):
  - The waypoints are rounded to whole centimetres (the protocol's `pos`), consecutive duplicates are dropped, and the path is cut at the protocol's 64 waypoints. That quantised path is what's broadcast **and** what the server walks, using the same formula as the clients ([networking.md](networking.md#movement-playback)).
  - The path's first waypoint is the entity's current position, not `FindPath`'s snapped start, so a repath never jumps.
  - A path shorter than 10 cm (a click on the spot) stops you instead, as does `NoPath`.
  - A standing entity is always exactly on the centimetre grid.
- **Followers** (chasing a target) repath at most every 4 ticks, and only if the target moved more than 1 m.
- **Budget:** under 0.2 ms per path on the test regions.
  - `BenchmarkFindPath` runs in the slow lane (`tools/slow-tests.sh`), which fails if any mesh is over budget.
  - It times random same-island pairs on a generated 200 m × 200 m mesh: 2 m squares on hills with 60 obstacles, about 10,000 polygons. That's much denser than a Godot bake.
  - It also times `data/regions/test_greybox.region.json` (and `TestGreyboxRegion` checks paths on it) when that file exists.
  - The fast check only asserts no allocations and a coarse 1 ms bound.
  - On the owner's Mac (M5 Pro):

| Mesh | Per path | Polygons explored | Partial | Raycast |
|---|---|---|---|---|
| Generated | about 60 µs | about 680 | 23 % | about 0.5 µs |
| Greybox export (1,736 triangles) | about 26 µs | about 250 | 25 % | about 1 µs |

### Region file, format 2

Written by `client/tools/export_region.gd`. Never edit it by hand.

```json
{
  "format": 2,
  "region_id": "test_greybox",
  "source_hash": "<hex sha256 of the region scene>",
  "navmesh": {
    "vertices": [[x, y, z], ...],
    "polygons": [[i0, i1, i2, ...], ...]
  },
  "player_spawns": [{"pos": [x, y, z]}],
  "respawn_points": [{"pos": [x, y, z]}],
  "banks": [{"pos": [x, y, z], "yaw": 0.0}],
  "stations": [{"station": "camp_fire", "pos": [x, y, z]}, {"station": "knapping_stone", "pos": [x, y, z]}],
  "creature_spawns": [],
  "creature_spawns": [{"count": 3, "creature_id": "small_raptor", "pos": [x, y, z], "respawn_s": 0.0, "wander_radius": 0.0}],
  "npcs": [{"npc_id": "grug", "pos": [x, y, z], "yaw": 0.0}],
  "resource_nodes": [],
  "exits": [],
  "entry_points": [],
  "quest_areas": [{"id": "grug_cave", "shape": "box", "pos": [x, y, z], "size": [x, y, z], "yaw": 0.0},
                  {"id": "glade", "shape": "cylinder", "pos": [x, y, z], "radius": 3.0, "height": 6.0}]
}
```

- **Vertices:** metres, on Godot's axes (+Y up), in region (world) space.
- **Polygons:** as `NavigationMesh.get_polygon()` returns them.
  - Each has 3 to 6 indices into `vertices` and is convex in XZ.
  - Either winding is accepted. The loader normalises it by signed area in the XZ plane.
  - Adjacency isn't stored. Two polygons are linked only if they share both vertices of an edge (within 1 cm), so a T-junction (one long edge against two short ones) isn't linked. A normal single-pass Godot bake shouldn't produce them.
- **Spawn and respawn points, and banks,** must be within 5 m of the navmesh. A bank's `pos` is where players stand to use it; the region snaps it onto the mesh. At most 256 (`bank_open` names one with a byte). So must **stations**, where `station` is a `data/stations.json` id and `pos` is the station itself (not snapped). The region numbers each kind separately, in file order, and refuses an unknown kind; at most 256 of each kind (`station_use` names one with a byte). Format 2 (M4) replaced format 1's `camp_fires` list with `stations`, so new kinds of station need no new field.
- **Creature spawns** are read into `navmesh.CreatureSpawn`: a creature id, `count` (1–50), and the marker's own `wander_radius` (m) and `respawn_s`, where 0 means the creature's own from `data/creatures/`. The spawn must be within 5 m of the navmesh; `dataval` checks the creature exists and that the wander radius is inside its leash.
- **NPCs** (M6) are read into `navmesh.NPC`: a `data/npcs/` id, where it stands and which way it faces (`yaw`, as below). The list is optional, so older files without it still load. Each must be within 5 m of the navmesh, with a yaw within ±2π; `dataval` checks the NPC type exists ([NPCs and dialogue](#npcs-and-dialogue)).
- **Quest areas** (M6) are read into `navmesh.QuestArea`: an id (lower-case, unique in the region; `dataval` also checks it's in no other region), and a box (`pos` its centre, `size` its full size, `yaw` about +Y) or an upright cylinder (`pos` its centre, `radius`, `height`), each up to 500 m. `QuestArea.Contains` says whether a point is inside. The field may be missing (older exports): no areas. They're placed as `QuestTrigger` areas ([content-pipeline.md](content-pipeline.md#building-a-region-godot)).
- **Markers:** `exits` and `entry_points` are kept raw (`json.RawMessage`) for the tasks that use them. The exporter writes these shapes (and `resource_nodes` as below):
  - resource node: `{"node_id", "pos"}`
  - exit: `{"pos", "size", "target_entry", "target_region", "yaw"}`. `pos` is the box centre and `size` its full size.
  - entry point: `{"entry_id", "pos", "yaw"}`
  - `yaw` is in radians about +Y, where 0 faces −Z, counter-clockwise seen from above. Numbers have 3 decimals.
- **Validation:** `dataval`, and so the fast check, loads every region file. It rejects:
  - a wrong format version or unknown fields
  - an out-of-range index
  - a polygon that's degenerate (repeated vertex, zero area) or not convex
  - an edge shared by three polygons, or two overlapping polygons
  - a `region_id` that doesn't match the file name

## Interest management

- The region uses a uniform grid of **16 m cells** over the navmesh's bounds. A player **sees** every cell within a radius of **64 m** (`region.Config.ViewRadius`, configurable): every cell whose centre is within 64 m of their own cell's centre. That's 49 cells, so you always see at least 41 m in every direction (64 m minus a cell's diagonal) and at most about 86 m.
- Seeing is symmetric: two players either see each other or neither does, and they find out in the same tick.
- **Ground items** are the exception: only their owner sees them, so everyone else gets neither their `ground_item` nor their `entity_leave` ([Ground items](#ground-items)).
- An entity's position is checked against its cell every tick. Crossing a boundary is the only thing that changes what anyone sees.
- When a player crosses a cell boundary, the server works out which entities entered and left their view:
  - `entity_enter` carries the entity's full current state, including any path it's on.
  - `entity_leave` removes it.
- An event about an entity goes only to players who can currently see it.
- On joining, a player gets `entity_enter` for itself first, then for everything in view. Its own events (`path_started`, `path_stopped`) come back to it like anyone else's.
- **Crowd control** (not built yet): if more than about 150 entities are in view, low-priority ones are dropped first (other players' cosmetic actions, distant players). You still see them, with less detail.

## Local chat

`Region.chat` handles `chat_say` in the inbox step, in this order:

1. **Rate limit:** 1 a second, burst 3 (`Config.ChatLimit`, counted in ticks). Over it is dropped and counted as invalid, like `move_to`.
2. **Clean** (`server/internal/chat`, `Clean`): runs of whitespace become one space and the ends are trimmed. Control characters (Unicode Cc) and format characters (Cf) are dropped: Cf is where the bidi controls that could reverse text live (U+202A–U+202E, U+2066–U+2069, U+200E/F, U+061C) and the zero-width ones that could hide or split a word (U+200B–U+200D, U+2060, U+FEFF, the soft hyphen). A few letters that draw as nothing (the Hangul fillers and the blank Braille pattern) count as whitespace. Dropping U+200D splits emoji joined with it (a family emoji shows as its people); variation selectors stay.
3. **Empty** once cleaned: dropped, not invalid (`Stats.ChatEmpty`). Nothing is sent.
4. **Length:** over `chat.max_chars` (120) Unicode code points once cleaned is dropped and counted as invalid (`Stats.ChatTooLong`), never cut short. A real client can't type more, so a longer line isn't from one. The wire limit is 480 bytes, 4 per character.
5. **Muted:** the line is dropped and only the speaker gets `mute_state(still_muted)` with what's left (`Stats.ChatMuted`). A mute is staff's ([Staff actions](#staff-actions)): permanent, or until a tick (`muteEnds`), and it ends by itself. A muted player's notices are rate limited like their chat.
6. **Filter** (`chat.Filter`, from `data/chat_filter.json`): each listed word is replaced by `*` for each of its characters, so the length never changes (`Stats.ChatFiltered` counts lines with a hit).
   - A word is a run of letters, digits and substitution symbols. It matches a listed word if, lower-cased and with each symbol read as its letter (`$` → s, `1` → i, `0` → o and so on, also in the file), it's equal to it. Digits and symbols at either end are also tried without, so `shit!` masks as `****!` and `$hit` as `****`.
   - Only whole words match, so `shitake` and `Scunthorpe` are safe. The price is that every form has to be listed (`fuck`, `fucking`, `fucker`).
   - The list is short and obvious on purpose; the owner extends it. Don't add a word that's also an everyday word or a name (dick, cock, prick): it would mask innocent chat. `dataval` checks every word is 2–32 letters a–z, with no duplicates, and every substitution is one non-letter mapped to one letter.
   - The file is server-only: it isn't copied to the client, though it is part of the content hash.
7. **Deliver:** one `chat(entity, name, role, text)` to every player within `chat.radius_m` (40 m, `data/progression.json`) of the speaker, **measured in 3D**, the speaker included, in this tick's frame. Each of them also keeps the line (with the tick, and the speaker's session, name and account) in their `heard` ring of the last `reports.chat_lines` (50) lines, in memory only, for a [report](#reports). The candidates are the speaker's watchers from the interest grid, so the radius must fit inside the view: `region.New` refuses a radius over the view radius less a cell's diagonal (64 − 22.6 = 41.4 m). `role` is always `normal` until accounts arrive in M1.

**3D, not 2D:** someone on a cliff 30 m above you and 30 m along is 42 m away and doesn't hear you, even though they're 30 m away on the map. That matches what you see, and caves under hills don't overhear the hill.

**Never logged:** the region doesn't log chat text, or anything about a line except the `Stats` counters (`ChatSent`, `ChatFiltered`, `ChatEmpty`, `ChatMuted`, `ChatRateLimited`, `ChatTooLong`). The only place chat text goes is a player's own report, to the account platform ([Reports](#reports)): the `heard` ring lives on the player's entity and goes when they leave the region, and nothing writes it to a log or our database.

A whole-region "shout" may come later ([open questions](../open-questions.md), S3).

## Saving characters

The code: `server/internal/persist` (the saver, the store interface and an in-memory store for tests) and `server/internal/persist/pgpersist` (Postgres). How the world reaches the database, and why: [ADR 0017](../decisions/0017-world-saves-to-postgres-directly.md).

**What's saved:** the region, the position (whole centimetres, like the protocol), HP, the combat stance and auto-retaliate, XP, the inventory and equipment, the bank, quests, and the Hunting task, Hunt points and streak. HP is stored as null for full ([Combat](#combat) defines maximum HP); a player who leaves while dead is saved at the nearest respawn point with full HP. The stance is `characters.stance` (migration `0006_stance.sql`), null until first saved (attack). XP is saved per skill in `character_skills`, only when some XP changed since the last save, and then every skill's at once ([XP and levels](#xp-and-levels)). Items are one value, `characters.items` ([Items](#items), [ADR 0018](../decisions/0018-item-module-and-saved-items.md)), saved whenever they changed. The bank is another, `characters.bank` (migration `0005_bank.sql`), saved only when it changed, in the same `UPDATE` as the items, so a deposit is never saved half done. **Items on the ground aren't saved**: a restart or a crash loses them ([Ground items](#ground-items)). Quests are `character_quests` (one row per quest started: stage, progress, flags and when it was completed) and `characters.quest_points` (migration `0009_quests.sql`), saved only when something in the player's quests changed, and then every quest of theirs at once ([Quests](#quests)). The Hunting state is four columns of `characters` (migration `0010_hunting.sql`; [Hunting](#hunting)), saved only when it changed. Dev players (`-dev-tickets`) are never saved, and a world with no database runs fine for them.

**Joining** with a join ticket, in the connection's goroutine (never a region's):
1. The world takes the character's **online lease** and loads it, in one transaction that locks every row of the account. It refuses with `kick(already_online)` if any of the account's characters holds an unexpired lease, on any world, so an account has one character online even if the API issued two tickets at once. A character that isn't the ticket's account's, or is deleted, gets `kick(bad_ticket)`; a database error, `kick(unavailable)`.
2. The player joins the region they were saved in, at their saved position snapped onto its navmesh (within 5 m). A new character, a saved region this world doesn't have, or a position off the mesh starts at a `player_spawns` point.
3. Their items and bank are loaded (in the connection's goroutine too). Items saved under an old id move to the new one first ([Item renames](#item-renames)). A character never saved with items (new, or made before M2) gets the starting kit from `data/items.json`, with every top-up. A saved character gets the [starting-kit top-ups](#starting-kit-top-ups) it hasn't had, if it has room. A bank never saved is empty. Saved items or a bank the world can't load exactly as saved (an item no longer in the data, a slot it can't be worn in, two stacks of one item in the bank) refuse the join with `kick(unavailable)` and give the lease back, rather than lose anything; the error is logged.

**Saving:**
- **Periodically:** each player is checked every 60 s from when they joined (`region.Config.SaveEvery`), so saves are spread out, and saved only if their position, HP, stance, auto-retaliate, XP, items, bank, quests or Hunting state changed. A new character is saved at the first check.
- **Straight away** after a bank deposit or withdrawal that moved something ([The bank](#the-bank)), and on finishing a quest ([Quests](#quests)).
- **On leaving the region, for any reason:** logging out, closing the tab, a dropped connection, the idle logout, a kick, too slow, and shutdown. That save is where the player stands, mid-walk included, and it releases the lease.
- **Never on the tick:** the region hands the save to the saver (`persist.Saver.Enqueue`), which never blocks. The saver keeps the newest unsaved state of each character in memory and writes them from its own goroutine, as one transaction per batch. If the database fails, the saves stay queued (a newer save replaces an older one, and a release is never lost) and are tried again every 2 s. `TestTheTickNeverWaitsForTheDatabase` steps a region with 20 players walking and leaving while the database is stuck.
- Every save also records `last_played_at`, which the API shows in the character list.

**The online lease:** `characters.online_world_id`, `lease_until` and `lease_id` (a random token the world picks when it takes the lease).
- A lease lasts 60 s (`persist.LeaseTTL`). The saver renews every lease the world holds every 20 s (`persist.RenewEvery`), and every save extends it too.
- The world saves, renews and releases only by its token, on its own world id. While a world holds a lease, the API refuses `POST /api/join` (`already_online`), renames and deletes for that account.
- **Crash safety:** a crashed world stops renewing, so its characters can log in again within 60 s. When a world starts, it ends every lease still on its own world id (one process per world, so they're left from its crash), and players can log in at once. What a crash loses is any walking since each player's last periodic save.
- **A stalled world:** if a world stops renewing for over 60 s and another world takes a character, the stalled world's saves for it change nothing. When it next renews or saves, it learns the lease is gone and disconnects the player with `kick(already_online)`.

**Not yet:** saving right away on a region transfer (it doesn't exist yet).

## XP and levels

[progression.md](../design/progression.md) has the design. The code: `server/internal/progression` (the XP table from `data/progression.json`), `server/internal/skills` (the skill list and each player's XP) and `server/internal/region/skills.go` (the region's side).

- **XP is stored, levels are worked out from it.** A player's `skills.Set` holds XP per skill (indexed as in `data/skills.json`) and the level each gives. XP is capped at `max_xp` (200,000,000) and levels at `max_level` (100); XP keeps counting past level 100.
- **The region's API for other systems**, all on the tick goroutine:
  - `grantXP(e, skill, amount)` adds XP (gathering and processing in M2, combat in M3, quests later). If it added any, the player gets `xp_gained` (skill, amount added, new total) in this tick's frame, then `level_up` (skill, new level) if the level rose: one per grant, even if it was worth several levels. Nothing is sent for a grant that adds nothing (0, negative, or at the cap). It returns a `skills.Gain` (from and to levels), so a caller can react to a level-up itself.
  - `levelOf(e, "strength")` is the player's level in a skill, for requirements (equipping an item, using a node). `totalLevel(e)` is the sum of every level.
  - `Stats.XPGrants` and `Stats.LevelUps` count them.
- **On joining** the player gets `skills` (every skill's XP, in `data/skills.json` order) straight after `welcome`. The client works levels out with the same curve, for display only.
- **Saving:** a grant marks the player's XP changed; the next periodic save (or leaving) writes every skill's XP. Saved XP for a skill no longer in `data/skills.json` stays in the database but is ignored, and saved XP over `max_xp` loads as `max_xp`.
- **Combat level** is the best of Strength, Ranged and Voodoo, plus Defence, plus Hitpoints ([Combat](#combat)).
- **Hitpoints starts at level 10:** on joining, a player with less Hitpoints XP than level 10's (1,805, from `data/combat.json` `hitpoints.start_level`) is raised to it (`skills.Set.Raise`), and a saved character's XP is marked changed so the raise is saved at the first check. XP never goes down, so it happens once.
- **Tests** (`internal/skills`, `internal/region/skills_test.go`, `internal/content/wiki_test.go`): the curve against the design table, caps, every level from 2 to 100 announced exactly once, saving only when XP changed, and the wiki table being current.

### Dev commands

For trying features before what drives them exists, `cmd/world -dev-commands` lets **dev players** (dev tickets) type commands in chat. A saved character (a real join ticket) can never use them, whatever the flag says, and dev players are never saved, so nothing they do lasts. A command line isn't chat: nobody hears it. Unknown or malformed commands do nothing. Never turn it on in production; it isn't a staff tool (staff actions are checked by rank, [Staff actions](#staff-actions)). With `-dev-tickets` and no `WORLD_TICKET_KEY` it also turns on **dev roles**, so dev players can try the staff tools.

| Command | Does |
|---|---|
| `::xp <skill id or all> <amount>` | Grants XP, for example `::xp lumberjacking 500` |
| `::hp <amount>` | Sets your HP (1 to your maximum), for example `::hp 5` to try dying |
| `::item <item id> [qty]` | Puts items in your inventory (1 by default; one space each for items that don't stack, as far as they fit), through the item ledger as dev items, for example `::item hide_cap` or `::item flint_shot 100` to try gear you can't make yet |
| `::lucky` | The next creature whose loot is yours drops its rarest drop ([Drop tables](#drop-tables)), to see a rare drop without 100 kills |
| `::npc <npc id>` | Puts an NPC of that `data/npcs/` type 1.5 m north of you, facing you, until the world restarts (at most 16 a region), for example `::npc grug` to talk to Grug without walking to his cave ([NPCs and dialogue](#npcs-and-dialogue)) |
| `::quest start <id>` | Starts a quest, if you meet its requirements (dev players never have Premium) |
| `::quest stage <id> <n\|done>` | Moves a quest you've started forward to stage n, or finishes it (with its rewards) |
| `::quest talk <npc> [option]` | Reports that you started talking to an NPC (or picked an option) without a conversation, as dialogue does: talk and bring stages for it move on |
| `::shape <circle\|cone\|line\|ring> [warn ms]` | Casts a test ground shape facing +X near you, landing after the warning (at least `min_warn_ms`) for 10 damage on every player in it, from nobody ([Ground shapes](#ground-shapes)). Try dashing out of it. |

## Shutdown

On SIGTERM (or Ctrl-C), `cmd/world`:
1. Stops accepting connections (`503`).
2. If anyone is playing, sends everyone `system_message(shutdown_warning, 60)` ("The world is restarting in 1 minute") and waits 60 s (`-shutdown-warning`). Players keep playing meanwhile. A second signal skips the rest of the wait. An empty world skips it altogether.
3. Sends every player `kick(shutdown)` and closes them, waiting up to 10 s. Each player leaves their region as their connection closes, which saves them and releases their lease.
4. Stops the regions. A region saves anyone still in it as it stops (`Region.Stop`), for example a connection that didn't close in time.
5. Writes every queued save, retrying for up to 15 s, then exits.

Compose's `stop_grace_period` for the world is 100 s, which covers all of it.

## Idle logout

Open question S4, answered by the owner on 2026-11-24.

- A player who sends **no input for 15 minutes** is logged out, saved where they stand (`data/progression.json` `session.idle_logout_s`).
- **1 minute before** (`session.idle_warning_s`), they get `system_message(idle_warning, 60)`, which the client shows in the chat box.
- **Input** is any intent the client sends: a click to move, a chat line, and later attacks, abilities and item actions. A key press counts when it does something in the game, and so sends an intent; keys that only move the camera don't reach the server. The client's clock-sync pings and the browser's keepalive pongs aren't input, so a background tab is logged out like any idle player. Walking a long path isn't input either, only the click that started it.
- The logout is `kick(idle)`. The region times it in ticks, so tests run 15 minutes of idling in milliseconds.

## Items

The code: `server/internal/item` ([ADR 0018](../decisions/0018-item-module-and-saved-items.md)), and `server/internal/region/items.go` for the intents. The design is in [items-and-bank.md](../design/items-and-bank.md).

- **Item data** is `data/items.json`: each item's id, name, examine text, `stackable`, `tradeable`, right-click `options` (in menu order: `equip`, `use`, `eat`, `drink`, `drop` and `examine`), an optional `equip` block (`slot`, `two_handed`, `requirements` by skill id), an optional `tool` block ([Gathering](#gathering)), an optional `food` block (`heal`, 1–10,000; [Eating](#eating)) and an optional `potion` block (`duration_ms` and `boosts`; [Boosts](#boosts-herbology)), plus `start`, what a new character has. `cmd/dataval` checks it: ids, text lengths, known options, `equip` option ⇔ `equip` block, `eat` option ⇔ `food` block (and food isn't stackable), `drink` option ⇔ `potion` block (not stackable, not also food, 1–4 boosts to known skills, each at most once, `levels` 0–50 and `pct` 0–50 and not both 0, `duration_ms` 1 s to 1 h), known slots, two-handed only in `main_hand`, stackable items only (and always) in `ammo`, requirement skills from `data/skills.json` and levels 1–`max_level`, and a starting kit that fits and needs no levels. The client gets a copy.
- **A player's items** are an `item.Holder`: 30 inventory slots and 11 equipment slots (head, neck, back, body, legs, hands, feet, ring, main hand, off hand, ammo; the protocol's `EquipSlot` numbers). A stackable item has one stack in the inventory, up to 2,147,483,647.
- **Operations**, each all or nothing (it works on a copy and commits it whole):
  - **Move** swaps two inventory slots.
  - **Equip** wears an inventory item if the player has every required level. Whatever has to come off goes into the inventory, the first piece into the slot the item came from: the item already in that slot, both hands' items for a two-handed weapon, or a two-handed weapon for an off-hand item. Ammo of the kind already worn is added to it. No room: refused, nothing changes.
  - **Unequip** puts a worn item into the inventory (joining its stack if it's stackable). No room: refused.
  - **Add** (a source) and **Remove** (a sink) create and destroy items, each with a `Reason` (`start`, `dev`, `gather`, `make`, `eat`, and drops and so on to come).
  - **Make** is a sink and a source at once (cooking, and crafting later): it takes the inputs from the first inventory slots holding them and adds the outputs, the first into the first slot an input emptied, so a cooked fish takes the raw one's place. Missing an input: refused (`ErrMissing`); no room for the outputs once the inputs are gone: refused (`ErrNoRoom`). **HasAll** says whether the inventory (not the equipment) holds a list of stacks.
  - **Fits** says whether an Add would have room, without changing anything (gathering checks it).
- **Skill levels** for requirements come through a small `item.Levels` interface; the region passes the player's real levels ([XP and levels](#xp-and-levels); `entity.levels()` in `region/items.go`).
- **Intents** (rate limit: 10 a second, burst 10, shared): `item_action` names the container, the slot, the item id the client shows there, and the option. The slot must hold that item and the item must offer the option (`equip`, `drop`, `eat`; worn items: `remove`), or it's invalid. `use` never reaches the server on its own: it picks the item for a `station_use`. `item_move` swaps two inventory slots. Invalid ones are dropped and counted (`Stats.ItemInvalid`, `ItemRateLimited`); a fair action against the rules (no room, level too low) gets `item_refused` with the reason (`Stats.ItemRefused`).
- **Dropping** (`item_action` with `drop`) moves the whole stack onto the ground where the player stands ([Ground items](#ground-items)).
- **Examine** never reaches the server: the text is in the client's copy of the item data.
- **What's sent:** straight after `welcome`, `inventory_changed` and `equipment_changed` with every filled slot; after each change, only the slots that changed (an empty `item_id` is an empty slot). What each player wears is in their `entity_enter.worn`, and a change is broadcast as `worn_changed` to everyone who can see them, them included.
- **Dev players** (`-dev-tickets`) start with the starting kit, 500 shells and one of every gathering tool (fishing spears included), to try things with. They're never saved. There's no command to give items, and the staff tools can't either.

## Gathering

The rules are in [skills.md](../design/skills.md#shared-rules-for-gathering-and-processing). The code: `server/internal/gather` (the node data and the numbers worked out from it) and `server/internal/region/gather.go` (node state and each player's gathering).

- **Node data** is `data/nodes/<skill>.json`, one file per gathering skill (named after it), plus Herbology's herb patches: the skill, the right-click `action` ("Chop") and what the `tool` is called ("axe") for the client's wording, and its nodes. A file with no `tool` has nodes gathered **by hand** (Herbology's "Pick"): no tool is needed or looked for, attempts take `attempt_ms` as with a speed-100 tool, and they can't have a `min_tool_tier`. Each node has an id (at most 32 bytes: it travels as `entity_enter.type_id`), name, examine text, `level`, `xp` per success, `attempt_ms`, `chance` (`base_pct` at its level, `per_level_pct` more each level above, up to `max_pct`; two decimals at most), an optional `min_tool_tier`, `gives` (items and quantities, picked by `weight`), `yield` (`min` to `max` successes before it runs out, picked evenly each time it appears) and `respawn_ms`, plus `model` (a greybox `shape`, `colour` and `depleted_colour` for the client). `dataval` checks every field, that the skill is in the gathering or processing group, that the items exist, and that some tool reaches the node's minimum tier. The region file's `resource_nodes` must name known nodes.
- **Tools** are items with a `tool` block in `data/items.json`: `skill`, `tier`, `level` (to use it) and `speed_pct` (100 is a node's `attempt_ms`; 150 takes two thirds as long). A tool can be carried or wielded in the main hand; if it can be wielded, its equip requirement must be the same level. The player uses the best tool they have the level for, from the main hand and the inventory: highest tier, then fastest.
- **Nodes are entities** (`resource_node`) made from the region file's markers when the region starts, so they go through interest management like everything else. Each has its type, how many more successes it gives, and the tick it comes back. `entity_enter` carries the node id as `type_id`; a used-up node's is followed by `node_state(depleted)`.
- **`gather`** (rate limited with `move_to`) must name a node within the click range, or it's invalid (`Stats.GatherInvalid`). It replaces what the player was doing (gathering, or walking up to a bank or an item). The player then [walks up to](#walking-up-to-things) the node like anything else they use (`goalGather`): unless they're already within `interact.reach_m` (2 m, 3D) of it, they walk to a point `gathering.stand_m` (1.2 m, in `data/progression.json`) from the node on their side of it, and start when the walk ends in reach, or get `gather_message(cant_reach)`.
- **Starting:** in reach, if the checks below pass, with `gather_started` to everyone who sees the player. It names the tool the checks picked (`tool_id`, "" by hand), so everyone sees the one actually used; each attempt picks again, and a different tool is sent in a new `gather_started` (a test proves the id is the tool whose speed the attempts use).
- **Each tick, after movement:** used-up nodes that are due come back (with a new yield) and everyone who sees them gets `node_state`; players whose attempt is due make it.
- **Checks**, at the start and before every attempt: the node isn't used up, the player has the node's level, has a usable tool of a high enough tier (unless it's picked by hand), and has room for something it gives. A failure ends gathering with `gather_message` saying which.
- **An attempt** takes `attempt_ms × 100 / speed_pct` (rounded to ticks, at least one) with the tool in use when it starts. It succeeds if a roll in 10,000 is under the chance at the player's level. A success picks what it gives by weight, adds it through the item module (`ReasonGather`), sends the changed slots, grants the node's XP through `grantXP`, and counts down the node. The last success uses the node up: everyone who sees it gets `node_state(depleted)`, and everyone gathering from it stops with `gather_message(depleted)`. A full inventory after a success stops the player with `inventory_full`.
- **Stopping:** a `move_to`, another `gather`, an `item_action`, a bank intent or `ground_take` stops gathering quietly (`gather_stopped` to everyone who sees the player); `item_move` doesn't. So a player can chop until full, deposit everything at a bank, and click the tree again.
- **Randomness** is the region's own generator (`math/rand/v2` PCG), seeded from `Config.Seed`, or at random if it's 0. Tests set the seed, so their rolls repeat.
- **Node state isn't saved:** a restarted world starts with every node available.
- **Tests** (`internal/gather`, `internal/region/gather_test.go`, `internal/content`): the chance at every level, attempt ticks for each tool speed, weighted picks, tool choice; through `region.Step()` on the greybox's real nodes, walking up and attempts landing exactly every `AttemptTicks`, a better tool being faster only at its level, the success rate at two levels against the data's chance, nodes running out within their yield and coming back exactly `RespawnTicks` later for everyone, a full inventory, every refusal, stopping, invalid intents, levelling up, and newcomers seeing someone gathering; and the data checks.

## Combat

The rules are in [combat.md](../design/combat.md) and [death.md](../design/death.md). The code: `server/internal/combat` (the rules from `data/combat.json`, the creature types from `data/creatures/`, and the formulas, with no state and no randomness of its own) and `server/internal/region/combat.go` and `creature.go`.

- **Data:** `data/combat.json` is **server-only** (it isn't copied to the client, though it's in the content hash): start level and HP per Hitpoints level, melee range, ranged shot recovery (`ranged.recover_pct`, `pile_m`) and Voodoo's (`voodoo.recover_pct`, 0), bare hands, the accuracy and max hit formulas' offsets, XP per damage and the Hitpoints share, the respawn and body times. `data/creatures/<id>.json` is one creature each; the client gets only `creatures.json`, generated by `dataval -emit-client` with each creature's id, name, examine text, combat level and look ([content-pipeline.md](content-pipeline.md#content-data-data)). Weapons and bonuses are in `data/items.json`'s `equip` blocks (`weapon`: style, `attack_speed_ms`, and for a ranged or voodoo weapon `range_m` and `ammo_tier`; `bonuses`: accuracy, strength and defence by class), and ammo in its `ammo` block (`class` and `tier`), which the client may see.
- **HP:** every player and creature has `hp` and `maxHP`. A player's maximum is Hitpoints level × `hp_per_level`; a Hitpoints level-up raises the maximum and HP by the same amount. Everyone who can see an entity gets its HP as a 0–255 fraction (`entity_enter.hp`, `hit`, `hp_changed`); the player gets their exact HP (`own_hp`) after joining and on every change.
- **`heal(e, amount)`** gives up to `amount` HP, never past the maximum, and returns what it gave (0 for the dead or full). Food calls it. It sends `hp_changed` and, to a player, `own_hp`.
- **Creatures** are entities of kind `creature` made from the region file's spawns (`spawnSites`, `spawnCreatures`), each at a random point within its spawn's wander radius, at full HP. Their AI (`think`), each tick before combat:
  - **Wandering:** standing, when its wander time comes (picked evenly between `wander.min_ms` and `max_ms`), it walks at walk speed to a random point within the wander radius of its spawn, in a straight line on the navmesh (a raycast from home, so it never paths round a river).
  - **Fighting:** passive creatures only fight back. Hit (even for 0) while not fighting, it targets its attacker at run speed. An **aggressive** one (`aggressive_m` above 0; so far only the Raptor matriarch) also targets the nearest living player within that distance (3D) whenever it isn't fighting or going home (`Stats.Aggro`). Once it's further than `leash_m` from its spawn (3D) it gives up (`Stats.Leashed`), and so it does if its target dies, leaves or can't be reached.
  - **Going home:** it walks back at walk speed and, standing within `homeSlackM` (0.5 m) of home, heals to full (`hp_changed`) and forgets who hurt it; stopped further away (by a root, say), it walks on first. Hit on the way, it fights back again.
  - **Knocked back or rooted** (M5, [Abilities](#abilities)): while a knockback's `lunge` is moving it (`lungeUntil`) it does nothing else. While rooted (`rootUntil`) it stands still: it still swings at a target in reach, and the leash check still runs, but it neither chases nor walks home until the root ends.
- **Attacking** (`attack`, rate limited with `move_to`): the target must be a creature within click range (players can't fight each other), otherwise invalid (`Stats.AttackInvalid`); a dead one gets `combat_message(already_dead)`. It replaces gathering and walking up to something. A `move_to`, `gather`, a bank intent or `ground_take` stops attacking; item actions don't.
- **Pursuing** (`pursue`, players and creatures alike): within reach (melee range, 1.5 m, 3D; or a ranged weapon's range with line of sight: [Ranged](#ranged)) it stops and swings whenever `nextSwing` is due; otherwise it paths to the target, repathing at most every 4 ticks and only if the target moved more than 1 m. No path ends the fight (a player gets `combat_message(cant_reach)`). `nextSwing` is kept across targets, so switching doesn't swing sooner.
- **A swing:** the attacker's style, attack ticks, level, accuracy and max hit (a player: their main-hand weapon or bare hands, the style's skill (`attackSkill`: Strength for melee, Ranged for ranged, Voodoo for voodoo), and their worn bonuses for the style's class; a creature: its data), against the defender's Defence and defence bonus for that class. `combat.HitChance` of the two rolls against the region's seeded generator, then damage evenly from 0 to the max hit. Damage never takes HP below 0. Everyone who can see the target gets `hit(target, source, amount, hp)`. The code: `swing` (100%) is `swingPct`, which fires ammo, restarts `nextSwing` and calls `strike`; `strike(a, t, stats, pct)` rolls one hit with the given stats and scales the damage by `pct` (rounded), which Blast uses for its target and splash.
- **XP:** each point of damage a player deals gives `xp.per_damage` (4) to their weapon's skill (Strength, Ranged with a slingshot or Voodoo with a staff) in the Attack stance or Defence in the Defend stance, scaled by the creature's `xp_pct`, through `grantXP`; Hitpoints gets a third on top, with the remainder carried in the player (`hpXPRemainder`) so nothing is lost to rounding. The combat level is worked out again after, and if it changed everyone who can see the player gets `combat_level`.
- **Death:** HP 0 sends `died` to everyone who can see the entity; it stops walking, and everyone attacking it loses interest (creatures go home).
  - A **creature** rolls its drop table for the player who did the most damage (by key) ([Drop tables](#drop-tables)), its body lies there for `death.corpse_ms`, then it's removed (`entity_leave`) and comes back at its spawn `respawn_ms` after it died (a new entity).
  - A **player** stops gathering, closes their bank and drops their walk-up goal. While dead, every intent but `chat_say` and `set_stance` is ignored (not invalid). After `death.respawn_ms` they're at the nearest `RespawnPoint` (3D; the player spawn if the region has none) with full HP: `respawned(entity, tick, position)` to everyone who could see them, and `entity_enter` from interest to anyone who can see only the new place. Nothing else changes: items, equipment, XP and the bank are untouched.
- **Stances:** `set_stance` (rate limited with the item intents) sets the stance; the player gets `stance_changed`, also straight after joining. It's saved.
- **Regeneration** (`regen`, in the timers step): a living player below full HP gets `regen.hp` through `heal` whenever their `regenAt` tick comes, and the next is `regen.every_ms` later. Every swing (`swing`, hit or miss) pushes the attacker's and the defender's `regenAt` to `regen.after_combat_ms` ahead; joining and respawning set it `every_ms` ahead. `Stats.Regens` counts them.
- **Auto-retaliate:** when a player is attacked with auto-retaliate on, alive and idle (`entity.idle`: not walking or about to, no target, not gathering, not making something or choosing what to make, no walk-up goal, bank closed), they target the attacker (`Stats.Retaliations`) and fight as if they'd clicked it. `set_auto_retaliate` (rate limited with the item intents) sets it, and the player gets `auto_retaliate_changed`, also straight after joining. It's saved as `characters.auto_retaliate` (migration `0007_auto_retaliate.sql`; null is on). The dead can change it.
- **Tests** (`internal/combat`, `internal/region/combat_test.go`): the hit chance, rolls and max hits; seeded rolls landing at the predicted rate with damage spread evenly; the XP split with nothing lost; combat level (12, 125 and 300) and the raptor's level; through `region.Step()` on the greybox's real raptors: wandering within the radius at walk speed, killing one with the bone club (swings exactly every 48 ticks, XP for both stances, the bones drop, the body going after exactly `CorpseTicks` and the raptor back after exactly `RespawnTicks`), fighting back, leashing within a tick of the leash and healing at home, death and respawn at the respawn point after exactly `RespawnTicks` with nothing lost, leaving while dead, `heal`, invalid attacks, the stance being saved and loaded, the Hitpoints raise being saved once, and `::hp`; and in `regen_test.go`, regeneration exactly every `RegenTicks` up to full, held off for exactly `RegenAfterTicks` after an attack either way, none while dead, retaliating when idle (and not when off, already fighting, cooking, or otherwise busy), and the setting being saved and loaded.
- **Protoceratops tests** (`internal/region/protoceratops_test.go`, through `region.Step()` on the greybox's real herd): four spawn at one home, level 8 and slower and tougher than the raptor in their data, grazing within their radius at walk speed; only the one you hit fights back (the rest of the herd never takes a target), swinging exactly every `AttackTicks`, chasing at its run speed, giving up within a tick of its leash and healing at home; every kill drops bones and a hide, plus at most one item from its table, and none is rare; and a killed one is back after exactly 40 s.

## Abilities

The rules are in [combat.md](../design/combat.md#abilities-keys-14). The code: `server/internal/ability` (the catalog from `data/abilities.json`, checked at load, with no state) and `server/internal/region/ability.go`.

- **Data:** `data/abilities.json` (client-safe: the client shows the names and descriptions) has one entry per ability: its key, name, description, `cooldown_ms` and exactly one kind block (`dash`, `leap`, `knockback`, `bind`, `brace`, `bleed` or `blast`), plus `ground_shapes.min_warn_ms`. Times become ticks at load. The loader refuses a kind on the wrong key, a key-2 ability without a weapon class (or any other key with one), a key-2 kind for the wrong class (leap is melee, knockback ranged, bind voodoo), a leap that doesn't reach past melee range, and bad numbers (a knockback up to 10 m, a blast up to 500% and 10 m). `items.json` ties them in: `weapon.special` names a key-4 ability, and `equip.modifiers` lists `{ability, stat, value}` (`cooldown_pct`; `distance_pct` for dash, leap and knockback; `duration_pct` for brace and bind; `damage_pct` for bleed and blast; `radius_pct` for blast; −75 to +300, only where the stat applies to that ability, at most 4 an item, none twice).
- **What's on each key** is worked out from the player's gear every time (`abilityOn`): 1 is Dash and 3 is Brace for everyone; 2 is `Catalog.Utility[class]` for the main-hand weapon's class (bare hands are melee: Leap; ranged: the knockback shot; voodoo: Bind); 4 is the main-hand weapon's special, if any. The player gets `abilities` (each key's ability id, `ready_tick`, cooldown with modifiers, and whether the special is armed) after joining, whenever their equipment changes, and after every use.
- **`use_ability(key, target, position)`** is rate-limited with `move_to`. A key outside 1–4 is invalid (`Stats.AbilityInvalid`). Otherwise a refusal costs nothing and says why in `ability_message(note)` (`Stats.AbilityRefused`): `cooling_down`, `none` (nothing on that key), `no_target`, `too_far`, `too_close`, `blocked` (a wall in the way, or no line of sight) or `busy` (mid-lunge or eating). A use sets that key's `ready_tick` (each key has its own cooldown; none is shared, none is saved) and sends `ability_used(entity, ability, until_tick)` to everyone who can see the player.
- **Dash** goes from where the player is this tick towards `position`, up to `distance_m` (with `distance_pct`), clamped by a navmesh raycast to `wallGap` (0.1 m) short of a wall, and refused (`blocked`) if that's under 0.5 m. It interrupts like a click (no target, no gathering or making), then `lunge`s: a straight two-waypoint `path_started` at its own speed, taking `duration_ms`. Damage does nothing for `invulnerable_ms` from that tick (`mitigate`, `Stats.Dodged`).
- **Leap** (melee utility) targets `target`, or the creature being attacked. It must be a living creature within `range_m` and further than melee range. It lands `land_m` from it on the straight line towards the player (raycast as for a dash; `blocked` unless the landing is within melee range of it), targets it and `lunge`s; pursuit waits until it lands (`lungeUntil`).
- **Brace** sets `braceUntil` (with `duration_pct`): damage taken is cut to `damage_taken_pct`, rounded down.
- **Bleed** (a weapon special) arms on the creature being attacked (`no_target` if none). It strikes in `pursue` as soon as the player is in range, not lunging and not in the eating delay, in place of the next swing: the key's cooldown starts, a normal swing is rolled (restarting the swing timer), and whatever it rolls, the target bleeds `hits` times every `every_ms` for `max_hit_pct` of the player's max hit (with `damage_pct`, at least 1), each through `damage`, so it gives XP as normal hits do (`Stats.BleedHits`). Pressing 4 again, a new target or death disarms it. Death and a creature healing at home stop a bleed.
- **Knockback shot and Bind** (ranged and voodoo utility, `strikeNow`): an immediate attack on `target`, or the creature being attacked. It must be alive (`no_target`), the player not lunging or eating (`busy`), within the weapon's reach (`too_far`) and in sight (`blocked`), and ammo must be ready (`ammoReady` sends its own `ranged_message`; the key isn't used). Then it interrupts like an `attack`, targets the creature, stops walking and `swing`s at once (restarting `nextSwing`), and starts the cooldown. Hit or miss, if the creature is still alive:
  - **knockback** (`knockBack`, `Stats.KnockedBack`) moves it `distance_m` (with `distance_pct`) straight away from the player, clamped by `straightTo` on the navmesh, as a `lunge` over `duration_ms`, and drops its pending repath;
  - **bind** (`bind`, `Stats.Bound`) sets the creature's `rootUntil` (`duration_ms` with `duration_pct`; a new bind restarts it), stops it if it's walking, and sends `rooted(entity, until_tick)` to everyone who can see it. Death clears it.
  Normal leash rules apply to both; no creature is immune.
- **Blast** (a weapon special, the Raptor's eye staff) arms like Bleed and goes off in `pursue` in place of the next cast, once the target is in reach and in sight and ammo is ready (`trySpecial`). `blast` takes the player's attack stats first (the last charm may be used up by the cast), collects every other living creature within `radius_m` (with `radius_pct`, 3D) of the target into `blastBuf`, sends `blast(source, target, radius cm)` to everyone who can see the target, casts at the target with `swingPct(target_pct)` (one charm), then `strike`s each one caught at `splash_pct` (`Stats.BlastSplashes`), each with its own accuracy and damage roll; each one hit fights back. Both percentages take `damage_pct`.
- **Tests** (`internal/ability`, `internal/content`, `internal/region/ability_test.go`, through `region.Step()` on the greybox): the keys with each weapon; a dash's distance, direction, timing and wall stop; brace halving a raptor's hits for exactly its ticks; the leap's ranges, landing and pursuit; bleed's strike in place of a swing, its three hits on a miss, its cooldown and disarming; gear modifiers changing cooldowns, distance and duration from test data; with a slingshot, key 2 the knockback shot and key 4 empty, Brace not interrupting the shots, and attacking again after a Dash firing again; and each loader refusal. `internal/region/voodoo_test.go`: the knockback's 3 m push (and a creature knocked past its leash going home), bind holding a creature for exactly its ticks while it still bites, then walking home when free, the key-2 refusals at range and out of sight, and Blast's splash: only creatures inside the radius, each rolled, one charm used, the cooldown and the `blast` message. `internal/region/voodoo_boss_test.go`, on the greybox's Raptor matriarch: a bind holding her in place with her pounce waiting (and the second of a double pounce) while she still tail-sweeps and bites; a knockback pushing her 3 m while her sweep still lands where it was drawn; Blast splashing a called raptor within 2 m and not one further off; and her Raptor's eye, picked up from her drop, made into the staff at the knapping stone.

## Ground shapes

How an attack on an area is shown and landed ([combat.md](../design/combat.md#creatures-and-boss-mechanics)). The code: `server/internal/shape` (the geometry, no state) and `server/internal/region/shapes.go`.

- **A shape** is a circle (radius), cone (radius and angle, 10–360°), line (length and width, starting at the origin) or ring (inner and outer radius), with an origin and a facing (radians from +X towards +Z). Sizes are at most 60 m. A point is inside if it's inside the shape flat on the ground and within 2 m above or below the origin.
- **`castShape(from, by, attack, shape, warn, damage)`** refuses an invalid shape or a warning under `min_warn_ms` (in ticks, rounded up). Otherwise everyone who can see `from` gets `ground_shape(id, kind, origin, facing, sizes in cm, land_tick, source, attack)` at once (`source` is `by`, the boss, and `attack` its attack id; a dev player's test shape has neither) (`Stats.ShapesCast`). Players who come into view while it's showing aren't told about it.
- **Landing:** at the start of the fight step on `land_tick`, after movement, every living player inside it is hit for `damage` through `damage`, so a dash's invulnerability and a brace count (`Stats.ShapesLanded`, `Stats.ShapeHits`). The hit comes from `by` if it's still there and alive, and otherwise from nobody (no XP, nobody to retaliate against).
- **Bosses** cast them ([Bosses](#bosses)); dev players also have `::shape` ([Dev commands](#dev-commands)).
- **Tests** (`internal/shape`, `internal/region/ability_test.go`): each kind's geometry and edges; a shape refused under the minimum warning, and landing on exactly its tick on everyone inside it and nobody outside; standing still, dashing out early or at the last moment, dashing too late to get out but still unhittable as it lands (or on the landing tick itself), and dashing too early to be unhittable while still inside; every kind through `::shape` (a longer warning is kept, a shorter one raised to the minimum, the ring's middle is safe), and the command refused for saved characters.

## Bosses

The rules are in [combat.md](../design/combat.md#the-raptor-matriarch-owner-2026-12-03). The code: `server/internal/combat/boss.go` (the `boss` block of a creature file, checked at load) and `server/internal/region/boss.go`. The Raptor matriarch is the first.

- **Ground attacks** (`bossThink`, from `think` after the leash check, while it has a target): when a fight starts (`engaged`), each attack is first due `first_ms` later. While nothing it cast is still showing (`busyUntil`), it casts the first due attack whose target is in `range_m` (`bossCast`), and that attack is next due `every_ms` later; one that's due but out of range waits. A cast is a `castShape` from the boss (so hits come from it) with the attack's fixed damage and `warn_ms` (`Stats.BossAttacks`). At the target, the shape goes where the target is this tick; with `leap`, the boss `lunge`s there over the warning (stopped short of a wall, where the shape then goes) and lands as it lands. Round itself, it stops where it is. Until the shape lands, `pursue` leaves it alone: no walking and no bites.
- **Repeats:** an attack cast at or below its `repeat.below_hp_pct` is cast `times` times in all, `gap_ms` apart, before anything else. A repeat that can't be cast (out of range) is dropped.
- **What you see is what lands** (owner, 2026-12-03): a shape stays where it was drawn even if the boss is moved (the Voodoo knockback). A rooted boss can't leap (`bossMayLeap`: not before its `rootUntil`), so a due pounce, or the next of a repeat, waits until the root ends; it still bites and casts round itself. Called creatures are bound and knocked back like any other, and a Blast on the boss splashes those within its radius.
- **The call:** once a fight, when its HP first falls to `call.below_hp_pct` or below, everyone who can see it gets `creature_call(entity)` (`Stats.BossCalls`) and `count` creatures are queued (`dueSummons`) beside it, `summonSideM` (2.5 m) to its left and right. They appear in the spawn step (`spawnSummons`) at run speed, with the boss as their `leader` and its spawn site as their home, unless it has no fight by then (`Stats.Summoned`). On their first think they target the boss's target (and its next one, if theirs dies).
- **Called creatures** (`summonThink`): as soon as their leader is gone, dead, or has no target (it gave up and went home, or its target died or left), they're removed (`entity_leave`, `Stats.SummonsGone`). They never leash on their own, drop nothing, give normal XP, and never respawn: a dead one's body goes and that's all.
- **Resetting:** giving up (`goHome`) clears the fight's timers and any repeat, so the next fight starts its attacks from `first_ms` again; healing at home also lets it call again.
- **Tests** (`internal/content`: each refusal of a bad boss block; `internal/region/boss_test.go`, through `region.Step()` on the greybox's real lair): her numbers, home, attacks (the heavier sweep shown longer) and the ramp-top camp as the nearest respawn point; aggression at 6 m and none at 11 m; the pounce (a circle where the player stands, shown exactly 1 s, her leaping onto its middle, no bites while it shows, 20 for standing in it, nothing for dashing out); the sweep (a ring round her shown exactly 1.4 s: 30 standing, 15 bracing, and a dash from melee range always clears it); one pounce above half HP and two 1.2 s apart at half; the call at exactly half, once a fight, two raptors beside her fighting her target, a killed one dropping nothing and not respawning, the rest gone the tick after she gives up, and a new call after she heals at home; her death removing her pack, her drops (3 bones and 25–50 shells always) and her respawn after exactly 2 minutes; the Raptor's eye as her rare drop (announced and audited); dying in the lair waking at the ramp top; and the M5 acceptance flow: a player in tier-20 gear (Strength 20, Defence 15, Hitpoints 20, a Stone club and hide armour, Coelacanths) beats her by dashing out of everything she shows (walking out when Dash is still waiting), with no shape landing on them.

## Ranged

The rules are in [combat.md](../design/combat.md#ranged-owner-2026-12-03) and, for Voodoo, which works the same way, [combat.md](../design/combat.md#voodoo-owner-2026-12-03). The code: `server/internal/region/ranged.go`, with the items in `server/internal/item` (`Weapon.RangeM`, `Weapon.AmmoTier`, `Weapon.FiresAmmo` and `Weapon.Uses`, `Def.Ammo` with its `Class` and `Tier`, `Holder.FireAmmo`, and `Holder.Take` putting matching ammo back in the ammo slot).

- **Reach** (`reach`): a player wielding a weapon that fires ammo (style `ranged`, or `voodoo` for a staff) reaches `weapon.range_m` (3D) and needs **line of sight** (`lineOfSight`: `navmesh.Mesh.Raycast` from the attacker to the target isn't blocked by an edge of the mesh). Out of reach or sight, `pursue` walks towards the target as for melee and stops as soon as both hold. Creatures are melee only.
- **Ammo** (`ammoReady`): the weapon needs ammo worn in the ammo slot of its own class (`ammo.class`: shot is `ranged`, charm stones `voodoo`) whose `ammo.tier` is at most the weapon's `ammo_tier`. If not, the player gets `ranged_message` (`no_ammo`, `wrong_ammo` or `ammo_too_strong`, with the ammo's id), stops attacking and doesn't walk (`Stats.NoAmmo`, `Stats.WrongAmmo`, `Stats.AmmoTooStrong`). It's checked when `attack` arrives and before every shot, so running out mid-fight stops the fight.
- **Firing** (`loose`): each swing takes one ammo out of the ammo slot (`Holder.FireAmmo`; the region then holds it, like a dropped stack), sends the shooter their changed equipment slot (and `worn_changed` to everyone only when the last one goes), and sends `projectile(source, target, item_id)` to everyone who can see the shooter, before the swing's `hit` (`Stats.ShotsFired`).
- **Landing** (`landShot`, after the swing's damage, even if it killed): the ammo class's recovery (`combat.Rules.RecoverPct[class]`: `ranged.recover_pct`, 40, or `voodoo.recover_pct`, 0) in 100 land at the target's position as the shooter's ground item (`Stats.ShotsRecovered`), the rest are destroyed (`item.Despawn`, reason `fired`). A recovered shot joins the shooter's pile of the same ammo within `ranged.pile_m` (1 m, XZ, in the target's grid cell) if there is one, which then lasts the ground item time again, and the owner gets `ground_item` again with the new quantity (the client replaces the old one); otherwise it's a new ground item. Nothing is created: the ledger sees only the shots used up.
- **Picking up** your worn kind of ammo puts it back in the ammo slot (`Holder.Take`); anything else goes in the inventory.
- **Firing abilities** (the knockback shot, Bind and Blast) check `ammoReady` and go through `swing`/`swingPct`, so they fire, land and recover ammo exactly as an ordinary attack does ([Abilities](#abilities)).
- **Tests** (`internal/region/ranged_test.go`, through `region.Step()`): killing a greybox raptor with the starting slingshot from 8 m without walking, one shot every 48 ticks, each from within range and in sight, one ammo per shot, Ranged XP for the damage and none to Strength, the recovered shot on the ground for the shooter and nothing lost (the ledger balances), and a pile going back into the ammo slot; recovered shot joining a nearby pile of the same kind (and restarting its time) but not another kind or a far one, and no recovery at 0%; no shot and shot too good for the slingshot refused with the right `ranged_message` and no walking, flint shot needing Ranged 20 to wear, and running out mid-fight; and on a small U-shaped mesh, a raptor 6 m away across a wall: the player walks round and fires only once they can see it. `internal/item`: firing and picking up (`TestFireAmmoAndPickItBackUp`) and the refused item files. `internal/region/voodoo_test.go` (Voodoo): killing a raptor with the starting staff and bone charm stones, one charm a cast and none recovered, Voodoo XP and none to Ranged; the max hits at levels 1 and 50; and the ammo rules (no charms, shot in a staff, charms in a slingshot, a charm too good for the staff).

## Drop tables

Design: [items-and-bank.md](../design/items-and-bank.md#drops-and-ground-items). The tables: [content-pipeline.md](content-pipeline.md#drop-tables) and [ADR 0020](../decisions/0020-drop-tables-and-rare-drop-audit.md). The code: `server/internal/drops` (the tables and rolling, with no state and no randomness of its own) and `server/internal/region/drops.go`.

- **Rolling:** when a creature dies, `dropLoot` rolls its table (`drops.Table.Roll`) with the region's seeded generator, on the tick it dies: the `always` entries, then `rolls` picks, each quantity picked evenly in its range. Every drop goes through `Region.loot` ([Ground items](#ground-items)), so it's made by `item.Spawn` (reason `loot`) for the player who did the most damage, seen only by them for 120 s. A creature with no table drops nothing.
- **Rare drops** (once in 100 kills or rarer, worked out from the table) are counted in `Stats.RareDrops` and:
  - **announced:** the killer, if they're still in the region, gets `rare_drop(item_id, qty)`, and the client says "Rare drop: Razor-sharp tooth!" in the chat box;
  - **audited**, for a saved character: the region hands a `persist.RareDrop` (character, item, quantity, creature, region) to `Config.RareDrops`, the world's `persist.Saver`, which never blocks. The saver stamps the time with the world's clock and writes queued rows to `rare_drops` (migration `0008_rare_drops.sql`) from its own goroutine after each batch of saves, in order, keeping them through a failed write and writing what's left at shutdown. At most `persist.MaxRareQueue` (10,000) wait; past that a row is logged and dropped. `udg_world` may only insert into the table. A row for a character deleted since is skipped, and deleting an account deletes its rows. Dev players are never saved, so they leave no rows (they still get the announcement).
- **Dev aid:** `::lucky` ([Dev commands](#dev-commands)) makes the dev player's next kill roll its table's rarest entry on every roll (`RollRare`).
- **Tests:** `internal/drops`: the raptor's tooth is its only rare entry, at exactly 1 in 100; picks follow the weights over every roll; **100,000 seeded kills** land every entry, the rare tooth included, within 5 standard deviations of its rate, with every quantity in range seen; the same seed gives the same drops; rare counts every roll. `internal/content`: each refusal above. `internal/region/drops_test.go`, through `region.Step()` on the greybox's raptors: a rare drop lands with the bones, is announced only to its owner, is audited once with the right fields and goes through the ledger as loot; a killer who left is still audited; `::lucky` works only for dev players with dev commands on, and dev players aren't audited. `internal/persist`: rows stamped, in order and kept through a failure, `RecordRareDrop` never waiting on a stuck database, and the store contract (rows written, missing characters skipped, deleted with the account), against Postgres in the slow lane, where `TestTheWorldRoleIsRestricted` also checks `udg_world` can't read, change, delete or set the id of a row.

## Hunting

Design: [skills.md](../design/skills.md#hunting-in-m6-owner-2026-12-04). The data: [content-pipeline.md](content-pipeline.md#hunting-tasks). The code: `server/internal/hunting` (the catalog and a player's task state, with no randomness of its own) and `server/internal/region/hunting.go`.

- **A player's state** is `hunting.Task`: the task's creature and kills left (none: `""` and 0), their Hunt points, and their streak (tasks finished in a row without a skip). It's sent to them as `hunt_state` straight after `abilities` when they join, and whenever it changes.
- **The Hunting API** (all on the tick goroutine, each returning a `huntResult`: a `HuntNote`, the creature and an amount):
  - `huntAssign(e)` gives one task, picked evenly with the region's seeded random numbers from the `data/hunting.json` entries whose Hunting and combat levels (the C2 formula) the player has, with a kill count picked evenly in the entry's range: `assigned` (creature, kills). A player with a task gets `has_task` (creature, kills left) and keeps it; nothing to qualify for is `none_eligible`.
  - `huntCheck(e)`: `has_task` (creature, kills left) or `no_task`.
  - `huntSkip(e)`: `skipped` (creature, the cost) takes `skip_cost` points and resets the streak; refused as `no_task`, or `skip_too_few_points` (the cost), changing nothing.
  - `huntTell` sends a result as `hunt_message`. Only what happens outside a conversation is sent that way now (a finished task, a creature you're too low to hurt, a refused skip action); the other notes stay in the protocol, but Krag words those results in his own lines.
- **Hunt Master Krag** (`data/npcs/krag.json`, `data/dialogue/krag.json`) is the only way to get a task. He's an `NpcMarker` (`HuntMasterKrag`) by the spawn camp fire in the greybox, facing the player spawn. `registerHuntingHooks` (in `New`, before `checkDialogueHooks`, only with Hunting data) gives dialogue Hunting's hooks, adding them to copies of `Config.Hooks`' maps and keeping any name the config already has (tests):

  | Kind | Name | Is |
  |---|---|---|
  | Check | `hunting_has_task` | The player has a task |
  | Check | `hunting_can_skip` | The player has a task and at least `skip_cost` points |
  | Action | `hunting_assign` | `huntAssign`. Never refuses: with a task or nothing to qualify for it changes nothing, and the dialogue checks `hunting_has_task` after it to say which |
  | Action | `hunting_skip` | `huntSkip`. `CanDo` refuses unless `hunting_can_skip` holds, sending `hunt_message(skip_too_few_points)` or `(no_task)` |
  | Text | `{hunting_creature}` | The task's creature's name ("Small raptor"; "" without a task) |
  | Text | `{hunting_kills_left}`, `{hunting_points}`, `{hunting_streak}` | The kills left (0 without a task), Hunt points and streak |
  | Text | `{hunting_skip_cost}` | `skip_cost` from `data/hunting.json` |

  His dialogue opens on one of two menus by `hunting_has_task`, each with "Give me a task.", "How many are left?", "What is Hunting?" and "Goodbye." (4 is the most options a line can have). With a task, "Give me a task." reminds you and "How many are left?" counts; both then offer the skip, whose confirmation states the cost and your points. Its "Yes, skip it." comes in two versions by `hunting_can_skip`: one runs `hunting_skip`, the other is Krag refusing.
- **Kills** are counted in `die`, beside `dropLoot`, for the owner of the drops (the player who did the most damage), if they're still in the region: a kill of their task's creature gives Hunting XP equal to its max HP (`grantXP`, so `xp_gained` as usual, on top of combat XP) and counts down the task. The last one clears it, adds one to the streak and gives `per_task` points, or `streak_task` when the streak reaches a multiple of `streak_every`, with `hunt_message(completed)`. Creatures a boss calls drop nothing, so they don't count either.
- **Creatures that need a Hunting level** (`hunting_level` in a creature file, `combat.Creature.HuntingLevel`): below it, a player's attack, leap or key-2 strike on one is refused before anything starts with `hunt_message(level_too_low)` (creature, level), auto-retaliate doesn't fight back against one, and any other damage from that player (a Blast splash, a bleed) does nothing. No real creature needs one yet; the tests give a copy of the raptor one.
- **Saving:** `characters.hunt_creature` and `hunt_kills_left` (both null for no task), `hunt_points` and `hunt_streak` (the Hunting migration, `*_hunting.sql`; points null until first saved: none). `persist.Save.Hunting` is set only when the state changed since the last save; `udg_world` reads and writes just those columns. On joining, a saved task whose creature `data/hunting.json` no longer names is dropped, keeping the points and streak. Dev players start with nothing and are never saved.
- **Metrics:** `Stats.HuntTasksGiven`, `HuntTasksDone`, `HuntTasksSkipped`, `HuntKills` and `HuntGated`.
- **Tests:** `internal/hunting`: assignment by Hunting and combat level, evenly and over the whole kill range, one task at a time; kills, points and the 10th-task bonus; skips; the file's checks. `internal/content`: each refusal above. `internal/region/hunting_test.go`, through `region.Step()` on the greybox's creatures: assignment by level; Hunting XP only for the task's creature and only for the drop owner; finishing, points and the 10th task; skips and refused skips; the level gate on attacks, leaps, other damage and auto-retaliate; loading, sending and saving only on a change. `internal/region/krag_test.go`, through real conversations with Krag as exported and his real dialogue: he's by the spawn; getting a task, being reminded (unchanged), counting down after a kill, finishing it for points and getting another; skipping refused with too few points, "No.", and a skip for 30 with the streak reset and a new task; the skip action refusing on its own; "What is Hunting?" and goodbye; nothing to give; and the config's own hooks kept. `internal/persist`: the store contract saves, keeps and loads the state (against Postgres in the slow lane).

## Starting-kit top-ups

Items added to the starting kit after characters were already being made are versioned top-ups ([items-and-bank.md](../design/items-and-bank.md#inventory)): `data/items.json` `start.top_ups`, each `{"version": N, "inventory": [...]}`, numbered from 1 with no gaps. `item.Catalog.Start()` includes every top-up, so a new character has them all and is at the latest version. A holder remembers the version it has had (`Holder.Kit()`), saved in `characters.items` as `"kit": N` (left out for 0), so no migration is needed and the version can't disagree with the items.

On joining with a join ticket, after loading the items, `item.Catalog.TopUp` adds each later top-up in order, each all or nothing (reason `start`), and stops at the first that doesn't fit; that one is tried again at the next join. The region sends `kit_added` with the item ids after the player's items, and the change is saved at the first periodic check. `dataval` checks the versions, the items, and that the base kit plus every top-up fits. Top-up 1 is the Bone club, 2 the Wooden fishing spear 3 (M5) the Fern slingshot with 50 stone shot, and 4 (M5) the Fern staff with 50 bone charm stones. Tests: `TestStartingKitTopUps` (`internal/item`), `TestAnOlderCharacterGetsTheKitTopUpOnce` (`internal/world`).

## Item renames

An item can move to a new id without a migration ([ADR 0021](../decisions/0021-item-renames-on-load.md)). `data/items.json` `renames` is a list of `{"version": N, "items": {"old_id": "new_id"}}`, numbered from 1. The saved items and the saved bank each carry `"ids": N`, the rename version they were written at (left out for 0).
- `item.Catalog.Load` and `LoadBank` map every saved id through each later version's renames, in order, before checking anything. Then the holder or bank is at the latest version, and is saved at it.
- A new character's kit (`Catalog.Start`) and a bank never saved (`Catalog.NewBank`) start at the latest version, so nothing put in them is renamed.
- A version newer than the data is refused, like any unloadable save. So is a rename that would make two stacks of one item: it refuses the join rather than merge or lose anything.
- Renames run before the top-ups, so a top-up whose item was renamed isn't given twice.

**Version 1** (M4 Crafting) moved the old starters to the bottom of the tool ladder: `flint_axe` to `stone_axe`, `antler_pick` to `stone_pick`, `bone_shovel` to `stone_shovel`, and `bone_fishing_spear` to `wooden_fishing_spear`. The freed ids are the new Bone and Flint tools.

**Tests:**
- `internal/item/rename_test.go`.
- `TestAnOlderCharactersStartersMoveToTheirNewIds` (`internal/world`).
- `TestSavedStartersAreRenamedThroughPostgres` (`internal/persist/pgpersist`, slow lane).

## Making things (cooking)

The rules are in [skills.md](../design/skills.md#angling-and-cooking-in-m3). The code: `server/internal/recipe` (stations and recipes, and the numbers worked out from them) and `server/internal/region/make.go`.

- **Stations** are `data/stations.json`, in the protocol's `StationKind` order (a test checks): each has an id, a name, examine text and its right-click `action` ("Cook"). `camp_fire` (0), `knapping_stone` (1, Weapon-Crafting, M4), `brewing_pot` (2, Herbology, M4, [Boosts](#boosts-herbology)) and `workbench` (3, Crafting, M4) so far. A region's stations are its `stations`, each kind numbered in scene-tree order; the region keeps their positions by `StationKind`, so `make.go` has no per-kind code.
- **Recipes** are `data/recipes/<skill>.json`, one file per processing skill (named after it): the skill, the `action` verb ("Cook"), and its recipes. Each has an id (unique across every file; at most 48 bytes), the `station` it's made at, `level`, `xp` per success, `action_ms`, `inputs` and `outputs` (1–8 each, items and quantities), and an optional `fail` block: a `chance` (`base_pct` at the recipe's level, `per_level_pct` less each level above, never below `min_pct`; two decimals at most) and the `outputs` a failure gives instead (may be none). `dataval` checks every field, that the skill is in the processing group, that the station and items exist, and at most 32 recipes per station (`make_menu` lists them).
- **`station_use`** (shares `item_action`'s rate limit) names a station kind and index, and optionally an inventory slot and the item the client shows there (which must have the `use` option). A station that doesn't exist or is beyond the click range, or a wrong item, is invalid. It replaces whatever the player was doing, and [walks them up](#walking-up-to-things) to the station (`goalStation`, to `gathering.stand_m` from it, like a node). In reach, they get **`make_menu`**: every recipe at that kind of station they have all the inputs for, in data order (only those using the item, if one was used), or `make_message(nothing_to_make)`. The menu stays open (`entity.menu`) until they do something else.
- **`make`** (same rate limit) names a recipe and a count (2,147,483,647 is "all"). An unknown recipe or a count of 0 is invalid. Otherwise: not at the station whose menu they were sent (or it's a different kind), `make_message(cant_reach)`; below the recipe's level, `level_too_low`; missing an input, `nothing_to_make`. If it's all in order, `make_started` goes to everyone who sees them, and the first action comes `action_ms` later (rounded to ticks).
- **An action** checks the inputs again (gone: making stops quietly), rolls a fail in 10,000 against the recipe's chance at their level (only if it can fail), then calls the item module's Make with the outputs or the fail outputs (`ReasonMake`), sends the changed slots and `make_message(made)` or `make_message(failed)`, and grants the XP on a success. No room: stops with `inventory_full`. After the count is done, or when the inputs run out, making stops; otherwise the next action is exactly `ActionTicks` later.
- **Stopping:** `move_to`, `gather`, `attack`, `item_action` (eating too), the bank intents, `ground_take`, another `station_use` and dying stop making (`make_stopped` to everyone who sees them) and close the menu; `item_move` doesn't. A newcomer who sees someone making gets their `make_started` straight after the `entity_enter`.
- **Tests** (`internal/recipe`, `internal/region/cook_test.go`, `internal/content`): fail chances at every level and the level food stops burning; through `region.Step()` on the greybox, its fishing spots and camp fires being placed, fishing with the starting spear until the inventory is full and banking it, the Deep pool's level, walking up to a fire and the menu (filtered by the item used), level and nothing-to-make refusals, actions landing exactly every `ActionTicks` with the cooked fish in the raw one's slot and the ledger balancing, burn rates at four levels against the data, everything that stops cooking, newcomers seeing it, invalid intents, and the whole catch, cook and eat loop.

## Eating

`server/internal/region/food.go`. The rules are in [combat.md](../design/combat.md#healing).
- **`item_action` with `eat`** on an inventory item with a `food` block removes one (`ReasonEat`), heals the player by up to its `heal` through combat's `heal(e, amount)` (clamped to max HP; everyone in view gets `hp_changed` and the player `own_hp`), and sends them **`ate`** (the item and how much it healed). Then they can't eat again for `eating.delay_ms` (`data/progression.json`, 1.8 s, `entity.eatUntil`), and `nextSwing` is pushed to the same tick, so their next attack waits too. An eat during the delay is ignored (`Stats.EatTooSoon`): not invalid, and nothing is sent.
- **At full HP** eating is allowed (owner, 2026-12-02): the food is used up and heals nothing. Dead players can't eat (the dead send nothing but chat and stance).
- **Eating doesn't end a fight:** `item_action` stops gathering and making but keeps the player's target.

## Boosts (Herbology)

The rules are in [herbology.md](../design/herbology.md#boost-rules). The code: the `potion` block in `server/internal/item` and `server/internal/region/boost.go`.

- **`item_action` with `drink`** on an inventory item with a `potion` block works out each of its boosts from the player's real level in that skill: `levels + level × pct / 100`, rounded down. Each boost is kept only if it's at least as big as the player's current boost to that skill.
  - **If none is kept,** nothing changes: the player gets `boost_message(already_stronger)` with the item and keeps it (`Stats.DrinkRefused`). That isn't invalid.
  - **Otherwise** one dose is removed (`ReasonDrink`), and each kept boost replaces the one on its skill with an end tick of now + `duration_ms` (rounded to ticks). The player gets **`drank`**, then **`boosts`** (every boost they have: skill index, amount, end tick; `Stats.Drunk`).
- **The state** is `entity.boosts`: at most one `{skill, amount, until}` per skill, on the entity only. It's never saved, so boosts end when the player leaves the region (logging out, switching worlds).
- **Ending:**
  - Every tick, in step 7 with regeneration, `expireBoosts` drops boosts whose tick has come. Each one sends `boost_message(worn_off, skill)`, then the player gets `boosts` again.
  - Dying ends them all at once (`endBoosts`, then `boosts`, empty).
  - A boost lasts exactly `duration_ms` in ticks: it still counts on the tick before its end tick, and not on its end tick.
- **What reads them:** `effectiveLevel(e, skill)` is the real level plus the boost. Combat uses it for the attacker's Strength (the attack roll and max hit) and the defender's Defence (the defence roll), so a boosted level can pass 100.
  - Everything else uses real levels: equipment requirements (`e.levels()`), recipe and node levels, and combat level.
  - Creatures have no boosts.
- **Drinking** has no delay, and doesn't touch `nextSwing`. Like any `item_action`, it stops gathering and making but keeps the player's target. The dead can't drink.
- **Tests** (`internal/region/boost_test.go`, `herbology_test.go`, `internal/content`), all through `region.Step()`:
  - A Strength tonic: the dose and the ledger, the exact `boosts` message, the higher attack level and max hit, still boosted on the tick before the end and worn off exactly on it, then back to the real level.
  - The amount at levels 1, 20, 55 and 100 (past the cap), and the owner's examples.
  - Drinking again restarts the boost without stacking.
  - Smaller tonics refused with the dose kept and nothing changed, and an equal one restarting.
  - Strength and Defence side by side, with Strength running out first and the defence roll using the boost.
  - Combat level and wield requirements unchanged.
  - Death ending boosts, and none carried over a logout.
  - Drinking food or a herb is invalid.
  - On the greybox: the patches and the pot are there; herbs picked with an empty inventory at speed 100, with XP and the ledger; the Ginkgo sapling's level refusal; brewing all three tonics at the pot with no failures and the right XP, then drinking one.
  - The data checks: herb patches need no tool, and bad potion blocks are refused.

## Quests

`server/internal/quest` (the quest files, checked, and a player's `quest.Log`) and `server/internal/region/quests.go` (the region's side). Design and rules: [quests.md](../design/quests.md); the file format: [content-pipeline.md](content-pipeline.md#quests).
- **A player's quests** (`quest.Log`): for each quest started, its stage (1 to its last, or 255 when done), progress towards that stage (kills), and flags (up to 32 small numbers dialogue keeps with the quest, named `^[a-z][a-z0-9_]{1,31}$`); and their quest points. On joining, a saved character's are loaded (a quest no longer in the data is left out but its row is kept; a stage past a shortened quest's last goes back to its last) and sent as `quests`, after `abilities`. A dev player starts with none and nothing is saved.
- **Moving on:** a stage's trigger moves it on to the next stage (dialogue can also jump forward, below). Every change sends `quest_changed` (the quest, its stage and progress). Moving past the last stage completes the quest.
  - **talk, bring:** from dialogue, through `QuestTalked` (below). **Starting a conversation** with an NPC moves on talk stages for it that name no option, and bring stages for it if the player holds all the items, which are taken (`item.Holder.Make`, a sink, reason `quest`). **Picking an option** moves on only talk stages for that NPC that name that option (its id, or its number if it has none). So an option that starts a quest can't also finish its first stage, and items are only taken as a conversation starts, before its first line is chosen: a branch on the quest's stage then sees the new stage.
  - **kill:** when a creature dies (`die`, after its loot), the player its drops went to (its top damage dealer, by key, if they're in the region) counts it for each of their kill stages for that creature. A stage with an area counts it only if the creature died inside it.
  - **have, reach:** a player on such a stage is checked every tick (have only when their items changed); they're also checked as soon as the stage starts. A dead player isn't in any area.
  - **use:** `item_use_on` names an inventory slot, the item in it, and a target: an NPC, creature or resource node entity, or 0 for the ground where the player stands. It shares the item intents' rate limit. The slot must hold that item and the target must be one of those kinds within click range, or it's invalid. The player walks up to the target ([Walking up to things](#walking-up-to-things)), then the first of their quests on a use stage for that item and target moves on (using one up if the stage says `consume`). A use on the ground stops the player and matches a use stage whose area they're standing in. If nothing matches, `quest_message(nothing_happens)`; a target that died or left meanwhile, `item_refused(gone)`.
- **Requirements** (`Quest.CanStart`; `Quest.WhyNot` says what's in the way): not started, Premium for a premium quest, base levels (boosts don't count), and the earlier quests complete, checked in that order. Premium comes from the join ticket (`ticket.Payload.Premium`, which the API takes from the platform); dev players never have it.
- **Completing** (`complete`): stage 255, the quest points, `quest_changed`, the XP (`grantXP`), then the items. All the items go in the inventory together if they fit; otherwise each stack goes in the inventory if it fits (an item that doesn't stack, as many as fit), then the bank (`Bank.Add`, all or none), then the ground at the player's feet as their ground item. They're created by `item.Holder.Make`, `Holder.Add`, `Bank.Add` or `item.Spawn` (sources, reason `quest`), so the ledger sees them. Then `quest_complete` (the quest, quest points now, and whether some went to the bank or the ground), and the player is saved at once. The open bank is redrawn if a reward went in.
- **The hooks for dialogue** (methods on `*Region`, called on the tick goroutine; an unknown player or quest is refused, never a panic). `questDialogue` fits them to dialogue's `QuestHooks` and is a `DialogueListener` (`Talked` is `QuestTalked(p, npc, "")`, `Chose` is `QuestTalked(p, c.NPC, c.Option)`); `New` registers it before `checkDialogueHooks` when the region has quests (`Config.Quests`), unless `Config.Hooks` brought its own quest hooks (tests).
  - `QuestStage(player, quest) int`: 0 not started, 1..N, or `quest.Done` (255).
  - `QuestCanStart(player, quest) bool` and `QuestStart(player, quest) bool` (stage 1, if it can start). When `QuestCanStart` says no it tells the player why: `quest_message` with the quest and `already_started`, `needs_premium`, `needs_level` (the skill and level) or `needs_quest` (the quest to finish first). Dialogue then shows the line again.
  - `QuestSetStage(player, quest, stage) bool`: forward only (never back or to the same stage); past the last, or `quest.Done`, completes it. `QuestAdvance(player, quest) bool` is stage + 1.
  - `QuestFlag(player, quest, flag) int` and `QuestSetFlag(player, quest, flag, v) bool` (0 clears it; a started quest only).
  - `QuestTalked(player, npc, option)`: the event that the player started talking to an NPC (option "") or picked one of its options. Talk and bring stages for it move on as above.
- **Saving:** `persist.Save.Quests` is every quest of the player's when any changed since the last save (nil otherwise), with their quest points. `character_quests` rows are upserted, never deleted; `completed_at` is set the first time a quest is saved at 255.
- **Not from the client:** no intent changes a stage directly. `item_use_on` is checked like every item intent, and the dialogue engine decides what talking means.
- **Checked against dialogue** (`dataval`, `internal/content/questlinks.go`): every quest a dialogue names (a quest condition, `start_quest` or `set_stage`) is in `data/quests/`, every NPC a quest stage names is in `data/npcs/`, and a talk stage's option is an option in that NPC's dialogue.
- **Tests** (`internal/quest`, `internal/region/quests_test.go`, `internal/region/quest_dialogue_test.go`, `internal/content`, `internal/persist/persisttest`): the file checks and the checks against dialogue; a quest through real conversations with Test Grug (`internal/quest/testdata`): started from an option, a talk stage moved on by its option and not by just talking, a bring stage that waits for the items then takes them as the conversation starts; options that can't start a quest saying why and showing the line again; every trigger kind from start to finish on test quests in the greybox with test areas added; requirements and Premium; rewards into a full inventory (to the bank) and a full bank (to the ground); saving and loading, and dev players never saved; the hooks refusing what they should; forged `item_use_on` (wrong item, empty slot, a far or unknown target) refused; kills counting for whoever gets the drops; the dev commands; and the store contract against Postgres.
- `Stats.QuestsStarted`, `QuestStages`, `QuestsCompleted`, `QuestKills` and `QuestUses` count them.

## Walking up to things

`server/internal/region/interact.go`. Using a bank, picking up an item, gathering from a resource node, using a station, talking to an NPC, or using an item on an NPC, creature or node for a quest means walking up to it first, all on the server:
- The intent names the target. If the player is already within reach (`data/progression.json` `interact.reach_m`, 2 m, 3D), they stop and use it at once.
- Otherwise the region walks them to it, like a click on the ground (`move_to`'s path finding, in the same tick), and remembers the goal. When the walk ends it checks reach again: in reach, it acts; out of reach (the walk couldn't get there), `item_refused(cant_reach)` (`gather_message(cant_reach)` for a node, `make_message(cant_reach)` for a station); the target gone, `item_refused(gone)`. A resource node or a station is walked to `gathering.stand_m` from it rather than into it.
- A `move_to`, or another target, replaces the goal, so a click elsewhere cancels it.

## NPCs and dialogue

`server/internal/dialogue` (the content) and `server/internal/region/dialogue.go` (conversations). Design: [quests.md](../design/quests.md#dialogue).
- **NPC types** are `data/npcs/<id>.json`: a name, examine text, a placeholder look (`model`: the caveman shape with appearance ids and worn item ids, checked against `data/appearance.json` and the items) and the id of its dialogue. `dataval` emits the name, examine text and look to `client/data/npcs.json`. **Dialogue is never sent to the client** whole: only the line being shown.
- **NPCs** are entities of kind `npc`, made when the region starts from the region file's `npcs` (the scene's `NpcMarker`s). They stand still. Straight after an NPC's `entity_enter` comes `npc_facing` (its yaw in 256ths of a turn), so `entity_enter` didn't change. The greybox places Grug (`data/npcs/grug.json`) at its cave mouth; `::npc <id>` puts one of any type next to you ([Dev commands](#dev-commands)).
- **Dialogues** are `data/dialogue/<id>.json`: a start node and a map of nodes. A **line** node has the NPC's text (up to 400 characters once filled in; `{player}` is your name, and `{<name>}` a text another engine registers) and either up to 4 options or a `next` (none: continuing ends the conversation). A **branch** node has no text: it goes to the first target whose conditions hold, and the last target has none, so it always goes somewhere. An **option** has text (up to 80 characters), an optional id (its number if not set), conditions (`if`: it's only offered while they all hold), effects (`do`) and a `next` (none: it ends the conversation).
  - **Conditions**, each one of: a quest's stage (exactly `stage`, or between `min` and `max`; 0 is not started), having `qty` of an item (in the inventory, or `anywhere` including what's worn and the bank), a skill's level (not boosted), or a named `check` another engine registers. `not` turns it round.
  - **Effects**, each one of: `give` or `take` an item, `start_quest`, `set_stage` (1–1,000), or a named `action` another engine registers.
  - **Validation** (`dataval`, so the fast check) refuses unknown fields, ids, items and skills, a branch whose last target has conditions (or any other has none), branch loops, nodes nothing reaches, lines that are too long, unknown placeholders, more than 4 options, both options and `next`, and a dialogue no NPC uses. When the region starts, it refuses any check, action, text or quest hook that a dialogue uses and nobody registered.
- **Talking:** `talk_to` names an NPC within click range (150 m). The player stops what they were doing and walks up to it ([Walking up to things](#walking-up-to-things)); `dialogue_message(cant_reach)` if they can't get there. In reach, listeners hear `Talked`, the start node is resolved through branches, and the player gets `dialogue`: the NPC, its name, a **step** number, the text, and the options whose conditions hold, numbered 1 to however many there are.
- **Answering:** `dialogue_reply` names the step and continue (0, only on a line with no options), an option as numbered, or close.
  - An answer to an older step, or with no conversation, is ignored (late, not unfair: a double press). Continuing a line that has options, or naming an option past those offered, is invalid.
  - The option's conditions are checked again: if one changed since the line was shown, the player gets `dialogue_message(not_now)` and the line again.
  - The effects happen **all or nothing**: `CanStart` for each quest start and `CanDo` for each action first, then every item taken and given in one `item.Holder.Make` (reason `dialogue`, so the ledger sees it), then the quest changes and actions in data order. Missing items (`missing_items`, with the item) or no room (`inventory_full`) refuse the option and show the line again.
  - Then listeners hear `Chose` (the NPC, dialogue, node and option id), and the conversation goes to the option's `next`, or ends with `dialogue_closed`.
- **Ending:** walking away (beyond `interact.reach_m`, checked every tick), dying, fighting, the NPC going, `close`, or any intent other than answering, chat, the combat settings and rearranging the inventory ends it, with `dialogue_closed`.
- **Hooks** are how other engines take part, all on the tick goroutine, with `p` the player's entity id (`region.DialogueHooks`: given in `Config.Hooks`, or added to `Region.hooks` in `New` before `checkDialogueHooks` by an engine in this package):

  ```go
  type QuestHooks interface {
      Stage(p EntityID, quest string) int           // 0: not started
      CanStart(p EntityID, quest string) bool       // asked before any effect happens
      Start(p EntityID, quest string)
      SetStage(p EntityID, quest string, stage int) // 1..1000
  }
  type DialogueListener interface {
      Talked(p EntityID, npc string)       // a conversation started, before its first line
      Chose(p EntityID, c DialogueChoice)  // an option was picked, after its effects
  }
  type DialogueHooks struct {
      Quests    QuestHooks
      Listeners []DialogueListener
      Checks    map[string]func(p EntityID) bool   // {"check": name}
      Actions   map[string]DialogueAction          // {"action": name}: CanDo, then Do
      Texts     map[string]func(p EntityID) string // {name} in a line
  }
  ```

  A `CanStart` or `CanDo` that says no should tell the player why with its own message (the quest engine's does: [Quests](#quests)). Wave 2's Hunting master registers its checks, actions and texts (`hunting_has_task`, `hunting_assign`, `{hunting_task}`) the same way.
- `Stats.Talks`, `TalksEnded`, `DialogueLines`, `DialogueChoices`, `DialogueRefused`, `DialogueStale`, `DialogueInvalid` and `TalkInvalid` count them.
- **Tests** (`internal/dialogue`, `internal/content/npcs_test.go`, `internal/region/dialogue_test.go`, tick-stepped with a fake quest engine; the real one is tested with dialogue in `quest_dialogue_test.go`): NPCs from the region file and their facing; walking up and talking; branches by quest stage, items, skill and checks; giving and taking items with the ledger; a full inventory refusing an option and changing nothing; starting a quest and setting stages, with `CanStart` saying no; actions and texts; the listener events; walking away, closing, using an item, being pushed out of reach and dying ending it while chat and moving items don't; forged, stale and out-of-range answers; talking from too far; a region refusing to start with a hook missing; and `::npc`.

## The bank

`server/internal/region/bank.go`, with the bank itself in `server/internal/item` (`bank.go`). Design: [items-and-bank.md](../design/items-and-bank.md#bank).
- **Banks** are the region file's `banks` (the scene's `BankMarker`s). `bank_open` names one by index; the player walks to it and gets `bank_opened` with every filled slot. Starting any walk closes it, with `bank_closed`.
- **A bank** (`item.Bank`) is 400 slots, each one stack of a different item, filled from slot 0 with no gaps: taking the last of an item moves the rest down. Stacks go up to 2,147,483,647, like the inventory's.
- **Operations**, each all or nothing on copies of both the holder and the bank, like every item operation: `Deposit` (up to an amount from an inventory slot, then for an item that doesn't stack from the other slots holding it), `DepositInventory`, `DepositEquipment` and `Withdraw`. Each moves as many as fit and reports whether some didn't (the player then gets `item_refused(bank_full)` or `item_refused(no_room)`, after the change); if none fit it's refused and nothing changes. They move items, so the ledger sees nothing.
- **Intents** (`bank_withdraw`, `bank_deposit`, `bank_deposit_all`) need the bank open and still in reach, and name the item shown in the slot, or they're invalid. They share the item intents' rate limit. The player gets the inventory, equipment and bank slots that changed (`bank_changed`), and `worn_changed` goes out if their equipment did.
- **Saving:** each one that moved something queues the character's save at once, items and bank together.
- **Dev players** start with an empty bank that's never saved.
- `Stats.BankOpens` and `BankMoves` count them.

## Ground items

`server/internal/region/ground.go`. Design: [items-and-bank.md](../design/items-and-bank.md#drops-and-ground-items).
- **A ground item** is an entity of kind `ground_item` holding one stack (`item.Stack`), its owner's key (the character id, or a dev player's name) and the tick it disappears. It's in the interest grid like anything else, but **only its owner sees it**: `entity_enter` would carry too little, so it's sent as `ground_item` (entity id, item id, quantity, position), and removed with `entity_leave`. Logging back in, the owner sees it again.
- **Dropping** (`item.Holder.Drop`) moves a whole inventory slot to the ground where the player stands. **Loot** (`Region.loot(owner, pos, item, qty)`, `owner` a player's key) is the hook a dying creature calls for each item it drops: it creates the stack (`item.Spawn`, a source, reason `loot`) for the player who did the most damage, even if they've since left; an item that doesn't stack lands as separate items. What a creature drops comes from its drop table ([Drop tables](#drop-tables)).
- **Picking up** (`ground_take`): the item must exist and be the player's (anyone else's is invalid; one that's gone is refused with `gone`); the player walks to it and takes all of it (`item.Holder.Take`) if the inventory has room (`no_room` otherwise, and it stays).
- **Recovered shot** lands as the shooter's ground item, joining their pile of the same ammo nearby ([Ranged](#ranged)).
- **Disappearing:** after `data/progression.json` `ground_items.visible_s` (120 s) an item is removed (`item.Despawn`, a sink, reason `expired`).
- **Not saved:** they live only in the region's memory, so a restart or crash loses them.
- `Stats.ItemsDropped`, `ItemsLooted`, `ItemsTaken` and `ItemsExpired` count them.

## Item safety

- Items are only ever **moved** between containers (inventory, equipment, bank, the ground), or **created** and **destroyed** by named sources and sinks (drops, gathering, crafting, quests, eating, dropping). Every create and destroy has a reason code.
- **Rare items** (a drop rate of 1/100 or rarer) write an audit row when they drop ([Drop tables](#drop-tables)). Rows for when they change owner come with trading, and an `audit: true` item flag when something needs it.
- An invariant test runs randomised action sequences: item counts must change only through sources and sinks. It's `TestItemInvariant` in `server/internal/item` (300 random sequences in the fast check) and the fuzz target `FuzzItemInvariant` (60 s in the slow lane). It runs every operation on a holder, its bank and a list of ground stacks (move, equip, unequip, add, remove, deposit, withdraw, deposit all, drop, take, spawn, despawn, gather, make, eat), and after each one checks the counts across all three against the `Ledger`, that a failed operation changed nothing, the container rules (stacks, slots, two-handers, a bank with no gaps and one stack per item), and that the holder and bank save and load back the same.

## Staff actions

Staff (moderator and up, by the account's fresh role) can mute, unmute, kick, teleport to and view the items of another player in the same region. The rules and the audit are in [security.md](security.md#staff-actions); this is how the world does it.

- **Intents** (`region/staff.go`, `staffIntent`): `staff_open`, `staff_mute`, `staff_kick`, `staff_teleport` and `staff_view_items` name a player entity. Each spends a token of `Config.StaffLimit` (30 a minute, burst 5; over it is invalid and not audited, so a flood can't fill the audit table). The region builds a `staff.Request` (actor and target: session, name, account and the ticket's role; whether the target was found; whether the actor is dead) and hands it to `Config.Staff.Submit`, which never blocks. No desk, or a full queue (256), is refused at once as `unavailable`. The dead may send staff intents (open, mute, kick, view), but can't teleport.
- **The desk** (`internal/staff`, `Desk`, one per world, run by `cmd/world` in its own goroutine): for each request, with a 5 s timeout, it looks up the actor's fresh role, refuses `not_staff` below moderator, `gone` if the target wasn't a player here, `dead` for a dead actor's teleport, then looks up the target's role and refuses `rank` unless it's strictly lower. Then `Store.Record` writes the audit row and the mute change in one transaction (`staff/pgstaff` on Postgres; `staff.MemStore` on a world with no database, where the audit is only the log). It replies through the request's `Reply`, which puts an `InputStaff` in the region's inbox; the region applies it on its next tick, so the region never waits for the network. Tests use `staff.Inline`, which decides at once, so they stay tick-stepped.
- **Applying** (`staffDecided`): actor and target are found again by session (either may have left since). A refusal sends the actor `staff_result` with the outcome. Done:
  - **Open:** the actor gets `staff_panel` (name, fresh role, and the mute: permanent, or seconds left).
  - **Mute / unmute:** the target's mute changes (`setMute`, in ticks from the length) and they get `mute_state(muted)` with how long, or `mute_state(unmuted)`; the actor gets `staff_result(done)`. A target who left in between still has the mute saved on their account.
  - **Kick:** the target is dropped with `DisconnectKicked` (the session sends `kick(kicked)` and saves them as for a logout), and the actor gets `staff_result(done)`.
  - **Teleport:** the actor's action, target, bank and talk stop, they're put where the target stands, and `path_stopped` there goes to everyone who can see them (the client snaps jumps of 20 m or more). Interest is worked out again in the usual step.
  - **View items:** the actor gets `staff_items`: the target's inventory, equipment and bank as they are now, read-only.
- **Mutes on joining:** the session reads the account's mute in `claim` (`Desk.Mute`, from `account_mutes`) and passes what's left on the join input. A muted player is told (`mute_state(still_muted)`) after the join messages. If the mute can't be read, the join is refused (`kick(unavailable)`), so a mute can't be dodged by a database hiccup. Dev players have no account, so their mutes last only while they're on.
- **`own_role`:** sent once on joining, after the hunt state: the role on the join ticket, only so the client can show staff the menu. The server never trusts it.
- **Dev roles:** with dev roles on (above), a dev ticket may be `dev:Name#role` (`normal`, `premium`, `moderator`, `admin` or `owner`), and the desk uses that role for dev players instead of a lookup. An unknown role is refused (`bad_ticket`). With dev roles off the role is ignored with a warning and the player is normal. Dev players can never act on a player with an account above them: accounts are always looked up.
- **Config:** `-platform` (default `https://accounts.untitledgames.co.uk`; production uses `http://accounts:3100` on the platform network) and `DINOSAUR_SERVICE_KEY`. Without the key no role can be checked, so every staff action by a real account is refused as `unavailable` (`cmd/world` warns).
- **Stats:** `StaffRateLimited`, `StaffAsked`, `StaffDone`, `StaffRefused`, `Kicked`, `Teleports`.
- **Tests** (tick-stepped, a stand-in platform and an in-memory store): `internal/region/staff_test.go` (every action × every actor and target role, fresh roles, no player, mutes told and ending, a mute held on joining, teleport and items, the rate limit, no desk), `internal/staff` (mute lengths saved, nothing unaudited, dev roles, the worker, a full queue), `internal/world/staff_test.go` (over the wire: a dev moderator kicks and a normal player is refused; dev roles off; a saved mute on joining; an unreadable mute), `cmd/world` (production never has `-dev-commands`) and, in the slow lane, `TestStaffStoreThroughPostgres` and the worlds' role refused on `staff_actions`.

## Reports

`Region.reportIntent` handles `report_player` ([security.md](security.md#reports)):

1. **Rate limit:** 6 a minute, burst 3 (`Config.ReportLimit`). Over it is invalid (`Stats.ReportRateLimited`).
2. **Details:** cleaned like chat (`chat.Clean`); over `reports.details_max_chars` (200) code points, or a reason the platform doesn't have, is invalid.
3. **The target** (`reportTarget`): the entity named, if it's still a player with that name; otherwise a player in the region with that name; otherwise the speaker of the newest line under that name in the reporter's `heard` ring, who may have left. None of these is `report_result(unknown)`, and yourself (your session, name or account) is `yourself`; neither reaches the desk (`Stats.ReportRefused`).
4. **The desk:** the region copies the `heard` lines, oldest first, each with how long ago it was said, and hands a `report.Request` to `Config.Reports` (`report.Desk`, `Stats.ReportAsked`). `Submit` never blocks. The desk's goroutine keeps each reporter's sends in the last hour (by account, or a dev player's name; world-wide, so rejoining doesn't reset it), refuses the 11th as `rate_limited`, and POSTs the report to the platform (`platform.Reports`, 5 s timeout). A send the platform takes is `sent` and counts towards the limit; any other answer is `failed` (a 404 for the target, `unknown`) and doesn't count. The answer comes back through the inbox (`InputReport`) and the reporter, if still here, gets `report_result`.
5. **Logs:** the desk logs "report sent" with the reporter, target, their accounts, the reason and the number of lines, never the lines or the details.

Tests drive it with `report.Inline` (decides at once) and a stand-in platform, stepping the region: `server/internal/region/report_test.go`.

## Metrics and logs

- Built so far: JSON logs (`log/slog`) for startup, joins, leaves, server-side closes, slow ticks, refused joins, failed saves and lost leases, and the region's `Stats` counters (invalid intents by type, players dropped by reason including idle, chat lines by outcome, saves queued). `/metrics` itself isn't built yet.
- Prometheus-style `/metrics` on an internal port: tick time (p50, p99, max), players and entities per region, bytes in and out, invalid intents by type, save duration.
- Structured JSON logs. Never log tokens, tickets or chat containing personal data. The world server logs no chat text at all.
