<!-- Generated from internal/story/states.go by mise run seed-doc: edit there, not here. -->

# The dev seed: a cast with weeks of history

`DANDORI_DEV_SEED=story` starts the dev server with a fixed cast of Users, each at a different place in their use of Dandori, played through the app's own forms, clock jumps and planning Runs. The story is static: the same pages, ids included, on every run, so screenshots compare across branches. Dev mode itself is `dev-mode.md`.

## Starting it

```
DANDORI_DEV_SEED=story mise run dev
```

- **The clock**: the story starts on 2026-10-12 08:00 and leaves the clock at its "now", **Wednesday 25 November 2026, 12:30** (lunch is now, dinner later), where the server then stands. `DANDORI_DEV_NOW` isn't needed, and is refused beside the seed.
- **When it is ready**: the server serves while it seeds, in a few seconds, and logs `msg="the dev story is seeded"`. Wait for that line before opening a page.
- **The users**: the cast is invited by the seed. `DANDORI_DEV_USERS` still invites more Users, with empty kitchens.
- **The model**: the rule-based model answers the story's planning Runs; any other Run asks the configured model (`DANDORI_LLM`), so planning works after seeding, for a User with nothing pending.
- **Resuming**: `DANDORI_DEV_SEED=story DANDORI_DEV_KEEP=1 mise run dev` restarts on a rebuilt app without seeding again, the clock where the kitchens are up to. The stress User's Run left going fails at the restart.
- **What a visit changes**: opening Today moves its "Since you last looked"; any form posted changes the story's state for the rest of the run.

## Signing in

In a browser, the dev panel at the corner of every page signs in as any User of the cast: choose them and Switch. A driver signs in as `dev-mode.md` tells: the sign-in page, then the last link of `/_test/mail?email=<email>`. Every User but the one never signed in lands on Today.

## The screenshot tour

`mise run tour`, against the seeded server just started, screenshots every entry of the states table below as its User, at desktop (1280px) and phone (390px) width, in a headless Chromium: `mise run browsers` installs it. It writes `.tour/`, which git ignores: the screenshots, named by number, User, page and width, and `index.html`, which groups them by page to compare across Users, each with the state the table says, and lists first every entry that didn't show it. An entry shows its state when the text to look for is visible: one inside a closed fold doesn't count. An entry with no text to look for is marked not checked, to judge by eye. The tour refuses a server whose clock isn't the story's "now", and fails, after writing everything, when an entry didn't show its state.

It changes nothing it doesn't have to: it signs in through `/_test/as` without opening Today, posts no form, and loads each page once, the phone width replaying what the desktop width got. Opening Today still moves "Since you last looked", so a second tour of the same run sees Today a visit later: restart the seed before it. `-url` points it at another server (`mise run tour -- -url http://127.0.0.1:8081`), `-out` at another folder.

## The landing page's pictures

`mise run shots` retakes every picture the landing page and the README show, in about 20 seconds: both Languages, desktop and phone widths, into `internal/web/static/landing/`, and the README's still into `assets/today.webp`. It starts a freshly seeded server of its own on port 8097 and stops it after, so no server need be up and yours can stay. No Run asks a paid model.

- **Commit first**: it refuses a checkout with changes, as `manifest.json` beside the pictures names the commit they were taken from, and its date. Then commit the pictures.
- **To try a change**: `mise run shots -- -trial <folder>` works on any checkout, writes to that folder with no manifest, and writes the pictures that fail too.
- **When it fails**: it names each picture and the words the page says of it that the picture doesn't show, or shows and mustn't, and writes nothing. Change the page's words or the story, and `shots` in `scripts/shots/shots.go`, which holds the crops and the words.

## The landing page's video

