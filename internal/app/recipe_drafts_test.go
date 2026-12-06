package app_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"
	"golang.org/x/net/html"

	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/apptest"
)

// kitchenWithLasagneRecipeDraft is a kitchen holding rice, with a parse Run's Recipe
// Draft of submittedLasagne, open on its Run's page.
func kitchenWithLasagneRecipeDraft(t *testing.T) *apptest.Scenario {
	t.Helper()
	s := kitchenWith(t, rice)
	s.Model.Script(fakellm.CallTool("submit_recipe", submittedLasagne()), fakellm.Reply("Done."))
	s.PastesRecipe(pastedLasagne)
	return s
}

// A Recipe Draft opens in the Recipe form holding what was parsed, each new Ingredient's
// proposed values shown to confirm, and accepting it as shown adds the Recipe with its
// new Ingredients and removes the Recipe Draft, which its Run no longer links to.
func TestAcceptingARecipeDraftAddsItAndItsNewIngredients(t *testing.T) {
	s := kitchenWithLasagneRecipeDraft(t)
	run := s.Page().Path

	s.Follows("Recipe Draft")
	s.Sees("Recipe Draft What you pasted")
	draftHolds(t, s, map[string]string{"name": "Lasagne", "ing_name_0": "beef mince", "ing_name_4": "rice"})
	draft := s.Page().Path

	s.Submits("recipe-form")
	s.SeesNotice("Added Lasagne to the Recipe Library.")
	s.Sees("Makes 4 Portions Active 30 min Total 70 min Eaten at Lunch , Dinner Needs oven, hob")
	s.Sees("beef mince 500 g")
	s.Sees("rice 100 g")
	s.Open("/ingredients")
	s.Sees("lasagne sheets")
	s.Sees("olive oil")

	if res := s.Get(t, draft); res.StatusCode != http.StatusNotFound {
		t.Errorf("the accepted Recipe Draft opened with %d, want 404", res.StatusCode)
	}
	s.Open(run)
	if strings.Contains(s.Page().Body, draft) {
		t.Errorf("the Run still links to its accepted Recipe Draft")
	}
	s.Sees("It made a Recipe Draft: Lasagne Added")
}

// A parse Run whose Recipe Draft was added is named by the Recipe, as it is named now,
// and links it, on its page and the Runs page, until the Recipe is deleted: then it keeps
// the name, unlinked.
func TestAParseRunIsNamedByTheRecipeItsDraftWasAddedAs(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Model.Script(fakellm.CallTool("submit_recipe", submittedLasagne()), fakellm.Reply("Done."))
	s.PastesRecipe("From grandma's notebook\n" + pastedLasagne)
	run := s.Page().Path
	s.Follows("Recipe Draft")
	form := apptest.Form(t, s.Page().Body, "recipe-form")
	form.Values.Set("name", "Ragù")
	recipe := s.PostForm(t, form.Action, form.Values).Path

	s.Open(run)
	s.Sees("Ragù")
	s.Sees("It made a Recipe Draft: Ragù Added")
	if got := apptest.Link(t, s.Page().Body, "Ragù"); got != recipe {
		t.Errorf("the Run links its Recipe as %q, want %q", got, recipe)
	}
	s.Open("/runs?q=ragù")
	s.Sees("Ragù Reading a Recipe Made a Recipe Draft Succeeded")

	s.Open(recipe + "/delete")
	s.Submits("remove-step")
	s.Open(run)
	s.Sees("It made a Recipe Draft: Ragù Added")
	if strings.Contains(s.Page().Body, `href="`+recipe+`"`) {
		t.Errorf("the Run still links its deleted Recipe")
	}
}

