#!/usr/bin/env bash
# Runs the full test suite: mise run check's last step.
# DANDORI_TEST_FLAGS adds go test flags, as CI's jobs split the suite: check runs it
# with -skip ^TestBrowser, and browser with -run ^TestBrowser.
# With DANDORI_TEST_LOG set, as CI's browser job sets it, the run is verbose into
# that file, so a later step can tell the browser tests passed rather than skipped
# without running them again. The console still shows one line per package, and the
# whole log if a test fails.
set -euo pipefail

read -ra flags <<<"${DANDORI_TEST_FLAGS:-}"

if [ -z "${DANDORI_TEST_LOG:-}" ]; then
  exec go test -count=1 "${flags[@]}" ./...
fi

if go test -count=1 -v "${flags[@]}" ./... 2>&1 | tee "$DANDORI_TEST_LOG" | grep --line-buffered -E '^(ok|FAIL|\?)\s'; then
  exit 0
fi
cat "$DANDORI_TEST_LOG"
exit 1
