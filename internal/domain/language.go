package domain

// Language is what a User's pages and Food Terms are in (ADR-0015), as an ISO 639-1 code.
type Language string

const (
	English Language = "en"
	Italian Language = "it"
)

var Languages = []Language{English, Italian}

// EnglishName is `l` as a prompt names it to the model.
func (l Language) EnglishName() string {
	return map[Language]string{English: "English", Italian: "Italian"}[l]
}

func ParseLanguage(code string) (Language, bool) {
	for _, l := range Languages {
		if string(l) == code {
			return l, true
		}
	}
	return "", false
}

// FoodTerms counts those a User has written. A feature that brings one adds its count
// here and to Any.
type FoodTerms struct {
	Ingredients  int
	Portions     int
	Recipes      int
	RecipeDrafts int
	Exclusions   int
	Allergies    int
}

func (f FoodTerms) Any() bool {
	return f.Ingredients > 0 || f.Portions > 0 || f.Recipes > 0 || f.RecipeDrafts > 0 || f.Exclusions > 0 || f.Allergies > 0
}

// LanguageCanChange is true only until the User has written a Food Term: an Ingredient is
// identified by its name, so mixing languages would split one food in two.
func LanguageCanChange(f FoodTerms) bool { return !f.Any() }