// A Recipe Draft is corrected in the form before it is accepted: its name, a row removed,
// a row added for a new Ingredient, and a step changed. Only the corrected Recipe lands.
func TestARecipeDraftIsCorrectedBeforeItIsAccepted(t *testing.T) {
	s := kitchenWithLasagneRecipeDraft(t)
	s.Follows("Recipe Draft")

	form := apptest.Form(t, s.Page().Body, "recipe-form")
	form.Values.Set("name", "Beef lasagne")
	form.Values.Set("ing_name_2", "") // chopped tomatoes, cleared to remove it
	form.Values.Set("ing_quantity_2", "")
	for field, v := range map[string]string{
		"name": "tofu", "quantity": "300", "new": "true", "unit": "g", "usual": "fridge",
		"kcal": "120", "protein": "12", "carbs": "2", "fat": "7",
	} {
		form.Values.Set("ing_"+field+"_5", v)
	}
	form.Values["steps"] = []string{"Brown the mince.", "Layer it with the sheets.", "Bake 40 minutes."}
	res := s.PostForm(t, form.Action, form.Values)
	s.Open(res.Path)

	s.Sees("Beef lasagne")
	s.Sees("tofu 300 g")
	s.DoesNotSee("chopped tomatoes")
	s.Sees("Brown the mince. Layer it with the sheets. Bake 40 minutes.")
	s.Open("/ingredients")
	s.Sees("tofu")
	s.DoesNotSee("chopped tomatoes")
}

// Accepting is refused as writing a Recipe is: a name the User has already, with a link
// to it, or a new Ingredient's value cleared. A refused accept changes nothing, and the
// Recipe Draft waits.
func TestARefusedAcceptChangesNothing(t *testing.T) {
	s := kitchenWithLasagneRecipeDraft(t)
	draft := apptest.Link(t, s.Page().Body, "Recipe Draft")
	r := riceBowl()
	r.Name = "lasagne "
	s.WritesRecipe(r)

	s.Open(draft)
	s.Submits("recipe-form")
	s.IsRefused()
	s.Sees("You already have a Recipe with this name: lasagne")

	s.Open(draft)
	form := apptest.Form(t, s.Page().Body, "recipe-form")
	form.Values.Set("name", "Lasagne al forno")
	form.Values.Set("ing_kcal_0", "")
	if res := s.PostForm(t, form.Action, form.Values); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("an accept with a value cleared answered %d, want 422", res.StatusCode)
	}

	s.Open("/ingredients")
	s.DoesNotSee("beef mince")
	s.Open("/recipes")
	s.DoesNotSee("Lasagne al forno")
	s.Open(draft)
	s.Sees("Recipe Draft What you pasted")
}

// A known Ingredient keeps its own values and unit on the Recipe Draft, whatever the
// model proposed for it, and accepting leaves them as they were.
func TestAKnownIngredientKeepsItsValuesAndUnitOnARecipeDraft(t *testing.T) {
	s := kitchenWith(t, rice)
	sub := submittedLasagne()
	ings := sub["ingredients"].([]map[string]any)
	ings[4]["new"] = map[string]any{
		"kcal": 130, "protein_g": 3, "carbs_g": 28, "fat_g": 0.3, "fibre_g": nil, "sugar_g": nil, "usual": "fridge", "staple": false,
	}
	s.Model.Script(fakellm.CallTool("submit_recipe", sub), fakellm.Reply("Done."))
	s.PastesRecipe(pastedLasagne)
	s.Follows("Recipe Draft")

	s.Sees("Quantity (g)")
	form := apptest.Form(t, s.Page().Body, "recipe-form")
	if got := form.Get("ing_kcal_4"); got != "" {
		t.Errorf("the known rice shows the proposed %q kcal", got)
	}
	s.Submits("recipe-form")
	s.SeesNotice("Added Lasagne to the Recipe Library.")
	s.Open("/ingredients")
	s.Sees("rice 350 kcal per 100 g Pantry")
	wantIngredientValues(t, s, "rice", map[string]string{"kcal": "350", "protein": "7"})
}

