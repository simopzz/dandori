package apptest

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
)

// Scenario is a test told as Given/When/Then over the app's clock: it moves the clock
// (At, NextDay), acts as the User would (Open), and checks what the User sees (Sees).
// Each step goes on a timeline, which a failed test prints.
type Scenario struct {
	*Harness
	t        testing.TB
	page     Response
	timeline []string
}

// NewScenario's clock stands at the start of Monday 2 November 2026, unless an option
// sets it, until a step moves it.
func NewScenario(t testing.TB, opts ...Option) *Scenario {
	t.Helper()
	return Start(t, opts...).NewScenario(t)
}

// NewScenario drops the browser's cookies, the last scenario's too, so an app's scenarios
// run one after the other. The clock and the data stay as they were.
func (h *Harness) NewScenario(t testing.TB) *Scenario {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	h.Client.Jar = jar
	s := &Scenario{Harness: h, t: t}
	s.record("starts")
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("timeline:\n%s", strings.Join(s.timeline, "\n"))
		}
	})
	return s
}

// At moves the clock forward to `when`: a weekday and a time, "Tue 10:00", the next one
// from now (or now itself), or a date and a time, "2026-11-03 10:00". The clock never
// moves back.
func (s *Scenario) At(when string) {
	s.t.Helper()
	now := s.Clock.Now()
	var next time.Time
	if day, timeOfDay, ok := strings.Cut(when, " "); ok && len(day) == 3 {
		wd, ok := weekdays[day]
		hm, err := time.Parse("15:04", timeOfDay)
		if !ok || err != nil {
			s.t.Fatalf("At(%q): want a weekday and a time, such as \"Tue 10:00\"", when)
		}
		next = time.Date(now.Year(), now.Month(), now.Day(), hm.Hour(), hm.Minute(), 0, 0, now.Location())
		next = next.AddDate(0, 0, (int(wd)-int(next.Weekday())+7)%7)
		if next.Before(now) {
			next = next.AddDate(0, 0, 7)
		}
	} else {
		at, err := time.ParseInLocation("2006-01-02 15:04", when, now.Location())
		if err != nil {
			s.t.Fatalf("At(%q): want a weekday and a time, \"Tue 10:00\", or a date and a time, \"2026-11-03 10:00\"", when)
		}
		if at.Before(now) {
			s.t.Fatalf("At(%q) is before now, %s: the clock never moves back", when, now.Format(stamp))
		}
		next = at
	}
	s.Clock.Set(next)
	s.record("at " + when)
}

var weekdays = map[string]time.Weekday{
	"Sun": time.Sunday, "Mon": time.Monday, "Tue": time.Tuesday, "Wed": time.Wednesday,
	"Thu": time.Thursday, "Fri": time.Friday, "Sat": time.Saturday,
}

func (s *Scenario) NextDay() {
	s.Clock.Set(s.Clock.Now().AddDate(0, 0, 1))
	s.record("next day")
}

// Open keeps the page for the checks that follow.
func (s *Scenario) Open(path string) {
	s.t.Helper()
	s.page = s.Get(s.t, path)
	s.record(fmt.Sprintf("opens %s: %d", path, s.page.StatusCode))
	if s.page.StatusCode != http.StatusOK {
		s.t.Fatalf("GET %s status = %d, want 200:\n%s", path, s.page.StatusCode, s.page.Body)
	}
}

// IsAt checks where any redirect led.
func (s *Scenario) IsAt(path string) {
	s.t.Helper()
	if s.page.Path != path {
		s.record(fmt.Sprintf("is not at %s but %s", path, s.page.Path))
		s.t.Fatalf("the page is at %s, want %s", s.page.Path, path)
	}
	s.record("is at " + path)
}

// Invite is as from Supabase's dashboard.
func (s *Scenario) Invite(email string) {
	s.Harness.Invite(email)
	s.record("invites " + email)
}

func (s *Scenario) AsksForALink(email string) {
	s.t.Helper()
	s.page = s.AskForLink(s.t, email)
	s.record(fmt.Sprintf("asks for a link for %s: %d %s", email, s.page.StatusCode, s.page.Path))
}

