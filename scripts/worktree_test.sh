#!/usr/bin/env bash
# Self-test for worktree.sh, on a throwaway origin and clone.
# Run: bash scripts/worktree_test.sh
set -eEuo pipefail

here=$(cd "$(dirname "$0")" && pwd)
T=$(realpath "$(mktemp -d)")
trap 'rm -rf "$T"' EXIT
trap 'echo "FAIL line $LINENO" >&2' ERR
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t

git init -q --bare -b main "$T/origin.git"
git clone -q "$T/origin.git" "$T/app" 2>/dev/null # empty-repo warning
cd "$T/app"
mkdir -p scripts .claude/skills/tracked .claude/skills/local
cp "$here/worktree.sh" scripts/
printf '.env\n.claude/skills/*\n!.claude/skills/tracked\n' > .gitignore
echo t > .claude/skills/tracked/SKILL.md
git add . && git commit -q -m init && git push -q origin HEAD:main
echo secret > .env
echo l > .claude/skills/local/SKILL.md

# add prints the path alone, links what git ignores, and leaves the worktree clean.
wt=$(scripts/worktree.sh add 7-a 2>/dev/null)
[ "$wt" = "$T/app-7-a" ]
[ "$(cat "$wt/.env")" = secret ]
[ "$(cat "$wt/.claude/skills/local/SKILL.md")" = l ]
[ ! -L "$wt/.claude/skills/tracked" ]
[ -z "$(git -C "$wt" status --porcelain)" ]

# Again, from inside a worktree: the same one, and a new one still goes beside the main checkout.
[ "$(cd "$wt" && scripts/worktree.sh add 7-a 2>/dev/null)" = "$wt" ]
[ "$(cd "$wt" && scripts/worktree.sh add fix/b 2>/dev/null)" = "$T/app-fix-b" ]

# Another branch of the same folder name is refused; one switched to in its folder is kept.
! scripts/worktree.sh add fix-b 2>/dev/null || false
git -C "$wt" switch -q -c 7-renamed
[ "$(scripts/worktree.sh add 7-a 2>/dev/null)" = "$wt" ]
git -C "$wt" switch -q 7-a && git branch -q -D 7-renamed

# Uncommitted work is kept.
echo x > "$wt/new"
! scripts/worktree.sh remove "$wt" 2>/dev/null || false
[ -f "$wt/new" ]

# Unmerged commits keep their branch, and add takes it up again.
git -C "$wt" add new && git -C "$wt" commit -q -m new
scripts/worktree.sh remove "$wt" 2>/dev/null
[ ! -e "$wt" ]
[ -f "$(scripts/worktree.sh add 7-a 2>/dev/null)/new" ]

# A branch with nothing of its own goes too, by the worktree's own script; the linked files stay.
(cd "$T/app-fix-b" && scripts/worktree.sh remove . 2>/dev/null)
[ ! -e "$T/app-fix-b" ]
[ -z "$(git branch --list fix/b)" ]
[ -f .env ] && [ -f .claude/skills/local/SKILL.md ]
echo ok
