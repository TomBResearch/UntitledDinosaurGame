# Client (Godot web)

Godot 4.7.2, typed GDScript, Compatibility renderer ([ADR 0001](../decisions/0001-godot-web-client.md)).

## Rule: no game rules

The client never decides an outcome. It sends intents and shows events. Anything it predicts, which is only the click marker and turning on click (later, maybe the dash), is cosmetic and gets overwritten by server events.

## Project layout (`client/`)

Rows marked *(planned)* don't exist yet.

| Path | What |
|---|---|
| `main.tscn` | The entry scene: reads the launch options, then on the deployed page checks the platform session and goes through characters and the world list to the game ([below](#characters-worlds-and-joining)); in a dev run it asks for a dev name and opens the game |
| `autoload/net.gd` | The `Net` autoload: the world connection, so it outlives screen changes. All its code is `NetClient`. |
| `net/net_client.gd` | `NetClient`: `WebSocketPeer`, the `hello` handshake, pings, decoding frames into typed signals, kicks |
| `net/clock_sync.gd` | `ClockSync`: the server clock estimate from pings |
| `net/proto/` | **Generated** encoders and decoders. Never edit them by hand. |
| `core/launch_options.gd` | Name, server URL and dev aids from the web query string or desktop arguments |
| `core/appearance_catalog.gd` | `AppearanceCatalog`: the appearance choices from `data/appearance.json` (names, colours, body sizes), stepping through them and random looks |
| `core/lighting.gd` | `Lighting`: the daylight (sun and ambient energy) that the regions and the character preview use, tuned so colours read as their data ([art.md](../design/art.md#light)) |
| `core/json_read.gd` | `JsonRead`: typed reads from parsed JSON with fallbacks |
| `core/progression.gd`, `core/player_skills.gd` | `Progression`: the XP curve from `data/progression.json`. `PlayerSkills`: the skill list from `data/skills.json` and your XP in each, as the server sent it, with levels, progress and hover text worked out for display ([Skills](#skills)) |
| `core/item_catalog.gd` | `ItemCatalog`: every item from `data/items.json` (names, examine text, options, the starting kit) and skill names |
| `core/player_items.gd`, `core/player_bank.gd` | `PlayerItems`: your inventory and equipment as the server last sent them. `PlayerBank`: your bank while it's open |
| `core/node_catalog.gd` | `NodeCatalog`: every resource node from `data/nodes/` (names, examine text, the action and tool words, the greybox look) |
| `core/model_library.gd` | `ModelLibrary`: the built models' meshes by name, each `.glb` loaded once and its meshes shared |
| `core/recipe_catalog.gd` | `RecipeCatalog`: the stations from `data/stations.json` and the recipes from `data/recipes/` (names, actions, levels, outputs) |
| `core/ability_catalog.gd` | `AbilityCatalog`: the abilities' names and descriptions from `data/abilities.json` (what's on each key and every number are the server's) |
| `core/quest_catalog.gd`, `core/player_quests.gd` | `QuestCatalog`: every quest's name, journal text, requirements and rewards from the generated `quests.json` (no triggers). `PlayerQuests`: your quests' stages and progress and your quest points, as the server sent them, and the journal written so far ([Quests](#quests)) |
| `core/creature_catalog.gd` | `CreatureCatalog`: every creature from the generated `creatures.json` (names, examine text, combat levels, models, colours and sizes; no stats) |
| `net/api/` | `GameApi` (the backend API with the session's token; one refresh and retry on a 401) and `ApiText` (plain words for every API error) |
| `screens/` | `game/` (the world), `name_entry/` (dev runs), `account_check/` ("Checking your account…", or Try again when the platform can't be reached), `characters/` (the character list with rename and delete, and creation) and `worlds/` (the world list). *(planned)* Boot (version check), Loading. Login is on the landing page, not in the client ([ADR 0015](../decisions/0015-login-on-the-landing-page.md)). |
| `world/` | `PathPlayback`, `MotionTrack`, `ErrorBlend`, the `EntityManager`, `GroundItems` (with a `GroundItemView` each), the `OrbitCamera`, the `ClickMarker`, and `HpBar`, `HitSplat` and `ShotView` (combat). *(planned)* chunk streaming, starting from the spike's `SpikeChunkStreamer` |
| `spikes/streaming/` | The M0 streaming spike: region generator, chunk streamer, bench and web measuring tools ([README](../../client/spikes/streaming/README.md)). Not shipped. |
| `entities/player/` | The player view (`PlayerView`: name label, speech bubble, and which animation plays) and the caveman (`CavemanModel`, `caveman.tscn`, `caveman.gdshader`), drawn from a look and what he wears ([The caveman](#the-caveman)) |
| `entities/creature/` | `CreatureView`: a creature, animated for what the server says it's doing, with its name and level, an HP bar and a click shape; `CreatureModel`: its model ([below](#creatures)) |
| `entities/node/` | `ResourceNodeView`: a resource node drawn as its model, swapped for its used-up model when the server says so, with a click shape ([Gathering](#gathering)) |
| `ui/` | `ui/chat/`: the `ChatBox`, `ChatLog` and `SpeechBubble`. `ui/inventory/`, `ui/equipment/`, `ui/skills/`, `ui/combat/`, `ui/quests/` and `ui/bank/`: the `InventoryPanel`, `EquipmentPanel`, `SkillsPanel`, `CombatPanel`, `QuestPanel` and `BankPanel` scenes (the item panels on `ui/items/`: `ItemPanel`, their menus, and `ItemSlotView`, one slot), and `XPDrops`. `ui/quests/quest_complete.gd`: the `QuestCompleteBox`. `ui/make/`: the `MakeDialog` (make-X). `ui/abilities/`: the `AbilityBar`. `ui/settings/`: the `SettingsPanel` (volume and mute). `ui/context_menu/`: `ContextMenu` (every right-click menu) and `WorldMenu` (the world's). `ui/caveman_preview/`: the turning 3D caveman on the character screens. `ui/theme/screens.tres`: the menu screens' theme. *(planned)* dialogue |
| `autoload/sound.gd`, `audio/` | The `Sound` autoload (all its code is `UiSound`): the player's sound settings and the click on every button and menu. `audio/`: `SoundMap` (which sound plays for what), `SoundPlayer` (sounds in the world and the ambient loop), `SoundSettings` and `SettingsStore` (settings kept in the browser or a user file) ([Sound](#sound)) |
| `assets/models/` | **Generated** models (`.glb`) and the shared palette (`palette.png`, and `palette.tres`, a material for props), built from `assets-src/models/` by `tools/build-models.py` ([content-pipeline.md](content-pipeline.md#models)). Committed and checked. |
| `assets/audio/` | **Generated** sounds (`.wav`), built from `assets-src/audio/` by `tools/synth-audio.py` ([content-pipeline.md](content-pipeline.md#sound)). Committed and checked. |
| `autoload/session.gd` | The `Session` autoload: the account platform session ([below](#platform-session)) and `Session.api`, the game API with its token. All its code is `SessionKeeper` (`core/session_keeper.gd`). |
| `net/platform/` | `PlatformSession` (token, profile, one refresh at a time), `PlatformReply`, and the transports: `WebPlatformTransport` (a `JavaScriptBridge` fetch) and the `PlatformTransport` base |
| `regions/<region>/` | Authoring scenes: terrain chunks, props, navmesh, marker nodes ([content-pipeline.md](content-pipeline.md)) |
| `regions/props/` | `PropModel` (one model mesh placed in a scene), `Scatter` and `ScatterLayer` (repeated scenery drawn with instancing), used by the regions and the station scenes ([content-pipeline.md](content-pipeline.md#the-test-region-test_greybox)) |
| `tools/export_region.gd` | Editor script that exports region data for the server |
| `data/` | **Generated** from `data/` by `dataval -emit-client` (ignored by git). `content_hash.txt` goes in `hello`. |
| `tests/` | GUT unit tests (path playback, clock, error blend, frame dispatch, proto round-trips, launch options, chat, platform session, the game API, appearance, the character and world screens, the game screen's kicks, skills, items, the bank and ground items, quests). `tests/helpers/` has a fake game API transport. |

## Platform session

Login is on the landing page ([ADR 0015](../decisions/0015-login-on-the-landing-page.md)). The game only keeps the session going, in the `Session` autoload (`SessionKeeper`, `PlatformSession`):

- **When:** on the web, on a deployed page with no `name` option (`LaunchOptions.use_platform`). Desktop runs and local pages without `accounts=` never touch the platform, so dev tickets, `?name=` and `-- --name=` work as before.
- **Start:** `main.gd` shows "Checking your account…" and calls `Session.begin()`, which refreshes once (`POST /auth/refresh`, with the cookie).
  - Signed in: the character list ([below](#characters-worlds-and-joining)).
  - No session (401, or 403 for a ban or an origin the platform doesn't allow): straight back to `/` (`location.replace`, so Back doesn't return to the game).
  - No usable answer (offline, rate limited, platform down): Try again, or back to Base Camp.
- **Keeping it:** a one-shot timer refreshes 60 s before the access token expires (`PlatformSession.refresh_delay_s`; 840 s for the platform's 15-minute tokens). If the platform can't be reached it retries every 15 s; the world connection doesn't need the token. A refresh that finds the session gone (logged out on the landing page, banned, reused) goes back to `/`.
- **One refresh at a time:** a second caller waits for the refresh already running and gets the same answer. Across tabs, refresh and log out run under the Web Lock `udg-platform-session`, which the landing page takes too (`navigator.locks`), so the page and the game never refresh with the same cookie at once.
- **Log out:** the HUD's Log out button (shown only with a platform session) closes the world connection, waits for any running refresh, calls `/auth/logout` and goes to `/`.
- **Transport:** Godot's `HTTPRequest` can't send credentialed cross-origin requests, so `WebPlatformTransport` adds a small `window.udgPlatform.send` helper and calls `fetch(..., { credentials: "include" })` through `JavaScriptBridge`, with a callback per request.
- **Tests** (`tests/test_platform_session.gd`, headless, no real time): single-flight refresh, log out waiting for a refresh, what each answer means, the timer's delay and retries, and when to go back to `/`, with a fake transport and the timer's handler called directly.

## Characters, worlds and joining

With a platform session, `main.gd`'s `_on_signed_in()` goes: character list → (creation) → world list → `POST /api/join` → the game screen with the ticket. The screens live in the client, not on the landing page: the caveman preview is 3D, and the chosen character and world flow straight into the join without handing anything between pages. The design side (slots, names, appearance) is in [design/characters.md](../design/characters.md).

- **The game API** (`Session.api`, a `GameApi`) calls `/api` on the page's own origin through the same `JavaScriptBridge` fetch as the platform (`WebPlatformTransport` with an empty base URL), with `Authorization: Bearer <access token>`. A 401 refreshes the session once and tries again: a background tab pauses the refresh timer, so the token may have just expired. A second 401 means no session: back to `/`.
- **Character list** (`CharacterSelectScreen`): three slots from `GET /api/characters`; the selected character turns in the 3D preview (`CavemanPreview`, its own `World3D`). An empty slot opens creation. Rename and Delete open a dialog. Delete stays off until the name is typed (any case, as the API checks), and rename explains the 30-day wait from `nextRenameAt` before the player tries.
- **Creation** (`CharacterCreateScreen`): a name, and `<` `>` buttons for each part of the look, starting from a random look, with Randomise. The preview follows every change. `POST /api/characters` decides; the client checks nothing. Every refusal (name shape, not allowed, reserved, taken, slot used, look not available, rate limited) is shown in plain words from `ApiText`, and the player can fix it and try again.
- **World list** (`WorldSelectScreen`): `GET /api/worlds` with each world's busy band (Low, Medium, High, Full) or Offline, and a Premium badge on premium-only worlds. Without Premium (from the profile: `PlatformSession.has_premium()`, which counts staff) a premium world's Join is off and it says why. That's only a hint: the API decides with the account's fresh state.
- **Joining:** Join asks `POST /api/join`. A ticket opens the game at the API's `wsUrl`. Any refusal stays on the list with the reason (Premium, already online, offline, full, banned); a character that's gone goes back to the character list; no session goes to `/`.
- **In the world:** a refused ticket (`kick(bad_ticket)`) goes back to the world list with a message. Reconnect (after a drop or a world restart) asks for a new ticket for the same character and world, because each works once; if that fails the overlay says why and offers the world list. The HUD's Characters button leaves the world for the character list.
- **Looks in the world:** every player, you included, is drawn with the look in their `entity_enter` (`PlayerView.look_of`), which the world takes from their join ticket. Dev players have none and are drawn with the default look.
- **Dev runs** (desktop, `?name=`, local pages without `accounts=`) skip all of this and join with a dev ticket, as before.
- **Tests** (`tests/test_game_api.gd`, `test_appearance.gd`, `test_character_screens.gd`, `test_world_select.gd`, `test_game_screen.gd`): routes, bodies and the 401 retry; text for every API error; appearance from data and the caveman drawn from it; each screen against a fake API (lists, create, rename, delete, every refusal, premium hints, where each join answer leads); and the game screen's kicks and reconnects.

## Input

| Input | Action |
|---|---|
| Left click on ground | `move_to` |
| Left click on an entity | Its default option (attack a creature, chop a tree, talk to an NPC, take an item) |
| Hover over an entity | A [hover label](#hover-label) by the mouse says what a left click would do |
| Right click | Context menu of every option, like RuneScape (see [right-click menus](#right-click-menus)) |
| Keys 1–4 (or the keypad) | Abilities ([below](#abilities-and-ground-shapes)): 1 Dash towards the ground under the mouse, 2 the utility (melee: Leap at the creature under the mouse, or the one you're attacking), 3 Brace, 4 the weapon special. The ability bar's buttons do the same by click or tap. While the dialogue box is open they pick its options instead. |
| Esc | Closes the dialogue box, or stops aiming a dash |
| Space | Continues a line in the dialogue box ([NPCs and dialogue](#npcs-and-dialogue)) |
| Middle drag | Orbit the camera (third person, following you). Right click is kept for the context menu. |
| Arrow keys | Orbit the camera smoothly: left and right turn it, up raises it to look down more, down lowers it. Ignored while a text field (chat) has the keyboard. |
| Mouse wheel | Camera zoom |
| Enter | Chat |

On a touch screen (`TouchGestures`, `world/touch_gestures.gd`):

| Touch | Action |
|---|---|
| Tap | A left click, where the finger lifts |
| Tap and hold (`HOLD_S`, 0.45 s, finger within `DRAG_START_PX`, 14 px) | A right click: the world menu, or an item slot's menu |
| One-finger drag | Orbit the camera, as a middle drag |
| Two-finger pinch | Zoom: the camera's distance times the old gap over the new |
| Tap on the chat hint | Opens the chat, and the phone's keyboard |

- **Routing.** Godot makes mouse clicks from touches (`DEVICE_ID_EMULATION`). Panels and buttons use those as they would a mouse, so taps on them work unchanged, and they take the touch itself, so it never reaches the world.
  - Over the world, the game screen ignores the made-up clicks. `TouchGestures` reads the touch events in `_unhandled_input` instead and calls the same `world_click` a mouse does.
  - So a tap acts when the finger lifts, not when it lands, and a drag or a hold is never also a tap. A mouse is unchanged.
- **Lost lifts.** A finger's lift can go somewhere other than the world: a hold opens a menu (a popup window) under the finger, and the popup gets the lift. A finger left in `TouchGestures` would make every later touch a second finger, so drags would zoom until the page was reloaded. So:
  - A hold forgets its finger as soon as it fires.
  - Godot makes up a mouse press from a touch only when it knows of no other finger down, and sends it before the touch. `TouchGestures._input` forgets every finger when one comes, so any lost lift heals on the next touch.
  - Losing focus (the page in the background) forgets them too.
- **A tap that closes a menu does nothing else**, like a click: the menu closes as the finger lands, so the game notes whether one was open then (`touch_started`) and drops the tap.
- **Holds use the real time** as well as summed frame deltas: the engine caps each frame's delta, so on slow frames summed deltas fall behind, and a hold would come out as a tap. A hold still pending when the finger lifts counts as a hold.
- **Item slots** (`ItemSlotView`) time a hold on the made-up left button themselves, since a panel takes its own touches. A mouse held down is never a hold.
- **Menus keep clear of the finger.** A hold opens its menu while the finger is still down, and Godot's `PopupMenu` picks the option under a held button when it's let go (after 400 ms). `ContextMenu.open_at` moves a menu that a held finger would be over to just below it, or above if there's no room.
- **The phone's keyboard** is Godot's web virtual keyboard (`html/experimental_virtual_keyboard` in the Web export preset). It's only used where the browser has touch, so desktop typing is unchanged.
- **Not yet:** a layout for phone-sized screens. The HUD is laid out for 1280×720, so on a phone in landscape the chat, inventory and ability bar crowd the view. Tablets fit.
- **Tests** (`tests/test_touch.gd`): tap, hold, drag, pinch, cancelled and panel touches, lost lifts after a hold or elsewhere, the tap that closes a menu, the game acting on gestures and not on made-up clicks, slot holds, the chat hint and menu placement. Checked in a web build with synthetic touch events at 740×400.

Clicks pick entities by raycasting against simple collision shapes on the entity scenes. Ground clicks raycast against the terrain collision. A left click acts on the first thing the ray hits; a right click lists everything the ray passes through (see [the world menu](#the-world-menu)).

### Right-click menus

Every right-click menu (the world's [`WorldMenu`](#the-world-menu) in the game screen; the inventory, equipment and bank panels' item menus) is a `ContextMenu` (`ui/context_menu/`), a `PopupMenu` that:

- **Closes when the mouse moves off it**: more than `LEAVE_MARGIN` (16 px) past any edge, so a slip or an overshoot towards the bottom option doesn't close it. An open popup gets every mouse motion through its `window_input` signal, inside it or not, in its own coordinates. Closing this way picks nothing and sends nothing.
- **Is touch-safe:** mouse motions that Godot makes up from touches (`InputEvent.DEVICE_ID_EMULATION`) never close it, since a touch screen has no hover. It still closes on a tap outside or Escape, as any popup does.
- **Swallows the click that closes it:** Godot passes a click outside an open popup on to `_unhandled_input` in the same frame as it closes the popup, so the game screen ignores a left click while any `ContextMenu` is open or closed during that frame (`ContextMenu.any_open`). The click closes the menu and doesn't walk, attack or take. Right clicks are handled as before. GUI controls (inventory slots, buttons) still get a click that closes a menu.
- **Tests** (`tests/test_context_menu.gd`): staying open near the menu, closing off it without picking anything (directly and through Godot's input routing), touches never closing it, every right-click menu being a `ContextMenu`, and the closing click not reaching the world.

### The world menu

A right click in the world opens one menu, `GameScreen.world_menu` (`WorldMenu`, `ui/context_menu/world_menu.gd`), with every option for everything under the mouse, RuneScape style, each entry naming its thing. With bones and a Protoceratops hide in one spot and a small raptor standing on them it reads "Attack Small raptor (level 6)", "Take Bones", "Take Protoceratops hide", "Walk here", "Examine Small raptor", "Examine Bones", "Examine Protoceratops hide", "Cancel". It's presentation and input only: every entry sends an intent the server already takes (`attack`, `ground_take`, `gather`, `talk_to`, `station_use`, `bank_open`, `move_to`), or shows examine text without asking the server.

- **Gathering (`GameScreen.pick_all`):** the click ray is cast again and again, each time excluding what it last hit (`PhysicsRayQueryParameters3D.exclude`), and goes on through anything `GameScreen.see_through` (ground items, and click shapes on layer 2: creatures, NPCs, resource nodes, stations and other players). Other players are in the menu only for "Report <name>" ([reports](#reports)) and the [staff menu](#staff-tools): a left click (`pick`) goes through them. It stops at the first thing that isn't (the ground, a prop, a Stash Cave), so nothing behind the ground or a wall is listed, and after `WorldMenu.MAX_THINGS` + 1 hits (8 things and the ground). Each hit becomes a `Picked`, nearest first. `GameScreen.pick` (the left click, the hover label, the ability keys) is the same with one hit, so left clicks are unchanged.
- **Items on the ground:** each stack on the ground is its own entity (`ground_item`), so items lying in one spot are separate hits with separate entity ids, and "Take Protoceratops hide" sends `ground_take` for the hide even when the bones' box is drawn over it. No protocol change was needed.
- **Words:** each thing's action is `GameScreen.action_label` (its catalog's first menu label: "Take Bones", "Chop Fern tree", "Talk-to Grug", "Cook Camp fire", "Use Stash Cave"), and its examine is `examine_label` ("Examine " + its name; a Stash Cave has none). A left click's words (`left_click_label`) are the topmost thing's action, except after Use.
- **Order (`WorldMenu.arrange`):** every thing's action, nearest first, so the first entry is what a left click would do; then Walk here (to the point where the ray stopped); then, for each other player, "Staff menu <name>" (staff only) and "Report <name>" (everyone); then every thing's Examine in the same order; then Cancel. Entries with exactly the same words are shown once, the nearest thing's: three piles of bones are one "Take Bones", which takes the topmost. Things that have gone out of view drop out. Every right-click menu in the client (this one and the inventory, equipment and bank item menus) ends with Cancel, which closes it and sends nothing.
- **Nothing to interact with:** right-clicking plain ground still opens the menu, with only Walk here and Cancel. Walk here goes to the ground point that was under the mouse at the moment of the right click (the `Picked` is made then and kept in the entry), not wherever the mouse is when it's picked, and sends the same `move_to` as a left click there. If the ray hits nothing at all (the sky), the menu still opens: its Walk here has `Picked.nothing` set and, as a left click there would, does nothing.
- **Choosing:** `WorldMenu.chosen` gives the `Entry` (its label, `Kind` and the `Picked`) to `GameScreen.choose_world_entry`: an action goes to `act_on` (the same code as a left click with nothing in hand), Walk here to `click_ground`, Examine to `examine`. Cancel sends nothing. A right click after Use on an item only cancels the Use, as before.
- **Tests** (`tests/test_world_menu.gd`): the order, duplicates shown once, a heap cut to `MAX_THINGS`, which colliders the ray goes through, a raptor standing on bones and a hide giving every entry (through real physics) and Take on the hide taking the hide, a left click still acting on the topmost thing, Walk here, Examine and Cancel, a right click after Use, the empty-ground menu, Walk here going to the point under the mouse at the right click (after the camera turns and the mouse moves) with the same `move_to` as a left click there, the sky's menu sending nothing, and every right-click menu ending with Cancel. The per-kind tests (`test_combat`, `test_gathering`, `test_cooking`, `test_dialogue`) check each thing's entries.

### Hover label

A small label (`HoverLabel`, `ui/hover_label/`, added to `Hud` by the game screen) follows the mouse and says what a left click would do: "Chop Fern tree", "Attack Small raptor (level 6)", "Take Shells", "Craft Workbench", "Use Stash Cave", "Talk-to Grug", and after Use on an item, "Use Bones on Workbench", "Use Bones on Small raptor", "Use Bones on Grug" or, on the ground within 2 m of you, "Use Bones here". Nothing is sent to the server.

- **One answer for the click and the label:** `GameScreen.pick` sorts what's under a screen point into a `Picked` (creature, NPC, node, ground item, station, bank, point). `left_click_action` decides what a left click on it does (a `LeftClick`), and both `left_click` (which sends the intent) and `left_click_label` (the words) go by it. The words are the first entry of that thing's right-click menu, from the same catalog function. A bank has no menu, so its words are "Use " + `BankMarker.NAME`.
- **When it shows:** only over the world. Every mouse motion reaches `_input` first, and only reaches `_unhandled_input` if no panel took it, so the label hides over panels (controls that stop the mouse). It also hides over plain ground (a left click just walks), when the mouse leaves the window, and while a right-click menu or the make-X dialogue is open.
- **Placement:** 16 px right of and 20 px below the pointer (`HoverLabel.OFFSET`), flipped to the left or above it near the right or bottom edge, so it stays on screen. It never takes clicks (`MOUSE_FILTER_IGNORE`).
- **Cost:** at most one raycast a frame, and only when the mouse moved, the camera moved, or `HOVER_REFRESH_S` (0.15 s) has passed with the mouse still, since things walk under it. Otherwise it only moves the label (`hover_looks` counts the raycasts for tests).
- **Touch:** mouse motion made up from touches, and screen touches and drags, hide it and never count as hovering.
- **Tests** (`tests/test_hover_label.gd`): the words match each menu's first entry, and after Use; a left click sends what the label says; hidden with a menu or the dialogue open, over panels and for touches; raycasts only when something may have changed; placement near the edges.

## Client core (M0)

How the pieces fit, as built in the M0 client core task. The wire rules are in [networking.md](networking.md).

### Connecting

- `NetClient.connect_to_world(url, "dev:<name>")` opens the `WebSocketPeer`. When it's open the client sends `hello` (`Proto.PROTOCOL_HASH`, the ticket, `res://data/content_hash.txt` and the project version).
- Every server frame goes through `Proto.decode(frame, FROM_SERVER)` and comes out as typed signals: `welcomed`, `skills_received`, `entity_entered`, `entity_left`, `path_started`, `path_stopped`, `chat_received`, `system_message_received`, `xp_gained`, `levelled_up` and `kicked`. A frame that fails to decode, or a text frame, closes the connection with status 1002. Nothing is hand-encoded.
- Frames still waiting when the socket closes are read first, because a `kick` is often in the same poll as the close.
- Pings: four a second apart after `welcome` so the clock settles quickly (the server allows a burst of 3 and then 1 a second), then one every 5 s.
- Kicks: `refresh` shows "please refresh the page" (with a Refresh button that reloads it on the web); `shutdown` shows "The world is restarting." with Reconnect; `bad_ticket` goes back to the name box with a message; `misbehaving` shows an error with Reconnect. A close without a kick shows "Lost the connection" with Reconnect.

### Clock sync (`ClockSync`)

- Each pong gives a sample: `offset = (server_tick + tick_phase / 256) × tick_ms + rtt / 2 − received_at`.
- The target offset is the mean of up to 3 samples with the lowest round trip in the last 8, counting only samples within 20 ms of the best. One slow sample can't drag it.
- The offset in use **slews** towards the target at 5% of real time, so the estimated tick never jumps or runs backwards. It snaps only for the first sample or an error over 250 ms. A snap is reported, and the entity manager blends every entity across it.
- `welcome` counts as a rough first sample. Its round trip is from `hello` to `welcome`, plus one tick because it has no phase, so a real pong soon replaces it.

### Drawing entities

- `PathPlayback` is the server's `positionAt` in GDScript, in float64 and centimetres. Your own character is drawn at the estimated tick now; others are drawn 100 ms (2 ticks) behind.
- `MotionTrack` keeps the current path plus any that haven't started yet. A `path_started` for someone else usually arrives before the drawn time reaches its `start_tick`, so the old path plays until then and the switch is seamless. A `path_stopped` becomes a stationary "path" from its tick.
- Height is the ground you see, not the path's `y` (`Ground`, `client/world/ground.gd`). Players have no client physics.
  - The server's positions are on the navmesh, and Godot bakes the navmesh a little above the ground it was baked from: about 0.3 m in the valley, up to 0.8 m on slopes. Drawn at the path's `y`, everyone floated.
  - So players, creatures, NPCs, resource nodes, ground items and ground shapes are drawn at the height of the region's `HeightmapTerrain` under them (`height_at`, the same triangles it draws), or the water's surface where that is higher, as fishing spots are.
  - Only the drawn height moves: x and z, and everything the server decides, are unchanged. A point more than 1 m from the ground (standing on something that isn't the terrain) is left at its own height, and with no terrain (a greybox, tests) nothing moves.
- **Correction (`ErrorBlend`):** whenever a path is replaced or the clock snaps, the difference between where the entity was drawn and where the new numbers put it eases out over 150 ms (smoothstep).
  - This covers errors under 0.5 m too. Your own character is drawn ahead of the server, so a repath of it at 150 ms of latency lands up to about 0.6 m from where it was drawn, and a snap would show.
  - Errors under 1 cm are ignored, and errors over 20 m (a teleport) snap.
- **Measured:** two desktop clients agreed on both players' positions at the same ticks to 0.0 cm over 96 samples (62 of them while walking). At 150 ms of simulated latency, no frame moved anyone more than 15 cm except during one 75 ms frame hitch, and each own-character repath showed as one blend.

### Click to move

- A left click raycasts from the camera against the physics world (the terrain's collision, and the colliders of banks and ground items). On the ground, the client shows the `ClickMarker`, turns your character to face the point at once and sends `move_to` with the point in whole centimetres. **It doesn't move until `path_started` arrives.**
- A left click on a Stash Cave (any collider under a `BankMarker`) sends `bank_open` with that bank's index (`BankMarker.all_in`, scene-tree order, as the exporter numbers them); on a ground item, `ground_take`. The server walks you there. A right click on a ground item lists Take and Examine for it in [the world menu](#the-world-menu).
- The marker clears on your own `path_stopped`, unless that stop's tick is before the tick when the click was sent (that stop is the end of an older path).

### Camera (`OrbitCamera`)

- Middle drag orbits; the wheel zooms. Pitch is clamped to 12–80° and distance to 4–30 m.
- The arrow keys orbit at up to 120°/s (turn) and 70°/s (tilt), easing in and out over about a fifth of a second, so a tap nudges the view and a hold turns it smoothly. Left and right turn the same way as dragging the mouse.
- The camera follows your character smoothly, and is pulled in front of any collision between it and you, so it never ends up underground.
- **Cave cutaway:** a cave's roof and walls are in the `camera_cutaway` group, each a body with a box collision shape. While the point the camera looks at is under one of them (inside its footprint and below its underside, which only the roof allows), every one the line from that point to the camera passes through is cut away. It's hidden and taken off the physics layers, so it neither pulls the camera in nor catches clicks, and it comes back when it's out of the way or you walk out. Rock not in the way stays, so with the camera tilted low under the roof you see the roof.
- The greybox's cave (Grug's) uses it. It's 9 m high, but the default camera sits about 10 m above you, over the roof. Near a wall, the default angle also puts the camera behind the wall. Without the cutaway, both pulled the camera right in on you. Presentation only; the server knows nothing of it.

### Chat

Local chat as the client shows it. The rules (40 m, the rate limit, cleaning, the filter, mutes) are all the server's: see [world-server.md](world-server.md#local-chat).

- **Chat box** (`ChatBox`, bottom left): the last 50 lines (`ChatLog`), each the speaker's name then the text. A role badge (`[Mod]`, `[Admin]` and so on) goes before the name for anyone who isn't a normal player; that's always nobody until M1. Your own name is yellow and others' are blue. Another player's name is a link (`push_meta`, with the speaker's entity id and name): clicking it opens the [report window](#reports) (`ChatBox.name_clicked`). `system_message` lines (only "you're muted" so far) show in red, with English text chosen by the client from the message key.
- **Plain text only:** player text is added with `RichTextLabel.add_text`, which never parses BBCode, and BBCode is off on the label. `[color=red]hi[/color]` shows exactly as typed. There's nothing to escape, so nothing can be escaped wrongly.
- **Typing:** Enter opens a one-line input; Enter sends (an empty or all-space line just closes it) and Esc cancels. The input is capped at `chat.max_chars` from `data/progression.json` (120), which Godot counts in code points like the server does; the server still checks. While the input is open, keys go to it and the camera ignores the arrow keys. Clicks on the game still walk: a click takes the focus away, so the input takes it straight back.
- **Speech bubble** (`SpeechBubble`, a `Label3D` on the player view): your latest line over your head for 5 s, in yellow with a dark outline, word-wrapped at 420 px, at a fixed size on screen so it reads at any camera distance. A new line replaces it. It's a child of the player's view, so it follows them and goes when they leave view. `Label3D` doesn't parse BBCode either.
- **Emoji** arrive and are sent fine, but the default font has no emoji, so they show as a box in the chat box and as nothing in a bubble. An emoji fallback font is a later job.

### Items

The rules are the server's ([world-server.md](world-server.md#items)); the client shows your items and sends intents.

- **Panels** (bottom right): the Inventory (30 slots, five to a row), Equipment and [Skills](#skills) panels share one tab bar (`Hud/Items/Tabs`): one panel at a time, and pressing the open one's button closes it. Each panel is its own scene.
- **State:** `GameScreen.items` (`PlayerItems`) follows `inventory_changed` and `equipment_changed`; it's cleared on `welcome` (the server sends everything straight after) and on a disconnect. The panels redraw when it changes. There are no item icons yet: a slot shows the item's name, and a stack's quantity in the corner (`12K`, `3M` past 100,000 and 10 million).
- **Clicks:** a left click does the item's first option from `data/items.json` (worn items: Remove), except that a left click never drops: an item whose first option is Drop is examined instead. A right click opens a menu of every option ("Equip Pelt loincloth", …, "Cancel"). Dragging an inventory item onto another inventory slot sends `item_move`. Clicks on the panels never reach the ground.
- **Intents:** `item_action` carries the item id the slot shows, so a click on a slot that changed meanwhile does nothing. Nothing changes on screen until the server answers. `item_refused` shows in the chat box in red ("You don't have enough inventory space.", "You need level 5 Defence to wear that.", "You don't have enough room in your bank.", "You can't reach that.", "Too late, it's gone.").
- **Examine** shows the item's examine text from the client's data in the chat box, in plain colour, without asking the server.
- **Worn items** are drawn on the caveman: `entity_enter.worn` and `worn_changed` give the worn pieces and the weapon or tool in his hand ([The caveman](#the-caveman), `CavemanModel.apply_worn`). The character screens' preview wears the starting kit (`ItemCatalog.starting_worn`).
- **Tests** (`tests/test_items.gd`): the catalog, `PlayerItems`, dispatch of the item messages, both panels' slots and menus, left clicks and drags, refusal text, the HUD's tabs, and worn gear on the caveman.

### Gathering

The rules are the server's ([world-server.md](world-server.md#gathering)); the client draws nodes and sends `gather`.

- **Nodes** arrive as `entity_enter` with kind `resource_node` and the node id as `type_id`. The `EntityManager` keeps a `ResourceNodeView` for each: the node's model, the mesh named after its id in `trees.glb`, `rocks.glb` or `gathering_spots.glb` ([art.md](../design/art.md#the-starting-valley)). `node_state` swaps it for the `<id>__depleted` mesh (a stump, a mined-out scatter of chips, a dug-out pit, a picked patch). Trees and rocks cast shadows; flat spots don't. A node with no model (a new one before its art) falls back to greybox shapes in the data's colours.
- **Clicks:** each node has a `StaticBody3D` click shape on physics layer 2 with its entity id. A left click that hits one sends `gather` (the action, "Chop"), turns you to face it and clears the click marker; a right click lists "Chop Fern tree" and "Examine Fern tree" in [the world menu](#the-world-menu). Examine shows the node's text in the chat box without asking the server. The camera's collision ray and the demo walk only look at layer 1, so nodes don't pull the camera in.
- **Animation:** between `gather_started` and `gather_stopped`, a player faces the node and plays the skill's gathering animation (chop, mine, dig, fish or pick, or `make` for anything else), one 0.9 s loop per swing, with the tool landing halfway ([The caveman](#the-caveman)). The tool in his hand is the one the server gathers with (`gather_started.tool_id`, owner 2026-12-07): it takes the main hand's place until `gather_stopped`, then his equipped weapon or tool is back (`PlayerView.held_while`). A new `gather_started` with another tool swaps it without restarting the swing. A newcomer gets `gather_started` straight after a gathering player's `entity_enter`.
- **Messages:** `gather_message` is worded in the chat box with the node's action and tool from the data (`ChatLog.gather_text`): "Your inventory is full.", "You need an axe to chop that.", "You need level 15 Lumberjacking to chop that.", "You need level 30 Lumberjacking to use your obsidian axe.", "You need a better pick to mine that.", "You can't reach that." in red, and "There's nothing left to chop here." in plain colour.
- **Fishing spots** are drawn as their model with a ripple ring spreading from it; used up, the ring stops (the fish moved off).
- **Web export:** `data/nodes/*.json` and `data/recipes/*.json` are in each preset's include filter.
- **Tests** (`tests/test_gathering.gd`): the catalog, node views (position, click layer, used-up looks), the entity manager following nodes, `node_state` and gathering, the swing, every message's text, dispatch of the new messages, and the game screen sending `gather`, examining and opening the menu. `tests/test_valley.gd`: every node in `data/nodes/` has a model and a used-up model and swaps between them, every valley mesh keeps to its budget and the palette, the stations show their models, and the dressed region (ground, props, cave cutaway, scatter and its budget, nothing cosmetic that collides).

### Combat

The rules are the server's ([world-server.md](world-server.md#combat)); the client draws creatures and fights and sends `attack` and `set_stance`.

- **Creatures** arrive as `entity_enter` with kind `creature` and the creature id as `type_id`. The `EntityManager` keeps a `CreatureView` for each: its model ([Creatures](#creatures)) in the colour and scale from `CreatureCatalog`, labelled "Small raptor (level 6)" or "Protoceratops (level 8)", moved by its paths like a player. A dead one falls and lies there until `entity_leave` takes the body away.
- **Clicks:** each creature has a `StaticBody3D` click shape on the node layer (2) with its entity id and a `creature` meta. A left click sends `attack`, turns you to face it and clears the click marker; a right click opens "Attack Small raptor (level 6)", "Examine Small raptor", "Cancel". Examine shows its text without asking the server.
- **Hits:** each `hit` puts a `HitSplat` over the target (a red number, or a blue 0), rising and fading over a second, sets the target's `HpBar`, and plays the attacker's swing (a player's attack animation for the weapon he holds; a creature's bite or headbutt). A player or creature that's hit while standing still flinches. Fighters face their target (`combat_target`) while standing.
- **Shots** (M5): each `projectile` adds a `ShotView` to the `EntityManager`: a small grey ball arcing from the shooter (1.2 m up) to the target (0.75 m up) over 0.3 s, following both as they move, then gone (or at once if either leaves view). It's cosmetic: the server already decided the hit, which arrives as its own `hit`.
- **Casts** (M5, Voodoo): a charm stone's `projectile` is the same `ShotView`, but a smaller glowing ball (unshaded, emissive) in the charm's colour (bone ivory, shell pink, tooth amber; `ShotView.CHARM_COLOURS`), arcing higher (0.9 m). `rooted` puts a purple ring at the creature's feet until its `until_tick` (`CreatureView.show_root`). `blast` adds a `BlastView` at the target: a purple ring that grows to the blast's radius and fades over 0.45 s.
- **HP bars** (`HpBar`): green over red, facing the camera and drawn over everything, between a player's head and name. They show while the entity is hurt and for 5 s after any hit, and never while it's dead. `hp_changed` updates them.
- **Death and respawn:** `died` lays the entity down (a player plays `die` and stays down); `respawned` stands a player up at the respawn point with no blend (`PlayerView.teleport`) and a full bar. Your own death shows "Oh dear, you are dead!" in red, and coming back "You come round, none the worse for it."
- **Combat levels** show in players' labels ("Grug (level 12)"), from `entity_enter.combat_level` and `combat_level`; yours also in the skills panel's total line and the combat panel.
- **Combat panel** (`CombatPanel`, the Combat tab beside Skills): combat level, Hitpoints (exact, from `own_hp`), your weapon ("Bone club (crush, every 2.4 s)", "Fern slingshot (ranged, every 2.4 s, 10 m)" or "Fern staff (voodoo, every 2.4 s, 8 m)", from the item data's `weapon` block), the Attack and Defend stance buttons, and an Auto retaliate toggle. A button only sends `set_stance` (the toggle `set_auto_retaliate`); each shows what the server last sent (`stance_changed`, `auto_retaliate_changed`). HP also shows at the bottom right, over the tabs.
- **Messages:** `combat_message` ("You can't reach that.", "It's already dead.") and `ranged_message` ("You have no shot left.", "Flint shot is too good for your Fern slingshot to fire.", and for a staff "You have no charm stones left.", "Shell charm stone is too good for your Fern staff to cast.", "Your Fern staff can't cast Stone shot.") in red; `kit_added` ("You've been given some new starting gear: Bone club.") as a green notice.
- **Tests** (`tests/test_combat.gd`): the catalog (and that its file has no stats), creature views, HP bars and splats, combat levels on labels, the entity manager following a fight, a death and a respawn, dispatch of the new messages, and the game screen attacking, examining, the menu, HP, the stance toggle, the weapon line and the chat lines. `tests/test_ranged.gd`: dispatch of `projectile` and `ranged_message`, a `ShotView`'s arc and end, the ranged chat lines, the slingshots' examine text, and the game screen drawing a shot, showing the slingshot's line and the shot in the ammo slot. `tests/test_voodoo.gd`: dispatch of `rooted` and `blast`, a charm stone glowing and arcing higher, the root ring until it ends, the blast burst growing and fading, the staff chat lines, the staffs' examine text, and the game screen drawing a cast, a bind and a blast.

### Abilities and ground shapes

The rules are the server's ([world-server.md](world-server.md#abilities)); the client shows the keys and their cooldowns, sends `use_ability`, and draws what comes back.

- **Ability bar** (`AbilityBar`, bottom centre of the HUD): four buttons, "1 Dash", "2 Leap" (or Knockback shot, or Bind), "3 Brace", "4 Bleed" (or Blast), each showing what the server last said is on that key (`abilities`), named from `AbilityCatalog`, with its description as a tooltip. A key with nothing on it (key 4 without the dagger or the Raptor's eye staff) shows "-" and is disabled. While a key cools down a dark shade covers it, draining from the top, with the whole seconds left (rounded up), worked out from its `ready_tick` and `cooldown_ticks` against the estimated server tick. An armed special glows gold. The buttons never take keyboard focus, so 1–4 always reach the game. A cooling-down key can still be pressed: the server says no.
- **Keys and clicks only ask** (`use_ability_key`): key 1 sends the ground point under the mouse (in centimetres); key 2 the creature under the mouse, or 0 for the one you're attacking; keys 3 and 4 nothing more. Holding a key down doesn't repeat it.
- **Aiming a dash:** with the mouse off the world, or from the bar's button (touch), key 1 starts aiming instead: a label near the top says "Dash: click or tap where to go", the hover label says "Dash here", and the next left click or tap on the ground sends it. Esc or a right click stops aiming.
- **Feedback:** `ability_used` puts a coloured ring round that entity's feet for its effect (at least 0.3 s): white for a dash, orange for a leap, blue while bracing, red for a bleed strike, sand for a knockback shot, purple for a bind or a blast. Your own dash or leap clears the click marker. `ability_message` notes show in red in chat ("That isn't ready yet.", "Pick a creature to fight first.", "That's too far away.", "You're already close enough.", "Something's in the way.", "You can't do that just now.", and "You have nothing on that key with what you're wielding."). A dash or leap moves you by its `path_started` like any walk.
- **Ground shapes** (`GroundShapes`, under the world): each `ground_shape` is drawn flat just above the ground at its origin, turned to its facing, as a faint red area with a brighter fill that grows from the origin (along its length, for a line) until its land tick, then it's removed. Circles and cones are fans, rings a band with an empty middle, lines a strip starting at the origin. Who it hits is the server's.
- **Tests** (`tests/test_abilities.gd`): the catalog; the bar's keys, cooldown shade and seconds, an empty key 4 and an armed one; keys, the keypad and the bar sending only `use_ability` (no repeats); aiming a dash and cancelling it; an aimed click sending the point under it; the ability notes and the bracing ring; a shape's place, facing, fill and removal on its land tick, and every kind's mesh. `test_proto_roundtrip.gd` covers the new messages.

### Cooking and eating

The rules are the server's ([world-server.md](world-server.md#making-things-cooking), [Eating](world-server.md#eating)); the client draws stations, shows the make-X dialogue and sends `station_use`, `make` and `item_action(eat)`.

- **Stations** are part of the region scene: `StationMarker`s (`regions/markers/station_marker.gd`, with a `station_id`) instancing a station scene, such as `camp_fire.tscn` (`CampFire`, which adds a flickering light) or `knapping_stone.tscn`. Their click shapes are on physics layer 2, so the ground ray ignores them. `StationMarker.all_in(region, id)` numbers each kind as the exporter does, and `RecipeCatalog.kind_of(id)` gives its `StationKind`. A left click sends `station_use` (no item) and turns you to face it; a right click lists, for a camp fire, "Cook Camp fire" and "Examine Camp fire" in [the world menu](#the-world-menu) (`RecipeCatalog.station_menu_labels`). Nothing in the game screen is per kind.
- **Use:** an item's `use` option (a left click on raw fish) doesn't ask the server: it puts the game screen in use mode (`GameScreen.use_slot`, `use_item`) with "Use Raw lungfish on…" at the top of the screen. The next left click on a station sends `station_use` with that slot and item; on a creature or resource node, `item_use_on` with its entity, and on the ground within 2 m of you (`GameScreen.USE_HERE_M`), `item_use_on` with target 0 (used where you stand), and the server says what happens ([Quests](#quests)); on a ground item or bank, or on another inventory item, it says "Nothing interesting happens."; on the ground further off it just walks; a right click cancels.
- **The make-X dialogue** (`MakeDialog`, added to `Hud` by the game screen) opens on `make_menu`: "What would you like to cook?", then a row per recipe with the output's name, what it uses when that's more than one of one item ("Flint, Logs", `MakeDialog.inputs_for`), and 1, 5, All and X buttons (X asks for a number). A recipe above your level (from `PlayerSkills`) is greyed out with "(level 20 Cooking)". Choosing sends `make` and closes it; any click in the world closes it too.
- **Animation:** between `make_started` and `make_stopped` a player faces the fire and plays the `make` animation.
- **Messages** (`ChatLog.make_text`, `ate_text`): "You cook the lungfish." and "You accidentally burn the lungfish." in plain colour; "You need level 20 Cooking to cook that.", "You don't have anything you can use here.", "Your inventory is full." and "You can't reach that." in red; "You eat the lungfish. It heals 3 hitpoints." (without the second sentence when it healed nothing).
- **Eat** (a left click on cooked food) sends `item_action` with `eat`.
- **Tests** (`tests/test_cooking.gd`, and station export in `tests/test_region_export.gd`): the recipe, node and item data the client reads, the fishing spot's look, the dialogue (greying, 1, 5, All and X), every message's wording, and the game screen's station menu, use mode, `station_use`, `make` and eat.

### Herbology and boosts

The rules are the server's ([world-server.md](world-server.md#boosts-herbology), [herbology.md](../design/herbology.md)). Brewing goes through the same make-X flow as cooking.
- **Herb patches** are resource nodes with the `herb_patch` shape (`ResourceNodeView`): a tuft in the node's colour that flares out from the ground, and a short stub in its used-up colour once picked clean. `NodeCatalog` loads the nodes file of every skill that has one, not only the gathering group, so Herbology's are found. The right-click is "Pick Horsetail patch". Herbs need no tool, so their gather messages never mention one.
- **The Brewing pot** is a `StationMarker` scene (`regions/markers/brewing_pot.tscn`: a clay pot on three stones, with a green brew and a click shape on layer 2) with `station_id = "brewing_pot"`. The station menu reads "Brew Brewing pot".
- **Drink** (a left click on a tonic) sends `item_action` with `drink`.
- **Boosts:** `PlayerSkills` keeps the last `boosts` (`set_boosts`, `boost`, `boosted_level`, `boost_ends`) and `tick_hz` from welcome, which also clears them.
  - The skills panel shows a boosted skill as "boosted/real" in green ("3/1"). Its hover text adds "Boosted to 3 (+2): 4:59 left", redrawn twice a second from the server tick (`NetClient.server_tick_now`).
  - A green line under the HP label shows every boost and its time left, counting down each frame ("Strength +2 4:59   Defence +2 3:12"). It's hidden with none, and always on screen, so it's touch-safe.
- **Messages:**
  - `ChatLog.drank_text`: "You drink the strength tonic."
  - `ChatLog.boost_text`: "Your Strength boost has worn off." and "You already feel stronger than that."
  - `make_text` gives "You brew a strength tonic." from the recipe's action.
- **Tests** (`tests/test_herbology.gd`):
  - The recipe, station, node and item data.
  - The greybox's brewing pot.
  - The herb patch's look, picked and grown back.
  - Every message's wording.
  - `PlayerSkills` boosts and time left.
  - The skills panel's "3/1".
  - The game screen sending drink, then showing the boost and clearing it when it wears off.

### Crafting

Crafting goes through the same make-X flow as cooking ([world-server.md](world-server.md#making-things-cooking)), with nothing per kind in the game screen.
- **The Workbench** is a `StationMarker` scene (`regions/markers/workbench.tscn`: a log bench on two legs with a hide, shells and a stone on it, and a click shape on layer 2) with `station_id = "workbench"`. The station menu reads "Craft Workbench".
- **Use:** hides and small teeth have the `use` option, for the workbench. Shells don't: they're the money, so a left click on them stays harmless (examine), and shell jewellery is made by clicking the workbench.
- `make_text` gives "You craft a hide tunic." from the recipe's action.
- **Tests** (`tests/test_crafting.gd`): the recipe, station and item data (the renamed starters included), and the greybox's workbench.

### The bank and ground items

The rules are the server's ([world-server.md](world-server.md#the-bank)).

- **Bank panel** (`BankPanel`, `Hud/BankPanel`, left of the inventory): opens on `bank_opened` and closes on `bank_closed` (you walked away) or its Close button. `GameScreen.bank` (`PlayerBank`) follows `bank_opened` and `bank_changed`. The grid scrolls, eight to a row, and shows only filled slots (the bank has no gaps), with the count used out of 400.
- **Amounts:** buttons 1, 5, 10, X (type an amount; it's remembered) and All, shared by withdrawing and depositing. A left click on a bank item sends `bank_withdraw` with that amount; a right click offers Withdraw-1, -5, -10, -X (once typed), -All and Examine. "All" is 2,147,483,647: the server takes what there is.
- **Depositing:** while the bank is open, the inventory panel's `banking` is set: a left click on an inventory item sends `bank_deposit` with the chosen amount, and its menu offers every amount instead of the item's own options. The inventory tab opens with the bank. Deposit inventory and Deposit worn items send `bank_deposit_all`.
- **Ground items** (`GroundItems`): each `ground_item` becomes a `GroundItemView`: the item's ground model from `items.glb` (`ItemModels.ground_mesh`, in the shared `palette.tres`), the item's name (and a stack's amount) over it, and a box collider a little bigger than the model (at least 0.4 × 0.3 × 0.4 m) to click. Removed on `entity_leave`, `welcome` or a disconnect.
- **Tests** (`tests/test_bank.gd`, `tests/test_region_export.gd`): `PlayerBank`, the panel's grid, amounts, menus and buttons, depositing from the inventory, ground items coming and going, the game screen opening and closing the bank, dispatch of the new messages, and banks numbered the same way by the exporter and the client.

### NPCs and dialogue

The rules are the server's ([world-server.md](world-server.md#npcs-and-dialogue)); the client never sees a dialogue file, only the line being shown.
- **NPCs** (`entities/npc/npc_view.gd`, `NpcView`): an `entity_enter` of kind `npc` becomes the caveman placeholder (`CavemanModel`) in the look and worn items from `client/data/npcs.json` (`NpcCatalog`), with its name in yellow over it and a click shape (on `ResourceNodeView.CLICK_LAYER`, with the entity id in its meta). `npc_facing` turns it. `EntityManager` keeps them apart from players and creatures.
- **Clicking:** a left click is Talk-to (`talk_to`), and the hover label says "Talk-to Grug". A right click lists Talk-to and Examine (the examine text in chat) in [the world menu](#the-world-menu).
- **The dialogue box** (`ui/dialogue/dialogue_box.gd`, `DialogueBox`, in `Hud` at the bottom, just right of the chat box): the NPC's name and the line, then up to four numbered option buttons, or "Click here or press Space to continue". It opens on `dialogue` (replacing whatever line was there, and hiding the ability bar and closing the make-X dialogue), and closes on `dialogue_closed`, a new connection or a disconnect.
  - Options are picked by clicking or tapping them, or with 1–4. Space or a click on the box continues. Esc or the × closes it (`dialogue_reply` with close). Each answer names the line's step, and the box sends at most one answer per line, so a double press can't skip a line.
  - Touch: every action is a button or a tap on the box; nothing needs hover or a key.
  - `dialogue_message` goes to chat: "You can't reach them.", "You don't have enough inventory space.", "You don't have the Bones any more." or "You can't do that just now." (`ChatLog.dialogue_text`).
- **Trying it locally:** start the world with `-dev-tickets`, walk to Grug at the greybox's cave mouth (north-west of the spawn) and click him. With `-dev-commands`, `::npc grug` puts one beside you ([world-server.md](world-server.md#dev-commands)).
- **Tests** (`tests/test_dialogue.gd`): the NPC catalog (with Grug), the view and its facing, the entity manager, left click and the hover label, the box's lines and answers (Space, 1–4, clicks, nothing after it's closed), Esc and ×, the chat lines, and a new connection closing the box. `tests/test_region_export.gd` covers exporting NPC markers.

### Skills

What the player sees of [XP and levels](world-server.md#xp-and-levels). The server owns XP and levels; the client only shows them.

- **`PlayerSkills`** keeps your XP per skill from `skills` (on joining) and `xp_gained`, and works out each level, the progress through it and the total level with `Progression`, the same curve as the server's.
- **Skills panel** (`ui/skills/skills_panel.tscn`, `SkillsPanel`), opened and closed with the Skills button in the HUD's tab bar, beside Inventory and Equipment: every skill in `data/skills.json` order in two columns, each with its level and a thin progress bar, and the total level. Hovering a skill shows its XP, the XP for the next level and how much is left ("Maximum level" at 100). A boosted skill shows "boosted/real" in green, and its time left on hover ([Herbology and boosts](#herbology-and-boosts)).
- **XP drops** (`XPDrops`, top right): "+25 Lumberjacking XP" for each `xp_gained`, rising and fading over 1.6 s. Drops that arrive together stack instead of overlapping.
- **Level-ups** go in the chat box as a green game line: "Congratulations! You've reached level 10 in Lumberjacking." (`ChatLog.level_up_text`).
- **Trying it locally:** start the world with `-dev-tickets -dev-commands` and type `::xp lumberjacking 1830` in chat as a dev player ([world-server.md](world-server.md#dev-commands)).
- **Tests** (`tests/test_skills.gd`, `test_progression.gd`): skills from data, levels, progress and hover text at level 10 and 100, the panel, drops, the level-up line, the net signals, and the game screen putting them together.

### Hunting

What the player sees of [Hunting](world-server.md#hunting); the server owns the task, the kills and the points.

- **Task tracker** (`ui/hunting/hunt_tracker.gd`, `HuntTracker`, made by the game screen at the top left, under the debug line): "Hunting task", the creature and the kills left ("Small raptor: 17 left"), and "Hunt points: 40 · streak 3", from each `hunt_state`. Hidden without a task. It ignores the mouse and touches, so it never blocks a click on the world.
- **Skills panel:** the same points line below the totals (`SkillsPanel.set_hunt`), so the points show without a task.
- **Chat lines** for each `hunt_message` (`ChatLog.hunt_text`): a task finished (a notice), a skip refused, and "You need Hunting level 40 to hurt the small raptor." Lines for a task given, checked or skipped are there too, but the server words those in Krag's dialogue now. Hunting XP shows as an XP drop like any other.
- **Getting a task:** talk to Hunt Master Krag by the spawn camp fire ([world-server.md](world-server.md#hunting)); his lines come in the dialogue box like any NPC's.
- **Tests** (`tests/test_hunting.gd`): the net signals, the tracker showing and hiding, every chat line, and the game screen putting them together.

### Quests

What the player sees of [quests](world-server.md#quests) ([design](../design/quests.md#the-quest-journal)). The server owns every stage; the client only shows them.

- **`QuestCatalog`** (`QuestCatalog.shared()`, from `res://data/quests.json`): names, start, journal and complete text, requirements, rewards, and a kill stage's count. Nothing about what moves a stage on.
- **`PlayerQuests`** keeps each quest's stage and progress and your quest points from `quests` (on joining), `quest_changed` and `quest_complete`, and sorts quests into not started, in progress (stage 1–50) and complete (255). `journal_bbcode` writes the journal so far: the start text and "Needs: …" (levels, earlier quests, Premium) before it's started; each stage reached, earlier ones greyed and the current one with kill progress ("(2/3)"); and the complete text. Quest text is escaped so it can't open BBCode tags.
- **Journal** (`ui/quests/quest_panel.tscn`, `QuestPanel`), opened with the Quests button in the HUD's tab bar, beside Combat: your quest points, then In progress, Not started and Complete sections (yellow, red and green rows, each at least 30 px tall), and under them the picked quest's journal in a `RichTextLabel`. A row is picked with a click or a tap; nothing needs hover. A quest the server knows that this client's data doesn't shows by its id.
- **Messages:** starting a quest puts "You've started a new quest: …" in chat (green). `quest_complete` shows the `QuestCompleteBox` at the top centre ("Quest complete!", the quest, its rewards from the catalog, and a note if some went to the bank or the ground) for 8 s, fading over the last second, or until it's clicked or tapped, plus "Quest complete: … Quest points: n." in chat. `quest_message(nothing_happens)` is "Nothing interesting happens."; the reasons dialogue couldn't start a quest are system lines such as "You need level 5 Lumberjacking to start …" (`ChatLog.quest_text`).
- **Trying it locally:** `data/quests/` has no quests until M6 wave 2. With quests in it, start the world with `-dev-tickets -dev-commands` and type `::quest start <id>` ([world-server.md](world-server.md#dev-commands)).
- **Tests** (`tests/test_quests.gd`, and Use in `test_hover_label.gd`): the catalog and reward lines, `PlayerQuests` sorting and the journal at each stage, escaping, the panel's sections, rows, journal and points, the complete box, dispatch of the four messages, and the game screen putting them together.

### Staff tools

Staff (moderator and up) get a "Staff menu Player123" entry when they right-click another player. It's presentation only: the server checks the actor's fresh role and rank on every action and refuses anything else ([security.md](security.md#staff-actions)).

- **Who sees it:** `GameScreen.is_staff()`, from `own_role` (sent once on joining). It only decides whether the entry is shown; a normal player who sends a staff intent anyway is refused and audited.
- **Click boxes:** every other player's `PlayerView` has a "Click" `StaticBody3D` (`CLICK_SIZE`, 0.8 × 1.9 × 0.8 m) on the click layer, so the world menu finds them (`PlayerView.entity_of`). Your own view has none.
- **The window** (`StaffWindow`, `ui/staff/staff_window.gd`, top centre of the HUD): choosing the entry sends `staff_open`; the server answers `staff_panel` and the window opens with the player's name and role, whether they're muted and for how long, and buttons: "Mute 1 hour", "Mute 24 hours", "Mute 7 days", "Mute permanently" (or "Unmute" if they're muted), "Kick", "Teleport to them", "View items". Each button sends its intent (`staff_mute`, `staff_kick`, `staff_teleport`, `staff_view_items`) and closes the window.
- **Items** (`StaffItemsWindow`, `ui/staff/staff_items_window.gd`): `staff_items` opens a read-only list of the player's inventory, equipment and bank ("Name × qty"), named from `ItemCatalog`.
- **Chat lines** (`ChatLog.staff_result_text`, `ChatLog.mute_text`): "Muted Ugg for 24 hours.", "Kicked Ugg.", "Teleported to Ugg.", "You can't do that to Ugg: they rank the same as you or higher.", "You can't do that: you aren't staff."; for the muted player, "A staff member has muted you for 7 days. Nobody hears your chat until then.", "A staff member has lifted your mute. You can chat again." and, when they try to talk, "You're muted: nobody hears your chat for another 1 hour."
- **Kicked:** `kick(kicked)` shows "A staff member removed you from the world. You're saved where you stood." with "Log in again".
- **Teleport:** the server's `path_stopped` puts you there; the client snaps any jump of 20 m or more instead of sliding.
- **Tests** (`tests/test_staff.gd`): click boxes on other players and not you; the menu entry for staff and not for a premium player, and that it sends `staff_open`; the window's buttons for a muted and an unmuted player and the intents they send; the items window; the chat lines; the kicked overlay. `tests/test_launch_options.gd`: the `role` option and dev ticket.

### Reports

Anyone can report another player: "Report Player123" in the [world menu](#the-world-menu), or a click on their name in the chat box. Both open the same window. It's presentation only: the server finds the player, refuses yourself, keeps the limit and sends the report with the chat you were sent ([security.md](security.md#reports)).

- **The window** (`ReportWindow`, `ui/report/report_window.gd`, top centre of the HUD, like the staff window): "Report Ugg", the platform's five reasons as radio buttons (Cheating, Harassment, Offensive name, Inappropriate chat, Other), an optional one-line details box (capped at `reports.details_max_chars`, 200, from `data/progression.json`), a note that the chat you've seen goes with it, and Cancel and "Send report" (off until a reason is picked). Send sends `report_player` with the entity id (from the click box, or the chat line's speaker), the name and the details, and closes the window. It never opens for yourself.
- **Chat lines** (`ChatLog.report_result_text`): "Thanks, your report about Ugg was sent. Staff will look at it." in plain colour; in red, "You can't report yourself.", "There's nobody called Ugg to report.", "You've sent a lot of reports. Try again later.", "Your report couldn't be sent just now. Try again."
- **Tests** (`tests/test_report.gd`): the menu entry for a normal player and the window it opens, the reasons, Send needing a reason, the intent it sends; clicking another player's name in the chat box (and not your own) opens it with their entity; the result lines. `test_staff.gd` and `test_world_menu.gd` have "Report Ugg" in their menus.

### Sound

Every sound is synthesised from a recipe ([content-pipeline.md](content-pipeline.md#sound), [ADR 0024](../decisions/0024-synthesised-sound.md)). The client plays them for what the server sends and for what it already draws. It decides nothing (rule 2), and nothing about sound goes to the server.

| Sound | Plays when | Where |
|---|---|---|
| `step` | A moving player's foot lands in the walk or run animation: every `PlayerView.RUN_STEP_M` (0.7 m) running or `WALK_STEP_M` (0.53 m) walking along the path the server sent, which is where the animation puts a foot down (and how far the planted foot travels, so it never slides). `PlayerView.stepped`, through `EntityManager.footstep`. | At their feet |
| `hit`, `miss` | `hit`, with an amount above 0 or of 0 (`SoundMap.for_hit`) | At the target |
| `death` | `died` (players and creatures) | At them |
| `chop`, `mine`, `dig`, `splash`, `pick` | The bottom of each gathering swing (`PlayerView.STRIKE_AT`, halfway through each 0.9 s swing, where the animation's tool lands) between `gather_started` and `gather_stopped`, by the node's skill (`SoundMap.for_gather`). Angling splashes only on every third swing. Making things at a station is quiet. `PlayerView.struck`, through `EntityManager.gather_struck`. | At the player |
| `eat` | `ate` | Flat |
| `level_up` | `level_up` | Flat |
| `click` | Any button's `pressed`, and any `PopupMenu`'s `index_pressed` (every right-click menu), hooked as nodes enter the tree (`UiSound._on_node_added`) | Flat |
| `ambient_valley` | Looping from the region's load (`SoundMap.ambient_for`; every region is the valley for now) | Flat |

The gathering strikes and footsteps follow the client's own cosmetic animation, not a server tick: the server doesn't send each swing, and doesn't need to.

**Not sounded yet:** making things at stations (`make_started`), drinking (`drank`), shots and casts (`projectile`), abilities, creature footsteps, quest completion and respawn. They'd each be a recipe and a line in `SoundMap` and `SoundPlayer`; the server already sends all of them.

- **In the world** (`SoundPlayer`, a child of the game screen): a pool of `VOICES` (12) `AudioStreamPlayer3D`s with inverse-distance fading (full loudness within `UNIT_M`, 6 m) cut off at `RANGE_M` (30 m). A sound further than that from you isn't played at all. If every voice is busy, a new sound takes the oldest voice, except footsteps, which wait. Each sound's pitch varies by up to ±6% so repeats don't sound the same.
- **The listener** (`AudioListener3D`) stands at your character's head and turns with the camera, so your own sounds are as loud at any zoom, and left and right match the screen.
- **Flat sounds** (`UiSound`, the `Sound` autoload) play through 4 `AudioStreamPlayer`s; it outlives screen changes, so the character and world screens click too.
- **Settings** (`SoundSettings`): one volume (0–100%, default 80%) and a mute, on the Master bus. The bus gets the volume squared (50% is −12 dB), so the slider feels even. They're kept on this device by `SettingsStore`: `localStorage` on the web (`udg.sound.volume`, `udg.sound.muted`), `user://settings.cfg` on the desktop. A blocked `localStorage` (private browsing) keeps the setting until the page closes. Odd saved values fall back to the defaults.
- **The Settings window** (`SettingsPanel`): the HUD's Settings button at the top right (left of Characters and Log out when they show) opens it, with the Volume slider and Mute all sound. Changes are heard at once and saved.
- **Browsers block audio until the first click, tap or key.** Godot's web audio resumes its `AudioContext` on the first input event, so nothing extra is needed: the ambient loop, already started, is heard from that moment. Tried by suspending the context by hand, then clicking the ground: it resumed.
- **On the web** (single-threaded, [ADR 0013](../decisions/0013-region-streaming-web-threads.md)) Godot plays sounds as Web Audio samples. It registers each one the first time it plays, which made that first play late, so `UiSound.register_all` registers every sound at start. Godot loops a sample by restarting it when it ends; at an 8 s loop that's once every 8 s, and it restarted within the same audio frame when tried.
- **Tests** (`tests/test_sound.gd`): every sound's file exists and is used, only the ambient loops, the mapping for hits, misses and every gathering skill, hits, misses and deaths placed in the world, nothing past the range or out of view, the listener at your head, level-ups and eating flat, footsteps never stealing a voice, a footstep every stride and none standing still, strikes at the bottom of each swing and by the node's skill, settings defaults, reloads (memory and a real file), odd values, the Master bus, button and menu clicks, the Settings window saving what it changes, the button's place, and the game playing the region's ambience.

### The caveman

Every player, Grug and Krag, and the character screens' preview are a `CavemanModel` (`entities/player/caveman.tscn`): the model built by `assets-src/models/caveman.py` ([art.md](../design/art.md#the-caveman), [ADR 0025](../decisions/0025-scripted-blender-models.md)).

- **Parts:** `caveman.glb` holds every body type (torso, arms and head; and its legs, hands and feet as their own parts), hair style (and its capped cut), beard and worn piece as its own skinned mesh under one skeleton. For a look and what he wears, `CavemanModel` picks the parts (a body with its legs, hands and feet; a hair style and a beard unless bald or none; each worn item that has a model for his body type; the weapon or tool in his hand) and draws them **merged into one mesh**. Each set of parts is merged once and shared by every caveman showing it, so a caveman is one draw call, plus one for his shadow. The parts' own nodes are freed when he's ready.
- **Colour:** one `ShaderMaterial` (`caveman.gdshader`) per pair of skin tone and hair colour, shared. Faces in the palette's tint row are coloured from the look's ids in `data/appearance.json`, through the tints in `CavemanModel.TINTS` (the same as `palette.json`; a test checks), never from the art. A body type's width is in its mesh; its height scales the model.
- **Worn gear:** a worn item shows if the model has `gear__<item id>__<body type>`: all ten pieces, on all three body types ([art.md](../design/art.md#gear)). A piece can **cover** a body part, read from its glTF node extra `udg_covers` (Godot imports it as the `extras` metadata): gloves take the hands' place, boots the feet's, leggings the legs', and the hide cap swaps his hair for its capped cut (`hair__<style>__capped`; nothing for bald). So a full hide set costs about what bare skin does.
- **Held items:** a worn weapon or tool with a model in `items.glb` (`ItemModels`, `entities/item/item_models.gd`, read once) is built into a part of its own the first time a body type needs it (`held__<item id>__<body type>`, `CavemanModel.held_part`): the item's grip-space mesh moved to that body type's grip socket (`socket_main_hand__<body type>`, or `socket_off_hand__` for slingshots) and bound wholly to `hand_r` or `hand_l` through the shared skin, then merged like any part. So a weapon follows his hand through every attack and gathering animation, and he is still one draw. Held items marked upright (spears, staffs, fishing spears and shovels: the node extra `udg_carry`) make `idle`, `walk` and `run` play as `idle_carry`, `walk_carry` and `run_carry` (`CavemanModel.CARRIED`, the same lengths, so the stride still matches). While he gathers, the tool the server named takes the main hand's place ([Gathering](#gathering)). `socket(name)` still gives a node that follows a gear socket (`CavemanModel.SLOT_SOCKETS`), for effects.
- **Animation:** the `AnimationPlayer` is stepped by hand. Left alone (the preview, Grug and Krag), he idles. A `PlayerView` drives him instead, each frame choosing what plays and how far in (`PlayerView.animation_for`), in this order:
  1. **Dead:** `die`, from `died` (or already down if he came into view dead) until `respawned`.
  2. **An action** plays through once: an attack (from `hit` with him as attacker, or a `projectile` he shot) for his main hand's weapon style (`PlayerView.ATTACKS`: crush is `attack_club`, stab `attack_spear`, slash `attack_dagger`, ranged `attack_slingshot`, voodoo `attack_staff`, nothing `attack_punch`); `cast` for Bind and Blast; or `hit` when he takes damage standing still. A second attack within 0.5 s (a shot's projectile, then its hit) doesn't restart it, and a shot doesn't cut a cast short.
  3. **Gathering:** the skill's animation (`PlayerView.GATHERS`), in step with the swing that times the strike sounds.
  4. **Moving:** `run` at 2.6 m/s or faster (players move at 4 m/s), otherwise `walk`. How far into the stride comes from the distance he has moved along the server's path, not the clock, so his feet don't slide, and footsteps sound when a foot lands.
  5. **Standing:** `idle`.

  Holding something upright, 4 and 5 play their `_carry` versions.

  Changing animation blends over 0.15 s. None of this decides anything: every state comes from the server's messages (rule 2).
- **Tests** (`tests/test_caveman.gd`, `tests/test_gear.gd`): every animation is in the model and only the right ones loop, every look with the most gear is within 3,000 triangles (and with the heaviest kit: a full hide set or the heaviest pieces that don't cover anything, plus the heaviest held item), every equippable item has a model for every body type in the right hand, a held item is bound wholly to the hand with its grip at the socket, covering, carrying upright, the gathering tool shown and put back, Krag's spear, every item has a ground model lying on the ground and a ground item draws it, the parts share one skin and a look is one shared mesh, a socket for every slot in the right place, the tint row matches `palette.json`, one material per pair of colours, and the animation for standing, running and walking, footsteps at the contacts, the feet don't slide (the planted foot travels two steps' length a cycle), each weapon style's attack, an attack playing through once, casting, flinching only when standing, each gathering skill, and dying. `tests/test_appearance.gd`: every appearance option has a part, and the colours are the data's. `tests/test_lighting.gd`: the region and the preview use the daylight from `core/lighting.gd`, so the colours read as the data's ([art.md](../design/art.md#light)).

### Creatures

Every creature is a `CreatureModel` (`entities/creature/creature_model.gd`): `client/assets/models/<model.shape>.glb`, built by `assets-src/models/<shape>.py` ([art.md](../design/art.md#the-dinosaurs)). A shape the client doesn't know draws the small raptor.

- **One draw:** one skinned mesh on one skeleton, plus its shadow.
- **Colour:** one `ShaderMaterial` (`creature.gdshader`) per data colour, shared. Faces in the palette's creature row are coloured from the creature's `model.colour` through `CreatureModel.TINTS` (the same as `palette.json`'s `creature_tint`; a test checks); the rest come from the palette. `model.scale` sizes the model, and its name, HP bar and click box (`CreatureModel.MODELS`).
- **Animation:** the `AnimationPlayer` is stepped by hand. `CreatureView.animation_for` chooses what plays each frame, in this order:
  1. **Dead:** `die`, from `died` (or at its end if it came into view dead).
  2. **One of its moves** (the matriarch's), which nothing else cuts short. `ground_shape` now says which creature cast it and with which attack (`source`, `attack`), so her `pounce` or `tail_sweep` starts when her shape appears. The part before the move's landing (`CreatureModel.MODELS` moves) plays over the time until the shape's `land_tick`, measured on the tick she's drawn at (100 ms behind), so she lands as the damage does; the rest plays at its own pace. A pounce's path runs straight from the cast to the landing, so she's drawn held back while she crouches and catching up as she flies. `creature_call` plays her `call`.
  3. **An action** plays through once: `attack` (from `hit` with it as the attacker; another within 0.3 s doesn't restart it), or `hit` when it takes damage standing still.
  4. **Moving:** `run` from its model's `run_from` speed (the client has no speeds: these sit between each creature's walk and run in data, and a test checks), otherwise `walk`. How far into the cycle comes from the distance it has moved along the server's path over the model's stride at its scale, so its feet don't slide.
  5. **Standing:** `idle`.

  Changing animation blends over 0.15 s. None of it decides anything: every state comes from the server's messages (rule 2).
- **Tests** (`tests/test_creatures.gd`): every creature in data has a model; each model has the six animations and its moves (the matriarch's matching her attacks in data), and only idle, walk and run loop; each is one mesh and one draw within its budget; the feet stay on the ground in every animation but the death and the pounce, and keep pace with it (the planted foot travels a stride a cycle); the walk and run at each creature's speeds; the cycle follows the distance; the creature row matches `palette.json`; each creature is mostly its data colour (by area, from what the shader draws on each face: the colour covering most of it is its data colour, and at least 80% is shades of it); one material per colour; a bite, a flinch only when standing, dying; the pounce and tail sweep landing with their shapes, the pounce's crouch and flight, the call; and the entity manager starting her moves from `ground_shape` and `creature_call`.

### Launch options and dev aids

- **Web:** query string, for example `index.html?name=Grug&server=ws://127.0.0.1:8090/w/dev`.
- **Desktop:** user arguments, for example `godot --path client -- --name=Grug`.
- **Deployed page, no `name`:** the game uses the account platform ([Platform session](#platform-session)). A `name` makes it a dev run, without the platform, on any page.
- `accounts=http://localhost:3110` points the game at a local copy of the platform, on a page served from this machine only; a deployed page ignores it. With it, a local page uses the platform too ([web/README.md](../../web/README.md#testing-against-a-local-platform)).
- `server` defaults to `ws://127.0.0.1:8090/w/dev` on desktop and on a page served from this machine (localhost or 127.0.0.1). A page served from anywhere else connects to its own host's `/w/1`, over `wss://` when the page is https ([deploy.md](../operations/deploy.md)). Without a `name` (or after the server refuses it) the client asks for one in a small text box.
- Dev aids for trying several clients at once:
  - `demo` clicks a random spot within 9 m every 2.5–5 s.
  - `lag=150` adds 150 ms of round-trip latency (75 ms each way).
  - `shot=<path>` saves the window to a PNG every 2 s (desktop).
  - `quit=<seconds>` quits after that long.
  - `perf` prints the HUD's top line to the console (the browser's, on the web) every 2 s, for measuring a web build from outside it.
  - `role=moderator` (or `normal`, `premium`, `admin`, `owner`) makes the dev ticket `dev:<name>#moderator`, to try the [staff tools](#staff-tools). Only a world with dev roles on honours it ([world-server.md](world-server.md#staff-actions)); elsewhere you're a normal player.
  - `look=broad,tone_5,topknot,black,long` (body type, skin tone, hair style, hair colour and beard ids from `data/appearance.json`) makes the dev ticket `dev:<name>/broad,tone_5,topknot,black,long`, so everyone sees you with that look. It's for trying [the caveman](#the-caveman)'s options in the world. Any world with dev tickets honours it.
- The HUD's top line shows fps, draw calls and triangles in the last frame, the estimated tick, the best round trip, how far the clock is still slewing, entities in view, KB received and where your character is drawn (metres).

### Web export

`client/export_presets.cfg` has a **Web** preset:
- single-threaded, no GDExtension;
- `data/*.json` and `data/*.txt` are included, and tests, GUT and editor tools are left out;
- output goes to `build/web/`, which is ignored by git.

Build it with `mkdir -p build/web && Godot --headless --path client --export-release Web ../build/web/index.html` (Godot won't create the folder) (about 2 s), then serve `build/web` on localhost. The world server allows `localhost:*` origins by default. It runs on WebGL 2 (Compatibility) in Chromium.

## Region streaming

Decided by the M0 streaming spike: [ADR 0013](../decisions/0013-region-streaming-web-threads.md), with its numbers. The spike's streamer and bench are in `client/spikes/streaming/`.

- Each region is split into **64 m chunks**, each its own scene with terrain, props and decoration.
- The client keeps chunks within **about 160 m** loaded and frees those beyond about 220 m. The two distances differ (hysteresis) so a chunk near the edge doesn't load and unload repeatedly. Distance is from the player to the nearest point of the chunk.
- Loading uses `ResourceLoader.load_threaded_request`, nearest chunk first. **The web build is single-threaded**, and there the call loads synchronously: the whole load runs inside it, on the main thread. For a spike chunk that's about 1.5 ms at 60 Hz on an M5 Pro (2.5 ms worst) in Chromium with drawing, and about 1 ms in Safari; frames with chunk work showed no visible hitch in either. The same code loads in the background on desktop, or on a threaded build.
- To keep that from hitching:
  - **at most one chunk is finished (get, instantiate, add) a frame, and at most one is freed a frame**, farthest first. Freeing a chunk costs up to about 3 ms on the web;
  - **chunks stay light.** Repeated props are one `MultiMeshInstance3D` per mesh per chunk, shared meshes, materials and prop scenes are their own files, instanced scenes are only for things that need collision, and small props have a visibility range.
- Changing region shows a loading screen. The new region's nearby chunks load before you appear. The loading screen may finish several chunks a frame: at one a frame, the 31-chunk first ring takes about 0.5 s at 60 Hz.

## Rendering budgets (desktop browser, first target)

| | Budget |
|---|---|
| Frame rate | 60 fps on a 2020 integrated GPU (Intel Iris Xe or Apple M1) |
| Draw calls | under 400 |
| Triangles on screen | under 400k |
| Characters on screen | up to 100 at full detail, simpler models beyond 30 m |
| Initial download | under 25 MB compressed before the login screen (engine plus core) |
| Sound | at most 12 world sounds and 4 flat ones at once; every sound together about 113 KB in the download |

Mobile browsers are an [open question](../open-questions.md).

**The starting valley, measured** (M7, 2026-12-07): a web release build in Chromium on the owner's Mac, 1024 × 768, against a local world server, from the HUD (`perf`). Before is the undressed greybox, measured the same way at the start of the task.

| Where | Draws | Triangles |
|---|---|---|
| The spawn, default camera: before (greybox) | about 620 | about 339k |
| The spawn: after | 520 | 127k |
| By the Stash Cave and the grove (the busiest view) | 575–590 | 127–130k |
| The spawn camp's stations | 340–400 | 120–126k |
| The quarry, the river | 340–360 | 111–120k |
| Grug's cave, inside | 306–346 | 92–118k |
| The ramp, the lair | 180–270 | 72–87k |

Frame rate: the HUD showed 140–144 fps everywhere while the game was on screen, which is the display's 144 Hz cap, so the Mac has room to spare; at the lair, `requestAnimationFrame` in the page measured 143.5 fps with the worst frame 14 ms. These numbers are from a fast Mac, not the budget's 2020 integrated GPU. A page in the background drops to 1–3 fps, so the numbers only mean anything with the game on screen.

So dressing the valley brought triangles well under budget and draw calls down by about a sixth, but the spawn and the Stash Cave are still over 400 draws. Left for the M7 Performance pass:
- **Shadows** are most of the draws: the Compatibility renderer draws the shadowed sun in its own pass, and each shadow-casting mesh again for every one of the 4 cascades it falls in. Fewer cascades (2), a shorter shadow distance, or no shadows from resource nodes and small props would cut the most.
- **Resource nodes** are each their own `MeshInstance3D` (about 40 in the valley, most casting shadows). Instancing them per kind is possible but the client swaps meshes when one is used up.
- **Name labels** (`Label3D`) are a draw each.
- **Ground cover** draws per 32 m square within 40 m: about 5–9 draws for each of grass, flowers, pebbles, reeds and ferns near the camera.

## Web export settings

- **Single-threaded** (`variant/thread_support=false`), so the page needs **no cross-origin isolation**: no COOP/COEP headers ([ADR 0013](../decisions/0013-region-streaming-web-threads.md)). Turning threads on would need those headers, and CORS or CORP on every cross-origin resource the page loads; the ADR has the details.
- Precompressed `.br` and `.gz` files are served by Caddy, as in the racing game. The engine `index.wasm` is about 6.7 MB with Brotli (9.8 MB gzip, 38 MB raw).
- The `index.html` shell shows a branded loading bar.
- `Cache-Control: no-cache` on `index.html`, and long caching on content-hashed `.pck` and `.wasm` files.
- The **Web** preset excludes `spikes/*`. The two "Streaming spike" presets export the spike bench instead of the game: their `streaming_spike` feature tag makes `bench.tscn` the main scene.
