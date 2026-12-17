# The planning eval

`mise run eval-planning` plans the same kitchens several times with the real model and scores the Plans, so a change to the planner's prompt or model is judged by numbers, not by eye (#646). It spends real money on Anthropic, OpenAI and TypeSafe, so `mise run check` never runs it: it is `TestEvalPlanning` in `internal/app/eval/planning_test.go`, behind the `eval` build tag. It needs the test database (`mise run testdb`).

For each fixture in `.eval/`, it starts the app in-process as the Seam-1 tests do, with the real Anthropic client in place of the fake model. It loads the fixture for a new User, opens a fixed Cycle, plans it from its first Slot, and approves the Plan Proposal, which turns its Recipe Drafts into Recipes. It does this `EVAL_RUNS` times, all in parallel. The fixture goes in, and the approved Plan comes out, through SQL (`h.Exec`, `h.Scan`): no page imports a User or shows what a Portion holds. `scorePlate`, which turns the Plan into the food-group measures, has no build tag, so `mise run check` tests it for free. Every Run plans the same 40 Slots, Sun 1 to Tue 10 November 2026: the Delivery comes Saturday 31 October, 10 to 11pm, after any dinner.

## Settings

- `EVAL_RUNS`: Runs per fixture, default 3. Three show only large effects: where two reports' ranges overlap, read the measure as unchanged.
- `EVAL_MODEL`: the planner's model, default production's (`runs.DefaultModel`). Its cost comes from `claudePrices` in `planning_test.go`. A model missing from it costs NaN, so add its prices there.
- `EVAL_EFFORT`: the effort every model request is sent at (`low`, `medium`, `high`, `xhigh`, `max`), default the planner's own (`planEffort`). The report names it.
- `EVAL_JUDGE_MODEL`: the OpenAI model that judges each Plan, default `gpt-6.3-astra`. It is outside Claude's family, so no Claude planner is judged by its own.
- `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `TYPESAFE_API_KEY` in `.env`. The eval stops before planning when any of them is missing.

## Fixtures

`.eval/`, which git ignores, holds two fixtures. They are a real User's data, so they never leave the machine:

- `realistic.json`: a realistic User, exported once from a database.
- `empty.json`: a new User, with Targets, appliances and a Language only, and an empty Planning Brief.

The eval skips a fixture that is missing. Each fixture is a JSON object of rows, each row the object `to_jsonb` makes of it, without `user_id`:

- `profile`: the `profile` row, with the Targets, exclusions, allergies, appliances, Slot times, Language and Planning Brief. A column it leaves out keeps the value a User has on signing up.
- `ingredients`, `recipes`, `recipe_ingredients`: the rows of the Ingredients and the Recipe Library, each with its id, which the eval keeps.

No Stock Items, past Cycles or Planning Notes, so every Run starts from the same blank kitchen.

Export the realistic User with `psql`, naming them by email (`DANDORI_DATABASE_URL` is production's in `.env`; the command only reads):

```sh
mkdir -p .eval
psql "$DANDORI_DATABASE_URL" -XAt -v email='them@example.com' > .eval/realistic.json <<'SQL'
WITH u AS (SELECT id FROM "user" WHERE email = :'email')
SELECT jsonb_pretty(jsonb_build_object(
  'profile', (SELECT to_jsonb(p) - 'user_id' FROM profile p, u WHERE p.user_id = u.id),
  'ingredients', (SELECT coalesce(jsonb_agg(to_jsonb(i) - 'user_id' ORDER BY i.id), '[]') FROM ingredient i, u WHERE i.user_id = u.id),
  'recipes', (SELECT coalesce(jsonb_agg(to_jsonb(r) - 'user_id' ORDER BY r.id), '[]') FROM recipe r, u WHERE r.user_id = u.id),
  'recipe_ingredients', (SELECT coalesce(jsonb_agg(to_jsonb(ri) - 'user_id' ORDER BY ri.recipe_id, ri.position), '[]') FROM recipe_ingredient ri, u WHERE ri.user_id = u.id)
));
SQL
```

Write the empty User by hand:

```json
{
  "profile": {
    "language": "en",
    "target_kcal": 2000, "target_protein": 100, "target_fibre": 30, "target_sugar": 50,
    "appliances": {"hob": "", "oven": "", "microwave": ""}
  }
}
```

A fixture exported before a migration that changes these tables may need the same change made to its JSON.

## The report

Each eval run writes `.eval/report-<time>.md` and `.json`, and the task prints the markdown's path. For each fixture, every measure appears as its range over the Runs, then its mean:

- **Food groups**, over the lunches and dinners eaten, once for each Portion eaten:
  - legume, fish, red-meat, processed-meat and egg meals per 7 days. A meal counts for a group when its Portion holds at least 30 g of it.
  - the vegetable share of the plate by grams, and the whole-grain share of grains.

  A ml counts as a gram and a piece as 50 g. Jev (TypeSafe, `jev-1.16.0`) tags each Ingredient with one food group, in one request per eval run of one Choice per Ingredient name. The appendix lists every tag with Jev's probability, so a wrong tag shows.
- **The judge**: one call per Plan to the OpenAI model, which scores `rubric` in `judges_test.go` from 1 to 5 as absolute scores: everyday supermarket Ingredients, easy breakfasts, appeal, and balance of the plate. It sees only the Plan, never which model or prompt made it. Its reasons follow each fixture's table.
- **Regression guards**: whether the Run failed, each Target and soft rule the Plan Verdict reports as missed (`miss: <rule> <target>`), the Plan's daily mean of each Target (kcal, protein, fibre, sugar), Recipes drafted, active minutes a day, and the Run's cost in dollars.

Keep a baseline report of the current prompt in `.eval/`, then compare the report after a change with it.
