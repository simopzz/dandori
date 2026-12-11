# Every cross-feature link, and why it exists

Research for #575 (map: #574). Snapshot of `origin/v2` at `bebd4c6` (2026-12-11).

Feature order (ADR-0006, ADR-0019, ADR-0021): `ledger` → `ingredients` → `recipes` → `profile` → `kitchen` → `planning` → `today`. "With" means the importer sits above the package it names, which `go list` allows. "Against" means a feature reaches one above it, which it can only do through `app`.

## How this was gathered

- Imports: `go list -f '{{.ImportPath}}: {{.Imports}}' ./internal/...`. The graph is acyclic and matches the order:
  `ingredients`→`ledger`; `recipes`→`ingredients`; `profile`→`ledger, ingredients, recipes`; `kitchen`→`ledger, ingredients`; `planning`→`ledger, ingredients, recipes, profile, kitchen`; `today`→`ledger, ingredients, profile, kitchen, planning`.
- Names: `grep -ohP '(?<![.\w])<pkg>\.[A-Z]\w*'` over each package's non-test `.go` and `.templ` files (generated `_templ.go` excluded), plus the methods called on another feature's `*Service` held in a field (`s.profile.Targets`, …).
- The lookbehind matters. A plain `<pkg>\.[A-Z]` grep also counts fields of local variables named after a package (`t.kitchen.Times`, `kitchen.PreparedBy` on a `domain.KitchenLedger` param, `pr.profile.Language`). That inflates planning→kitchen from 11 to 20 names and today→planning from 29 to 31, the figures #574's notes quote.
- Wiring: `internal/app/app.go` lines 93–100 (`New`) and 141–149 (`Handler`), plus the route table.
- Origins: `git log --reverse -S'<pkg>.<Name>' -- internal/<importer>`, then `gh pr view` / `gh issue view` for the reason. Where the first hit is a rename PR (#441, #447, #450, #453, #456, #457, #463), the link is older and the table says so.

## Counts

| Kind | Links | Against the order |
|---|---|---|
| 1. Injected through `app` | 7 | 7 |
| 2. Handler-to-handler, and routes served by another feature | 4 (+8 routes) | 0 |
| 3. Writes down the graph (take a `db.Querier`, or run inside the caller's transaction) | 13 | 0 |
| 4. Exported loaders (store reads taking a `db.Querier`) | 24 | 0 |
| 5. Service-to-service calls (each opens its own transaction) | 15 | 0 |
| 6. Exported views: templ components, view text, URLs, sheet ids, events | 38 | 0 |
| 7. Shared types and constants | 22 (+ each `Service` type) | 0 |
| 8. Pure functions and schemas | 3 | 0 |
| 9. Form and message pieces with no feature data | 20 | 0 |

The number of distinct exported names each feature uses from another:

| Edge | Names | Mostly |
|---|---|---|
| today → planning | 29 (+2 methods) | views (15), types and constants (12) |
| kitchen → ingredients | 15 (+1 method) | sheet and views (7), form/message pieces (5) |
| recipes → ingredients | 12 (+1 method) | form pieces (7) |
| planning → kitchen | 11 (+4 methods/handlers) | write step (4), handler, views |
| today → kitchen | 9 (+1 method) | views (7) |
| planning → recipes | 9 | Recipe Draft rules and types |
| planning → ledger | 8 | writes and loaders |
| planning → ingredients | 7 (+1 method) | form/message pieces |
| planning → profile | 6 (+4 methods) | Meal Out form, loaders |
| kitchen → ledger | 6 | writes and loaders |
| profile → ingredients | 5 | nutrition form pieces, one count |
| ingredients → ledger, profile → recipes, today → ledger | 3 each | |
| profile → ledger, today → ingredients, today → profile | 1 each (+ methods) | |

## Flags

**Exist only to dodge an import cycle (all 7 against the order):** `profile.HasCycle`, `ingredients.RecipesUsing`, `ingredients.CycleUses`, `recipes.PlanProposalPrepares`, `kitchen.NextSlotByPortionID`, `kitchen.Handlers.DiscardLink`, `ingredients.Handlers.CountNew`. ADR-0019 already removed one bigger dodge: before #178, `ingredients` took a struct of three `kitchen` functions (`HasMovements`, `CountToNothing`, `WithMovements`), one of which wrote Movements and took the lock.

**Exist only so one page can show another feature's view:**
- Against the order: `kitchen.Handlers.DiscardLink` (the Portion Lot sheet shows `planning`'s discard link) and `ingredients.Handlers.CountNew` (the Ingredients add answers with `kitchen`'s Count form). Both are also cycle dodges.
- With the order: `today` showing `planning`'s Deviation, Not Prepared and change-awaiting views (15 names), `today` showing `kitchen`'s Stock Item actions, Movement links and last beat (7 names), `kitchen` showing the Ingredients sheet (5 names), `planning` showing `kitchen.CheckList` and `recipes.ProposalRecipeDraftDetails`, `planning`'s Run page showing `recipes.RecipeToolLines`, and `planning.Handlers.KitchenPages` answering `planning`'s POSTs with `kitchen`'s views.

**Not feature links at all (kind 9):** 20 names are nutrition-form helpers, unit and location labels, and hints that carry no feature data. They sit in `ingredients` (and one in `profile`, the Meal Out form) only because `ingredients` had them first; `recipes`, `profile`, `kitchen` and `planning` import `ingredients` partly or wholly for them. `profile`'s only reason to import `ingredients`, besides one count, is the nutrition form.

**Locks crossing a link:**
- `planning`'s `changeKitchen` (#572) takes the planning lock, then the kitchen lock (`ledger.Hold`), and runs `kitchen.CountPortions`/`kitchen.MovePortions` as steps inside `ledger.Write`: a write in `kitchen`'s rules under two locks it doesn't own.
- `planning.Handlers.UpToNow`, which `app` wraps around every signed-in page (`ingredients`, `recipes`, `profile`, `kitchen` included), takes both locks before any page's handler runs (ADR-0021).
- `ledger.HasMovements` is an exported store loader that takes the kitchen lock (`SELECT 1 FROM kitchen FOR UPDATE`, in the unexported `lock`). ADR-0006 says exported store functions never say `FOR UPDATE`. `tiers_test.go` misses it because the SQL is in a helper.
- No injected read takes the planning lock. `HasCycle`, `CycleUses`, `PlanProposalPrepares` and `NextSlotByPortionID` read `planning`'s tables inside the caller's transaction, unlocked against a concurrent planning write. #353 accepted this for Counts ("a Plan approved at the very moment of a Count may be seen in part"). Ingredient and Recipe deletes are also backed by foreign keys (#291).

**Transactions that don't cross:** `today.Service` composes Today from 7 calls into `planning`, `kitchen`, `profile` and `ledger` services, each in its own transaction. Only the assumed-Movements block (`ledger.LoadAssumedMovements`, `planning.LoadDeviations`, `ingredients.LoadIngredients`, `ledger.LoadPortions`) shares one. `planning` reads `profile.Service.Profile`/`Language`/`PlanningBrief` before opening its own transaction, and so before the planning lock (e.g. `Approve`, `start`, `PlanningOf`).

---

## 1. Injected through `app` (against the order)

All of them are cycle dodges. The five reads take the caller's `db.Querier`, so they run in the caller's transaction. They take no lock.

| Link | Kind | Used for | Introduced | Reason given |
|---|---|---|---|---|
| `profile.New(…, planning.HasCycle)` | injected read (`planning/store.go`) | `SlotTimesChangeWaits`/`SetSlotTimes`: new times apply tomorrow once the User has a Cycle | #359 (#357) | "A change to the times of day takes effect from the next day once the User has a Cycle." Wired because `planning` depends on `profile`. |
| `ingredients.New(…, recipes.RecipesUsing, …)` | injected read (`recipes/store.go`) | deleting an Ingredient a Recipe lists → `*InRecipeError` | #192 (#182) | ADR-0006: "a feature that only needs to read what a feature depending on it owns takes a function for it". |
| `ingredients.New(…, planning.CycleUses)` | injected read (`planning/store.go`) | deleting an Ingredient a Plan, Plan Proposal or fixed Grocery List uses → `ErrInPlan` | #291 (#286), as `planning.UsesIngredient`; renamed in #441 | "Every foreign key to `ingredient` … now has its check". |
| `recipes.New(…, planning.PlanProposalPrepares)` | injected read (`planning/store.go`) | deleting a Recipe any Plan Proposal prepares → `ErrInPlan` | #288 (#256), as `planning.Prepares`; renamed in #441 | "# a wired read". Drafts make Prep Sessions reference Recipes. |
| `kitchen.New(…, planning.NextSlotByPortionID)` | injected read (`planning/service_plan.go`, a service function made only of store reads) | the next Slot each Portion Lot shows on the Kitchen page | #353 (#343), as `planning.PortionSlots`, for Count order; kind added in #493; since #572 only for display | #353 amended ADR-0006 to allow a wired service function "made only of store reads". #565 planned to drop it, but #572 kept it for the Kitchen page's display. |
| `kitchen.Handlers{DiscardLink: planning.DiscardLink}` | injected **templ component** | the Portion Lot's Movements sheet shows "Discard" beside Count and move | #527 (#487) | #487: "The Kitchen page opens `planning`'s discard sheet through a component `app` wires (`planning` imports `kitchen`)." **View-sharing.** |
| `ingredients.Handlers{CountNew: kit.CountAddedIngredient}` | injected **handler** | adding an Ingredient while counting answers with `kitchen`'s Count form | #158 (#150) | Kept by #178/ADR-0019: "an edge between handlers, with no transaction or lock in it". **View-sharing.** |

## 2. Handler-to-handler, and routes served by another feature (with the order)

| Link | What | Introduced | Reason | Tx/lock |
|---|---|---|---|---|
| `planning.Handlers.KitchenPages kitchen.Handlers` → `AnswerPortionCount`, `AnswerPortionMove` | `planning` saves a Count or move of Portions and answers with `kitchen`'s sheet or page | #572 (#565) | #565: "`planning` serves their POSTs and calls `kitchen`'s write step; `kitchen` keeps the Count and move rules … and their forms (GET)". **View-sharing.** | none in the answer |
| `planning.Handlers.Kitchen *kitchen.Service` → `PortionLot`, `Searched` | the discard form reads the Lot; the Kitchen Check reads the Contents | #264 (#252); `PortionLot` in #527 | the Kitchen Check is "what the kitchen holds today, as the Kitchen page lists it" | `kitchen`'s own transaction |
| `app`: `plan.UpToNow` wraps every signed-in route | composition in `app`, not an import: every feature's page runs `planning`'s step first | #349 (#339) | ADR-0021: one middleware in place of `kitchen.UpToNow` + `planning.Arrived` | own transaction, planning lock, then kitchen lock |
| `app`: `runs.Handlers{Kinds: recs.RunPage(), plan.RunPage()}` | `runs` (below the features) shows each feature's Run page | #264 | ADR-0006: `runs` never imports the features | none |

Routes: 8 `/kitchen/…` routes are served by `planning.Handlers`: `POST /kitchen/portions/count`, `POST /kitchen/portions/move` (#572), and `GET/POST /kitchen/portions/discard…`, `/kitchen/discards/{id}…` (#527). The URL names the page, and the handler is the feature that owns the write.

## 3. Writes down the graph

| Caller → callee | Name | Introduced | Tx/lock |
|---|---|---|---|
| ingredients → ledger | `CountToNothing` (Staple) | #178 (#173), ADR-0019 | ingredients' tx; takes the kitchen lock |
| ingredients → ledger | `HasMovements` (a store "read" that locks, see Flags) | #178 | ingredients' tx; takes the kitchen lock |
| recipes → ingredients | `AddIn` | #192 (#182) | recipes' tx (ADR-0006's own example) |
| kitchen → ledger | `Write`, `WriteIngredient`, `SavePortions` | #178; `WriteIngredient` #351; `SavePortions` #190 (#180) | kitchen's tx; kitchen lock |
| planning → ledger | `Write` | #317 (#312), the Delivery's Movements | planning's tx; planning lock, then kitchen lock |
| planning → ledger | `Hold` | #572 (#565) | the kitchen lock taken second in `changeKitchen` |
| planning → ledger | `SaveBroughtUpTo`, `SavePreparedPortions` | #349 (#339); renamed in #463 | `BringUpToNow`: planning lock, then kitchen lock |
| planning → recipes | `AcceptProposalRecipeDrafts` (chains to `ingredients.AddIn` via `recipes.addIn`) | #288 (#256) as `AcceptDrafted`; renamed in #407 | planning's tx under the planning lock (`Approve`): one transaction across three features |
| planning → kitchen | `CountPortions`, `MovePortions` (write steps on a `kitchen.LedgerWrite`) | #572 (#565) | run inside `ledger.Write` in `changeKitchen`, under both locks |

## 4. Exported loaders (with the order, in the caller's transaction, no lock)

| Caller → callee | Names | Introduced / reason |
|---|---|---|
| ingredients → ledger | `ReadHasMovements` | #494: the Ingredient sheet links to its Movements without holding the kitchen |
| recipes → ingredients | `LoadIngredients` | #192 |
| profile → ingredients, ledger, recipes | `CountIngredients`, `CountPortions`, `CountRecipes`, `CountPastedRecipeDrafts`, `CountParseRunsGoing` | #156, #190, #192, #407, #450: `loadFoodTerms`, so a Language with Food Terms written in it stays (`ErrLanguageStays`, `ErrParseRunGoing`) |
| kitchen → ingredients | `LoadIngredient`, `LoadIngredients` | #158 (#150) |
| kitchen → ledger | `LoadMovements`, `LoadPortions`, `LoadIngredientLedger` | #178, #190, #351 |
| planning → ledger | `LoadMovements`, `LoadPortions`, `LoadBroughtUpTo`, `LoadPortionIDByPlannedID` | #264, #358, #349/#463 |
| planning → ingredients | `LoadIngredients` | #288 |
| planning → recipes | `LoadLibrary` | #378 (#375), one resolver for Plans |
| planning → profile | `LoadSlotTimesChange`, `LoadTargets` | #263 (#251), #359/#456 |
| today → ledger, ingredients, planning | `LoadAssumedMovements`, `LoadPortions`, `LoadIngredients`, `LoadDeviations` | #363 (#346), #523 (#484): what Dandori assumed since the last visit, in one transaction |

## 5. Service-to-service calls (with the order, each in its own transaction)

| Caller → callee | Methods | Introduced |
|---|---|---|
| recipes → ingredients | `List` | #192 |
| kitchen → ingredients | `Search` | #158 |
| planning → profile | `Profile`, `Language`, `PlanningBrief`, `Targets` (the last via the planner's loaded profile) | #264, read before planning's own transaction |
| planning → ingredients | `List` | #264 |
| planning (handlers) → kitchen | `PortionLot`, `Searched` | #264, #527 (see kind 2) |
| today → profile | `SlotTimesChange`, `Targets` | #133 (#114) |
| today → ledger | `LastBeat` | #178 |
| today → kitchen | `Contents` | #318 (#313) |
| today → planning | `TodayAt`, `DeliveryPutAwayAt` | #304 (#261), #318; #573 made each read one planning snapshot at now |

## 6. Exported views (with the order)

| Caller → callee | Names | Introduced / reason | View-sharing |
|---|---|---|---|
| today → planning | `DeviationLink`, `DeviationRowLink`, `DeviationSheet`, `DeviationText`, `DeviationSaved`, `NotPreparedLink`, `NotPreparedSheet`, `NotPreparedText`, `ChangesAwaitText`, `ChangesURL`, `PlanAroundItText`, `ProposalSectionID`, `TodayURL`, `FromToday`, `AssumedSinceOf` | #519, #520, #518 (#480), #523 (#484), #528 (#488), #304: Deviations open "from its row on Today, in what Dandori assumed, or on the Cycle's Plan page"; Today's next-Cycle reminders | yes |
| today → kitchen | `StockItemActions`, `StockItemSheets`, `MovementsLink`, `LastBeat`, `MovementSaved`, `CauseName`, `BackToToday` | #318 (#313): "The Kitchen page's Stock Item actions are now one component, `kitchen.StockItemActions`, which Today reuses"; #363: "`kitchen.MovementsLink` opens a Movement's Stock Item or Portion Lot sheet"; #133 | yes |
| kitchen → ingredients | `Sheet`, `SheetLink`, `SheetID`, `AddLink`, `IngredientSaved` | #156 (#149): "a **side sheet**: a new shared component any page can include"; #158 | yes |
| kitchen → ingredients | `NutritionFacts`, `NutritionFields` | #190 (#180): a Portion's nutrition | partly (form) |
| recipes → ingredients | `NewIngredientFields`, `IngredientNutritionFacts` | #192, #453 | partly (form) |
| planning → kitchen | `CheckList`, `DiscardSheetID`, `MovementSaved`, `ToLocations` | #447/#264 (the Kitchen Check lists the kitchen), #527, #572 | yes |
| planning → recipes | `ProposalRecipeDraftDetails`, `RecipeToolLines` | #450, #492 (Runs as a conversation) | yes |
| planning → profile | `MealOutFields` | #518 (#480): a Meal Out Deviation reuses the Profile's estimate form | yes (form) |

## 7. Shared types and constants (with the order)

| Caller → callee | Names | Introduced |
|---|---|---|
| today → planning | `Today`, `FilledSlot`, `TodayPrepSession`, `Reminder`, `DeliveryPutAway`, `DeviationOrigin`, `PlanningStatus`, `Unplanned`, `BeingPlanned`, `ProposalWaiting`, `PlanningFailed`, `PlanNeedsProposal` | #304, #441 (renames), #519, #523, #573. The types are `planning`'s read model of Today: `planning.Service.TodayAt` builds Today's content and `today` renders it. |
| today → kitchen | `Contents` | #318 |
| planning → kitchen | `Contents`, `LedgerWrite`, `PortionLotWrite`, `Handlers` | #264, #572 |
| planning → recipes | `ProposalRecipeDraft`, `UnfitRecipeDraftError` | #288/#407, #450 |
| planning → profile | `MealOutForm` | #518 |
| recipes → ingredients | `NameTakenError`, `TypedIngredient` | #192 |
| every importer | `<pkg>.Service` (to hold the injected service) | as in kind 5 |

## 8. Pure functions and schemas (with the order)

`planning` → `recipes`: `ReadProposalRecipeDraft`, `ReadStoredProposalRecipeDraft`, `ProposalRecipeDraftSchema` (#288, renamed in #407). The planner's Recipe Drafts are checked by `recipes`' rules. `planning` owns the `proposal_recipe_draft` table (ADR-0006's own example), and `recipes` owns what a valid Recipe is.

## 9. Form and message pieces with no feature data (with the order)

| Caller → callee | Names | Introduced |
|---|---|---|
| recipes → ingredients | `NutritionFormValues`, `NutritionErrs`, `ProblemMessage`, `RefusedFields`, `QuantityUnitNames` | #192, #453, #457 |
| profile → ingredients | `NutritionFormValues`, `PostedNutrition`, `SugarHint`, `FibreHint` | #232 (#219): "the form reuses the Ingredient's `ValuesOf` and `PostedNutrition`"; #248 |
| kitchen → ingredients | `PostedNutrition`, `NutritionErrs`, `RefusedFields`, `QuantityUnitNames`, `StorageLocationNames` | #158, #190, #457, #493 |
| planning → ingredients | `NutritionFormValues`, `PostedNutrition`, `PostedNutritionWithPrefix`, `QuantityUnitNames`, `StorageLocationNames` | #518, #528, #524, #497 |
| planning → profile | `MealOutErrs` | #518 |

These follow the shared `web`/`domain` vocabulary (Units, Storage Locations, Nutrition), and the importer needs none of the owning feature's rows. `StorageLocationNames` alone is 12 of the 30 references from `kitchen` to `ingredients`.

## Open questions this leaves for the map

- Should kind 9 move to `web` (or a `web/nutrition` piece)? That would leave `profile` importing `ingredients` only for one count, and `recipes`/`planning`/`kitchen` importing it for data alone.
- `today` → `planning` is mostly `planning` rendering pieces of Today (kinds 6 and 7). Whether `planning` owns those views, or `today` becomes pure composition, is #574's open "page-composition" question.
- `ledger.HasMovements` breaks ADR-0006's "an exported store function is a read" in spirit. A ticket could move it to `ledger`'s `service` file or rename it.
- The five injected reads are all "is X used by something above me" checks for deletes, plus one display read. A single pattern (e.g. a "referrers" registry `app` fills) would cover the first four.
