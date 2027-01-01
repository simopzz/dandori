#!/usr/bin/env bash
# Puts the recording that manifest.json names in the R2 bucket, for the owner to run once
# they have watched it: mise run upload-video. A file already in the bucket is never
# replaced, as an old page or link may play it. The key is in the owner's .env only.
set -euo pipefail
: "${R2_BUCKET:?set it in .env}" "${R2_ENDPOINT:?set it in .env}"
: "${R2_ACCESS_KEY_ID:?set it in .env}" "${R2_SECRET_ACCESS_KEY:?set it in .env}"

changed=$(git status --porcelain)
[ -z "$changed" ] || { printf 'commit first: the checkout has changes:\n%s\n' "$changed" >&2; exit 1; }
commit=$(jq -er '.video.commit[:7]' internal/web/static/landing/manifest.json)
files=(.video/dandori-"$commit"-{desktop,phone}.mp4)
for f in "${files[@]}"; do
  [ -f "$f" ] || { echo "no $f: the recording is on the machine that ran mise run video" >&2; exit 1; }
done

answer=$(mktemp)
trap 'rm -f "$answer"' EXIT
failed=0
for f in "${files[@]}"; do
  name=${f##*/}
  # The key goes in on stdin: arguments show in the list of processes.
  status=$(curl -sS -o "$answer" -w '%{http_code}' --aws-sigv4 aws:amz:auto:s3 -K - -T "$f" \
    -H 'If-None-Match: *' -H 'Content-Type: video/mp4' \
    -H 'Cache-Control: public, max-age=31536000, immutable' \
    "$R2_ENDPOINT/$R2_BUCKET/$name" <<<"user = \"$R2_ACCESS_KEY_ID:$R2_SECRET_ACCESS_KEY\"") || status="no answer"
  case "$status" in
    200) echo "https://media.dandori.simopzz.com/$name" ;;
    412) echo "$name is already in the bucket, and was left as it is" >&2; failed=1 ;;
    *) echo "$name: R2 answered $status" >&2; cat "$answer" >&2; failed=1 ;;
  esac
done
[ "$failed" = 0 ] || exit 1
echo "To play it, set videoCommit in internal/landing/landing.go to \"$commit\"."