func (s *Scenario) Page() Response { return s.page }

// SignsIn signs the invited `email` in, landing on Today, or at a first sign-in on the
// Language choice.
func (s *Scenario) SignsIn(email string) {
	s.t.Helper()
	s.page = s.SignIn(s.t, email)
	s.record(fmt.Sprintf("signs in as %s: %d %s", email, s.page.StatusCode, s.page.Path))
	if s.page.StatusCode != http.StatusOK {
		s.t.Fatalf("signing in as %s landed on %s with status %d, want 200:\n%s", email, s.page.Path, s.page.StatusCode, s.page.Body)
	}
}

// ChoosesLanguage needs the Language choice open, as at a first sign-in.
func (s *Scenario) ChoosesLanguage(name string) {
	s.t.Helper()
	s.page = s.ChooseLanguage(s.t, s.page, name)
	s.record(fmt.Sprintf("chooses %s: %d %s", name, s.page.StatusCode, s.page.Path))
}

// ChangesLanguage needs the Profile open.
func (s *Scenario) ChangesLanguage(name string) {
	s.t.Helper()
	form := Choose(s.t, s.page.Body, "profile-language", name)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("changes the Language to %s: %d %s", name, s.page.StatusCode, s.page.Path))
}

// SwitchesTo signs out from the Profile and signs the invited `email` in, as another User
// sharing the browser.
func (s *Scenario) SwitchesTo(email string) {
	s.t.Helper()
	s.Open("/profile")
	s.SignsOut()
	s.SignsIn(email)
}

func (s *Scenario) Follows(text string) {
	s.t.Helper()
	s.page = s.Get(s.t, Link(s.t, s.page.Body, text))
	s.record(fmt.Sprintf("follows %q: %d %s", text, s.page.StatusCode, s.page.Path))
}

func (s *Scenario) SignsOut() {
	s.t.Helper()
	form := Form(s.t, s.page.Body, "sign-out")
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("signs out: %d %s", s.page.StatusCode, s.page.Path))
}

func (s *Scenario) Sees(want string) {
	s.t.Helper()
	if shown := Text(s.page.Body); !strings.Contains(shown, want) {
		s.record(fmt.Sprintf("does not see %q", want))
		s.t.Errorf("%s does not show %q: %s", s.page.Path, want, shown)
		return
	}
	s.record(fmt.Sprintf("sees %q", want))
}

func (s *Scenario) DoesNotSee(unwanted string) {
	s.t.Helper()
	if shown := Text(s.page.Body); strings.Contains(shown, unwanted) {
		s.record(fmt.Sprintf("sees %q", unwanted))
		s.t.Errorf("%s shows %q: %s", s.page.Path, unwanted, shown)
		return
	}
	s.record(fmt.Sprintf("does not see %q", unwanted))
}

// DoesNotSeeSection is for when the heading's words show elsewhere on the page too (a
// Storage Location's name in a sheet).
func (s *Scenario) DoesNotSeeSection(title string) {
	s.t.Helper()
	if strings.Contains(s.page.Body, `<h2 class="section-heading">`+title+`</h2>`) {
		s.record(fmt.Sprintf("sees Section %q", title))
		s.t.Errorf("%s shows a Section %q", s.page.Path, title)
		return
	}
	s.record(fmt.Sprintf("does not see Section %q", title))
}

func (s *Scenario) SeesInSection(title, want string) {
	s.t.Helper()
	if shown := SectionText(s.t, s.page.Body, title); !strings.Contains(shown, want) {
		s.record(fmt.Sprintf("does not see %q in Section %q", want, title))
		s.t.Errorf("%s's Section %q does not show %q: %s", s.page.Path, title, want, shown)
		return
	}
	s.record(fmt.Sprintf("sees %q in Section %q", want, title))
}

