package app_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/agent/rulellm"
	"github.com/simopzz/dandori/internal/apptest"
)

// lentKitchen is the first Demo Kitchen of a Language.
type lentKitchen struct{ language, userID string }

func (k lentKitchen) in(en, it string) string {
	if k.language == "it" {
		return it
	}
	return en
}

func (k lentKitchen) summary() string {
	return k.in("Everything else in the Plan stays.", "Il resto del Piano resta com'è.")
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

// latestProposal is what the Cycle's latest Plan Proposal of `status`, "" for any,
// prepares and puts in Slots: no page shows where a Planned Portion is kept.
func latestProposal(t *testing.T, h *apptest.Harness, userID, deliveryOn, status string) (portions []storedPortion) {
	t.Helper()
	var doc string
	h.Scan(t, &doc, `
		WITH latest AS (
			SELECT p.id FROM plan_proposal p JOIN cycle_run cr ON cr.run_id = p.run_id JOIN cycle c ON c.id = cr.cycle_id
			WHERE p.user_id = $1 AND c.delivery_on = $2 AND $3 IN ('', p.status) ORDER BY p.id DESC LIMIT 1
		), made AS (
			SELECT pp.id, ps.plan_proposal_id, coalesce(r.name, i.name, d.document->>'name') AS name, ps.prepared_on || ' ' || ps.prepared_kind AS prepared,
				pp.location, coalesce(pp.eat_on || ' ' || pp.eat_kind, '') AS eaten
			FROM planned_portion pp JOIN prep_session ps ON ps.id = pp.prep_session_id
			LEFT JOIN recipe r ON r.id = ps.recipe_id LEFT JOIN ingredient i ON i.id = ps.ingredient_id
			LEFT JOIN proposal_recipe_draft d ON d.id = ps.draft_id
		), slotted AS (
			SELECT coalesce(m.name, p.name) AS name, '' AS prepared, '' AS location, k.eat_on || ' ' || k.eat_kind AS eaten
			FROM kept_portion k LEFT JOIN made m ON m.id = k.planned_portion_id LEFT JOIN portion p ON p.id = k.portion_id
			WHERE k.plan_proposal_id = (SELECT id FROM latest)
		)
		SELECT coalesce(json_agg(x), '[]')::text FROM (
			SELECT name, prepared, location, eaten FROM made WHERE plan_proposal_id = (SELECT id FROM latest)
			UNION ALL SELECT * FROM slotted
		) x`, userID, deliveryOn, status)
	if err := json.Unmarshal([]byte(doc), &portions); err != nil {
		t.Fatal(err)
	}
	return portions
}

// planOf is the Planned Portions of the current Cycle's latest Plan Proposal of `status`,
// and the name of what it puts in each Slot, from Wednesday's snack on.
func planOf(t *testing.T, h *apptest.Harness, userID, status string) (planned []storedPortion, nameBySlot map[string]string) {
	t.Helper()
	toCome := slotsToCome()
	nameBySlot = map[string]string{}
	for _, p := range latestProposal(t, h, userID, currentDelivery, status) {
		if slices.Contains(toCome, p.Prepared) {
			planned = append(planned, p)
		}
		if slices.Contains(toCome, p.Eaten) {
			nameBySlot[p.Eaten] = p.Name
		}
	}
	return planned, nameBySlot
}

// inDemoKitchens runs `test` in a Demo Kitchen of each Language, on one demo. One after
// the other: Settle waits for every User's Runs, and can't while another User starts one.
func inDemoKitchens(t *testing.T, test func(t *testing.T, s *apptest.Scenario, k lentKitchen)) {
	h := apptest.Start(t, apptest.WithDemo(2))
	for _, k := range []lentKitchen{{"en", firstEnglishKitchenUserID}, {"it", firstItalianKitchenUserID}} {
		t.Run(k.language, func(t *testing.T) {
			s := h.NewScenario(t)
			tryTheDemo(t, h, nil, k.language)
			test(t, s, k)
		})
	}
}

// scriptPlansAround submits Plan around it for the current Cycle and waits for its Run.
func scriptPlansAround(s *apptest.Scenario) {
	s.Open("/plan")
	s.Submits("plan-around-it")
	s.Settle()
}

// slotsEmptyBefore are what the story's Meal Out on Monday, and the one removed from
// Saturday, left empty.
var slotsEmptyBefore = []string{"2026-11-26 lunch", "2026-11-28 dinner"}

// repairs plans around what was reported, checks that the Plan Proposal keeps every
// Portion `touched` is false for and fills every Slot to come but `empty`, then
// approves it.
func repairs(t *testing.T, s *apptest.Scenario, k lentKitchen, empty []string, touched func(storedPortion) bool) {
	t.Helper()
	planned, names := planOf(t, s.Harness, k.userID, "approved")
	scriptPlansAround(s)
	s.Open("/plan")
	s.Sees(k.summary())
	repaired, repairedNames := planOf(t, s.Harness, k.userID, "pending")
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
		case !slices.Contains(slotsEmptyBefore, slot) && !touched(storedPortion{Name: names[slot], Eaten: slot}) && name != names[slot]:
			t.Errorf("the repair changes %s from %s to %s", slot, names[slot], name)
		}
	}
	s.Submits("approve")
	s.SeesNotice(k.in("Plan approved.", "Piano approvato."))
}

