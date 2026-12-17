# Planning nutrition principles

The planner's system prompt (`plannerSystem` in `internal/planning/service_planner.go`) composes Plans by nutrition principles, from issue #647. This page holds the research behind them, so each claim in the prompt can be traced to its sources and revised.

The prompt keeps only what the sources broadly agree on, or the weakest common form of a contested point (section 2), and leaves out section 3. The numeric Targets set the amounts, so no per-kg or per-meal figure is in it. `check_plan` checks none of it.

| Prompt principle | Research item |
| :- | :- |
| Vegetables about half of lunch and dinner; more vegetables than fruit | 1, 14 |
| Whole grains over refined; potatoes a starch | 2, section 2 Potatoes |
| Legumes the main protein at least 3 times a week | 3 |
| Fish at least twice a week, one oily | 4 |
| Red meat at most about 3 times a week; processed meat rarely | 5, section 2 Exact red meat cap |
| Eggs up to about 4 a week | 6, section 2 Eggs (the CREA bound, the lowest) |
| Plain dairy and poultry everyday; cheese modest; a protein source each main meal | 6, 13, section 2 Dairy |
| Nuts or seeds often | 7 |
| Olive or vegetable oil; little butter and cream | 8, section 2 Saturated fat |
| Little free sugar | 9 |
| Salt as cooking habits | 10 |
| Basic ingredients, no ultra-processed food | 11 |
| Fibre from whole foods | 12 |
| Vary the foods | 15 |

The research follows as written in December 2026. Its section 4 drafted the bullets the issue then cut down: the prompt is what the planner reads.

Research behind this issue (Dec 2026). Numbers marked (V) were checked against the source page, (K) were not re-fetched: check those before quoting them publicly.

## Evidence-based plan composition guidance for the meal planner

Scope: one healthy adult, about ten days of batch-cooked breakfast, lunch, snack and dinner. The app already enforces kcal, a protein minimum, a fibre minimum, a sugar maximum, allergies and exclusions. This report covers what a plate and a week should contain beyond those numbers.

Verification note: numbers marked (V) were checked against the source page during this research (Dec 2026). Numbers marked (K) are from the named primary source as I know it but were not re-fetched, because the site blocked automated fetches (norden.org returned 403; the NNR 2023 PDF is too large to fetch) or for lack of time. Check the (K) ones before quoting them in public material. None of them changes a draft bullet.

### Sources

| Short name | Source | URL |
|---|---|---|
| WHO-HD | WHO Healthy diet fact sheet (2020, updated) | https://www.who.int/news-room/fact-sheets/detail/healthy-diet |
| WHO-Sug | WHO Guideline: sugars intake for adults and children (2015) | https://www.who.int/publications/i/item/9789241549028 |
| WHO-Na | WHO Guideline: sodium intake for adults and children (2012) | https://www.who.int/publications/i/item/9789241504836 |
| WHO-Fat | WHO Saturated fatty acid and trans-fatty acid intake guideline (2023) | https://www.who.int/publications/i/item/9789240073630 |
| WHO-Carb | WHO Carbohydrate intake guideline (2023) | https://www.who.int/publications/i/item/9789240073593 |
| EFSA | EFSA Dietary Reference Values (DRV Finder; fibre 2010, protein 2012, sodium 2019, sugars 2022) | https://multimedia.efsa.europa.eu/drvs/index.htm |
| EFSA-Sug | EFSA Tolerable upper intake level for dietary sugars (2022) | https://www.efsa.europa.eu/en/efsajournal/pub/7074 |
| CREA | CREA Linee guida per una sana alimentazione, revisione 2018 | https://www.crea.gov.it/web/alimenti-e-nutrizione/-/linee-guida-per-una-sana-alimentazione-2018 ; English summary https://www.epicentro.iss.it/alimentazione/linee-guida-sana-alimentazione-crea-2018 |
| DGA20 | Dietary Guidelines for Americans 2020–2025 | https://www.dietaryguidelines.gov/ |
| DGA25 | Dietary Guidelines for Americans 2025–2030 (released Jan 2026) | https://realfood.gov/ ; summary https://www.aafp.org/pubs/afp/issues/2026/0700/practice-guidelines-dietary-guidelines.html ; Harvard critique https://nutritionsource.hsph.harvard.edu/2026/01/09/dietary-guidelines-for-americans-2025-2030/ |
| UK | Eatwell Guide (PHE/OHID) and NHS pages; SACN Carbohydrates and Health 2015 | https://www.gov.uk/government/publications/the-eatwell-guide ; https://www.nhs.uk/live-well/eat-well/food-guidelines-and-food-labels/the-eatwell-guide/ ; https://www.nhs.uk/live-well/eat-well/food-types/meat-nutrition/ ; https://www.gov.uk/government/publications/sacn-carbohydrates-and-health-report |
| NNR | Nordic Nutrition Recommendations 2023 | https://www.norden.org/en/publication/nordic-nutrition-recommendations-2023 (PDF https://pub.norden.org/nord2023-003/nord2023-003.pdf) |
| NL | Gezondheidsraad Richtlijnen goede voeding 2015 / Voedingscentrum Schijf van Vijf | https://www.gezondheidsraad.nl/documenten/adviezen/2015/11/04/richtlijnen-goede-voeding-2015 ; https://www.voedingscentrum.nl/nl/gezond-eten-met-de-schijf-van-vijf.aspx |
| HEP | Harvard T.H. Chan Healthy Eating Plate | https://nutritionsource.hsph.harvard.edu/healthy-eating-plate/ |
| EAT | Willett et al., EAT-Lancet Commission, Lancet 2019 (2.0 update published Oct 2025) | https://doi.org/10.1016/S0140-6736(18)31788-4 |
| GBD | GBD 2017 Diet Collaborators, Lancet 2019;393:1958–72 | https://doi.org/10.1016/S0140-6736(19)30041-8 |
| WCRF | WCRF/AICR Limit red and processed meat | https://www.wcrf.org/research-policy/evidence-for-our-recommendations/limit-red-processed-meat/ |
| IARC | IARC Monographs vol. 114, red and processed meat (2015) | https://www.iarc.who.int/wp-content/uploads/2018/07/pr240_E.pdf |
| UPF | Lane et al., umbrella review of ultra-processed food exposure, BMJ 2024;384:e077310 | https://doi.org/10.1136/bmj-2023-077310 |
| Fibre-MA | Reynolds et al., Carbohydrate quality and human health, Lancet 2019 | https://doi.org/10.1016/S0140-6736(18)31809-9 |