// DoesNotSeeInSection passes when the page has no such Section.
func (s *Scenario) DoesNotSeeInSection(title, unwanted string) {
	s.t.Helper()
	if shown := SectionText(s.t, s.page.Body, title); strings.Contains(shown, unwanted) {
		s.record(fmt.Sprintf("sees %q in Section %q", unwanted, title))
		s.t.Errorf("%s's Section %q shows %q: %s", s.page.Path, title, unwanted, shown)
		return
	}
	s.record(fmt.Sprintf("does not see %q in Section %q", unwanted, title))
}

func (s *Scenario) SeesNotice(want string) {
	s.t.Helper()
	notices := Notices(s.t, s.page.Body)
	if !slices.Contains(notices, want) {
		s.record(fmt.Sprintf("does not see the Notice %q", want))
		s.t.Errorf("%s shows no Notice %q, only %q", s.page.Path, want, notices)
		return
	}
	s.record(fmt.Sprintf("sees the Notice %q", want))
}

func (s *Scenario) SeesNoNotice() {
	s.t.Helper()
	if notices := Notices(s.t, s.page.Body); len(notices) > 0 {
		s.record(fmt.Sprintf("sees the Notices %q", notices))
		s.t.Errorf("%s shows the Notices %q, want none", s.page.Path, notices)
		return
	}
	s.record("sees no Notice")
}

const stamp = "Mon 2 Jan 15:04"

func (s *Scenario) record(step string) {
	s.timeline = append(s.timeline, s.Clock.Now().Format(stamp)+"  "+step)
}

// IngredientFormValues left "" are posted blank.
type IngredientFormValues struct {
	Name, Unit, UsualLocation               string
	Kcal, Protein, Carbs, Fat, Fibre, Sugar string
	UseFromFrozen, Staple                   bool
}

func (ing IngredientFormValues) Fill(f FormData) {
	for field, v := range map[string]string{
		"name": ing.Name, "unit": ing.Unit, "usual": ing.UsualLocation,
		"kcal": ing.Kcal, "protein": ing.Protein, "carbs": ing.Carbs, "fat": ing.Fat,
		"fibre": ing.Fibre, "sugar": ing.Sugar,
	} {
		f.Values.Set(field, v)
	}
	f.Values.Del("staple")
	if ing.Staple {
		f.Values.Set("staple", "on")
	}
	f.Values.Del("use_from_frozen")
	if ing.UseFromFrozen {
		f.Values.Set("use_from_frozen", "on")
	}
}

// AddsIngredient uses the add form on the page open, or else the add page the Ingredients
// page's + goes to, posted as a browser without htmx.
func (s *Scenario) AddsIngredient(ing IngredientFormValues) {
	s.t.Helper()
	if !strings.Contains(s.page.Body, `id="ingredient-add"`) {
		s.Open("/ingredients/new")
	}
	form := Form(s.t, s.page.Body, "ingredient-add")
	ing.Fill(form)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("adds the Ingredient %q: %d %s", ing.Name, s.page.StatusCode, s.page.Path))
}

// PortionLotFormValues left blank stay blank.
type PortionLotFormValues struct {
	Name, HowMany, Location, Kcal, Protein, Carbs, Fat, Fibre, Sugar, Note string
}

// AddsPortions posts as a browser without htmx.
func (s *Scenario) AddsPortions(p PortionLotFormValues) {
	s.t.Helper()
	s.Open("/kitchen/portions")
	form := Form(s.t, s.page.Body, "portions-form")
	for field, v := range map[string]string{
		"name": p.Name, "how_many": p.HowMany, "location": p.Location, "kcal": p.Kcal, "protein": p.Protein,
		"carbs": p.Carbs, "fat": p.Fat, "fibre": p.Fibre, "sugar": p.Sugar, "note": p.Note,
	} {
		form.Values.Set(field, v)
	}
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("adds %s of the Portions %q: %d %s", p.HowMany, p.Name, s.page.StatusCode, s.page.Path))
}

