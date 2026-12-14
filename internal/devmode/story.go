package devmode

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/htmlpage"
)

// The story: DANDORI_DEV_SEED=story signs up a fixed cast and plays a fixed story through
// the app's own forms, clock jumps and scripted planning Runs, from StoryStart to
// StoryNow. It is static: the same posts in the same order every time, so every id, and
// every page, is the same on every run.

// CastMember is a User of the story.
type CastMember struct {
	Email string
	// ID pins the User's id, so the same email is the same User on every run.
	ID string
	// Language is the Language they chose, none when zero.
	Language domain.Language
	// Where is where they are at StoryNow.
	Where string
}

// The cast.
var (
	Regular = CastMember{"regular@example.com", "00000000-0000-4000-8000-000000000001", domain.English,
		"About 6 weeks of use: 3 past Cycles, the current one half-way, the next one with a pending Plan Proposal."}
	Italian = CastMember{"italiano@example.com", "00000000-0000-4000-8000-000000000002", domain.Italian,
		"The regular User's story in Italian."}
	JustDelivered = CastMember{"delivered@example.com", "00000000-0000-4000-8000-000000000003", domain.English,
		"Their first Delivery arrived yesterday evening: Today shows \"Put the Delivery away\"."}
	ReadyToPlan = CastMember{"ready@example.com", "00000000-0000-4000-8000-000000000004", domain.English,
		"A kitchen ready to plan, as /_test/seed gives, and no Cycle."}
	LanguageChosen = CastMember{"chosen@example.com", "00000000-0000-4000-8000-000000000005", domain.English,
		"Has chosen a Language and done nothing else."}
	NeverSignedIn = CastMember{"invited@example.com", "00000000-0000-4000-8000-000000000006", "",
		"Invited, never signed in: signing in leads to the Language choice."}
	Stress = CastMember{"stress@example.com", "00000000-0000-4000-8000-000000000007", domain.English,
		"Everything at its longest: 8 rejections, 2 Replaced Plan Proposals, a day of Deviations, 60 Ingredients, 15 Runs."}
	Recounted = CastMember{"recounted@example.com", "00000000-0000-4000-8000-000000000008", domain.English,
		"Their current Cycle half-way; counting down a Portion its Plan still needs replaced the next Cycle's Plan Proposal."}
	Noted = CastMember{"notes@example.com", "00000000-0000-4000-8000-000000000009", domain.English,
		"Two Cycles, each Plan approved after 8 rejections with a Planning Note; a Meal Out logged ahead on the current one."}
)

// Cast is every CastMember, in the order they act at each moment of the story.
var Cast = []CastMember{Regular, Italian, JustDelivered, ReadyToPlan, LanguageChosen, NeverSignedIn, Stress, Recounted, Noted}

// storyLayout is how the story writes its moments, in the installation's zone.
const storyLayout = "2006-01-02 15:04"

// The story's first and last moments.
const (
	storyStart = "2026-10-12 08:00"
	storyNow   = "2026-11-25 12:30"
)

// StoryStart is when the story starts, in `loc`: the dev clock stands there before
// it plays.
func StoryStart(loc *time.Location) time.Time { return storyTime(storyStart, loc) }

// StoryNow is the story's "now", in `loc`: Wednesday 25 November 2026, 12:30, where it
// leaves the clock.
func StoryNow(loc *time.Location) time.Time { return storyTime(storyNow, loc) }

func storyTime(at string, loc *time.Location) time.Time {
	t, err := time.ParseInLocation(storyLayout, at, loc)
	if err != nil {
		panic(err)
	}
	return t
}

// InviteCast invites the cast to the fake Auth `f`, each with their id.
func InviteCast(f *FakeAuth) {
	for _, m := range Cast {
		f.InviteAs(m.Email, m.ID)
	}
}

// Stage is the app the story plays on.
type Stage struct {
	// App is the app's handler, without the dev routes.
	App   http.Handler
	Clock *clock.Manual
	// Auth is the fake Auth, which mails the cast their sign-in links.
	Auth *FakeAuth
	// Model answers the app's Runs, the story's first.
	Model *Router
	// Reader reads the recipes the story pastes into Recipe Drafts, without asking a real
	// model: recipes.DemoLLM.
	Reader agent.LLM
	// Settle waits for every Run going to end.
	Settle func()
}

