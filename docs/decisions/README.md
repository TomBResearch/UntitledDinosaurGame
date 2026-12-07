# Decision records

Each significant technical choice gets a short record: the context, the decision, its consequences, and what was rejected. Records are never edited to change a decision. Instead, a new record supersedes the old one, and the owner approves it.

**Status values:** Proposed (not yet approved; ask before building on it), Accepted, or Superseded by NNNN.

| # | Decision | Status |
|---|---|---|
| [0001](0001-godot-web-client.md) | Godot 4.7.2 web client in typed GDScript, Compatibility renderer | Accepted |
| [0002](0002-free-movement-server-paths.md) | Free click-to-move: the server computes paths and clients play them back | Accepted |
| [0003](0003-go-server.md) | Go for the world server and backend API (not Godot headless, TypeScript or Rust) | Accepted |
| [0004](0004-navmesh-baked-in-godot.md) | The navmesh is baked in Godot and exported for the server | Accepted |
| [0005](0005-websocket-generated-protocol.md) | WebSocket transport with a binary protocol generated from one schema | Accepted |
| [0006](0006-shared-account-platform.md) | Use the shared account platform; integrate with config only | Accepted |
| [0007](0007-worlds-and-regions.md) | Worlds are processes; regions are self-contained, with loading transitions between them | Accepted |
| [0008](0008-public-wiki-private-docs.md) | Public `wiki/` and private `docs/` | Accepted |
| [0009](0009-fast-ci.md) | A fast CI lane on every push; slow tests nightly | Accepted |
| [0010](0010-hosting-shared-server.md) | Host on the shared project server as a separate stack | Accepted |
| [0011](0011-content-as-json-data.md) | Game content as JSON in `data/`, with a content hash | Accepted |
| [0012](0012-static-site-generator.md) | A small Go generator (`sitegen`) builds the wiki and docs site | Accepted |
| [0013](0013-region-streaming-web-threads.md) | Stream region chunks on the single-threaded web build; no cross-origin isolation | Accepted |
| [0014](0014-playtest-gate.md) | A playtest password over the live game until platform login | Accepted |
| [0015](0015-login-on-the-landing-page.md) | Log in on the landing page, not inside the game | Accepted |
| [0016](0016-backend-api-libraries.md) | Backend API: pgx, built-in migrations, token checks with the standard library | Proposed |
| [0017](0017-world-saves-to-postgres-directly.md) | The world saves to Postgres directly, as a restricted role, with lease tokens | Proposed |
| [0018](0018-item-module-and-saved-items.md) | One item module that works on copies, and items saved as one jsonb value | Proposed |
| [0019](0019-combat-data-and-kit-top-ups.md) | Server-only combat rules, a client subset of creatures, and kit top-ups saved with the items | Proposed |
| [0020](0020-drop-tables-and-rare-drop-audit.md) | Drop tables as weights out of a stated total, and rare drops audited by the world, insert-only | Proposed |
| [0021](0021-item-renames-on-load.md) | Saved items move to new ids when they're loaded, by a rename version saved with them | Proposed |
| [0022](0022-dialogue-data-and-hooks.md) | Dialogue as a server-only data graph, with named hooks the other engines register | Proposed |
| [0023](0023-quest-triggers-and-state.md) | Quests as data with a closed set of server-side triggers, areas placed in Godot, and one saved row per quest | Proposed |
| [0024](0024-synthesised-sound.md) | Sound synthesised from text recipes by a Python script, committed as WAV and checked for staleness | Proposed |
| [0025](0025-scripted-blender-models.md) | Models built by Python scripts in headless Blender, committed as .glb and checked for staleness | Proposed |

Template: [0000-template.md](0000-template.md)
