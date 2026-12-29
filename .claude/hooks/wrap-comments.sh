#!/usr/bin/env bash
# PostToolUse hook on Edit|Write|Bash: formats the .go or .templ files just written, as
# mise run format does, so no check fails on it. After Edit or Write that is the file
# written; after Bash, the changed files (by git) modified since the hook last ran, as a
# script editing files leaves them, in this checkout, the one the command ran in and any
# worktree it names. What it can't fix goes back to the agent, on stderr with exit 2: a
# comment to rewrap by hand (a list), one over three lines, a name the glossary tests refuse.
input=$(cat)
cd "$CLAUDE_PROJECT_DIR" || exit 0
export MISE_ACTIVATE_AGGRESSIVE=1
command=$(jq -r '.tool_input.command // empty' <<<"$input")
file=$(jq -r '.tool_input.file_path // empty' <<<"$input")
cwd=$(jq -r '.cwd // empty' <<<"$input")
refused=

changed() {
  { git diff --name-only HEAD; git ls-files --others --exclude-standard; } |
    grep -E '\.(go|templ)$' | grep -v '_templ\.go$' | sort -u
}

# Comments with a line the working tree adds, over three lines long: "path: n lines: first
# line". Each is told once, as one that is a contract stays.
long_comments() {
  local f told
  told=$(git rev-parse --git-path claude-long-comments)
  touch "$told"
  for f in "$@"; do
    git ls-files --error-unmatch "$f" >/dev/null 2>&1 && added=$(git diff -U0 HEAD -- "$f" | sed -nE 's/^@@ -\S+ \+([0-9]+)(,([0-9]+))? .*/\1 \3/p') || added="1 1000000"
    awk -v f="$f" -v added="$added" '
      BEGIN { n = split(added, a, "\n"); for (i = 1; i <= n; i++) { split(a[i], r, " "); from[i] = r[1]; to[i] = r[1] + (r[2] == "" ? 1 : r[2]) - 1 } }
      function close_() { if (len > 3 && isnew && first !~ /\/\/ (Package|Command) /) print f ": " len " lines: " first; len = isnew = 0 }
      /^[ \t]*\/\/ ?/ { if (!len++) first = $0; for (i = 1; i <= n; i++) if (NR >= from[i] && NR <= to[i]) isnew = 1; next }
      { close_() } END { close_() }' "$f"
  done | grep -vxFf "$told" | head -20 | tee -a "$told"
}

# In the checkout it is run in, on the files given.
format() {
  local out names long
  out=$(mise exec -- go run ./scripts/wrap "$@" 2>&1) || { echo "$out" >&2; exit 2; }
  case "$out" in
    *"by hand"*) echo "$out" >&2; refused=1 ;;
  esac
  # Only the refused names: a file that doesn't parse mid-edit is no news.
  names=$(mise exec -- go test -count=1 -run '^(TestNamesAvoidWhatTheGlossaryAvoids|TestIDsSayWhose)$' ./internal/web 2>&1 | grep 'glossary_test\.go:.*\(GLOSSARY\.md avoids\|says whose\)')
  [ -z "$names" ] || { echo "$names" >&2; refused=1; }
  long=$(long_comments "$@")
  [ -z "$long" ] || { printf '%s\nA comment is three lines at most, unless it is a contract that cannot be split: keep the why, contract, trap or limit, and move the rest to docs/design.md or an ADR.\n' "$long" >&2; refused=1; }
}

if [ -z "$file" ]; then
  mapfile -t roots < <({ pwd -P; git -C "${cwd:-.}" rev-parse --show-toplevel 2>/dev/null
    git worktree list --porcelain | sed -n 's/^worktree //p' | while read -r w; do
      [[ $command == *"$w"* || $command == *"../${w##*/}"* ]] && echo "$w"
    done; } | sort -u)
  for root in "${roots[@]}"; do
    cd "$root" && [ -d scripts/wrap ] || continue
    stamp=$(git rev-parse --git-path claude-wrap-stamp)
    [ -e "$stamp" ] || { touch "$stamp"; continue; }
    mapfile -t files < <(changed | while read -r f; do [ "$f" -nt "$stamp" ] && echo "$f"; done)
    [ ${#files[@]} -eq 0 ] || format "${files[@]}"
    touch "$stamp"
  done
else
  [[ $file =~ \.(go|templ)$ && $file != *_templ.go && -f $file ]] || exit 0
  root=$(git -C "$(dirname "$file")" rev-parse --show-toplevel 2>/dev/null) || exit 0
  # Another repository's files aren't ours to format.
  [ "$(git -C "$root" rev-parse --path-format=absolute --git-common-dir)" = "$(git rev-parse --path-format=absolute --git-common-dir)" ] || exit 0
  cd "$root" && format "$(realpath --relative-to="$root" "$file")"
fi
[ -z "$refused" ] || exit 2