// PlayStory plays the story on `st`, its cast invited already, its clock standing before
// StoryStart, and leaves the clock at StoryNow. It fails on the first post the app
// refuses, naming it.
func PlayStory(ctx context.Context, st Stage) error {
	p := &play{st: st, loc: st.Clock.Now().Location()}
	cast := func(m CastMember) *actor {
		return &actor{play: p, member: m, language: m.Language, browser: newVisitor(ctx, st.App, m.Email)}
	}
	regular, italian := cast(Regular), cast(Italian)
	delivered, ready, chosen, stress, recounted := cast(JustDelivered), cast(ReadyToPlan), cast(LanguageChosen), cast(Stress), cast(Recounted)
	noted := cast(Noted)
	twins := []*actor{regular, italian}

	p.at("2026-10-12 09:00")
	for _, a := range twins {
		a.signsUp()
		a.setsUpProfile()
		a.addsIngredients(regularIngredients)
		a.writesRecipes(regularRecipes, regularIngredients)
	}
	p.at("2026-10-19 18:00")
	for _, a := range twins {
		a.addsPortions(regularLasagne.in(a.language), "4", domain.Freezer)
		a.counts("basmati rice", domain.Pantry, "850")
	}
	p.at("2026-10-26 18:00")
	for _, a := range twins {
		a.counts("pasta", domain.Pantry, "820")
	}
	weeks := []struct{ opens, delivery, ends string }{
		{"2026-10-28 09:00", "2026-11-01", "2026-11-07"},
		{"2026-11-04 09:00", "2026-11-08", "2026-11-14"},
		{"2026-11-11 09:00", "2026-11-15", "2026-11-21"},
	}
	for i, w := range weeks {
		p.at(w.opens)
		for _, a := range twins {
			id := a.plans(w.delivery, "10:00", "12:00", w.ends, regularSummaries[i].in(a.language), 1)
			a.approves(id)
			a.marksOrdered(id)
		}
		if i == 1 {
			p.at("2026-11-07 10:00")
			for _, a := range twins {
				a.pastesFailing(regularFailedPaste.in(a.language))
			}
		}
	}
	p.at("2026-11-16 19:00")
	for _, a := range twins {
		a.counts("chicken breast", domain.Fridge, "800")
		a.moves("chicken breast", domain.Fridge, "400", domain.Freezer)
	}
	p.at("2026-11-18 09:00")
	for _, a := range twins {
		id := a.plans("2026-11-22", "10:00", "12:00", "2026-11-28", regularSummaries[3].in(a.language), 1)
		a.rejects(id, regularNote.in(a.language), regularSummaries[4].in(a.language), 1)
		a.approves(id)
		a.marksOrdered(id)
	}
	p.at("2026-11-20 10:00")
	delivered.signsUp()
	delivered.readiesKitchen()
	deliveredCycle := delivered.plans("2026-11-24", "18:00", "20:00", "2026-11-30", "Rice bowls for the week, with oats every morning.", 1)
	delivered.approves(deliveredCycle)
	recounted.signsUp()
	recounted.readiesKitchen()
	recounted.approves(recounted.plans("2026-11-22", "10:00", "12:00", "2026-11-28", "Rice bowls for the week.", 1))
	noted.signsUp()
	noted.readiesKitchen()
	notedCurrent := noted.plans("2026-11-22", "10:00", "12:00", "2026-11-28", "A first go at your week.", 1)
	noted.rejectsAtLength(notedCurrent)
	noted.approves(notedCurrent)
	p.at("2026-11-20 18:00")
	for _, a := range twins {
		a.pastes(regularPaste.in(a.language))
	}
	p.at("2026-11-23 09:00")
	for _, a := range twins {
		a.logs("2026-11-23", "dinner", "log-meal-out")
	}
	p.at("2026-11-23 10:00")
	stress.signsUpStressed()
	p.at("2026-11-24 21:00")
	for _, a := range twins {
		a.didNotPrepareFirstPrepSession()
	}
	p.at("2026-11-25 08:00")
	for _, a := range twins {
		a.discardsOne(regularLasagne.in(a.language))
	}
	p.at("2026-11-25 09:00")
	for _, a := range twins {
		a.plans("2026-11-29", "10:00", "12:00", "2026-12-05", regularSummaries[5].in(a.language), 1)
	}
	p.at("2026-11-25 10:00")
	stress.plansAndRejectsAtLength()
	p.at("2026-11-25 11:00")
	ready.signsUp()
	ready.readiesKitchen()
	p.at("2026-11-25 11:30")
	chosen.signsUp()
	recounted.plans("2026-11-29", "10:00", "12:00", "2026-12-05", "The week after.", 1)
	recounted.countsAFridgeLotToNothing()
	notedUpcoming := noted.plans("2026-11-29", "10:00", "12:00", "2026-12-05", "A first go at the week after.", 1)
	noted.rejectsAtLength(notedUpcoming)
	noted.approves(notedUpcoming)
	// A breakfast: a lunch's or a dinner's would change what carries over, and the
	// upcoming Cycle's Plan would need a new Plan Proposal.
	noted.logs("2026-11-27", "breakfast", "log-meal-out")
	p.at("2026-11-25 12:25")
	stress.leavesARunGoing()
	p.at(storyNow)
	return p.err
}