// Each row of a Recipe Draft gives its quantity's unit, and a new Ingredient's values say
// what they are per.
func TestARecipeDraftRowGivesItsUnitAndWhatItsValuesArePer(t *testing.T) {
	s := kitchenWithLasagneRecipeDraft(t)
	s.Follows("Recipe Draft")

	s.Sees("Quantity (ml) ml Remove olive oil New")
	s.Sees("Per 100 ml, as on the label.")
	s.Sees("Per 100 g, as on the label.")
	// beef mince, lasagne sheets, chopped tomatoes and the known rice
	if n := strings.Count(apptest.Text(s.Page().Body), "Quantity (g)"); n != 4 {
		t.Errorf("%d rows give their quantity in g, want 4", n)
	}
}

// A Recipe Draft shows the text its Run read, to check it against, and folds each new
// Ingredient's row to its name, quantity and New, its values and their basis inside.
func TestARecipeDraftShowsWhatWasPastedAndFoldsItsNewIngredients(t *testing.T) {
	s := kitchenWithLasagneRecipeDraft(t)
	s.Follows("Recipe Draft")

	s.Sees("Recipe Draft What you pasted " + strings.Join(strings.Fields(pastedLasagne), " ") + " Name")
	s.Sees("beef mince New 500 g")
	s.Sees("olive oil New 10 ml")
	if n := strings.Count(s.Page().Body, "Per 100 g, as on the label."); n != 3 {
		t.Errorf("%d new Ingredients give their values per 100 g, want 3", n)
	}
	for field, folds := range map[string]bool{"ing_kcal_0": true, "ing_kcal_3": true, "ing_name_4": false} {
		if folded, open := rowFolded(t, s.Page().Body, field); folded != folds || open {
			t.Errorf("the row of %s is folded %t, open %t", field, folded, open)
		}
	}
}

// A refused Recipe Draft comes back with the refused new Ingredient's row open with why,
// the others still folded, whether posted as htmx or not.
func TestARefusedRecipeDraftOpensTheRefusedRow(t *testing.T) {
	s := kitchenWithLasagneRecipeDraft(t)
	s.Follows("Recipe Draft")
	form := apptest.Form(t, s.Page().Body, "recipe-form")
	form.Values.Set("ing_kcal_1", "")

	for _, post := range []func(testing.TB, string, url.Values) apptest.Response{s.PostForm, s.HTMXPostForm} {
		res := post(t, form.Action, form.Values)
		if res.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("the refused Draft answered %d, want 422", res.StatusCode)
		}
		if _, open := rowFolded(t, res.Body, "ing_kcal_1"); !open {
			t.Errorf("the refused row is closed:\n%s", res.Body)
		}
		if _, open := rowFolded(t, res.Body, "ing_kcal_0"); open {
			t.Errorf("a row refused nothing is open")
		}
		shown := apptest.Text(res.Body)
		if !strings.Contains(shown, "What you pasted") || !strings.Contains(shown, "kcal) Required.") {
			t.Errorf("the refused Draft doesn't show what was pasted and why the row was refused:\n%s", shown)
		}
	}
}

// rowFolded reports whether the control named `field` on `page` is in a row that folds,
// and whether that row is `open`.
func rowFolded(t *testing.T, page, field string) (folded, open bool) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatalf("parse page: %v", err)
	}
	has := func(n *html.Node, key, val string) bool {
		return slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == key && (val == "" || a.Val == val) })
	}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || !has(n, "name", field) {
			continue
		}
		for p := n.Parent; p != nil; p = p.Parent {
			if p.Type == html.ElementNode && p.Data == "details" {
				return true, has(p, "open", "")
			}
		}
		return false, false
	}
	t.Fatalf("page has no control named %s", field)
	return false, false
}

