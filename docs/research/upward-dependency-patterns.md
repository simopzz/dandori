# Patterns and Go features for upward dependencies

Research for #576, under the map #574 ("Untangle the feature packages' dependencies"). The question: which high-level patterns or Go features let a feature depend on one above it, with as little injection as possible, and with an interface that's easy to understand where injection stays. Each candidate is judged against this app's constraints: same-transaction writes through `db.Querier` (ADR-0006), the planning and kitchen locks (ADR-0019, ADR-0021), Seam-1 and Seam-2 tests on a real Postgres, and templ + htmx pages.

This is research, not a decision. The shortlist at the end is a recommendation for the grilling tickets to argue with.

## Where things stand (v2 at `98ab7d3`)

Feature order: `ledger` → `ingredients` → `recipes` → `profile` → `kitchen` → `planning` → `today`. `internal/app/app.go` wires seven upward links:

| Link | Kind | Consumer → provider | What it's for |
|---|---|---|---|
| `ingredients.RecipesUsing` ← `recipes.RecipesUsing` | read | ingredients → recipes | refuse deleting, or changing the unit of, an Ingredient a Recipe lists, naming the Recipe |
| `ingredients.CycleUses` ← `planning.CycleUses` | read | ingredients → planning | the same for Plan Proposals, freezer splits, Grocery Lines |
| `recipes.PlanProposalPrepares` ← `planning.PlanProposalPrepares` | read | recipes → planning | refuse deleting a Recipe a Prep Session keeps |
| `profile.HasCycle` ← `planning.HasCycle` | read | profile → planning | whether a Slot-times change waits for the next Cycle (`profile/service.go:67,82`) |
| `kitchen.NextSlotByPortionID` ← `planning.NextSlotByPortionID` | read (computed) | kitchen → planning | each Portion's next Slot, from the Plan's forecast |
| `kitchen.Handlers.DiscardLink` ← `planning.DiscardLink` | templ view | kitchen → planning | a link, in a Portion Lot's sheet, to a form planning serves |
| `ingredients.Handlers.CountNew` ← `kitchen.Handlers.CountAddedIngredient` | HTTP handler | ingredients → kitchen | after adding an Ingredient "to count", answer with kitchen's Count form |

Three facts from the code shape the options more than any pattern does:

1. **Every upward link is already a consumer-defined function type.** `ingredients.RecipesUsing` is declared in `ingredients/service.go:72`, `kitchen.DiscardLink` in `kitchen/web_handlers.go:47`, and so on. The consumer owns the contract and the provider doesn't know it exists. So "use consumer-defined interfaces" names what the code already does; the cost the map complains about lies elsewhere: these links are scattered across seven constructor arguments and struct fields, and readers have to go to `app.go` to find what fills them.
2. **The "is it used?" reads sit on top of foreign keys that already exist.** `recipe_ingredient`, `prep_session`, `freezer_split`, `grocery_line` and `movement` all reference `ingredient (user_id, id) DEFERRABLE INITIALLY DEFERRED` (migrations 00007, 00012, 00022, 00025, 00030), and `ingredients.Service.Delete` already retries once on SQLSTATE `23503` (`ingredients/service.go:216-222`). Integrity is the database's job already. The injected reads are there only so the refusal can say *which* Recipe uses the Ingredient (`InRecipeError{Recipe, Others}`).
3. **Several upward edges are page composition, not domain.** `DiscardLink` is a link to `/kitchen/portions/discard`, a URL under kitchen's path that planning's handlers serve (`app.go`). `today` imports 31 names from `planning`, mostly views, links and URLs. `planning` imports `kitchen.Handlers` and `kitchen.DiscardSheetID` (14 uses). A Go import is being used to share URLs, sheet ids and templ fragments.

