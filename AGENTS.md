## Working on an issue

Implement each issue on its own feature branch off `main`, named `<issue>-<slug>` (e.g. `6-profile`), created before the first commit. `main` takes work only through PRs. This overrides any skill step that says to commit to the current branch.

The tag `v1` is the codebase before this one, with no history in common: read it (`git show v1:<path>`) to port code whose model hasn't changed. See `docs/adr/0014-v2-is-a-new-codebase.md`.

Before writing code, list the domain decisions the issue leaves open (behaviour it implies but doesn't state) and confirm them with the user.

Before every commit, run `mise run check`: everything CI runs. The pre-commit hook, which `mise install` turns on, runs its fast part, `mise run guardrails`. Commit before running `code-review`, which reads `HEAD`. Review the commit that fixes its findings too, against the Names and Comments sections of `docs/agents/coding-standards.md`.

## Worktrees

Make a worktree with `scripts/worktree.sh add <branch>`, never a bare `git worktree add`: it goes beside the main checkout, as `../dandori-<branch>`, with the gitignored `.env`, settings and skills linked to the main checkout's, so an edit to one there is an edit to all. Remove it with `scripts/worktree.sh remove <path>`. Claude Code's own worktrees go through the same script, but it never removes a subagent's: remove that one when its work is done. A dev server in a second worktree needs its own `DANDORI_DEV_ADDR`, and `mise run testdb` replaces the test server they all share.

## Agent skills

### Issue tracker

Issues are tracked in GitHub Issues via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default five-label vocabulary (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` + `docs/adr/` at the repo root. See `docs/agents/domain.md`.

### Code layout

Code is grouped by feature, each with handlers, a `Service` and a store, in an order `internal/web/order_test.go` holds. See `docs/adr/0006-package-by-feature-with-a-service-per-feature.md` before adding or moving code.

### Tests

Tests sit at the two seams issues name, Seam-1 (the app over HTTP) and Seam-2 (the domain core). See `docs/agents/testing.md` before writing one.

### Comments

Write a comment only for what the code can't show: a why, a contract, a trap or a limit. Most functions, types and tests need none, exported ones included, even where the code around them has one. See Comments in `docs/agents/coding-standards.md` before writing one.

### UI

Any UI work follows the design system in `docs/design.md`: build pages from the shared templ components in `internal/web` and style with the tokens in `app.css`. The rules code review checks are in `docs/agents/coding-standards.md`. Load the `htmx-guidance` skill before writing htmx markup: the vendored htmx is version 4.

### Browser

Diagnosing a page in a browser, whether a style that won't apply, a slow load or swap, an accessibility failure or a leak, goes through the `chrome-devtools` MCP server, which the user's own config holds, not `.mcp.json`. Clicking through a built page and PR screenshots go to the `browser-check` agent, with the brief its description asks for: start the dev server first, and fix what it reports. Design work, where you judge the look as you change it, drives `playwright-brave` from your own session. See `docs/agents/browser-tools.md` before opening either.

### Dev mode

`DANDORI_DEV_NOW` runs the dev server on a manual clock at that time, with a fake Supabase Auth and the `/_test/` routes a driver needs: the clock switch, the mailbox, the fake Auth. A state that depends on the date is reached by jumping the clock, not by editing the dev database. `docs/agents/dev-mode.md` is how, and what the app does when the clock jumps.

### Dev seed

`DANDORI_DEV_SEED=story mise run dev` seeds a cast of Users with weeks of history, at Wed 25 Nov 2026 12:30, so every page can be reviewed in the states a User reaches. `docs/agents/seed.md` lists the cast and each page's state for each, and `mise run tour` screenshots them all, at desktop and phone widths, into `.tour/index.html`. `mise run shots` retakes the landing page's and the README's pictures from the same story: run it after a change to a page they show. An issue that adds a page, a sheet or a new state of one adds that state to the story and its table: `docs/agents/coding-standards.md` has the rule.

### Changing what agents read

A change to this file, `docs/agents/`, a skill or a hook is measured: `evals/agents/README.md` replays failures agents had here, before and after it.

### PR screenshots

A PR body shows images from the orphan branch `pr-images`: `mise run pr-image <pr> <image>...` publishes them and prints the `<img>` tags.

### Grafana

What the server did, in production or a `mise run dev` run (a slow request, an error, a slow or costly Run, a beat, an alert email), and dashboards of it, go through the `grafana` MCP server in `.mcp.json`: Grafana Cloud, where its spans and logs land. Investigate with the `grafana-debugging` skill. For anything else, such as creating a dashboard or an alert, see `docs/agents/grafana.md` first.