// EditsIngredient uses the page open or the Ingredient's page, opened from the
// Ingredients' list there, setting every field to `ing`'s, posted as a browser
// without htmx.
func (s *Scenario) EditsIngredient(name string, ing IngredientFormValues) {
	s.t.Helper()
	s.opensIngredientUnlessOpen(name)
	form := IngredientEditForm(s.t, s.page.Body, name)
	ing.Fill(form)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("edits the Ingredient %q to %q: %d %s", name, ing.Name, s.page.StatusCode, s.page.Path))
}

// DeletesIngredient follows Delete to the step that asks first and confirms there, as a
// browser without htmx, from the page open or the Ingredient's page.
func (s *Scenario) DeletesIngredient(name string) {
	s.t.Helper()
	s.opensIngredientUnlessOpen(name)
	href, _ := IngredientDeleteLink(s.t, s.page.Body, name)
	form := Form(s.t, s.Get(s.t, href).Body, "remove-step")
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("deletes the Ingredient %q: %d %s", name, s.page.StatusCode, s.page.Path))
}

// OpensIngredient follows its line in the list on the page open, as a browser
// without htmx.
func (s *Scenario) OpensIngredient(name string) {
	s.t.Helper()
	href := IngredientLink(s.t, s.page.Body, name)
	s.page = s.Get(s.t, href)
	s.record(fmt.Sprintf("opens the Ingredient %q: %d %s", name, s.page.StatusCode, s.page.Path))
}

// opensIngredientUnlessOpen does nothing when the page is already its edit form, holding
// that name.
func (s *Scenario) opensIngredientUnlessOpen(name string) {
	s.t.Helper()
	if !HasIngredientEditForm(s.t, s.page.Body, name) {
		s.OpensIngredient(name)
	}
}

// Submits posts the form on the page open as it is shown, as a browser without htmx.
func (s *Scenario) Submits(id string) {
	s.t.Helper()
	form := Form(s.t, s.page.Body, id)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("submits %s: %d %s", id, s.page.StatusCode, s.page.Path))
}

// UndoesFromNotice submits the first floating Notice's form, Undo, as a browser
// without htmx.
func (s *Scenario) UndoesFromNotice() {
	s.t.Helper()
	form := NoticeForm(s.t, s.page.Body)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("presses %s on a Notice: %d %s", form.Button, s.page.StatusCode, s.page.Path))
}

// SubmitsWith posts as a browser without htmx.
func (s *Scenario) SubmitsWith(id string, set map[string]string) {
	s.t.Helper()
	form := Form(s.t, s.page.Body, id)
	for name, v := range set {
		form.Values.Set(name, v)
	}
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("submits %s with %v: %d %s", id, set, s.page.StatusCode, s.page.Path))
}

// SearchesIngredients uses the page's search form, as a browser without htmx.
func (s *Scenario) SearchesIngredients(query string) {
	s.t.Helper()
	form := Form(s.t, s.page.Body, "ingredient-search")
	form.Values.Set("q", query)
	s.page = s.Get(s.t, form.Action+"?"+form.Values.Encode())
	s.record(fmt.Sprintf("searches the Ingredients for %q: %d %s", query, s.page.StatusCode, s.page.Path))
}

// SearchesRecipes uses the page's search form, as a browser without htmx.
func (s *Scenario) SearchesRecipes(query string) {
	s.t.Helper()
	form := Form(s.t, s.page.Body, "recipe-search")
	form.Values.Set("q", query)
	s.page = s.Get(s.t, form.Action+"?"+form.Values.Encode())
	s.record(fmt.Sprintf("searches the Recipes for %q: %d %s", query, s.page.StatusCode, s.page.Path))
}

// IsRefused checks for 422.
func (s *Scenario) IsRefused() {
	s.t.Helper()
	if s.page.StatusCode != http.StatusUnprocessableEntity {
		s.record(fmt.Sprintf("is not refused: %d", s.page.StatusCode))
		s.t.Fatalf("the post answered %d, want 422:\n%s", s.page.StatusCode, s.page.Body)
	}
	s.record("is refused")
}