`mise run video` records the video, silent and captioned in English, in about two minutes: a dinner out changes the regular User's week, in the shots of `storyboard` in `scripts/video/storyboard.go`. It writes `.video/dandori-<short hash>-desktop.mp4` and `-phone.mp4`, which git ignores, for the owner to watch. It starts two freshly seeded servers of its own, on ports 8097 and 8087, so `mise run shots` can't run beside it. It needs `ffmpeg`, and no Run asks a paid model.

- **Commit first**: it refuses a checkout with changes, as the files' names and `manifest.json`, beside the pictures, carry the commit. Then commit the manifest.
- **To try a change**: `mise run video -- -trial <folder>` works on any checkout and leaves the manifest as it is.
- **When it fails**: it names the shot and the words its screen doesn't show, and writes nothing. Change the shot's caption and words, or the story.
- **What the recording adds**: the band with the time and the caption, the pointer and the close-ups are on a page of the command's own around pictures of the app's (`scripts/video/stage.go`). `scripts/video/camera.go` takes those pictures first, so a slow drawing can't miss a Run.
- **When a caption changes**: the landing page tells the same story as text, in both Languages (`internal/landing/messages.go`). `TestTheLandingPageHasTheCaptionsWithTheirTimes` fails until its English matches.

To put a new recording on the landing page:

1. Commit the manifest. The owner watches both files.
2. The owner runs `mise run upload-video` (`scripts/video/upload.sh`), on the machine that recorded them: the key, `R2_` in `.env`, is there only, never in CI or on the server. It sends the files of the manifest's recording to `https://media.dandori.simopzz.com/` and prints each address. It refuses a checkout with changes, and leaves a file already in the bucket as it is, saying so: a page rolled back, or an old link, still plays it.
3. Set `videoCommit` in `internal/landing/landing.go` to the recording's short hash, and open both addresses before merging.

Both commands take their server, clock and sign-in from `scripts/devserver`, for another that plays the story to use.

## The cast

| User | Language | At "now" |
|---|---|---|
| `regular@example.com` | English | About 6 weeks of use: 3 past Cycles, the current one half-way, the next one with a pending Plan Proposal. |
| `italiano@example.com` | Italian | The regular User's story in Italian. |
| `delivered@example.com` | English | Their first Delivery arrived yesterday evening: Today shows "Put the Delivery away". |
| `ready@example.com` | English | A kitchen ready to plan, as /_test/seed gives, and no Cycle. |
| `chosen@example.com` | English | Has chosen a Language and done nothing else. |
| `invited@example.com` | not chosen | Invited, never signed in: signing in leads to the Language choice. |
| `stress@example.com` | English | Everything at its longest: 8 rejections, 2 Replaced Plan Proposals, a day of Deviations, 60 Ingredients, 15 Runs. |
| `recounted@example.com` | English | Their current Cycle half-way; counting down a Portion its Plan still needs replaced the upcoming Cycle's Plan Proposal, and planning it again failed. |
| `notes@example.com` | English | Two Cycles, each Plan approved after 8 rejections with a Planning Note; a Meal Out logged ahead on the current one. |
| `modificato@example.com` | Italian | A first Cycle planned in Italian, and a pending Plan Proposal changing its Plan around a Meal Out. |
| `friday@example.com` | English | The regular User's story, then Friday's dinner logged as a Meal Out and the demo's script's Plan Proposal around it pending: the landing page's Wednesday. |
| `venerdi@example.com` | Italian | The Italian User's story, then the same. |

## The states

Each page and sheet the screenshot tour visits, as its User sees it at "now". A path ending in `/sheet` is a sheet's body, as htmx loads it over the page and any sheet named beside it, which the tour opens it from, a link at a time. A page with a button named beside it is shown with the sheet that button opens, which the page already holds. An issue that adds a page, a sheet or a new state of one adds it to the story and to this table (`internal/story/states.go`).

### `regular@example.com`

