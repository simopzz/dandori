#!/usr/bin/env bash
# PROTOTYPE, throwaway. Starts the seeded app with the demo's arrival on it, on port 8096,
# then open http://127.0.0.1:8096/prototype/arrive?variant=C (&lang=it).
# No Run costs money: this branch's planner is a script (cmd/dandori/main.go).
set -euo pipefail
cd "$(dirname "$0")/../.."
dir=$(mktemp -d); log="$dir/server.log"; export PROTOTYPE_DUMP="$dir/kitchens.sql"
DANDORI_DEV_ADDR=127.0.0.1:8096 DANDORI_DEV_SEED=story mise run dev >"$log" 2>&1 &
pid=$!; trap 'kill $pid 2>/dev/null || true' EXIT
until grep -q "the dev story is seeded" "$log"; do kill -0 $pid || { tail "$log"; exit 1; }; sleep 0.3; done
db="postgres://postgres:postgres@127.0.0.1:5434/dandori_travel_8096?sslmode=disable"
{ echo "SET session_replication_role = replica;"
  psql "$db" -wqAtc "SELECT 'TRUNCATE ' || string_agg(format('%I', tablename), ', ') || ' CASCADE;' FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'goose_db_version'"
  # The server is Postgres 17 and the client newer: drop the one setting 17 lacks.
  pg_dump "$db" -w --data-only --exclude-table=goose_db_version | grep -v '^SET transaction_timeout'
} >"$PROTOTYPE_DUMP"
echo "ready: http://127.0.0.1:8096/prototype/arrive?variant=C   (log: $log)"
wait $pid