// play is the story as it plays: its clock and the first error, after which every step
// does nothing.
type play struct {
	st  Stage
	loc *time.Location
	err error
}

// at moves the clock forward to `when`, as the story writes it, beating on the way.
func (p *play) at(when string) {
	if p.err == nil {
		p.st.Clock.Set(storyTime(when, p.loc))
	}
}

// actor is a CastMember acting in the story, in their `language`, through
// their `browser`.
type actor struct {
	play     *play
	member   CastMember
	language domain.Language
	browser  *visitor
}

// do runs `step` unless the story failed already, and fails it with what `step` returns.
func (a *actor) do(step func() error) {
	if a.play.err != nil {
		return
	}
	if err := step(); err != nil {
		a.play.err = fmt.Errorf("%s at %s: %w", a.member.Email, a.play.st.Clock.Now().Format(storyLayout), err)
	}
}

// signsUp signs in for the first time and chooses the Language.
func (a *actor) signsUp() {
	a.do(func() error {
		if err := a.browser.signIn(a.play.st.Auth); err != nil {
			return err
		}
		_, err := a.browser.submit("/language", "language", url.Values{"language": {string(a.language)}})
		return err
	})
}

// setsUpProfile fills every form of the Profile.
func (a *actor) setsUpProfile() {
	a.fillsProfile([]profileForm{
		{"profile-targets", url.Values{"kcal": {"2200"}, "protein": {"130"}, "fibre": {"30"}, "sugar": {"50"}, "tolerance": {"8"}}},
		{"profile-appliances", url.Values{"appliances": {"hob", "oven", "microwave", "blender"}, "note-oven": {"fan, 60 cm"}}},
		{"profile-foods", url.Values{"exclusions": {regularExclusions.in(a.language)}, "allergies": {regularAllergies.in(a.language)}}},
		{"profile-meal-out", url.Values{"kcal": {"1000"}, "protein": {"40"}, "carbs": {"100"}, "fat": {"45"}}},
		{"profile-times", url.Values{"breakfast": {"7:30"}, "lunch": {"12:30"}, "snack": {"16:30"}, "dinner": {"19:30"}}},
		{"profile-brief", url.Values{"brief": {regularBrief.in(a.language)}}},
	})
}

// profileForm is a form of the Profile, by its id, and the fields it sets.
type profileForm struct {
	id  string
	set url.Values
}

// fillsProfile submits `forms` on the Profile, in turn.
func (a *actor) fillsProfile(forms []profileForm) {
	for _, f := range forms {
		a.do(func() error {
			_, err := a.browser.submit("/profile", f.id, f.set)
			return err
		})
	}
}

// addsIngredients adds `ingredients`, counting those counted.
func (a *actor) addsIngredients(ingredients []storyIngredient) {
	for _, ing := range ingredients {
		a.do(func() error {
			to, err := a.browser.post("/ingredients", ing.form(a.language))
			if err != nil || ing.counted == "" {
				return err
			}
			// Added to count, it lands on its Count.
			_, err = a.browser.submit(to, "count-form", url.Values{"stated": {ing.counted}})
			return err
		})
	}
}

