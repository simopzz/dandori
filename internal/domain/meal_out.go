package domain

import "strings"

// The Meal Out estimate's fields.
const (
	MealOutKcal    = "kcal"
	MealOutProtein = "protein"
	MealOutCarbs   = "carbs"
	MealOutFat     = "fat"
	MealOutFibre   = "fibre"
	MealOutSugar   = "sugar"
)

func MealOutRequired(field string) bool { return field != MealOutFibre && field != MealOutSugar }

// ParseMealOut takes whole numbers only, and fibre and sugar as Unknown when left blank.
func ParseMealOut(typed map[string]string) (Nutrition, map[string]Problem) {
	problems := map[string]Problem{}
	read := func(field string) Amount {
		if !MealOutRequired(field) && strings.TrimSpace(typed[field]) == "" {
			return Unknown
		}
		v, problem := parseWhole(typed[field])
		switch {
		case problem != "":
		case v < 0:
			problem = Negative
		case v >= maxAmount:
			problem = TooLarge
		}
		if problem != "" {
			problems[field] = problem
			return Unknown
		}
		return Known(float64(v))
	}
	n := Nutrition{
		Kcal: read(MealOutKcal), Protein: read(MealOutProtein), Carbs: read(MealOutCarbs), Fat: read(MealOutFat),
		Fibre: read(MealOutFibre), Sugar: read(MealOutSugar),
	}
	return n, problems
}
