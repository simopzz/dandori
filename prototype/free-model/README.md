# PROTOTYPE: a free model tried on the demo's kitchen

For [#693](https://github.com/simopzz/dandori/issues/693). Throwaway: never merge it.

**Question**: does a free model make Plans good enough to show, in English and Italian?

**Answer**: the Plans are good enough, the service isn't. Intellect 4, free on OpenRouter, made 6 good Plans out of 6, but took 6 to 12 minutes each. GLM-5.3 free completed no call in 48 minutes. Cloudflare's models weren't tried: there was no account.

## What was tried

On Saturday 19 December 2026, 16:41 to 17:31, from the dev seed's story at its "now", two Runs a visitor would start, each in English and Italian:

- **reject**: reject next week's Plan Proposal, asking for more fish and something new.
- **mealout**: log a Meal Out on Friday's dinner and plan around it.

`internal/agent/chatproto` is the adapter, `internal/app/freetrial` the trial. Unlike the app, which gives up on a call after 3 retries (about 14 s), the adapter waited out an overloaded provider, 20 s at a time.

Intellect 4 (`prime-intellect/intellect-4:free`) isn't in #682's shortlist: it came out on 18 December 2026.

## Intellect 4's Runs

"Answering" leaves out the waits for an overloaded provider. "Refused in a row" is the most for one call: the app's own retries survive 3.

| Effort | Run | Result | Total | Answering | Calls | Refused in a row |
| :- | :- | :- | -: | -: | -: | -: |
| medium | reject, English | Plan Proposal | 5.8 min | 4.1 min | 7 | 2 |
| medium | reject, Italian | Plan Proposal | 11.0 min | 4.2 min | 8 | 9 |
| medium | mealout, English | Plan Proposal | 6.5 min | 4.8 min | 7 | 3 |
| medium | mealout, Italian | Plan Proposal | 12.2 min | 7.1 min | 6 | 8 |
| low | reject, Italian | Plan Proposal | 6.2 min | 3.5 min | 8 | 4 |
| low | mealout, English | Plan Proposal | 8.4 min | 5.4 min | 7 | 3 |

- Every submitted Plan kept the hard rules at the first submit. Drafts broke some along the way (a Slot filled twice, mostly), and the model fixed them from the Plan Verdict.
- Tool calls streamed cleanly: no broken JSON in 43 calls. Thinking streams from the first seconds.
- A Run used 180,000 to 227,000 input tokens and 24,000 to 41,000 output, over three quarters of it thinking.
- The same tokens would cost 1,900 to 3,200 of Cloudflare's 10,000 daily Neurons on its two models: 3 to 5 Runs a day, not #682's 11 to 13. An estimate: those models may think more or less.
- OpenRouter's 50 requests a day are 6 to 8 Runs. Calls refused by an overloaded provider don't count.

## The scripted planner

It answers at once. It plans next week, under on calories and protein. It fails **mealout** in both languages: its drafts need food the kitchen won't hold.

## Plans

`[kept]` is a Portion already in the kitchen, `[batch]` one left from an earlier Prep Session.
### prime-intellect_intellect-4_free/reject-en

|Day|breakfast|lunch|snack|dinner|
|:-|:-|:-|:-|:-|
|Sun 29 Nov|–|Turkey chilli [kept]|banana|Chicken with rice and courgette [kept]|
|Mon 30 Nov|Porridge with apple|Turkey chilli [kept]|Apple with almonds|Lasagne [kept]|
|Tue 1 Dec|Yogurt with granola|Chicken with rice and courgette [kept]|Roasted chickpeas|Spinach and feta frittata [kept]|
|Wed 2 Dec|Porridge with apple [batch]|Salmon with potatoes and peas|greek yogurt|Lasagne [kept]|
|Thu 3 Dec|Porridge with apple|Spinach and feta frittata [kept]|Roasted chickpeas|Chicken with rice and courgette [kept]|
|Fri 4 Dec|Porridge with apple|Turkey chilli [kept]|Roasted chickpeas [batch]|Cod with chickpeas and spinach (new)|
|Sat 5 Dec|Yogurt with granola|Turkey chilli [kept]|Roasted chickpeas|Chicken with rice and courgette [kept]|

### prime-intellect_intellect-4_free/reject-it

|Day|breakfast|lunch|snack|dinner|
|:-|:-|:-|:-|:-|
|Sun 29 Nov|–|Zuppa di lenticchie rosse [kept]|banana|Frittata di spinaci e feta|
|Mon 30 Nov|Yogurt con granola|Chili di tacchino [kept]|Ceci arrostiti|Chili di tacchino|
|Tue 1 Dec|Porridge con mela|Frittata di spinaci e feta [batch]|Ceci arrostiti|Merluzzo al forno con patate (new)|
|Wed 2 Dec|Yogurt con granola|Chili di tacchino [batch]|yogurt greco|Chili di tacchino [kept]|
|Thu 3 Dec|Porridge con mela|Merluzzo al forno con patate (new) [batch]|Ceci arrostiti|Salmone con patate e piselli [kept]|
|Fri 4 Dec|Yogurt con granola|Salmone con patate e piselli [kept]|Ceci arrostiti|Chili di tacchino [kept]|
|Sat 5 Dec|Porridge con mela|Salmone con patate e piselli [kept]|yogurt greco|Chili di tacchino [kept]|

### prime-intellect_intellect-4_free/mealout-en

|Day|breakfast|lunch|snack|dinner|
|:-|:-|:-|:-|:-|
|Wed 25 Nov|–|–|Apple with almonds|Salmon with potatoes and peas|
|Thu 26 Nov|Yogurt with granola|Turkey chilli [kept]|Roasted chickpeas|Chicken with rice and courgette [kept]|
|Fri 27 Nov|Yogurt with granola|Chicken with rice and courgette [kept]|Roasted chickpeas|–|
|Sat 28 Nov|Porridge with apple|Red lentil soup [kept]|almonds|Turkey chilli [kept]|

### scripted/reject-en

|Day|breakfast|lunch|snack|dinner|
|:-|:-|:-|:-|:-|
|Sun 29 Nov|–|Chicken with rice and courgette|Apple with almonds|Chicken with rice and courgette|
|Mon 30 Nov|Porridge with apple|Chicken with rice and courgette [batch]|Roasted chickpeas|Pasta with chickpeas|
|Tue 1 Dec|Yogurt with granola|Pasta with chickpeas|Yogurt with granola|Red lentil soup|
|Wed 2 Dec|Porridge with apple|Red lentil soup|Apple with almonds|Salmon with potatoes and peas|
|Thu 3 Dec|Yogurt with granola|Pasta with chickpeas [batch]|Roasted chickpeas|Spinach and feta frittata|
|Fri 4 Dec|Porridge with apple|Red lentil soup [batch]|Yogurt with granola|Turkey chilli|
|Sat 5 Dec|Yogurt with granola|Salmon with potatoes and peas [batch]|Apple with almonds|Chicken with rice and courgette|

## Run it

Needs `mise run testdb` and `OPENROUTER_API_KEY`. `TRIAL_MODEL=scripted` asks no model; any other must end in `:free`. `TRIAL_EFFORT` overrides the effort. `trial.sh` and `sum.py` are as they ran, with this machine's paths.
