#!/usr/bin/env bash
# The disposable Postgres + pgvector server the tests create their databases on.
#   start  replaces one already running, without waiting for it to accept connections
#   wait   waits until it accepts connections over TCP
# With neither, as `mise run testdb` runs it, it does both. CI runs start in the
# background before it installs anything, so the image pull overlaps its other setup,
# and wait just before the tests. Docker needs sudo.
#
# Its data is thrown away, so it never waits for the disk: the data directory is on
# tmpfs and fsync is off. With fsync on, the seam-1 tests running in parallel spend most
# of their time on commits. Every worktree's suite shares it, and several at once need
# more than Postgres's default of 100 connections. pg_isready over TCP, as devdb's: while
# the image initialises, its temporary server listens only on the socket. The tmpfs is the
# image's PGDATA up to pg17: from pg18 it moves to /var/lib/postgresql/<major>/docker.
set -euo pipefail

image=pgvector/pgvector:pg17

start() {
  sudo docker rm -f dandori-testdb >/dev/null 2>&1 || true
  # A pull from Docker Hub can stall for minutes, so one is dropped after 40 seconds and
  # tried again. Then docker run pulls with no limit, for a connection that is only slow.
  for _ in 1 2; do
    sudo docker image inspect "$image" >/dev/null 2>&1 && break
    sudo timeout 40 docker pull -q "$image" >/dev/null || echo "the pull of $image failed or took over 40 seconds" >&2
  done
  sudo docker run -d --rm --name dandori-testdb -e POSTGRES_PASSWORD=postgres \
    -p 127.0.0.1:5433:5432 --tmpfs /var/lib/postgresql/data "$image" \
    -c fsync=off -c synchronous_commit=off -c full_page_writes=off \
    -c max_connections=500 >/dev/null
}

# Until start has created the container, docker exec fails as pg_isready would. Once
# start has returned, a container gone (--rm) means the server exited, and the wait fails.
wait_ready() {
  until sudo docker exec dandori-testdb pg_isready -q -h 127.0.0.1 2>/dev/null; do
    if [ "${1:-}" = started ] && ! sudo docker container inspect dandori-testdb >/dev/null 2>&1; then
      echo "dandori-testdb exited before it accepted connections" >&2
      exit 1
    fi
    sleep 0.5
  done
  # The role the first migration creates is the whole server's, so two template databases
  # migrating at once on a fresh server would collide on it. Fails if it is there already.
  sudo docker exec dandori-testdb psql -qU postgres -c 'CREATE ROLE authenticated NOLOGIN NOINHERIT' >/dev/null 2>&1 || true
}

case "${1:-}" in
  start) start ;;
  wait) wait_ready ;;
  "") start; wait_ready started ;;
  *) echo "usage: scripts/testdb.sh [start|wait]" >&2; exit 2 ;;
esac
