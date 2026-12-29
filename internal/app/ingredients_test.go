package app_test

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/db"
)

// egg is an Ingredient whose fibre and sugar the User couldn't find.
var egg = apptest.IngredientFormValues{
	Name: "egg", Unit: "piece", UsualLocation: "fridge", Kcal: "70", Protein: "6.3", Carbs: "0.4", Fat: "4.8",
}

// An Ingredient is added with its unit, its nutritional values per that unit and its
// usual Storage Location. Fibre and sugar left blank show as unknown, never 0, which is a
// value like any other; Staples are marked.
func TestAddingIngredients(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.Open("/ingredients")
	s.Sees("No Ingredients yet.")

	s.AddsIngredient(egg)
	s.IsAt("/ingredients")
	s.SeesNotice("Added egg.")
	s.Sees("egg 70 kcal per piece Fridge")
	s.DoesNotSee("No Ingredients yet.")
	wantIngredientValues(t, s, "egg", map[string]string{"kcal": "70", "protein": "6.3", "carbs": "0.4", "fat": "4.8", "fibre": "", "sugar": ""})
	s.Open("/ingredients")

	s.AddsIngredient(apptest.IngredientFormValues{
		Name: "Rolled oats", Unit: "g", UsualLocation: "pantry", Kcal: "372", Protein: "13.5", Carbs: "58.7", Fat: "7",
		Fibre: "10.1", Sugar: "0",
	})
	s.AddsIngredient(apptest.IngredientFormValues{
		Name: "olive oil", Unit: "ml", UsualLocation: "pantry", Kcal: "824", Protein: "0", Carbs: "0", Fat: "91.6", Staple: true,
	})
	s.SeesNotice("Added olive oil.")
	s.Sees("egg 70 kcal per piece Fridge")
	s.Sees("olive oil Staple 824 kcal per 100 ml Pantry")
	s.Sees("Rolled oats 372 kcal per 100 g Pantry")
	shown, last := apptest.Text(s.Page().Body), -1
	for _, name := range []string{"egg 70", "olive oil Staple", "Rolled oats 372"} {
		at := strings.Index(shown, name)
		if at < 0 {
			t.Fatalf("the Ingredients don't show %q: %s", name, shown)
		}
		if at < last {
			t.Errorf("%q is listed out of name order: %s", name, shown)
		}
		last = at
	}
}

// Each nutritional value's label gives its unit, and fibre's and sugar's say they may be
// left blank.
func TestAnIngredientsLabelsGiveUnitsAndSayWhatIsOptional(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.Open("/ingredients/new")

	s.Sees("Calories (kcal) Protein (g) Carbs (g) Fat (g) Fibre (g, optional) Sugar (g, optional)")
}

// Calories, protein, carbs and fat are required, and a value is a number not below 0, to
// one decimal place; a refused add keeps what was typed, with why on each field.
func TestAnIngredientNeedsItsFourNutritionalValues(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.Open("/ingredients")

	s.AddsIngredient(apptest.IngredientFormValues{Name: "egg", Kcal: "70", Protein: "-1", Carbs: "0.45", Fibre: "lots"})
	s.IsRefused()
	s.Sees("Choose g, ml or piece.")
	s.Sees("Choose where it is usually kept.")
	s.Sees("Can't be below 0.")
	s.Sees("One decimal place at most.")
	s.Sees("Required.")
	s.Sees("Type a number.")
	form := apptest.Form(t, s.Page().Body, "ingredient-add")
	if form.Get("name") != "egg" || form.Get("kcal") != "70" || form.Get("carbs") != "0.45" {
		t.Errorf("the refused add form holds name %q, kcal %q, carbs %q; want what was typed", form.Get("name"), form.Get("kcal"), form.Get("carbs"))
	}
	s.Open("/ingredients")
	s.Sees("No Ingredients yet.")

	s.AddsIngredient(apptest.IngredientFormValues{Unit: "g", UsualLocation: "pantry", Kcal: "1", Protein: "1", Carbs: "1", Fat: "1"})
	s.IsRefused()
	s.Sees("Give it a name.")
}

// Use from frozen is stored only for freezer Ingredients, independently of location.
func TestUseFromFrozenIsSeparateFromUsualStorageLocation(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.Open("/ingredients")

	peas := apptest.IngredientFormValues{Name: "frozen peas", Unit: "g", UsualLocation: "freezer", UseFromFrozen: true, Kcal: "80", Protein: "5", Carbs: "14", Fat: "1"}
	s.AddsIngredient(peas)
	s.SeesNotice("Added frozen peas.")
	assertUse := func(name string, want int) {
		t.Helper()
		var got int
		s.Scan(t, &got, `SELECT CASE WHEN use_from_frozen IS NULL THEN -1 WHEN use_from_frozen THEN 1 ELSE 0 END FROM ingredient WHERE name = $1`, name)
		if got != want {
			t.Errorf("%s use_from_frozen = %d, want %d", name, got, want)
		}
	}
	assertUse("frozen peas", 1)

	chicken := peas
	chicken.Name, chicken.UseFromFrozen = "whole chicken", false
	s.AddsIngredient(chicken)
	s.SeesNotice("Added whole chicken.")
	assertUse("whole chicken", 0)

	fresh := peas
	fresh.Name, fresh.UsualLocation, fresh.UseFromFrozen = "chicken breast", "fridge", false
	s.AddsIngredient(fresh)
	s.SeesNotice("Added chicken breast.")
	assertUse("chicken breast", -1)

	invalid := fresh
	invalid.Name, invalid.UseFromFrozen = "fresh peas", true
	s.AddsIngredient(invalid)
	s.IsRefused()
	s.Sees("Choose whether freezer stock is used without thawing.")
}

// One food is one Ingredient: a name that normalises as an existing one's, with a size or
// grade word, is refused on the name, naming the one the User has. A plural, which no
// rule tells from another food, is added.
func TestAnIngredientOfAFoodTheUserHasIsRefused(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.Open("/ingredients")
	s.AddsIngredient(egg)

	large := egg
	large.Name = "Large Egg"
	s.AddsIngredient(large)
	s.IsRefused()
	s.Sees("You already have egg: one food is one Ingredient.")
	if got := apptest.Form(t, s.Page().Body, "ingredient-add").Get("name"); got != "Large Egg" {
		t.Errorf("the refused add form holds name %q, want Large Egg", got)
	}

	white := egg
	white.Name = "egg white"
	s.AddsIngredient(white)
	s.SeesNotice("Added egg white.")
}

// Italian names are normalised as Italian, and values shown with a decimal comma. Fish is
// not peach, though only a letter tells them apart.
func TestIngredientsInItalian(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("Italiano")
	s.Open("/ingredients")
	s.AddsIngredient(apptest.IngredientFormValues{
		Name: "uovo", Unit: "piece", UsualLocation: "fridge", Kcal: "70", Protein: "6,3", Carbs: "0.4", Fat: "4.8",
	})
	s.SeesNotice("Aggiunto: uovo.")
	s.Sees("uovo 70 kcal per pezzo Frigo")
	wantIngredientValues(t, s, "uovo", map[string]string{"kcal": "70", "protein": "6.3", "carbs": "0.4", "fat": "4.8", "fibre": "", "sugar": ""})
	s.Open("/ingredients")

	s.AddsIngredient(apptest.IngredientFormValues{
		Name: "Uovo grande", Unit: "piece", UsualLocation: "fridge", Kcal: "70", Protein: "6", Carbs: "0", Fat: "5",
	})
	s.IsRefused()
	s.Sees("Hai già uovo: un cibo è un solo Ingrediente.")

	peach := apptest.IngredientFormValues{Unit: "g", UsualLocation: "fridge", Kcal: "39", Protein: "0.9", Carbs: "9.5", Fat: "0.3"}
	peach.Name = "pesca"
	s.AddsIngredient(peach)
	fish := peach
	fish.Name, fish.Kcal = "pesce", "120"
	s.AddsIngredient(fish)
	s.IsRefused()
	s.Sees("Intendevi pesca?")
	s.Submits("ingredient-add")
	s.SeesNotice("Aggiunto: pesce.")
}

