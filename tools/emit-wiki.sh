#!/usr/bin/env bash
# Rewrites the wiki tables generated from data/ (the XP table in wiki/levels-and-xp.md). Run it after
# changing data/progression.json, and commit the result. tools/check.sh fails if they're stale.
set -euo pipefail
REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$REPO_ROOT/server" && go run ./cmd/dataval -data ../data -emit-wiki ../wiki