// Moves leaves the default quantity when `quantity` is blank.
func (s *Scenario) Moves(link, quantity, to, note string) {
	s.t.Helper()
	s.OpensKitchenRowWith(link)
	s.Follows(link)
	form := Form(s.t, s.page.Body, "move-form")
	if quantity != "" {
		form.Values.Set("quantity", quantity)
	}
	form.Values.Set("to", to)
	form.Values.Set("note", note)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("%s: %s to %q: %d %s", link, quantity, to, s.page.StatusCode, s.page.Path))
}

// CountsAgainASecondAhead stands in for a Count that took hold of the kitchen first with
// a clock a second ahead of the app's: it repeats the ledger's one Count a second after
// it, changing nothing.
func (s *Scenario) CountsAgainASecondAhead() {
	s.t.Helper()
	s.Exec(s.t, `
		INSERT INTO movement (user_id, happened_at, ingredient_id, storage_location, change,
			cause_kind, believed, stated, assumed, unit)
		SELECT user_id, happened_at + interval '1 second', ingredient_id, storage_location, 0,
			'counted', stated, stated, false, unit
		FROM movement`)
	s.record("counts again, a second ahead")
}

// Counts keeps the usual Storage Location unless `location` is given, posted as a browser
// without htmx.
func (s *Scenario) Counts(name, location, stated, note string) {
	s.t.Helper()
	s.Open("/kitchen/count")
	s.Follows(name)
	form := Form(s.t, s.page.Body, "count-form")
	if location != "" {
		form.Values.Set("location", location)
	}
	form.Values.Set("stated", stated)
	form.Values.Set("note", note)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("counts %s of %s in %q: %d %s", stated, name, location, s.page.StatusCode, s.page.Path))
}

// LinkQuery opens the Kitchen row whose page has the link showing `text`, such as "Count
// lasagne in the freezer", and is that link's query.
func (s *Scenario) LinkQuery(text string) string {
	s.t.Helper()
	s.OpensKitchenRowWith(text)
	_, query, ok := strings.Cut(Link(s.t, s.page.Body, text), "?")
	if !ok {
		s.t.Fatalf("the link %q has no query", text)
	}
	s.record(fmt.Sprintf("reads the query of %q: %s", text, query))
	return query
}

// OpensKitchenRowWith opens, as a browser without htmx, the first Kitchen row whose page
// has the link `text`, as a User opens a Stock Item or a Portion Lot to Count or Move it.
func (s *Scenario) OpensKitchenRowWith(text string) {
	s.t.Helper()
	s.Open("/kitchen")
	for _, href := range RowLinks(s.t, s.page.Body) {
		if page := s.Get(s.t, href); HasLink(s.t, page.Body, text) {
			s.page = page
			s.record(fmt.Sprintf("opens the Kitchen row with %q: %d %s", text, page.StatusCode, page.Path))
			return
		}
	}
	s.record(fmt.Sprintf("finds no Kitchen row with %q", text))
	s.t.Fatalf("no row of the Kitchen page opens a page with a link showing %q", text)
}

// CountsPortions posts as a browser without htmx.
func (s *Scenario) CountsPortions(link, stated, note string) {
	s.t.Helper()
	s.OpensKitchenRowWith(link)
	s.Follows(link)
	form := Form(s.t, s.page.Body, "count-form")
	form.Values.Set("stated", stated)
	form.Values.Set("note", note)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("%s: %s: %d %s", link, stated, s.page.StatusCode, s.page.Path))
}

// Discards posts as a browser without htmx.
func (s *Scenario) Discards(link, quantity, note string) {
	s.t.Helper()
	s.OpensKitchenRowWith(link)
	s.Follows(link)
	form := Form(s.t, s.page.Body, "discard-form")
	form.Values.Set("quantity", quantity)
	form.Values.Set("note", note)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("%s: %s: %d %s", link, quantity, s.page.StatusCode, s.page.Path))
}

// RecipeIngredientFormValues hold the rest of a new Ingredient
// when ConfirmsNewIngredient.
type RecipeIngredientFormValues struct {
	IngredientFormValues
	Quantity              string
	ConfirmsNewIngredient bool
}

