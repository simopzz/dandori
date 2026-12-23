# Dandori

A personal meal-planning co-pilot for one person cooking for themselves. It plans batch-cooked meals, tracks what is in the kitchen, adapts to schedule changes, and fills an online supermarket cart.

## Language

### Planning

**Cycle**:
The stretch one Delivery has to last, from the first Slot after it arrives to a planned end date (typically about ten days later). Planning is done per Cycle to minimise delivery costs. A Cycle is upcoming from when it is opened until its Delivery arrives, current from then until the next Delivery arrives, and closed after that. Upcoming or current, it is open.
_Avoid_: Week, plan period

**Delivery**:
One supermarket delivery: its date and time window. It is tentative until the user marks it ordered, having checked out on the supermarket's site, which fixes the products it brings; they can undo that until it arrives. It is taken to have arrived by the end of its window, ordered or not, unless the user reports otherwise (late, moved to another day, cancelled, products missing or substituted); once arrived it is neither tentative nor ordered, and one never marked ordered says so.
_Avoid_: Order, shipment

**Plan**:
The Prep Sessions of a Cycle together with the Portion filling each of its Slots. There is one Plan per Cycle: what its approved Plan Proposals leave in place, each replacing the Plan from its first Slot to its last.
_Avoid_: Schedule, meal plan

