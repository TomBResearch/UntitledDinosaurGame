#!/usr/bin/env bash
# Tests tools/backup.sh against a throwaway local Postgres 17 instead of the live server
# (docs/operations/backups.md). Part of the slow lane (tools/slow-tests.sh); needs Docker.
#
# A stand-in `ssh` on PATH runs the script's exact pg_dump command in the local container, so the
# whole script runs as it does for real: dump, check, save, delete old dumps, then --check.
set -euo pipefail
REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PG_IMAGE="postgres:17-alpine"
work="$(mktemp -d)"
export UDG_TEST_PG="udg-backup-test-$$"
cleanup() { docker rm -f "$UDG_TEST_PG" >/dev/null 2>&1 || true; rm -rf "$work"; }
trap cleanup EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

docker run -d --rm --name "$UDG_TEST_PG" --network none -e POSTGRES_USER=udg -e POSTGRES_DB=udg \
  -e POSTGRES_PASSWORD=test "$PG_IMAGE" >/dev/null
for _ in $(seq 1 60); do
  docker exec "$UDG_TEST_PG" pg_isready -h 127.0.0.1 -U udg -d udg >/dev/null 2>&1 && break
  sleep 0.5
done
psql() { docker exec -i "$UDG_TEST_PG" psql -q -X -U udg -d udg -v ON_ERROR_STOP=1 "$@"; }

# The schema as the API makes it (server/migrations/migrations.go): every file in order, recorded.
psql -c 'CREATE TABLE schema_migrations (version integer PRIMARY KEY, name text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())'
for f in "$REPO_ROOT"/server/migrations/[0-9][0-9][0-9][0-9]_*.sql; do
  name="$(basename "$f")"
  { echo 'BEGIN;'; cat "$f"; echo; echo "INSERT INTO schema_migrations (version, name) VALUES (${name:0:4}, '$name');"; echo 'COMMIT;'; } | psql >/dev/null
done
migrations="$(ls "$REPO_ROOT"/server/migrations/[0-9][0-9][0-9][0-9]_*.sql | wc -l | tr -d ' ')"

# Three characters on two accounts, one deleted; items, a bank, skills, quests and a rare drop.
psql >/dev/null <<'SQL'
INSERT INTO characters (id, account_id, slot, name, created_at, items, bank, deleted_at) VALUES
  ('00000000-0000-4000-8000-000000000001', '00000000-0000-4000-8000-0000000000a1', 1, 'Grug', now(),
   '{"inventory": [{"slot": 0, "item": "shells", "qty": 250}, {"slot": 1, "item": "logs", "qty": 3}],
     "equipment": [{"slot": "legs", "item": "pelt_loincloth", "qty": 1}]}',
   '{"slots": [{"item": "shells", "qty": 10}]}', NULL),
  ('00000000-0000-4000-8000-000000000002', '00000000-0000-4000-8000-0000000000a1', 2, 'Ugg', now(), NULL, NULL, NULL),
  ('00000000-0000-4000-8000-000000000003', '00000000-0000-4000-8000-0000000000a2', 1, 'Zog', now(), NULL, NULL, now());
INSERT INTO character_skills (character_id, skill, xp) VALUES
  ('00000000-0000-4000-8000-000000000001', 'woodcutting', 500),
  ('00000000-0000-4000-8000-000000000001', 'cooking', 80);
INSERT INTO character_quests (character_id, quest_id, stage, completed_at) VALUES
  ('00000000-0000-4000-8000-000000000001', 'grug_cave', 255, now()),
  ('00000000-0000-4000-8000-000000000002', 'grug_cave', 2, NULL);
INSERT INTO rare_drops (character_id, item, qty, creature, world_id, region, dropped_at) VALUES
  ('00000000-0000-4000-8000-000000000001', 'raptor_claw', 1, 'raptor', 1, 'test_greybox', now());
SQL