| Page | Shows |
|---|---|
| `/` | Today at lunch, which is now; dinner later. Tuesday's breakfast logged not prepared; reported changes await a Plan Proposal; the upcoming Cycle's Plan Proposal waits. |
| `/plan` | The current Cycle half-way: delivered on Sunday and planned from its lunch, so Sunday's figures are soft and not judged; a Meal Out on Monday's dinner, Tuesday's breakfast skipped and not prepared, Thursday's lunch and Saturday's dinner a dash with nothing planned; a flame on each Slot that cooks; the chicken with rice of Sunday's lunch, Sunday's dinner and Monday's lunch eaten back to back, a repeat icon in each cell's marks; Misses in the grid, Portion Lots left unused. |
| `/plan/cycles/13?day=2026-11-23` | Monday open in the day panel: its dinner a Meal Out. |
| `/plan/cycles/13?day=2026-11-24` | Tuesday open in the day panel: its breakfast's Prep Session not prepared. |
| `/plan/cycles/13/grocery-list` | The current Cycle's Grocery List, ordered and delivered. |
| `/plan/cycles/20` | The upcoming Cycle, its Delivery tentative, with a pending Plan Proposal: Approve, Reject…. |
| `/plan/cycles/20/grocery-list` | The upcoming Cycle's Grocery List, to mark ordered. |
| `/plan/slots/2026-11-23/dinner/deviation` | Monday's dinner, its Meal Out logged ahead. |
| `/plan/slots/2026-11-25/lunch/deviation/sheet?from=today`, over `/` | The sheet reporting a change to the lunch just eaten, opened from Today: what was assumed there, used apart from its Portions. |
| `/plan/slots/2026-11-26/dinner/deviation/sheet`, over `/plan/cycles/13?day=2026-11-26` | The sheet reporting a change to Thursday's dinner, still to come. |
| `/plan/prep-sessions/310/sheet?from=today`, over `/` | The sheet of the lunch being prepared, opened from Today: its Ingredients scaled to the Plan, its steps as written. |
| `/plan/prep-sessions/310/sheet`, over `/plan/cycles/13?day=2026-11-25` | The same sheet, opened from Wednesday's row in the day panel. |
| `/plan/prep-sessions/305/not-prepared` | Tuesday's breakfast, logged not prepared. |
| `/kitchen` | Pantry, fridge and freezer: Stock Items, some counted, and Portion Lots in the freezer. |
| `/kitchen/movements?ingredient=6&location=fridge` | Chicken in the fridge: Counted, Moved to the freezer, Thawed, Delivered, Used up. |
| `/kitchen/movements?ingredient=6&location=freezer` | Chicken in the freezer: moved in, thawed out. |
| `/kitchen/count?ingredient=10&location=pantry` | The Count of the rice in the pantry. |
| `/kitchen/move/sheet?ingredient=6&location=freezer`, over `/kitchen` and `/kitchen/movements/sheet?ingredient=6&location=freezer` | The sheet moving chicken out of the freezer. |
| `/kitchen/move/sheet?ingredient=6&location=freezer`, over `/kitchen/movements?ingredient=6&location=freezer` | The sheet moving chicken out of the freezer, opened over its Movements as a page of their own. |
| `/kitchen/portions` | Add Portions. |
| `/kitchen/discards/17` | The Portion of lasagne discarded this morning. |
| `/ingredients` | 25 Ingredients: three Staples, frozen peas used from frozen. |
| `/ingredients/6` | The chicken breast, editable. |
| `/recipes` | The Recipe Library: 10 Recipes, and a pasted Recipe Draft pending. |
| `/recipes?ingredient=10` | The Recipe Library filtered by the basmati rice: the two Recipes listing it, under its chip. |
| `/recipes/3` | A Recipe of the Library. |
| `/recipes/3/edit` | Editing it. |
| `/recipe-drafts/1` | The pasted Recipe Draft, pending: its new Ingredients to confirm. |
| `/recipes/paste` | Pasting a recipe. |
| `/runs` | Every Run: planning Runs and parses, one failed. |
| `/runs/1` | The planning Run of the first Cycle, four weeks ago: what the model thought, folded, before its first tool call. |
| `/runs/17` | The planning Run whose Plan Proposal was rejected with a Planning Note. |
| `/runs/9` | A parse that failed, the model unreachable. |
| `/runs/36` | The parse of the pasted Recipe Draft, offered at the end of its conversation. |
| `/runs/40` | The planning Run of the upcoming Cycle's pending Plan Proposal, offered at the end of its conversation. |
| `/profile` | Every form filled: Targets, appliances, foods, the Meal Out estimate, Slot times, the Planning Brief. |

