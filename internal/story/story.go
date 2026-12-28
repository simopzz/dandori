// Package story is weeks of made-up history: a fixed cast, or the Demo Kitchens, plays it
// through the app's own forms, signed in by a fake Supabase Auth, on a manual clock. The
// dev mode and the demo both stand on it.
package story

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
	"github.com/simopzz/dandori/internal/agent/rulellm"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/htmlpage"
)

// The story runs from Start to Now, through posts, clock jumps and planning Runs the
// rule-based model answers. It is static: the same posts in the same order every time, so
// every id, and every page, is the same on every run.

type CastMember struct {
	Email string
	// ID pins the User's id, so the same email is the same User on every run.
	ID string
	// Language is none when zero.
	Language domain.Language
	// Where is where they are at Now.
	Where string
}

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
		"Their current Cycle half-way; counting down a Portion its Plan still needs replaced the next Cycle's Plan Proposal, and planning it again failed."}
	Noted = CastMember{"notes@example.com", "00000000-0000-4000-8000-000000000009", domain.English,
		"Two Cycles, each Plan approved after 8 rejections with a Planning Note; a Meal Out logged ahead on the current one."}
	Replanned = CastMember{"modificato@example.com", "00000000-0000-4000-8000-000000000010", domain.Italian,
		"A first Cycle planned in Italian, and a pending Plan Proposal changing its Plan around a Meal Out."}
	FridayOut = CastMember{"friday@example.com", "00000000-0000-4000-8000-000000000011", domain.English,
		"The regular User's story, then Friday's dinner logged as a Meal Out and the demo's script's Plan Proposal around it pending: the landing page's Wednesday."}
	FridayOutItalian = CastMember{"venerdi@example.com", "00000000-0000-4000-8000-000000000012", domain.Italian,
		"The Italian User's story, then the same."}
)

// NoSession stands for anyone not signed in, so that States can list their pages. It
// isn't in the Cast.
var NoSession = CastMember{Email: "no session", Language: domain.English}

// Cast is in the order they act at each moment of the story.
var Cast = []CastMember{Regular, Italian, JustDelivered, ReadyToPlan, LanguageChosen, NeverSignedIn, Stress, Recounted, Noted, Replanned, FridayOut, FridayOutItalian}

// storyLayout is how the story writes its moments, read in the installation's zone.
const storyLayout = "2006-01-02 15:04"

const (
	storyStart = "2026-10-12 08:00"
	storyNow   = "2026-11-25 12:30"
)

// Start is where the clock stands before the story plays.
func Start(loc *time.Location) time.Time { return storyTime(storyStart, loc) }

// Now is Wednesday 25 November 2026, 12:30, where the story leaves the clock.
func Now(loc *time.Location) time.Time { return storyTime(storyNow, loc) }

func storyTime(at string, loc *time.Location) time.Time {
	t, err := time.ParseInLocation(storyLayout, at, loc)
	if err != nil {
		panic(err)
	}
	return t
}

func InviteCast(f *FakeAuth) {
	for _, m := range Cast {
		f.InviteAs(m.Email, m.ID)
	}
}

type Stage struct {
	// App is without the dev routes.
	App   http.Handler
	Clock *clock.Manual
	Auth  *FakeAuth
	// Model answers the app's Runs, the story's first.
	Model  *Router
	Settle func()
}

// Play expects the cast invited and the clock before Start. It fails on the first post
// the app refuses, naming it.
func Play(ctx context.Context, st Stage) error {
	return playStory(ctx, st, []CastMember{Regular, Italian, FridayOut, FridayOutItalian}, true)
}

// PlayKitchens plays the regular User's part of the story for each of `kitchens`, in
// their own Language, and no one else's: the Demo Kitchens. It expects them invited and
// the clock before Start.
func PlayKitchens(ctx context.Context, st Stage, kitchens []CastMember) error {
	return playStory(ctx, st, kitchens, false)
}

