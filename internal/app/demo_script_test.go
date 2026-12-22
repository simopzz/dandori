package app_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/devmode"
	"github.com/simopzz/dandori/internal/recipes"
)

// demoLanguages are the first Demo Kitchen of each Language.
var demoLanguages = []struct{ language, userID, summary string }{
	{"en", firstEnglishKitchenUserID, "Everything else in the Plan stays."},
	{"it", firstItalianKitchenUserID, "Il resto del Piano resta com'è."},
}

// slotsToCome are the current Cycle's at the demo's Wednesday, 12:30.
func slotsToCome() []string {
	slots := []string{"2026-11-25 snack", "2026-11-25 dinner"}
	for _, day := range []string{"2026-11-26", "2026-11-27", "2026-11-28"} {
		for _, kind := range []string{"breakfast", "lunch", "snack", "dinner"} {
			slots = append(slots, day+" "+kind)
		}
	}
	return slots
}

type storedPortion struct{ Name, Prepared, Location, Eaten string }

// planOf is the Planned Portions of the User's latest Plan Proposal of `status`, and the
// name of what it puts in each Slot from Wednesday's snack on: no page shows where a
// Planned Portion is kept.
func planOf(t *testing.T, h *apptest.Harness, userID, status string) (planned []storedPortion, nameBySlot map[string]string) {
	t.Helper()
	var doc string
	h.Scan(t, &doc, `
		WITH latest AS (
			SELECT p.id FROM plan_proposal p JOIN cycle_run cr ON cr.run_id = p.run_id JOIN cycle c ON c.id = cr.cycle_id
			WHERE p.user_id = $1 AND p.status = $2 AND c.delivery_on = '2026-11-22' ORDER BY p.id DESC LIMIT 1
		), made AS (
			SELECT pp.id, ps.plan_proposal_id, coalesce(r.name, i.name) AS name, ps.prepared_on || ' ' || ps.prepared_kind AS prepared,
				pp.location, coalesce(pp.eat_on || ' ' || pp.eat_kind, '') AS eaten
			FROM planned_portion pp JOIN prep_session ps ON ps.id = pp.prep_session_id
			LEFT JOIN recipe r ON r.id = ps.recipe_id LEFT JOIN ingredient i ON i.id = ps.ingredient_id
		), slotted AS (
			SELECT coalesce(m.name, p.name) AS name, '' AS prepared, '' AS location, k.eat_on || ' ' || k.eat_kind AS eaten
			FROM kept_portion k LEFT JOIN made m ON m.id = k.planned_portion_id LEFT JOIN portion p ON p.id = k.portion_id
			WHERE k.plan_proposal_id = (SELECT id FROM latest)
		)
		SELECT coalesce(json_agg(x), '[]')::text FROM (
			SELECT name, prepared, location, eaten FROM made WHERE plan_proposal_id = (SELECT id FROM latest)
			UNION ALL SELECT * FROM slotted
		) x`, userID, status)
	var all []storedPortion
	if err := json.Unmarshal([]byte(doc), &all); err != nil {
		t.Fatal(err)
	}
	toCome := slotsToCome()
	nameBySlot = map[string]string{}
	for _, p := range all {
		if slices.Contains(toCome, p.Prepared) {
			planned = append(planned, p)
		}
		if slices.Contains(toCome, p.Eaten) {
			nameBySlot[p.Eaten] = p.Name
		}
	}
	return planned, nameBySlot
}

// inDemoKitchens runs `test` in a Demo Kitchen of each Language, both at once.
func inDemoKitchens(t *testing.T, test func(t *testing.T, s *apptest.Scenario, userID, summary string)) {
	for _, l := range demoLanguages {
		t.Run(l.language, func(t *testing.T) {
			s := apptest.NewScenario(t, apptest.WithDemo(2, recipes.DemoLLM{}))
			tryTheDemo(t, s.Harness, nil, l.language)
			test(t, s, l.userID, l.summary)
		})
	}
}

// scriptPlansAround submits Plan around it for the current Cycle and waits for its Run.
func scriptPlansAround(s *apptest.Scenario) {
	s.Open("/plan")
	s.Submits("plan-around-it")
	s.Settle()
}

