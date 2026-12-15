package domain

import (
	"slices"
	"strings"
)

// NormaliseFoods reads foods one per line or separated by commas or semicolons, each in
// lower case, its space collapsed and typographic apostrophes folded, without blanks or
// repeats. It is never nil, so an empty list is saved as empty.
func NormaliseFoods(typed string) []string {
	foods := []string{}
	for _, raw := range strings.FieldsFunc(typed, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		food := strings.Join(strings.Fields(strings.ToLower(typographicApostrophes.Replace(raw))), " ")
		if food != "" && !slices.Contains(foods, food) {
			foods = append(foods, food)
		}
	}
	return foods
}