// playStory plays the regular User's part for each of `twinMembers`, and the rest of the
// cast's only with `everyone`.
func playStory(ctx context.Context, st Stage, twinMembers []CastMember, everyone bool) error {
	p := &play{st: st, loc: st.Clock.Now().Location()}
	cast := func(m CastMember) *actor {
		return &actor{play: p, member: m, language: m.Language, browser: newBrowser(ctx, st.App, m.Email), absent: !everyone}
	}
	delivered, ready, chosen, stress, recounted := cast(JustDelivered), cast(ReadyToPlan), cast(LanguageChosen), cast(Stress), cast(Recounted)
	noted, replanned := cast(Noted), cast(Replanned)
	var twins []*actor
	for _, m := range twinMembers {
		a := cast(m)
		a.absent = false
		a.twoLunchesPreparedOn = "2026-11-25"
		twins = append(twins, a)
	}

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
	currentCycleIDs := map[*actor]string{}
	for _, a := range twins {
		id := a.opensCycle("2026-11-22", "10:00", "12:00", "2026-11-28")
		currentCycleIDs[a] = id
		// Removed on Monday, it leaves Saturday's dinner empty: the demo's script then
		// has where to move Friday's.
		a.logs("2026-11-28", "dinner", "log-meal-out")
		a.do(func() error { return a.plansFromCheck(id, regularSummaries[3].in(a.language), 1) })
		a.rejects(id, regularNote.in(a.language), regularSummaries[4].in(a.language), 1)
		a.approves(id)
		a.marksOrdered(id)
	}
	p.at("2026-11-20 10:00")
	delivered.signsUp()
	delivered.readiesKitchen()
	delivered.breakfastsPreparedOn = "2026-11-25"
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
		a.removesDeviation("2026-11-28", "dinner")
		a.keepsForDinners(regularDinnerOnlyRecipe.in(a.language))
		a.countsAPortionLotToNothing(regularFrozenPortionEaten.in(a.language), domain.Freezer)
	}
	p.at("2026-11-23 10:00")
	stress.signsUpStressed()
	p.at("2026-11-24 21:00")
	for _, a := range twins {
		a.didNotPrepareBreakfast("2026-11-24")
		usedUp := ingredientNamed(regularIngredients, regularUsedUpIngredient[a.language])
		a.counts(usedUp.name.en, usedUp.usual, "0")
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
	recountedUpcoming := recounted.plans("2026-11-29", "10:00", "12:00", "2026-12-05", "The week after.", 1)
	recounted.countsAPortionLotToNothing("", domain.Fridge)
	notedUpcoming := noted.plans("2026-11-29", "10:00", "12:00", "2026-12-05", "A first go at the week after.", 1)
	noted.rejectsAtLength(notedUpcoming)
	noted.approves(notedUpcoming)
	// A breakfast: a lunch's or a dinner's would change what carries over, and the
	// upcoming Cycle's Plan would need a new Plan Proposal.
	noted.logs("2026-11-27", "breakfast", "log-meal-out")
	replanned.signsUp()
	replanned.setsUpProfile()
	replanned.addsIngredients(regularIngredients)
	replanned.writesRecipes(regularRecipes, regularIngredients)
	replannedCycle := replanned.plans("2026-11-29", "10:00", "12:00", "2026-12-05", regularSummaries[0].in(replanned.language), 1)
	replanned.approves(replannedCycle)
	replanned.logs("2026-11-30", "dinner", "log-meal-out")
	replanned.plansAround(replannedCycle, replannedSummary.in(replanned.language), 1)
	p.at("2026-11-25 12:25")
	recounted.failsToPlan(recountedUpcoming)
	p.at(storyNow)
	for _, a := range twins {
		if a.member == FridayOut || a.member == FridayOutItalian {
			a.logs("2026-11-27", "dinner", "log-meal-out")
			a.do(func() error {
				return a.plansBy("", "plan-around-it", nil, currentCycleIDs[a], rulellm.StoryPlan{}) // as a Visitor's Run
			})
		}
	}
	stress.leavesARunGoing()
	return p.err
}

// play's steps do nothing after its first error.
type play struct {
	st  Stage
	loc *time.Location
	err error
}

// at beats on the way.
func (p *play) at(when string) {
	if p.err == nil {
		p.st.Clock.Set(storyTime(when, p.loc))
	}
}

type actor struct {
	play     *play
	member   CastMember
	language domain.Language
	browser  *browser
	absent   bool
	// breakfastsPreparedOn is the date whose dinner their Plans prepare the next two
	// breakfasts at too, "" for none.
	breakfastsPreparedOn string
	// twoLunchesPreparedOn is the date whose lunch their Plans prepare the lunch two days
	// on at too, "" for none.
	twoLunchesPreparedOn string
}

func (a *actor) do(step func() error) {
	if a.absent || a.play.err != nil {
		return
	}
	if err := step(); err != nil {
		a.play.err = fmt.Errorf("%s at %s: %w", a.member.Email, a.play.st.Clock.Now().Format(storyLayout), err)
	}
}

func (a *actor) signsUp() {
	a.do(func() error {
		if err := a.browser.signIn(a.play.st.Auth); err != nil {
			return err
		}
		_, err := a.browser.submit("/language", "language", url.Values{"language": {string(a.language)}})
		return err
	})
}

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

type profileForm struct {
	id  string
	set url.Values
}

func (a *actor) fillsProfile(forms []profileForm) {
	for _, f := range forms {
		a.do(func() error {
			_, err := a.browser.submit("/profile", f.id, f.set)
			return err
		})
	}
}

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

