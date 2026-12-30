package story

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/simopzz/dandori/internal/domain"
)

var (
	seedIngredients = []storyIngredient{
		{name: words{en: "rice"}, unit: domain.Grams, usual: domain.Pantry, kcal: "350", protein: "7", carbs: "78", fat: "1", counted: "800"},
		{name: words{en: "oats"}, unit: domain.Grams, usual: domain.Pantry, kcal: "380", protein: "13", carbs: "60", fat: "7", counted: "500"},
		{name: words{en: "chicken breast"}, unit: domain.Grams, usual: domain.Fridge, kcal: "120", protein: "23", carbs: "0", fat: "3"},
		{name: words{en: "broccoli"}, unit: domain.Grams, usual: domain.Fridge, kcal: "34", protein: "3", carbs: "7", fat: "0"},
		{name: words{en: "yogurt"}, unit: domain.Grams, usual: domain.Fridge, kcal: "60", protein: "10", carbs: "4", fat: "0"},
	}
	seedRecipes = []storyRecipe{
		{
			name: words{en: "Chicken rice bowl"}, portions: "2", active: "15", total: "30", slots: []string{"lunch", "dinner"}, appliances: []string{"hob"},
			rows:  []recipeRow{{"chicken breast", "300"}, {"rice", "160"}, {"broccoli", "200"}},
			steps: []words{{en: "Cook the rice."}, {en: "Grill the chicken."}, {en: "Steam the broccoli."}},
		},
		{
			name: words{en: "Overnight oats"}, portions: "2", active: "15", total: "30", slots: []string{"breakfast"}, appliances: []string{"hob"},
			rows:  []recipeRow{{"oats", "100"}, {"yogurt", "300"}},
			steps: []words{{en: "Mix the oats into the yogurt and leave them in the fridge overnight."}},
		},
	}
)

// ErrNotSignedUp is a User who hasn't signed in and chosen a Language.
var ErrNotSignedUp = errors.New("sign in and choose a Language first")

// ReadyKitchen posts the app's own forms to `next`, signed in by the session `cookies`,
// so what it writes is what they would have typed. It fails naming the first post
// refused, such as an Ingredient they already have.
func ReadyKitchen(ctx context.Context, next http.Handler, cookies []*http.Cookie) error {
	v := newBrowser(ctx, next, "the signed-in User")
	for _, c := range cookies {
		v.cookies[c.Name] = c
	}
	if v.do(http.MethodGet, "/profile", nil).Code != http.StatusOK {
		return ErrNotSignedUp
	}
	return readyKitchen(v)
}

// readyKitchen gives the User `v` signs in as a kitchen ready to plan: Targets,
// appliances, the seed's Ingredients with rice and oats counted, and two Recipes.
func readyKitchen(v *browser) error {
	if _, err := v.post("/profile/targets", url.Values{"kcal": {"2200"}, "protein": {"130"}, "fibre": {"30"}, "sugar": {"50"}, "tolerance": {"8"}}); err != nil {
		return err
	}
	if _, err := v.post("/profile/appliances", url.Values{"appliances": {"hob", "oven", "microwave"}}); err != nil {
		return err
	}
	for _, ing := range seedIngredients {
		added, err := v.post("/ingredients", ing.form(domain.English))
		if err != nil {
			return err
		}
		if ing.counted == "" {
			continue
		}
		// Added to count, it redirects to its Count, which names its id.
		to, err := url.Parse(added)
		if err != nil {
			return err
		}
		count := url.Values{"ingredient": {to.Query().Get("ingredient")}, "location": {string(ing.usual)}, "stated": {ing.counted}}
		if _, err := v.post("/kitchen/count", count); err != nil {
			return err
		}
	}
	for _, r := range seedRecipes {
		if _, err := v.post("/recipes", r.form(domain.English, seedIngredients)); err != nil {
			return err
		}
	}
	return nil
}
