#!/usr/bin/env bash
# Runs the test suite: mise run check's last step. The full suite, unless
# DANDORI_TEST_PART names a part of it, as each of CI's jobs does. A part is a kind of
# test, app or browser (those named TestBrowser), and which of that kind it runs:
#   <kind> 2/6   the second sixth of internal/app's, which take nearly all the time
#   <kind> rest  every other package's
# With DANDORI_TEST_LOG set, as CI's browser job sets it, the run is verbose into
# that file, so a later step can tell the browser tests passed rather than skipped
# without running them again. The console still shows one line per package, and the
# whole log if a test fails.
set -euo pipefail

read -r kind share <<<"${DANDORI_TEST_PART:-all}"
case "$kind" in
  all) args=(./...) ;;
  app) args=(-skip '^TestBrowser') named=(-v) ;;
  browser) args=(-run '^TestBrowser') named=() ;;
  *) echo "DANDORI_TEST_PART: no kind of test is called $kind" >&2; exit 2 ;;
esac
if [ "$share" = rest ]; then
  mapfile -t others < <(go list ./... | grep -v '/internal/app$')
  args+=("${others[@]}")
elif [ "$kind" != all ]; then
  # Dealt out in turn, so a file's slow tests, which sit together, land in different shares.
  tests=$(grep -rhoE '^func Test\w+' internal/app/*_test.go | cut -d' ' -f2 | grep -vx TestMain |
    grep "${named[@]}" '^TestBrowser' | awk -v share="${share%/*}" -v of="${share#*/}" 'NR % of == share % of' | paste -sd'|')
  args=(-run "^($tests)\$" ./internal/app)
fi

if [ -z "${DANDORI_TEST_LOG:-}" ]; then
  exec go test -count=1 "${args[@]}"
fi

if go test -count=1 -v "${args[@]}" 2>&1 | tee "$DANDORI_TEST_LOG" | grep --line-buffered -E '^(ok|FAIL|\?)\s'; then
  exit 0
fi
cat "$DANDORI_TEST_LOG"
exit 1