func (a *actor) writesRecipes(recipes []storyRecipe, ingredients []storyIngredient) {
	for _, r := range recipes {
		a.do(func() error {
			_, err := a.browser.post("/recipes", r.form(a.language, ingredients))
			return err
		})
	}
}

// readiesKitchen gives the kitchen ReadyKitchen gives.
func (a *actor) readiesKitchen() { a.do(func() error { return readyKitchen(a.browser) }) }

// ingredientID reads the id from the link of the Ingredient's row on the
// Ingredients page.
func (a *actor) ingredientID(en string) (string, error) {
	name := ingredientNamed(regularIngredients, en).name.in(a.language)
	href, err := a.browser.link("/ingredients", name)
	if err != nil {
		return "", err
	}
	return idIn(href, "/ingredients/")
}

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

func (a *actor) addsPortions(name, howMany string, location domain.StorageLocation) {
	a.do(func() error {
		_, err := a.browser.submit("/kitchen/portions", "portions-form", url.Values{
			"name": {name}, "how_many": {howMany}, "location": {string(location)},
			"kcal": {"620"}, "protein": {"32"}, "carbs": {"50"}, "fat": {"28"},
		})
		return err
	})
}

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

var cyclePath = regexp.MustCompile(`^/plan/cycles/(\d+)`)

// plans plans the Cycle from its Kitchen Check into a pending Plan Proposal summed up as
// `summary`, its Recipes at `size`.
func (a *actor) plans(delivery, from, to, ends, summary string, size float64) (cycleID string) {
	cycleID = a.opensCycle(delivery, from, to, ends)
	a.do(func() error { return a.plansFromCheck(cycleID, summary, size) })
	return cycleID
}

func (a *actor) opensCycle(delivery, from, to, ends string) (cycleID string) {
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
		return nil
	})
	return cycleID
}

func (a *actor) plansFromCheck(cycleID, summary string, size float64) error {
	return a.plansBy("/check", "plan-cycle", nil, cycleID, a.storyPlan(summary, size))
}

func (a *actor) storyPlan(summary string, size float64) rulellm.StoryPlan {
	return rulellm.StoryPlan{Summary: summary, Size: size, BreakfastsPreparedOn: a.breakfastsPreparedOn, TwoLunchesPreparedOn: a.twoLunchesPreparedOn}
}

// plansBy submits `form`, on the Cycle's page at `under`, which starts a planning Run.
func (a *actor) plansBy(under, form string, set url.Values, cycleID string, plan rulellm.StoryPlan) error {
	a.play.st.Model.QueueModel(a.member.ID, rulellm.LLM{Story: plan}, rulellm.MaxPlanningTurns)
	run, err := a.browser.submit("/plan/cycles/"+cycleID+under, form, set)
	if err != nil {
		return err
	}
	return a.proposed(cycleID, run)
}

// proposed checks the Run left a pending Plan Proposal on the Cycle.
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

// settles drops the turns any of the actor's Runs left unasked, so the configured model
// answers their next Run.
func (a *actor) settles() {
	a.play.st.Settle()
	a.play.st.Model.Forget(a.member.ID)
}

func (a *actor) failsToPlan(cycleID string) {
	a.do(func() error {
		a.play.st.Model.Queue(a.member.ID, fakellm.Reply("I can't fill every Slot with what the kitchen holds."))
		_, err := a.browser.submit("/plan/cycles/"+cycleID+"/check", "plan-cycle", nil)
		a.settles()
		return err
	})
}

func (a *actor) approves(cycleID string) {
	a.do(func() error {
		_, err := a.browser.submit("/plan/cycles/"+cycleID, "approve", nil)
		return err
	})
}

// rejects plans the Cycle again into a Plan Proposal summed up as `summary`, its Recipes
// at `size`.
func (a *actor) rejects(cycleID, note, summary string, size float64) {
	a.do(func() error {
		return a.plansBy("", "reject", url.Values{"note": {note}}, cycleID, a.storyPlan(summary, size))
	})
}

// plansAround plans the Cycle around its reported changes into a Plan Proposal summed up
// as `summary`, its Recipes at `size`.
func (a *actor) plansAround(cycleID, summary string, size float64) {
	a.do(func() error { return a.plansBy("", "plan-around-it", nil, cycleID, a.storyPlan(summary, size)) })
}

func (a *actor) marksOrdered(cycleID string) {
	a.do(func() error {
		_, err := a.browser.submit("/plan/cycles/"+cycleID+"/grocery-list", "mark-ordered", nil)
		return err
	})
}