// The sheet a Recipe Draft's Discard opens asks in the User's Language, and its form
// posted as htmx lands on the Library confirming it, as a plain post does.
func TestARecipeDraftIsDiscardedFromItsSheet(t *testing.T) {
	s := kitchenIn(t, "Italiano", rice)
	s.Model.Script(fakellm.CallTool("submit_recipe", submittedLasagne()), fakellm.Reply("Done."))
	s.PastesRecipe(pastedLasagne)
	s.Follows("Bozza di Ricetta")
	sheet := s.HTMXGet(t, apptest.SheetSource(t, s.Page().Body, "Scarta"))
	if shown := apptest.Text(sheet.Body); sheet.StatusCode != http.StatusOK || strings.Contains(sheet.Body, "<html") || !strings.Contains(shown, "Scartare la Bozza di Ricetta Lasagne?") {
		t.Fatalf("the sheet answered %d:\n%s", sheet.StatusCode, sheet.Body)
	}
	step := apptest.Form(t, sheet.Body, "remove-step")
	got := s.HTMXPostForm(t, step.Action, step.Values)
	if got.Path != "/recipes" {
		t.Errorf("discarding from the sheet landed on %s", got.Path)
	}
	if notices := apptest.Notices(t, got.Body); !slices.Equal(notices, []string{"Bozza di Ricetta scartata: Lasagne."}) {
		t.Errorf("discarding from the sheet confirms %q", notices)
	}
}

// Discarding a Recipe Draft asks once, naming it, then removes it and adds nothing, and
// its Run stops linking to it. The Draft's page has no Discard that posts at once.
func TestDiscardingARecipeDraftRemovesIt(t *testing.T) {
	s := kitchenWithLasagneRecipeDraft(t)
	run := s.Page().Path
	s.Follows("Recipe Draft")
	draft := s.Page().Path

	if strings.Contains(s.Page().Body, `action="`+draft+`/discard"`) {
		t.Errorf("the Recipe Draft's page discards it in one post:\n%s", s.Page().Body)
	}
	s.Follows("Discard")
	s.IsAt(draft + "/discard")
	s.Sees("Discard the Recipe Draft Lasagne?")
	s.Submits("remove-step")
	s.IsAt("/recipes")
	s.SeesNotice("Discarded the Recipe Draft Lasagne.")
	s.Sees("No Recipes yet.")
	s.DoesNotSee("Recipe Drafts to check")
	if res := s.Get(t, draft); res.StatusCode != http.StatusNotFound {
		t.Errorf("the discarded Recipe Draft opened with %d, want 404", res.StatusCode)
	}
	s.Open("/ingredients")
	s.DoesNotSee("beef mince")
	s.Open(run)
	if strings.Contains(s.Page().Body, draft) {
		t.Errorf("the Run still links to its discarded Recipe Draft")
	}
	s.Sees("Lasagne")
	s.Sees("It made a Recipe Draft: Lasagne Discarded")
}

// Every Recipe Draft awaiting a check is listed on the Recipe Library, newest first and
// before the Recipes, with the day it was read, until it is accepted or discarded.
func TestRecipeDraftsToCheckAreListedFirstOnTheRecipeLibrary(t *testing.T) {
	s := kitchenWith(t, rice)
	s.WritesRecipe(riceBowl())
	s.Model.Script(fakellm.CallTool("submit_recipe", submittedLasagne()), fakellm.Reply("Done."))
	s.PastesRecipe(pastedLasagne)
	s.At("Wed 18:00")
	curry := submittedLasagne()
	curry["name"] = "Curry"
	s.Model.Script(fakellm.CallTool("submit_recipe", curry), fakellm.Reply("Done."))
	s.PastesRecipe("Curry for 4")

	s.Open("/recipes")
	s.Sees("Recipe Drafts to check Curry read Wed, Nov 4 Waiting for you Lasagne read Mon, Nov 2 Waiting for you Recipes Search Total Per Portion Lunch , Dinner Rice bowl")
	s.Follows("Lasagne")
	s.Sees("Recipe Draft What you pasted")
	s.Submits("recipe-form")
	s.Open("/recipes")
	s.Follows("Curry")
	s.Follows("Discard")
	s.Submits("remove-step")

	s.Open("/recipes")
	s.DoesNotSee("Recipe Drafts to check")
	s.Sees("Lasagne")
}

