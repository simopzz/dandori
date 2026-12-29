#!/usr/bin/env bash
# Makes and removes worktrees beside the main checkout, by hand or from Claude Code's
# WorktreeCreate and WorktreeRemove hooks:
#   scripts/worktree.sh add <branch>    ../dandori-<branch>, on a new branch off origin/main or the existing one
#   scripts/worktree.sh remove <path>   and its branch, if origin/main has all its commits
# add's stdout is the worktree's path alone, which the hook reads: the rest goes to stderr.
set -euo pipefail

# Gitignored, so a new worktree lacks them.
linked=(.env .claude/settings.local.json .claude/skills .claude/agents .agents/skills .impeccable/config.local.json)

usage() { echo "usage: scripts/worktree.sh add <branch> | remove <path>" >&2; exit 2; }

common_dir() { git -C "$1" rev-parse --path-format=absolute --git-common-dir 2>/dev/null; }

add() {
  local branch=$1 wt="$main-${1//\//-}" f current
  git check-ref-format --branch "$branch" >/dev/null
  if [ "$(common_dir "$wt")" != "$main/.git" ]; then
    if git show-ref -q --verify "refs/heads/$branch"; then
      git worktree add "$wt" "$branch" >&2
    else
      git fetch -q origin main || echo "origin is unreachable: branching off the origin/main last fetched" >&2
      git worktree add --no-track -b "$branch" "$wt" origin/main >&2
    fi
  fi
  current=$(git -C "$wt" branch --show-current)
  if [ "$current" != "$branch" ]; then
    # Another name for the same folder is a clash; any other branch was switched to there.
    [ "${current//\//-}" != "${branch//\//-}" ] || { echo "$wt is the worktree of $current" >&2; exit 1; }
    echo "$wt is on ${current:-no branch}, not $branch" >&2
  fi
  while IFS= read -r -d '' f; do
    f=${f%/}
    [ -e "$wt/$f" ] || { mkdir -p "$(dirname "$wt/$f")"; ln -s "$main/$f" "$wt/$f"; }
  done < <(git ls-files -z --others --ignored --exclude-standard --directory -- "${linked[@]}")
  echo "$wt"
}

remove() {
  local wt=$1 branch
  branch=$(git -C "$wt" branch --show-current)
  # Without --force, git refuses a worktree with uncommitted work.
  git worktree remove "$wt" >&2
  [ -n "$branch" ] || return 0
  if git merge-base --is-ancestor "$branch" origin/main; then
    git branch -q -D "$branch"
  else
    echo "kept branch $branch: origin/main lacks some of its commits (a squash merge looks the same)" >&2
  fi
}

# In a function, as bash reads a script while running it and remove may delete this file.
run() {
  [ $# -eq 2 ] && [ -n "$2" ] || usage
  local target=$2
  [ "$1" != remove ] || target=$(realpath -e "$2")
  main=$(dirname "$(common_dir "$(dirname "$0")")")
  cd "$main"
  case "$1" in
    add) add "$target" ;;
    remove) remove "$target" ;;
    *) usage ;;
  esac
  exit
}
run "$@"