### `italiano@example.com`

| Page | Shows |
|---|---|
| `/` | Today at lunch, which is now; dinner later. Tuesday's breakfast logged not prepared; reported changes await a Plan Proposal; the upcoming Cycle's Plan Proposal waits. |
| `/plan` | The current Cycle half-way: delivered on Sunday and planned from its lunch, so Sunday's figures are soft and not judged; a Meal Out on Monday's dinner, Tuesday's breakfast skipped and not prepared, Thursday's lunch and Saturday's dinner a dash with nothing planned; a flame on each Slot that cooks; the chicken with rice of Sunday's lunch, Sunday's dinner and Monday's lunch eaten back to back, a repeat icon in each cell's marks; Misses in the grid, Portion Lots left unused. |
| `/plan/cycles/14?day=2026-11-23` | Monday open in the day panel: its dinner a Meal Out. |
| `/plan/cycles/14?day=2026-11-24` | Tuesday open in the day panel: its breakfast's Prep Session not prepared. |
| `/plan/cycles/14/grocery-list` | The current Cycle's Grocery List, ordered and delivered. |
| `/plan/cycles/21` | The upcoming Cycle, its Delivery tentative, with a pending Plan Proposal: Approve, Reject…. |
| `/plan/cycles/21/grocery-list` | The upcoming Cycle's Grocery List, to mark ordered. |
| `/plan/slots/2026-11-23/dinner/deviation` | Monday's dinner, its Meal Out logged ahead. |
| `/plan/slots/2026-11-25/lunch/deviation/sheet?from=today`, over `/` | The sheet reporting a change to the lunch just eaten, opened from Today: what was assumed there, used apart from its Portions. |
| `/plan/slots/2026-11-26/dinner/deviation/sheet`, over `/plan/cycles/14?day=2026-11-26` | The sheet reporting a change to Thursday's dinner, still to come. |
| `/plan/prep-sessions/354/sheet?from=today`, over `/` | The sheet of the lunch being prepared, opened from Today: its Ingredients scaled to the Plan, its steps as written. |
| `/plan/prep-sessions/354/sheet`, over `/plan/cycles/14?day=2026-11-25` | The same sheet, opened from Wednesday's row in the day panel. |
| `/plan/prep-sessions/349/not-prepared` | Tuesday's breakfast, logged not prepared. |
| `/kitchen` | Pantry, fridge and freezer: Stock Items, some counted, and Portion Lots in the freezer. |
| `/kitchen/movements?ingredient=31&location=fridge` | Chicken in the fridge: Counted, Moved to the freezer, Thawed, Delivered, Used up. |
| `/kitchen/movements?ingredient=31&location=freezer` | Chicken in the freezer: moved in, thawed out. |
| `/kitchen/count?ingredient=35&location=pantry` | The Count of the rice in the pantry. |
| `/kitchen/move/sheet?ingredient=31&location=freezer`, over `/kitchen` and `/kitchen/movements/sheet?ingredient=31&location=freezer` | The sheet moving chicken out of the freezer. |
| `/kitchen/move/sheet?ingredient=31&location=freezer`, over `/kitchen/movements?ingredient=31&location=freezer` | The sheet moving chicken out of the freezer, opened over its Movements as a page of their own. |
| `/kitchen/portions` | Add Portions. |
| `/kitchen/discards/18` | The Portion of lasagne discarded this morning. |
| `/ingredients` | 25 Ingredients: three Staples, frozen peas used from frozen. |
| `/ingredients/31` | The chicken breast, editable. |
| `/recipes` | The Recipe Library: 10 Recipes, and a pasted Recipe Draft pending. |
| `/recipes?ingredient=35` | The Recipe Library filtered by the basmati rice: the two Recipes listing it, under its chip. |
| `/recipes/13` | A Recipe of the Library. |
| `/recipes/13/edit` | Editing it. |
| `/recipe-drafts/2` | The pasted Recipe Draft, pending: its new Ingredients to confirm. |
| `/recipes/paste` | Pasting a recipe. |
| `/runs` | Every Run: planning Runs and parses, one failed. |
| `/runs/2` | The planning Run of the first Cycle, four weeks ago: what the model thought, folded, before its first tool call. |
| `/runs/19` | The planning Run whose Plan Proposal was rejected with a Planning Note. |
| `/runs/10` | A parse that failed, the model unreachable. |
| `/runs/37` | The parse of the pasted Recipe Draft, offered at the end of its conversation. |
| `/runs/41` | The planning Run of the upcoming Cycle's pending Plan Proposal, offered at the end of its conversation. |
| `/profile` | Every form filled: Targets, appliances, foods, the Meal Out estimate, Slot times, the Planning Brief. |

