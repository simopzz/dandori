#!/usr/bin/env bash
# Runs the app locally against the dev server: mise run dev, after devdb and generate.
# mise has loaded .env into the environment, so each value below falls back to it.
set -euo pipefail

# The dev server, never .env's DANDORI_DATABASE_URL: a branch's migrations must not
# reach production.
export DANDORI_DATABASE_URL="postgres://postgres:postgres@127.0.0.1:5434/postgres?sslmode=disable"
# Beside another dev server on DANDORI_DEV_ADDR, else on .env's DANDORI_ADDR.
export DANDORI_ADDR="${DANDORI_DEV_ADDR:-${DANDORI_ADDR:-127.0.0.1:8080}}"
# The rule-based model answers Runs, which costs nothing, unless .env sets
# DANDORI_LLM=claude: then they ask Claude with its ANTHROPIC_API_KEY. Under mise, .env's
# value wins over the shell's.
export DANDORI_LLM="${DANDORI_LLM:-rules}"
# Supabase's URL and key under either name: DANDORI_ as in .env.example, or bare as
# provision.sh writes them.
export DANDORI_SUPABASE_URL="${DANDORI_SUPABASE_URL:-${SUPABASE_URL:-}}"
export DANDORI_SUPABASE_PUBLISHABLE_KEY="${DANDORI_SUPABASE_PUBLISHABLE_KEY:-${SUPABASE_PUBLISHABLE_KEY:-}}"
# Spans and logs go to Grafana Cloud if .env sets its endpoint, tagged dev to tell them
# from production's.
export OTEL_RESOURCE_ATTRIBUTES="deployment.environment.name=dev"

# A traveled run writes Movements dated in the fake future, and a kitchen never moves
# back: on the dev database they would stay ahead of the next run's clock. So it gets
# dandori_travel_<port>, dropped and made again each start, one per port so two dev
# servers don't share one. A pinned User (email:<uuid>) lives in the dev database.
# DANDORI_DEV_KEEP=1 resumes the last traveled run instead: its database as it was, each
# email signing in as the User it already is there. DANDORI_DEV_SEED=story travels too,
# from the story's own start (docs/agents/seed.md).
if [ -n "${DANDORI_DEV_NOW:-}" ] || [ -n "${DANDORI_DEV_SEED:-}" ]; then
  travel="dandori_travel_${DANDORI_ADDR##*:}"
  travel_url="postgres://postgres:postgres@127.0.0.1:5434/$travel?sslmode=disable"
  if [ -n "${DANDORI_DEV_KEEP:-}" ]; then
    if ! psql "$travel_url" -qAtc "SELECT 1" >/dev/null 2>&1; then
      echo "DANDORI_DEV_KEEP: no $travel to resume; start once without it" >&2
      exit 1
    fi
    # The fake Auth gives an email without an id a new User each start: pin it to its own.
    pinned=()
    users="${DANDORI_DEV_USERS:-}"
    for user in ${users//,/ }; do
      case "$user" in
        *:*) pinned+=("$user") ;;
        *)
          id=$(psql "$travel_url" -qAt -v email="$user" <<<'SELECT id FROM "user" WHERE email = :'"'email'")
          pinned+=("$user${id:+:$id}")
          ;;
      esac
    done
    export DANDORI_DEV_USERS="$(IFS=,; echo "${pinned[*]}")"
    export DANDORI_DATABASE_URL="$travel_url"
    latest=$(psql "$travel_url" -qAtc "SELECT max(up_to) FROM kitchen")
    echo "resuming $travel as ${DANDORI_DEV_USERS:-its own Users}; its kitchens are up to $latest: a DANDORI_DEV_NOW before that leaves them ahead"
    if [ -n "${DANDORI_DEV_SEED:-}" ] && [ -z "${DANDORI_DEV_NOW:-}" ]; then
      # The story's clock resumes where its kitchens are up to.
      DANDORI_DEV_NOW=$(psql "$travel_url" -qAtc "SELECT to_char(max(up_to) AT TIME ZONE 'UTC', 'YYYY-MM-DD\"T\"HH24:MI:SS\"Z\"') FROM kitchen")
      export DANDORI_DEV_NOW
    fi
  else
    case "${DANDORI_DEV_USERS:-}" in
      *:*)
        if [ -n "${DANDORI_DEV_SEED:-}" ]; then
          echo "DANDORI_DEV_SEED seeds a database of its own: pin no User of the dev database" >&2
          exit 1
        fi
        echo "dev mode on the dev database, for the pinned User: back it up first (docs/agents/dev-mode.md)"
        ;;
      *)
        PGOPTIONS="-c client_min_messages=warning" psql "$DANDORI_DATABASE_URL" -q \
          -c "DROP DATABASE IF EXISTS $travel WITH (FORCE)" -c "CREATE DATABASE $travel"
        export DANDORI_DATABASE_URL="$travel_url"
        ;;
    esac
  fi
fi
# DANDORI_DEMO_KITCHENS runs the demo (internal/demo) on a database of its own, made afresh
# each start, without the secrets and the DANDORI_LLM=claude of .env it refuses.
if [ -n "${DANDORI_DEMO_KITCHENS:-}" ]; then
  demo="dandori_demo_${DANDORI_ADDR##*:}"
  PGOPTIONS="-c client_min_messages=warning" psql "$DANDORI_DATABASE_URL" -q \
    -c "DROP DATABASE IF EXISTS $demo WITH (FORCE)" -c "CREATE DATABASE $demo"
  export DANDORI_DATABASE_URL="${DANDORI_DATABASE_URL%/*}/$demo?sslmode=disable"
  unset DANDORI_SUPABASE_URL DANDORI_SUPABASE_PUBLISHABLE_KEY ANTHROPIC_API_KEY DANDORI_LLM
fi
exec go run ./cmd/dandori
