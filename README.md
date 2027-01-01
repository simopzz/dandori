<h1 align="center">
  <img src="assets/banner.svg" alt="Dandori 段取り" width="100%">
</h1>

Dandori plans your week of meals around one grocery run. Every day it tells you what to eat, what to cook and when to start, and when something changes, it replans.

**[Try the demo](https://demo.dandori.simopzz.com)** · **[See the tour](https://dandori.simopzz.com)**

Registrations are closed, but the demo is open to anyone. To ask for an invite, get in touch at [simopzz.dev](https://simopzz.dev).

<a href="https://dandori.simopzz.com">
  <img src="assets/today.webp" width="100%" alt="Dandori's Today page on a desktop and a phone, at 12:30 pm: lunch now is red lentil soup, above a strip of the day's meals and their times. Dinner is salmon with potatoes and peas at 7:30 pm, start at 6:55 pm.">
</a>

## What it does

- **It plans the week around one grocery run.** You get a plan for every meal, and one list of what to buy for it.
- **You cook once and eat several times.** Wednesday's soup comes back for Friday's lunch, and Wednesday's salmon for Saturday's.
- **Today tells you what to do.** Dinner is at 7:30, so start the salmon at 6:55, and take tomorrow's lunch out of the freezer tonight. Dandori assumes the day goes to plan, so you only correct what didn't.
- **It adapts when plans change.** Say you're eating out on Friday, and Dandori suggests how to use the food that was planned: Friday's chilli moves to Saturday, and a lasagne from the freezer covers Thursday's lunch.

Claude drafts the plan and Dandori's own code checks it, but your plan stays as it is until you approve the new one, and Dandori never buys anything.

## How it's built

Dandori is written in Go, with templ and htmx for the pages, PostgreSQL (on Supabase) for the data and Claude as the AI model.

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

## Read more

*Dandori* (段取り) means arranging a task so it runs smoothly. What Dandori is for and where it's going is in [vision.md](vision.md), its terms are in [GLOSSARY.md](GLOSSARY.md), and its design decisions are in [docs/adr](docs/adr).

The code is public to read; it has no open-source license.