// The Ingredients come before the add form: the page holds none, its + going to the add
// page, and the side sheet holds it closed, under "Add an Ingredient", above its list.
func TestTheIngredientsComeBeforeTheAddForm(t *testing.T) {
	s := kitchenWith(t, egg)
	s.Open("/ingredients")
	s.Sees("egg 70 kcal per piece Fridge")
	if strings.Contains(s.Page().Body, `id="ingredient-add"`) {
		t.Error("the Ingredients page holds the add form")
	}
	if !strings.Contains(s.Page().Body, `href="/ingredients/new"`) {
		t.Error("the Ingredients page's + doesn't go to the add page")
	}

	sheet := s.HTMXGet(t, "/ingredients/sheet").Body
	closed, add, list := strings.Index(sheet, `<details class="disclosure section">`), strings.Index(sheet, `id="ingredient-add"`), strings.Index(sheet, `id="ingredient-list"`)
	if closed < 0 || add < closed || list < add {
		t.Errorf("the side sheet doesn't hold a closed add form above its list:\n%s", sheet)
	}
	if !strings.Contains(apptest.Text(sheet), "Add an Ingredient") {
		t.Errorf("the side sheet's add form isn't under Add an Ingredient: %s", apptest.Text(sheet))
	}
	if counting := s.HTMXGet(t, "/ingredients/sheet?counting=1&name=salmon").Body; !strings.Contains(counting, `<details class="disclosure section" open>`) {
		t.Errorf("the side sheet adding salmon to count doesn't open its add form:\n%s", counting)
	}
}

// Posted from the side sheet by htmx, the add form answers with the sheet's body alone:
// the add confirmed and the form cleared, or refused with what was typed.
func TestTheIngredientsSheetAddsInPlace(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	sheet := s.Get(t, "/ingredients/sheet")
	if sheet.StatusCode != http.StatusOK || strings.Contains(sheet.Body, "<html") {
		t.Fatalf("the sheet's body answered %d, want 200 and a fragment:\n%s", sheet.StatusCode, sheet.Body)
	}

	form := apptest.Form(t, sheet.Body, "ingredient-add")
	egg.Fill(form)
	added := s.HTMXPostForm(t, form.Action, form.Values)
	if added.StatusCode != http.StatusOK || strings.Contains(added.Body, "<html") {
		t.Fatalf("adding from the sheet answered %d, want 200 and a fragment:\n%s", added.StatusCode, added.Body)
	}
	if shown := apptest.Text(added.Body); !strings.Contains(shown, "egg 70 kcal per piece Fridge") {
		t.Errorf("the sheet after adding egg shows: %s", shown)
	}
	if notices := apptest.Notices(t, added.Body); !slices.Equal(notices, []string{"Added egg."}) {
		t.Errorf("adding egg from the sheet confirms %q", notices)
	}
	if got := added.Header.Get("HX-Trigger"); got != "ingredient-saved" {
		t.Errorf("adding egg triggers %q, want a page under the sheet to list again", got)
	}
	if got := apptest.Form(t, added.Body, "ingredient-add").Get("name"); got != "" {
		t.Errorf("the add form after adding holds name %q, want it cleared", got)
	}

	refused := s.HTMXPostForm(t, form.Action, form.Values)
	if refused.StatusCode != http.StatusUnprocessableEntity || strings.Contains(refused.Body, "<html") {
		t.Fatalf("adding egg again from the sheet answered %d, want 422 and a fragment:\n%s", refused.StatusCode, refused.Body)
	}
	if !strings.Contains(apptest.Text(refused.Body), "You already have egg") {
		t.Errorf("the sheet refusing egg again shows: %s", apptest.Text(refused.Body))
	}
	if got := apptest.Form(t, refused.Body, "ingredient-add").Get("name"); got != "egg" {
		t.Errorf("the refused add form holds name %q, want egg", got)
	}
}

// One User never sees another's Ingredients, and may add the same food.
func TestEachUserHasTheirOwnIngredients(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.Invite("bea@example.com")
	s.Open("/ingredients")
	s.AddsIngredient(egg)

	s.SwitchesTo("bea@example.com")
	s.ChoosesLanguage("English")
	s.Open("/ingredients")
	s.Sees("No Ingredients yet.")
	s.AddsIngredient(egg)
	s.SeesNotice("Added egg.")
}

// A name close to an Ingredient's, which doesn't normalise to it, suggests that one. The
// User picks it, adding nothing and finding it in the list, or confirms the name they
// typed and adds it. A confirmation is of the name shown: changed, it is matched again.
func TestANearMissSuggestsTheIngredientItMeant(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.Open("/ingredients")
	s.AddsIngredient(egg)

	eggs := egg
	eggs.Name = "eggs"
	s.AddsIngredient(eggs)
	s.IsRefused()
	s.Sees("Did you mean egg?")
	if got := apptest.Form(t, s.Page().Body, "ingredient-add").Get("name"); got != "eggs" {
		t.Errorf("the add form suggesting egg holds name %q, want eggs", got)
	}

	s.Follows("Use egg")
	s.IsAt("/ingredients")
	s.SeesNotice("egg is already one of your Ingredients.")
	s.DoesNotSee("eggs")
	if got := apptest.Form(t, s.Page().Body, "ingredient-search").Get("q"); got != "egg" {
		t.Errorf("the search after picking egg holds %q, want egg", got)
	}

	s.AddsIngredient(eggs)
	s.Sees("Did you mean egg?")
	typo := eggs
	typo.Name = "eggz"
	s.AddsIngredient(typo)
	s.IsRefused()
	s.Sees("Did you mean egg?")
	s.Submits("ingredient-add")
	s.SeesNotice("Added eggz.")
}

// The suggestion, picking it and confirming the name typed each answer with the side
// sheet's body alone when htmx posts them. Picking a name the User has no Ingredient of
// confirms nothing.
func TestTheIngredientsSheetSuggestsInPlace(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	sheet := s.Get(t, "/ingredients/sheet")
	form := apptest.Form(t, sheet.Body, "ingredient-add")
	egg.Fill(form)
	s.HTMXPostForm(t, form.Action, form.Values)

	form.Values.Set("name", "eggs")
	suggested := s.HTMXPostForm(t, form.Action, form.Values)
	if suggested.StatusCode != http.StatusUnprocessableEntity || strings.Contains(suggested.Body, "<html") {
		t.Fatalf("adding eggs from the sheet answered %d, want 422 and a fragment:\n%s", suggested.StatusCode, suggested.Body)
	}
	if shown := apptest.Text(suggested.Body); !strings.Contains(shown, "Did you mean egg?") {
		t.Errorf("the sheet adding eggs shows: %s", shown)
	}

	picked := s.HTMXGet(t, "/ingredients/sheet?picked=egg")
	if picked.StatusCode != http.StatusOK || strings.Contains(picked.Body, "<html") {
		t.Fatalf("picking egg from the sheet answered %d, want 200 and a fragment:\n%s", picked.StatusCode, picked.Body)
	}
	if shown := apptest.Text(picked.Body); strings.Contains(shown, "eggs") {
		t.Errorf("the sheet after picking egg shows: %s", shown)
	}
	if notices := apptest.Notices(t, picked.Body); !slices.Equal(notices, []string{"egg is already one of your Ingredients."}) {
		t.Errorf("picking egg from the sheet confirms %q", notices)
	}

	if notices := apptest.Notices(t, s.HTMXGet(t, "/ingredients/sheet?picked=salmone").Body); len(notices) > 0 {
		t.Errorf("picking an Ingredient the User doesn't have confirms %q", notices)
	}

	confirm := apptest.Form(t, suggested.Body, "ingredient-add")
	added := s.HTMXPostForm(t, confirm.Action, confirm.Values)
	if added.StatusCode != http.StatusOK || strings.Contains(added.Body, "<html") {
		t.Fatalf("confirming eggs from the sheet answered %d, want 200 and a fragment:\n%s", added.StatusCode, added.Body)
	}
	if notices := apptest.Notices(t, added.Body); !slices.Equal(notices, []string{"Added eggs."}) {
		t.Errorf("confirming eggs from the sheet confirms %q", notices)
	}
}

