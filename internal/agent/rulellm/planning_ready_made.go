package rulellm

import (
	"slices"

	"github.com/simopzz/dandori/internal/domain"
)

// newRecipeID is the id draft_recipe gives a Run's first Recipe Draft.
const newRecipeID = -1

// readyMadeRecipe is the ready-made Recipe, as draft_recipe takes it and as the rules
// plan it.
type readyMadeRecipe struct {
	submitted submittedRecipe
	recipe    domain.Recipe
}

// readyMadeRecipe is nil when the User already has the Recipe, excludes a food in it,
// owns no appliance for it or measures an Ingredient of it in another unit.
func (p *planningPrompt) readyMadeRecipe() *readyMadeRecipe {
	submitted := readyMadeRecipes[p.language]
	name := domain.NormaliseRecipeName(submitted.Name)
	if slices.ContainsFunc(p.recipes, func(r domain.Recipe) bool { return domain.NormaliseRecipeName(r.Name) == name }) {
		return nil
	}
	recipe := domain.Recipe{ID: newRecipeID, Name: submitted.Name, PortionsAsWritten: submitted.Portions, SlotKinds: submitted.SlotKinds, Appliances: submitted.Appliances}
	for _, si := range submitted.Ingredients {
		ing := domain.Ingredient{Name: si.Name, Unit: si.Unit, UsualLocation: si.New.Usual, Staple: si.New.Staple}
		normalised := domain.NormaliseIngredientName(p.language, si.Name)
		if i := slices.IndexFunc(p.ingredients, func(known domain.Ingredient) bool {
			return domain.NormaliseIngredientName(p.language, known.Name) == normalised
		}); i >= 0 {
			ing = p.ingredients[i]
		}
		if ing.Unit != si.Unit {
			return nil
		}
		recipe.Ingredients = append(recipe.Ingredients, domain.RecipeIngredient{Ingredient: ing, Quantity: domain.QuantityOf(si.Quantity)})
	}
	if !p.canCook(recipe) {
		return nil
	}
	return &readyMadeRecipe{submitted, recipe}
}

// readyMadeRecipes is made of what a Demo Kitchen of either Language still holds in the
// current Cycle, whose Delivery has come: the Italian one has no pasta left.
var readyMadeRecipes = map[domain.Language]submittedRecipe{
	domain.English: {
		Name: "Potatoes with spinach, chickpeas and feta", Portions: 2, ActiveMinutes: 10, TotalMinutes: 25,
		SlotKinds: []domain.SlotKind{domain.Lunch, domain.Dinner}, Appliances: []domain.ApplianceKind{domain.Hob},
		Steps: []string{"Boil the potatoes in chunks for 15 minutes.", "Wilt the spinach in the oil and warm the chickpeas in it.", "Toss with the potatoes and crumble the feta over."},
		Ingredients: []submittedIngredient{
			{Name: "potatoes", Quantity: 300, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(77), Protein: value(2), Carbs: value(17), Fat: value(0), Fibre: value(2), Sugar: value(1), Usual: domain.Pantry}},
			{Name: "chickpeas", Quantity: 200, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(120), Protein: value(7), Carbs: value(16), Fat: value(3), Fibre: value(6), Sugar: value(1), Usual: domain.Pantry}},
			{Name: "spinach", Quantity: 200, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(23), Protein: value(3), Carbs: value(4), Fat: value(0), Fibre: value(2), Sugar: value(0), Usual: domain.Fridge}},
			{Name: "feta", Quantity: 100, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(264), Protein: value(14), Carbs: value(4), Fat: value(21), Fibre: value(0), Sugar: value(4), Usual: domain.Fridge}},
			{Name: "olive oil", Quantity: 20, Unit: domain.Millilitres, New: &newIngredient{
				Kcal: value(820), Protein: value(0), Carbs: value(0), Fat: value(91), Fibre: value(0), Sugar: value(0), Usual: domain.Pantry, Staple: true}},
		},
	},
	domain.Italian: {
		Name: "Patate con spinaci, ceci e feta", Portions: 2, ActiveMinutes: 10, TotalMinutes: 25,
		SlotKinds: []domain.SlotKind{domain.Lunch, domain.Dinner}, Appliances: []domain.ApplianceKind{domain.Hob},
		Steps: []string{"Lessa le patate a pezzi per 15 minuti.", "Fai appassire gli spinaci nell'olio e scaldaci i ceci.", "Unisci le patate e sbriciola sopra la feta."},
		Ingredients: []submittedIngredient{
			{Name: "patate", Quantity: 300, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(77), Protein: value(2), Carbs: value(17), Fat: value(0), Fibre: value(2), Sugar: value(1), Usual: domain.Pantry}},
			{Name: "ceci", Quantity: 200, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(120), Protein: value(7), Carbs: value(16), Fat: value(3), Fibre: value(6), Sugar: value(1), Usual: domain.Pantry}},
			{Name: "spinaci", Quantity: 200, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(23), Protein: value(3), Carbs: value(4), Fat: value(0), Fibre: value(2), Sugar: value(0), Usual: domain.Fridge}},
			{Name: "feta", Quantity: 100, Unit: domain.Grams, New: &newIngredient{
				Kcal: value(264), Protein: value(14), Carbs: value(4), Fat: value(21), Fibre: value(0), Sugar: value(4), Usual: domain.Fridge}},
			{Name: "olio d'oliva", Quantity: 20, Unit: domain.Millilitres, New: &newIngredient{
				Kcal: value(820), Protein: value(0), Carbs: value(0), Fat: value(91), Fibre: value(0), Sugar: value(0), Usual: domain.Pantry, Staple: true}},
		},
	},
}