The Go spec forbids import cycles outright ("It is illegal for a package to import itself, directly or indirectly", [Go spec, Import declarations](https://go.dev/ref/spec#Import_declarations)). So every option below falls into one of three groups:

- **inject at run time**: a func, an interface, an event registry or a mediator. These differ in how the injection reads, but all of them are injection;
- **move code**: down into a shared package (as ADR-0019 did with `ledger`), up into a composition layer, or together by merging packages;
- **go around Go**: the contract lives in the database (FKs, views) or in the URL (hypermedia), and no Go import is needed.

## The candidates

### 1. Consumer-defined interfaces

**What it solves here.** It keeps the consumer's contract in the consumer: a reader of `ingredients` sees the full list of what it needs from above without opening `app.go`. Grouping a feature's upward reads into one named interface (say `ingredients.Uses` with `RecipesUsing` and `CycleUses`) replaces N constructor parameters with one, and gives the group a name and a doc comment.

**What it costs.** The two methods of such a group come from two providers (`recipes` and `planning`), so a value that satisfies it has to be assembled somewhere: a small adapter struct in `app`, or a struct of funcs. A struct of funcs is what ADR-0019 retired for `ledger` ("a struct of three functions `app` wired in"), though that struct had a *write* in it, which was the real problem. An interface adds no safety over a func type, and with one method it adds only ceremony: a Go func type is already a one-method interface.

**Primary sources.**
- Go wiki, CodeReviewComments, *Interfaces*: "Go interfaces generally belong in the package that uses values of the interface type", "The implementing package should return concrete (usually pointer or struct) types", "Do not define interfaces before they are used" ([go.dev/wiki/CodeReviewComments#interfaces](https://go.dev/wiki/CodeReviewComments#interfaces)).
- Go Proverbs: "The bigger the interface, the weaker the abstraction" ([go-proverbs.github.io](https://go-proverbs.github.io/)).
- ADR-0006 already applies the second half: "Stores are concrete and not behind interfaces … Interfaces are kept for external, non-deterministic dependencies".

**Go example.** Three Dots Labs' [monolith-microservice-shop](https://github.com/ThreeDotsLabs/monolith-microservice-shop), described in [*Microservices or monolith, it's a detail*](https://threedots.tech/post/microservices-or-monolith-its-detail/): the Orders module declares the interfaces it needs from Shop, and an in-process adapter (`pkg/orders/infrastructure/shop/intraprocess.go`) implements them, using a transport type so that Orders never imports Shop's domain.

**Verdict for Dandori.** Keep the mechanism; tidy how it reads. One small named interface or func type per consumer, declared beside the constructor, with the provider named in its comment. That is already the house style, so the gain comes from removing links (below), not from changing their form.

### 2. A composition layer above the features, for pages built from several

**What it solves here.** It targets the widest edges. The page handlers and templ views that put several features on one screen (Today, the Kitchen page's Portion Lot sheet, the ingredient-add-then-count flow) move into a package or tier above every feature, which imports all of them downward. `DiscardLink` and `CountNew` stop being injected: the composing handler calls `kitchen` and `planning` directly. `today` is already close to this: its `Service` takes `profile`, `ledger`, `planning` and `kitchen`, and almost everything it imports from `planning` is views and links. The map lists "whether `today` stays a feature or becomes pure composition" as open.

**What it costs.**
- Features have to export the view pieces the composer assembles (`planning.FilledSlot`, `kitchen.StockItemSheets`, …). The edges don't disappear: they now point from the composer down, which is the direction ADR-0006 allows. The export surface stays as wide as it is.
- A second home for handlers: each route belongs either to a feature or to the composer, and ADR-0006's three tiers need a rule for the composer, which has no `store` and possibly no `Service`. `tiers_test.go` lists shared packages by name, so it needs a new entry.
- The transaction stays per use case. A composer that only reads is safe; a composer that writes across features must still go through one feature's `Service`, or it becomes the place where transaction and lock rules live, which ADR-0006 rejected for handlers ("transaction rules ended up in handlers").

**Primary sources.** No Go-official source names this pattern; it is ordinary package layering under the spec's ban on cycles. The Go modules layout guide recommends keeping server logic in `internal` and says nothing more about layering ([go.dev/doc/modules/layout](https://go.dev/doc/modules/layout)). In htmx terms the composer builds the page and each fragment keeps its own URL ([htmx, *Hypermedia as the Engine of Application State*](https://htmx.org/essays/hateoas/)).

**Go example.** No well-known Go modular monolith write-up names a UI composition layer. The closest is a BFF or "page" package in layered Go web apps, which is folklore, not a source.

**Verdict for Dandori.** A strong fit for `today` (make it the composition layer, or rename it as one) and for the few cross-feature sheets. Land it page by page: each page that moves takes its injected link with it.

### 3. A mediator, or synchronous in-process domain events in the transaction

**What it solves here.** A lower feature publishes "Ingredient about to be deleted" or "Portion Lot sheet rendering", and a higher one subscribes at start-up, so the lower feature names no upward function. One registry replaces N injected funcs.

**What it costs.**
- **It is still injection,** only hidden: the subscriptions are wired at start-up (in `app`, or by `init` plus blank imports), and the reader of `ingredients.Delete` can no longer see which features can veto it. That is the opposite of "an interface that's easy to understand".
- **Lock order.** ADR-0021 fixes the order as the planning lock, then the kitchen lock. Ingredient writes that touch the Ledger take the kitchen lock (ADR-0019). A synchronous handler in `planning`, run inside the Ingredients' transaction, that takes the planning lock would take it *after* the kitchen lock: an inversion, and a deadlock under concurrency. Every event handler inherits the publisher's locks, and nothing in the type system says which.
- **Return values.** Every current upward read returns something the caller uses (a Recipe's name, a map of Slots). Events fit fire-and-forget notifications; for queries they turn into a mediator that returns results, which is a func registry with stringly or generic keys.
- **Tests.** Seam-2 tests of a lower feature would need the subscribers registered to see the vetoes. Today they get them through `apptest`, which wires `app`, so nothing is gained.

**Primary sources.** No Go-official guidance. Go's stance on implicit coupling is CodeReviewComments' advice against defining interfaces "before they are used" and the general preference for explicit dependencies. Postgres runs a transaction's statements on one connection, and pgx's `Conn` "is not safe for concurrent usage" ([pkg.go.dev/github.com/jackc/pgx/v5](https://pkg.go.dev/github.com/jackc/pgx/v5)), so synchronous handlers must run in sequence on the caller's `db.Querier`.

**Go example.** [`mikestefanello/hooks`](https://github.com/mikestefanello/hooks), a "simple, type-safe hook system to enable easier modularization of your Go code" (generic `hooks.NewHook[T]`, synchronous `Dispatch`, listeners registered through `init` and blank imports), and its modular-monolith demo [`hooks-example`](https://github.com/mikestefanello/hooks-example).

**Verdict for Dandori.** Poor fit. Seven links don't justify a registry, and the lock-order hazard is real.

### 4. Channels

**What it solves here.** Nothing that this app needs. Channels decouple goroutines in time. Every upward link here is a synchronous read inside one request and usually one transaction.

**What it costs.** A transaction is bound to one connection, and pgx's `Conn` "is not safe for concurrent usage" (pgx docs, above), so a receiver on another goroutine can't safely use the caller's `db.Querier`. A reply channel only adds a goroutine to what a function call already does. Three Dots Labs use a channel only for an asynchronous payment hand-off (article above), which has no counterpart here. The `runs` engine is the one place this app crosses goroutines, and it sits below the features already.

**Primary sources.** [Effective Go, *Concurrency*](https://go.dev/doc/effective_go#concurrency) ("Do not communicate by sharing memory; instead, share memory by communicating") is advice for concurrent code. [Go wiki, *MutexOrChannel*](https://go.dev/wiki/MutexOrChannel): "Use whichever is most expressive and/or most simple."

**Verdict for Dandori.** Rule out.

### 5. Shared read models or SQL views

**What it solves here.** A lower feature reads a projection that the schema owns instead of calling up. An `ingredient_use` view could union the rows that refer to an Ingredient (`recipe_ingredient` joined to `recipe`, `prep_session`, `freezer_split`, `grocery_line`), so `ingredients` alone answers "who uses it, and what is the first Recipe's name". That would remove `RecipesUsing` and `CycleUses` with no Go injection. A `cycle_exists` view could do the same for `HasCycle`.

**What it costs.**
- **RLS.** The tables use row-level security (`ALTER TABLE … ENABLE ROW LEVEL SECURITY` in migrations 00004, 00006, 00011, …), and `db.AsUser` relies on it to scope "the signed-in User's" rows. A plain view checks its base tables with the **view owner's** privileges and RLS policies: "by default, the row-level security policies of the view owner are applied … However, if the view has `security_invoker` set to `true`, then the policies and permissions of the invoking user are used instead" ([Postgres, CREATE VIEW](https://www.postgresql.org/docs/current/sql-createview.html)). So every such view must be `WITH (security_invoker = true)` (Postgres 15+). Forgetting it leaks other Users' rows. A test would have to check for it, much as `tiers_test.go` checks SQL.
- **Ownership.** The view's SQL reads tables of `recipes` and `planning`. Someone owns its definition, and a migration that changes `prep_session` must keep the view working. ADR-0006's "the owner's code holds the table's rules" turns into "the owner's tables are also read by a view in another feature". This is the multi-reader problem the map asks to be named: a schema change by the owner silently breaks a reader. The view itself makes the dependency explicit in the schema (Postgres refuses to drop a column a view uses), which is a partial mitigation.
- **Read-only.** Views with joins or unions are not automatically updatable (same page). That suits this case, since ADR-0006 keeps upward links reads only.
- **Computed reads don't fit.** `NextSlotByPortionID` comes from `domain.Plan.NextSlotByPortionID` over the planner's forecast (`planning/service_plan.go:79`), which is Go logic, not SQL. A view can't replace it without moving domain logic into SQL.

**Primary sources.** Postgres [CREATE VIEW](https://www.postgresql.org/docs/current/sql-createview.html) (security_invoker, RLS, updatability), [Row Security Policies](https://www.postgresql.org/docs/current/ddl-rowsecurity.html).

**Go example.** None specific to Go: a view is ordinary SQL read through pgx.

**Verdict for Dandori.** A real option for the existence and "who uses it" reads, if `security_invoker` is enforced by a test. Not for `NextSlotByPortionID`.

### 6. Foreign keys with ON DELETE RESTRICT in place of "is it used?" checks

**What it solves here.** The FKs already exist (fact 2 above), as `NO ACTION DEFERRABLE INITIALLY DEFERRED`. Relying on them alone would remove `RecipesUsing`, `CycleUses` and `PlanProposalPrepares` from the delete paths: try the delete, and map SQLSTATE `23503` to a refusal by the violated constraint's name. pgx exposes that name as `pgconn.PgError.ConstraintName`, from Postgres's error field "Constraint name" ([Postgres, Error and Notice Message Fields](https://www.postgresql.org/docs/current/protocol-error-fields.html)). The refusal names *what kind* of thing uses it ("a Recipe", "a Plan") from a fixed constraint → message table in `ingredients`.

**What it costs.**
- **The message gets poorer.** The FK error doesn't say *which* Recipe, so `InRecipeError{Recipe: "Risotto", Others: 2}` would become "a Recipe uses it". Whether that's acceptable is a product call for the grilling ticket. A hybrid keeps the name: refuse on the FK, then render the name through a composition-layer handler (candidate 2) that may import `recipes`.
- **RESTRICT vs NO ACTION.** "`RESTRICT` does not allow the check to be deferred until later in the transaction", while deferred `NO ACTION` lets "other commands 'fix' the situation before the constraint is checked" ([Postgres, Constraints, Foreign Keys](https://www.postgresql.org/docs/current/ddl-constraints.html#DDL-CONSTRAINTS-FK)). The current FKs are deferred on purpose: "so deleting a User, which cascades in no set order, can finish" (migrations 00007, 00012, 00025), and so approving a Plan Proposal can delete Recipe Drafts before re-pointing their Prep Sessions (00026, `planning/service_decide.go:59`). `RESTRICT` would break the first, so it is the wrong tool here. Keeping deferred `NO ACTION` makes the violation surface at **commit**, not at the `DELETE`, which is fine for a delete-then-commit use case and is what `Delete` already handles.
- **Not every check guards a delete.** The unit-change check (`ingredients/service.go:192-197`) refuses an *update* while the Ingredient is used. An FK doesn't fire on an update of a non-key column, so that check still needs a read (or a view, candidate 5).
- **Mapping by constraint name couples to migration names.** Constraints need stable explicit names, and a test should check that each FK into `ingredient` has a message.

**Primary sources.** Postgres docs, linked above.

**Verdict for Dandori.** Cheap and strong for the delete refusals, which are three of the five reads. The open product question is whether losing the Recipe's name is acceptable. The unit-change check keeps a read.

### 7. Splitting packages with Go's `internal/`

**What it solves here.** It makes no upward edge possible. `internal/` restricts *who may import* a package: "a package `.../a/b/c/internal/d/e/f` can be imported only by code in the directory tree rooted at `.../a/b/c`" ([Go 1.4 release notes](https://go.dev/doc/go1.4#internalpackages); [cmd/go, Internal Directories](https://pkg.go.dev/cmd/go#hdr-Internal_Directories)). It can't let a lower package import a higher one. What it does give is a way to **split `planning`** (about 21.7k lines across 31 files, against 6.8k for `kitchen`, the next biggest) into sub-packages such as `planning/internal/discard` or `planning/internal/deviations`, which only `planning` may import. The big feature gets internal boundaries without widening anyone's public API, and the compiler enforces them, where today only file prefixes and `tiers_test.go` do.

**What it costs.** Every sub-package needs its own non-cyclic order inside `planning`, so the same upward-dependency problem recurs one level down. Sub-packages also lose access to `planning`'s unexported helpers, so splitting forces deciding which helpers are shared and moving them down. `tiers_test.go` and `docs/agents/testing.md` would need to know about nested feature packages.

**Primary sources.** As linked, plus the modules layout guide: "It's recommended to keep packages in `internal` as much as possible" ([go.dev/doc/modules/layout](https://go.dev/doc/modules/layout)).

**Go example.** The Go toolchain itself (`cmd/go/internal/...`) is the canonical large user.

**Verdict for Dandori.** Orthogonal to injection, but the right tool when `planning` is split. It enforces the result; it doesn't remove a link.

### 8. Merging features that are too entangled

**What it solves here.** An edge inside one package needs no injection. The candidate pair is `kitchen` and `planning`: `planning` imports 20 names from `kitchen` including `kitchen.Handlers`; `planning` serves routes under `/kitchen/portions/*` and `/kitchen/discards/*`; and two of the seven upward links (`NextSlotByPortionID`, `DiscardLink`) run kitchen → planning.

**What it costs.** `planning` is already about three times the size of the next feature, so merging `kitchen` (6.8k lines) in would make it about 28.5k lines and move the other way from the map's "splitting `planning`" target. Ownership shifts too: ADR-0006 assigns tables by rows' lifecycle, so the merged feature owns both sets, which is honest if the lifecycles really are one. The opposite move fits the evidence better: carve the *Portion* side (discards, Portion counts and moves, the next Slot) out of `planning` into a feature that sits above both, or into the composition layer, depending on whether it writes.

**Primary sources.** None Go-specific. ADR-0006's own rule applies: "if two features need each other, the shared part moves into `domain` or a new package", and ADR-0019 is the precedent (the Ledger moved below both).

**Verdict for Dandori.** Treat it as a last resort and run the "move the shared part" test first. ADR-0019's move worked once, and a similar move above both may fit the Portion screens.

### Not on the list: the URL as the interface (hypermedia)

htmx pages can link and load fragments by URL, so a page from one feature can embed or link to another feature's UI with no Go import at all: `<a href="/kitchen/portions/discard?…">`, or `hx-get` plus `hx-trigger="load"` for a fragment loaded in place ([htmx, *Lazy Loading*](https://htmx.org/examples/lazy-load/); [htmx, *HATEOAS*](https://htmx.org/essays/hateoas/)).

**What it solves here.** `DiscardLink` is a templ component only so that `kitchen` doesn't hard-code `/kitchen/portions/discard` and the sheet's accessible label. If `kitchen` renders the link itself, with `web.SideSheetLink(DiscardSheetID, …)` and the URL as a constant, the injection is gone and the contract is the route, which `app.go` already lists in its one route table. `CountNew` can likewise become a redirect, or an `HX-Location`/`HX-Retarget` to `/kitchen/count/sheet?ingredient=…`, which kitchen serves already (`kitchen/web_handlers.go:470-485` does exactly that for full-page requests).

**What it costs.** A URL is an untyped contract: renaming a route doesn't fail the build. Seam-1 tests catch a broken link only if a test follows it. A lazy-loaded fragment costs one more request per fragment. The rule "a feature may link to any route in the route table" should be written down, or it will look like a layering leak.

**Verdict for Dandori.** The cheapest fix for the view and handler links, and it fits ADR-0002 (templ + htmx) and ADR-0009 (boosted pages with fragments).

## Recommendation, not a decision: a shortlist for this codebase

Ranked by how many of the seven links each removes, per unit of cost and risk:

1. **The URL as the interface for UI links** (hypermedia). Removes `DiscardLink` and `CountNew`, the two links the map finds hardest to read, at the cost of untyped URLs covered by Seam-1 tests. Small, local PRs.
2. **Let the existing foreign keys refuse deletes.** Removes `RecipesUsing` and `PlanProposalPrepares` from delete paths, and `CycleUses` too, *if* the product accepts "a Recipe uses it" without the name. Keep a read for the unit-change check. Decide in grilling whether the name matters. If it does, pair this with (3).
3. **A composition layer, starting from `today`.** Removes the widest import edges' reason to exist (views and links shared upward), gives cross-feature pages one home, and is where a named refusal can be rendered after an FK refusal. Needs a tier rule and an entry in `tiers_test.go`.
4. **Consumer-defined func types or interfaces for what remains.** Expect `NextSlotByPortionID`, possibly `HasCycle`, and the unit-change read. Keep the current form: one named type per need, declared by the consumer, its provider named in the comment. Don't fold them into a registry.
5. **`internal/` sub-packages when `planning` is split**, to enforce the split with the compiler. Consider SQL views (with `security_invoker = true`, enforced by a test) only if a read can't be removed any other way.

Not recommended: a mediator or event bus (hidden injection, and it can invert the ADR-0021 lock order), channels (no asynchrony to model, and a transaction can't cross goroutines), and merging `kitchen` into `planning` (it grows the one package the map wants smaller; prefer carving the Portion screens out).

If all of 1–3 land, the remaining injection is about two or three func types, each a read with its provider named. That matches the map's "minimal, not zero" target.
