package domain

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
)

// suggestionSimilarity is how alike a name must be to a known Ingredient's to suggest it:
// a letter or two off a long name, or the words in another order, but not another food
// that shares a word ("petto di tacchino" is not "petto di pollo").
const suggestionSimilarity = 0.5

// searchSimilarity is how alike a name, or a run of its words, must be to what was typed
// for a search to find it: pg_trgm's default, looser than a suggestion, so a typo in one
// word finds the name it is in.
const searchSimilarity = 0.3

// ClosestIngredientName is the one of `known` a mistyped `name` most likely meant, if any
// is alike enough: the same once normalised, else one a slip away, since a slip breaks
// too many of a short word's trigrams, else the most similar.
func ClosestIngredientName(l Language, name string, known []string) (string, bool) {
	normalised := NormaliseIngredientName(l, name)
	typed := trigrams(normalised)
	var best, slip string
	bestScore := 0.0
	for _, k := range known {
		candidate := NormaliseIngredientName(l, k)
		if candidate == normalised {
			return k, true
		}
		if oneSlipApart(normalised, candidate) && (slip == "" || k < slip) {
			slip = k
		}
		score := similarity(typed, trigrams(candidate))
		if score > bestScore || score == bestScore && score > 0 && k < best {
			best, bestScore = k, score
		}
	}
	if slip != "" {
		return slip, true
	}
	if bestScore < suggestionSimilarity {
		return "", false
	}
	return best, true
}

// slipLetters is the fewest letters a name typed needs for a slip to be told from another
// food: shorter ones are a slip from too much.
const slipLetters = 3

// oneSlipApart reports whether `typed` is `known` with one slip: a letter dropped, added
// or changed, or two neighbours swapped.
func oneSlipApart(typed, known string) bool {
	a, b := []rune(typed), []rune(known)
	if len(a) < slipLetters {
		return false
	}
	head := 0
	for head < len(a) && head < len(b) && a[head] == b[head] {
		head++
	}
	a, b = a[head:], b[head:]
	switch {
	case len(a) == 0 || len(b) == 0:
		return len(a)+len(b) <= 1
	case slices.Equal(a[1:], b) || slices.Equal(a, b[1:]) || slices.Equal(a[1:], b[1:]):
		return true
	}
	return len(a) >= 2 && len(a) == len(b) && a[0] == b[1] && a[1] == b[0] && slices.Equal(a[2:], b[2:])
}

// SearchNames are the indices of the `names` that contain `query` or are spelt alike,
// whole or in a run of their words, all of them for a blank `query`. The most alike in a
// run come first, then the nearest as a whole, so milk leads coconut milk, then in the
// order given.
func SearchNames(query string, names []string) []int {
	query = fold(query)
	var found []int
	run, whole := map[int]float64{}, map[int]float64{}
	for i, name := range names {
		if query == "" {
			found = append(found, i)
			continue
		}
		score := runSimilarity(query, name)
		if strings.Contains(fold(name), query) || score >= searchSimilarity {
			found = append(found, i)
			run[i], whole[i] = score, similarity(trigrams(query), trigrams(name))
		}
	}
	slices.SortStableFunc(found, func(a, b int) int {
		return cmp.Or(cmp.Compare(run[b], run[a]), cmp.Compare(whole[b], whole[a]))
	})
	return found
}

func fold(s string) string {
	return strings.ToLower(strings.TrimSpace(typographicApostrophes.Replace(s)))
}

// runSimilarity is how alike `query` is to the run of `name`'s words most like it.
func runSimilarity(query, name string) float64 {
	typed := trigrams(query)
	best := 0.0
	ws := words(name)
	for i := range ws {
		for j := i + 1; j <= len(ws); j++ {
			best = max(best, similarity(typed, trigrams(strings.Join(ws[i:j], " "))))
		}
	}
	return best
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// trigrams pads each word with two spaces before and one after, as pg_trgm does.
func trigrams(s string) map[string]bool {
	set := map[string]bool{}
	for _, w := range words(s) {
		padded := []rune("  " + w + " ")
		for i := 0; i+3 <= len(padded); i++ {
			set[string(padded[i:i+3])] = true
		}
	}
	return set
}

// similarity is pg_trgm's: the share of `a`'s and `b`'s trigrams that both have.
func similarity(a, b map[string]bool) float64 {
	shared := 0
	for t := range a {
		if b[t] {
			shared++
		}
	}
	all := len(a) + len(b) - shared
	if all == 0 {
		return 0
	}
	return float64(shared) / float64(all)
}
