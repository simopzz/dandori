package domain

import (
	"math"
	"strings"
)

const (
	NotAboveZero Problem = "not above zero"
	ListedTwice  Problem = "listed twice"
	AboveTotal   Problem = "above the total minutes"
)

// maxMinutes bounds a Recipe's minutes: a week covers even a long ferment.
const maxMinutes = 7 * 24 * 60

type RecipeIngredient struct {
	Ingredient Ingredient
	Quantity   Quantity
}

// Recipe's Ingredients with no ID are new, to be created with it.
type Recipe struct {
	ID                          int64
	Name                        string
	PortionsAsWritten           int
	ActiveMinutes, TotalMinutes int
	SlotKinds                   []SlotKind
	Appliances                  []ApplianceKind
	Steps                       []string
	Ingredients                 []RecipeIngredient
}

func (r Recipe) IsDraft() bool { return r.ID == 0 }

// NutritionWithFloors is nutritional values added up. FibreFloor and SugarFloor say the
// value is at least that much, since some of what it adds up doesn't know it.
type NutritionWithFloors struct {
	Nutrition
	FibreFloor, SugarFloor bool
}

func ParseMinutes(typed string) (int, Problem) {
	n, problem := parseWhole(typed)
	switch {
	case problem != "":
		return 0, problem
	case n < 0:
		return 0, NotWhole
	case n > maxMinutes:
		return 0, TooLarge
	}
	return n, ""
}

// NormaliseRecipeName is the key no two of a User's Recipes share.
func NormaliseRecipeName(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// Problems are by field: `r`'s, then each of its Ingredients', in their order.
func (r Recipe) Problems(l Language) (map[string]Problem, []map[string]Problem) {
	problems := map[string]Problem{}
	if strings.TrimSpace(r.Name) == "" {
		problems["name"] = Required
	}
	if r.PortionsAsWritten < 1 {
		problems["portions"] = NotWhole
	} else if r.PortionsAsWritten > maxPortions {
		problems["portions"] = TooLarge
	}
	switch {
	case r.TotalMinutes <= 0:
		problems["total"] = NotAboveZero
	case r.TotalMinutes > maxMinutes:
		problems["total"] = TooLarge
	case r.ActiveMinutes > r.TotalMinutes:
		problems["active"] = AboveTotal
	}
	if r.ActiveMinutes < 0 {
		problems["active"] = NotWhole
	}
	if len(r.SlotKinds) == 0 {
		problems["slots"] = Required
	}
	if len(r.Ingredients) == 0 {
		problems["ingredients"] = Required
	}
	rows := make([]map[string]Problem, len(r.Ingredients))
	seen := map[string]bool{}
	for i, ri := range r.Ingredients {
		row := map[string]Problem{}
		if ri.Ingredient.ID == 0 {
			row = ri.Ingredient.Problems()
		}
		key := NormaliseIngredientName(l, ri.Ingredient.Name)
		if key != "" && seen[key] {
			row["name"] = ListedTwice
		}
		seen[key] = true
		if ri.Quantity <= 0 {
			row["quantity"] = NotAboveZero
		}
		rows[i] = row
	}
	return problems, rows
}

func (r Recipe) NutritionPerPortion() NutritionWithFloors {
	if r.PortionsAsWritten < 1 {
		return NutritionWithFloors{}
	}
	return perPortion(r.Ingredients, float64(r.PortionsAsWritten))
}

// perPortion takes `portions` that needn't be whole, and rounds each value to a
// whole number.
func perPortion(ingredients []RecipeIngredient, portions float64) NutritionWithFloors {
	amount := func(value func(Nutrition) Amount) (Amount, bool) {
		var total float64
		var known, unknown bool
		for _, ri := range ingredients {
			a := value(ri.Ingredient.Nutrition)
			if !a.Known {
				unknown = true
				continue
			}
			known = true
			total += a.Value * ri.Quantity.Number() / ri.Ingredient.Unit.per()
		}
		if !known {
			return Unknown, false
		}
		if unknown {
			return Known(math.Floor(total / portions)), true // rounded up, it would claim more than is known
		}
		return Known(math.Round(total / portions)), false
	}
	var n NutritionWithFloors
	n.Kcal, _ = amount(func(n Nutrition) Amount { return n.Kcal })
	n.Protein, _ = amount(func(n Nutrition) Amount { return n.Protein })
	n.Carbs, _ = amount(func(n Nutrition) Amount { return n.Carbs })
	n.Fat, _ = amount(func(n Nutrition) Amount { return n.Fat })
	n.Fibre, n.FibreFloor = amount(func(n Nutrition) Amount { return n.Fibre })
	n.Sugar, n.SugarFloor = amount(func(n Nutrition) Amount { return n.Sugar })
	return n
}

// per is the quantity an Ingredient's nutritional values are given for.
func (u Unit) per() float64 {
	if u == Pieces {
		return 1
	}
	return 100
}