// RecipeFormValues tick the kinds of Slot and of appliance by code.
type RecipeFormValues struct {
	Name, PortionsAsWritten, ActiveMinutes, TotalMinutes string
	Slots, Appliances, Steps                             []string
	Ingredients                                          []RecipeIngredientFormValues
}

func (r RecipeFormValues) Fill(f FormData) {
	for field, v := range map[string]string{
		"name": r.Name, "portions": r.PortionsAsWritten, "active": r.ActiveMinutes, "total": r.TotalMinutes,
	} {
		f.Values.Set(field, v)
	}
	f.Values["slots"], f.Values["appliances"], f.Values["steps"] = r.Slots, r.Appliances, r.Steps
	for field := range f.Values {
		if strings.HasPrefix(field, "ing_") {
			f.Values.Del(field)
		}
	}
	for i, row := range r.Ingredients {
		set := func(field, v string) { f.Values.Set(fmt.Sprintf("ing_%s_%d", field, i), v) }
		set("name", row.Name)
		set("quantity", row.Quantity)
		if !row.ConfirmsNewIngredient {
			continue
		}
		set("new", "true")
		for field, v := range map[string]string{
			"unit": row.Unit, "usual": row.UsualLocation, "kcal": row.Kcal, "protein": row.Protein,
			"carbs": row.Carbs, "fat": row.Fat, "fibre": row.Fibre, "sugar": row.Sugar,
		} {
			set(field, v)
		}
		if row.Staple {
			set("staple", "on")
		}
		if row.UseFromFrozen {
			set("use_from_frozen", "on")
		}
	}
}

// WritesRecipe posts as a browser without htmx.
func (s *Scenario) WritesRecipe(r RecipeFormValues) {
	s.t.Helper()
	s.Open("/recipes/new")
	s.PostsRecipeForm(r)
}

// PostsRecipeForm posts the Recipe form on the page open.
func (s *Scenario) PostsRecipeForm(r RecipeFormValues) {
	s.t.Helper()
	form := Form(s.t, s.page.Body, "recipe-form")
	r.Fill(form)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("writes the Recipe %q: %d %s", r.Name, s.page.StatusCode, s.page.Path))
}

// PastesRecipe reloads the Run's page once the Run has ended.
func (s *Scenario) PastesRecipe(text string) {
	s.t.Helper()
	s.StartsPastingRecipe(text)
	s.Settle()
	s.Open(s.page.Path)
}

// StartsPastingRecipe lands on the Run's page, the Run going.
func (s *Scenario) StartsPastingRecipe(text string) {
	s.t.Helper()
	s.Open("/recipes/paste")
	form := Form(s.t, s.page.Body, "paste-form")
	form.Values.Set("text", text)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("pastes a recipe: %d %s", s.page.StatusCode, s.page.Path))
}

// Restarts keeps the database, as after a crash.
func (s *Scenario) Restarts() {
	s.t.Helper()
	s.Restart(s.t)
	s.record("restarts Dandori")
}

// CancelsRun's `form` is the cancel form the Run's page showed.
func (s *Scenario) CancelsRun(form FormData) {
	s.t.Helper()
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("cancels the Run: %d %s", s.page.StatusCode, s.page.Path))
}

type TargetsFormValues struct {
	Kcal, Protein, Fibre, Sugar, Tolerance string
}

func (targets TargetsFormValues) Fill(f FormData) {
	for field, v := range map[string]string{
		"kcal": targets.Kcal, "protein": targets.Protein, "fibre": targets.Fibre,
		"sugar": targets.Sugar, "tolerance": targets.Tolerance,
	} {
		f.Values.Set(field, v)
	}
}

// SavesTargets uses the Profile open, posted as a browser without htmx.
func (s *Scenario) SavesTargets(targets TargetsFormValues) {
	s.t.Helper()
	form := Form(s.t, s.page.Body, "profile-targets")
	targets.Fill(form)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("saves Targets %+v: %d %s", targets, s.page.StatusCode, s.page.Path))
}