// Leaving the name asks for a suggestion before the form is sent: the one it may have
// meant, carrying the name's confirmation, or nothing for another food, a blank name, or
// a name the User has, which adding refuses.
func TestANameIsSuggestedForOnLeavingIt(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("English")
	s.Open("/ingredients")
	s.AddsIngredient(egg)

	near := s.HTMXGet(t, "/ingredients/suggestion?name=eggs")
	if near.StatusCode != http.StatusOK || strings.Contains(near.Body, "<html") {
		t.Fatalf("a suggestion for eggs answered %d, want 200 and a fragment:\n%s", near.StatusCode, near.Body)
	}
	if shown := apptest.Text(near.Body); !strings.Contains(shown, "Did you mean egg?") {
		t.Errorf("the suggestion for eggs shows: %s", shown)
	}
	if got := apptest.Link(t, near.Body, "Use egg"); got != "/ingredients?picked=egg" {
		t.Errorf("Use egg leads to %q", got)
	}
	if !strings.Contains(near.Body, `name="confirm" value="eggs"`) {
		t.Errorf("the suggestion for eggs doesn't confirm eggs:\n%s", near.Body)
	}

	for _, name := range []string{"salmon", "", "Large%20egg"} {
		if got := s.HTMXGet(t, "/ingredients/suggestion?name="+name); got.StatusCode != http.StatusOK || strings.TrimSpace(got.Body) != "" {
			t.Errorf("the suggestion for %q answered %d: %s", name, got.StatusCode, got.Body)
		}
	}
}

// A search ranks the Ingredients by spelling, the most alike first, so a typo still finds
// the Ingredient; one that finds nothing says so, and a blank one lists them all.
func TestSearchingIngredientsBySpelling(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage("Italiano")
	s.Open("/ingredients")
	for _, name := range []string{"polenta", "petto di pollo", "uovo"} {
		s.AddsIngredient(apptest.IngredientFormValues{Name: name, Unit: "g", UsualLocation: "fridge", Kcal: "100", Protein: "1", Carbs: "1", Fat: "1"})
	}

	s.SearchesIngredients("polo")
	s.IsAt("/ingredients")
	s.DoesNotSee("uovo")
	shown := apptest.Text(s.Page().Body)
	pollo, polenta := strings.Index(shown, "petto di pollo 100 kcal"), strings.Index(shown, "polenta 100 kcal")
	if pollo < 0 || polenta < 0 || polenta < pollo {
		t.Errorf("searching for polo shows, want petto di pollo then polenta: %s", shown)
	}
	if got := apptest.Form(t, s.Page().Body, "ingredient-search").Get("q"); got != "polo" {
		t.Errorf("the search holds %q, want polo", got)
	}

	s.SearchesIngredients("salmone")
	s.Sees("Nessun Ingrediente somiglia a salmone.")

	s.SearchesIngredients("")
	s.Sees("uovo 100 kcal per 100 g Frigo")
	s.Sees("polenta 100 kcal per 100 g Frigo")

	list := s.HTMXGet(t, "/ingredients/list?q=polo")
	if list.StatusCode != http.StatusOK || strings.Contains(list.Body, "<html") || strings.Contains(list.Body, "ingredient-add") {
		t.Fatalf("searching with htmx answered %d, want 200 and the list alone:\n%s", list.StatusCode, list.Body)
	}
	if shown := apptest.Text(list.Body); !strings.Contains(shown, "petto di pollo") || strings.Contains(shown, "uovo") {
		t.Errorf("searching for polo with htmx shows: %s", shown)
	}
}

// An Ingredient is edited in place: its name, its nutritional values, fibre and sugar
// becoming unknown, and its usual Storage Location, at any time.
func TestEditingAnIngredient(t *testing.T) {
	s := kitchenWith(t, apptest.IngredientFormValues{
		Name: "Rolled oats", Unit: "g", UsualLocation: "pantry", Kcal: "372", Protein: "13.5", Carbs: "58.7", Fat: "7",
		Fibre: "10.1", Sugar: "0",
	})
	s.OpensIngredient("Rolled oats")
	if got := apptest.IngredientEditForm(t, s.Page().Body, "Rolled oats"); got.Get("kcal") != "372" || got.Get("fibre") != "10.1" || got.Get("unit") != "g" {
		t.Errorf("the edit form of Rolled oats holds kcal %q, fibre %q, unit %q; want its values", got.Get("kcal"), got.Get("fibre"), got.Get("unit"))
	}

	s.EditsIngredient("Rolled oats", apptest.IngredientFormValues{
		Name: "oat flakes", Unit: "g", UsualLocation: "fridge", Kcal: "370", Protein: "13", Carbs: "59", Fat: "7",
	})
	s.IsAt("/ingredients")
	s.SeesNotice("Saved oat flakes.")
	s.Sees("oat flakes 370 kcal per 100 g Fridge")
	s.DoesNotSee("Rolled oats")
	wantIngredientValues(t, s, "oat flakes", map[string]string{"kcal": "370", "protein": "13", "carbs": "59", "fat": "7", "fibre": "", "sugar": ""})

	s.EditsIngredient("oat flakes", apptest.IngredientFormValues{Name: "Oat Flakes", Unit: "g", UsualLocation: "fridge", Kcal: "", Protein: "13", Carbs: "59", Fat: "7"})
	s.IsRefused()
	s.Sees("Required.")
	if got := apptest.IngredientEditForm(t, s.Page().Body, "Oat Flakes"); got.Get("protein") != "13" {
		t.Errorf("the refused edit form holds protein %q, want what was typed", got.Get("protein"))
	}
	s.Open("/ingredients")
	s.Sees("oat flakes 370 kcal per 100 g Fridge")
}

// A rename that normalises to another Ingredient's name is refused on the name, naming
// that one; renaming to the Ingredient's own name in other words is not. A new name only
// close to another's suggests it, and saving it again confirms the name typed.
func TestARenameToAnotherIngredientIsRefused(t *testing.T) {
	s := kitchenWith(t, egg, rice)

	riceAsEgg := rice
	riceAsEgg.Name = "Large egg"
	s.EditsIngredient("rice", riceAsEgg)
	s.IsRefused()
	s.Sees("You already have egg: one food is one Ingredient.")
	if got := apptest.IngredientEditForm(t, s.Page().Body, "Large egg").Get("kcal"); got != "350" {
		t.Errorf("the refused edit form holds kcal %q, want what was typed", got)
	}
	s.Open("/ingredients")
	s.Sees("rice 350 kcal per 100 g Pantry")

	bigEgg := egg
	bigEgg.Name = "Egg"
	s.EditsIngredient("egg", bigEgg)
	s.SeesNotice("Saved Egg.")

	riceAsEggs := rice
	riceAsEggs.Name = "eggs"
	s.EditsIngredient("rice", riceAsEggs)
	s.IsRefused()
	s.Sees("Did you mean Egg?")
	s.Submits(editFormID(t, s.Page().Body, "eggs"))
	s.SeesNotice("Saved eggs.")
	s.DoesNotSee("rice")
}

// wantIngredientValues fails for each of `want`'s fields the Ingredient's edit form
// doesn't hold as given.
func wantIngredientValues(t *testing.T, s *apptest.Scenario, name string, want map[string]string) {
	t.Helper()
	s.Open("/ingredients")
	s.OpensIngredient(name)
	form := apptest.IngredientEditForm(t, s.Page().Body, name)
	for field, v := range want {
		if got := form.Get(field); got != v {
			t.Errorf("%s's %s is %q, want %q", name, field, got, v)
		}
	}
}

func editFormID(t *testing.T, page, name string) string {
	t.Helper()
	action := apptest.IngredientEditForm(t, page, name).Action
	return "ingredient-edit-" + strings.TrimPrefix(action, "/ingredients/")
}

// The unit changes while no Movement refers to the Ingredient. Once one does, it is
// refused on the unit, saying the Movements are recorded in it, even with the Stock Item
// counted to nothing; the rest of the edit is not saved either, and the database refuses
// it as well.
func TestTheUnitIsFixedOnceStockIsCounted(t *testing.T) {
	s := kitchenWith(t, rice)
	inPieces := rice
	inPieces.Unit = "piece"
	s.EditsIngredient("rice", inPieces)
	s.SeesNotice("Saved rice.")
	s.Sees("rice 350 kcal per piece Pantry")
	s.EditsIngredient("rice", rice)
	s.Sees("rice 350 kcal per 100 g Pantry")

	s.Counts("rice", "", "700", "")
	s.Counts("rice", "", "0", "")
	s.Open("/ingredients")
	inPieces.Kcal = "360"
	s.EditsIngredient("rice", inPieces)
	s.IsRefused()
	s.Sees("Its Movements are recorded in g, so its unit stays, even counted to nothing.")
	if got := apptest.IngredientEditForm(t, s.Page().Body, "rice").Get("unit"); got != "piece" {
		t.Errorf("the refused edit form holds unit %q, want what was chosen", got)
	}
	s.Open("/ingredients")
	s.Sees("rice 350 kcal per 100 g Pantry")

	s.Refuses(t, db.ForeignKeyViolation, `UPDATE ingredient SET unit = 'piece' WHERE name = 'rice'`)
}

