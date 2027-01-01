#!/usr/bin/env bash
# Runs the test suite: mise run check's last step. The full suite, unless
# DANDORI_TEST_PART names a part of it: a kind of test, app or browser (those named
# TestBrowser), and which of that kind:
#   <kind> 2/6   the second sixth of internal/app's, which take nearly all the time
#   <kind> rest  every other package's
# A browser part fails if no test passed: without Chromium they all skip locally, which go
# test hides behind "ok".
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

if [ "$kind" != browser ]; then
  exec go test -count=1 "${args[@]}"
fi

log=$(mktemp)
trap 'rm -f "$log"' EXIT
if ! go test -count=1 -v "${args[@]}" 2>&1 | tee "$log" | grep --line-buffered -E '^(ok|FAIL|\?)\s'; then
  cat "$log"
  exit 1
fi
grep -- '--- PASS: TestBrowser' "$log" || { echo "no browser test passed: did they skip?" >&2; exit 1; }
