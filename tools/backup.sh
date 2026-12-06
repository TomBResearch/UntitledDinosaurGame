#!/usr/bin/env bash
# Backs up the live database to this Mac (docs/operations/backups.md). Run it by hand.
#
#   tools/backup.sh                 # dump the live database to ~/Backups/udg/, check it, delete dumps over 30 days old
#   tools/backup.sh --check [FILE]  # restore the newest dump (or FILE) into a throwaway local Postgres 17 and count rows
#
#   UDG_BACKUP_DIR=/some/folder tools/backup.sh   # another folder (default: ~/Backups/udg)
#   UDG_HOST=other tools/backup.sh                # another SSH host (default: project-server, as tools/deploy.sh)
#
# The dump is pg_dump's custom format, made inside the udg stack's Postgres container and streamed
# over SSH straight into the folder: nothing is written on the server. pg_dump reads one consistent
# snapshot and takes only ACCESS SHARE locks, which never block the game's reads or writes; it gives
# up rather than wait if a migration holds a table. Nothing on the server is changed or restarted.
# No password or .env value is read or printed: pg_dump connects over the container's local socket.
#
# Files are named udg-YYYYMMDDTHHMMSSZ.dump (UTC). Only files with exactly that name are ever
# deleted, once their date is more than 30 days old. Needs ssh and Docker (for pg_restore and --check).
set -euo pipefail
# Not HOST: zsh sets HOST to this Mac's name, and an exported one would send the dump elsewhere.
UDG_HOST="${UDG_HOST:-project-server}"
BACKUP_DIR="${UDG_BACKUP_DIR:-$HOME/Backups/udg}"
KEEP_DAYS=30
PG_IMAGE="postgres:17-alpine"
NAME_GLOB='udg-[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]T[0-9][0-9][0-9][0-9][0-9][0-9]Z.dump'
NAME_RE='^udg-([0-9]{8}T[0-9]{6}Z)\.dump$'

usage() { sed -n '2,9p' "$0" | sed 's/^# \{0,1\}//'; }
die() { echo "backup: $*" >&2; exit 1; }

# pg_restore from Postgres 17, in Docker, with no network. Reads the dump on stdin.
pg_restore_17() { docker run --rm -i --network none "$PG_IMAGE" pg_restore "$@"; }

# The dump must be complete: its table of contents lists the game's tables, and every data block
# reads back to the end (a cut-off file fails here, even though its table of contents is whole).
verify_dump() {  # $1 = file
  local toc
  toc="$(pg_restore_17 --list <"$1" 2>&1)" || { echo "$toc" >&2; return 1; }
  local t
  for t in characters character_skills character_quests schema_migrations; do
    grep -qE "TABLE DATA public $t " <<<"$toc" || { echo "The dump has no data for table $t." >&2; return 1; }
  done
  pg_restore_17 --file=/dev/null <"$1" || return 1
}

human_size() {  # $1 = bytes
  awk -v b="$1" 'BEGIN { split("B KB MB GB", u); i = 1; while (b >= 1024 && i < 4) { b /= 1024; i++ } printf (i == 1 ? "%d %s" : "%.1f %s"), b, u[i] }'
}

# Deletes this script's own dumps whose date is more than KEEP_DAYS days old.
prune() {
  local cutoff f base stamp deleted=0
  cutoff="$(date -u -v-"${KEEP_DAYS}"d +%Y%m%dT%H%M%SZ 2>/dev/null || date -u -d "$KEEP_DAYS days ago" +%Y%m%dT%H%M%SZ)"
  for f in "$BACKUP_DIR"/$NAME_GLOB; do
    [[ -f "$f" && ! -L "$f" ]] || continue
    base="$(basename "$f")"
    [[ "$base" =~ $NAME_RE ]] || continue
    stamp="${BASH_REMATCH[1]}"
    # Same fixed-width format, so comparing the strings compares the times.
    if [[ "$stamp" < "$cutoff" ]]; then
      rm -f -- "$f"
      echo "Deleted $base (over $KEEP_DAYS days old)"
      deleted=$((deleted + 1))
    fi
  done
  (( deleted > 0 )) || echo "No dumps over $KEEP_DAYS days old to delete."
}