// logs logs a Deviation on the `kind` of Slot on the day `on`, YYYY-MM-DD, with `form` as
// it is shown: "log-meal-out" or "log-skipped".
func (a *actor) logs(on, kind, form string) {
	a.do(func() error {
		_, err := a.browser.submit("/plan/slots/"+on+"/"+kind+"/deviation", form, nil)
		return err
	})
}

func (a *actor) removesDeviation(on, kind string) {
	a.do(func() error {
		_, err := a.browser.submit("/plan/slots/"+on+"/"+kind+"/deviation", "remove-deviation", nil)
		return err
	})
}

// didNotPrepareBreakfast logs not prepared the Prep Session of the breakfast on the day
// `on`, YYYY-MM-DD, which fills nothing later.
func (a *actor) didNotPrepareBreakfast(on string) {
	a.do(func() error {
		page, err := a.browser.get("/plan/slots/" + on + "/breakfast/deviation")
		if err != nil {
			return err
		}
		links, err := htmlpage.FindHrefs(page, "/plan/prep-sessions/")
		if err != nil {
			return err
		}
		i := slices.IndexFunc(links, func(l string) bool { return strings.Contains(l, "/not-prepared") })
		if i < 0 {
			return errors.New("the breakfast's page shows no Prep Session to log not prepared")
		}
		path := links[i]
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

// countsAPortionLotToNothing counts the first Portion Lot named `name` at `location`, or
// of any name for "".
func (a *actor) countsAPortionLotToNothing(name string, location domain.StorageLocation) {
	a.do(func() error {
		page, err := a.browser.get("/kitchen")
		if err != nil {
			return err
		}
		lots, err := htmlpage.FindHrefs(page, "/kitchen/portions/movements?")
		if err != nil {
			return err
		}
		for _, lot := range lots {
			if !strings.Contains(lot, "location="+string(location)) {
				continue
			}
			if page, err = a.browser.get(lot); err != nil {
				return err
			}
			if !strings.Contains(pageText(page), name) {
				continue
			}
			links, err := htmlpage.FindHrefs(page, "/kitchen/portions/count?")
			if err != nil || links == nil {
				return cmp.Or(err, fmt.Errorf("%s has no link to count", lot))
			}
			_, err = a.browser.submit(links[0], "count-form", url.Values{"stated": {"0"}})
			return err
		}
		return fmt.Errorf("the kitchen holds no Portion Lot %q in the %s", name, location)
	})
}

func (a *actor) keepsForDinners(recipeName string) {
	a.do(func() error {
		recipe, err := a.browser.link("/recipes", recipeName)
		if err != nil {
			return err
		}
		_, err = a.browser.submit(recipe+"/edit", "recipe-form", url.Values{"slots": {"dinner"}})
		return err
	})
}

// paste is the Run's id.
func (a *actor) paste(text string, steps ...fakellm.Step) (string, error) {
	a.play.st.Model.Queue(a.member.ID, steps...)
	to, err := a.browser.submit("/recipes/paste", "paste-form", url.Values{"text": {text}})
	if err != nil {
		return "", err
	}
	return idIn(to, "/runs/")
}

// pastes leaves the Recipe Draft pending.
func (a *actor) pastes(text string) {
	a.do(func() error {
		a.play.st.Model.QueueModel(a.member.ID, rulellm.LLM{}, 2)
		if _, err := a.browser.submit("/recipes/paste", "paste-form", url.Values{"text": {text}}); err != nil {
			return err
		}
		a.settles()
		return nil
	})
}

// pastesFailing's Run fails, the model unreachable.
func (a *actor) pastesFailing(text string) {
	a.do(func() error {
		_, err := a.paste(text, fakellm.Fail(errors.New("the model is unreachable")))
		a.settles()
		return err
	})
}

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

// rejectsAtLength leaves the ninth Plan Proposal pending.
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
	a.do(func() error {
		_, err := a.paste("Something too long to read", fakellm.Respond(agent.Response{
			StopReason: agent.StopMaxTokens,
			Content:    []agent.Block{{Type: agent.BlockText}},
			Usage:      agent.Usage{Input: 1500, Output: 64000, Thinking: 61000, Ceiling: 64000},
		}).Thinks("**Reading the text**\n\nIt names no ingredients and no steps. ", "I'll try reading it as a list of steps, one at a time."))
		a.settles()
		return err
	})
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

// leavesARunGoing must be the story's last step, as no Settle can wait for it.
func (a *actor) leavesARunGoing() {
	a.do(func() error {
		_, err := a.paste("A recipe still being read", fakellm.Hang().Thinks("**Reading the recipe**\n\n", "It has no quantities: I'll estimate them from how many it serves."))
		return err
	})
}

// stressIngredients are the regular User's and 35 more, some with 40-character names.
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