func deviationPath(slot string) string {
	on, kind, _ := strings.Cut(slot, " ")
	return fmt.Sprintf("/plan/slots/%s/%s/deviation", on, kind)
}

func repairsAroundEverySlot(t *testing.T, form string) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		for _, slot := range slotsToCome() {
			t.Run(slot, func(t *testing.T) {
				s.Open(deviationPath(slot))
				s.Submits(form)
				// What was prepared at the Slot is gone, whatever Slot it filled.
				planned, _ := planOf(t, s.Harness, k.userID, "approved")
				var emptied []string
				for _, p := range planned {
					if p.Prepared == slot && p.Eaten != "" {
						emptied = append(emptied, p.Eaten)
					}
				}
				repairs(t, s, k, []string{slot}, func(p storedPortion) bool {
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

// Wednesday's lunch made Friday's too.
const slotOfWednesdaysSecondPortion = "2026-11-27 lunch"

func TestTheDemoScriptRepairsAfterAPrepSessionNotPrepared(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		var id int64
		s.Scan(t, &id, `SELECT max(id) FROM prep_session WHERE user_id = $1 AND prepared_on = '2026-11-25' AND prepared_kind = 'lunch'`, k.userID)
		s.Open(fmt.Sprintf("/plan/prep-sessions/%d/not-prepared", id))
		s.SubmitsWith("log-not-prepared", map[string]string{"2026-11-25_lunch_kind": "skipped"})
		repairs(t, s, k, nil, func(p storedPortion) bool { return p.Eaten == slotOfWednesdaysSecondPortion })
	})
}

func TestTheDemoScriptRepairsAfterPortionsDiscarded(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		var id int64
		s.Scan(t, &id, `
			SELECT p.id FROM portion p JOIN planned_portion pp ON pp.id = p.planned_portion_id JOIN prep_session ps ON ps.id = pp.prep_session_id
			WHERE p.user_id = $1 AND ps.prepared_on = '2026-11-25' AND pp.eat_on = '2026-11-27'`, k.userID)
		s.Open(fmt.Sprintf("/kitchen/portions/discard?portion=%d&location=fridge", id))
		s.SubmitsWith("discard-form", map[string]string{"quantity": "1"})
		repairs(t, s, k, nil, func(p storedPortion) bool { return p.Eaten == slotOfWednesdaysSecondPortion })
	})
}

// Friday's dinner is out, and the kitchen can fill every other Slot without the dishes
// named: some only if an earlier Slot leaves a later one what it needs.
func TestTheDemoScriptLeavesOutWhatTheProfileExcludes(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		for _, tt := range []struct {
			exclusions, allergies, without string // without are names' parts, by comma
		}{
			{k.in("chicken", "pollo"), k.in("salmon", "salmone"), k.in("Chicken,Salmon", "Pollo,Salmone")},
			{k.in("apple", "mele"), "", k.in("apple,Apple", "mela,Mela")},
			{"", k.in("chickpeas", "ceci"), k.in("chickpeas", "ceci,Ceci")},
		} {
			t.Run(tt.exclusions+" "+tt.allergies, func(t *testing.T) {
				s.Open("/profile")
				s.SavesDietaryRestrictions(tt.exclusions, tt.allergies)
				names := aroundFridaysDinner(t, s, k)
				for slot, name := range names {
					for part := range strings.SplitSeq(tt.without, ",") {
						if strings.Contains(name, part) {
							t.Errorf("%s has %s, which the Profile excludes", slot, name)
						}
					}
				}
				s.PostForm(t, "/demo/start-again", nil)
			})
		}
	})
}

// aroundFridaysDinner is the name of what fills each Slot to come once Friday's dinner is
// a Meal Out the script planned around.
func aroundFridaysDinner(t *testing.T, s *apptest.Scenario, k lentKitchen) map[string]string {
	t.Helper()
	s.Open(deviationPath("2026-11-27 dinner"))
	s.Submits("log-meal-out")
	scriptPlansAround(s)
	s.Open("/plan")
	s.Sees(k.summary())
	_, names := planOf(t, s.Harness, k.userID, "pending")
	if len(names) != len(slotsToCome())-1 {
		t.Errorf("the repair fills %d Slots, want every one but Friday's dinner: %v", len(names), names)
	}
	return names
}

