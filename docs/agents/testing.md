# Testing

Tests sit at two seams. Issues name them in their acceptance criteria. An adapter whose behaviour the fakes stand in for, and so no Seam-1 test reaches, is tested on its own against a fake of the service it calls.

Time is an input (ADR-0014): the app reads it only from the `clock.Clock` it is built with, and `internal/clock`'s guardrail fails any `time.Now`, `time.Since` or `time.Until` elsewhere, tests and templates included. A test moves the clock; it never waits for it.

## Seam 1: the app over HTTP

`internal/app/*_test.go`. `apptest.Start` boots the whole app in-process against its own freshly migrated Postgres + pgvector database, cloned per test, and runs the test in parallel with every other: a Seam-1 test changes no state another can see, and can't call `t.Setenv`. Start the server once with `mise run testdb`, which runs it on tmpfs without waiting for the disk. The app runs on `h.Clock`, a `clock.Manual` standing at the start of Monday 2 November 2026 in `clock.DefaultZone` (Europe/Rome) until the test moves it. The scheduler beats on that clock too: moving it past a multiple of five minutes runs the beat for every User before the move returns, once however many it passes. Assert on what the User sees, and reach into the database with `h.Exec` only to stand in for something no page does yet, or for a failure, and `h.Scan` only to check what no page shows yet; `h.Logged()` is what the app has logged. The app makes no spans unless a test gives it a tracer provider through `apptest.WithConfig`, as `spans_test.go` does with an in-memory exporter, read only once every request span begun has ended: the server ends one after the client already has its response. Seam 1 has two layers.

### Scenarios (the bulk)

A scenario is a Go test told as Given/When/Then over the clock, through `apptest.NewScenario(t)`:

```go
s := apptest.NewScenario(t)
s.At("Tue 10:00")    // Given: the clock moves forward to the next Tuesday, 10:00
s.Open("/")          // When: the User opens a page
s.Sees("Tue, Nov 3") // Then: its main content shows this
s.NextDay()          // the same time tomorrow
```

Every page but sign-in needs a signed-in User. `apptest` starts a fake Supabase Auth beside the app (`h.Auth`): it emails magic links only to invited Users, into a mailbox the test reads, and signs sessions that expire an hour after they're issued by the app's clock. Moving the clock past that takes the app through a refresh, as in production. `s.Invite(email)` stands in for an invitation from Supabase's dashboard, and `s.SignsIn(email)` signs in through the pages and the emailed link (`h.Invite` and `h.SignIn` outside a scenario, `b.SignIn` in a browser). A first sign-in lands on the Language choice, before anything else: `s.ChoosesLanguage("English")` picks one, and `h.SignUp` and `b.SignUp` sign in for the first time and choose English, for a test that needs only a signed-in User. Each owned table's rows are seen only by their User through row-level security, so a fixture inserted with `h.Exec` (as the admin role) needs that User's `user_id`.

`At` takes a weekday and a time, the next one from now, or a date and a time (`"2026-11-03 10:00"`); the clock never moves back. Each step goes on a timeline of what happened at what time, which a failed scenario prints. `apptest.WithDemo(n, recipes.DemoLLM{})` boots the app in demo mode instead, its `n` Demo Kitchens played on the story's clock before `Start` returns, behind the demo's own routes, with no `/_test/` route, and `devmode.Script` answers a Visitor's planning Runs without its pauses (a paste fails: that script has no reader); `WithDemoStarting` leaves them unplayed until `h.PlayDemo`, for the "starting" page. A step the DSL lacks goes on `Scenario` as a method that records itself, rather than into one test; a scenario can still use the `Harness` it embeds. A test that needs a Plan names it in an `apptest.Plan`: its Recipes, Ingredients and Portions by name, its Slots as `"2026-11-06 lunch"`. `s.ApprovesPlan(cycle, plan)` opens the Cycle, has the planner draft the Plan through its real tools, and approves it. `s.DraftsPlan(plan, summary)` only scripts the planner, for a Run started another way or a Plan Proposal left pending, and `s.ApprovesPlanProposal()` approves one. A draft the Plan Verdict refuses fails the test. `apptest` alone reads ids from the planner's prompt. Only a test about the planner itself (what it is told, retries, a refused draft) scripts `s.Model` by hand, with `plan.Draft(t, req)`, or with `idIn` from `internal/app/planning_test.go` for an id no name gives. The lower-level helpers drive pages the way a browser does: `apptest.Form(t, page, id)` reads a form to post, `apptest.Link(t, page, text)` follows a link, and `apptest.Text(body)` is the page's main content without markup. A form that swaps its own fragment (`httpx.IsHTMX`) is tested both ways: posted as htmx with `HTMXPostForm`, checking the fragment, and as a plain browser, checking the page it lands on.

### Browser tests (a few per page)