### `delivered@example.com`

| Page | Shows |
|---|---|
| `/` | Put the Delivery away, with its lines; lunch being prepared now; two Prep Sessions at dinner, the second making the next two breakfasts. |
| `/today/put-away` | The Delivery's lines, to put away. |
| `/plan` | The current Cycle, delivered yesterday, its Plan approved: a flame on each Slot that cooks, a lunch eaten back to back with the next day's. |
| `/kitchen` | The kitchen with the Delivery in it. |

### `ready@example.com`

| Page | Shows |
|---|---|
| `/` | Today with no Cycle. |
| `/plan` | No Cycle yet: open one. |
| `/plan/open` | Opening a first Cycle. |
| `/kitchen` | Rice and oats counted. |
| `/ingredients` | Five Ingredients. |
| `/recipes` | Two Recipes. |
| `/profile` | Targets and appliances set. |

### `chosen@example.com`

| Page | Shows |
|---|---|
| `/` | An empty Today. |
| `/plan` | No Cycle, nothing to plan from. |
| `/kitchen` | An empty kitchen. |
| `/ingredients` | No Ingredients. |
| `/recipes` | An empty Recipe Library. |
| `/profile` | Nothing saved: the Language still a choice, Save Targets the filled button. |

### `no session`

| Page | Shows |
|---|---|
| `/` | The landing page: one Wednesday, hour by hour, with the pictures `mise run shots` takes and, over the first, the video `mise run video` records. |
| `/sign-in` | Signing in, or trying the demo. |

### `invited@example.com`

| Page | Shows |
|---|---|
| `/privacy` | What the front page and the demo record, with no session needed. |
| `/language` | The Language choice their first sign-in lands on. |

### `stress@example.com`

| Page | Shows |
|---|---|
| `/` | No Plan yet, and a Plan Proposal waiting, which Today leads with; everything else is set up. |
| `/plan/cycles/24` | A pending Plan Proposal of small Portions, missing the Targets every day, planned from the Delivery's lunch, so its first day isn't judged; Tuesday's Slots each a Deviation's icon and name. |
| `/plan/cycles/24`, "Reject…" pressed | 8 earlier Planning Notes, one a single unbroken 300-character line, under the form rejecting the Plan Proposal, in its sheet. |
| `/plan/cycles/24?day=2026-12-01` | Tuesday open: a Deviation in every Slot. |
| `/plan/cycles/24/grocery-list` | A long Grocery List. |
| `/runs` | 15 Runs: succeeded, failed, cancelled and one still going. |
| `/runs/52` | A planning Run whose Plan Proposal a Meal Out replaced. |
| `/runs/56` | A parse that failed, the model out of tokens: its one turn wrote all 64000 it could, after what it thought, folded. |
| `/runs/57` | A parse cancelled while it went. |
| `/runs/73` | A parse still going, the model thinking: its latest paragraph in place, and the working line. |
| `/recipes` | 11 Recipes, one with a 70-character name. |
| `/recipes/47` | That Recipe: 20 Ingredient rows, 15 steps. |
| `/recipes/47/edit` | Editing it. |
| `/ingredients` | 60 Ingredients, some with 40-character names. |
| `/profile` | A long Planning Brief and Dietary Restrictions, every appliance with notes. |
| `/kitchen` | The kitchen of 60 Ingredients. |