// writesRecipes writes `recipes`, of `ingredients`.
func (a *actor) writesRecipes(recipes []storyRecipe, ingredients []storyIngredient) {
	for _, r := range recipes {
		a.do(func() error {
			_, err := a.browser.post("/recipes", r.form(a.language, ingredients))
			return err
		})
	}
}

// readiesKitchen gives the kitchen /_test/seed gives.
func (a *actor) readiesKitchen() { a.do(func() error { return readyKitchen(a.browser) }) }

// ingredientID is the id of the Ingredient named `en` in English, as its row on the
// Ingredients page links to it.
func (a *actor) ingredientID(en string) (string, error) {
	name := ingredientNamed(regularIngredients, en).name.in(a.language)
	href, err := a.browser.link("/ingredients", name)
	if err != nil {
		return "", err
	}
	return idIn(href, "/ingredients/")
}

// counts counts the Ingredient named `en` in English in `location`, stating `stated`.
func (a *actor) counts(en string, location domain.StorageLocation, stated string) {
	a.do(func() error {
		id, err := a.ingredientID(en)
		if err != nil {
			return err
		}
		_, err = a.browser.submit("/kitchen/count?ingredient="+id+"&location="+string(location), "count-form", url.Values{"stated": {stated}})
		return err
	})
}

// moves moves `quantity` of the Ingredient named `en` in English from `from` to `to`.
func (a *actor) moves(en string, from domain.StorageLocation, quantity string, to domain.StorageLocation) {
	a.do(func() error {
		id, err := a.ingredientID(en)
		if err != nil {
			return err
		}
		_, err = a.browser.submit("/kitchen/move?ingredient="+id+"&location="+string(from), "move-form", url.Values{"quantity": {quantity}, "to": {string(to)}})
		return err
	})
}

// addsPortions adds `howMany` Portions of a lasagne named `name` in `location`.
func (a *actor) addsPortions(name, howMany string, location domain.StorageLocation) {
	a.do(func() error {
		_, err := a.browser.submit("/kitchen/portions", "portions-form", url.Values{
			"name": {name}, "how_many": {howMany}, "location": {string(location)},
			"kcal": {"620"}, "protein": {"32"}, "carbs": {"50"}, "fat": {"28"},
		})
		return err
	})
}

// typedDate is the day `on`, written YYYY-MM-DD, as the actor's Language types it.
func (a *actor) typedDate(on string) string {
	d, err := time.Parse(time.DateOnly, on)
	if err != nil {
		panic(err)
	}
	if a.language == domain.Italian {
		return d.Format("02/01/2006")
	}
	return d.Format("01/02/2006")
}

// cyclePath finds the id of the Cycle whose page, or a page under it, a path is.
var cyclePath = regexp.MustCompile(`^/plan/cycles/(\d+)`)

// plans opens a Cycle whose Delivery comes on `delivery` from `from` to `to`, ending on
// `ends`, and plans it from its Kitchen Check into a pending Plan Proposal summed up as
// `summary`, its Recipes at `size`: the Cycle's id.
func (a *actor) plans(delivery, from, to, ends, summary string, size float64) (cycleID string) {
	a.do(func() error {
		check, err := a.browser.submit("/plan/open", "open-cycle", url.Values{
			"delivery": {a.typedDate(delivery)}, "from": {from}, "to": {to}, "ends": {a.typedDate(ends)},
		})
		if err != nil {
			return err
		}
		m := cyclePath.FindStringSubmatch(check)
		if m == nil {
			return fmt.Errorf("opening a Cycle led to %s", check)
		}
		cycleID = m[1]
		return a.plansFromCheck(cycleID, summary, size)
	})
	return cycleID
}

// plansFromCheck plans the Cycle `cycleID` from its Kitchen Check into a pending Plan
// Proposal summed up as `summary`, its Recipes at `size`.
func (a *actor) plansFromCheck(cycleID, summary string, size float64) error {
	a.play.st.Model.Queue(a.member.ID, PlanningTurns(summary, size)...)
	run, err := a.browser.submit("/plan/cycles/"+cycleID+"/check", "plan-cycle", nil)
	if err != nil {
		return err
	}
	return a.proposed(cycleID, run)
}

