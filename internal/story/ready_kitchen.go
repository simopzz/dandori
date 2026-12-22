package story

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// seedIngredient isn't counted when `stated` is "".
type seedIngredient struct {
	name, usual, kcal, protein, carbs, fat, stated string
}

// The seed's kitchen is in whole numbers, which every Language's forms read the same.
var (
	seedIngredients = []seedIngredient{
		{"rice", "pantry", "350", "7", "78", "1", "800"},
		{"oats", "pantry", "380", "13", "60", "7", "500"},
		{"chicken breast", "fridge", "120", "23", "0", "3", ""},
		{"broccoli", "fridge", "34", "3", "7", "0", ""},
		{"yogurt", "fridge", "60", "10", "4", "0", ""},
	}
	seedRecipes = []url.Values{
		recipe("Chicken rice bowl", []string{"lunch", "dinner"}, []string{"chicken breast", "300", "rice", "160", "broccoli", "200"},
			"Cook the rice.", "Grill the chicken.", "Steam the broccoli."),
		recipe("Overnight oats", []string{"breakfast"}, []string{"oats", "100", "yogurt", "300"},
			"Mix the oats into the yogurt and leave them in the fridge overnight."),
	}
)

// recipe's `ingredientQuantities` are each an Ingredient's name then its quantity.
func recipe(name string, slots, ingredientQuantities []string, steps ...string) url.Values {
	f := url.Values{
		"name": {name}, "portions": {"2"}, "active": {"15"}, "total": {"30"},
		"slots": slots, "appliances": {"hob"}, "steps": steps,
	}
	for i := 0; i < len(ingredientQuantities); i += 2 {
		f.Set(fmt.Sprintf("ing_name_%d", i/2), ingredientQuantities[i])
		f.Set(fmt.Sprintf("ing_quantity_%d", i/2), ingredientQuantities[i+1])
	}
	return f
}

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