// A Recipe Draft fixes the User's Language, as a Recipe does.
func TestARecipeDraftFixesTheLanguage(t *testing.T) {
	s := kitchenWith(t)
	sub := submittedLasagne()
	sub["ingredients"] = sub["ingredients"].([]map[string]any)[:4] // all new, so the User has no Ingredient
	s.Model.Script(fakellm.CallTool("submit_recipe", sub), fakellm.Reply("Done."))
	s.PastesRecipe(pastedLasagne)

	s.Open("/profile")
	s.ChangesLanguage("Italiano")
	s.IsRefused()
	s.Sees(msgLanguageStays)
}

// draftHolds checks the Recipe form open on `s` holds each field's value.
func draftHolds(t *testing.T, s *apptest.Scenario, want map[string]string) {
	t.Helper()
	form := apptest.Form(t, s.Page().Body, "recipe-form")
	for field, v := range want {
		if got := strings.Join(form.Values[field], "\n"); got != v { // a field ticked more than once, one per line
			t.Errorf("the form's %s is %q, want %q", field, got, v)
		}
	}
}

// Without JavaScript, a Recipe Draft's Discard reaches the step asking first as a page of
// its own, and confirming there discards it.
func TestBrowserDiscardsARecipeDraftWithoutJS(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	b := h.BrowserWithoutJS(t)
	b.SignUp(t, "ada@example.com")
	b.Open(t, "/ingredients/new")
	fillsIngredient(t, b.Locator("main"), "rice")
	b.SeesNotice(t, "Added rice.")
	h.Model.Script(fakellm.CallTool("submit_recipe", submittedLasagne()), fakellm.Reply("Done."))
	b.Open(t, "/recipes/paste")
	if err := b.Locator(`#paste-form [name="text"]`).Fill(pastedLasagne); err != nil {
		t.Fatalf("paste: %v", err)
	}
	b.Click(t, "Read it")
	if err := b.WaitForURL("**/runs/*"); err != nil {
		t.Fatalf("the paste never reached its Run: %v", err)
	}
	h.Settle()

	b.Open(t, "/recipes")
	for _, link := range []string{"Lasagne", "Discard"} {
		if err := b.GetByRole("link", playwright.PageGetByRoleOptions{Name: link}).Click(); err != nil {
			t.Fatalf("follow %s: %v", link, err)
		}
	}
	b.Sees(t, "Discard the Recipe Draft Lasagne?")
	b.Click(t, "Discard")
	b.IsAt(t, "/recipes")
	b.SeesNotice(t, "Discarded the Recipe Draft Lasagne.")
	b.Sees(t, "No Recipes yet.")
}

// On a phone, the Recipe Draft of pastedLasagne, its new Ingredients' rows closed, is
// under half the 3,806px it was with every row's values shown.
func TestBrowserARecipeDraftIsShortOnAPhone(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	b := h.Browser(t)
	if err := b.SetViewportSize(390, 844); err != nil {
		t.Fatalf("size the page as a phone: %v", err)
	}
	b.SignUp(t, "ada@example.com")
	r := submittedLasagne()
	r["ingredients"] = r["ingredients"].([]map[string]any)[:4] // Ada has no rice
	h.Model.Script(fakellm.CallTool("submit_recipe", r), fakellm.Reply("Done."))
	pastesInTheSheet(t, b, pastedLasagne)
	b.FollowsRun(t)
	if err := b.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Recipe Draft"}).Click(); err != nil {
		t.Fatalf("open the Recipe Draft: %v", err)
	}
	b.Sees(t, "What you pasted")

	if got := measure(t, b, `document.documentElement.scrollHeight`); got >= 3806/2 {
		t.Errorf("the Recipe Draft is %vpx tall on a phone, want under %d", got, 3806/2)
	}
}
