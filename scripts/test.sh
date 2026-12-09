#!/usr/bin/env bash
# Runs the full test suite: mise run check's last step.
# With DANDORI_TEST_LOG set, as CI sets it, the run is verbose into that file, so a
# later step can tell the browser tests passed rather than skipped without running
# them again. The console still shows one line per package, and the whole log if a
# test fails.
set -euo pipefail

if [ -z "${DANDORI_TEST_LOG:-}" ]; then
  exec go test -count=1 ./...
fi

if go test -count=1 -v ./... 2>&1 | tee "$DANDORI_TEST_LOG" | grep --line-buffered -E '^(ok|FAIL|\?)\s'; then
  exit 0
fi
cat "$DANDORI_TEST_LOG"
exit 1
