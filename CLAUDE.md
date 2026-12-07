# Untitled Dinosaur Game: agent guide

Read this first. It covers what the project is, where things live and the rules every agent follows.

## What this is

A browser-based 3D sandbox MMORPG set in prehistoric times: cavemen, dinosaurs, jungles, caves and fossils. You start as a caveman in a pelt loincloth and level up skills (combat, gathering, processing and Hunting tasks) up to level 100. Movement is click-to-move in third person, with four ability keys. Each world is a full copy of the map, and you pick one from a world list, RuneScape-style. Progress is saved to your account, which is shared with the owner's other games.

**Project stage:** M0 (Foundations), M1 (accounts, characters and worlds), M2 (items and gathering), M3 (combat), M4 (processing), M5 (abilities, Ranged and Voodoo) and M6 (quests and Hunting) are done and live (M1 and M2 accepted by the owner on 2026-12-02, M3 and M4 on 2026-12-03, M5 on 2026-12-04, M6 on 2026-12-06). M7 (Playtest readiness) is next. Work follows [docs/roadmap/milestones.md](docs/roadmap/milestones.md).

## Where things live

Folders marked *(planned)* don't exist yet. They're created by the M0 task that first needs them.

| Path | What | Audience |
|---|---|---|
| `wiki/` | Player-facing wiki (Markdown with front matter) | **Public** |
| `docs/` | Internal design, architecture, decisions, roadmap. Start at [docs/README.md](docs/README.md) | Private |
| `web/` | The landing and login page: static HTML, CSS and JS modules with generated SVG art. See [web/README.md](web/README.md). | Private |
| `client/` | Godot project: the web client. No game rules live here. GUT tests in `client/tests/`. | Private |
| `server/` | Go module: `cmd/world` (world server), `cmd/api` (backend API), `cmd/dataval`, `cmd/protogen` and `cmd/sitegen`. Packages in `internal/…`: `region` (the simulation), `item` (items: the only way they move), `world` (WebSocket sessions), `persist` (saving characters and online leases; `pgpersist` is Postgres), `api` (HTTP routes and the store; `pgstore` is Postgres), `platform` (tokens and the service API), `ticket` (join tickets), `names`, `navmesh`, `proto`, `content`, `sitegen`. Database migrations in `migrations/`. | Private |
| `data/` | Game content as JSON: items, creatures, drop tables, skills, recipes, quests, XP curve. One source of truth for client and server. | Private |
| `site/` | Theme for the built wiki and docs site: `page.html` and `site.css` ([ADR 0012](docs/decisions/0012-static-site-generator.md)) | Private |
| `protocol/` | Network message schema (`messages.schema`) and shared test vectors. Go and GDScript codecs are generated from it. | Private |
| `assets-src/` | `models/`: the Python script of every model, run by headless Blender into `client/assets/models/` by `tools/build-models.py`, and the shared palette ([content-pipeline.md](docs/architecture/content-pipeline.md#models), [art.md](docs/design/art.md)). `concept/`: the concept art (reference only). `audio/`: the recipe of every sound, built into `client/assets/audio/` by `tools/synth-audio.py` ([content-pipeline.md](docs/architecture/content-pipeline.md#sound)). Git LFS only for any `.blend` files. | Private |
| `infra/` | `production/`: the live stack's Compose file, Caddyfile and nginx file. `server/`: the server image. `dev/`: local Postgres for the API. | Private |
| `tools/` | Scripts: `check.sh` (fast check), `synth-audio.py` (builds every sound from its recipe), `build-models.py` (builds every model in headless Blender), `slow-tests.sh`, `check-links.py`, `build-site.sh`, `emit-wiki.sh`, `export-regions.sh`, `deploy.sh`, `backup.sh` (and `test-backup.sh`), `set-passwords.sh`, `set-secrets.sh`, `serve-local.py` (the site locally, as Caddy serves it). | Private |

The **shared account platform** (login, roles, Premium, bans, friends) is a separate service in the owner's repo `TomBResearch/UntitledAccountSystem`, live at `accounts.untitledgames.co.uk`. What this game uses from it is in [docs/architecture/accounts.md](docs/architecture/accounts.md).

## Pinned versions

| Tool | Version | Notes |
|---|---|---|
| Godot | **4.7.2 stable** | `/Applications/Godot.app`. Don't upgrade without a decision record. |
| Godot renderer | **Compatibility** (WebGL 2) | Required for web export. Never use Forward+ or Mobile-only features. |
| Client language | **GDScript, static typing everywhere** | C# can't export to the web |
| Server language | **Go 1.27** | World server and backend API ([ADR 0003](docs/decisions/0003-go-server.md)) |
| PostgreSQL | 17 | Via Docker |
| Blender | 5.3 | Exports glTF (`.glb`) |

## Commands

| Task | Command |
|---|---|
| **Fast check (run before every push)** | `tools/check.sh`: data validation, protocol, region export, sound and model staleness, the site build (leak guard), Go format, vet, staticcheck and tests, then Godot import and GUT. About 3 s locally. `tools/check.sh go` and `tools/check.sh godot` run one half. |
| Validate data and regenerate `client/data/` | `cd server && go run ./cmd/dataval -data ../data -emit-client ../client/data` (the check does this) |
| Regenerate the wiki's XP table (after editing `data/progression.json`; the check fails if it's stale) | `tools/emit-wiki.sh` |
| Rebuild the sounds (after editing a recipe in `assets-src/audio/`; the check fails if they're stale) | `tools/synth-audio.py` (Python 3, standard library only). See [content-pipeline.md](docs/architecture/content-pipeline.md#sound). |
| Rebuild the models (after editing a script in `assets-src/models/`, `palette.json` or `data/appearance.json`; the check fails if they're stale) | `tools/build-models.py` (needs Blender 5.3; `--preview DIR` renders previews). See [content-pipeline.md](docs/architecture/content-pipeline.md#models). |
| Regenerate protocol codecs (after editing `protocol/messages.schema`) | `tools/protogen.sh`. See [protocol/README.md](protocol/README.md). |
| Docs link check | `python3 tools/check-links.py` |
| Build the wiki and docs site (`build/site/wiki/` is published pages only, `build/site/dev/` is all docs plus a wiki preview). Fails if a published wiki page links into `docs/` or to a draft. | `tools/build-site.sh` (add `--serve` to view it at `http://localhost:8070/wiki/` and `/dev/`). See [site.md](docs/operations/site.md). |
| Run the world server locally (dev tickets on; clients connect to `ws://127.0.0.1:8090/w/dev` with ticket `dev:<name>`) | `cd server && go run ./cmd/world -dev-tickets`. Flags: `-addr`, `-world`, `-data`, `-spawn-region`, `-origins`, `-premium-only`, `-dev-commands` (dev players can type `::xp <skill> <amount>` or `::item <item id> [qty]`; [world-server.md](docs/architecture/world-server.md#dev-commands); without `WORLD_TICKET_KEY` it also lets a dev ticket claim a staff role, `dev:Mod#moderator`, or `?role=moderator` in the client, to try the [staff tools](docs/architecture/world-server.md#staff-actions)), `-platform`. With `WORLD_TICKET_KEY` and `DATABASE_URL` (Postgres as `udg_world`) set it also accepts the API's join tickets and saves those players ([networking.md](docs/architecture/networking.md#join-tickets), [world-server.md](docs/architecture/world-server.md#saving-characters)); dev players are never saved. Ctrl-C or SIGTERM shuts it down cleanly (with players on, a 60 s warning first: Ctrl-C again skips it). See [networking.md](docs/architecture/networking.md#dev-tickets). |
| Run the backend API locally ([backend.md](docs/architecture/backend.md#running-it-locally)) | Once: `docker compose -f infra/dev/docker-compose.yml up -d` (Postgres on `127.0.0.1:5433`) and `cp infra/dev/api.env.example infra/dev/api.env`, then fill it in. Then: `cd server && set -a && . ../infra/dev/api.env && set +a && go run ./cmd/api` (listens on `127.0.0.1:3010`, and on `127.0.0.1:3011` for the deletion hook). For its join tickets, run the world with the same `WORLD_TICKET_KEY`, `-world=1` and `DATABASE_URL=postgres://udg_world:<WORLD_DB_PASSWORD>@127.0.0.1:5433/udg?sslmode=disable`. |
| Run the client against a local world server (start the server first, as above) | Desktop: `/Applications/Godot.app/Contents/MacOS/Godot --path client -- --name=Grug` (run it twice with different names to see each other). Web: `mkdir -p build/web && Godot --headless --path client --export-release Web ../build/web/index.html`, serve `build/web` (for example `python3 -m http.server 8060 -d build/web`) and open `http://localhost:8060/?name=Grug`. Options: `server`, `demo`, `lag=150`, `shot`, `quit` ([client.md](docs/architecture/client.md#launch-options-and-dev-aids)). |
| The whole M1 flow locally (local platform, API, both worlds, the web client and the landing page) | [local-stack.md](docs/operations/local-stack.md); the pages are served by `python3 tools/serve-local.py` (`/`, `/play/`, `/api/` → `127.0.0.1:3010`) |
| Slow tests (race detector, protocol fuzzing, the pathfinding benchmark, the 50-bot walk test, the 300-bot load test (its report goes to `build/load-report.md`), the API and world stores against Postgres, and the backup script now; soak and builds later) | `tools/slow-tests.sh` (needs Docker for Postgres, or `UDG_TEST_DATABASE_URL`). Runs nightly and on demand, never on every push. |
| Install staticcheck locally (optional; CI always runs it) | `go install honnef.co/go/tools/cmd/staticcheck@v0.8.2` |
| Export regions to `data/regions/` (after editing a region scene; `--bake` re-bakes the navmesh first) | `tools/export-regions.sh [--bake] [region_id ...]` |
| Back up the live database to the Mac (`~/Backups/udg/`, 30 days kept; read-only on the server). `--check` restores the newest dump into a throwaway local Postgres and prints counts. Restore guide: [backups.md](docs/operations/backups.md). | `tools/backup.sh`, `tools/backup.sh --check` |
| Deploy to `https://dinosaur.untitledgames.co.uk` (playtest password; see [deploy.md](docs/operations/deploy.md)) | `tools/deploy.sh`. Passwords: `tools/set-passwords.sh`. M1 secrets (once): `tools/set-secrets.sh`. |

**MCP:** `.mcp.json` (Godot and Blender MCP servers) is local to the owner's Mac and ignored by git. Copy it from Untitled Racing Game if it's missing.

**CI** ([ADR 0009](docs/decisions/0009-fast-ci.md)):
- `ci.yml` is the fast lane for code and data: Go, Godot and gitleaks, run in parallel.
- `docs.yml` covers docs-only changes: the link check and the site build.
- `nightly.yml` is the slow lane.
- gitleaks false positives go in `.gitleaks.toml`.

## Non-negotiable rules

1. **The server is the authority** for positions, paths, combat, damage, XP, items, the bank, drops and quest state. The client only sends intents such as "move to", "attack", "use item" and "ability 1". See [docs/architecture/security.md](docs/architecture/security.md).
2. **No game rules in the client.** The client renders what the server sends. Shared numbers come from `data/`, never from hard-coded constants.
3. **`data/` is the single source of truth for content and balance.** If you change a player-visible number, update the wiki page and [wiki/changelog.md](wiki/changelog.md) in the same change.
4. **Godot owns level content.** Navmesh, spawns, resource nodes and region exits are placed in Godot scenes and exported to server data with `tools/export-regions.sh`. Never hand-edit exported region files.
5. **Server simulation is tick-stepped and testable without real time.** Tests drive `region.Step()` directly. No `time.Sleep` in tests, and no real-time waits in the fast check.
6. **Nothing internal goes in `wiki/`.** See [ADR 0008](docs/decisions/0008-public-wiki-private-docs.md). When unsure, keep it in `docs/`.
7. **Don't build identity or social features in the game.** Login, roles, Premium, bans and friends come from the account platform. Changes to the platform must be additive and must not break Untitled Racing Game.
8. **Staff permissions are enforced on the server for every action**, by rank, using the fresh role from the platform's service API. Each one needs a test proving lower ranks are refused.
9. **Text formats for Godot**: scenes `.tscn` and resources `.tres`, never binary.
10. **Open questions go to the owner.** If a task depends on something in [docs/open-questions.md](docs/open-questions.md), ask. Don't guess player-facing design.

## How to work

Follow [docs/agents/workflow.md](docs/agents/workflow.md). In short:
- Work one milestone task at a time, on its own branch.
- Run `tools/check.sh` locally before pushing. Don't sit waiting on CI after every small commit.
- A task is done when its acceptance criteria pass, the fast check passes, and docs and wiki are updated.
- Record significant technical choices as a new decision record in [docs/decisions/](docs/decisions/).