type SlotTimesFormValues struct {
	Breakfast, Lunch, Snack, Dinner string
}

func (times SlotTimesFormValues) Fill(f FormData) {
	for field, v := range map[string]string{
		"breakfast": times.Breakfast, "lunch": times.Lunch, "snack": times.Snack, "dinner": times.Dinner,
	} {
		f.Values.Set(field, v)
	}
}

// SavesSlotTimes uses the Profile open, posted as a browser without htmx.
func (s *Scenario) SavesSlotTimes(times SlotTimesFormValues) {
	s.t.Helper()
	form := Form(s.t, s.page.Body, "profile-times")
	times.Fill(form)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("saves Slot times %+v: %d %s", times, s.page.StatusCode, s.page.Path))
}

type MealOutEstimateFormValues struct {
	Kcal, Protein, Carbs, Fat, Fibre, Sugar string
}

func (estimate MealOutEstimateFormValues) Fill(f FormData) {
	for field, v := range map[string]string{
		"kcal": estimate.Kcal, "protein": estimate.Protein, "carbs": estimate.Carbs,
		"fat": estimate.Fat, "fibre": estimate.Fibre, "sugar": estimate.Sugar,
	} {
		f.Values.Set(field, v)
	}
}

// SavesMealOutEstimate uses the Profile open, posted as a browser without htmx.
func (s *Scenario) SavesMealOutEstimate(estimate MealOutEstimateFormValues) {
	s.t.Helper()
	form := Form(s.t, s.page.Body, "profile-meal-out")
	estimate.Fill(form)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("saves the Meal Out estimate %+v: %d %s", estimate, s.page.StatusCode, s.page.Path))
}

// SavesDietaryRestrictions uses the Profile open, posted as a browser without htmx.
func (s *Scenario) SavesDietaryRestrictions(exclusions, allergies string) {
	s.t.Helper()
	form := Form(s.t, s.page.Body, "profile-foods")
	form.Values.Set("exclusions", exclusions)
	form.Values.Set("allergies", allergies)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("saves exclusions %q and allergies %q: %d %s", exclusions, allergies, s.page.StatusCode, s.page.Path))
}

// SavesAppliances ticks `ticked` and unticks the rest, typing `notes` beside them, both
// by code, on the Profile open, posted as a browser without htmx.
func (s *Scenario) SavesAppliances(ticked []string, notes map[string]string) {
	s.t.Helper()
	form := Form(s.t, s.page.Body, "profile-appliances")
	form.Values["appliances"] = ticked
	for code, note := range notes {
		form.Values.Set("note-"+code, note)
	}
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("saves appliances %q with notes %q: %d %s", ticked, notes, s.page.StatusCode, s.page.Path))
}

// SavesPlanningBrief uses the Profile open, posted as a browser without htmx.
func (s *Scenario) SavesPlanningBrief(brief string) {
	s.t.Helper()
	form := Form(s.t, s.page.Body, "profile-brief")
	form.Values.Set("brief", brief)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("saves the Planning Brief %q: %d %s", brief, s.page.StatusCode, s.page.Path))
}

// CycleFormValues are typed in English.
type CycleFormValues struct {
	DeliveryOn, DeliveryFrom, DeliveryTo, Ends string
}

func (c CycleFormValues) Fill(f FormData) {
	for field, v := range map[string]string{"delivery": c.DeliveryOn, "from": c.DeliveryFrom, "to": c.DeliveryTo, "ends": c.Ends} {
		f.Values.Set(field, v)
	}
}

// OpensCycle posts as a browser without htmx.
func (s *Scenario) OpensCycle(c CycleFormValues) {
	s.t.Helper()
	s.Open("/plan/open")
	form := Form(s.t, s.page.Body, "open-cycle")
	c.Fill(form)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("opens a Cycle %+v: %d %s", c, s.page.StatusCode, s.page.Path))
}

