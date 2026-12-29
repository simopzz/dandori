package domain

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

type Unit string

const (
	Grams       Unit = "g"
	Millilitres Unit = "ml"
	Pieces      Unit = "piece"
)

var Units = []Unit{Grams, Millilitres, Pieces}

type StorageLocation string

const (
	Pantry  StorageLocation = "pantry"
	Fridge  StorageLocation = "fridge"
	Freezer StorageLocation = "freezer"
)

var StorageLocations = []StorageLocation{Pantry, Fridge, Freezer}

type Ingredient struct {
	ID int64
	// Name is as typed; NormaliseIngredientName makes the key that identifies it.
	Name string
	Unit Unit
	// Nutrition is per 100 g, per 100 ml or per piece, as Unit says.
	Nutrition     Nutrition
	UsualLocation StorageLocation
	// UseFromFrozen says freezer stock is used without thawing. It is meaningful only
	// when UsualLocation is Freezer.
	UseFromFrozen bool
	Staple        bool
}

func (ing Ingredient) IsNew() bool { return ing.ID == 0 }

// Nutrition is calories, and grams of the rest. Of an Ingredient's, only fibre and sugar
// may be Unknown.
type Nutrition struct {
	Kcal, Protein, Carbs, Fat, Fibre, Sugar Amount
}

// Amount is a nutritional value, or Unknown, which is never 0.
type Amount struct {
	Value float64
	Known bool
}

var Unknown = Amount{}

func Known(v float64) Amount { return Amount{Value: v, Known: true} }

// AmountOf is Unknown for nil, as the database's null.
func AmountOf(v *float64) Amount {
	if v == nil {
		return Unknown
	}
	return Known(*v)
}

// OrNil is what AmountOf reads back.
func (a Amount) OrNil() *float64 {
	if !a.Known {
		return nil
	}
	return &a.Value
}

// Problem is why a value is refused, "" when it isn't.
type Problem string

const (
	Required   Problem = "required"
	NotANumber Problem = "not a number"
	Negative   Problem = "negative"
	TooPrecise Problem = "more than one decimal place"
	TooLarge   Problem = "too large"
	NotWhole   Problem = "not a whole number"
)

// maxAmount bounds a nutritional value: no food holds 10000 kcal in 100 g or a piece.
const maxAmount = 10000

// ParseAmount reads blank as Unknown, and a decimal point or comma.
func ParseAmount(typed string) (Amount, Problem) {
	typed = strings.ReplaceAll(strings.TrimSpace(typed), ",", ".")
	if typed == "" {
		return Unknown, ""
	}
	v, err := strconv.ParseFloat(typed, 64)
	switch {
	case err != nil || math.IsNaN(v) || math.IsInf(v, 0):
		return Unknown, NotANumber
	case v < 0:
		return Unknown, Negative
	case v >= maxAmount:
		return Unknown, TooLarge
	case math.Abs(v*10-math.Round(v*10)) > 1e-9:
		return Unknown, TooPrecise
	}
	return Known(v), ""
}

func (n Nutrition) Problems() map[string]Problem {
	problems := map[string]Problem{}
	for field, a := range map[string]Amount{"kcal": n.Kcal, "protein": n.Protein, "carbs": n.Carbs, "fat": n.Fat} {
		if !a.Known {
			problems[field] = Required
		}
	}
	return problems
}

func ParseNutrition(typed map[string]string) (Nutrition, map[string]Problem) {
	problems := map[string]Problem{}
	read := func(field string) Amount {
		a, problem := ParseAmount(typed[field])
		if problem != "" {
			problems[field] = problem
		}
		return a
	}
	n := Nutrition{
		Kcal: read("kcal"), Protein: read("protein"), Carbs: read("carbs"), Fat: read("fat"),
		Fibre: read("fibre"), Sugar: read("sugar"),
	}
	for field, problem := range n.Problems() {
		if _, refused := problems[field]; !refused {
			problems[field] = problem
		}
	}
	return n, problems
}

func (i Ingredient) Problems() map[string]Problem {
	problems := i.Nutrition.Problems()
	if strings.TrimSpace(i.Name) == "" {
		problems["name"] = Required
	}
	if !slices.Contains(Units, i.Unit) {
		problems["unit"] = Required
	}
	if !slices.Contains(StorageLocations, i.UsualLocation) {
		problems["usual"] = Required
	}
	if i.UseFromFrozen && i.UsualLocation != Freezer {
		problems["use_from_frozen"] = Required
	}
	return problems
}

// NormaliseIngredientName is the key two names of one food share: size and grade words
// ("large egg", "extra virgin olive oil") don't count. Plurals do: telling them by rule
// also merges different foods ("pesce" and "pesca").
func NormaliseIngredientName(l Language, name string) string {
	words := strings.Fields(strings.ToLower(typographicApostrophes.Replace(name)))
	if kept := withoutSizeWords(l, words); len(kept) > 0 {
		words = kept
	}
	return strings.Join(words, " ")
}

// typographicApostrophes folds what phones type, so "fiocchi d’avena" is
// "fiocchi d'avena".
var typographicApostrophes = strings.NewReplacer("’", "'", "‘", "'")

// sizeWords don't make a food another Ingredient. Each is one word, or a run of them.
var sizeWords = map[Language][][]string{
	English: {
		{"extra", "virgin"}, {"extra", "large"}, {"extra-virgin"}, {"extra-large"},
		{"small"}, {"medium"}, {"large"}, {"jumbo"},
	},
	Italian: {
		{"extra", "vergine"}, {"extravergine"},
		{"piccolo"}, {"piccola"}, {"piccoli"}, {"piccole"},
		{"medio"}, {"media"}, {"medi"}, {"medie"},
		{"grande"}, {"grandi"},
	},
}

func withoutSizeWords(l Language, words []string) []string {
	var kept []string
next:
	for i := 0; i < len(words); i++ {
		for _, run := range sizeWords[l] {
			if i+len(run) <= len(words) && slices.Equal(words[i:i+len(run)], run) {
				i += len(run) - 1
				continue next
			}
		}
		kept = append(kept, words[i])
	}
	return kept
}
