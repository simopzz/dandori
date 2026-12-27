# Dev mode: the app on a manual clock

`DANDORI_DEV_NOW` runs the dev server on a manual clock at that time, with a fake Supabase Auth and the `/_test/` routes a driver needs (ADR-0022). Reach a state that depends on the date by jumping the clock, not by editing the dev database.

For a kitchen with weeks of history, a cast of Users at every stage, rather than one empty, `DANDORI_DEV_SEED=story` seeds the dev server: `seed.md`.

## Starting it

```
DANDORI_DEV_NOW=2026-11-25T08:00 DANDORI_DEV_USERS=ada@example.com mise run dev
```

- **The time**: an RFC 3339 time (`2026-11-25T08:00:00+01:00`) or a local one (`2026-11-25T08:00`), read in the installation's zone (`DANDORI_TIMEZONE`, Europe/Rome) when it carries none.
- **The users**: `DANDORI_DEV_USERS` is a comma list of `email` or `email:<uuid>`. The uuid pins the User: the session is then that User of the dev database, with the data built under real Supabase. Without it the email gets a fresh User with an empty kitchen: `POST /_test/seed` fills it.
- **The auth**: the fake Supabase Auth replaces the real one, so `DANDORI_SUPABASE_URL` and `DANDORI_SUPABASE_PUBLISHABLE_KEY` are not needed, and the app's auth code is untouched.
- **The model**: `DANDORI_LLM=claude` (as `.env` has it) asks Claude; otherwise the rule-based model (`internal/agent/rulellm`) answers every Run at no cost, repairing the Plan there is or planning from the library in about 15 seconds. After a rejection its Plan differs from the rejected one; the upcoming Cycle's then, and one asked for changes, has a ready-made Recipe (`readyMadeRecipes`) unless the User has it or excludes a food in it. Claude's planning Run takes a minute and several turns: watch it on `/runs/<id>`. The server logs `msg="a Run ended" run=<id> status=<status>` as one ends, so with its output sent to a file, `until grep -q 'a Run ended" run=<id> ' <file>; do sleep 2; done` waits for it.
- **Resuming**: `DANDORI_DEV_KEEP=1` keeps `dandori_travel_<port>` as the last run left it, to restart on a rebuilt app with the same Users and kitchens. Each email in `DANDORI_DEV_USERS` signs in as the User it already is there. Give `DANDORI_DEV_NOW` the time the run had reached, or later: the script prints how far its kitchens are up to. Never restart by starting `./cmd/dandori` yourself: `mise exec` loads `.env`, whose `DANDORI_DATABASE_URL` is production.
- **The database**: `dandori_travel_<port>` on the dev server, dropped and made again each start, so every traveled run starts empty and leaves the dev database as it was. A pinned User runs on the dev database itself: a traveled run writes Movements and Runs of the fake future into it, so back it up first and restore it when the session is over (`browser-tools.md` has the `pg_dump` and `pg_restore` commands).

## Demo mode

`DANDORI_DEMO_KITCHENS=4 mise run dev` runs the public demo (`internal/demo`) instead, on a database of its own made afresh each start: it plays the story's regular User once per Demo Kitchen, half in each Language, and logs `msg="the demo is ready"`; until then every page says the demo is starting. `/` offers a button per Language ("Try it in English", "Provala in italiano"), which lends a kitchen in it and lands on Today. One address holds at most 2 at a time, or `DANDORI_DEMO_KITCHENS_PER_ADDRESS`: every browser on this machine is one address, unless it sends an `X-Forwarded-For` of its own. It wipes its database whenever it starts, and past `DANDORI_DEMO_MAX_DATABASE_MB` (default 1024) it stops, for Compose to start it again on the server (ADR-0026); here it just ends. The rule-based model answers its Runs, whatever `DANDORI_LLM` `.env` sets (ADR-0025). Its pages say a script stands in for the AI model (`web.RulesAnswer` is how a page knows, and `web.InDemo` that it is the demo), the paste form reads only its ready example (`pasteExamples` in `internal/recipes`), one at a time, and no response is indexed or loads Faro. A guide on every page of a lent kitchen walks through Friday's Meal Out (`internal/demo/guide.go`): `web_guide.js` tells its step from the elements the pages mark (`web.GuideMark`) and keeps it in a cookie, and `TestTheDemosStoryCanBeFollowedAndPutBack` fails when a change breaks the story. It serves none of the routes below, no dev panel and no sign-in page, and refuses `DANDORI_DEV_*`, `DANDORI_LLM=claude`, Claude's key and Supabase's beside it.

## The routes under /_test/

| Route | What it does |
|---|---|
| `POST /_test/clock` | Moves the clock: `now=<RFC 3339>`. Answers 204 when the beat is done; with `beat=false`, moves it without beating. |
| `POST /_test/seed` | Gives the signed-in User a kitchen ready to plan, through the app's own forms: Targets, appliances, five Ingredients with rice and oats counted, two Recipes. Answers 204; 409 before a Language is chosen; 422 naming the post the app refused, such as a second seed. |
| `POST /_test/as` | Signs the browser in as the invited User posted as `email`, through the app's own sign-in, and redirects to Today. 404 for an email never invited. |
| `GET /_test/mail?email=<email>` | The fake mailbox: a JSON array of the links sent to that email, oldest first. The last one is the newest. |
| `/_test/supabase/auth/v1/...` | The fake Supabase Auth the app itself signs Users in through. |