func TestTheDemoScriptCooksOnlyWithTheAppliancesOwned(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		salmon := k.in("Salmon with potatoes and peas", "Salmone con patate e piselli")
		roasts := func(names map[string]string) bool {
			for _, name := range names {
				if name == salmon {
					return true
				}
			}
			return false
		}
		s.Open("/profile")
		s.SavesAppliances([]string{"hob", "oven"}, map[string]string{"hob": "gas (4 rings)", "oven": "fan (60 cm), new"})
		if names := aroundFridaysDinner(t, s, k); !roasts(names) {
			t.Errorf("the repair drops the salmon, though the oven is owned: %v", names)
		}
		s.PostForm(t, "/demo/start-again", nil)
		s.Open("/profile")
		s.SavesAppliances([]string{"hob"}, nil)
		planned := map[string]string{}
		aroundFridaysDinner(t, s, k)
		made, _ := planOf(t, s.Harness, k.userID, "pending")
		for _, p := range made { // salmon already in the freezer needs no oven
			planned[p.Prepared] = p.Name
		}
		if roasts(planned) {
			t.Errorf("the repair cooks the salmon without an oven: %v", made)
		}
	})
}

func TestTheDemoScriptFailsSayingItFoundNoPlan(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		// Every Ingredient of the breakfasts.
		excluded := k.in("yogurt, granola, banana, oats, apple", "yogurt, granola, banana, avena, mela")
		failed := k.in("The demo's script couldn't find a Plan that keeps every hard rule.", "Lo script della demo non ha trovato un Piano che rispetti tutte le regole rigide.")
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

// The landing page and the video tell this Wednesday, naming its Recipes and times.
func TestTheDemoTellsTheLandingPagesWednesday(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		lunch, dinner := k.in("Red lentil soup", "Pasta e ceci"), k.in("Salmon with potatoes and peas", "Pollo con riso e zucchine")
		fridays := k.in("Turkey chilli", "Zuppa di lenticchie rosse")
		planned, names := planOf(t, s.Harness, k.userID, "approved")
		if names["2026-11-27 dinner"] != fridays {
			t.Errorf("Friday's dinner is %s, want %s", names["2026-11-27 dinner"], fridays)
		}
		if again := (storedPortion{dinner, "2026-11-25 dinner", "fridge", "2026-11-28 lunch"}); !slices.Contains(planned, again) {
			t.Errorf("Wednesday's dinner doesn't make Saturday's lunch: %+v", planned)
		}
		if again := (storedPortion{lunch, "2026-11-25 lunch", "fridge", "2026-11-27 lunch"}); !slices.Contains(latestProposal(t, s.Harness, k.userID, currentDelivery, "approved"), again) {
			t.Error("Wednesday's lunch doesn't make Friday's")
		}
		s.Open("/")
		s.Sees(k.in("7:30 am Porridge with apple Breakfast assumed", "07:30 Porridge con mela Colazione presunto"))
		s.Sees(k.in("12:30 pm ", "12:30 ") + lunch)
		s.Sees(k.in("7:30 pm "+dinner+" Dinner · start at 6:55 pm", "19:30 "+dinner+" Cena · inizia alle 18:55"))

		names = aroundFridaysDinner(t, s, k)
		if names["2026-11-26 lunch"] != "Lasagne" || names["2026-11-28 dinner"] != fridays {
			t.Errorf("the repair puts %s at Thursday's lunch and %s at Saturday's dinner", names["2026-11-26 lunch"], names["2026-11-28 dinner"])
		}
		s.Sees(k.in(
			"Lasagne from the freezer goes to Thursday's lunch. Turkey chilli goes to Saturday's dinner: the kitchen still holds everything for it.",
			"Lasagne dal congelatore va al pranzo di giovedì. Zuppa di lenticchie rosse va alla cena di sabato: in cucina c'è ancora tutto il necessario."))
		approvesProposal(s, k)
		s.Open("/")
		s.Sees(k.in("Out of the freezer tonight Lasagne, for lunch tomorrow", "Dal congelatore stasera Lasagne, per pranzo di domani"))
	})
}

func TestTheDemoScriptSaysWhatItDoes(t *testing.T) {
	inDemoKitchens(t, func(t *testing.T, s *apptest.Scenario, k lentKitchen) {
		s.Open(deviationPath("2026-11-27 dinner"))
		s.Submits("log-meal-out")
		scriptPlansAround(s)
		s.Open(s.Page().Path)
		s.Sees(k.in("Left empty: Thursday's lunch, Saturday's dinner.", "Restano vuoti: pranzo di giovedì, cena di sabato."))
		s.Sees(k.in("The draft keeps every hard rule, so it becomes the Plan Proposal.", "La bozza rispetta tutte le regole rigide: diventa la Proposta di Piano."))
		s.Sees(k.in("Model turns 3", "Turni del modello 3"))
	})
	if took := 3 * rulellm.PlanningPause; took != 15*time.Second {
		t.Errorf("a planning Run of three turns pauses for %s, want 15s", took)
	}
}