// OpensUpcomingCycle follows the link to it with a current Cycle too.
func (s *Scenario) OpensUpcomingCycle() {
	s.t.Helper()
	s.Open("/plan")
	if strings.Contains(Text(s.page.Body), "Upcoming Cycle · ") {
		s.Follows("Upcoming Cycle · ")
	}
}

// DropsCycle follows Drop to the step that asks first and confirms there, as a browser
// without htmx.
func (s *Scenario) DropsCycle() {
	s.t.Helper()
	s.OpensUpcomingCycle()
	s.page = s.Get(s.t, Link(s.t, s.page.Body, "Drop the Cycle"))
	form := Form(s.t, s.page.Body, "remove-step")
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("drops the Cycle: %d %s", s.page.StatusCode, s.page.Path))
}

// PlansCycle confirms the Kitchen Check on the page open as a browser without htmx, and
// reloads the planning Run's page once the Run has ended.
func (s *Scenario) PlansCycle() {
	s.t.Helper()
	s.StartsPlanning()
	s.Settle()
	s.Open(s.page.Path)
}

// RejectsPlanProposal rejects the Plan Proposal on the page open; `note` is none when "".
// It posts as a browser without htmx.
func (s *Scenario) RejectsPlanProposal(note string) {
	s.t.Helper()
	form := Form(s.t, s.page.Body, "reject")
	form.Values.Set("note", note)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("rejects the Plan Proposal with the note %q: %d %s", note, s.page.StatusCode, s.page.Path))
}

// AsksForChanges asks on the page open, landing on the planning Run's page, or the Cycle
// page saying why it can't. It posts as a browser without htmx.
func (s *Scenario) AsksForChanges(note string) {
	s.t.Helper()
	form := Form(s.t, s.page.Body, "ask-for-changes")
	form.Values.Set("note", note)
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("asks for changes with the note %q: %d %s", note, s.page.StatusCode, s.page.Path))
}

// StartsPlanning confirms the Kitchen Check on the page open, landing on the planning
// Run's page, the Run going, or the Kitchen Check saying why it can't plan. It posts as a
// browser without htmx.
func (s *Scenario) StartsPlanning() {
	s.t.Helper()
	form := Form(s.t, s.page.Body, "plan-cycle")
	s.page = s.PostForm(s.t, form.Action, form.Values)
	s.record(fmt.Sprintf("plans the Cycle: %d %s", s.page.StatusCode, s.page.Path))
}

// DraftsPlan scripts the next planning Run to check `plan`, its names turned into the ids
// the Run's prompt gives them, submit it, and sum it up as `summary`. A draft the Plan
// Verdict refuses fails the test with what it breaks.
func (s *Scenario) DraftsPlan(plan Plan, summary string) {
	s.t.Helper()
	t := s.t
	s.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step { return fakellm.CallTool("check_plan", plan.Draft(t, req)) }),
		fakellm.Then(func(req agent.Request) fakellm.Step {
			if verdict := lastToolResult(req); !strings.Contains(verdict, "keeps every hard rule") {
				t.Errorf("the Plan Verdict refuses the Plan %s:\n%s", plan, verdict) // not Fatalf: this runs in the Run's goroutine
			}
			return fakellm.CallTool("submit_plan", map[string]any{"draft_id": 1})
		}),
		fakellm.Reply(summary),
	)
	s.record("the planner will draft " + plan.String())
}

// ApprovesPlanProposal approves on the upcoming Cycle's page, or the Cycle page with none
// upcoming, as a browser without htmx.
func (s *Scenario) ApprovesPlanProposal() {
	s.t.Helper()
	s.OpensUpcomingCycle()
	s.Submits("approve")
	s.SeesNotice("Plan approved.")
}

// ApprovesPlan plans through the Kitchen Check, as DraftsPlan drafts it.
func (s *Scenario) ApprovesPlan(c CycleFormValues, plan Plan) {
	s.t.Helper()
	s.DraftsPlan(plan, "A Plan.")
	s.OpensCycle(c)
	s.PlansCycle()
	s.ApprovesPlanProposal()
}
