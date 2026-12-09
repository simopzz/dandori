#!/usr/bin/env bash
# PostToolUse hook on Edit|Write|Bash: rewraps the Go comments of the .go or .templ files
# just written, so TestCommentsWrap never fails a check. After Edit or Write that is the
# file written; after Bash, the changed files (by git) modified since the hook last ran,
# as a script editing files leaves them. A comment it can't rewrap (a list) goes back to
# the agent, on stderr with exit 2, to rewrap by hand.
input=$(cat)
cd "$CLAUDE_PROJECT_DIR" || exit 0
stamp=$(git rev-parse --git-path claude-wrap-stamp)
if [ "$(jq -r '.tool_name' <<<"$input")" = Bash ]; then
  [ -e "$stamp" ] || { touch "$stamp"; exit 0; }
  mapfile -t files < <({ git diff --name-only HEAD; git ls-files --others --exclude-standard; } |
    grep -E '\.(go|templ)$' | grep -v '_templ\.go$' | sort -u |
    while read -r f; do [ "$f" -nt "$stamp" ] && echo "$f"; done)
  touch "$stamp"
else
  f=$(jq -r '.tool_input.file_path // empty' <<<"$input")
  case "$f" in
    "$CLAUDE_PROJECT_DIR"/*.go | "$CLAUDE_PROJECT_DIR"/*.templ) files=("$f") ;;
    *) exit 0 ;;
  esac
fi
[ ${#files[@]} -gt 0 ] || exit 0
out=$(MISE_ACTIVATE_AGGRESSIVE=1 mise exec -- go run ./scripts/wrap "${files[@]}" 2>&1) || { echo "$out" >&2; exit 2; }
case "$out" in
  *"by hand"*) echo "$out" >&2; exit 2 ;;
esac