### 1. Points of broad consensus

Each item: guidance, then the number, then the sources.

1. **Vegetables and fruit: eat plenty, more vegetables than fruit, varied.**
   Number: at least 400 g/day (WHO, V); 5 portions of 80 g (UK, V); NNR 500–800 g/day of vegetables, fruit and berries (V via erratum and summary), about half of it vegetables (K); NL 250 g vegetables + 2 pieces fruit (K); DGA25 3 servings vegetables + 2 fruit at ~2000 kcal (V). GBD lowest-risk ranges: fruit 200–300 g, vegetables 290–430 g (K). Fruit juice is not a fruit portion beyond 150 ml/day (UK, V) and counts as free sugar (WHO).
   Sources: WHO-HD, UK, NNR, NL, DGA20/25, CREA, HEP, GBD.

2. **Whole grains instead of refined grains.**
   Number: NNR at least 90 g/day whole grain, dry weight (V); DGA20 at least half of grains whole (K), DGA25 2–4 servings/day of whole grains (V); UK "higher-fibre or wholegrain" starchy foods, just over a third of what is eaten (V); GBD lowest-risk 100–150 g/day whole grains (K). Low whole grain intake was the second-largest dietary risk to deaths in GBD 2017 (K).
   Sources: NNR, DGA, UK, CREA, NL, HEP, WHO-Carb, Fibre-MA, GBD.

3. **Legumes (beans, lentils, chickpeas, peas) several times a week, as a protein source in place of some meat.**
   Number: CREA 3–4 portions/week (V via secondary summaries; portion 150 g cooked or 50 g dry, K); NL weekly (K); GBD lowest-risk 50–70 g/day (K); EAT 75 g dry/day (K). Canned legumes are fine (rinse to cut salt).
   Sources: CREA, NL, NNR, HEP, EAT, GBD.

4. **Fish twice a week, one of them oily.**
   Number: UK at least 2 portions × 140 g/week, one oily (V); NNR 300–450 g/week, at least 200 g oily (V); CREA 2–3 portions/week (K); NL once a week, preferably oily (K); DGA20 about 8 oz (~225 g)/week seafood (K). Oily = salmon, mackerel, sardines, herring, trout, anchovies; canned and frozen count.
   Sources: UK, NNR, CREA, NL, DGA20, HEP.

