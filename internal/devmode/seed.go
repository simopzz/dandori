package devmode

import (
	"fmt"
	"net/http"
	"net/url"
)

// seedIngredient is an Ingredient the seed adds, counted to `stated` in its usual Storage
// Location unless `stated` is "".
type seedIngredient struct {
	name, usual, kcal, protein, carbs, fat, stated string
}

// The seed's kitchen, in whole numbers, which every Language's forms read the same.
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

// recipe is the Recipe form for two Portions of `name`, eaten at `slots`, of
// `ingredientQuantities`, each an Ingredient's name then its quantity, made with `steps`
// on the hob.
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

// Seed gives the signed-in User a kitchen ready to plan: Targets, appliances, the
// Ingredients above with rice and oats counted, and two Recipes. It posts the app's own
// forms to `next`, as the User, so what it writes is what they would have typed. It
// answers 204, 409 before the User has signed in and chosen a Language, and 422 naming
// the first post the app refused, such as an Ingredient they already have.
func Seed(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v := newVisitor(r.Context(), next, "the signed-in User")
		for _, c := range r.Cookies() {
			v.cookies[c.Name] = c
		}
		if v.do(http.MethodGet, "/profile", nil).Code != http.StatusOK {
			http.Error(w, "seed: sign in and choose a Language first", http.StatusConflict)
			return
		}
		if err := readyKitchen(v); err != nil {
			http.Error(w, "seed: "+err.Error(), http.StatusUnprocessableEntity)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