// proposed waits for the planning Run going to end, its page `run`, and checks it left a
// pending Plan Proposal on the Cycle `cycleID`.
func (a *actor) proposed(cycleID, run string) error {
	a.settles()
	page, err := a.browser.get("/plan/cycles/" + cycleID)
	if err != nil {
		return err
	}
	if _, err := formOn(page, "/plan/cycles/"+cycleID, "approve"); err != nil {
		trace, _ := a.browser.get(run)
		text := pageText(trace)
		if _, broken, ok := strings.Cut(text, "breaks these hard rules"); ok {
			text = "its draft breaks these hard rules" + broken
		}
		return fmt.Errorf("the planning Run %s left no Plan Proposal to approve: %s", run, short(text))
	}
	return nil
}

// settles waits for every Run going to end, and drops the turns any of the actor's Runs
// left unasked, so the configured model answers their next Run.
func (a *actor) settles() {
	a.play.st.Settle()
	a.play.st.Model.Forget(a.member.ID)
}

// approves approves the pending Plan Proposal of the Cycle `cycleID`.
func (a *actor) approves(cycleID string) {
	a.do(func() error {
		_, err := a.browser.submit("/plan/cycles/"+cycleID, "approve", nil)
		return err
	})
}

// rejects rejects the pending Plan Proposal of the Cycle `cycleID` with the Planning Note
// `note`, which plans it again into a Plan Proposal summed up as `summary`, its Recipes
// at `size`.
func (a *actor) rejects(cycleID, note, summary string, size float64) {
	a.do(func() error {
		a.play.st.Model.Queue(a.member.ID, PlanningTurns(summary, size)...)
		run, err := a.browser.submit("/plan/cycles/"+cycleID, "reject", url.Values{"note": {note}})
		if err != nil {
			return err
		}
		return a.proposed(cycleID, run)
	})
}

// marksOrdered marks the Delivery of the Cycle `cycleID` ordered on its Grocery List.
func (a *actor) marksOrdered(cycleID string) {
	a.do(func() error {
		_, err := a.browser.submit("/plan/cycles/"+cycleID+"/grocery-list", "mark-ordered", nil)
		return err
	})
}

// logs logs a Deviation on the `kind` of Slot on the day `on`, YYYY-MM-DD, with the form
// `form` as it is shown: "log-meal-out" or "log-skipped".
func (a *actor) logs(on, kind, form string) {
	a.do(func() error {
		_, err := a.browser.submit("/plan/slots/"+on+"/"+kind+"/deviation", form, nil)
		return err
	})
}

// didNotPrepareFirstPrepSession logs the first Prep Session Today shows not prepared,
// what it filled skipped: breakfast's, which fills nothing later.
func (a *actor) didNotPrepareFirstPrepSession() {
	a.do(func() error {
		page, err := a.browser.get("/")
		if err != nil {
			return err
		}
		links, err := htmlpage.FindHrefs(page, "/plan/prep-sessions/")
		if err != nil {
			return err
		}
		if links == nil {
			return errors.New("today shows no Prep Session to log not prepared")
		}
		path := links[0]
		f, err := a.browser.form(path, "log-not-prepared")
		if err != nil {
			return err
		}
		for field := range f.Values {
			if strings.HasSuffix(field, "_kind") {
				f.Values.Set(field, "skipped")
			}
		}
		_, err = a.browser.post(f.Action, f.Values)
		return err
	})
}

// discardsOne discards one Portion of the Portion Lot named `name`, from its page.
func (a *actor) discardsOne(name string) {
	a.do(func() error {
		lot, err := a.browser.link("/kitchen", name)
		if err != nil {
			return err
		}
		page, err := a.browser.get(lot)
		if err != nil {
			return err
		}
		links, err := htmlpage.FindHrefs(page, "/kitchen/portions/discard?")
		if err != nil {
			return err
		}
		if links == nil {
			return fmt.Errorf("%s has no link to discard", lot)
		}
		_, err = a.browser.submit(links[0], "discard-form", url.Values{"quantity": {"1"}})
		return err
	})
}