5. **Limit red meat; keep processed meat to a minimum.**
   Number: WCRF about 3 portions/week, 350–500 g cooked, "little if any" processed meat (V); NNR at most 350 g/week red meat (cooked), less for environmental reasons, processed meat as little as possible (V); UK at most 70 g/day red + processed (~490 g/week, V); NL at most 300 g/week red meat within 500 g total meat (K); CREA limit red meat, poultry 1–2 portions of 100 g/week (V via secondary). IARC: processed meat Group 1 carcinogen, red meat Group 2A; each 50 g/day processed meat raises colorectal cancer risk about 18% (K). WCRF: processed meat "convincing", red meat "probable" cause of colorectal cancer (V). Processed meat = ham, bacon, salami, sausages, hot dogs, cured or smoked meats.
   Sources: WCRF, IARC, NNR, UK, NL, CREA, HEP, GBD, EAT.

6. **Poultry, eggs and dairy are acceptable everyday proteins in moderate amounts.**
   Poultry: no cap in any source; it is the usual swap for red meat (CREA, HEP, NNR). Eggs: CREA 2–4/week (V via Smartfood table); no national cap for healthy adults in UK or DGA; up to about one egg a day not linked to heart disease in a large meta-analysis (Drouin-Chartier, BMJ 2020, https://doi.org/10.1136/bmj.m513, K). Dairy: most sources include some, choosing plain/unsweetened; see section 2 for the disagreement on amount and fat.
   Sources: CREA, NNR, UK, DGA, HEP.

7. **Nuts and seeds most days, unsalted.**
   Number: NNR 20–30 g/day (V via erratum); NL 15 g/day unsalted (K); GBD lowest-risk 16–25 g/day (K); EAT 50 g/day nuts and seeds (K). A small handful is about 25–30 g.
   Sources: NNR, NL, HEP, GBD, EAT.

8. **Fats: cook and dress with olive oil or other vegetable oils; keep saturated fat low; no trans fat.**
   Number: saturated fat under 10% of energy (WHO, V; DGA20 and DGA25, V; UK); trans fat under 1% of energy (WHO, V); total fat 30% or less of energy (WHO, V). Replace saturated fat with polyunsaturated and monounsaturated fat, mainly from plant oils (WHO-Fat). Practically: olive, rapeseed/canola, sunflower oils over butter, lard, cream, coconut and palm oil; avoid industrial trans fats in pastries and fried snacks.
   Sources: WHO-HD, WHO-Fat, EFSA ("as low as possible" for SFA and trans), NNR, UK, CREA, NL, HEP, DGA.

9. **Free sugars low: no sugary drinks, few sweets and desserts.**
   Number: under 10% of energy (WHO strong recommendation, V), under 5% for extra benefit (WHO conditional, V); EFSA 2022: "as low as possible", no safe upper level set (K); DGA25: no amount recommended, at most 10 g added sugar per meal (V). Free sugars include honey, syrups and fruit juice; sugars inside whole fruit, vegetables and plain milk do not count.
   Sources: WHO-Sug, WHO-HD, EFSA-Sug, DGA25, UK, NNR, CREA.

10. **Salt: keep it low; most salt comes from processed food, not the salt shaker.**
    Number: under 5 g salt/day = 2 g sodium (WHO, V; EFSA 2 g sodium safe and adequate, K); UK 6 g/day (K); DGA20 under 2300 mg sodium (K). High sodium was the leading dietary risk to deaths in GBD 2017 (K). Practically: few cured meats, hard cheeses, stock cubes, soy sauce, salted snacks and ready sauces in one day; flavour with herbs, spices, garlic, lemon, vinegar; rinse canned beans.
    Sources: WHO-Na, WHO-HD, EFSA, UK, DGA, NNR, CREA, GBD.

11. **Limit ultra-processed foods; base meals on minimally processed ingredients.**
    Number: no source gives a quantity. Umbrella review (Lane, BMJ 2024): convincing evidence linking higher UPF intake to cardiovascular death, type 2 diabetes, and common mental disorders (K). DGA25 is the first DGA to say to limit "highly processed" foods (V); NNR, CREA, Brazil-style advice converge. Ordinary processed staples (canned beans and fish, frozen vegetables, plain yoghurt, wholegrain bread, dried pasta) are fine.
    Sources: UPF, DGA25, WHO-HD, NNR, HEP.

12. **Fibre: reach at least 25–30 g/day from whole foods.**
    Number: WHO at least 25 g/day naturally occurring fibre (WHO-Carb, K); EFSA 25 g/day adequate intake (K); UK 30 g/day (SACN, K); NNR at least 25 g women / 35 g men, about 3 g/MJ (K); Reynolds (Lancet 2019) 25–29 g/day with larger benefits above (K). The app already has a fibre minimum; the composition advice (whole grains, legumes, vegetables, fruit, nuts) is how to hit it without supplements.
    Sources: WHO-Carb, EFSA, UK, NNR, Fibre-MA.

13. **Protein in every main meal (soft as a rule, see section 2).**
    Number: EFSA PRI 0.83 g/kg/day for adults (K); DGA25 1.2–1.6 g/kg/day, "prioritize protein at every meal" (V); no consensus per-meal target for healthy non-elderly adults. A planner can act on "each main meal has a clear protein source" without a gram target.
    Sources: DGA25, EFSA; HEP for protein quality.

14. **Plate model: about half the plate vegetables (and fruit), a quarter whole grains or starchy food, a quarter protein, plus healthy oil.**
    Number: HEP half vegetables and fruit, quarter whole grains, quarter healthy protein, healthy oils, water (K); NL and Italian "piatto sano" models are similar; UK Eatwell gives the day's share as just over a third fruit and vegetables and just over a third starchy foods (V), so starch share is larger in UK than HEP. Treat it as the shape of lunch and dinner, not breakfast or snacks.
    Sources: HEP, UK, NL, CREA.

15. **Variety: rotate foods within each group across the week.**
    Number: none given as a count. Every FBDG has a variety message (CREA "enjoy a variety of foods", V via FAO page; UK "variety of fruit and veg", V; DGA, NNR). Practically: different vegetables and colours across the days, more than one kind of legume, fish, grain and fruit across ten days.
    Sources: CREA, UK, DGA, NNR, WHO-HD.

16. **Water as the default drink.** UK 6–8 glasses/day (V); CREA, HEP, NL. Low relevance to a food planner but cheap to state.

### 2. Disagreements and weak evidence

- **Dairy amount and fat.** DGA25 recommends 3 servings/day of full-fat dairy (V); DGA20 3 servings low-fat. HEP says limit to 1–2 servings/day and notes milk is not essential (K). NNR moderate, low-fat (V via review). UK lower-fat. Evidence for health benefit of high dairy intake is weak (Willett & Ludwig, NEJM 2020, https://doi.org/10.1056/NEJMra1903547, K); fermented dairy (yoghurt) looks neutral-to-favourable. Safe planner position: some plain dairy daily (yoghurt, milk, cheese in modest amounts), no target.
- **Eggs.** CREA 2–4/week; most others set no cap for healthy adults; older US guidance limited dietary cholesterol. Evidence for up to one egg/day is neutral. Planner: eggs are a fine regular protein, not a daily requirement.
- **Exact red meat cap.** Ranges from about 100 g/week (EAT, 14 g/day, K) through 300 g (NL), 350 g (NNR), 350–500 g (WCRF), to about 490 g (UK 70 g/day). Direction agrees; number does not. DGA25 does not cap red meat and promotes it (V via critiques). A middle value of "no more than 3 portions a week" sits inside WCRF, NNR and UK.
- **Saturated fat.** All official bodies keep under 10% of energy. Some researchers argue food matrix matters (dairy fat vs processed meat fat) and the 10% cap is debated; DGA25 keeps the cap while featuring butter, tallow and full-fat dairy, which critics (Harvard, ACC) call internally inconsistent (V). Planner: favour plant oils; do not build meals on butter, cream or fatty meat.
- **Protein amount and distribution.** EFSA 0.83 g/kg vs DGA25 1.2–1.6 g/kg. Evidence for spreading protein evenly (about 25–30 g per meal) comes mainly from small muscle-protein-synthesis studies and older adults; not established for healthy younger adults. The app's protein minimum already covers the amount.
- **Meal timing, frequency, breakfast.** No major guideline mandates a number of meals. Skipping breakfast is not shown to cause weight gain, and eating breakfast is not a weight-loss tool (Sievert, BMJ 2019, https://doi.org/10.1136/bmj.l42, K). The four-slot structure is a product choice, not a health requirement.
- **Starch share of the plate.** HEP quarter vs UK just over a third of daily food. Both say whole grain.
- **Potatoes.** NNR and UK count them as starchy staple; HEP does not count potatoes as a vegetable and advises limiting them. Planner: potatoes are a starch, not a vegetable portion.
- **Ultra-processed food definition.** NOVA categories are criticised as broad; the associations are observational. Consensus is on the direction (cook from basic ingredients), not on a threshold.
- **EAT-Lancet.** Optimised for health and environment together; critics say it is hard to meet micronutrient needs (iron, zinc, B12, calcium) for some groups and that the red-meat figure is very low (e.g. Beal et al., Am J Clin Nutr 2023, K). Use it as a directional reference, not for numbers.
- **Free sugars 5% vs 10%.** WHO's 10% is strong; 5% is conditional. EFSA and DGA25 say as low as possible. The app's sugar maximum makes the choice already.
- **Salt 5 g vs 6 g.** Minor, both say reduce.

### 3. Keep out of the prompt

- Intermittent fasting or time-restricted eating as a default: trials show no advantage over plain calorie restriction (Lowe et al., JAMA Intern Med 2020; Liu et al., NEJM 2022, K). Also conflicts with a four-slot plan.
- "Superfoods" (goji, acai, chia as a must, spirulina, moringa): marketing term, niche and costly; benefits come from food groups, not single items.
- Detox, cleanses, juice fasts, "alkaline" diet: no evidence; juice adds free sugar.
- Carb timing ("no carbs after 6 pm"), food combining, meal-frequency rules for metabolism: no support.
- Keto, paleo, carnivore, very-low-carb as defaults: not supported for a healthy adult by any FBDG; cut whole grains, legumes and fruit.
- Supplements (protein powder, collagen, omega-3 pills, multivitamins, greens powders): FBDGs say food first; CREA explicitly warns about supplement misuse (V via FAO page). Out of scope for a meal planner.
- Glycaemic-index counting, anti-inflammatory diet lists, "seed oil" avoidance (DGA25 leans this way; contradicts WHO, NNR, UK, HEP, which favour vegetable oils), raw-food rules, organic as a health claim, gluten-free or lactose-free without a reason (handled by exclusions).
- Precise micronutrient targets or per-meal gram targets the recipe does not already measure.

### 4. Draft prompt bullets

F = firm (strong, broad consensus). S = soft (direction agreed, number or rule debated). Ten-day counts are the weekly numbers scaled by 10/7 and rounded.

1. (F) Build every lunch and dinner on vegetables: aim for about half the plate, and get at least 400 g of vegetables and fruit a day, more vegetables than fruit.
2. (F) Choose whole grains over refined ones (wholemeal bread and pasta, brown rice, oats, barley, farro, bulgur) for most grain servings; count potatoes as a starch, not a vegetable.
3. (F) Use legumes (lentils, chickpeas, beans, peas, canned is fine) as the main protein at least 3 times a week, about 4–5 times in ten days.
4. (F) Include fish at least twice a week, about 3 times in ten days, with at least one oily fish (salmon, mackerel, sardines, trout, herring); canned and frozen fish count and suit batch cooking.
5. (F) Limit red meat (beef, pork, lamb) to at most 3 portions a week, about 4 in ten days, and use processed meat (ham, bacon, salami, sausages) rarely and in small amounts, if at all.
6. (S) Use poultry, eggs and plain dairy freely as everyday proteins; up to about one egg a day is fine.
7. (S) Give each main meal a clear protein source and spread protein across the day instead of loading it into dinner.
8. (F) Add a small handful (about 25–30 g) of unsalted nuts or seeds on most days, for example as a snack or on breakfast.
9. (F) Cook and dress with olive oil or other vegetable oils; keep butter, cream, lard, coconut oil, fatty meat and pastries small so saturated fat stays under about 10% of energy.
10. (F) Keep free sugars low: no sugary drinks or juice as a drink, sweets and desserts only occasionally, and sweeten breakfasts and snacks with fruit instead of sugar, honey or syrup.
11. (F) Keep salt low (under 5 g a day): avoid stacking salty foods (cured meats, hard cheese, stock cubes, soy sauce, salted snacks) in one day, rinse canned beans, and flavour with herbs, spices, garlic, lemon and vinegar.
12. (F) Cook from basic ingredients and avoid ultra-processed foods (ready meals, processed meats, sweetened cereals, packaged snacks, sweet baked goods); plain canned, frozen and dried staples are fine.
13. (F) Reach the fibre target with whole grains, legumes, vegetables, fruit and nuts, not with fibre-enriched products.
14. (S) Vary foods across the ten days: rotate vegetables and their colours, fruits, grains, legumes and protein sources so no single food dominates.
15. (S) Prefer plain, unsweetened dairy such as yoghurt and milk, with cheese in modest amounts.

Notes for integration: bullets 3–5 fit naturally as counts the planner can check over the ten days. Bullet 1's 400 g interacts with batch cooking: frozen vegetables and fruit count. The plate model (bullet 1) is for lunch and dinner only.