backup() {
  command -v docker >/dev/null || die "needs Docker (for pg_restore, to check the dump)."
  mkdir -p "$BACKUP_DIR"
  chmod 700 "$BACKUP_DIR"
  local stamp file part
  stamp="$(date -u +%Y%m%dT%H%M%SZ)"
  file="$BACKUP_DIR/udg-$stamp.dump"
  part="$BACKUP_DIR/.udg-$stamp.dump.partial"
  [[ ! -e "$file" ]] || die "$file already exists."
  trap 'rm -f -- "$part"' EXIT
  ( umask 077; : >"$part" )

  echo "== Dumping the live database from $UDG_HOST"
  # -T: no terminal, so the binary dump passes through untouched. pg_dump's exit status comes back
  # through docker compose and ssh.
  ssh -o BatchMode=yes "$UDG_HOST" \
    'cd /opt/udg && docker compose exec -T postgres pg_dump -U udg -d udg --format=custom --lock-wait-timeout=10s' \
    >"$part" || die "pg_dump on $UDG_HOST failed (above); nothing was saved."

  echo "== Checking the dump"
  [[ -s "$part" ]] || die "the dump is empty; nothing was saved."
  verify_dump "$part" || die "the dump is incomplete or unreadable; nothing was saved."
  mv -- "$part" "$file"
  trap - EXIT

  local bytes
  bytes="$(wc -c <"$file" | tr -d ' ')"
  echo "Saved $file ($(human_size "$bytes"), $bytes bytes)"

  echo "== Deleting old dumps"
  prune
}

newest_dump() {
  local f newest=""
  for f in "$BACKUP_DIR"/$NAME_GLOB; do
    [[ -f "$f" ]] || continue
    newest="$f"  # the glob sorts by name, which is by time
  done
  echo "$newest"
}

check() {  # $1 = dump file, optional
  command -v docker >/dev/null || die "needs Docker."
  local file="${1:-}"
  [[ -n "$file" ]] || file="$(newest_dump)"
  [[ -n "$file" ]] || die "no dumps in $BACKUP_DIR (run tools/backup.sh first)."
  [[ -f "$file" ]] || die "$file isn't a file."
  echo "== Restoring $file into a throwaway Postgres 17"
  local c="udg-backup-check-$$"
  # No port and no network: only docker exec reaches it. --rm and the trap remove it either way.
  docker run -d --rm --name "$c" --network none -e POSTGRES_USER=udg -e POSTGRES_DB=udg \
    -e POSTGRES_PASSWORD="check-$$-$RANDOM" "$PG_IMAGE" >/dev/null
  trap 'docker rm -f "'"$c"'" >/dev/null 2>&1 || true' EXIT
  local ready=0
  for _ in $(seq 1 60); do
    # The image starts a temporary server first; wait for the real one (listening on TCP too).
    if docker exec "$c" pg_isready -h 127.0.0.1 -U udg -d udg >/dev/null 2>&1; then ready=1; break; fi
    sleep 0.5
  done
  [[ $ready == 1 ]] || die "the local Postgres didn't start."
  # The worlds' role, as migration 0002 makes it, so the dump's grants restore as they are.
  docker exec "$c" psql -q -U udg -d udg -v ON_ERROR_STOP=1 -c 'CREATE ROLE udg_world NOLOGIN' >/dev/null
  docker exec -i "$c" pg_restore -U udg -d udg --exit-on-error --single-transaction <"$file" \
    || die "the dump didn't restore (above)."

  echo "== What it holds"
  docker exec "$c" psql -U udg -d udg -v ON_ERROR_STOP=1 -X -q -A -F ': ' -t -c "
    SELECT 'latest migration', coalesce(max(version), 0)::text FROM schema_migrations
    UNION ALL SELECT 'characters', count(*)::text FROM characters
    UNION ALL SELECT 'characters not deleted', count(*)::text FROM characters WHERE deleted_at IS NULL
    UNION ALL SELECT 'accounts with characters', count(DISTINCT account_id)::text FROM characters
    UNION ALL SELECT 'skill rows', count(*)::text FROM character_skills
    UNION ALL SELECT 'characters with items saved', count(*)::text FROM characters WHERE items IS NOT NULL
    UNION ALL SELECT 'item stacks (inventory and equipment)',
      coalesce(sum(coalesce(jsonb_array_length(items->'inventory'), 0) + coalesce(jsonb_array_length(items->'equipment'), 0)), 0)::text FROM characters
    UNION ALL SELECT 'item stacks (banks)', coalesce(sum(coalesce(jsonb_array_length(bank->'slots'), 0)), 0)::text FROM characters
    UNION ALL SELECT 'quest rows', count(*)::text FROM character_quests
    UNION ALL SELECT 'quests completed', count(*)::text FROM character_quests WHERE stage = 255
    UNION ALL SELECT 'rare drops', count(*)::text FROM rare_drops"
  echo "Restored cleanly. The throwaway Postgres is removed now."
}

case "${1:-}" in
  "") backup ;;
  --check) [[ $# -le 2 ]] || { usage >&2; exit 2; }; check "${2:-}" ;;
  -h|--help) usage ;;
  *) usage >&2; exit 2 ;;
esac