// Editing nutrition, or renaming, changes no Movement: the Kitchen page holds what it
// held, under the new name.
func TestEditingAnIngredientLeavesTheKitchenAsItWas(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Counts("rice", "", "700", "")
	s.Open("/ingredients")
	brown := rice
	brown.Name, brown.Kcal, brown.Fibre, brown.UsualLocation = "brown rice", "362", "3.4", "fridge"
	s.EditsIngredient("rice", brown)
	s.SeesNotice("Saved brown rice.")

	s.Open("/kitchen")
	s.Sees("Pantry brown rice 700 g")
	s.DoesNotSeeSection("Fridge")
}

// An Ingredient nothing refers to is deleted. One with a Movement is refused, saying why,
// and the database refuses it as well.
func TestDeletingAnIngredient(t *testing.T) {
	s := kitchenWith(t, egg, rice)
	s.DeletesIngredient("egg")
	s.IsAt("/ingredients")
	s.SeesNotice("Deleted egg.")
	s.DoesNotSee("egg")
	s.Sees("rice 350 kcal per 100 g Pantry")

	s.Counts("rice", "", "0", "")
	s.Open("/ingredients")
	s.DeletesIngredient("rice")
	s.IsRefused()
	s.Sees("It has Movements, so it can't be deleted: the Kitchen Ledger keeps every one.")
	s.Open("/ingredients")
	s.Sees("rice 350 kcal per 100 g Pantry")

	s.Refuses(t, db.ForeignKeyViolation, `DELETE FROM ingredient WHERE name = 'rice'`)
}

// An Ingredient a pending Plan Proposal sets out in a Prep Session is refused deletion,
// saying a Plan uses it, not that Movements refer to it.
func TestDeletingAnIngredientAPendingPlanProposalSetsOutIsRefused(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFriday(s, "Rice bowls for Friday.")

	s.Open("/ingredients")
	s.DeletesIngredient("yogurt")
	s.IsRefused()
	s.Sees("It's in a Plan or a Plan Proposal, so it can't be deleted.")
	s.DoesNotSee("It has Movements")
	s.DoesNotSee("See those Recipes")
	s.Open("/ingredients")
	s.Sees("yogurt 60 kcal per 100 g Fridge")
}

// An Ingredient only an approved Plan's freezer split uses is refused deletion too, and
// the database refuses it as well.
func TestDeletingAnIngredientAnApprovedPlansFreezerSplitUsesIsRefused(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	plansFridayWithFreezerSplit(s)
	s.Open("/plan")
	s.Submits("approve")
	s.SeesNotice("Plan approved.")

	s.Open("/ingredients")
	s.DeletesIngredient("chicken breast")
	s.IsRefused()
	s.Sees("It's in a Plan or a Plan Proposal, so it can't be deleted.")

	s.Refuses(t, db.ForeignKeyViolation, `DELETE FROM ingredient WHERE name = 'chicken breast'`)
}

func withUnit(ing apptest.IngredientFormValues, unit string) apptest.IngredientFormValues {
	ing.Unit = unit
	return ing
}

// An Ingredient an approved Plan sets out in a Prep Session of its own, with no Movement
// and no Recipe, keeps its unit: the change is refused on the unit, saying why in the
// User's Language and on the span, and the Plan and its Grocery List read as they did.
func TestTheUnitOfAnIngredientAPlanSetsOutIsFixed(t *testing.T) {
	opt, spans := withSpans(t)
	s := plannerWithKitchen(t, "ada@example.com", opt)
	plansFriday(s, "Rice bowls for Friday.")
	s.Open("/plan")
	s.Submits("approve")
	s.SeesNotice("Plan approved.")

	s.Open("/ingredients")
	s.OpensIngredient("yogurt")
	spans.Reset()
	s.EditsIngredient("yogurt", withUnit(yogurt, "piece"))
	s.IsRefused()
	s.Sees("It's in a Plan or a Plan Proposal, so its unit can't change.")
	if got := apptest.IngredientEditForm(t, s.Page().Body, "yogurt").Get("unit"); got != "piece" {
		t.Errorf("the refused edit form holds unit %q, want what was chosen", got)
	}
	if got, _ := attr(requestSpan(t, spans), "dandori.refusal"); got.AsString() != "Ingredient's unit fixed by a Plan or a Plan Proposal" {
		t.Errorf("dandori.refusal = %q, want the unit fixed by a Plan", got.AsString())
	}

	s.Open("/plan")
	s.Sees("yogurt 90 kcal · 15 g protein Breakfast in the fridge")
	s.Open("/plan/cycles/1/grocery-list")
	s.Sees("To buy yogurt 150 g")
}

// An Ingredient only a pending Plan Proposal's freezer split uses keeps its unit too, and
// the Plan Proposal reads as it did. One nothing uses still changes unit.
func TestTheUnitOfAnIngredientOnlyAFreezerSplitUsesIsFixed(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.AddsIngredient(egg)
	plansFridayWithFreezerSplit(s)

	s.Open("/ingredients")
	s.EditsIngredient("chicken breast", withUnit(chicken, "piece"))
	s.IsRefused()
	s.Sees("It's in a Plan or a Plan Proposal, so its unit can't change.")
	s.Open("/plan?day=2026-11-05")
	s.Sees("To the freezer at put-away chicken breast 400 g")

	s.Open("/ingredients")
	s.EditsIngredient("egg", withUnit(egg, "g"))
	s.SeesNotice("Saved egg.")
}

// An Ingredient only a fixed Grocery List buys keeps its unit: olive oil, ordered for
// Oiled rice, then dropped from the Recipe, is still bought as it was ordered.
func TestTheUnitOfAnIngredientOnlyAFixedGroceryListBuysIsFixed(t *testing.T) {
	s := plannerWithKitchen(t, "ada@example.com")
	s.AddsIngredient(oil)
	s.WritesRecipe(oiledRice())
	plansFriday(s, "Rice bowls for Friday.")
	s.Open("/plan")
	s.Submits("approve")
	s.At("Thu 20:00")
	s.DraftsPlan(sundayPlan(1.5), "Oiled rice for Sunday.")
	s.OpensCycle(sunday)
	s.PlansCycle()
	s.Follows("Plan Proposal")
	s.Submits("approve")
	s.Follows("Grocery List")
	s.Submits("mark-ordered")
	s.SeesNotice("Delivery marked ordered.")
	s.Sees("olive oil 23 ml")

	s.Open("/recipes")
	s.Follows("Oiled rice")
	s.Open(s.Page().Path + "/edit")
	unoiled := riceBowl()
	unoiled.Name = "Oiled rice"
	s.PostsRecipeForm(unoiled)
	s.Sees("Oiled rice")
	s.DoesNotSee("olive oil")
	s.Open("/ingredients")

	s.EditsIngredient("olive oil", withUnit(oil, "piece"))
	s.IsRefused()
	s.Sees("It's in a Plan or a Plan Proposal, so its unit can't change.")
	s.Open("/plan/cycles/2/grocery-list")
	s.Sees("olive oil 23 ml")
}

// The refusal holds for a Plan Proposal the User rejected, and for one a Delivery closing
// its Cycle rejected: friday's, left pending past its Delivery, which brought nothing, so
// yogurt has no Movement.
func TestTheUnitOfAnIngredientARejectedPlanProposalUsesIsFixed(t *testing.T) {
	t.Parallel()
	t.Run("rejected by the User", func(t *testing.T) {
		s := plannerWithKitchen(t, "ada@example.com")
		plansFriday(s, "Rice bowls for Friday.")
		s.Open("/plan")
		s.RejectsPlanProposal("")
		s.SeesNotice("Plan Proposal rejected.")

		s.Open("/ingredients")
		s.EditsIngredient("yogurt", withUnit(yogurt, "piece"))
		s.IsRefused()
		s.Sees("It's in a Plan or a Plan Proposal, so its unit can't change.")
	})
	t.Run("its Cycle closed", func(t *testing.T) {
		s := plannerWithKitchen(t, "ada@example.com")
		plansFriday(s, "Rice bowls for Friday.")
		s.At("Thu 20:00")
		s.OpensCycle(saturday)
		s.At("Fri 12:00")
		var status string
		s.Scan(t, &status, `SELECT status FROM plan_proposal`)
		if status != "rejected" {
			t.Fatalf("friday's Plan Proposal is %s, want rejected by the Delivery closing its Cycle", status)
		}

		s.Open("/ingredients")
		s.EditsIngredient("yogurt", withUnit(yogurt, "piece"))
		s.IsRefused()
		s.Sees("It's in a Plan or a Plan Proposal, so its unit can't change.")
	})
}

