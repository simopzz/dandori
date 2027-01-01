#!/usr/bin/env bash
# Deploys $DANDORI_IMAGE to $HOST over SSH, as ci.yml's deploy job does:
#   app    production, which pulls the image from GHCR
#   demo   the public demo (ADR-0026), once app has pulled the image
# The values each one's .env takes come from the environment.
set -euo pipefail

# Compose reads what is in single quotes as it is.
dotenv() {
  local name
  for name in "$@"; do printf "%s='%s'\n" "$name" "${!name}"; done
}

app() {
  scp deploy/compose.yaml deploy/Caddyfile "$HOST:/srv/dandori/"
  dotenv DANDORI_IMAGE DANDORI_DOMAIN DANDORI_DATABASE_URL DANDORI_SUPABASE_URL \
    DANDORI_SUPABASE_PUBLISHABLE_KEY OTEL_EXPORTER_OTLP_ENDPOINT OTEL_EXPORTER_OTLP_HEADERS \
    ANTHROPIC_API_KEY DANDORI_MODEL DANDORI_FARO_URL DANDORI_PYROSCOPE_URL \
    DANDORI_PYROSCOPE_USER DANDORI_PYROSCOPE_TOKEN |
    ssh "$HOST" 'umask 077 && cat > /srv/dandori/.env'
  # shellcheck disable=SC2029 # The runner's GITHUB_ACTOR, which the server lacks.
  printf '%s' "$GHCR_TOKEN" | ssh "$HOST" "docker login ghcr.io -u '$GITHUB_ACTOR' --password-stdin"
  ssh "$HOST" 'cd /srv/dandori && docker compose pull && docker compose up -d --wait --wait-timeout 120 --remove-orphans'
  # Compose doesn't restart Caddy for a changed Caddyfile.
  ssh "$HOST" 'cd /srv/dandori && docker compose exec -T caddy caddy reload --config /etc/caddy/Caddyfile'
  ssh "$HOST" 'docker logout ghcr.io; docker image prune -af'
}

demo() {
  ssh "$HOST" 'mkdir -p /srv/dandori/demo'
  scp deploy/demo/compose.yaml "$HOST:/srv/dandori/demo/"
  dotenv DANDORI_IMAGE OTEL_EXPORTER_OTLP_ENDPOINT DEMO_OTEL_EXPORTER_OTLP_HEADERS |
    ssh "$HOST" 'umask 077 && cat > /srv/dandori/demo/.env'
  # It prints nothing while the story plays, and the runner's network drops an idle connection.
  ssh -o ServerAliveInterval=30 "$HOST" 'cd /srv/dandori/demo && docker compose up -d --wait --wait-timeout 600 --remove-orphans'
  ssh "$HOST" 'docker image prune -af'
}

case "${1:-}" in
  app) app ;;
  demo) demo ;;
  *) echo "usage: deploy/deploy.sh app|demo" >&2; exit 2 ;;
esac
