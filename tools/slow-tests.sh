#!/usr/bin/env bash
# The slow lane (ADR 0009): run nightly and on demand, never on every push.
# M0 adds the web/server export builds here.
set -euo pipefail
REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"

echo "== Go tests with the race detector"
(cd "$REPO_ROOT/server" && go test -race -count=1 ./...)

echo "== Navmesh pathfinding benchmark (budget: 200 µs per path; picks up data/regions/test_greybox.region.json)"
bench="$(cd "$REPO_ROOT/server" && go test -run '^$' -bench . -benchtime 5000x ./internal/navmesh/)"
echo "$bench"
awk '/^BenchmarkFindPath\// { found = 1; if ($3 + 0 > 200000) { print "Over budget: " $1 " takes " $3 " ns per path"; bad = 1 } }
     END { if (!found) print "No FindPath benchmark ran"; exit bad || !found }' <<<"$bench"

echo "== Bot walk test: 50 bots on test_greybox for 6,000 ticks (budget: p99 tick under 2 ms)"
bots="$(cd "$REPO_ROOT/server" && go test -run '^$' -bench '^BenchmarkBots$' -benchtime 6000x ./internal/region/)"
echo "$bots"
awk '/^BenchmarkBots/ { for (i = 2; i <= NF; i++) if ($i == "p99-ns/tick") { found = 1; p99 = $(i - 1)
       printf "p99 tick: %.3f ms\n", p99 / 1e6; if (p99 + 0 > 2000000) { print "Over budget"; bad = 1 } } }
     END { if (!found) print "No bot benchmark ran"; exit bad || !found }' <<<"$bots"

echo "== Load test: 300 bots walk, chat, fight and gather on test_greybox for 6,000 ticks (budgets: p99 tick under 10 ms; each player's download under 15 KB/s on average and 60 KB/s in any second)"
# The report (tick times, KB/s per player, the busiest message types) goes to build/load-report.md, or
# to UDG_LOAD_REPORT; the nightly job keeps it with the run.
load_report="${UDG_LOAD_REPORT:-$REPO_ROOT/build/load-report.md}"
mkdir -p "$(dirname "$load_report")"
rm -f "$load_report"
load="$(cd "$REPO_ROOT/server" && UDG_LOAD_REPORT="$load_report" go test -run '^$' -bench '^BenchmarkLoad300$' -benchtime 6000x ./internal/region/)" \
  || { echo "$load"; cat "$load_report" 2>/dev/null; echo "Load test failed"; exit 1; }
grep -E '^(Benchmark|ok|PASS)' <<<"$load"
[[ -f "$load_report" ]] || { echo "The load test wrote no report"; exit 1; }
cat "$load_report"

echo "== Backend API and world stores against Postgres 17 (the same contracts the fast check runs in memory)"
# Uses UDG_TEST_DATABASE_URL if set; otherwise starts a throwaway postgres:17-alpine in Docker.
pg_container=""
if [[ -z "${UDG_TEST_DATABASE_URL:-}" ]]; then
  pg_container="udg-slow-pg-$$"
  docker run -d --rm --name "$pg_container" -e POSTGRES_PASSWORD=test -e POSTGRES_DB=udg_test \
    -p 127.0.0.1::5432 postgres:17-alpine >/dev/null
  trap 'docker rm -f "$pg_container" >/dev/null 2>&1 || true' EXIT
  for _ in $(seq 1 60); do
    docker exec "$pg_container" pg_isready -U postgres -d udg_test >/dev/null 2>&1 && break
    sleep 0.5
  done
  port="$(docker port "$pg_container" 5432/tcp | head -n 1 | sed 's/.*://')"
  export UDG_TEST_DATABASE_URL="postgres://postgres:test@127.0.0.1:$port/udg_test?sslmode=disable"
fi
pg_out="$(cd "$REPO_ROOT/server" && go test -count=1 -v ./internal/api/pgstore/ ./internal/persist/pgpersist/)" \
  || { echo "$pg_out"; exit 1; }
grep -E '^(--- |ok|PASS)' <<<"$pg_out"
# Without a database these tests skip; make sure they really ran (once for each package).
[[ "$(grep -c -- '--- PASS: TestPostgresContract ' <<<"$pg_out")" == 2 ]] || { echo "A Postgres contract didn't run"; exit 1; }
grep -q -- '--- PASS: TestTheWorldRoleIsRestricted ' <<<"$pg_out" || { echo "The world role test didn't run"; exit 1; }

echo "== Backup script: dump, check, prune and --check against a throwaway Postgres 17"
"$REPO_ROOT/tools/test-backup.sh"

echo "== Protocol decoder fuzzing (60 s)"
(cd "$REPO_ROOT/server" && go test -run '^$' -fuzz '^FuzzDecode$' -fuzztime "${PROTO_FUZZTIME:-60s}" ./internal/proto)

echo "== Item invariant fuzzing (60 s)"
(cd "$REPO_ROOT/server" && go test -run '^$' -fuzz '^FuzzItemInvariant$' -fuzztime "${ITEM_FUZZTIME:-60s}" ./internal/item)

echo "Slow lane passed."
