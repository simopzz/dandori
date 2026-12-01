# Names inventory

The resolution of [Inventory of the names that fail the rule](https://github.com/simopzz/dandori/issues/399), on the map [Wayfinder: Go names that say what they are](https://github.com/simopzz/dandori/issues/398). Swept at `v2` 31f1ca9 against the rule's first version (the map's Notes). Nothing here is decided: the per-package tickets decide. `?` marks a borderline call. Cases: (a) a word the glossary doesn't use, (b) hides what it is, (c) says something false, (d) no glossary term.

No open follow-up of [Wayfinder: simplify the domain, service and store models](https://github.com/simopzz/dandori/issues/382) is touched: all of them (#389–#396) have landed.

## Counts and rename PR sizes

| Package | Candidates | Rename PRs |
|---|---|---|
| domain | 85 | 4: Assumed/Today (+ move); id fields → `…ID`; Plan/Replace/Kept/`At`→`Slot`/Verdict; Forecast/Kitchen/soft rules/Nutrition |
| planning | 45 | 3: exported names other features read; service/store internals; web tier |
| internal/app (Seam-1 tests) | 38 | 1 (test-only) |
| kitchen | 19 | 1 |
| recipes | 18 | 1 |
| today | 15 | 2: local names; then the `domain.Today`/`planning.Filled` moves, after the glossary |
| ingredients | 13 | 1 |
| web | 11 | 1 |
| profile | 11 | 1 |
| apptest | 10 | 2: the seven form structs; the rest |
| runs | 10 | 1 |
| ledger | 9 | 1 |
| agent | 8 | 1 |
| devmode | 8 | 1 |
| auth | 5 | 1 |
| httpx, telemetry, clock | 2, 2, 1 | 1 together |
| db, cmd | 0 | — |
| **Total** | **310** | |

## For the glossary ticket

Owner-less or adjective terms in the glossary itself: **Verdict** (of the Plan), **Replaced** (of a Plan Proposal); **Today** is the screen in the glossary but only the day's Slots in `domain.Today`.

Concepts in code with no term: the scheduler's **beat** (`Day.Beat`, `kitchen.Status`, `ledger.LastBeat`), the kitchen **brought up to now** (ADR-0021), what the kitchen holds (`kitchen.Contents`, "Stock" in its doc), **put-away** (three types: `domain`, `planning`, `today`), **Thaw**, **Miss**, **Day**, `Standing`, `agent.Brief`, the floating **Notice** (maybe `docs/design.md`).

Words borrowed from another term: "Target" for where a move goes (`msgChooseTarget`), the Profile's estimate named `MealOut` (the Exception's name), `Next` for the glossary's "upcoming".

## Hinted moves

`domain.Assumed*` and `domain.Today` toward `today`; `planning.Filled` (Today-only); `domain.Delivery.PutAwayEnds`; the form field keys in `domain`; `kitchen.LeftIn` toward `domain`; `runs.Run`/`StoredTraceEvent` declared in a web file; apptest's Ingredient-only `EditForm`/`DeleteLink` in generic `form.go`.


## internal/domain — 85 candidates

Read all 26 non-test files and the test function names. Line numbers are from the branch `wayfinder/names-inventory` at 31f1ca9.

### Plan, Plan Proposal, Replace (plan.go, changes.go, replace.go, proposal.go, judge.go)

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `Plan.Planned` | `domain/changes.go:7` | b | repeats its receiver. It returns the Plan's Planned Portions as `Portion`s keyed by PlannedID (to name Portions a later Plan Proposal may place) | `Plan.PlannedPortions`? |
| `Plan.SplitChanges` result `rows` | `domain/changes.go:51` | b | "rows" is a UI word. They are indexes into `p.FreezerSplits` | `changedSplits` |
| `Plan.Changes` result `sessions` | `domain/changes.go:25` | b? | indexes of new Prep Sessions, not Prep Sessions | `newPrepSessions` |
| `fill.at` / `Kept.At` / `PrepSession.At` / `PlannedSlot.At` / `Eaten.At` (fields of type `Slot`) | `plan.go:59,83,91`, `soft.go:13`, `changes.go:71` | b | `At` normally names a time (`Movement.At`, `Arrival.At` are `time.Time`, and `Slot.At(times)` is a method returning one). Here it is the Slot itself, so `ps.At.At(times)` reads as noise | `Slot` (`ps.Slot.At(times)`) |
| `Kept` (type) and `Plan.Kept` | `domain/plan.go:82`, `plan.go:21` | c | it says "kept", but it is a placement: "puts the Portion without a Slot … in the Slot At". "Kept" also means something else nearby: `Plan.Replace` returns `kept Plan`, the Prep Sessions kept, and `SoftMisses(held, kept Plan)` | `Placement` / `Plan.Placed`? |
| `Kept.Portion`, `PlannedSlot.Portion`, `LotKey.Portion`, `AssumedPart.Portion` (`int64`) | `plan.go:83,94`, `portion.go:136`, `assumed.go:69` | b | named as the Portion, but they hold its id (and in `Kept`, possibly a negated PlannedID). Only the comment says so | `PortionID` |
| `PlannedSlot.From` / `PlannedSlot.Planned` | `domain/plan.go:92-93` | b | `From` is the Prep Session the Portion comes from. `Planned` is an adjective with no noun for the Planned Portion | `PrepSession`, `PlannedPortion` |
| `HardRules` | `domain/plan.go:319` | b | returns the `Violation`s a Plan's structure commits, not rules. Its siblings say what is broken (`RecipesUnfit`, `NeedsMoreThanHeld`) | `StructureViolations`? |
| `Plan.Replace` | `domain/replace.go:9` | c | replaces nothing. It reports what a Plan Proposal over `first..last` keeps of `p` and which Portion Lots it frees | `Plan.KeptAndFreed`? |
| `Plan.Replace` result `free` | `domain/replace.go:9` | b? | adjective with no noun: Portion Lots the Plan Proposal may place | `freeLots` |
| `PrepSession.Unslotted` | `domain/replace.go:91` | b | adjective with no noun. Returns the Portion Lots of its Portions without a Slot | `UnslottedLots` |
| `Plan.MadeForAfter` | `domain/soft.go:369` | b | adjective phrase with no noun, after what? It returns the Portion Lots made for after the Cycle | `LotsForAfterCycle` |
| `Verdict` | `domain/judge.go:8` | b, glossary | owner-less term (of what? the Plan). Already known | `PlanVerdict`? |
| `Verdict.Broken` | `domain/judge.go:9` | b | adjective. It holds `Violation`s | `Violations` |
| `Judge` params `lots`, `earlier` | `domain/judge.go:24` | b | `lots` holds only the Portion Lots without a Slot. `earlier` is `[]Eaten` that earlier Plans placed. Only the comment says either | `unslottedLots`, `earlierEaten` |
| `PlanProposal.First` | `domain/proposal.go:7` | b | owner-less "First" what: the first Slot | `FirstSlot` |
| `LeftInPlace` | `domain/proposal.go:39` | b | a past participle with no noun. It returns the Plan that approved Plan Proposals leave | `PlanLeftBy`? |
| `Cycle.PlanOf` | `domain/proposal.go:51` | b? | "Of" says nothing: it is the Cycle's Plan built from approved Plan Proposals | `Cycle.Plan` |
| Slot methods `Before`, `String`, `key`, `Equal` | `domain/plan.go:192-208` | file | Slot methods live in `plan.go`, but `slot.go` exists | move to `slot.go` |
| `changes.go` | `domain/changes.go` | file | holds Plan diffing for a Plan Proposal (`Changes`, `SplitChanges`) plus `Plan.Planned`. Fine as "changes", but `Planned` doesn't belong | `plan_changes.go`? |

### Assumed (assumed.go), Today (slot.go)

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `AssumedDay` / `AssumedRow` / `AssumedPart` / `AssumedByDay` | `domain/assumed.go:11,18,68,26` | b, move | adjective with no noun, and the generic `Row`/`Part`. Already known. A read model for Today's "what Dandori assumed" panel. Its only users are `today/` and `planning/service_today.go` | `AssumedMovementsDay`, `AssumedSlot`, `AssumedPrepSummary`…, move toward Today |
| `AssumedRow.Thaws bool` | `domain/assumed.go:20` | b | plural noun used as a flag | `IsThawEvening` |
| `AssumedPart.Prepared, Eaten int` | `domain/assumed.go:70` | b | adjectives that hold counts | `PreparedCount`, `EatenCount` |
| `assumed.go` | file | file | named for an adjective | `assumed_movements.go` |
| `Today` (type) | `domain/slot.go:115` | c, move | the glossary's Today is the whole screen. This type is only the day's Slots (now or next, then later). A Today-only read model in `domain` | `TodaySlots`? |
| `Today.Now bool` | `domain/slot.go:119` | b | `Now` usually names a time. This flag says whether `First` is happening now | `FirstIsNow` |
| `TodayAt(at, …)` | `domain/slot.go:127` | b | bare `at` | `now` |
| `NowFor` | `domain/slot.go:112` | b | owner-less: how long a Slot counts as now after its time | `SlotNowFor` |
| `PassBetween` | `domain/slot.go:162` | b | hides its subject: whether some Slot's time passes between `from` and `to` | `SlotPassesBetween` |
| `Delivery.PutAwayEnds` | `domain/cycle.go:77` | move? | Today's display window, not a Delivery rule ("when Today stops showing…") | |

### Kitchen Ledger, Movement, Stock (ledger.go, grocery.go, ingredient.go)

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `Ledger.HeldAt(at, id)` | `domain/ledger.go:293` | b | known: bare `at` and `id` (an Ingredient's) | `HeldOfIngredient(at time, ingredientID)` |
| `Ledger.At(at)` | `domain/ledger.go:226` | b | hides what it returns: the Stock Items by key at a moment | `StockItemsAt` |
| `Ledger.CountToNothing(now, id)` | `domain/ledger.go:462` | b | bare `id`: an Ingredient's | `ingredientID` |
| `Ledger.CountPortions` / `MovePortions` param `g` | `domain/ledger.go:371,389` | b | `g` is a Portion Lot parameter, not a receiver. It is a leftover from "group", the glossary's _Avoid_ ("Portion group") | `lot` |
| `PortionLot` receiver `g` | `domain/portion.go:84-` | a? | the receiver is style, but `g` = "group" is the _Avoid_ word showing through | `l` / `lot` |
| `CountPortions` param `slots map[int64]time.Time` / `takes(n, slots)` | `ledger.go:371`, `portion.go:108` | c | holds each Portion's Slot *time*, not Slots | `slotTimes` |
| `Movement.Key` | `domain/ledger.go:109` | b | generic "key". It is the Stock Item it touches (for a move, the one it comes from). For Portions only its Location counts | `From`? / `StockItem` |
| `Movement.PrepSession`, `Thaw.prepSession`, `StockThaw(s, ps int64, …)` | `ledger.go:123`, `thaw.go:20,27` | b | named as the Prep Session but holds its id. `ps` elsewhere is a `PrepSession` value | `PrepSessionID` / `prepSessionID` |
| `StockKey.Ingredient` | `domain/ledger.go:100` | b | holds an id, while `GroceryLine.Ingredient` etc. hold an `Ingredient` | `IngredientID` |
| `StockMovement` | `domain/ledger.go:128` | c | also returned for Portion Lots (`Ledger.LotMovements`), so it isn't only a Stock Item's | `MovementWithHeld`? |
| `StockItem.Counted time.Time` | `domain/ledger.go:137` | b | reads as a bool or as the `Counted` Cause. It holds a time | `CountedAt` |
| `Cause.Sets` | `domain/ledger.go:89` | b | sets what? It says the Movement sets the Stock Item's held quantity to what was stated (a Count) | `SetsHeld` / `IsCount` |
| `Ledger.Eaten` | `domain/ledger.go:263` | b? | adjective with no noun: the ids of Portions eaten | `EatenPortions` |
| `Ledger.UpToNow(…, from, to)` | `domain/walk.go:51` | c | says "now" but walks to any `to`. The Kitchen Forecast calls it into the future | `Walk`? / `BringUpTo` |
| `UpToNow`/`walk`/`Kitchen` `madeFrom map[int64]int64` | `walk.go:51`, `forecast.go:15` | b? | the Portion id that each Planned Portion id was prepared as. It is copied into a local called `prepared` | `portionByPlanned` |
| `Plan.Filling(…) (portion int64, ok)` | `domain/walk.go:277` | b | the result `portion` is an id | `portionID` |
| `Plan.Filled` | `domain/walk.go:293` | b | adjective with no noun: the next Slot each Portion fills, by Portion id | `SlotByPortion` |
| `Arrival.Put` / `CycleForecast.Put` | `walk.go:14`, `forecast.go:60` | b | a bare verb. It holds the put-away lines | `PutAway` / `PutAwayLines` |
| `Ingredient.Usual` | `domain/ingredient.go:46` | b | adjective with no noun. It is the usual Storage Location (glossary: "its usual Storage Location"). 15 files | `UsualLocation` |
| `Ledger` | `domain/ledger.go:203` | a? | the glossary term is Kitchen Ledger. "Ledger" alone is a short form, borderline | `KitchenLedger`? |
| `took` (type) | `domain/thaw.go:130` | b? | a verb used as a type name: how much a Prep Session took of a Stock Item | `stockTaken` |

### Kitchen Forecast (forecast.go, walk.go)

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `Walked` | `domain/forecast.go:146` | b | adjective with no noun. It holds the Kitchen Forecast walked to a moment (Movements written, Portions made, Deliveries arriving) | `ForecastWalk`? |
| `Kitchen` | `domain/forecast.go:12` | b/d | not a glossary term. It is the input the Kitchen Forecast is carried forward from: the Ledger, Cycles, Portions and Ingredients | `ForecastInput`? |
| `Kitchen.Known` | `domain/forecast.go:17` | b | adjective with no noun: the Ingredients its Movements name | `Ingredients` |
| `Kitchen.UpTo` | `domain/forecast.go:14` | b? | the time the Ledger has been brought up to | `BroughtUpTo` |
| `PlannedCycle.Planned bool` / `CycleForecast.Planned` | `forecast.go:28,58` | b | repeats its type. It says whether the Cycle has a Plan | `HasPlan` |
| `PlannedCycle.Fixed` | `domain/forecast.go:29` | b | adjective with no noun: the Grocery List lines fixed by ordering | `FixedLines` |
| `KitchenForecast.Cycle(id)` | `domain/forecast.go:67` | c | returns a `CycleForecast`, not a Cycle. Bare `id` | `CycleForecast(cycleID)` |
| `KitchenForecast.walk(to, own int64)` | `domain/forecast.go:103` | b | `own` is a Cycle id | `ownCycleID` |
| `Arriving` / `Arriving.Cycle` | `domain/forecast.go:138-140` | b | a gerund with no noun (a Delivery arriving), and `Cycle` holds an id | `ArrivingDelivery`, `CycleID` |
| `walk.go` | file | file | named for a private method. It holds `Arrival`, `UpToNow`, the Plan's `Filling`/`Filled` | split: `uptonow.go` + Filling into `plan.go`? |

### Thaw (thaw.go)

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `Thaw` | `domain/thaw.go:18` | d | a domain concept (a thaw the evening before) that the glossary only mentions in passing under Movement and the rules. No term of its own | glossary: add **Thaw** |
| `Thaw.For` | `domain/thaw.go:37` | b | owner-less preposition. It returns the Slot thawed for | `Slot` |
| `ThawEvening(day)` | `domain/slot.go:106` | b? | returns a Slot (the evening's dinner) but is named as an evening | `ThawSlot`? |

### Nutrition, Targets, soft rules (soft.go, recipe.go, target.go, profile.go)

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `soft.go` | file | b, file | named for an adjective. It holds `Eaten`, `Day`, the Target checks, `Miss`, the soft rules and `PlanDays` | `misses.go` / `plan_days.go` |
| `Eaten` (type) | `domain/soft.go:12` | b | adjective with no noun. It is the nutrition placed in one Slot | `SlotNutrition`? |
| `Plan.Eaten(kept []Portion)` | `domain/soft.go:20` | c | the param `kept` is the Portions *without* a Slot that the Plan may place (Judge passes `unslotted`) | `unslotted` |
| `Day` | `domain/soft.go:41` | d? | a planned day's totals. Not a glossary term, and generic | `PlanDay`? |
| `Day.Filled int` / `Day.Partly bool` | `domain/soft.go:44-45` | b | adjectives. A count of the Slots filled, and "planned only from a later Slot" | `FilledSlots`, `PartlyPlanned` |
| `Judged(days)` | `domain/soft.go:229` | b | adjective with no noun | `JudgedDays` |
| `Aimed` | `domain/target.go:31` | b | adjective with no noun. It lists every Target | `AllTargets` / `Targets…`? |
| `Miss` | `domain/soft.go:182` | d | "Targets and soft rules it misses" is in the glossary under Verdict, but Miss has no term. Its fields `Value`, `Count`, `Held`, `Name` change meaning per Rule | glossary: add, or fold under Verdict |
| `PortionNutrition` | `domain/recipe.go:410` | c | says "one Portion's", but `Day.Nutrition`, `sum` and `Average` use it for a day's totals and averages. It really is Nutrition with floor flags | `NutritionWithFloors`? |
| `PlannerDay` | `domain/soft.go:226` | b | a `time.Format` layout, named as a day | `PlannerDayLayout` |
| `Profile.MealOut Nutrition` | `domain/profile.go:12` | b | it is the default Meal Out estimate, not a Meal Out | `MealOutEstimate` |
| `Profile.SlotTimes TimesChange` | `domain/profile.go:9` | c | the field is called `SlotTimes`, which is the name of another type, but it holds a `TimesChange` | `SlotTimes` field → `TimesOfDay`? |
| `TimesChange.Now` | `domain/slot.go:47` | b? | `Now` normally names the clock. Here it is the times in force from `From` on | `After` |
| `Times` (interface) | `domain/slot.go:37` | b? | bare plural: times of what? The Slots' times of day on a day | `SlotTimesByDay`? |
| `Target` (type) | `domain/target.go:21` | c? | the glossary's Target is a daily goal with a direction and value. This type is only which goal it is (its code), and `Targets` holds the values | `TargetKind`? |
| `Recipe.Portions int` | `domain/recipe.go:27` | b? | a count beside `[]Portion` everywhere else. Glossary: "how many Portions it makes as written" | `PortionsAsWritten` |
| `ClosestIngredient` | `domain/ingredient_match.go:20` | c? | returns a name string, not an Ingredient | `ClosestIngredientName` |
| `FoodTerms.Drafts` | `domain/language.go:33` | a? | the glossary term is Recipe Draft | `RecipeDrafts` |

### Form field keys in domain

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `CycleDelivery`/`CycleFrom`/`CycleTo`/`CycleEnds`, `MealOutKcal…`, `TargetTolerance`, `TargetFields` | `cycle.go:13`, `meal_out.go:6`, `target.go:34-37` | move? | form field names "as typed", living in the domain core. Borderline: the domain's Parse* functions read them | |

### Tests

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `TestTheTargetsResults` | `domain/target_test.go` or `soft_test.go` | b | "results" hides what is tested (the Targets' Misses over days) | `TestTheTargetsMissedOverThePlannedDays` |
| `prepare_test.go` | file | file | no `prepare.go`. It tests `PrepSession.Start`/`Preparing` (plan.go) and `TakesFrom` (walk.go) | fold into `plan_test.go` / `walk_test.go` |

### Glossary notes (separate ticket)
- **Verdict**: owner-less in the glossary itself ("What a Plan breaks…"). The term could be "Plan Verdict".
- **Thaw**, **Miss**, **Day** (planned day): concepts in code with no term (d).
- **Today**: the glossary means the whole screen, but the code uses it for only the Slots part.

**Size**: touching every name above is about 45 to 60 files across `domain`, `planning`, `today`, `kitchen`, `app` tests and templ. That is too big for one ~100K session. Split in four:
1. Assumed/Today, with a move toward `today/` (about 8 files).
2. id-holding fields → `…ID` (`StockKey.Ingredient`, `Movement.PrepSession`, `Kept.Portion`, `LotKey.Portion`, `Arriving.Cycle`). Mechanical but wide, about 20 files.
3. Plan/Replace/Kept/`At`→`Slot`/Verdict, about 20 files, the riskiest because `Kept` and `.At` appear in 18+ files.
4. Forecast/Walked/Kitchen and soft.go/Eaten/Day/PortionNutrition/`Ingredient.Usual` (15 files for `Usual`, 8 for `PortionNutrition`), about 20 files.


Paths are under `internal/`. Line numbers are from `wayfinder/names-inventory` at 31f1ca9.

## planning: 45 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `Service.Now` / `loadNow` | `planning/service.go:54`, `store.go:30` | b | "Now" says nothing about the return value, which is the `current` and `upcoming` Cycles at `now` | `OpenCycles` / `loadOpenCycles` |
| bare `id` on Service methods | `service.go`, `service_run.go`, `service_decide.go`, `service_grocery.go` | b | `id` is a Cycle in `StartPlanning`, `PlanAgain`, `AskForChanges`, `Drop`, `Find`, `Upcoming`, `StandingOf`, `MarkOrdered`, `UndoOrdered`, and a Plan Proposal in `Approve`, `Reject`, `CycleOfProposal`, with the same name and signature shape. Only the doc comment says which | `cycleID` / `proposalID` |
| bare `id` in store funcs | `store.go` (`endPending`, `goingRun`, `loadStanding`, `hasPlan`, `saveNote`, `loadLastRun`, `loadGroceryLines`, `markOrdered`, `putAway`; `pendingProposal`, `decide`, `loadPlan` take a Plan Proposal) | b | same as above. Worst case: `pendingProposal(id)` takes a Proposal id and returns a `cycleID` | `cycleID` / `proposalID` |
| `Prepares(id)` | `store.go:539` | b | exported, read by `recipes`. "Prepares" has no subject (the Plan Proposals) and `id` is a Recipe | `ProposalsPrepare(recipeID)` |
| `UsesIngredient(id)` | `store.go:556` | b | the subject is missing (Plan Proposals / fixed Grocery Lists). `id` is already clear from the name | `ProposalsUseIngredient`? |
| `Standing` (type + consts) | `service.go:63` | d | a domain concept (how planning a Cycle stands, which Today names and the Cycle page tags) with no glossary term. `standing` also names a Plan elsewhere, see below. **glossary** | |
| `Service.Refusal` / `refusal` | `service.go:113,118` | b | owner-less: this is why opening a Cycle is refused, not any refusal | `OpenRefusal` |
| `Service.Find` | `service.go:187` | b? | finds the Cycle only while it is open (upcoming or current), and its sibling `Upcoming` finds only an upcoming one. "Find" hides the filter | `FindOpen`; `Upcoming` → `FindUpcoming` |
| `Proposal` | `service_plan.go:94` | c | the name says Plan Proposal, but the type also carries the approved Plan (`Planning.Plan *Proposal`). It is the Cycle page's read model of either one. **move**: page-only view | `ProposalView`? |
| `Planning.Plan *Proposal` | `service_plan.go:111` | c | a Plan typed as a Proposal. The reader has to work out that "Plan" means the last approved Proposal with what the Proposals leave in place | |
| `Proposal.Kept` | `service_plan.go:96` | b | adjective without noun: the Portions without a Slot that it puts in Slots, by id | `KeptPortions` |
| `Proposal.Changed` | `service_plan.go:98` | b | adjective without noun: the Slots it fills with other food | `ChangedSlots` |
| `Proposal.ChangedSplits` vs `SplitsChanged` | `service_plan.go:100-101` | b | two names a word-swap apart: one is a list of indexes, the other a bool for "changes them at all". The `planDay` fields repeat both, and `planDay.changedSessions` is a `[]bool` while `Proposal.ChangedSessions` is a `[]int` | `ChangedSplitIndexes` / `ChangesSplits` |
| `Planning` (type) | `service_plan.go:110` | b? | a bare gerund for "how planning a Cycle stands" (pending Proposal, Plan, going Run, failure, notes). It overlaps `Standing` | `CyclePlanning`? |
| `Planning.Going` | `service_plan.go:112` | b | adjective holding an `int64`: the id of the planning Run going | `GoingRunID` |
| `Planning.Failed` | `service_plan.go:114` | b | adjective holding a `*runs.Run`: the latest planning Run when it failed | `FailedRun` |
| `Planning.Busy` | `service_plan.go:113` | b | owner-less: busy for *any* Cycle, not this one | `AnyCycleBusy`? |
| `cycleKitchen.standing` | `service_plan.go:24` | c | a `domain.Plan` (what approved Proposals leave in place) that shares its name with the `Standing` type | `leftInPlace` |
| `cycleKitchen.plan`, `planBrief.current`, `current` in `planPrompt` | `service_plan.go:24`, `service_planner.go:345,129` | b | the Cycle's Plan that the Run replaces. "current" is a Cycle status in the glossary, so `current` reads as "the current Cycle's" | `replaced` |
| `Filled` | `service_today.go:12` | b | adjective without noun: a Slot as the Plan fills it. **move**: a Today-only read model. A sibling `filledSlot` lives in `web_views.templ:403` | `FilledSlot` |
| `Session` | `service_today.go:30` | b | drops "Prep" and its owner: a Prep Session as Today shows it, with where its Ingredients come from. **move** (Today) | `TodayPrepSession`? |
| `Filled.Missing` | `service_today.go:22` | b? | the glossary says "not in the kitchen" for this state, and "Missing" hides it | `NotInKitchen` |
| `PlanAt` | `service_today.go:39` | b? | returns the filled Slots and the evening's Thaws, which "Plan at" doesn't say. **move** (Today) | `FilledSlotsAt`? |
| `PutAway` (type) / `PutAwayAt` | `service_grocery.go:119,127` | b | a verb used as a type: where a Delivery's Grocery List goes, as Today shows it. **move** (Today) | `DeliveryPutAway`? |
| `PortionSlots` | `service_plan.go:74` | c | returns the *time* of each Portion's Slot, not the Slots | `PortionSlotTimes` |
| `plans` (type) + `eitherWay`, `firstPlan`, `changes` | `service_run.go:39-50` | b | a plural verb as a type name for "what a planning Run asks of the Plan". `changes` as a constant reads as a variable | `planAsk`? |
| `turn` | `service_run.go:55` | b | a noun naming a check that returns an error (is it this Run's turn to plan) | `checkTurn` |
| `cause` | `service_run.go:81` | b | owner-less: what ended a Plan Proposal or cancelled a planning Run when the User didn't. It is stored as `runs.Run.Cause` | `endCause`? |
| `Service.end` | `service_run.go:89` | c | it only cancels the planning Run going; ending the pending Proposal is `endPending` | `cancelGoingRun` |
| `endPending` | `store.go:176` | b | adjective without noun: it rejects the pending Plan Proposal | `rejectPendingProposal` |
| `firstSlot(c)` | `service_run.go:116` | c? | it is the Delivery day's breakfast, which can come before the Cycle's first Slot (the comment says "no later than") | `planFrom`? |
| `planBrief` | `service_planner.go:341` | c | not a Brief. It is one planning Run's state and tool handlers (check/submit/draft), and it *builds* the `agent.Brief`. "Brief" also clashes with the glossary's Planning Brief, which is passed in as `brief string` next to it in `planPrompt` | `plannerRun` |
| `planStable` | `service_planner.go:70` | b | adjective without noun: the stable block of the prompt | `stablePrompt` |
| `planBrief.results` | `service_planner.go:431` | b | generic: it describes the Verdict for the planner | `describeVerdict` |
| `known` (`resolver.known`, `planBrief.known`, `planStable`'s param) | `store.go:297`, `service_planner.go:351,70` | a | "known" is the glossary's Known Catalog word. Here it is just the User's Ingredients | `ingredients` |
| `loadPlanOf` | `store.go:383` | c | returns the Cycle's approved Plan Proposals, not its Plan | `loadApprovedOf` |
| `loadPending` / `loadApproved` | `store.go:341,366` | b | adjectives without noun (Plan Proposal) | `loadPendingProposal` / `loadApprovedProposals` |
| `pendingID` / `goingRun` | `store.go:571,194` | b | `pendingID` is owner-less (the pending Plan Proposal's), and `goingRun` returns an id, not a Run | `pendingProposalID` / `goingRunID` |
| `submit` (store) | `store.go:208` | b | the agent tool's verb leaked into the store: it saves the Plan Proposal | `saveProposal` |
| `Handlers.Plan` | `web_handlers.go:334` | c | "Plan" is a glossary noun. This handler confirms the Kitchen Check and starts a planning Run | `ConfirmCheck`? |
| `ShowCheck` / `check` / `checkURL` / `checkPage` | `web_handlers.go:302,308`, `web_views.templ:299,304` | a? | "check" is owner-less, and the glossary lists "Plan check" as an _Avoid_ word for Verdict (also `planBrief.check` / tool `check_plan`). These ones mean the Kitchen Check | `ShowKitchenCheck`, `kitchenCheck…` |
| `cycleView.listed` | `web_views.templ:52` | c | "listed" means "has a Grocery List" | `hasGroceryList` |
| `days` / `planDay` | `web_views.templ:430,415` | b | `days` is generic, and `planDay` is a day of a *Plan Proposal*. `proposalDay` embeds it, so two day types for one table | `proposalPlanDays`? |
| `cooked` / `cookedRow` / `cookedLine` | `web_proposal.templ:587,668,689` | b? | adjective without noun for a Prep Session of a Recipe | `recipeSessionRow`… |
| `sizeOf` vs `size` | `web_views.templ:366,374` | b? | the only difference (blank for 0) is hidden in a preposition | `sizeOrBlank` |

**Size**: about 14 planning files plus callers in `today` (service, web_views, web_messages), `app/app.go`, `recipes`/`ingredients` (for `Prepares`/`UsesIngredient`) and the `app` tests: about 22 files. Too much for one ~100K session. Split into three PRs: (1) exported names Today and other features read (`Now`, `Filled`, `Session`, `PutAway`, `PlanAt`, `Planning`, `Proposal`, `Prepares`, `PortionSlots`); (2) service/store internals (`id` params, `planBrief`, `cause`/`end`/`endPending`, `loadPlanOf` and siblings, `known`, `plans`/`turn`); (3) the web tier (`Handlers.Plan`, check, `days`/`planDay`, `cooked*`, `listed`).

## ledger: 9 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| bare `id` in `WriteIngredient`, `CountToNothing`, `LoadIngredientLedger`, `HasMovements` | `ledger/service.go:47,78`, `store.go:78,253` | b | always an Ingredient id, and only the comment says so | `ingredientID` |
| `LoadAssumed` / `loadAssumed` | `store.go:279,285` | b | adjective without noun | `LoadAssumedMovements` |
| `WithMovements` | `store.go:264` | b | returns a set of Ingredient ids, but the name has no noun | `IngredientsWithMovements` |
| `SavePrepared` / `savePrepared` | `service.go:120`, `store.go:169` | b | adjective without noun (Portions) | `SavePreparedPortions` |
| `LoadMadeFrom` | `store.go:188` | c | the map is Planned Portion id to the Portion it was prepared *as*. "made from" reads backwards. `domain.Kitchen.MadeFrom` carries the same name | `LoadPreparedAs` |
| `CountPortions` | `store.go:243` | a? | "Count" is a glossary term (a correction Movement). This is a row count of every Portion the User ever had | `PortionsEverHad`? |
| `LoadUpTo` / `SaveUpTo` / `saveUpTo` | `store.go:27,16`, `service.go:103` | b | owner-less: how far the *kitchen* has been brought up to now. "Bringing the kitchen up to now" (ADR-0021) has no glossary term. **glossary** | `LoadKitchenUpTo` / `SaveKitchenUpTo` |
| `beat` (`LastBeat`, `BeatEvery`, `saveBeat`, `loadBeat`, `SaveUpTo`'s `beat`) | `service.go:20,137`, `store.go:38,48` | d | the scheduler's beat is a domain concept (Today shows "assumed since"; alerts mention it) with no glossary term. **glossary** | |
| `LastBeat` result `at` | `service.go:137` | b? | bare `at` | `beatAt` |

**Size**: 2 ledger files plus callers in `kitchen`, `today`, `ingredients`, `profile` and `planning` (timeline, uptonow): about 8 files. Fits one session.

## runs: 10 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `trace` (type) | `runs/service_engine.go:354` | c | it is the live Run (cancel func, followers, done channel, what it leaves), not its Trace. `Engine.live map[int64]*trace` and `liveRun()` already treat it as one | `liveRun` (then `Engine.liveRun()` → `running()`) |
| `Engine.Leaves` / `trace.leaves` | `service_engine.go:327,363` | c | reads as a query ("what it leaves"). It registers the store func that commits with the Run's success | `LeaveOnSuccess`? |
| `Run.Cause` / `setCause` / `CancelIn`'s `cause` | `web_views.templ:29`, `store.go:29`, `service_engine.go:234` | b | owner-less: what cancelled the Run when the User didn't | `CancelledBy` |
| `failGoing`'s and `FailLeftGoing`'s `failed`, `ended` | `store.go:36`, `service_engine.go:98-102` | b | adjectives holding marshalled Trace Event payloads | `failedEvent`, `endedEvent` |
| `at` in `insertRun` / `setStatus` / `failGoing` | `store.go:15,22,36` | b | bare `at`: started at, ended at | `startedAt` / `endedAt` |
| `TraceAfter` / `loadTrace` param `seq` | `service_engine.go:282`, `store.go:97` | b? | the events *after* `seq`, which the bare name doesn't say | `afterSeq` |
| `IDFrom` | `service_engine.go:337` | b? | owner-less outside the package (`runs.IDFrom` is fine; a reader of `idKey` doesn't know it's a Run's) | `RunIDFrom`? |
| `result` (type) | `web_views.templ:41` | b | generic: the link to what a Run left | `resultLink` |
| `runPage`'s `again` | `web_views.templ:118` | b | the Try again URL | `tryAgainURL` |
| `line` / `detail` | `web_views.templ:245,222` | b? | generic: a Trace Event's fixed line and its folded detail | `eventLine` / `eventDetail` |

Also **move** (wrong tier, not a rename): `Run` and `StoredTraceEvent` are declared in `web_views.templ` but are the store's and Engine's types. They belong in a `service` file.

**Size**: 6 runs files plus `planning` (`Leaves`, `Run.Cause` in `web_handlers.go`), `recipes/service_parse.go` (`IDFrom`/`Leaves`) and `app` tests: about 10 files. Fits one session.

## agent: 8 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `Brief` | `agent/brief.go:10` | d | a concept (what the agent is told for one Run, and its tools) with no glossary term. It also collides with the glossary's Planning Brief, which planning passes beside it. **glossary** | |
| `Brief.Stable` | `brief.go:15` | b | adjective without noun: the cached opening of the first user turn | `StablePrompt` |
| `Brief.Ended` | `brief.go:24` | b | a past-tense event name for a hook that judges the final text and may fail the Run | `OnEndTurn`? |
| `TraceEventKind` consts `Started`, `Asked`, `Said`, `Called`, `Answered`, `Refused`, `Retrying`, `Tokens`, `Failed`, `Ended` | `trace.go:11-31` | b | bare verbs with no owner. `agent.Failed` reads as a Run status next to `runs.Failed`, which is one, and `agent.Asked` is Dandori asking the model while `runs.Run.Asked` is what the User asked the Run | `Event…` prefix? |
| `Refused` | `trace.go:22` | c | a tool's error sent back to the model, not a refusal. The model's real refusal is `ModelRefused` / `StopRefusal` | `ToolFailed` |
| `Reason` | `trace.go:56` | b | owner-less: why a Run failed | `FailureReason` |
| `TraceEvent.Status` | `trace.go:46` | b? | the Run's end status, held as a string | `RunStatus` |
| `fakellm.LLM.Asked` | `fakellm/fakellm.go:46` | c? | it waits until every scripted step is taken, and otherwise returns what `Requests` does. The name hides the wait | `RequestsOnceScripted`? |

**Size**: 4 agent files plus `runs` (engine, store, web_handlers, web_views, web_messages), `planning/service_planner.go`, `recipes/service_parse.go`, and the `app` tests that call `Asked()`: about 12 files. Fits one session if `Brief` is left for the glossary ticket.

## Glossary notes (separate ticket)

- No term for: the kitchen being "brought up to now" (ADR-0021), the scheduler's "beat", how planning a Cycle "stands" (`Standing`), and the agent's per-Run `Brief`.
- **Replaced** is itself an adjective without noun (of a Plan Proposal), which is the shape the rule rejects.


Paths are relative to `internal/`. `?` marks a borderline case.

## kitchen — 19 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `Held` | `kitchen/service.go:43` | b | an adjective with no noun. It is one Stock Item that holds more than nothing, together with its Ingredient and Storage Location. `Contents.Held` has the same problem | `HeldStockItem` |
| `Contents` (type + `Service.Contents`) | `kitchen/service.go:51` | d | "what the kitchen holds" (Stock Items and Portion Lots) is a real concept: the glossary says it is never stored and is what the Kitchen Ledger adds up to. It has no glossary term, the package doc calls it "the Stock", and `contentsID = "stock"` (`web_views.templ:27`) uses a third word. `glossary`: it needs a term (Stock? Kitchen Stock?) | |
| `Holding` (type + `Service.Holding`) | `kitchen/service.go:130` | d/b | an Ingredient plus what each Storage Location holds of it. The gerund hides that, and there is no glossary term | `IngredientStock`? |
| `Service.Countable` | `kitchen/service.go:162` | b | an adjective with no noun. It returns the Ingredients a search finds (Staples left out) plus the name of a matching Staple | `CountableIngredients` |
| `Recorded` | `kitchen/service.go:184` | b | an adjective with no noun. It is the result of a Count or move of a Stock Item, and pairs badly with `RecordedPortions`, which holds a Lot | `StockItemWrite`? / `RecordedStockItem` |
| `id int64` params on `StockItemMovements`, `Holding`, `loadHolding`, `Count`, `Move` | `kitchen/service.go:106,137,195,381` | b | a bare `id`. Only the doc comment says it is the Ingredient's | `ingredientID` |
| `PortionLotForm.Portion` / `postedLotForm(portion int64)` | `kitchen/web_form.go:124` | b | the name says Portion but it holds a Portion's id, the one that names the Lot (it mirrors `domain.LotKey.Portion`) | `PortionID` |
| `PortionLotForm.Typed` ? | `kitchen/web_form.go:124` | b | a generic name. It holds the Count or quantity the user typed, depending on the form | `Stated`/`HowMany`? |
| `PortionsForm.Values` ? | `kitchen/web_form.go:143` | c | the doc says "the nutritional values by field", but `refusedPortionsForm` fills it with every typed field (name, how_many, note, location as well) | |
| `msgChooseTarget`, `targetChoices` | `kitchen/web_messages.go:41`, `kitchen/web_views.templ:760` | a | Target is a glossary term (a daily nutrition goal). Here it means the Storage Location a move goes to | `msgChooseDestination`, `destinationChoices` (or `toChoices`, after the `To` field) |
| `Handlers.stockItem` ? | `kitchen/web_handlers.go:86` | c | returns `*StockItemMovements`, the Stock Item together with its Movements | `stockItemMovements` |
| `Handlers.CountNew` ? | `kitchen/web_handlers.go:469` | b | does not say what is new. It answers an Ingredient the user just added in order to count it | `CountAddedIngredient` |
| `Check` (templ) ? | `kitchen/web_views.templ:77` | b | an owner-less term: it is the Kitchen Check's list. Planning calls it as `kitchen.Check` | `KitchenCheckList` |
| `stockItemAction(..., ok bool)` | `kitchen/web_views.templ:108` | b | a bare `ok`. Only the comment says it means the action is available | `available` |
| `countedText(ctx, now, at)`, `statusText(ctx, now, at)`, `Status(now, at, ok)` | `kitchen/web_views.templ:305,784,776` | b | a bare `at`: when the Stock Item was counted, and when the scheduler last brought the kitchen up to date | `countedAt`, `upToDateAt` |
| `Status` (templ) | `kitchen/web_views.templ:776` | b/d | an owner-less term. It says how up to date the kitchen is (the "beat"), and "beat" has no glossary term (see today `Day.Beat`) | `KitchenUpToDate` |
| `stockItemURL(path, id, …)`, `portionURL(path, id, …)` | `kitchen/web_views.templ:233,547` | b | a bare `id`: an Ingredient in one and a Portion in the other | `ingredientID`, `portionID` |
| `movementsLink(item, l, …)` ? | `kitchen/web_views.templ:292` | b | `l` is a Storage Location here, but elsewhere `l` is a Ledger or a Language | `location` |
| `LeftIn` ? | `kitchen/web_views.templ:575` | b, move | a preposition phrase with no noun. It returns the Storage Location a Movement left its food in, as a pure function of `domain.Movement` that today also uses. `move` → domain, as a method of Movement | `Movement.LeftLocation()`? |

**Size**: about 6 files in kitchen plus `today/service.go`, `today/web_views.templ`, `planning/web_views.templ` and any apptest helpers: about 10 files. That fits one session. Optionally split `Contents`/`Holding` off, since they wait on a glossary decision.

## ingredients — 13 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `SuggestedError` | `ingredients/service.go:33` | b | an adjective with no noun. The Ingredient was refused because its name is close to an existing one | `CloseNameError` |
| `UsesIngredient` | `ingredients/service.go:77` | b | owner-less: it does not say who uses the Ingredient (a Plan or Plan Proposal), and it reads oddly beside `RecipesUsing` | `PlansUsing` |
| `notInPlan`, `notInRecipe` ? | `ingredients/service.go:92,101` | c | read like predicates but return an error | `checkNotInPlan`, `checkNotInRecipe` |
| `Service.Edit(..., at time.Time, ...)` | `ingredients/service.go:157` | b | a bare `at`. It is when marking the Ingredient a Staple counts its stock to nothing | `now` |
| `Service.Listing` ? | `ingredients/service.go:308` | b | a vague noun. It returns the search results plus the ids with Movements | `SearchWithMovements` |
| `AddForm.Usual`, `TypedIngredient.Usual`, `IngredientRow.Usual` (recipes), `followUsualRow` (recipes) | `ingredients/web_form.go:19` | b | an adjective with no noun. It is the Ingredient's usual Storage Location. Same root as `domain.Ingredient.Usual` (domain sweep) | `UsualLocation` |
| `AddForm.Suggested, Picked` ? | `ingredients/web_form.go:27` | b | adjectives. Both hold an Ingredient name | `SuggestedName`, `PickedName` |
| `ValuesOf` ? | `ingredients/web_form.go:48` | b | `Values` is generic. It returns nutrition form values by field | `NutritionValues` |
| `Saved` | `ingredients/web_handlers.go:44` | b | an owner-less adjective. It is the HX-Trigger event an Ingredient edit fires; kitchen's equivalent is `MovementSaved` | `IngredientSaved` |
| `searched(q)` | `ingredients/web_handlers.go:322` | b | an adjective. It returns the URL of the Ingredients page searched for `q` | `searchURL` |
| `RecordedIn` ? | `ingredients/web_messages.go:109` | b | a preposition phrase. It holds unit names in plural quantity form ("pieces"); `UnitNames` holds the singular ("piece") | `QuantityUnitNames` |
| `listing(..., num int)` (and `recipes.recipeSteps(num, …)`) | `ingredients/web_views.templ:119` | b | a bare `num`. It is the Section's number, 0 for the side sheet | `section` / `sectionNum` |
| `NutritionFields(..., ids bool)`, `Values` (templ), `Invalid` | `ingredients/web_views.templ:355,481,473` | b | `ids` is a bool that means "names double as ids"; `Values` renders an Ingredient's nutrition facts; `Invalid` returns aria attributes | `withIDs`, `IngredientNutrition`, `InvalidAttrs`? |

**Size**: 6 ingredients files plus `recipes/web_form.go`, `recipes/web_views.templ`, `kitchen/web_views.templ`, `profile/web_handlers.go`, app wiring (`UsesIngredient`) and apptest: about 12 files. That fits one session.

## recipes — 18 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `service_drafted.go` (file) | `recipes/service_drafted.go` | b | a file named with an adjective. It holds the planner's Proposal Recipe Drafts, and `service_draft.go` beside it holds the pasted ones | `service_proposal_recipe_draft.go` (and `service_draft.go` → `service_pasted_recipe_draft.go`) |
| `NameTakenError.ID`, `.Existing` | `recipes/service.go:23` | b | `ID` is a bare id (the existing Recipe's), and `Existing` is an adjective holding its name | `ExistingID`, `ExistingName` |
| `Prepares` | `recipes/service.go:39` | b | owner-less verb: a Plan or Plan Proposal is what prepares the Recipe | `PlansPreparing` |
| `Service.Pasted` | `recipes/service_draft.go:74` | b | an adjective. It returns the text the Recipe Draft's Run read | `PastedText` |
| `Service.RecipeDraftOf` ? | `recipes/service_draft.go:39` | b | returns only an id | `RecipeDraftIDOf` |
| `ClashError` ? | `recipes/service_drafted.go:29` | b/d | owner-less, and "clash" is no glossary word: a Proposal Recipe Draft that no longer fits the Recipe Library | `RecipeDraftClashError` |
| `fixThese` | `recipes/service_parse.go:140` | b | an imperative fragment that returns an error listing problems for the model | `problemsError` |
| `loadTaken` | `recipes/store.go:109` | b | an adjective. It loads the id and name of the Recipe with a normalised name | `loadRecipeNamed` |
| `loadRecipes(..., only *int64)` ? | `recipes/store.go:125` | b | `only` is a bare pointer to a Recipe id | `onlyID` |
| `CountParsing` (and `profile.countParsing`) | `recipes/store.go:227` | b | a gerund. It counts the parse Runs going. profile has a duplicate copy | `CountParseRunsGoing` |
| `storeDraft`, `loadDraft`, `loadDrafts`, `loadDraftID`, `deleteDraft`, `saveDraft`, `draftForm`, `draftURL`, `draftPage`, `draftRowSummary`, `msgDraftName`… ? | `recipes/store.go:181` ff. | b | owner-less "Draft", while the code also has draft Plans (#394 fixed those). Here each is a pasted Recipe Draft | `…RecipeDraft…` |
| `Handlers.draftPage` | `recipes/web_handlers.go:234` | c | named a page but returns the page's URL string | `recipeDraftURLOf` |
| `RecipeForm.Active, Total` | `recipes/web_form.go:47` | b | adjectives with no noun: minutes as typed. The domain type says `ActiveMinutes`/`TotalMinutes` | `ActiveMinutes`, `TotalMinutes` |
| `RecipeForm.Slots` (+ `msgSlots`, `msgSlotsRequired`) | `recipes/web_form.go:49` | c | holds Slot *kinds* (codes), not Slots. A Slot is a dated eating occasion | `SlotKinds` |
| `RecipeForm.Known` ? | `recipes/web_form.go:52` | b | an adjective: the user's Ingredients, to pick from | `KnownIngredients` |
| `IngredientRow` (+ `ShowRow`, `ShowBlankRow`, `readRow`) ? | `recipes/web_form.go:20`, `web_handlers.go:288` | b | generic "row" for a Recipe Ingredient line in the form. `.Suggested`, `.New` and `.Usual` are adjectives too | `RecipeIngredientRow`? |
| `unitChanged(ctx, unit)` ? | `recipes/web_form.go:138` | b | reads as a predicate but returns a message | `unitChangedMessage` |
| `parsedDate(ctx, now, at)`; `newValues(ing)`; `ProposalRecipeDraftRecipe` ? | `recipes/web_views.templ:103,151,143` | b | `at` is bare (when the draft was parsed); `newValues` returns a component of a new Ingredient's nutrition; `…DraftRecipe` repeats Recipe | `parsedAt`; `newIngredientNutrition`; `ProposalRecipeDraftView`? |

**Size**: 10 recipes files plus `planning/service_decide.go`, `planning/web_views.templ`, `profile/store.go` and apptest: about 14 files. The `…Draft…` → `…RecipeDraft…` sweep is wide but mechanical, so the whole package fits one session. If the files are swapped around, put the rename in its own commit.

## today — 15 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `Day` ? | `today/service.go:39` | b | "what Today shows at a moment", not a day | `View` / `TodayView`? |
| `Day.Slots domain.Today` | `today/service.go:40` | a, move | `domain.Today` uses a glossary term (the page) for the day's Slots as Today shows them. It is a Today-only read model sitting in `domain` (`domain/slot.go:115`). `move` → today | `today.Slots`? |
| `Day.Times` | `today/service.go:41` | b | owner-less: each SlotKind's time of day | `SlotTimes` |
| `Day.Filled` / `planning.Filled` | `today/service.go:43` | b | an adjective with no noun: a Slot as the Plan fills it. Defined in `planning/service_today.go`; `move`: it serves Today only | `FilledSlots` / `planning.FilledSlot` |
| `Day.Beat`, `Day.Beaten` (+ `ledger.LastBeat`) | `today/service.go:46` | d/b | "beat" (the scheduler bringing the kitchen up to now) has no glossary term. `Beaten` is an adjective. `glossary` | `KitchenUpToDateAt`, `HasUpToDate`? |
| `Day.OrderNext int64` | `today/service.go:55` | b | an imperative phrase holding a Cycle id | `CycleToOrderID` |
| `Day.Due *domain.Cycle` | `today/service.go:65` | b | an adjective with no noun: the upcoming Cycle on its Delivery's day | `DeliveryDueCycle` |
| `Assumed` (type + `Day.Assumed`) | `today/service.go:72` | b | an adjective with no noun (the same family as `domain.AssumedDay`, etc.). It holds the assumed Movements by day plus lookups | `AssumedMovements` |
| `Service.assumed` | `today/service.go:80` | c | named as a read, but it also *records the visit* (a write) | `recordVisitAndAssumed`? |
| `visit` | `today/store.go:16` | c/b | records this visit and returns the previous visit's time. The noun hides both | `recordVisit` (returns `previousVisit`) |
| `PutAway` (+ `planning.PutAway`, `domain.PutAway`) ? | `today/service.go:120` | d | "where a Delivery's lines go" is a concept with three types and no glossary term. "lines" of a Delivery has no term either. `glossary` | |
| `Reminder.Next` (+ `OpenNext`, `openNextDays`, `OrderNext`, `msgNext*`) ? | `today/service.go:142` | a | means the upcoming Cycle. The glossary's word is "upcoming" | `Upcoming` |
| `Offer` | `today/service.go:147` | b | owner-less: an offer about opening a Cycle | `OpenCycleOffer` |
| `Service.At` ? | `today/service.go:182` | b | hides what it returns, and also records the visit | `DayAt` / `ViewAt` |
| `recipesOf`, `places`/`placesText`, `source`, `touched` | `today/web_views.templ:318,293,332,414` | c/a/b | `recipesOf` returns Sessions, not Recipes (c). "places" is not the glossary's Storage Locations (a). `source` and `touched` hide that they return text: where a Portion comes from, and a name | `recipeSessions`, `takenFromLocations`, `portionSourceText`, `touchedName` |

Also `msgPreparedPart`/`msgEatenPart` (`today/web_messages.go:42`) carry the `AssumedPart` "Part" naming; they get renamed together with that domain type.

**Size**: 5 today files plus `domain/slot.go` and `domain/assumed.go` (if `Today` moves), `planning/service_today.go`, `planning/service_grocery.go`, `ledger` (`LastBeat`), `kitchen/web_views.templ` (`Status`) and apptest: about 12 files. Split into two parts: (1) today-local names (`Day` fields, `Offer`, `visit`, templ helpers), one session; (2) moving `domain.Today`/`planning.Filled` and the Beat/PutAway terms, which need glossary decisions first.

## profile — 11 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `Service.Brief`, `SetBrief`, `loadBrief`, `saveBrief`, `briefForm`, `briefSection`, `profileForms.Brief` | `profile/service.go:128` | b | owner-less term: the glossary's word is Planning Brief | `PlanningBrief`, `SetPlanningBrief`… |
| `SetMealOut`, `loadMealOut`, `MealOutForm`, `mealOutSection` (+ `domain.Profile.MealOut`) | `profile/service.go:112` | c | a Meal Out is an Exception. This is the Profile's *Meal Out estimate* (a Nutrition) | `SetMealOutEstimate`, `MealOutEstimateForm` |
| `SetFoods`, `loadFoods`, `saveFoods`, `FoodsForm`, `foodsSection` | `profile/service.go:122` | b/d | "Foods" for the exclusions and allergies: a vague word with no glossary term | `SetExclusionsAndAllergies`, `DietaryForm`? |
| `ErrParsing` | `profile/service.go:25` | b | a gerund: the Language stays because a parse Run is going | `ErrParseRunGoing` |
| `Service.SlotTimes`, `LoadSlotTimes` ? | `profile/service.go:54`, `profile/store.go:36` | c | the names say SlotTimes but they return `domain.TimesChange` (the times across the last change), while `SetSlotTimes` returns `domain.SlotTimes` | `SlotTimesChange` |
| `TimesWait` ? | `profile/service.go:65` | b | owner-less. It reports whether a change of the Slot times waits for tomorrow, and simply returns `hasCycle` | `SlotTimesChangeWaits` |
| `countParsing` | `profile/store.go:193` | b | a gerund, and a duplicate of `recipes.CountParsing` | `countParseRunsGoing` |
| `TimesForm`, `timesSection`, `SaveTimes`, `shownTimes` | `profile/web_views.templ:75` | b | owner-less "Times": each kind of Slot's time of day | `SlotTimesForm`, `SaveSlotTimes` |
| `ShowChoice`, `Choose`, `choicePage`, `choiceURL` | `profile/web_handlers.go:58,66` | b | owner-less: the first sign-in's choice of Language | `ShowLanguageChoice`, `ChooseLanguage` |
| `LanguageChosen` ? | `profile/web_handlers.go:41` | b | an adjective on a middleware that requires the Language to be chosen | `RequireLanguage` |
| `asSaved` ? | `profile/web_handlers.go:151` | b | a preposition phrase that returns the page's forms as saved | `savedForms` |

**Size**: 5 profile files plus `domain/profile.go` (`MealOut`), `planning/service_run.go`, `planning/service_timeline.go` and `planning/service_uptonow.go` (`Brief`/`SlotTimes` callers), app wiring and apptest: about 12 files. That fits one session.

## internal/app — 38 candidates

`app.go` is clean apart from one `?`; nearly everything below is in the Seam-1 test files. Two patterns account for most of the rows:

1. **Draft Plan builders called "…Draft"**: `fridayDraft`, `sundayDraft`, `weekendDraft`, `twoDayDraft`, `tenDayDraft`, `brokenDraft`, plus `snackChanged` and `draftedDinner`. Each returns a draft Plan, the `check_plan` input. #394 settled on "draft Plan" as the name, distinct from Recipe Draft, but these helpers still say only "Draft".
2. **Script helpers whose names say "plans" or "planned" but which only script the model.** `plansFriday` opens the Cycle and plans it. Its siblings `plansSunday`, `fridayPlanned` and `snackChangedPlanned` only queue fakellm steps, and `planned` approves. The same verb covers three different amounts of work.

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `planned(t, s)` | `app/changes_test.go:14` | b, c | Adjective with no noun. It plans and *approves* friday, and does exactly what `approvesFriday` does. | delete it and use `approvesFriday` |
| `approvesFriday` and `planned` both exist | `app/plan_happens_test.go:16`, `app/changes_test.go:14` | b | The same helper under two names (see the row above). | keep `approvesFriday` |
| `fridayPlanned` | `app/decide_test.go:71` | c | Says friday is planned, but it only scripts the model, and the caller still has to plan. `plansFriday` scripts *and* plans. | `scriptsFridayDraftPlan`? |
| `snackChangedPlanned` | `app/changes_test.go:40` | c | Same as `fridayPlanned`: it only scripts the model. | `scriptsSnackChanged`? |
| `plansSunday` | `app/grocery_test.go:52` | c | The doc comment says "scripts the model to plan sunday", and it opens and plans nothing. `plansFriday` does both, so the two siblings mean different things. | `scriptsSunday`? |
| `snackChanged` | `app/changes_test.go:24` | b | Adjective. It returns a draft Plan of friday from the snack on. | `snackChangedDraftPlan` |
| `fridayDraft` | `app/planning_test.go:84` | b | Owner-less "Draft". It is a draft Plan, not a Recipe Draft (#394 naming). | `fridayDraftPlan` |
| `sundayDraft`, `weekendDraft`, `twoDayDraft`, `tenDayDraft` | `app/grocery_test.go:31`, `app/plan_happens_test.go:119`, `app/tendays_test.go:138`, `:158` | b | Same as `fridayDraft`. | `…DraftPlan` |
| `brokenDraft` | `app/planning_test.go:338` | b | Same: a draft Plan that breaks hard rules. | `brokenDraftPlan` |
| `draftedDinner(t, req, id)` | `app/planner_drafts_test.go:36` | b | Reads as a dish. It returns fridayDraft with dinner made from a Recipe Draft. The bare `id` is the Recipe Draft's id, which only the comment says. | `fridayDraftPlanWithDraftedDinner(…, recipeDraftID)`? |
| `approves(t, s, read, plan)` | `app/planning_test.go:185` | b | Params `read` (builds the draft Plan from the prompt) and `plan` (the step that starts the planning Run) are opaque. The name is also owner-less: approves what? | params `draftPlan`, `startPlanning`; `approvesUpcomingPlanProposal`? |
| `prep(day, kind, id, size, …)` | `app/tendays_test.go:124` | b | The bare `id` is a Recipe id. `prep` returns a Prep Session map. | `prepSession(day, kind, recipeID, …)` |
| `anApple(day, id)` | `app/tendays_test.go:130` | b | The bare `id` is the apple Ingredient's id. It returns a Prep Session. | `appleSetOut(day, appleID)`? |
| `eatenOn(day, kind, location)` | `app/tendays_test.go:118` | b ? | Adjective. It returns a Planned Portion: where it is kept and the Slot it fills. | `plannedPortion`? |
| `yogurtAt(pot, …)` | `app/count_slots_test.go:12` | b, c | `pot` is the yogurt Ingredient's id, not a pot. The same `pot` local is also used in `fridayDraft`, `sundayDraft`, `brokenDraft` and `snackChanged`. `bowl` is a Recipe id in `fridayDraft` but a Portion id in `snackChanged`. | `yogurtID`; `riceBowlRecipeID` / `riceBowlPortionID` |
| `assumed(t, s, cause) int` | `app/plan_happens_test.go:26` | b, c | Adjective with no noun. It counts Movements of any `cause`, reported ones included, not just assumed ones. | `movementsOf(cause)` / `countMovements` |
| `prompt(t, s)` | `app/planning_test.go:147` | b | Owner-less. It is the *first* planning Run's prompt; `lastPrompt` is its sibling. | `firstPrompt` |
| `told(t, s, want, absent)` | `app/decide_test.go:54` | b | Owner-less verb. It checks the last planning Run's prompt; `promptHolds` does the same for the first. | `lastPromptHolds` |
| `usual(lunchAt, dinnerAt)` | `app/times_test.go:131` | b | Adjective with no noun. It returns times of day. | `timesWith(lunch, dinner)`? |
| `greek` | `app/tendays_test.go:19` | b | Adjective with no noun: the Ingredient is "greek yogurt". | `greekYogurt` |
| `frozeRice(t)` | `app/thaw_test.go:13` | b ? | Past-tense verb. It returns a Scenario (friday approved, rice moved to the freezer). The scenario fixtures (`draftedLasagne`, `sundayAfterFriday`, `kitchenWith`) have no shared naming pattern. | `riceInTheFreezer`? |
| `draftedLasagne`, `draftedLasagneWith` | `app/drafts_test.go:19`, `app/suggestions_test.go:17` | b ? | Reads like a Recipe Draft of lasagne, but returns a Scenario: a User with one open. | |
| `monday` (Cycle var) | `app/arrival_test.go:19` | c | Cycle vars are otherwise named for their Slots (`friday`: Friday's four; `sunday`: all Sunday). `monday`'s Slots are Tuesday's and Wednesday's. It is the same Cycle as `twoDays` in `app/tendays_test.go:51`. | reuse `twoDays` |
| `thursday` (Cycle var) | `app/cycle_test.go:15` | c ? | Named for its Delivery day, unlike `friday`/`sunday`, which are named for their Slots. It has no end date. | |
| `heads` | `app/soft_test.go:42` | b | Owner-less: it is the Targets' column heads text. | `targetHeads` |
| `recordedSpans.open` | `app/spans_test.go:59` | b ? | An int read as a bool. It counts the request spans still open. | `openRequests` |
| `names(spans)` | `app/spans_test.go:486` | b | Owner-less. | `spanNames` |
| `get(t, h, path, header) http.Header` | `app/spans_test.go:496` | b ? | It returns only the response header, which the name doesn't say. | `responseHeader`? |
| `save(b)` | `app/busy_test.go:146` | b, c | Reads as an action. It returns the Language section's Save button locator. | `saveLanguageButton` |
| `TestAConfirmationShowsOnce`, `TestAConfirmationWaitsPastARedirect` | `app/count_test.go:235`, `:252` | a | `docs/design.md` calls this a floating **Notice**, as do `notice_test.go`'s tests. Also, `apptest`'s `IsConfirmed` (not this package) names the same thing "confirmed". | `TestANoticeShowsOnce`, `TestANoticeWaitsPastARedirect` |
| `TestTheUpcomingPlanPutsAPortionNotYetPreparedInASlot` | `app/carry_over_test.go:46` | a | "A Portion not yet prepared" is the glossary's **Planned Portion**. | `…PutsAPlannedPortionInASlot` |
| `TestACycleArrivedCantBeDropped`, `TestACycleArrivingWithNoPlanBecomesCurrentAndCanBePlanned`, `TestACycleArrivingWithoutAPlanDeliversNothing` | `app/cycle_test.go:151`, `app/arrival_test.go:178`, `app/put_away_test.go:161` | c | A Cycle doesn't arrive; its Delivery does (the doc comments say so). | `TestACycleWhoseDeliveryArrived…` |
| `TestTheStepRunAgainForTheSameMomentChangesNothing`, `TestALateStepPutsAwayTheGroceryListAsItStoodAtArrival` | `app/kitchen_test.go:89`, `app/put_away_test.go:177` | d, glossary | "The step" (bringing the kitchen up to now, ADR-0013/0021) has no glossary term. | |
| `TestAPrepSessionAfterACountThatRacedTheBeat`, `TestABeatFailingForOneUser…`, `TestABeatIsASpan…` | `app/plan_happens_test.go:96`, `app/kitchen_test.go:54`, `app/spans_test.go:334` | d, glossary | "Beat" (the scheduler's tick that brings every kitchen up to now) is used as a domain noun in ADRs and test names but has no glossary term. | |
| `TestNoLotIsNotFound` | `app/portions_test.go:472` | b | Reads as a double negative. It means a Portion Lot that isn't the User's, or isn't one at all, is a 404. | `TestAMissingPortionLotIsNotFound` |
| `…ALot…` test names (7: `TestPortionsShareALotOnlyWhenAlike`, `TestALotsMovements…` ×3, `TestBrowserOpensALotsMovementsInPlace`, `Test…MoreThanALotHolds` ×2) | `app/portions_test.go` | a ? | The glossary term is **Portion Lot**; "Lot" alone drops its owner. It is clear inside `portions_test.go`. | `…APortionLot…` |
| `TestBrowserOpensAnAssumedSlot` | `app/today_assumed_test.go:90` | c ? | Slots aren't assumed, Movements are: this is a Slot whose Movements Dandori assumed. The file name `today_assumed_test.go` uses the same adjective with no noun. | |
| file `soft_test.go`, file `drafts_test.go`, file `look_test.go`, file `type_test.go` | `internal/app/` | b | Files named by an adjective or owner-less term. `soft_test.go` covers soft misses / the Verdict on a Plan Proposal. `drafts_test.go` covers *Recipe* Drafts, next to `planner_drafts_test.go`. `look_test.go` and `type_test.go` are about typography and page chrome ("type" collides with Go's keyword). | `plan_proposal_verdict_test.go`, `recipe_drafts_test.go`, `typography_test.go`? |
| `described(next)` | `app/app.go:270` | b ? | Past-participle middleware, the same style as `named`/`recovered`. It records request attributes on the span and sets X-Trace-Id. | `describesSpan`? |

Not listed (they pass the rule): `idIn`/`idsIn` (the pattern says what the id is), `firstTurn`, `kitchenWith`/`kitchenIn`, `plannerOf`/`profileOf`, `onlySpan`'s `what`/`match`, `box`/`tapsBehind`'s `what`, `TestEachUserSeesOnlyTheirOwnRows` ("rows" in the row-level-security sense), and the `…OnForm` helpers.

Glossary feed: **Beat** and **the step** (bringing the kitchen up to now) need terms. **Verdict** is owner-less: `TestCheckPlanReportsAVerdictAndItsCallsRunOut` at `app/planning_test.go:419` uses it bare.

**Size**: about 25 files, all `internal/app/*_test.go` plus `app.go`. The changes are mechanical test-only renames with no cross-package callers, so it fits one agent session (~100K tokens). Split only if the Notice rename extends to `apptest.IsConfirmed`, which is many callers in another package: give that its own PR.


Swept every non-generated `.go` and `.templ` file in internal/web, internal/apptest, internal/auth, internal/devmode, internal/clock, internal/db, internal/httpx, internal/telemetry and cmd/. These packages hold little domain logic, so most hits are case b: a bare parameter or field, or a name with no noun.

## internal/web — 11 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `SideSheetBody(id) string` | `web/components.templ:1104` | c | Returns an element **id**, not a body. `SheetBody` (a component) uses it for AddSheet bodies too, so "SideSheet" is also wrong | `SheetBodyID` |
| `Data(s)` | `web/components.templ:98` | b | Generic `data`. It wraps `s` in private-use marks so a title sets it in the body face | `DataInTitle`? `MarkData`? |
| `titlePart` | `web/components.templ:105` | b ? | Generic `part`: a run of a title, data or not | `titleRun` |
| `SlotRow` / `SlotLine` params `at`, `portion` | `web/components.templ:263,271` | b | `at` is the Slot's time as text, and `portion` is the Portion's **name** string. Only the comment says so | `time`, `portionName` |
| `Amount(a, floor bool, unit)` / `AmountText` | `web/components.templ:377,397` | b | `floor` is a bool meaning "only a floor is known", which reads as a number | `isFloor` / `atLeast` |
| `addFace(c, chosen bool)` | `web/components.templ:978` | c | `chosen` is true when there are **other choices**, not when `c` is chosen | `others` / `severalChoices` |
| `RemoveStep(question, remove string, …)` | `web/components.templ:762` | b | `remove` is the button's label, but it reads as a verb or flag | `removeLabel` |
| `Refusal` (web) vs `httpx.Refusal` | `web/components.templ:849` | c | Same name, two things. web's is a refused **field** (ID, Label, Err), httpx's is the reason string on a span | `RefusedField` |
| `FieldInfo`, `FieldInfoCheck`, `FieldInfoMark`, `field_info.go`, param `info` | `web/components.templ:461-488`, `web/field_info.go` | b ? | Generic `info`. It is the tooltip text behind an information mark | `info` → `tooltip`; keep the type names? |
| `tab(t, current Tab, …)` | `web/layout.templ:210` | b ? | Bare `t` as a templ component parameter | `tab Tab` → rename the component `tabLink` |
| `ProblemMessage(problem, own)` | `web/messages.go:43` | b ? | `own` is the field's own wording map; only the comment says so | `fieldMessages` |

Not flagged: `Languages`/`Notices`/`Faro(next)` are middleware named for what they put on the request, which is acceptable. `DateTime(ctx, now, at)` is a generic formatter, so `at` is fine there.

**Size:** about 12 files. The only callers outside web are of `SideSheetBody` (4 files), `web.Data` (3) and `web.Refusal` (3); the rest are parameter or unexported renames inside components.templ plus `templ generate`. Fits one session.

## internal/apptest — 10 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `Ingredient`, `Portions`, `Recipe`, `Cycle`, `Targets`, `TimesOfDay`, `MealOut` | `apptest/scenario.go:221,260,434,528,554,578,638` | c | Each is a **form's typed values** (all strings) but is named for the domain thing. `apptest.Ingredient` shadows `domain.Ingredient`, and `Portions` isn't Portions at all | `IngredientForm`, `PortionsForm`, `RecipeForm`, `CycleForm`, `TargetsForm`, `TimesOfDayForm`, `MealOutForm` |
| `RecipeRow` | `apptest/scenario.go:426` | b | Generic `row`: one Ingredient line of the Recipe form | `RecipeFormIngredient` |
| `RecipeRow.Confirmed` | `apptest/scenario.go:429` | c ? | Means "the new Ingredient's fields were shown/sent", not a confirmation | `NewIngredient`? |
| `Recipe.Active`, `.Total` | `apptest/scenario.go:435` | b | Adjectives without a noun (minutes of active/total time) | `ActiveMinutes`, `TotalMinutes` |
| `Cycle.From`, `.To`, `.Ends` | `apptest/scenario.go:639` | b ? | Owner-less: From/To belong to the Delivery window, Ends to the Cycle | `DeliveryFrom`, `DeliveryTo`, `EndDate` |
| `Held` | `apptest/browser.go:113` | b | Adjective without a noun: the held requests to a path | `HeldRequests` |
| `Anchored(t, page, id)` | `apptest/link.go:12` | b | Adjective. It returns the text of the element with that id | `TextOfID` / `ElementText` |
| `EditForm`, `DeleteLink`, `editedID` | `apptest/form.go:179,187,204` | b, move | Owner-less: they only find an **Ingredient's** edit form, Delete link and id, yet sit in the generic form helpers | `IngredientEditForm`, `IngredientDeleteLink`, `editedIngredientID` |
| `Scenario.Rejects(note)` | `apptest/scenario.go:693` | b | Owner-less: it rejects the Plan Proposal | `RejectsPlanProposal` |
| `Scenario.StartsParse` | `apptest/scenario.go:503` | d ? | "Parse" stands for the Recipe-parsing Run, which has no glossary name (the glossary only says "parsed"). `PastesRecipe` is its sibling | `StartsPastingRecipe`? |

**Size:** the form-struct renames are wide. `apptest.Ingredient{` alone appears in 16 files, `Cycle{` in 11, `Targets`/`MealOut`/`TimesOfDay` in 10, and `StartsParse` in 6. That makes about 30 files of mostly mechanical test edits, at the edge of one session. Split it: PR 1 renames the seven form structs plus `RecipeRow` (gopls rename, about 25 files); PR 2 does the rest (`Held`, `Anchored`, the Ingredient helpers, `Rejects`, `StartsParse`), about 10 files.

## internal/auth — 5 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `saveUser(ctx, q, id, email, now)` | `auth/store.go:15` | b | Bare `id` (the User's id) | `userID` |
| `confirmPage(u *url.URL, …)` | `auth/web_views.templ:81` | b | Bare `u` is the magic link; only the comment says so | `link` |
| `Redeem(ctx, tokenHash, kind)` / `verify(…, kind)` | `auth/service.go`, `auth/store_supabase.go:107` | b ? | `kind` is the magic link's type (email/invite/signup) | `linkType` |
| `supabase.fetched` | `auth/store_supabase.go:39` | b | Adjective field: when the keys were last fetched | `keysFetchedAt` |
| `Handlers.ShowSent` | `auth/web_handlers.go:80` | b ? | Owner-less "Sent": the page saying the link was sent | `ShowLinkSent` |

**Size:** 4 files, all inside auth. Fits easily.

## internal/devmode — 8 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `Parse(raw, loc)` | `devmode/devmode.go:95` | b | Owner-less: it parses the dev time a driver gives | `ParseDevTime` |
| `Dev.Listening(base)` | `devmode/devmode.go:42` | b | Adjective method that actually sets the base URL and invites the users. `base` is bare too | `SetBaseURL(baseURL)` |
| `New(now, beat, users)` / `Dev.users` | `devmode/devmode.go:24,30` | b | `beat` is the beat **interval**, and `users` is the raw comma list of emails[:id] | `beatEvery`, `invites` |
| `sendLink(email, to, kind)` | `devmode/fakeauth.go:143` | c | `to` reads as the recipient (the comment even says "emails a link to `to`") but it is the redirect URL. The recipient is `email` | `redirectTo` |
| `invite(email, id)`, `InviteAs(email, id)` | `devmode/fakeauth.go:101,104` | b | Bare `id` = the User's id | `userID` |
| `fakeSession{email, id}` | `devmode/fakeauth.go:54` | b | Bare `id` = the session id | `sessionID` |
| `FakeAuth.users`, `.mail`, `.traced` | `devmode/fakeauth.go:41,46,47` | b | `users` is User ids by email. `mail` is links by email. `traced` is an adjective for the traceparent headers seen | `userIDs`, `linksByEmail`, `traceparents` |
| `recipe(name, slots, rows, steps)` | `devmode/seed.go:36` | b | Generic `rows`: a flat list of Ingredient name/quantity pairs | `ingredientQuantities` |

**Size:** 4 files (devmode plus 1 caller each for `Parse`/`Listening` in cmd and apptest). Fits one session.

## internal/clock — 1 candidate

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `Every(ctx, d, beat func(at time.Time))`, `manualBeat.d` | `clock/clock.go:21,50` | b ? | Bare `d` (the interval) and bare `at` (the multiple passed) on an interface method and a field | `interval`, `beat func(multiple time.Time)` |

**Size:** 1 file plus 5 implementers/callers. Parameter-only, so it fits trivially.

## internal/db — 0 candidates

`WithUser`, `UserID`, `AsUser`, `UserIDs`, `Querier`, `Open(url)` all read as what they are.

**Size:** none.

## internal/httpx — 2 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `Secure(r)` | `httpx/httpx.go` | b | Adjective with no noun: whether the request came over https | `IsHTTPS` |
| `Refusal` | `httpx/httpx.go` | c | Collides with `web.Refusal` (see web). This one is the **reason** a request was refused, for a span | `RefusalReason`? (or rename only the web one) |

**Size:** `Secure` touches 3 files. Renaming `Refusal` here would touch every feature's handler constants, so prefer renaming the web one. Fits one session.

## internal/telemetry — 2 candidates

| Name | Where | Case | Why | Suggested |
|---|---|---|---|---|
| `AcceptHeader` | `telemetry/telemetry.go:69` | c | The attribute is the **Accept-Language** header, not Accept | `AcceptLanguage` |
| `Telemetry.Spans`, `.Logs` | `telemetry/telemetry.go:32,34` | c ? | They hold the providers that make spans and loggers, not spans or logs | `TracerProvider`, `LoggerProvider`? |

**Size:** 3 files (telemetry, app.go, cmd/main.go). Fits one session.

## cmd — 0 candidates

`run`, `serve`, `healthcheck`, `handler(next, devMode)`, `baseURL` and `envOr` are fine. `at` in `run` is a short local.

**Size:** none (it only follows the devmode/telemetry renames).

## Notes

- **glossary (d?)**: the floating **Notice** (`web.WithNotice`, `FragmentWithNotice`, `Answer.Notice`, apptest `Notices`/`IsConfirmed`) is capitalised as a term all through comments, but it has no glossary entry. It is UI, so it may belong in docs/design.md instead.
- **move**: apptest's `EditForm`/`DeleteLink`/`editedID` are Ingredient-only helpers sitting in the generic form.go.
