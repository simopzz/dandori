<h1 align="center">
  <img src="assets/banner.svg" alt="Dandori 段取り" width="100%">
</h1>

*Dandori* (段取り) is the Japanese art of arranging a task so it runs smoothly. This is a meal-planning co-pilot for a few invited Users, each one person cooking for themselves: it plans batch-cooked meals, tracks what is in the kitchen, adapts when the schedule changes, and fills an online supermarket cart.

## Idea

- **Cook once, eat three times.** A dinner yields three portions: one eaten now, one as lunch two days later, one for the freezer.
- **Plan per delivery.** Planning covers one grocery delivery at a time (a Cycle), to keep delivery costs down.
- **Today tells you what to do.** What to eat next, when to start cooking, what to thaw tonight. What Dandori assumed happened is there to correct.
- **The agent proposes, you approve.** Changes to the plan, such as a meal out, only take effect once you accept them, and every agent run has a live trace of its steps.
- **Nothing is bought for you.** There is no checkout.

What it's for and where it's going is in [vision.md](vision.md); the terminology is in [GLOSSARY.md](GLOSSARY.md) and design decisions are in [docs/adr](docs/adr).

## Status

Milestone M1 is done: one real Cycle, from Ingredients, the Kitchen Ledger and Recipes through planning and the Grocery List to the Plan over time and Deviations. Invited Users sign in at [dandori.simopzz.com](https://dandori.simopzz.com), deployed on every merge to `main`. Next is M2: Cart Fill through a browser extension, and the Kitchen Check before planning. This is the second codebase (see [ADR-0014](docs/adr/0014-v2-is-a-new-codebase.md)); the first is kept at the tag `v1`.

## Stack

Go, [templ](https://templ.guide) and htmx, PostgreSQL with pgvector (on Supabase), and Claude.

## How it's built

<p align="center">
  <img src="assets/how-its-built.svg" width="680" alt="One Plan, in six steps. The User asks: “Plan the week’s meals.” Claude drafts: chilli for Friday’s lunch. Dandori checks: it isn’t cooked until dinner. Claude fixes: soup on Friday, chilli on Sunday. The User approves: only now does the Plan change. The kitchen follows: on Friday, beans out, chilli in.">
</p>

**The model proposes, code checks.** Claude drafts the Plan. Dandori's own code adds up each day's nutrition and lists the hard rules the draft breaks, such as a Portion eaten before it is cooked or a Recipe that needs an oven the User doesn't have. A draft that breaks one goes back to Claude, and is never offered to the User as a Plan Proposal; after three such submissions the Run fails. Targets, such as protein a day, are different: Dandori aims at them, shows a miss, and lets the User decide. In the public demo a script stands in for the AI model; the checks are the real ones.

**The agent loop is written by hand.** There is no agent framework: a short loop calls the model, runs the tools it asks for and hands back the results. Each of those goes into the Run's Trace, stored and streamed to the page as it happens, so a Run can be watched live and read again afterwards, including one that failed.

**The kitchen is a ledger.** Dandori never stores "450 g of yogurt" as a number to overwrite. It stores every change, with its time, its cause and whether the User reported it or Dandori assumed it, and adds them up. A correction is one more change, and the database role that acts for a User can't edit or delete an old one. So "why does the fridge hold 450 g?" always has an answer.

**Prompt changes are measured.** An eval has the real model plan the same kitchens several times, then scores the Plans on nutrition, food groups, cooking time and what the Run cost. A model from another AI company judges what code can't, such as whether the meals are appealing. The report gives each score as a range over those Runs, because the same prompt can give a different Plan each time.

## Running it

Tools are managed with [mise](https://mise.jdx.dev).

```sh
cp .env.example .env   # set the Supabase URL and key, and ANTHROPIC_API_KEY if needed
mise run dev           # serves on http://127.0.0.1:8080
```

`mise run dev` starts a local Postgres in Docker (`mise run devdb`) and runs the app against it, never against `DANDORI_DATABASE_URL`, so a branch's migrations stay off production. Its data is kept between runs; `sudo docker rm -f dandori-devdb && sudo docker volume rm dandori-devdb` starts it over. Signing in still goes through the real Supabase Auth.

Other tasks: `mise run build`, `mise run lint`, and `mise run testdb` followed by `mise run test` for the full suite (the tests need a disposable Postgres, started with Docker).