**Slot**:
A specific eating occasion within a Cycle (breakfast, lunch, dinner or snack on a given day, at that kind's time of day from the Profile), filled by a Portion or marked by a Deviation.
_Avoid_: Meal, time block

**Plan Proposal**:
A set of changes to a Cycle's Plan from its first Slot to its last, produced by the agent, that takes effect only when the user approves it, which they can only while it keeps every hard rule on the kitchen as it is then. Opening a Cycle, Deviations, Delivery reports and the user asking for changes all lead to one.
_Avoid_: Recalculation, auto-update

**Plan Verdict**:
What a Plan breaks and misses against the rules of the model: the hard rules that stop it becoming a Plan Proposal, and the soft rules and Targets it misses (its Misses), which the user weighs. The planner gets one for every draft Plan it checks, and a Plan Proposal shows its own first.
_Avoid_: Plan check, evaluation

**Replaced Plan Proposal**:
A pending Plan Proposal rejected by something that happened rather than by the user: a Deviation, a Delivery report, a moved Delivery, or a Count or move of Portions the Plan relied on. It names what replaced it ("replaced by the Meal Out on Fri, Nov 6, dinner"), which is never a Planning Note.
_Avoid_: Superseded, auto-rejected

**Miss**:
One soft rule or Target a Plan misses, part of its Plan Verdict: shown on its Plan Proposal for the user to weigh, never stopping it.
_Avoid_: Warning, soft violation

**Planning Note**:
What the user tells the planner about one Cycle, when rejecting a Plan Proposal or asking for changes to the Plan: any feedback, from a complaint to a request, several at once if they like. It belongs to its Cycle.
_Avoid_: Rejection Note, revision, feedback item

**Planning Brief**:
The user's lasting wishes for how their meals are planned (variety, effort, what they enjoy), as free text every planning Run reads. Unlike the Profile, it is guidance the planner follows only as far as the rules of the Plan allow.
_Avoid_: Preferences, settings

**Deviation**:
A reported difference from what Dandori takes to happen: for a Slot, a Meal Out, skipped, or swapped (something else was eaten instead: another Portion, which leaves any Slot it had, or Stock Items eaten as they are, never both); for a Prep Session, not prepared; for a Portion, discarded (spoiled, lost), taking from its Portion Lot those without a Slot first, then the one with the latest Slot, as a Count does. Stock Items have none: spoiled stock is corrected on the Stock Item, and what that leaves short is a Shortfall. It records what happened, or, for a future Slot, what the user knows will happen (only a Meal Out or a skipped Slot can be logged ahead); when the Plan relied on it, the Plan Proposal that follows repairs the rest of the Plan. The Plan relies on it when it frees a Portion the Plan put in a Slot, takes away a Portion a Slot still to come needs, or falls on a Slot where the Plan prepares a Prep Session; otherwise it is only what the next planning Run reads. Deviations logged on a Prep Session's Slots along with its not prepared are one change with it: the Plan relies on them only for what they change together. The Plan relies on the removal of one when it leaves a Slot still to come empty, or gives its Slot back a Portion another Slot still to come needs.
_Avoid_: Exception, Event, interruption

**Meal Out**:
A meal not prepared from the user's kitchen (restaurant, takeaway, delivery), logged with estimated nutritional values: the Profile's default estimate, a rough stand-in for when the user doesn't want to say more, or their own numbers. Either way it keeps the values it was logged with.
_Avoid_: Eating out, craving, cheat meal

### Cooking and food

**Recipe**:
A reusable description of a dish: its Ingredients with their quantities, steps, the kinds of appliance it needs, how many Portions it makes as written, the kinds of Slot its Portions may be eaten at (a breakfast Recipe may also fill a snack, never a lunch), and two times: its active minutes, spent at it, and its total minutes, from starting to eating, the appliances' unattended time included. Since a Slot holds one Portion, a lunch or dinner Recipe is a whole meal, its vegetables and starch included.
_Avoid_: Dish

**Recipe Draft**:
A Recipe parsed from text the user pasted, or drafted by the planner for a Plan Proposal, awaiting their check: accepting it adds it to the Recipe Library, discarding it drops it. Approving a Plan Proposal accepts the Recipe Drafts it prepares, as drafted; rejecting or replacing it discards them. Those belong to their Plan Proposal: they are checked only as part of it, never on their own.
_Avoid_: Pending recipe, import

**Recipe Library**:
The persisted collection of every Recipe the user has accepted or written by hand, whether imported or agent-generated.
_Avoid_: Cookbook, recipe database

**Prep Session**:
One preparation of food that yields one or more Portions: cooking or assembling a single Recipe, or setting out one Ingredient eaten as it is, in which case it has no Recipe. Anything that combines Ingredients is a Recipe, however simple.
_Avoid_: Cook session, batch, meal prep, direct meal

**Portion**:
One ready-to-eat serving produced by a Prep Session, or added by the user without one (someone else cooked it, or Dandori never saw it made), with a name and estimated nutritional values; kept in a Storage Location and assigned to at most one Slot.
_Avoid_: Serving, leftover

**Planned Portion**:
A Portion a Prep Session of a Plan will prepare: where it will be kept and the Slot, if any, it will fill. Its name and nutritional values are its Prep Session's until it is prepared, when it becomes a Portion with its own; until then a Plan Proposal may replace it.
_Avoid_: Future Portion

**Portion Lot**:
The alike Portions (same name and nutritional values) kept in one Storage Location: to Portions what a Stock Item is to an Ingredient. It has no identity beyond what they share, so the same food in another Storage Location is another Portion Lot. Its Movements run from when it last went from holding none to holding some.
_Avoid_: Portion group

**Ingredient**:
A food as such (chicken breast, rolled oats), measured in one unit (grams, millilitres or pieces), with its nutritional values (calories, protein, carbs, fat, fibre and sugar, the last two possibly unknown, which is never zero) per 100 g, per 100 ml or per piece, its usual Storage Location, and, when that is the freezer, whether it is used from frozen; what a Recipe lists and what a Stock Item is a quantity of. It is measured as it goes into a dish: drained, for food packed in liquid.
_Avoid_: Pantry item, product

**Use from frozen**:
Whether an Ingredient usually kept in the freezer is used straight from frozen or thawed first. It does not apply to an Ingredient usually kept elsewhere, even when some of its stock is later put in the freezer.

**Kitchen Ledger**:
The record of every Movement in the kitchen, in the order they happen; what the kitchen holds at any moment is what it adds up to then.
_Avoid_: Inventory log, history

**Kitchen Contents**:
The Stock Items and Portion Lots the kitchen holds at a moment. They are never stored as such: they are what the Kitchen Ledger adds up to then.
_Avoid_: Stock (that is Ingredients only), holdings, inventory

**Kitchen Forecast**:
What the kitchen will hold at a moment still to come: the Kitchen Ledger carried forward from what it holds now by every Movement the Plans and the Deliveries due by then would bring, in the order they would happen, as if each happened as planned. A Delivery still tentative brings its Grocery List as it stands.
_Avoid_: Projection, expected stock

**Movement**:
One change to what the kitchen holds, with when it happened and what caused it: Stock Items delivered, put away or moved between Storage Locations (thawed included), used up by a Prep Session, or counted (spoiled stock included); Stock Items eaten as they are, at a swapped Slot; Portions prepared, added, moved between Storage Locations (thawed included), counted, eaten, not eaten after all (held again), or discarded; and what a Deviation removed had corrected, undone. It is assumed when Dandori takes it to have happened as planned, and reported when the user says what happened (a Count, a Deviation, a Delivery report), with a note of theirs if they like; nothing assumed needs the user's confirmation. An assumed Movement is recorded once, when its time passes, as the Plan and its Recipes were then: changing them later never changes it. A Movement never happened before one it was checked against: one recorded while another was being recorded, an assumed one included, happens no earlier than that one, but for a Deviation's logged after the fact, and those undoing them, which happen when what they correct did.
_Avoid_: Transaction, delta, stock change

**Thaw**:
Frozen food Dandori takes as moved from the freezer to the fridge the evening before the Slot or Prep Session that needs it, after that evening's dinner, with no tap from the user. Today reminds the user of it all that day.
_Avoid_: Defrost

**Today**:
What Dandori shows the user from the moment they open it or come back to it, as of that moment: the whole day's Slots, the next one set large above them; when to start preparing and with what; what to take out of the freezer tonight; a Delivery due; the next Cycle to plan and order, from three days before the current Cycle's end date; and what it has assumed since they last looked, and at least all it has assumed that day, for them to correct if it went otherwise.
_Avoid_: Dashboard, home

**Kitchen Check**:
The user's confirmation, before an upcoming Cycle is planned, of every Portion and Stock Item Dandori believes the kitchen holds today, correcting what has drifted with Counts. Skipping it counts as confirming.
_Avoid_: Stocktake, inventory count

**Count**:
A correction the user makes by saying how much of a Stock Item, or of a Portion Lot, the kitchen actually holds: a Movement of the difference from what Dandori believed, which keeps both. Counting Portions down takes those without a Slot first, then the one with the latest Slot; counting them up adds more alike. The Plan relies on a Count of Portions as it does on a Deviation that takes or frees them, and the Plan Proposal that follows repairs the rest of the Plan. It stands: a Movement recorded after it but dated before it, such as a Deviation logged after the fact, never changes what the kitchen held once it was counted.
_Avoid_: Adjustment, delta entry

**Staple**:
An Ingredient the user marks as always in the kitchen and too fiddly to weigh, such as olive oil, salt or spices. It counts toward nutrition like any other, but no Stock Item holds it and no Grocery List buys it: the Grocery List reminds the user to check there is still some. Marking an Ingredient a Staple counts what stock of it the kitchen holds to nothing; unmarking it starts it from nothing.
_Avoid_: Pantry basic, condiment

**Stock Item**:
A quantity of one Ingredient held in a Storage Location: there is one per Ingredient and Storage Location, whenever its stock arrived, and how old that stock is the Kitchen Ledger tells. It has no expiry date: the user watches for spoiled food and corrects the Stock Item.
_Avoid_: Inventory, pantry item

**Shortfall**:
What a Prep Session of the current Cycle needs of an Ingredient beyond the Stock Items the kitchen will hold on its day, once the Prep Sessions before it have used theirs up, when its Plan counted on them being there: something unexpected took them away (spoiled food, a correction, a short Delivery). Dandori finds it, nobody logs it: it follows stock and the Plan, and goes once the stock is there. An upcoming Cycle has none: what its Plan needs beyond the stock is what its Grocery List buys. It is not a Deviation, and never leads to a Plan Proposal unless the user asks for one.
_Avoid_: Missing stock, deficit, stock Deviation

**Storage Location**:
Where a Portion or Stock Item is kept: pantry, fridge or freezer.
_Avoid_: Stash, shelf

**Language**:
The one language a User's Dandori speaks: its pages, and every Food Term. Chosen by the User, who can change it until they have written any Food Term; after that it stays.
_Avoid_: Content Language, locale, app language

**Food Term**:
Food written in a User's Language: an Ingredient, Recipe or Portion name, a step, the Profile's Dietary Restrictions, and what the agent says about food.
_Avoid_: Food content, kitchen data

**User**:
One person cooking for themselves, with their own kitchen: everything in Dandori (Profile, Recipes, Ingredients, Cycles, Kitchen Ledger) belongs to exactly one User, and nothing is shared between Users.
_Avoid_: Account, tenant, household

**Visitor**:
Someone trying the public demo without an invite, who uses a Demo Kitchen as its User would.
_Avoid_: Guest, anonymous user, trial user

**Demo Kitchen**:
A ready-made kitchen with weeks of history, the story's regular User's, lent to one Visitor at a time, then put back as it was.
_Avoid_: Sandbox, demo account, test kitchen

### Goals

**Profile**:
The user's stored settings: their Language, and for nutrition the Targets, their Dietary Restrictions, the default nutrition estimate for a Meal Out, and the time of day of each kind of Slot, a change to which takes effect from the next day once the user has a Cycle (before, nothing is planned, and it applies at once); and the kinds of appliance they own, each with a note on its model if they like, the only ones a Plan's Recipes may need.
_Avoid_: Settings, preferences

**Dietary Restrictions**:
The foods a user excludes and those they are allergic to, held in their Profile: every planning Run leaves them out. They are Food Terms.
_Avoid_: Foods, food exclusions

**Target**:
A daily goal held in the Profile, each with its direction: calories as a range (the user's tolerance either side, ±5% unless they set another), protein and fibre as floors, sugar as a ceiling. Carbs and fat have none: they are shown, never aimed at.
_Avoid_: Goal, budget

**Target Proposal**:
A suggested change to the Targets, produced by the agent, that takes effect only when the user approves it.
_Avoid_: Auto-adjustment

**Weight Check-in**:
A recorded body-weight measurement that the agent uses to make Target Proposals.
_Avoid_: Weigh-in, log

### Groceries

**Grocery List**:
What a Cycle's Plan needs minus the Stock Items of the Kitchen Forecast at its Delivery's arrival (those left once the current Cycle's Prep Sessions have used theirs up), each Ingredient listed at what is needed, rounded up to a whole gram, millilitre or piece. It follows the Plan until its Delivery is marked ordered, which fixes it; so a Delivery is marked ordered only once its Cycle has a Plan. Once its Delivery arrives, ordered or not, everything on it as it stood then becomes Stock Items, the rounding surplus included, put away as the Plan says; what came otherwise the user corrects with Counts and moves.
_Avoid_: Shopping list, order

**Freezer Split**:
How much of an Ingredient a Delivery brings that the Plan sends to the freezer when it is put away, instead of the Ingredient's usual Storage Location: some of a fresh Ingredient used late in the Cycle. It is part of the Plan, not of a Recipe or the Grocery List.
_Avoid_: Freezer share

**Cart Fill**:
Adding the Grocery List to the user's online supermarket cart, while its Delivery is still tentative. It stops at the cart: no checkout or payment.
_Avoid_: Order, purchase, checkout

### Agent

**Run**:
One execution of an agent task (planning, Recipe parsing), from its start until it succeeds, fails or is cancelled.
_Avoid_: Job, task, execution

**Trace**:
The ordered Trace Events of one Run, kept with the Run after it ends.
_Avoid_: Log, history

**Trace Event**:
One recorded step of a Run: a model message, the summary of what the model thought in a turn, a tool call or its result, a store action, a throttle wait, a retry, the tokens a model turn used or an error.
_Avoid_: Log entry, step

## Rules of the model

- A Prep Session at dinner yields three Portions by default: eaten now, eaten as lunch two days later, and a third scheduled two to three days after the second is eaten. The third is typically frozen. Other Prep Sessions yield as many Portions as their planned eating needs, often a single one eaten straight away.
- A Prep Session never yields more Portions than it has planned eating for. A Portion may still be without a Slot: when its planned eating falls after the Cycle ends, when it is carried over from a previous one, or while a Deviation awaits a Plan Proposal. The planner uses Portions without a Slot before scheduling new Prep Sessions. A Plan leaving one the kitchen held when its Cycle started without a Slot breaks a soft rule, shown on its Plan Proposal with how many alike the kitchen holds ("lasagne: 1 of 3 left unused, in the freezer"); one its own Prep Sessions make with no Slot is made for after the Cycle, which is normal and no miss, and the Plan Proposal just says so, for each Portion Lot the kitchen will hold them in ("Rice bowl: 2 made for after the Cycle, in the freezer").
- A Prep Session of a Recipe scales its Ingredients to the Portions the Prep Session yields and to their size, which it chooses between three quarters and one and a half of a Portion as the Recipe is written, the same for all of them: a Recipe that makes four Portions, cooked for three at the size written, uses three quarters of each Ingredient; cooked for three at one and a quarter, a little under one each. A Portion's nutritional values scale with its size. A Recipe keeps the Portions it makes as written, so it can be checked against where it came from.
- No two of a User's Recipes share a name. Editing a Recipe changes only what is yet to be recorded: Portions already prepared keep their name and nutritional values, and an approved Plan is never rechecked.
- Each food is one Ingredient: plurals and size or grade words (eggs, large egg, extra virgin olive oil) don't make a new one; only a nutritionally different food does (egg white is not egg), or one the kitchen can't make from the other, which the Grocery List must buy as such (minced chicken is not chicken breast). A Recipe reuses existing Ingredients and adds a new one only once the user confirms its nutritional values: on its Recipe Draft, where they can be edited, or by approving a Plan Proposal that prepares the draft as it is.
- Every Food Term is in the User's Language, whatever language it arrived in: a Recipe pasted in another language is translated when it is parsed. Ingredients get generic food names ("petto di pollo").
- Portions and Stock Items can each live in any Storage Location; a frozen Portion is just a Portion in the freezer. A Portion's location depends on what it is and how long it must keep.
- A Plan Proposal aims at the Targets on average over the days it plans, Meal Outs on those days included: calories within the Profile's tolerance, with no planned day more than 25% off its Targets. Days before its first Slot are never made up for; the planner reads what the last three eat only to vary the meals. Missing a Target never stops a Plan Proposal: it shows on it, for the user to weigh. A planning Run aims at the Targets as they are when it starts, and its Plan Proposal keeps them. Changing a Target, like the Planning Brief, never starts a planning Run nor leaves a Plan needing a new Plan Proposal, and an approved Plan is never rechecked. A day is shown against the Targets its Plan aimed at.
- A Deviation logged ahead is input to the planning Run when the Plan doesn't rely on it yet, and leads to a Plan Proposal like any other when it does. Its Slot gets no Portion and no Prep Session: logged on a Slot of the Plan, it empties it at once, taking its Prep Session with it, so the Slots that Prep Session's other Portions filled hold nothing until a Plan Proposal repairs them. When cooking is impossible on a day without one, the user says so in a note. A Meal Out counts toward the Targets with the values it was logged with; a skipped Slot counts as nothing. Changing or removing it works the same way; removing one logged after the fact undoes what logging it corrected, as Movements reported anew, never by deleting any. It belongs to its day and Slot kind, not to a Cycle: it outlives a moved Delivery or a dropped Cycle, and counts toward what was eaten even if its day ends up between Cycles. Once its Slot has passed it stands as what happened: the user can change it, not remove it, since what the Plan had there never happened.
- A Delivery's Stock Items are put away in their Ingredient's usual Storage Location, unless the Plan splits one: some of a fresh Ingredient used late in the Cycle goes in the freezer (of 800 g chicken breast, 400 g to the freezer), never more than the Delivery brings of it: stock already in the kitchen stays where it is. Today shows where each goes once the Delivery arrives, and frozen stock is thawed like frozen Portions. Once it has arrived the Delivery is put away: a Plan Proposal approved after keeps the Plan's freezer splits, and one of the current Cycle names none.
- A Plan uses first the Stock Items that would spoil first, judging by what they are and their Storage Location (fresh fish in the fridge before rice in the pantry). Dandori records no expiry dates.
- A Prep Session uses up its Ingredients once, from the Stock Items holding each outside the freezer, and in it those of an Ingredient with Use from frozen (frozen peas), the oldest first; what it still needs is thawed from the freezer the evening before. Stock Items of an Ingredient usually kept in the freezer without Use from frozen (a whole chicken) are thawed too. A Stock Item used up leaves the kitchen. Stock that falls short is used up as far as it goes, never below nothing. A correction the user makes to a Stock Item afterwards stands: it is never used up again. A Prep Session logged not prepared gives back what it used up, as it was.
- The Plan is taken to happen as dated until a Deviation says otherwise: a Prep Session is prepared from its Slot's time of day on, using up the Stock Items of its Ingredients, and a Portion is eaten once its Slot's time of day is past. Until then they are planned; after, assumed, until the user corrects them. A Slot has the times of day in force on its day: a change to them takes effect from the next day, so a Slot that has passed stays passed, whether its time moves later or earlier, and a second change on the same day replaces the first. A Portion the kitchen no longer holds by its Slot's time (counted away) is not taken as eaten: Today shows its Slot as not in the kitchen. A discarded one leaves its Slot, which holds nothing until a Plan Proposal repairs it. Prepared Portions not yet eaten, and Stock Items, are what the kitchen holds.
- What the kitchen holds is never stored as such: it is what the Kitchen Ledger adds up to at a given moment. Asking why a Stock Item holds what it does is answered by its Movements.
- At most one Plan Proposal is pending, or one planning Run going, at a time, across all Cycles. Asking to plan waits its turn: it is refused while either is, and an upcoming Cycle is planned only once the current Cycle's pending Plan Proposal is decided. Something that happened replaces instead: a Deviation on the current Cycle, or a moved Delivery, replaces the pending Plan Proposal and cancels the planning Run going on either Cycle; a Deviation on the upcoming Cycle does so only for the upcoming Cycle; one on a day between Cycles still to come, for neither. The next planning Run reads what happened for itself.
- A Plan Proposal approved, or a Deviation logged, in the current Cycle changes what will carry over when it changes how many Portions of each Recipe the upcoming Delivery would carry over, replaces, or logs not prepared, a Prep Session whose Portions the upcoming Plan puts in Slots, or puts in a Slot, or discards, a Portion the upcoming Plan puts in one.
- Rejecting a Plan Proposal with a Planning Note asks for another: a new planning Run starts from the rejected one's first Slot, or from the first Slot not yet prepared once that is past, whether or not the Cycle has a Plan. Without a note the rejection asks for nothing, and the user can start planning again whenever a Deviation awaits a Plan Proposal and none is pending. A planning Run that follows a rejection, with a note or without, is told what the rejected Plan Proposal would have eaten, so that it proposes a different Plan. Every planning Run of a Cycle is told all its Planning Notes, newest first, and a newer one wins where they disagree; they never reach another Cycle, where lasting wishes belong in the Planning Brief.
- The user can ask for changes to an upcoming or current Cycle's Plan at any time, with a Planning Note, while no Plan Proposal is pending and no planning Run is going: a planning Run starts from the first Slot not yet prepared, and the Plan stays as it is until its Plan Proposal is approved.
- The Planning Brief is written only by the user. Changing it never starts a planning Run nor leaves a Plan needing a new Plan Proposal: it applies from the next planning Run. Where a Planning Note disagrees with it, the note wins within its Cycle.
- A Plan Proposal replaces the Plan only from a Slot on whose time of day is still to come: the Prep Sessions before it stay, and their Portions not yet eaten are the Plan Proposal's to put in Slots again. Every page brings the kitchen up to now first, so those Prep Sessions have always happened: a replan moves Portions they prepared, never one of a Prep Session still to come, which it replaces instead.
- A Deviation on a Slot whose time is already past is logged after the fact, on any Slot of the trailing seven days, whichever Cycle it was in: it corrects the Movements Dandori assumed for it, so a Portion assumed eaten is held again, without a Slot, where it was eaten from. It leads to a Plan Proposal only when the current Cycle's Plan relied on what it corrected (a carried-over Portion it puts in a Slot): a closed Cycle's Plan is never repaired. On a Slot of a closed Cycle, or of a day between Cycles, it replaces the pending Plan Proposal and cancels the planning Run going, on either open Cycle, only when it changes which Portions the kitchen holds. A Prep Session at its Slot stays prepared, and a Portion whose Portion Lot was counted since stays as counted.
- Frozen food needed for a Slot or a Prep Session is thawed the evening before, after the previous day's dinner, unless it is Stock of an Ingredient with Use from frozen; a frozen Portion is always thawed. Dandori takes the food as moved to the fridge then, with no tap from the user, and reminds them of it all that day. What is thawed is worked out then, from the Plan holding the next day's Slots: what its Prep Sessions need beyond what the kitchen holds outside the freezer, counting an ordered Delivery due before them. The planner uses frozen food only where such an evening is still to come.
- A Cycle's end date moves through an approved Plan Proposal, typically extending it when Deviations leave enough Portions and stock to last longer, and with its Delivery: a Delivery moved later moves the end date as many days later, since it is to last as long. One moved earlier leaves the end date where it was, for the next Plan Proposal to judge from what is left.
- Cycles never overlap, and at most one is upcoming. A Slot belongs to the upcoming Cycle when it comes after the end of that Cycle's Delivery window, so Slots earlier on the delivery day stay with the current Cycle.
- A Delivery arriving before the current Cycle's end date closes that Cycle early, and what is left carries over as Portions without a Slot and Stock Items. Its Plan Proposals still pending are rejected, and its planning Run going is cancelled, since its Plan no longer changes: they were not replaced, their Cycle closed, and the Run names the Delivery that closed it.
- An upcoming Cycle's Delivery can be moved until it arrives. A move, or a Plan Proposal approved or a Deviation logged, changed or removed in the current Cycle that changes what will carry over, leaves the upcoming Cycle's Plan needing a new Plan Proposal; it never changes silently. Its Delivery can still be marked ordered meanwhile, warned that its Grocery List follows a Plan out of date. Once its Delivery is ordered, that Plan Proposal must make do with what is ordered and what carries over.
- An upcoming Cycle can be cancelled, by dropping it while its Delivery is tentative or by reporting the Delivery cancelled once ordered. It is dropped with its Plan Proposals, and its planning Run going is cancelled, since its Cycle was dropped; the current Cycle's pending Plan Proposal stays. Its days become days between Cycles.
- Cycles may have days between them. Those days have no Plan and no Slots to plan, but a Meal Out or a skip on one can be logged after the fact.
- Cancelling a Run rolls nothing back: what it already did stays, and running it again finishes the work. A cancelled planning Run produces no Plan Proposal.
- A Run still going when Dandori stops counts as failed, not cancelled: only the user cancels a Run, or, for a planning Run, whatever would replace its Plan Proposal or ends its Cycle (a Delivery closing it, or the Cycle dropped), and the Run names it.
