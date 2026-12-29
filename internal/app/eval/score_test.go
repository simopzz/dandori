package eval_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/simopzz/dandori/internal/domain"
)

// mainGroups are those whose lunches and dinners the eval counts: one counts for a group
// when its Portion holds at least groupGrams of it.
var mainGroups = []string{"legume", "fish", "red meat", "processed meat", "egg"}

const groupGrams = 30

// shortcut: a piece weighs pieceGrams and a ml a gram whatever the Ingredient; give
// Ingredients a weight per piece if a gram share ever needs to be exact.
const pieceGrams = 50

type evalIngredient struct {
	Name     string      `json:"name"`
	Unit     domain.Unit `json:"unit"`
	Quantity float64     `json:"quantity"`
}

func (i evalIngredient) grams() float64 {
	if i.Unit == domain.Pieces {
		return i.Quantity * pieceGrams
	}
	return i.Quantity
}

// evalPortion is a Portion of a Plan eaten at a lunch or a dinner, with what one
// Portion holds.
type evalPortion struct {
	Name        string
	Ingredients []evalIngredient
}

// plateScores are a Plan's lunches and dinners: how many count for each of mainGroups,
// per 7 days, and the vegetable share of their grams and the whole-grain share of their
// grains, NaN with no grams or no grains.
type plateScores struct {
	PerSevenDays    map[string]float64 `json:"per_7_days"`
	VegetableShare  measure            `json:"vegetable_share"`
	WholeGrainShare measure            `json:"whole_grain_share"`
}

// measure is null as JSON when NaN, which JSON has no number for.
type measure float64

func (m measure) MarshalJSON() ([]byte, error) {
	if math.IsNaN(float64(m)) {
		return []byte("null"), nil
	}
	return json.Marshal(float64(m))
}

// scorePlate takes `eaten` over `days` days, each Ingredient in the group `group` gives
// it, "" for one untagged.
func scorePlate(eaten []evalPortion, days int, group map[string]string) plateScores {
	s := plateScores{PerSevenDays: map[string]float64{}}
	for _, g := range mainGroups {
		s.PerSevenDays[g] = 0
	}
	var all, vegetable, whole, grain float64
	for _, p := range eaten {
		byGroup := map[string]float64{}
		for _, i := range p.Ingredients {
			byGroup[group[i.Name]] += i.grams()
			all += i.grams()
		}
		for _, g := range mainGroups {
			if byGroup[g] >= groupGrams {
				s.PerSevenDays[g]++
			}
		}
		vegetable += byGroup["vegetable"]
		whole += byGroup["whole grain"]
		grain += byGroup["whole grain"] + byGroup["refined grain"]
	}
	for g, n := range s.PerSevenDays {
		s.PerSevenDays[g] = n * 7 / float64(days)
	}
	s.VegetableShare, s.WholeGrainShare = share(vegetable, all), share(whole, grain)
	return s
}

func share(part, whole float64) measure {
	if whole == 0 {
		return measure(math.NaN())
	}
	return measure(part / whole)
}

func TestScorePlateCountsEachPortionEatenOfAGroup(t *testing.T) {
	group := map[string]string{"chickpeas": "legume", "spinach": "vegetable", "pasta": "refined grain", "whole pasta": "whole grain", "anchovies": "fish", "egg": "egg"}
	stew := evalPortion{"Chickpea stew", []evalIngredient{{"chickpeas", domain.Grams, 120}, {"spinach", domain.Grams, 80}}}
	pasta := evalPortion{"Pasta", []evalIngredient{{"pasta", domain.Grams, 60}, {"whole pasta", domain.Grams, 20}, {"anchovies", domain.Grams, 10}, {"egg", domain.Pieces, 1}}}

	got := scorePlate([]evalPortion{stew, stew, stew, pasta}, 7, group)

	want := map[string]float64{"legume": 3, "fish": 0, "red meat": 0, "processed meat": 0, "egg": 1}
	for g, n := range want {
		if got.PerSevenDays[g] != n {
			t.Errorf("%s per 7 days = %g, want %g", g, got.PerSevenDays[g], n)
		}
	}
	if want := 240.0 / 740; math.Abs(float64(got.VegetableShare)-want) > 1e-9 {
		t.Errorf("vegetable share = %g, want %g", got.VegetableShare, want)
	}
	if got.WholeGrainShare != 0.25 {
		t.Errorf("whole-grain share = %g, want 0.25", got.WholeGrainShare)
	}
}

func TestScorePlateIsPerSevenDaysAndNaNWithoutGrains(t *testing.T) {
	fish := evalPortion{"Salmon", []evalIngredient{{"salmon", domain.Grams, 150}}}

	got := scorePlate([]evalPortion{fish, fish}, 10, map[string]string{"salmon": "fish"})

	if got.PerSevenDays["fish"] != 1.4 {
		t.Errorf("fish per 7 days = %g, want 1.4", got.PerSevenDays["fish"])
	}
	if !math.IsNaN(float64(got.WholeGrainShare)) {
		t.Errorf("whole-grain share = %g, want NaN with no grains", got.WholeGrainShare)
	}
	if doc, err := json.Marshal(got); err != nil || !strings.Contains(string(doc), `"whole_grain_share":null`) {
		t.Errorf("as JSON = %s, %v, want a null whole-grain share", doc, err)
	}
}