// The refusal says why in Italian to a User who writes in Italian.
func TestTheUnitOfAnIngredientAPlanUsesIsFixedInItalian(t *testing.T) {
	s := plannerOf(t, "ada@example.com")
	s.Open("/profile")
	s.ChangesLanguage("Italiano")
	stockKitchen(s)
	s.DraftsPlan(fridayPlan, "Riso per venerdì.")
	s.OpensCycle(apptest.CycleFormValues{DeliveryOn: "05/11/2026", DeliveryFrom: "18:00", DeliveryTo: "20:00", Ends: "06/11/2026"}) // friday, as Italian is written
	s.PlansCycle()
	s.Settle()

	s.Open("/ingredients")
	s.EditsIngredient("yogurt", withUnit(yogurt, "piece"))
	s.IsRefused()
	s.Sees("È in un Piano o in una Proposta di Piano, quindi l'unità non può cambiare.")
}

// Each line of the Ingredients opens its own sheet, searched as the list was. Posted from
// it by htmx, a save closes it and has the list listed again; a refused edit or delete
// answers with its body alone, as typed and with why. A delete answers with the
// Ingredients' body, searched as it was, and closes the step's sheet.
func TestTheIngredientsSheetEditsAndDeletesInPlace(t *testing.T) {
	s := kitchenWith(t, egg, rice)
	s.Counts("rice", "", "700", "")
	fragment := func(what string, got apptest.Response, status int) string {
		t.Helper()
		if got.StatusCode != status || strings.Contains(got.Body, "<html") {
			t.Fatalf("%s from the sheet answered %d, want %d and a fragment:\n%s", what, got.StatusCode, status, got.Body)
		}
		return apptest.Text(got.Body)
	}

	_, src := apptest.IngredientLinks(t, s.HTMXGet(t, "/ingredients/list?q=rice").Body, "rice")
	sheet := s.HTMXGet(t, src)
	if shown := fragment("opening rice", sheet, http.StatusOK); !strings.HasPrefix(shown, "rice · Pantry") {
		t.Errorf("rice's sheet shows: %s", shown)
	}
	edit := apptest.IngredientEditForm(t, sheet.Body, "rice")
	if got := edit.Get("q"); got != "rice" {
		t.Errorf("rice's edit form, opened searched for rice, holds q %q", got)
	}
	edit.Values.Set("kcal", "360")
	saved := s.HTMXPostForm(t, edit.Action, edit.Values)
	fragment("saving rice", saved, http.StatusOK)
	if notices := apptest.Notices(t, saved.Body); !slices.Equal(notices, []string{"Saved rice."}) {
		t.Errorf("saving rice from its sheet confirms %q", notices)
	}
	if got := saved.Header.Get("HX-Trigger"); got != "ingredient-saved, close-sheet" {
		t.Errorf("saving rice triggers %q, want the list listed again and its sheet closed", got)
	}
	if shown := apptest.Text(s.HTMXGet(t, "/ingredients/list?q=rice").Body); !strings.Contains(shown, "rice 360 kcal per 100 g Pantry") || strings.Contains(shown, "egg") {
		t.Errorf("the list after saving rice, searched for rice, shows: %s", shown)
	}

	edit.Values.Set("unit", "ml")
	fixed := s.HTMXPostForm(t, edit.Action, edit.Values)
	if shown := fragment("changing rice's unit", fixed, http.StatusUnprocessableEntity); !strings.Contains(shown, "Its Movements are recorded in g") || !strings.HasPrefix(shown, "rice · Pantry") {
		t.Errorf("rice's sheet refusing its unit shows: %s", shown)
	}
	if apptest.IngredientEditForm(t, fixed.Body, "rice").Get("unit") != "ml" {
		t.Errorf("the refused edit form isn't as typed:\n%s", fixed.Body)
	}

	del := deleteStep(t, s, sheet.Body, "rice")
	refused := s.HTMXPostForm(t, del.Action, del.Values)
	if shown := fragment("deleting rice", refused, http.StatusUnprocessableEntity); !strings.Contains(shown, "It has Movements, so it can't be deleted") || !strings.HasPrefix(shown, "rice · Pantry") {
		t.Errorf("rice's sheet refusing to delete it shows: %s", shown)
	}
	if got := refused.Header.Get("HX-Trigger"); got != "close-sheet" {
		t.Errorf("refusing to delete rice triggers %q, want the step's sheet closed", got)
	}

	_, src = apptest.IngredientLinks(t, s.HTMXGet(t, "/ingredients/list").Body, "egg")
	del = deleteStep(t, s, s.HTMXGet(t, src).Body, "egg")
	deleted := s.HTMXPostForm(t, del.Action, del.Values)
	if shown := fragment("deleting egg", deleted, http.StatusOK); strings.Contains(shown, "egg 70") || !strings.Contains(shown, "Your Ingredients") {
		t.Errorf("the Ingredients after deleting egg show: %s", shown)
	}
	if notices := apptest.Notices(t, deleted.Body); !slices.Equal(notices, []string{"Deleted egg."}) {
		t.Errorf("deleting egg from the sheet confirms %q", notices)
	}
	if got := deleted.Header.Get("HX-Trigger"); got != "ingredient-saved, close-sheet" {
		t.Errorf("deleting egg triggers %q, want a page under the sheet to list again and the step's sheet closed", got)
	}
}

// deleteStep is the form of the step asking before deleting the Ingredient `name`, in the
// sheet its Delete on `page` opens.
func deleteStep(t *testing.T, s *apptest.Scenario, page, name string) apptest.FormData {
	t.Helper()
	_, src := apptest.IngredientDeleteLink(t, page, name)
	return apptest.Form(t, s.HTMXGet(t, src).Body, "remove-step")
}

// Deleting an Ingredient asks once, in the User's Language, naming it, from a step its
// row's Delete opens; the row has no Delete that posts at once.
func TestDeletingAnIngredientAsksFirst(t *testing.T) {
	s := kitchenIn(t, "Italiano", egg)
	s.OpensIngredient("egg")
	if regexp.MustCompile(`action="/ingredients/\d+/delete"`).MatchString(s.Page().Body) {
		t.Errorf("egg's page deletes in one post:\n%s", s.Page().Body)
	}
	href, src := apptest.IngredientDeleteLink(t, s.Page().Body, "egg")
	sheet := s.HTMXGet(t, src)
	if shown := apptest.Text(sheet.Body); sheet.StatusCode != http.StatusOK || strings.Contains(sheet.Body, "<html") || !strings.Contains(shown, "Eliminare l'Ingrediente egg?") {
		t.Errorf("the step's sheet answered %d:\n%s", sheet.StatusCode, sheet.Body)
	}
	s.Open(href)
	s.Sees("Eliminare l'Ingrediente egg?")
	s.Submits("remove-step")
	s.IsAt("/ingredients")
	if notices := apptest.Notices(t, s.Page().Body); len(notices) != 1 || !strings.HasSuffix(notices[0], ": egg.") { // misspell reads Italian as English
		t.Errorf("deleting egg confirms %q", notices)
	}
}

// A User can neither edit nor delete another's Ingredient.
func TestAnotherUsersIngredientCantBeEditedOrDeleted(t *testing.T) {
	s := kitchenWith(t, rice)
	page, sheet := apptest.IngredientLinks(t, s.Page().Body, "rice")
	s.OpensIngredient("rice")
	edit := apptest.IngredientEditForm(t, s.Page().Body, "rice")
	href, src := apptest.IngredientDeleteLink(t, s.Page().Body, "rice")
	del := apptest.Form(t, s.Get(t, href).Body, "remove-step")

	s.Invite("bea@example.com")
	s.SwitchesTo("bea@example.com")
	s.ChoosesLanguage("English")
	if got := s.PostForm(t, edit.Action, edit.Values); got.StatusCode != http.StatusNotFound {
		t.Errorf("editing another User's Ingredient answered %d, want 404", got.StatusCode)
	}
	for _, step := range []string{page, sheet, href, src} {
		if got := s.Get(t, step); got.StatusCode != http.StatusNotFound {
			t.Errorf("another User's Ingredient, %s, answered %d, want 404", step, got.StatusCode)
		}
	}
	if got := s.PostForm(t, del.Action, del.Values); got.StatusCode != http.StatusNotFound {
		t.Errorf("deleting another User's Ingredient answered %d, want 404", got.StatusCode)
	}
	s.SwitchesTo("ada@example.com")
	s.Open("/ingredients")
	s.Sees("rice 350 kcal per 100 g Pantry")
}