// emptyBefore is what the story's Meal Out on Monday left empty.
const emptyBefore = "2026-11-26 lunch"

// repairs plans around what was reported, checks that the Plan Proposal keeps every
// Portion `touched` is false for and fills every Slot to come but `empty`, then
// approves it.
func repairs(t *testing.T, s *apptest.Scenario, userID, summary string, empty []string, touched func(storedPortion) bool) {
	t.Helper()
	planned, names := planOf(t, s.Harness, userID, "approved")
	scriptPlansAround(s)
	s.Open("/plan")
	s.Sees(summary)
	repaired, repairedNames := planOf(t, s.Harness, userID, "pending")
	for _, p := range planned {
		if !touched(p) && !slices.Contains(repaired, p) {
			t.Errorf("the repair lost %+v:\n%+v", p, repaired)
		}
	}
	for _, slot := range slotsToCome() {
		name, filled := repairedNames[slot]
		switch {
		case slices.Contains(empty, slot):
			if filled {
				t.Errorf("the repair puts %s at %s, which has a Deviation", name, slot)
			}
		case !filled:
			t.Errorf("the repair leaves %s empty", slot)
		case slot != emptyBefore && !touched(storedPortion{Name: names[slot], Eaten: slot}) && name != names[slot]:
			t.Errorf("the repair changes %s from %s to %s", slot, names[slot], name)
		}
	}
	s.Submits("approve")
	s.SeesNotice(map[string]string{firstEnglishKitchenUserID: "Plan approved.", firstItalianKitchenUserID: "Piano approvato."}[userID])
}

func deviationPath(slot string) string {
	on, kind, _ := strings.Cut(slot, " ")
	return fmt.Sprintf("/plan/slots/%s/%s/deviation", on, kind)
}

func repairsAroundEverySlot(t *testing.T, form string) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, userID, summary string) {
		for _, slot := range slotsToCome() {
			t.Run(slot, func(t *testing.T) {
				s.Open(deviationPath(slot))
				s.Submits(form)
				// What was prepared at the Slot is gone, whatever Slot it filled.
				planned, _ := planOf(t, s.Harness, userID, "approved")
				var emptied []string
				for _, p := range planned {
					if p.Prepared == slot && p.Eaten != "" {
						emptied = append(emptied, p.Eaten)
					}
				}
				repairs(t, s, userID, summary, []string{slot}, func(p storedPortion) bool {
					return p.Prepared == slot || p.Eaten == slot || slices.Contains(emptied, p.Eaten)
				})
				s.PostForm(t, "/demo/start-again", nil)
			})
		}
	})
}

func TestTheDemoScriptRepairsAroundAMealOutOnAnySlotToCome(t *testing.T) {
	repairsAroundEverySlot(t, "log-meal-out")
}

func TestTheDemoScriptRepairsAroundASkippedSlotToCome(t *testing.T) {
	repairsAroundEverySlot(t, "log-skipped")
}

// Tuesday's dinner made Friday's lunch too.
const tuesdaysSecondPortion = "2026-11-27 lunch"

func TestTheDemoScriptRepairsAfterAPrepSessionNotPrepared(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, userID, summary string) {
		var id int64
		s.Scan(t, &id, `SELECT max(id) FROM prep_session WHERE user_id = $1 AND prepared_on = '2026-11-24' AND prepared_kind = 'dinner'`, userID)
		s.Open(fmt.Sprintf("/plan/prep-sessions/%d/not-prepared", id))
		s.SubmitsWith("log-not-prepared", map[string]string{"2026-11-24_dinner_kind": "skipped"})
		repairs(t, s, userID, summary, nil, func(p storedPortion) bool { return p.Eaten == tuesdaysSecondPortion })
	})
}