They are mounted only when `DANDORI_DEV_NOW` is set: production has none.

## The dev panel

Every full page of the dev server carries a small window, the dev panel: it shows the clock, signs in as any invited User (`POST /_test/as`) and moves the clock forward an hour, to the next 8:00, a day, or to a time chosen (`POST /_test/clock`). Drag it by its bar; it stays where it is left, folded or not, from page to page. It carries `hx-ignore`, and a page's fragments and streams don't carry it. A driver that screenshots a page hides it first: `document.getElementById("dev-panel")?.remove()`.

## Signing in

The fake Auth emails magic links to invited Users only, into the fake mailbox.

1. `/sign-in`, the email, "Email me a sign-in link".
2. Fetch the mailbox and open its last link: `fetch('/_test/mail?email=ada@example.com')` from the page, same origin, then navigate to the link. It leads to `/auth/confirm`, whose button "Sign in to Dandori" signs you in.
3. The first sign-in lands on the Language choice; later ones land on Today.

The mailbox's links lead to the app as the mailbox was reached, so a browser on `localhost` gets a `localhost` link and keeps its session cookie on that host.

When the sign-in pages aren't what you are testing, one `browser_evaluate` from any page of the dev server signs a fresh User in, chooses English and seeds the kitchen, leaving the tab signed in:

```js
async () => {
  const email = "ada@example.com";
  const post = (path, fields) => fetch(path, {method: "POST", body: new URLSearchParams(fields)});
  await post("/sign-in", {email});
  const link = new URL((await (await fetch(`/_test/mail?email=${encodeURIComponent(email)}`)).json()).at(-1));
  await post("/auth/confirm", {token_hash: link.searchParams.get("token_hash"), type: link.searchParams.get("type")});
  const language = await post("/language", {language: "en"});
  const seed = await post("/_test/seed", {});
  return {landed: new URL(language.url).pathname, seed: seed.status}; // {landed: "/", seed: 204}
}
```

## Moving time

```
curl -X POST --data-urlencode "now=2026-12-01T10:00:00+01:00" http://127.0.0.1:8080/_test/clock
```

- **Encode the form value**: a `+` in the offset becomes a space in a form body and the switch answers 400. Use `Z` (`2026-12-01T09:00:00Z`) or `--data-urlencode`.
- **The clock stands still between jumps**, and each jump past a multiple of five minutes fires the scheduler's beat once, with the latest. The POST answers when the beat is done, so a jump that crosses a Delivery's arrival has already written its Movements.
- **`beat=false` leaves the step to the next request**: the clock moves and the beat it passed is skipped, so opening a page is what brings the kitchen up to now, as when the scheduler is late. The next beat is at the next multiple.
- **The app's ledger never moves back**: `kitchen.up_to` only moves forward, so a jump backwards leaves the kitchen ahead of the clock. Jump forward.
- **The app's days and Slots follow the clock**: Today shows the day, the Slot now or next, the later ones a click away, and "Kitchen up to date as of <time>".

## What the app does when the clock jumps

- **A Delivery arrives** when the clock passes the end of its window: the Cycle page goes from "Tentative" to "Delivered on <day>", and Today shows "Put the Delivery away" with its lines until the end of the day after it. Its Movements are dated at its arrival, or at the latest Movement's time if that is later, so a Prep Session after it uses what it brought.
- **A Delivery that was never marked ordered still arrives**: the beat does not look at the ordered state. Don't read that as the rule.
- **"Order the next Delivery"** shows while the Delivery is tentative, **"Open the next Cycle"** from three days before the current Cycle's end.
- **The Plan happens at its Slots' times**: once the clock passes a Slot, its Prep Session has used up its Ingredients' Stock Items and prepared its Portions where the Plan keeps them, and the Portion filling it is eaten. Each Movement is dated at its Slot's time, or at the latest Movement's if that is later, so a traveled Kitchen page shows them in the fake future. Frozen stock is not thawed yet: a Prep Session uses only what is outside the freezer, plus freezer stock of an Ingredient marked Use from frozen.

## Setting a kitchen up

`await fetch("/_test/seed", {method: "POST"})` from a signed-in page gives a kitchen ready to plan: open a Cycle and plan it. For anything else, the pages' endpoints take the same posts as their forms, so from the page:

```js
const added = await fetch("/ingredients", {method: "POST", body: new URLSearchParams({name: "rice", unit: "g", usual: "pantry", kcal: "130", protein: "2.7", carbs: "28", fat: "0.3", counting: "1"})});
const id = new URL(added.url).searchParams.get("ingredient"); // counting=1 lands on its Count
await fetch("/kitchen/count", {method: "POST", body: new URLSearchParams({ingredient: id, location: "pantry", stated: "500"})});
```

The forms' ids are the scenario helpers' in `internal/apptest/scenario.go`, with their fields: `profile-targets`, `ingredient-add`, `recipe-form` (an Ingredient row is `ing_name_<i>` and `ing_quantity_<i>`), `open-cycle`, `plan-cycle`.

Drive the form when the form is what you are testing; post when you are only setting up.

**Dates**: a non-Italian Language writes them `mm/dd/yyyy` (`11/02/2026` is 2 November). The form refuses the other order with "Type a date, like 11/02/2026".