// In the side sheet, an Ingredient's line opens its own sheet over it to edit it, and
// saving closes that sheet, the Ingredients staying open and listing it again; a refused
// edit keeps it open with why, and a delete, asked once in the middle of the screen,
// closes both and takes the Ingredient off the list.
func TestBrowserEditsAndDeletesInTheSideSheet(t *testing.T) {
	b := signedUpBrowser(t)
	b.Open(t, "/kitchen")
	if err := b.Locator("main").GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "Ingredients"}).First().Click(); err != nil {
		t.Fatalf("open the Ingredients: %v", err)
	}
	sheet := b.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Ingredients"})
	fillsIngredient(t, sheet, "rice")
	b.SeesNotice(t, "Added rice.")

	expect := playwright.NewPlaywrightAssertions()
	opens := func(name string) playwright.Locator {
		t.Helper()
		if err := sheet.Locator("a.ingredient-line").Filter(playwright.LocatorFilterOptions{HasText: name}).Click(); err != nil {
			t.Fatalf("open %s's line: %v", name, err)
		}
		opened := b.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: name + " · Pantry"})
		if err := expect.Locator(opened).ToBeVisible(); err != nil {
			t.Fatalf("%s's sheet never opened: %v", name, err)
		}
		return opened
	}
	edit := opens("rice")
	for _, label := range []string{"Usually kept in", "Use from frozen"} {
		if err := expect.Locator(edit.GetByLabel(label, playwright.LocatorGetByLabelOptions{Exact: new(true)})).ToBeVisible(); err != nil {
			t.Errorf("%q labels no field of rice's sheet: %v", label, err)
		}
	}
	// By its input's name, as the label of a refused field also says why.
	name := edit.Locator("input[name=name]")
	if err := name.Fill("brown rice"); err != nil {
		t.Fatalf("rename rice: %v", err)
	}
	if err := edit.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Save"}).Click(); err != nil {
		t.Fatalf("save rice: %v", err)
	}
	b.SeesNotice(t, "Saved brown rice.")
	if err := expect.Locator(edit).Not().ToBeVisible(); err != nil {
		t.Errorf("rice's sheet stays open on saving: %v", err)
	}
	if err := expect.Locator(sheet).ToBeVisible(); err != nil {
		t.Errorf("the Ingredients close on saving: %v", err)
	}
	if err := expect.Locator(sheet).ToContainText("brown rice"); err != nil {
		t.Errorf("the Ingredients aren't listed again on saving: %v", err)
	}
	saved := sheet.Locator("a.ingredient-line").Filter(playwright.LocatorFilterOptions{HasText: "brown rice"})
	if err := expect.Locator(saved).ToBeFocused(); err != nil {
		t.Errorf("the focus isn't handed back to brown rice's line: %v", err)
	}
	b.Shot(t, "ingredient-saved")

	edit = opens("brown rice")
	name = edit.Locator("input[name=name]")
	if err := name.Fill(""); err != nil {
		t.Fatalf("blank brown rice's name: %v", err)
	}
	if err := edit.Locator("input[name=kcal]").Fill(""); err != nil {
		t.Fatalf("blank brown rice's calories: %v", err)
	}
	if _, err := name.Evaluate("e => e.form.noValidate = true", nil); err != nil {
		t.Fatalf("let the browser post blanks: %v", err)
	}
	if err := edit.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Save"}).Click(); err != nil {
		t.Fatalf("save brown rice blank: %v", err)
	}
	if err := expect.Locator(edit).ToContainText("Give it a name."); err != nil {
		t.Fatalf("the sheet doesn't refuse a blank name: %v", err)
	}
	if err := expect.Locator(name).ToBeFocused(); err != nil {
		t.Errorf("the refused name isn't focused: %v", err)
	}
	if err := name.Fill("brown rice"); err != nil {
		t.Fatalf("name brown rice again: %v", err)
	}
	b.Shot(t, "ingredient-edit")
	if err := edit.GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "Delete"}).Click(); err != nil {
		t.Fatalf("delete brown rice: %v", err)
	}
	asks := b.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Delete the Ingredient"})
	if err := expect.Locator(asks).ToContainText("Delete the Ingredient brown rice?"); err != nil {
		t.Fatalf("the sheet asking first never showed: %v", err)
	}
	if err := asks.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Back"}).Click(); err != nil {
		t.Fatalf("go back from deleting brown rice: %v", err)
	}
	if err := expect.Locator(asks).Not().ToBeVisible(); err != nil {
		t.Errorf("Back leaves the step asking first open: %v", err)
	}
	if err := expect.Locator(edit).ToBeVisible(); err != nil {
		t.Errorf("Back closes brown rice's sheet too: %v", err)
	}
	if err := edit.GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "Delete"}).Click(); err != nil {
		t.Fatalf("delete brown rice again: %v", err)
	}
	if err := asks.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Delete"}).Click(); err != nil {
		t.Fatalf("confirm deleting brown rice: %v", err)
	}
	b.SeesNotice(t, "Deleted brown rice.")
	if err := expect.Locator(asks).Not().ToBeVisible(); err != nil {
		t.Errorf("the sheet asking first stays open: %v", err)
	}
	if err := expect.Locator(edit).Not().ToBeVisible(); err != nil {
		t.Errorf("brown rice's sheet stays open: %v", err)
	}
	if err := expect.Locator(sheet).ToContainText("No Ingredients yet."); err != nil {
		t.Errorf("the sheet still lists brown rice: %v", err)
	}
	if err := expect.Locator(sheet.GetByRole("searchbox")).ToBeFocused(); err != nil {
		t.Errorf("the focus isn't handed to the search: %v", err)
	}
}

// An Ingredient's line opened in a tab of its own is its page, which saves and deletes as
// a page: each lands on the Ingredients, the delete after the step asking first.
func TestBrowserEditsAndDeletesOnAnIngredientsPage(t *testing.T) {
	b := signedUpBrowser(t)
	b.Open(t, "/kitchen")
	if err := b.Locator("main").GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "Ingredients"}).First().Click(); err != nil {
		t.Fatalf("open the Ingredients: %v", err)
	}
	sheet := b.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Ingredients"})
	fillsIngredient(t, sheet, "rice")
	b.SeesNotice(t, "Added rice.")
	href, err := sheet.Locator("a.ingredient-line").Filter(playwright.LocatorFilterOptions{HasText: "rice"}).GetAttribute("href")
	if err != nil {
		t.Fatalf("read rice's line: %v", err)
	}

	b.Open(t, href)
	if err := b.Locator("main input[name=kcal]").Fill("360"); err != nil {
		t.Fatalf("change rice's calories: %v", err)
	}
	b.Click(t, "Save")
	b.IsAt(t, "/ingredients")
	b.SeesNotice(t, "Saved rice.")
	b.Sees(t, "360 kcal")

	expect := playwright.NewPlaywrightAssertions()
	b.Open(t, href)
	if err := b.Locator("main").GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "Delete"}).Click(); err != nil {
		t.Fatalf("delete rice: %v", err)
	}
	asks := b.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Delete the Ingredient"})
	if err := expect.Locator(asks).ToContainText("Delete the Ingredient rice?"); err != nil {
		t.Fatalf("the sheet asking first never showed: %v", err)
	}
	if err := asks.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Delete"}).Click(); err != nil {
		t.Fatalf("confirm deleting rice: %v", err)
	}
	b.IsAt(t, "/ingredients")
	b.SeesNotice(t, "Deleted rice.")
	b.Sees(t, "No Ingredients yet.")
}

