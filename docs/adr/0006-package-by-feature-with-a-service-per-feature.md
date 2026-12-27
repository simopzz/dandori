# Package by feature, with a service per feature

One `app` package holding every feature's HTTP handlers, SQL and LLM prompts stopped being navigable as features grew, so code is grouped by feature (`internal/recipes`, `internal/planning`, …), each split into the same tiers: handlers (HTTP and form parsing) call a `Service` (use cases in domain types, validation, transaction boundaries), which calls unexported store functions (SQL taking a `db.Querier`, so a caller's transaction can span several stores). Every feature has a `Service`, even a thin one, so each feature looks the same; the feature also owns its templ views and its LLM jobs. Each file holds one tier, named by its prefix: `web_` (handlers, form parsing, templ views and their script, Messages), `service` (the `Service`, its use cases and LLM jobs) or `store` (SQL and other external stores), and `internal/web/tiers_test.go` checks it. Shared machinery sits beside the features and never imports them: `domain` (pure rules), `agent` (the LLM loop, and the models that answer it: Claude, the rule-based one and the tests'), `runs` (the Run engine, Traces and their pages), `db`, `httpx`, `web` (layout, shared components, assets), `clock`, `telemetry`, `auth` (sign-in and the `user` table), `htmlpage` (reading a served page as a browser does), `story` (weeks of made-up history, its cast and the fake Auth they sign in with), `devmode` (the dev server's clock switch, panel and routes, never deployed), `demo` (the public demo's Demo Kitchens, each played the story), `landing` (the page anyone without a session opens) and `apptest`. `runs` has a feature's three tiers, so its files keep to them too. `app` only wires these together and keeps the one route table, so every URL and its middleware is listed in one place.

The features stand in one order, each importing only those before it: `ledger`, `ingredients`, `recipes`, `profile`, `kitchen`, `planning`, `today`. A feature reaches one below it by Go import, and one above it only by URL, by the database's foreign keys, or, for the two reads nothing else can hold, by a function `app` wires in. Links that dodged an import cycle through `app` (functions, a view and a handler injected into a feature below) were hard to follow and grew with each feature, so they're kept to those two.

## Considered Options

- **Layered packages** (`postgres`, `http`, `jobs` across all features), as in hexagonal architecture: no import cycles possible, but every feature is spread over several packages that all grow with each feature.
- **Keep one `app` package**, split into files by concern: cheapest, but nothing enforces the boundaries.
- **Handlers calling stores directly**, no service: less code today, but transaction rules ended up in handlers, and planning will need use cases that span features.
- **An event bus or mediator** for the links up the order: a handler running in the publisher's transaction takes its own feature's lock after the publisher's, so lock order depends on who subscribed, and deadlocks.
- **A composition layer above the features** that assembles pages: `today` is already the top feature, so the layer would add a package and earn nothing more. Page owners rendering every view from data instead would duplicate the views Today, Kitchen and Plan share.
- **SQL views** for reads across features: they need `security_invoker = true` or they leak other Users' rows, their SQL reads the tables of the features above (several readers of one table, moved into SQL), and they can't hold domain logic. Kept in reserve for a read with no other way to work; none needs one.
- **Several owners per table**: an owner's schema change would break another reader silently, and the table's rules would split across writers.
- **Splitting `planning`** (Runs and the planner, Deviations, Deliveries and the Grocery List, bringing the kitchen up to now, the Plan grid): its parts share the timeline, the planning lock and `changeKitchen`, and react to each other (a Deviation ends planning; the Plan reads Deviations), so any split brings back a link up the order, or a "planning core" below the rest holding nearly all of it. An `internal/` sub-package for the planner would add interface and fix no dependency.

## Consequences

### Tables

- Every table has one owning feature, and the owner's code holds the table's rules. Ownership follows the rows' lifecycle, which feature creates and deletes them and in whose transaction, not the noun: a planner's Recipe Draft is made and dropped with its Plan Proposal, so `planning` owns `proposal_recipe_draft`, not `recipes`.
- A feature's SQL names only the tables it owns. It reads the rows of a feature below it through that owner's exported loaders, in its `store` file, taking a `db.Querier` so the caller's transaction spans them: `kitchen`, `recipes` and `planning` load Ingredients through `ingredients.LoadIngredients`, `planning` loads Portions through `ledger.LoadPortions`. A feature's SQL may read `runs`' `run` table in its joins (its run-linked tables, `cycle_run` and `recipe_draft`, key on it and filter on its status), but never locks or writes it. An exported store function is a read: neither its SQL nor that of an unexported function it calls says `INSERT`, `UPDATE`, `DELETE` or `FOR UPDATE`.
- A write down the order: a feature may export a write taking a `db.Querier` for the features above it, so their transaction spans it. It lives in a `service` file and holds every rule its owner enforces for that write, since the owner's `Service` doesn't run: `recipes` adds a Recipe's new Ingredients through `ingredients.AddIn`, and `planning` accepts its Recipe Drafts through `recipes.AcceptProposalRecipeDrafts`.
- A write up the order is never allowed. A feature that needs to write, in its own transaction, what a feature above it owns means the shared part moves into a package below both, as `ledger` did (ADR-0019).

### Foreign keys

- "Is it used?" before a delete is the database's job. A foreign key into another feature's table is deferred `NO ACTION`, never a cascade, and has an explicit name in its migration. The delete runs, and the 23503 at commit is turned into a refusal by its constraint name, in the **referenced** feature: deleting an Ingredient that a Movement, a Recipe or a Plan refers to is refused without a read of `ledger`, `recipes` or `planning`. A Seam-2 test reads `pg_constraint` and checks that every foreign key into a feature's tables has a refusal.
- A refusal names the kind of row, not the row: "Recipes list it", "a Plan uses it". Where a page lists those rows, the refusal links to it: "Recipes list it" opens the Library filtered to the Ingredient.
- Each row whose quantity is in an Ingredient's unit (`movement`, `recipe_ingredient`, `prep_session`, `freezer_split`, `grocery_line`) has a `unit` column, and its foreign key is `(user_id, ingredient_id, unit)` → `ingredient (user_id, id, unit)`. Changing the unit of an Ingredient something refers to is refused by the database too, so `ingredients` reads nothing above it and takes no other feature's lock to change a unit.

### Pages and routes

- The feature that owns what a view shows owns the view. A page shows a view of a feature below it by Go import, and reaches a feature above it only by URL: a link, a redirect or `HX-Location`. The Kitchen page's Discard is a link to the sheet `planning` serves; the Ingredients' new-Ingredient Count is an `HX-Location` to `kitchen`'s count sheet.
- A feature exports the views other pages show as whole sections, each taking that feature's read model, and the page arranges them; it doesn't assemble another feature's view from its parts. Today shows `planning`'s Today, Deviation and Not Prepared sections, which the Cycle and Kitchen pages also show. A fieldset exported with its parser is a section of a form: the Recipe form shows `ingredients`' new-Ingredient fields whole.
- A URL into a feature below is its owner's exported URL function or constant, so it stays typed; so is any other address into it, an htmx event its views reload on or the id of a sheet on its page: `planning` triggers `kitchen.MovementSaved` after a discard, and its discard form fills the sheet `kitchen.DiscardSheetID`. A URL into a feature above is a literal in an unexported constant whose comment names the feature that serves it, and a Seam-1 test follows it and checks the page it reaches answers.
- A route's path says where the User is; its handler belongs to the feature that owns the write, and may answer with views of features below it: `planning` serves the `/kitchen/portions/…` routes that end planning.
- A fragment loaded in place (`hx-get` with `hx-trigger="load"`) is for what a link or redirect can't do. No page needs one.

### What `app` wires

- Two reads run up the order, each a function type its consumer declares beside its constructor, with a comment naming the feature that provides it, and `app` wires them: whether planning has started (`profile` ← `planning`), and each Portion's next Slot from the Plans, for the Kitchen page and its Count (`kitchen` ← `planning`'s `NextSlotByPortionID`). Each is a read: a loader, or a service function made only of loaders. A third is a change to this ADR.
- `planning` is one feature. It shrinks through what it exports (sections in place of parts, refusals in place of "is it used?" reads), not by a split.

### `runs` and stores

- `runs` sits below the features, so its API sharing a transaction with the caller is a write down the order: `Engine.CancelIn` cancels a Run in it, `Engine.LockRunIfGoingIn` locks a going Run so a cancel lands before or after what the caller stores for it, `Engine.Start` runs the caller's link to the new Run in the transaction recording it, and `Engine.LeaveOnSuccess` stores what a Run leaves in the one recording its success.
- Stores are concrete and not behind interfaces; tests hit a real Postgres through `apptest`. Interfaces are kept for external, non-deterministic dependencies (`agent.LLM`, the Playwright MCP client).

### Enforcement

- A test in `internal/web` holds the order and fails when a feature imports one after it, or when a package under `internal` is neither shared machinery nor in the order: a new feature takes a place in it. It holds which feature owns each table, and fails when a migration creates a table it doesn't list or a feature's SQL reads or writes one it doesn't own. `tiers_test.go` follows an exported store function into the unexported functions it calls.
- Code review holds what a parser would check badly (`docs/agents/coding-standards.md`): sections rather than parts, the URL constants and their comments, the wired function types.