### `recounted@example.com`

| Page | Shows |
|---|---|
| `/runs/58` | A planning Run whose Plan Proposal a Count of Portions replaced. |
| `/` | The current Cycle's Plan to plan again, after the Count. |
| `/plan` | The current Cycle's Plan out of date: Plan again plans at once, Add a note… opens its sheet. |
| `/plan`, "Add a note…" pressed | The sheet planning again with a Planning Note, with no earlier one. |
| `/plan/cycles/25` | The upcoming Cycle, with no Plan, its planning Run failed: Plan again, Add a note…. |
| `/plan/cycles/25`, "Add a note…" pressed | The sheet planning it again with a Planning Note. |
| `/runs/70` | That failed planning Run, its page offering Plan again as the Cycle's does. |
| `/runs/70`, "Add a note…" pressed | The same sheet, opened from the Run's page. |

### `notes@example.com`

| Page | Shows |
|---|---|
| `/plan/cycles/19` | The current Cycle, a Meal Out logged ahead on Friday's breakfast: the reported change awaits a Plan Proposal. |
| `/plan/cycles/19`, "Add a note…" pressed | 8 earlier Planning Notes, one a single unbroken 300-character line, under the form planning around the Meal Out, in its sheet. |
| `/plan/cycles/26`, "Ask for changes…" pressed | The upcoming Cycle, its Plan approved: 8 earlier Planning Notes, one a single unbroken 300-character line, under the form asking for changes, in its sheet. |

### `modificato@example.com`

| Page | Shows |
|---|---|
| `/plan/cycles/27` | A pending Plan Proposal changing the Plan around Monday's Meal Out, in Italian: a solid square in the cell of each changed Slot, named in the legend. |

### `friday@example.com`

| Page | Shows |
|---|---|
| `/` | Today at lunch, a Plan Proposal around Friday's Meal Out waiting for the current Cycle. |
| `/plan/cycles/15` | The current Cycle's pending Plan Proposal by the demo's script: the lasagne at Thursday's lunch, Friday's dinner moved to Saturday's, both marked as changed. |
| `/plan/cycles/15?day=2026-11-25` | Wednesday open in the day panel: the lasagne to thaw tonight, as the pending Plan Proposal has it. |
| `/plan/cycles/15?day=2026-11-27` | Friday open in the day panel: its dinner a Meal Out. |
| `/runs/71` | The planning Run of that Plan Proposal, by the demo's script, offered at the end of its conversation. |

### `venerdi@example.com`

| Page | Shows |
|---|---|
| `/` | Today at lunch, a Plan Proposal around Friday's Meal Out waiting for the current Cycle. |
| `/plan/cycles/16` | The current Cycle's pending Plan Proposal by the demo's script: the lasagne at Thursday's lunch, Friday's dinner moved to Saturday's, both marked as changed. |
| `/plan/cycles/16?day=2026-11-25` | Wednesday open in the day panel: the lasagne to thaw tonight, as the pending Plan Proposal has it. |
| `/plan/cycles/16?day=2026-11-27` | Friday open in the day panel: its dinner a Meal Out. |
| `/runs/72` | The planning Run of that Plan Proposal, by the demo's script, offered at the end of its conversation. |