func TestBrowserFieldInfoOpensOnEnterNotOnFocus(t *testing.T) {
	b := signedUpBrowser(t)
	b.Open(t, "/ingredients/new")
	expect := playwright.NewPlaywrightAssertions()
	mark := b.Locator("#ingredient-add .field-info").First()
	trigger, tip := mark.Locator(".field-info-trigger"), mark.Locator(".field-tooltip")

	// Tabbed to, not focused by a script, so the focus is the keyboard's.
	if err := trigger.Focus(); err != nil {
		t.Fatalf("focus the information mark: %v", err)
	}
	for _, key := range []string{"Shift+Tab", "Tab"} {
		if err := b.Keyboard().Press(key); err != nil {
			t.Fatalf("press %s: %v", key, err)
		}
	}
	if err := expect.Locator(trigger).ToBeFocused(); err != nil {
		t.Fatalf("the information mark isn't tabbed to: %v", err)
	}
	if err := expect.Locator(tip).ToBeHidden(); err != nil {
		t.Errorf("keyboard focus alone opens the tooltip: %v", err)
	}
	if err := b.Keyboard().Press("Enter"); err != nil {
		t.Fatalf("press Enter: %v", err)
	}
	if err := expect.Locator(tip).ToBeVisible(); err != nil {
		t.Errorf("Enter doesn't open the tooltip: %v", err)
	}
}

func TestBrowserFieldInfoHoverDismissAndCheckboxAlignment(t *testing.T) {
	b := signedUpBrowser(t)
	b.Open(t, "/ingredients/new")
	expect := playwright.NewPlaywrightAssertions()
	mark := b.Locator("#ingredient-add .field-info").First()
	tip := mark.Locator(".field-tooltip")

	if err := mark.Hover(); err != nil {
		t.Fatalf("hover the information mark: %v", err)
	}
	visible, err := tip.IsVisible()
	if err != nil {
		t.Fatalf("read tooltip visibility on hover: %v", err)
	}
	if !visible {
		t.Error("the tooltip doesn't appear on hover")
	}
	clearOfPointer, err := b.Evaluate(`() => {
		const mark = document.querySelector('#ingredient-add .field:not(.field-info-check) .field-info');
		const tip = mark.querySelector('.field-tooltip').getBoundingClientRect();
		const icon = mark.getBoundingClientRect();
		return tip.bottom <= icon.top;
	}`)
	if err != nil {
		t.Fatalf("compare tooltip and pointer positions: %v", err)
	}
	if clearOfPointer != true {
		t.Error("the tooltip overlaps the hovered information mark")
	}

	if err := b.GetByRole("heading", playwright.PageGetByRoleOptions{Name: "Add an Ingredient"}).Click(); err != nil {
		t.Fatalf("click outside the tooltip: %v", err)
	}
	visible, err = tip.IsVisible()
	if err != nil {
		t.Fatalf("read tooltip visibility after an outside click: %v", err)
	}
	if visible {
		t.Error("the tooltip stays open after clicking outside")
	}

	for _, width := range []int{1280, 390, 360, 320} {
		if err := b.SetViewportSize(width, 844); err != nil {
			t.Fatalf("size the page to %dpx: %v", width, err)
		}
		aligned, err := b.Evaluate(`() => {
			const checkbox = document.querySelector('#ingredient-add .field-info-check input[type="checkbox"]');
			const controls = [...document.querySelectorAll('#ingredient-add select')];
			const center = element => { const r = element.getBoundingClientRect(); return r.top + r.height / 2; };
			return controls.every(control => Math.abs(center(checkbox) - center(control)) < 5);
		}`)
		if err != nil {
			t.Fatalf("compare checkbox and select positions: %v", err)
		}
		if width >= 360 && aligned != true {
			t.Errorf("at %dpx, Use from frozen doesn't align with its selects", width)
		}
		if width == 320 {
			mobileLayout, err := b.Evaluate(`() => {
				const field = document.querySelector('#ingredient-add .field-info-check');
				const label = field.querySelector('.field-label').getBoundingClientRect();
				const checkbox = field.querySelector('input[type="checkbox"]').getBoundingClientRect();
				return checkbox.top >= label.bottom && document.documentElement.scrollWidth <= innerWidth;
			}`)
			if err != nil {
				t.Fatalf("measure the narrow mobile layout: %v", err)
			}
			if mobileLayout != true {
				t.Error("at 320px, the checkbox isn't under its label or the page overflows")
			}
		}
		if width < 600 {
			labelFits, err := b.Evaluate(`() => {
				const label = document.querySelector('#ingredient-add .field-info-check > .field-label');
				const style = getComputedStyle(label);
				return label.getBoundingClientRect().height <= parseFloat(style.lineHeight) * 2 + 1;
			}`)
			if err != nil {
				t.Fatalf("measure the mobile label: %v", err)
			}
			if labelFits != true {
				t.Error("at 390px, the Use from frozen label wraps beyond two lines")
			}
		}
		if width == 1280 {
			iconFits, err := b.Evaluate(`() => {
				const field = document.querySelector('#ingredient-add .field-info-check');
				const label = field.querySelector('.field-label label');
				const range = document.createRange();
				range.selectNodeContents(label);
				const text = [...range.getClientRects()].at(-1);
				const icon = field.querySelector('.field-info').getBoundingClientRect();
				return Math.abs(icon.left - text.right) <= 6;
			}`)
			if err != nil {
				t.Fatalf("measure the desktop label and icon: %v", err)
			}
			if iconFits != true {
				t.Error("at desktop width, the Use from frozen icon is separated from its label")
			}
		}
	}

	if err := b.SetViewportSize(390, 844); err != nil {
		t.Fatalf("size the page as a phone: %v", err)
	}
	checkMark := b.Locator("#ingredient-add .field-info-check .field-info")
	checkTip := checkMark.Locator(".field-tooltip")
	if err := checkMark.Locator(".field-info-trigger").Click(); err != nil {
		t.Fatalf("tap the information mark: %v", err)
	}
	visible, err = checkTip.IsVisible()
	if err != nil {
		t.Fatalf("read tooltip visibility after a tap: %v", err)
	}
	if !visible {
		t.Error("tapping the information mark doesn't open the tooltip")
	}
	withinViewport, err := b.Evaluate(`() => {
		const field = document.querySelector('#ingredient-add .field-info-check');
		const label = field.querySelector('.field-label label');
		const range = document.createRange();
		range.selectNodeContents(label);
		const textRects = [...range.getClientRects()];
		const lastText = textRects[textRects.length - 1];
		const icon = field.querySelector('.field-info').getBoundingClientRect();
		const tip = field.querySelector('.field-tooltip');
		const r = tip.getBoundingClientRect();
		const nav = document.querySelector('.shell');
		const navBox = nav.getBoundingClientRect();
		return r.left >= 0 && r.right <= innerWidth && r.top >= 0 && r.bottom <= innerHeight
			&& Math.abs(icon.left - lastText.right) <= 6
			&& getComputedStyle(tip).overflowY !== 'auto'
			&& scrollY === 0 && navBox.top === innerHeight - navBox.height
			&& getComputedStyle(nav).visibility === 'visible';
	}`)
	if err != nil {
		t.Fatalf("measure the mobile tooltip, label and navbar: %v", err)
	}
	if withinViewport != true {
		t.Error("the mobile tooltip overflows, scrolls, separates from its label, or shifts the navbar")
	}
	if err := b.GetByRole("heading", playwright.PageGetByRoleOptions{Name: "Add an Ingredient"}).Click(); err != nil {
		t.Fatalf("tap outside the tooltip: %v", err)
	}
	visible, err = checkTip.IsVisible()
	if err != nil {
		t.Fatalf("read tooltip visibility after an outside tap: %v", err)
	}
	if visible {
		t.Error("tapping outside doesn't dismiss the tooltip")
	}

	b.Open(t, "/recipes/new")
	name := b.GetByLabel("Ingredient").First()
	if err := name.Fill("whole chicken"); err != nil {
		t.Fatalf("type a new Ingredient: %v", err)
	}
	if err := name.Press("Tab"); err != nil {
		t.Fatalf("leave the Ingredient name: %v", err)
	}
	checkField := b.Locator(".ingredient-row .field-info-check")
	if err := expect.Locator(checkField).ToBeVisible(); err != nil {
		t.Fatalf("wait for the new Ingredient's fields: %v", err)
	}
	for _, width := range []int{1280, 390, 360, 320} {
		if err := b.SetViewportSize(width, 844); err != nil {
			t.Fatalf("size the Recipe form to %dpx: %v", width, err)
		}
		labelFits, err := b.Evaluate(`() => {
			const label = document.querySelector('.ingredient-row .field-info-check > .field-label');
			const style = getComputedStyle(label);
			return label.getBoundingClientRect().height <= parseFloat(style.lineHeight) * 2 + 1;
		}`)
		if err != nil {
			t.Fatalf("measure the Recipe label at %dpx: %v", width, err)
		}
		if labelFits != true {
			t.Errorf("at %dpx, the Recipe label wraps beyond two lines", width)
		}
	}
}