func TestTheDemoScriptRepairsAfterPortionsDiscarded(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, userID, summary string) {
		var id int64
		s.Scan(t, &id, `
			SELECT p.id FROM portion p JOIN planned_portion pp ON pp.id = p.planned_portion_id JOIN prep_session ps ON ps.id = pp.prep_session_id
			WHERE p.user_id = $1 AND ps.prepared_on = '2026-11-24' AND pp.eat_on = '2026-11-27'`, userID)
		s.Open(fmt.Sprintf("/kitchen/portions/discard?portion=%d&location=fridge", id))
		s.SubmitsWith("discard-form", map[string]string{"quantity": "1"})
		repairs(t, s, userID, summary, nil, func(p storedPortion) bool { return p.Eaten == tuesdaysSecondPortion })
	})
}

// The Plan has the chicken and the salmon, and the freezer Portions of the chicken.
func TestTheDemoScriptLeavesOutWhatTheProfileExcludes(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, userID, summary string) {
		excluded, allergy, dishes, kept := "chicken", "salmon", []string{"Chicken", "Salmon"}, "Roasted chickpeas"
		if userID == firstItalianKitchenUserID {
			excluded, allergy, dishes, kept = "pollo", "salmone", []string{"Pollo", "Salmone"}, "Ceci arrostiti"
		}
		s.Open("/profile")
		s.SavesDietaryRestrictions(excluded, allergy)
		s.Open(deviationPath("2026-11-27 dinner"))
		s.Submits("log-meal-out")
		scriptPlansAround(s)
		s.Open("/plan")
		s.Sees(summary)
		_, names := planOf(t, s.Harness, userID, "pending")
		if len(names) != len(slotsToCome())-1 {
			t.Errorf("the repair fills %d Slots, want every one but Friday's dinner: %v", len(names), names)
		}
		keeps := false
		for slot, name := range names {
			keeps = keeps || name == kept
			for _, dish := range dishes {
				if strings.HasPrefix(name, dish) {
					t.Errorf("%s has %s, which the Profile excludes", slot, name)
				}
			}
		}
		if !keeps {
			t.Errorf("the repair drops %s, which nothing excludes: %v", kept, names)
		}
	})
}

func TestTheDemoScriptFailsSayingItFoundNoPlan(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, userID, _ string) {
		// Every Ingredient of the breakfasts.
		excluded, failed := "yogurt, granola, banana, oats, apple", "The demo's script couldn't find a Plan that keeps every hard rule."
		if userID == firstItalianKitchenUserID {
			excluded, failed = "yogurt, granola, banana, avena, mela", "Lo script della demo non ha trovato un Piano che rispetti tutte le regole rigide."
		}
		s.Open("/profile")
		s.SavesDietaryRestrictions(excluded, "")
		s.Open(deviationPath("2026-11-27 dinner"))
		s.Submits("log-meal-out")
		scriptPlansAround(s)
		s.Open(s.Page().Path)
		s.Sees(failed)
		s.Sees("empty-slot: breakfast on Thu 26 Nov is empty") // the Plan Verdict's own refusal
		s.Open("/plan")
		s.Sees(failed)
	})
}

// What waits in the fridge goes first: Friday's chilli in English, and in Italian the
// frittata Monday's Meal Out displaced.
func TestTheDemoScriptSaysWhatItMoves(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, userID, _ string) {
		says := []string{
			"Left empty: Thursday's lunch.",
			"Turkey chilli goes to Thursday's lunch: the kitchen still holds everything for it.",
			"The draft keeps every hard rule, so it becomes the Plan Proposal.",
			"Model turns 3",
		}
		if userID == firstItalianKitchenUserID {
			says = []string{
				"Restano vuoti: pranzo di giovedì.",
				"Frittata di spinaci e feta va al pranzo di giovedì: in cucina c'è ancora tutto il necessario.",
				"La bozza rispetta tutte le regole rigide: diventa la Proposta di Piano.",
				"Turni del modello 3",
			}
		}
		s.Open(deviationPath("2026-11-27 dinner"))
		s.Submits("log-meal-out")
		scriptPlansAround(s)
		s.Open(s.Page().Path)
		for _, said := range says {
			s.Sees(said)
		}
	})
	if took := 3 * devmode.ScriptPause; took != 15*time.Second {
		t.Errorf("a planning Run of three turns pauses for %s, want 15s", took)
	}
}