# The stand-in ssh: only the script's dump command, run in the local container. FAKE_DUMP picks a
# failure: "empty" sends nothing, "cut" cuts the dump short, "fail" makes pg_dump fail.
mkdir -p "$work/bin"
cat >"$work/bin/ssh" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
cmd="${*: -1}"
[[ "$cmd" == "cd /opt/udg && docker compose exec -T postgres pg_dump "* ]] || { echo "fake ssh: unexpected command: $cmd" >&2; exit 99; }
args="${cmd#*exec -T postgres }"
case "${FAKE_DUMP:-}" in
  "") docker exec -i "$UDG_TEST_PG" $args ;;
  empty) exit 0 ;;
  cut) full="$(mktemp)"; docker exec -i "$UDG_TEST_PG" $args >"$full"; head -c "$(( $(wc -c <"$full") - 64 ))" "$full"; rm -f "$full" ;;
  fail) docker exec -i "$UDG_TEST_PG" $args --table=no_such_table_at_all --strict-names ;;
esac
SH
chmod +x "$work/bin/ssh"
export PATH="$work/bin:$PATH"
export UDG_BACKUP_DIR="$work/backups"
export UDG_HOST="fake-host"

old_stamp() { date -u -v-"$1"d +%Y%m%dT%H%M%SZ 2>/dev/null || date -u -d "$1 days ago" +%Y%m%dT%H%M%SZ; }
mkdir -p "$UDG_BACKUP_DIR"
old="udg-$(old_stamp 31).dump"
recent="udg-$(old_stamp 29).dump"
for f in "$old" "$recent" "notes-$old" "$old.keep" "udg-old.dump"; do echo "not a dump" >"$UDG_BACKUP_DIR/$f"; done

echo "== A good run"
out="$("$REPO_ROOT/tools/backup.sh" 2>&1)" || { echo "$out"; fail "backup.sh failed"; }
echo "$out"
made="$(ls "$UDG_BACKUP_DIR" | grep -E '^udg-[0-9]{8}T[0-9]{6}Z\.dump$' | grep -v -e "$old" -e "$recent" || true)"
[[ -n "$made" && -s "$UDG_BACKUP_DIR/$made" ]] || fail "no new dump"
grep -q "Saved $UDG_BACKUP_DIR/$made" <<<"$out" || fail "the size and path weren't printed"
[[ ! -e "$UDG_BACKUP_DIR/$old" ]] || fail "the 31-day-old dump wasn't deleted"
for f in "$recent" "notes-$old" "$old.keep" "udg-old.dump"; do
  [[ -e "$UDG_BACKUP_DIR/$f" ]] || fail "$f was deleted, but it isn't an old dump of the script's own"
done
[[ -z "$(ls -A "$UDG_BACKUP_DIR" | grep partial || true)" ]] || fail "a partial file was left behind"

echo "== --check on the newest dump"
out="$("$REPO_ROOT/tools/backup.sh" --check 2>&1)" || { echo "$out"; fail "--check failed"; }
echo "$out"
want=("latest migration: $migrations" "characters: 3" "characters not deleted: 2" "accounts with characters: 2"
  "skill rows: 2" "characters with items saved: 1" "item stacks (inventory and equipment): 3"
  "item stacks (banks): 1" "quest rows: 2" "quests completed: 1" "rare drops: 1")
for w in "${want[@]}"; do grep -qxF "$w" <<<"$out" || fail "--check didn't print \"$w\""; done
docker ps -a --format '{{.Names}}' | grep -q '^udg-backup-check-' && fail "--check left its container behind"

echo "== Broken dumps are refused and leave nothing"
for mode in empty cut fail; do
  sleep 1  # a new second, so a new file name
  before="$(ls "$UDG_BACKUP_DIR" | sort)"
  if FAKE_DUMP="$mode" "$REPO_ROOT/tools/backup.sh" >"$work/out" 2>&1; then
    cat "$work/out"; fail "a $mode dump was accepted"
  fi
  [[ "$(ls "$UDG_BACKUP_DIR" | sort)" == "$before" ]] || { ls -A "$UDG_BACKUP_DIR"; fail "a $mode dump left a file"; }
  echo "$mode: refused ($(tail -n 1 "$work/out"))"
done

echo "== --check refuses something that isn't a dump"
if "$REPO_ROOT/tools/backup.sh" --check "$UDG_BACKUP_DIR/$recent" >"$work/out" 2>&1; then
  cat "$work/out"; fail "--check accepted a file that isn't a dump"
fi

echo "Backup script tests passed."