// Posted by htmx, the edits a plain post makes answer in place too: a value required, a
// rename to another Ingredient refused and one close to another suggested, then
// confirmed; the unit changed while nothing refers to the Ingredient; fibre and sugar
// made unknown; and the Kitchen page holding what it held.
func TestTheIngredientsSheetRefusesAndConfirmsEditsInPlace(t *testing.T) {
	s := kitchenWith(t, egg, apptest.IngredientFormValues{
		Name: "rice", Unit: "g", UsualLocation: "pantry", Kcal: "350", Protein: "7", Carbs: "78", Fat: "0.6", Fibre: "1.3", Sugar: "0.1",
	})
	post := func(what, name string, set map[string]string, status int) apptest.Response {
		t.Helper()
		_, src := apptest.IngredientLinks(t, s.HTMXGet(t, "/ingredients/list").Body, name)
		form := apptest.IngredientEditForm(t, s.HTMXGet(t, src).Body, name)
		for field, v := range set {
			form.Values.Set(field, v)
		}
		got := s.HTMXPostForm(t, form.Action, form.Values)
		if got.StatusCode != status || strings.Contains(got.Body, "<html") {
			t.Fatalf("%s from the sheet answered %d, want %d and a fragment:\n%s", what, got.StatusCode, status, got.Body)
		}
		return got
	}

	blank := post("blanking rice's calories", "rice", map[string]string{"kcal": ""}, http.StatusUnprocessableEntity)
	if !strings.Contains(apptest.Text(blank.Body), "Required.") || !strings.Contains(blank.Body, `aria-invalid="true"`) {
		t.Errorf("the sheet refusing rice without calories shows: %s", apptest.Text(blank.Body))
	}

	taken := post("renaming rice to egg", "rice", map[string]string{"name": "Large egg"}, http.StatusUnprocessableEntity)
	if !strings.Contains(apptest.Text(taken.Body), "You already have egg: one food is one Ingredient.") {
		t.Errorf("the sheet refusing rice renamed egg shows: %s", apptest.Text(taken.Body))
	}
	if got := apptest.IngredientEditForm(t, taken.Body, "Large egg").Get("kcal"); got != "350" {
		t.Errorf("the refused edit form holds kcal %q, want what was typed", got)
	}

	near := post("renaming rice to eggs", "rice", map[string]string{"name": "eggs"}, http.StatusUnprocessableEntity)
	if !strings.Contains(apptest.Text(near.Body), "Did you mean egg?") {
		t.Errorf("the sheet suggesting egg shows: %s", apptest.Text(near.Body))
	}
	confirm := apptest.IngredientEditForm(t, near.Body, "eggs")
	if confirm.Get("confirm") != "eggs" {
		t.Errorf("the edit form suggesting egg confirms %q, want eggs", confirm.Get("confirm"))
	}
	confirmed := s.HTMXPostForm(t, confirm.Action, confirm.Values)
	if notices := apptest.Notices(t, confirmed.Body); confirmed.StatusCode != http.StatusOK || !slices.Equal(notices, []string{"Saved eggs."}) {
		t.Errorf("confirming eggs from the sheet answered %d, confirming %q", confirmed.StatusCode, notices)
	}

	post("changing eggs to pieces", "eggs", map[string]string{"unit": "piece", "fibre": "", "sugar": ""}, http.StatusOK)
	if shown := apptest.Text(s.HTMXGet(t, "/ingredients/list?q=eggs").Body); !strings.Contains(shown, "eggs 350 kcal per piece Pantry") {
		t.Errorf("the sheet after changing eggs shows: %s", shown)
	}

	s.Counts("eggs", "", "6", "")
	post("changing eggs' calories", "eggs", map[string]string{"kcal": "140"}, http.StatusOK)
	s.Open("/kitchen")
	s.Sees("Pantry eggs 6 pieces")
}

// An Ingredient kept anywhere but the freezer can't be used from frozen: choosing another
// place unchecks and disables it.
func TestBrowserUseFromFrozenOnlyInTheFreezer(t *testing.T) {
	b := signedUpBrowser(t)
	b.Open(t, "/ingredients/new")
	usual, frozen := b.Locator("#ingredient-add [name=usual]"), b.Locator("#ingredient-add [name=use_from_frozen]")
	freezerOnly(t, usual, frozen)
}

// freezerOnly checks `frozen` is enabled once `usual` is the freezer, and unchecked and
// disabled once it is the fridge.
func freezerOnly(t *testing.T, usual, frozen playwright.Locator) {
	t.Helper()
	expect := playwright.NewPlaywrightAssertions()
	if _, err := usual.SelectOption(playwright.SelectOptionValues{Labels: &[]string{"Freezer"}}); err != nil {
		t.Fatalf("choose the freezer: %v", err)
	}
	if err := frozen.Check(); err != nil {
		t.Fatalf("use it from frozen: %v", err)
	}
	if _, err := usual.SelectOption(playwright.SelectOptionValues{Labels: &[]string{"Fridge"}}); err != nil {
		t.Fatalf("choose the fridge: %v", err)
	}
	if err := expect.Locator(frozen).ToBeDisabled(); err != nil {
		t.Errorf("use from frozen stays enabled in the fridge: %v", err)
	}
	if err := expect.Locator(frozen).Not().ToBeChecked(); err != nil {
		t.Errorf("use from frozen stays checked in the fridge: %v", err)
	}
}

// An edit that takes an Ingredient out of the search hands the focus to the search, as
// its line isn't listed again.
func TestBrowserAnEditOutOfTheSearchFocusesIt(t *testing.T) {
	b := signedUpBrowser(t)
	b.Open(t, "/kitchen")
	if err := b.Locator("main").GetByRole("link", playwright.LocatorGetByRoleOptions{Name: "Ingredients"}).First().Click(); err != nil {
		t.Fatalf("open the Ingredients: %v", err)
	}
	sheet := b.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Ingredients"})
	fillsIngredient(t, sheet, "rice")
	b.SeesNotice(t, "Added rice.")

	expect := playwright.NewPlaywrightAssertions()
	search := sheet.GetByRole("searchbox")
	if err := search.Fill("rice"); err != nil {
		t.Fatalf("search rice: %v", err)
	}
	// Listed for the search, its line carries it.
	line := sheet.Locator(`a.ingredient-line[href*="q=rice"]`)
	if err := expect.Locator(line).ToHaveCount(1); err != nil {
		t.Fatalf("the search doesn't find rice: %v", err)
	}
	if err := line.Click(); err != nil {
		t.Fatalf("open rice's line: %v", err)
	}
	edit := b.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "rice · Pantry"})
	if err := edit.Locator("input[name=name]").Fill("beans"); err != nil {
		t.Fatalf("rename rice: %v", err)
	}
	if err := edit.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Save"}).Click(); err != nil {
		t.Fatalf("save beans: %v", err)
	}
	b.SeesNotice(t, "Saved beans.")
	if err := expect.Locator(sheet.Locator("a.ingredient-line")).ToHaveCount(0); err != nil {
		t.Fatalf("the search still lists beans: %v", err)
	}
	if err := expect.Locator(search).ToBeFocused(); err != nil {
		t.Errorf("the focus isn't handed to the search: %v", err)
	}
}

func TestASuggestionAlreadyShownIsntAskedAgainAfterAnotherRefusal(t *testing.T) {
	s := kitchenWith(t, egg)
	form := apptest.Form(t, s.Get(t, "/ingredients/new").Body, "ingredient-add")
	near := egg
	near.Name = "eggs"
	near.Fill(form)
	form = apptest.Form(t, s.PostForm(t, form.Action, form.Values).Body, "ingredient-add")
	form.Values.Set("kcal", "")
	refused := s.PostForm(t, form.Action, form.Values)
	if shown := apptest.Text(refused.Body); !strings.Contains(shown, "Did you mean egg?") {
		t.Errorf("refused for its calories, the form no longer suggests egg: %s", shown)
	}
	form = apptest.Form(t, refused.Body, "ingredient-add")
	form.Values.Set("kcal", "70")
	if added := s.PostForm(t, form.Action, form.Values); added.StatusCode != http.StatusOK {
		t.Errorf("adding eggs past the suggestion answered %d: %s", added.StatusCode, apptest.Text(added.Body))
	}
}