`h.Browser(t)` opens a headless Chromium on the app through playwright-go, for each page's main path as the User gets it, with htmx, CSS and scripts: `Open`, `Sees`, and the rest of `playwright.Page`. `b.Hold(t, path)` holds the browser's requests to a path, as a slow server would, until the test calls `Release` on what it returns, or `Fail` to drop them as a lost connection would; `Count` is how many it held. It sets the clock with `SetClock`, which posts to `POST /_test/clock`: a switch the dev mode serves on the same path, and mounts only when `DANDORI_DEV_NOW` is set, so the production binary has none. `b.Shot(t, name)` saves the page as `name.png` in the folder `DANDORI_SHOTS` names, so `DANDORI_SHOTS=<dir> go test ./internal/app -run <test>` gives a PR its images with no dev server: take each after an assertion, which has waited for the swap. Each test gets a browser context of its own, with its own cookies and storage, in one Chromium the package's tests share: a package whose tests open a Browser calls `apptest.Main(m)` from its `TestMain`, which stops that Chromium once they have run. Install the browser once with `mise run browsers`. Without it, browser tests skip locally and fail in CI, which installs it. A test that opens a browser is named `TestBrowser…`: CI runs those in a `browser` job of its own, beside `check`, which runs the rest and has no Chromium, so a browser test named otherwise fails there.

A throwaway test, such as one taking screenshots to look at, goes in `internal/app` as `zz_<name>_test.go`, beside the scenario helpers it needs (a test outside the module can't import `apptest`), and is deleted before the commit: the pre-commit hook lints every `.go` file in a package, ignored by git or not.

### What a failed test leaves

A Seam-1 test that fails prints, after a scenario's timeline, every request its app served, in the order each arrived, then `h.Logged()`; one that passes prints neither. Each line is a number, the method, the path with its query, `HX-Request-Type` (`-` for none) and the status, or `open` for a request still unanswered when the test ended. Static files and the `/_test/` routes are in it: a clock jump between two requests, or a full GET clearing the notice cookie, is often the explanation. It has no durations, since only `internal/clock` reads the machine's time.

With `DANDORI_TRACES` naming a folder, every page `h.Browser` or `h.BrowserWithoutJS` opens is traced, and a test that fails saves two files there per browser, named for the test with `/` as `_`, adding `-2`, `-3` and so on from its second browser: `<name>.zip`, a Playwright trace of its actions and console, and `<name>.har`, every request and response with its body. A test that passes saves neither. The trace takes no DOM snapshots or screenshots: snapshots cost the browser tests 12% of `internal/app`'s time, and a trace records the network only with them, hence the HAR, which costs under 5%. CI's `browser` job sets `DANDORI_TRACES` and, when it fails, uploads the folder as the run's `traces` artifact, kept 14 days; failed tests are never retried, so a flaky one stays red with its evidence. `gh run download <run> -n traces` fetches it.

`show-trace` is a GUI; read both from the command line with `jq`:

```sh
unzip -d trace <name>.zip   # trace/trace.trace: one JSON record per line
# What the browser did, and what its console said, in order:
jq -r 'select(.type=="before") | "\(.startTime|floor)  \(.apiName // .method) \(.params.selector // .params.url // "")"' trace/trace.trace
jq -r 'select(.type=="console") | "\(.messageType): \(.text)"' trace/trace.trace
# Every response, with its status and whether its body contains X:
jq -r '.log.entries[] | "\(.startedDateTime)  \(.response.status) \(.request.method) \(.request.url)  \(.response.content.text // "" | contains("X"))"' <name>.har
```

## Seam 2: the domain core

`internal/domain/*_test.go`, once v2 has a domain core. Pure functions called directly, usually table-driven. No database, no clock: the time a rule needs is passed in.

Two Seam-2 tests read the schema instead: `internal/ingredients/refusals_test.go` and `internal/recipes/refusals_test.go` read `pg_constraint` in a migrated database (`apptest.Start`) and fail when a foreign key into `ingredient` or `recipe` that refuses a delete (`NO ACTION` or `RESTRICT`) has no refusal in its feature's `refusals`, the table from constraint name to what the User is told. A new table referring to an Ingredient or a Recipe names its foreign key in its migration and adds it there. One that sets null or cascades refuses nothing and needs none.

## Guardrails

Tests that check the source instead of behaviour. `internal/web`: colours are tokens, every class `app.css` styles is named by a template or Go code (Go code passes one on only through a parameter or variable named `class` or `cls`, the names the test reads; one whose name is built at runtime is listed in `classes_test.go` with the reason), no text is under the type floor or tracked outside the dateline, the wordmark and pixel titles, pages show only Messages, each with both translations, and use the glossary's words, top-level names and test names do too, and htmx markup uses htmx 4's names with a no-JS fallback on every htmx form. A store calls no service or `web_` function of its feature, and its exported functions, with the helpers they call, only read (`tiers_test.go`). Features keep ADR-0006's order, and shared machinery imports none but in `app` (`order_test.go`). Every table has one owning feature (`owners_test.go`): only its store names the table, but for `run`, which any feature reads, and no foreign key between two features' tables cascades on delete. Icons are 10×10 bitmaps of ink and paper, and the pixel art uses only the colours `app.css` fills from tokens. `internal/kitchen`: every Cause is told in both Languages. `internal/clock`: nothing else reads the machine's time. `internal/devmode`: `docs/agents/seed.md` is what the dev seed's states table generates (`mise run seed-doc`). `cmd/dandori`: the binary links no test harness, and mounts the dev routes only in dev mode, never in production or the demo. `scripts/wrap`: Go comments wrap, and `mise run wrap` rewraps those that don't; they write a parameter name that isn't a word as `name`. `mise run guardrails` runs them in seconds, without the database, and the pre-commit hook runs it; `mise run check` runs everything CI runs.