// countsAFridgeLotToNothing counts the first Portion Lot in the fridge the Kitchen page
// lists down to nothing, from its page.
func (a *actor) countsAFridgeLotToNothing() {
	a.do(func() error {
		page, err := a.browser.get("/kitchen")
		if err != nil {
			return err
		}
		lots, err := htmlpage.FindHrefs(page, "/kitchen/portions/movements?")
		if err != nil {
			return err
		}
		i := slices.IndexFunc(lots, func(l string) bool { return strings.Contains(l, "location=fridge") })
		if i < 0 {
			return errors.New("the kitchen holds no Portion Lot in the fridge")
		}
		if page, err = a.browser.get(lots[i]); err != nil {
			return err
		}
		links, err := htmlpage.FindHrefs(page, "/kitchen/portions/count?")
		if err != nil || links == nil {
			return cmp.Or(err, fmt.Errorf("%s has no link to count", lots[i]))
		}
		_, err = a.browser.submit(links[0], "count-form", url.Values{"stated": {"0"}})
		return err
	})
}

// paste pastes `text`, its Run answered by `steps` in turn, and is the Run's id.
func (a *actor) paste(text string, steps ...fakellm.Step) (string, error) {
	a.play.st.Model.Queue(a.member.ID, steps...)
	to, err := a.browser.submit("/recipes/paste", "paste-form", url.Values{"text": {text}})
	if err != nil {
		return "", err
	}
	return idIn(to, "/runs/")
}

// pastes pastes `text`, which the Stage's Reader reads into a Recipe Draft left pending.
func (a *actor) pastes(text string) {
	a.do(func() error {
		a.play.st.Model.QueueModel(a.member.ID, a.play.st.Reader, 2)
		if _, err := a.browser.submit("/recipes/paste", "paste-form", url.Values{"text": {text}}); err != nil {
			return err
		}
		a.settles()
		return nil
	})
}

// pastesFailing pastes `text`, whose Run fails, the model unreachable.
func (a *actor) pastesFailing(text string) {
	a.do(func() error {
		_, err := a.paste(text, fakellm.Fail(errors.New("the model is unreachable")))
		a.settles()
		return err
	})
}

// signsUpStressed signs the stress User up with everything at its longest.
func (a *actor) signsUpStressed() {
	a.signsUp()
	a.fillsProfile([]profileForm{
		{"profile-targets", url.Values{"kcal": {"3400"}, "protein": {"190"}, "fibre": {"45"}, "sugar": {"25"}, "tolerance": {"5"}}},
		{"profile-appliances", url.Values{"appliances": {"hob", "oven", "microwave", "air_fryer", "pressure_cooker", "slow_cooker", "blender", "food_processor", "stand_mixer", "grill", "toaster", "steamer"},
			"note-oven": {"combination steam oven, the left one of the two"}, "note-air_fryer": {"Ninja dual-drawer 9.5 L"}}},
		{"profile-foods", url.Values{"exclusions": {stressExclusions}, "allergies": {stressAllergies}}},
		{"profile-brief", url.Values{"brief": {stressBrief}}},
	})
	a.addsIngredients(stressIngredients())
	a.writesRecipes(append([]storyRecipe{stressRecipe()}, regularRecipes...), stressIngredients())
}

// rejectsAtLength rejects the Plan Proposals of the Cycle `cycleID` 8 times, each with a
// Planning Note, and leaves the ninth pending.
func (a *actor) rejectsAtLength(cycleID string) {
	for i, note := range stressNotes {
		a.rejects(cycleID, note, fmt.Sprintf("Draft %d, as your notes ask.", i+2), 1)
	}
}

// plansAndRejectsAtLength plans the next Cycle and rejects its Plan Proposals 8 times,
// each with a Planning Note, then logs a Meal Out that replaces the ninth, plans it
// again, and fills a whole day with Deviations, the first replacing the tenth. The last
// Plan Proposal is of small Portions, which miss the Targets every day.
func (a *actor) plansAndRejectsAtLength() {
	id := a.plans("2026-11-29", "10:00", "12:00", "2026-12-05", "A first go at your week.", 1)
	a.rejectsAtLength(id)
	a.logs("2026-11-30", "dinner", "log-meal-out")
	a.do(func() error { return a.plansFromCheck(id, "Around the Meal Out on Monday.", 1) })
	a.logs("2026-12-01", "breakfast", "log-skipped")
	a.logs("2026-12-01", "lunch", "log-meal-out")
	a.logs("2026-12-01", "snack", "log-skipped")
	a.logs("2026-12-01", "dinner", "log-meal-out")
	a.do(func() error {
		return a.plansFromCheck(id, stressSummary, 0.75)
	})
	a.pastes("Overnight oats\n\nOats, milk, a spoon of honey. Leave overnight.")
	a.pastesFailing("Something unreadable")
	a.do(func() error {
		run, err := a.paste("A recipe that takes forever", fakellm.Hang())
		if err != nil {
			return err
		}
		_, err = a.browser.submit("/runs/"+run, "cancel-run", nil)
		a.settles()
		return err
	})
}

// leavesARunGoing pastes a recipe whose Run never ends: the story's last step, as no
// Settle can wait for it.
func (a *actor) leavesARunGoing() {
	a.do(func() error {
		_, err := a.paste("A recipe still being read", fakellm.Hang())
		return err
	})
}

// stressIngredients are the stress User's 60 Ingredients: the regular User's, and 35
// more, some with 40-character names.
func stressIngredients() []storyIngredient {
	more := []string{
		"cavolo nero, the Tuscan black kale kinds",
		"smoked sweet paprika from La Vera, a tin",
		"extra-mature farmhouse cheddar, crumbled",
		"wild garlic pesto from Saturday's market",
		"butternut squash", "sweet potatoes", "red peppers", "carrots", "leeks", "celeriac",
		"broccoli", "cauliflower", "cherry tomatoes", "cucumber", "lemons", "limes", "garlic", "ginger",
		"tofu", "tempeh", "cottage cheese", "skyr", "milk", "butter", "parmesan", "mozzarella",
		"wholemeal bread", "rye crackers", "quinoa", "bulgur", "couscous", "buckwheat", "pumpkin seeds",
		"dark chocolate", "honey",
	}
	ingredients := append([]storyIngredient(nil), regularIngredients...)
	for _, name := range more {
		ingredients = append(ingredients, storyIngredient{name: words{name, name}, unit: "g", usual: "pantry",
			kcal: "100", protein: "5", carbs: "10", fat: "4", fibre: "2", sugar: "3"})
	}
	return ingredients
}

// stressRecipe is a Recipe with a 70-character name, 20 Ingredient rows and 15 steps.
func stressRecipe() storyRecipe {
	ingredients := stressIngredients()
	r := storyRecipe{
		name:     words{"Slow-roasted squash, white bean and cavolo nero stew with herby crumbs", ""},
		portions: "6", active: "45", total: "180", slots: []string{"lunch", "dinner"}, appliances: []string{"oven", "hob"},
	}
	for _, ing := range ingredients[len(ingredients)-20:] {
		r.rows = append(r.rows, recipeRow{ing.name.en, "50"})
	}
	for i := range 15 {
		r.steps = append(r.steps, words{fmt.Sprintf("Step %d: stir, taste, and give it another few minutes before moving on.", i+1), ""})
	}
	return r
}

// readyKitchen gives the User `v` signs in as a kitchen ready to plan: Targets,
// appliances, the seed's Ingredients with rice and oats counted, and two Recipes.
func readyKitchen(v *visitor) error {
	if _, err := v.post("/profile/targets", url.Values{"kcal": {"2200"}, "protein": {"130"}, "fibre": {"30"}, "sugar": {"50"}, "tolerance": {"8"}}); err != nil {
		return err
	}
	if _, err := v.post("/profile/appliances", url.Values{"appliances": {"hob", "oven", "microwave"}}); err != nil {
		return err
	}
	for _, ing := range seedIngredients {
		added, err := v.post("/ingredients", url.Values{
			"name": {ing.name}, "unit": {"g"}, "usual": {ing.usual},
			"kcal": {ing.kcal}, "protein": {ing.protein}, "carbs": {ing.carbs}, "fat": {ing.fat}, "counting": {"1"},
		})
		if err != nil {
			return err
		}
		if ing.stated == "" {
			continue
		}
		// Added to count, it redirects to its Count, which names its id.
		to, err := url.Parse(added)
		if err != nil {
			return err
		}
		count := url.Values{"ingredient": {to.Query().Get("ingredient")}, "location": {ing.usual}, "stated": {ing.stated}}
		if _, err := v.post("/kitchen/count", count); err != nil {
			return err
		}
	}
	for _, f := range seedRecipes {
		if _, err := v.post("/recipes", f); err != nil {
			return err
		}
	}
	return nil
}
