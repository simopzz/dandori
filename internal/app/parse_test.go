package app_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/agent/rulellm"
	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/runs"
)

const pastedLasagne = `Lasagne for 4
500g beef mince, 250g lasagne sheets, 1 tin chopped tomatoes, a splash of olive oil.
Brown the mince. Layer with the sheets and tomatoes. Bake 40 minutes.`

// submittedLasagne is what the model submits for pastedLasagne: rice is known, the rest
// is new.
func submittedLasagne() map[string]any {
	return map[string]any{
		"name": "Lasagne", "portions": 4, "active_minutes": 30, "total_minutes": 70,
		"slot_kinds": []string{"lunch", "dinner"},
		"appliances": []string{"oven", "hob"},
		"steps":      []string{"Brown the mince.", "Layer with the sheets and tomatoes.", "Bake 40 minutes."},
		"ingredients": []map[string]any{
			{"name": "beef mince", "quantity": 500, "unit": "g", "new": map[string]any{
				"kcal": 250, "protein_g": 26, "carbs_g": 0, "fat_g": 17, "fibre_g": 0, "sugar_g": 0,
				"usual": "fridge", "staple": false}},
			{"name": "lasagne sheets", "quantity": 250, "unit": "g", "new": map[string]any{
				"kcal": 350, "protein_g": 12, "carbs_g": 70, "fat_g": 1.5, "fibre_g": nil, "sugar_g": nil,
				"usual": "pantry", "staple": false}},
			{"name": "chopped tomatoes", "quantity": 240, "unit": "g", "new": map[string]any{
				"kcal": 20, "protein_g": 1, "carbs_g": 3.5, "fat_g": 0.2, "fibre_g": 1, "sugar_g": 3,
				"usual": "pantry", "staple": false}},
			{"name": "olive oil", "quantity": 10, "unit": "ml", "new": map[string]any{
				"kcal": 820, "protein_g": 0, "carbs_g": 0, "fat_g": 91, "fibre_g": 0, "sugar_g": 0,
				"usual": "pantry", "staple": true}},
			{"name": "rice", "quantity": 100, "unit": "g"},
		},
	}
}

// A pasted recipe is read by a parse Run, whose page shows its Trace, into a Recipe Draft
// showing what the model submitted: the known rice in its own unit, and each new
// Ingredient's proposed values, fibre and sugar unknown where the model couldn't tell.
func TestAPastedRecipeBecomesARecipeDraftThroughARun(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Model.Script(
		fakellm.CallTool("submit_recipe", submittedLasagne()),
		fakellm.Reply("Parsed the lasagne."),
	)

	s.PastesRecipe(pastedLasagne)
	s.Sees("Lasagne Status Succeeded")
	s.Sees("500g beef mince, 250g lasagne sheets")
	s.Sees("submit_recipe")
	s.Sees("Parsed the lasagne.")

	s.Follows("Check the Recipe")
	s.Sees("Recipe Draft What you pasted")
	draftHolds(t, s, map[string]string{
		"name": "Lasagne", "portions": "4", "active": "30", "total": "70", "slots": "lunch\ndinner", "appliances": "oven\nhob",
		"ing_name_4": "rice", "ing_quantity_4": "100", "ing_kcal_4": "",
		"ing_name_0": "beef mince", "ing_quantity_0": "500", "ing_unit_0": "g", "ing_usual_0": "fridge", "ing_staple_0": "",
		"ing_kcal_0": "250", "ing_protein_0": "26", "ing_carbs_0": "0", "ing_fat_0": "17", "ing_fibre_0": "0", "ing_sugar_0": "0",
		"ing_name_1": "lasagne sheets", "ing_fat_1": "1.5", "ing_fibre_1": "", "ing_sugar_1": "", "ing_usual_1": "pantry",
		"ing_name_3": "olive oil", "ing_quantity_3": "10", "ing_unit_3": "ml", "ing_kcal_3": "820", "ing_staple_3": "on",
	})
	s.Sees("Quantity (g)")
	s.Sees("Brown the mince. Layer with the sheets and tomatoes. Bake 40 minutes.")
}

// A refusal that stands after the fallback fails the Run, saying why the model refused.
// It depends on what the User gave the model, so it logs a warning, not an error.
func TestARefusedPasteFailsItsRunSayingWhy(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Model.Script(fakellm.Respond(agent.Response{StopReason: agent.StopRefusal, Refusal: "bio: Not this one."}))

	s.PastesRecipe(pastedLasagne)
	s.Sees("Failed")
	s.Sees("The model declined to go on.")
	s.Sees("bio: Not this one.")
	hasLogged(t, s, `level=WARN msg="a Run failed" run=1 kind=parse reason=model_refused`)
}

// Past four times the largest call seen, the model went wrong: it isn't asked again
// (ADR 0024).
func TestACallCutOffAtItsTokenCeilingFailsItsRun(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Model.Script(fakellm.Respond(agent.Response{
		StopReason: agent.StopMaxTokens,
		Content:    []agent.Block{{Type: agent.BlockOther}},
		Usage:      agent.Usage{Input: 900, Output: 64000, Thinking: 64000, Ceiling: 64000},
	}))

	s.PastesRecipe(pastedLasagne)
	s.Sees("Status Failed")
	s.Sees("The model thought too long. This is rare: try again.")
	s.Sees("Most output in one turn 64000 of 64000")
	if n := len(s.Model.Requests()); n != 1 {
		t.Errorf("the model was asked %d times, want 1", n)
	}
	hasLogged(t, s, `level=WARN msg="a model call neared its ceiling" run=1 output=64000 thinking=64000 ceiling=64000`)
	hasLogged(t, s, `level=ERROR msg="a Run failed" run=1 kind=parse reason=out_of_tokens_thinking`)
}

func TestACallWithinHalfItsCeilingLogsNothing(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Model.Script(
		fakellm.CallTool("submit_recipe", submittedLasagne()),
		fakellm.Respond(agent.Response{
			StopReason: agent.StopEndTurn,
			Content:    []agent.Block{{Type: agent.BlockText, Text: "Parsed the lasagne."}},
			Usage:      agent.Usage{Output: 32000, Ceiling: 64000},
		}))

	s.PastesRecipe(pastedLasagne)
	s.Sees("Status Succeeded")
	s.Sees("Most output in one turn 32000 of 64000")
	if logged := s.Logged(); strings.Contains(logged, "neared its ceiling") || strings.Contains(logged, "a Run failed") {
		t.Errorf("a Run that kept within half its ceiling logs a warning:\n%s", logged)
	}
}

func hasLogged(t *testing.T, s *apptest.Scenario, line string) {
	t.Helper()
	if logged := s.Logged(); !strings.Contains(logged, line) {
		t.Errorf("the app doesn't log %s:\n%s", line, logged)
	}
}

// A model that ends its turn without submitting a Recipe fails the Run, its last message
// as the reason, and no Recipe Draft is offered.
func TestAPasteThatIsNotARecipeFailsItsRunWithTheModelsReason(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Model.Script(fakellm.Reply("This is a shopping list, not a recipe."))

	s.PastesRecipe("Milk, eggs, bread.")
	s.Sees("Status Failed")
	s.Sees("The model ended without a Recipe Draft.")
	s.Sees("This is a shopping list, not a recipe.")
	s.Sees("Failed Ended at 12:00 am")
	if strings.Contains(s.Page().Body, `href="/recipe-drafts/`) {
		t.Errorf("a failed Run's page links a Recipe Draft")
	}
}

// "Try again" on a failed parse Run starts a new one with the same text, without pasting
// it again; a Run that succeeded doesn't offer it.
func TestTryAgainOnAFailedParseRunStartsANewOneWithTheSameText(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Model.Script(
		fakellm.Reply("I lost my place."),
		fakellm.CallTool("submit_recipe", submittedLasagne()), fakellm.Reply("Parsed the lasagne."),
	)
	s.PastesRecipe(pastedLasagne)
	failed := s.Page().Path
	s.Sees("Status Failed")

	s.Submits("try-again")
	if s.Page().Path == failed {
		t.Fatalf("trying again stayed on the failed Run %s", failed)
	}
	s.Settle()
	s.Open(s.Page().Path)
	s.Sees("Status Succeeded")
	s.Sees(strings.Join(strings.Fields(pastedLasagne), " "))
	if strings.Contains(s.Page().Body, `id="try-again"`) {
		t.Errorf("a Run that succeeded offers to try again")
	}
	reqs := s.Model.Requests()
	if len(reqs) < 2 {
		t.Fatalf("the model was asked %d times, want a second Run's request", len(reqs))
	}
	if asked := reqs[1].Messages[0].Content[0].Text; !strings.Contains(asked, pastedLasagne) {
		t.Errorf("trying again asked the model:\n%s\nwant the same text:\n%s", asked, pastedLasagne)
	}
}

// A paste over 20,000 characters, counted after trimming, is refused on its field with
// the limit stated, keeping the text, and starts no Run; one of exactly 20,000 is read.
func TestAPasteOver20000CharactersIsRefusedOnItsField(t *testing.T) {
	s := kitchenWith(t, rice)
	long := strings.Repeat("è", 20001)
	s.StartsPastingRecipe(long)
	s.IsRefused()
	s.Sees("Paste at most 20,000 characters; this is 20,001.")
	if !strings.Contains(s.Page().Body, long) {
		t.Errorf("the refused paste is not kept in its field")
	}
	if n := len(s.Model.Requests()); n != 0 {
		t.Errorf("a refused paste asked the model %d times", n)
	}
	s.Open("/runs")
	s.Sees("No Runs yet.")

	s.Model.Script(fakellm.Reply("Not a recipe."))
	s.StartsPastingRecipe("  " + strings.Repeat("è", 20000) + "\n")
	if !strings.HasPrefix(s.Page().Path, "/runs/") {
		t.Errorf("a paste of 20,000 characters lands on %s, want its Run", s.Page().Path)
	}
}

// A model failure worth retrying is retried, the retry shown in the Trace, and the Run
// still succeeds.
func TestAModelFailureWorthRetryingShowsInTheTraceAndTheRunSucceeds(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Model.Script(
		fakellm.Overloaded(),
		fakellm.CallTool("submit_recipe", submittedLasagne()), fakellm.Reply("Parsed the lasagne."),
	)
	s.PastesRecipe(pastedLasagne)
	s.Sees("Status Succeeded")
	s.Sees("Asking the model again (1 of 3), after waiting 1 ms Details overloaded (529)")
	s.Sees("Succeeded Ended at 12:00 am")
}

// A model that keeps calling tools fails its Run once it reaches the turn limit.
func TestARunPastTheTurnLimitFailsSayingSo(t *testing.T) {
	s := kitchenWith(t, rice)
	for range 50 {
		s.Model.Script(fakellm.CallTool("submit_recipe", map[string]any{}))
	}
	s.PastesRecipe(pastedLasagne)
	s.Sees("Status Failed")
	s.Sees("The model did not finish within 50 turns.")
	if n := len(s.Model.Requests()); n != 50 {
		t.Errorf("the model was asked %d times, want 50", n)
	}
}

// What submit_recipe can't take goes back to the model, said so it can fix it: here the
// known rice in millilitres, and a new Ingredient without its values. The model fixes
// both, and the Recipe Draft is what it submitted second.
func TestSubmitRecipesProblemsGoBackToTheModelWhichFixesThem(t *testing.T) {
	s := kitchenWith(t, rice)
	wrong := submittedLasagne()
	ings := wrong["ingredients"].([]map[string]any)
	ings[4] = map[string]any{"name": "Rice", "quantity": 100, "unit": "ml"}
	delete(ings[0], "new")
	s.Model.Script(
		fakellm.CallTool("submit_recipe", wrong),
		fakellm.Then(func(req agent.Request) fakellm.Step {
			refused := lastToolResult(req)
			for _, want := range []string{
				"ingredients.0.new: beef mince is not a known Ingredient; propose its values in new",
				"ingredients.4.unit: rice is a known Ingredient measured in g; give its quantity in g",
			} {
				if !refused.IsError || !strings.Contains(refused.Text, want) {
					t.Errorf("the model was told %q, want it told %q", refused.Text, want)
				}
			}
			return fakellm.CallTool("submit_recipe", submittedLasagne())
		}),
		fakellm.Reply("Fixed the lasagne."),
	)

	s.PastesRecipe(pastedLasagne)
	s.Sees("Here is the Recipe: Lasagne")
	s.Sees("4 Portions, 30 min active.")
	s.Sees("Sent back It can't be saved yet: 2 things to fix.")
	s.Sees("Drafted Saved as a Recipe Draft for you to check.")
	s.Follows("Check the Recipe")
	draftHolds(t, s, map[string]string{"ing_name_4": "rice", "ing_quantity_4": "100", "ing_name_0": "beef mince", "ing_kcal_0": "250"})
}

// Every kind of appliance and of Slot not on its list goes back to the model in one
// refusal, so it fixes them all in one call and the Recipe Draft holds only kinds.
func TestUnknownKindsGoBackToTheModelAllAtOnce(t *testing.T) {
	s := kitchenWith(t, rice)
	wrong := submittedLasagne()
	wrong["appliances"] = []string{"oven", "ice_cream_maker", "wok"}
	wrong["slot_kinds"] = []string{"brunch", "dinner", "supper"}
	s.Model.Script(
		fakellm.CallTool("submit_recipe", wrong),
		fakellm.Then(func(req agent.Request) fakellm.Step {
			refused := lastToolResult(req)
			for _, want := range []string{
				`appliances: "ice_cream_maker" is not a kind of appliance; "wok" is not a kind of appliance`,
				`slot_kinds: "brunch" is not a kind of Slot; "supper" is not a kind of Slot`,
			} {
				if !refused.IsError || !strings.Contains(refused.Text, want) {
					t.Errorf("the model was told %q, want it told %q", refused.Text, want)
				}
			}
			return fakellm.CallTool("submit_recipe", submittedLasagne())
		}),
		fakellm.Reply("Fixed the lasagne."),
	)

	s.PastesRecipe(pastedLasagne)
	s.Sees("Sent back It can't be saved yet: 2 things to fix.")
	s.Follows("Check the Recipe")
	draftHolds(t, s, map[string]string{"appliances": "oven\nhob"})
}

func lastToolResult(req agent.Request) agent.Block {
	last := req.Messages[len(req.Messages)-1]
	return last.Content[len(last.Content)-1]
}

// italianLasagne is what the model submits for pastedLasagne in Italian.
func italianLasagne() map[string]any {
	return map[string]any{
		"name": "Lasagne", "portions": 4, "active_minutes": 30, "total_minutes": 70,
		"slot_kinds": []string{"dinner"}, "appliances": []string{"oven"},
		"steps": []string{"Rosola la carne.", "Alterna sfoglia e pomodoro.", "Cuoci 40 minuti."},
		"ingredients": []map[string]any{
			{"name": "carne macinata", "quantity": 500, "unit": "g", "new": map[string]any{
				"kcal": 250, "protein_g": 26, "carbs_g": 0, "fat_g": 17, "fibre_g": nil, "sugar_g": nil,
				"usual": "fridge", "staple": false}},
		},
	}
}

// The parse Run's system prompt names the User's Language, so a recipe pasted in English
// by a User speaking Italian becomes a Recipe Draft in Italian.
func TestARecipeInAnotherLanguageBecomesARecipeDraftInTheUsersLanguage(t *testing.T) {
	s := apptest.NewScenario(t)
	s.Invite("bea@example.com")
	s.SignsIn("bea@example.com")
	s.ChoosesLanguage("Italiano")
	s.Model.Script(
		fakellm.Then(func(req agent.Request) fakellm.Step {
			if !strings.Contains(req.System, "Write the Recipe name, Ingredient names and steps in Italian.") {
				t.Errorf("the system prompt does not name Italian:\n%s", req.System)
			}
			return fakellm.CallTool("submit_recipe", italianLasagne())
		}),
		fakellm.Reply("Ho letto la lasagna."),
	)

	s.PastesRecipe(pastedLasagne)
	s.Sees("Lasagne Stato Riuscita")
	s.Follows("Controlla la Ricetta")
	draftHolds(t, s, map[string]string{
		"name": "Lasagne", "portions": "4", "slots": "dinner", "appliances": "oven",
		"ing_name_0": "carne macinata", "ing_quantity_0": "500", "ing_kcal_0": "250", "ing_fibre_0": "", "ing_usual_0": "fridge",
	})
	s.Sees("Rosola la carne.")
}

// The system prompt is the same for every User and paste of one Language, so it is
// cached; what varies, the User's known Ingredients and the pasted text, comes after it.
func TestTheParseSystemPromptVariesOnlyByLanguage(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Invite("bob@example.com")
	s.Model.Script(fakellm.Reply("Not a recipe."), fakellm.Reply("Not a recipe."))
	s.PastesRecipe(pastedLasagne)
	s.SwitchesTo("bob@example.com")
	s.ChoosesLanguage("English")
	s.PastesRecipe("Two eggs, boiled.")

	reqs := s.Model.Requests()
	if reqs[0].System != reqs[1].System {
		t.Errorf("two Users' parse Runs had different system prompts:\n%s\n---\n%s", reqs[0].System, reqs[1].System)
	}
	for i, want := range [][]string{{"- rice (g)", pastedLasagne}, {"(none yet)", "Two eggs, boiled."}} {
		if turn := reqs[i].Messages[0].Content; len(turn) != 1 || turn[0].Cached {
			t.Fatalf("parse Run %d's first turn = %+v, want the prompt alone, with no stable block", i+1, turn)
		}
		prompt := reqs[i].Messages[0].Content[0].Text
		for _, w := range want {
			if !strings.Contains(prompt, w) {
				t.Errorf("parse Run %d's prompt does not hold %q:\n%s", i+1, w, prompt)
			}
		}
	}
}

// submit_recipe's schema tells the model the rules its checks hold a Recipe to, so a
// typical one is taken the first time rather than refused: the kinds of appliance, a
// quantity whole but for a piece's, and nutritional values to one decimal place, none
// negative or too large.
func TestSubmitRecipesSchemaStatesTheRulesItChecks(t *testing.T) {
	s := kitchenWith(t)
	s.Model.Script(fakellm.Reply("Not a recipe."))
	s.PastesRecipe(pastedLasagne)

	type field struct {
		Description      string   `json:"description"`
		Minimum          *float64 `json:"minimum"`
		ExclusiveMaximum *float64 `json:"exclusiveMaximum"`
	}
	var schema struct {
		Properties struct {
			Appliances struct {
				Items struct {
					Enum []string `json:"enum"`
				} `json:"items"`
			} `json:"appliances"`
			Ingredients struct {
				Items struct {
					Properties struct {
						Quantity field `json:"quantity"`
						New      struct {
							Properties map[string]field `json:"properties"`
						} `json:"new"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"ingredients"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(s.Model.Requests()[0].Tools[0].InputSchema, &schema); err != nil {
		t.Fatal(err)
	}
	if got, want := schema.Properties.Appliances.Items.Enum, []string{
		"oven", "hob", "microwave", "air_fryer", "pressure_cooker", "slow_cooker",
		"blender", "food_processor", "stand_mixer", "grill", "toaster", "steamer",
	}; !slices.Equal(got, want) {
		t.Errorf("appliances are %q, want %q", got, want)
	}
	ingredient := schema.Properties.Ingredients.Items.Properties
	if q := ingredient.Quantity; q.Description != "A whole number in g or ml; at most one decimal place in piece." ||
		q.ExclusiveMaximum == nil || *q.ExclusiveMaximum != 1000000 {
		t.Errorf("quantity is described as %+v", q)
	}
	for _, name := range []string{"kcal", "protein_g", "carbs_g", "fat_g", "fibre_g", "sugar_g"} {
		f := ingredient.New.Properties[name]
		if f.Description != "At most one decimal place." || f.Minimum == nil || *f.Minimum != 0 ||
			f.ExclusiveMaximum == nil || *f.ExclusiveMaximum != 10000 {
			t.Errorf("new.%s is described as %+v", name, f)
		}
	}
}

// A Run's conversation is in plain words in the User's Language, whichever it is when
// they look, timed to the minute: Dandori's opening, what the model asks of a tool and
// Dandori's answer, each folding what was sent or said verbatim; what the model said is
// as it said it. The model and its tool calls are in the Technical details.
func TestARunsConversationIsInTheUsersLanguageAndTheModelsTextVerbatim(t *testing.T) {
	s := kitchenWith(t)
	s.Model.Script(fakellm.CallTool("submit_recipe", submittedLasagne()), fakellm.Reply("Parsed *the* lasagne."))
	s.PastesRecipe(pastedLasagne)
	run := s.Page().Path
	s.Sees("Lasagne for 4 Status Failed Took 0 s It made Nothing")
	s.DoesNotSee("12:00:00 am")
	s.Sees("Started Mon, Nov 2 · 12:00 am Model " + runs.DefaultModel + " Model turns 2")
	s.Sees("Tool calls submit_recipe × 1 (1 Sent back)")
	s.Sees("The model Dandori Dandori Read this recipe. I sent what you pasted and the Ingredients you have. See what I sent")
	s.Sees("The model Here is the Recipe: Lasagne")
	s.Sees("4 Portions, 30 min active. Details submit_recipe")
	s.Sees("Dandori Sent back It can't be saved yet:")
	s.Sees("The model Parsed the lasagne.")
	s.Sees("The model ended without a Recipe Draft.")
	s.Sees("Failed Ended at 12:00 am")
	if n := strings.Count(apptest.Text(s.Page().Body), "Parsed"); n != 1 {
		t.Errorf("the model's note shows %d times, want once: its failure doesn't repeat it", n)
	}
	if !strings.Contains(s.Page().Body, "Parsed <em>the</em> lasagne.") {
		t.Errorf("the model's Markdown is not shown as it wrote it:\n%s", s.Page().Body)
	}

	s.Open("/profile")
	s.ChangesLanguage("Italiano")
	s.Open(run)
	s.Sees("Lasagne for 4 Stato Fallita")
	s.Sees("Iniziata Lun 2 Nov · 00:00 Modello " + runs.DefaultModel)
	s.Sees("Leggi questa ricetta. Ho inviato quello che hai incollato e i tuoi Ingredienti. Guarda cosa ho inviato")
	s.Sees("Il modello Ecco la Ricetta: Lasagne")
	s.Sees("4 Porzioni, 30 min di lavoro. Dettagli submit_recipe")
	s.Sees("Dandori Rimandata Non si può ancora salvare:")
	s.Sees("Il modello Parsed the lasagne.")
	s.Sees("Il modello ha finito senza una Bozza di Ricetta.")
	s.Sees("Fallita Finita alle 00:00")
}

// Several parse Runs can go at once, each making its own Recipe Draft: both are asking
// the model before either is answered.
func TestSeveralParseRunsGoAtOnceEachMakingItsOwnRecipeDraft(t *testing.T) {
	s := kitchenWith(t, rice)
	arrived, release := make(chan struct{}, 2), make(chan struct{})
	submit := fakellm.Then(func(req agent.Request) fakellm.Step {
		arrived <- struct{}{}
		r := submittedLasagne()
		if strings.Contains(req.Messages[0].Content[0].Text, "Moussaka") {
			r["name"] = "Moussaka"
		}
		return fakellm.CallTool("submit_recipe", r).After(release)
	})
	s.Model.Script(submit, submit, fakellm.Reply("Done."), fakellm.Reply("Done."))

	var runs []string
	for _, text := range []string{pastedLasagne, "Moussaka for 4\n" + pastedLasagne} {
		form := apptest.Form(t, s.Get(t, "/recipes/paste").Body, "paste-form")
		form.Values.Set("text", text)
		runs = append(runs, s.PostForm(t, form.Action, form.Values).Path)
	}
	<-arrived
	<-arrived
	close(release)
	s.Settle()

	for i, name := range []string{"Lasagne", "Moussaka"} {
		s.Open(runs[i])
		s.Follows("Check the Recipe")
		draftHolds(t, s, map[string]string{"name": name})
	}
}

// A User sees neither another's Runs, their streams nor their Recipe Drafts, and can't
// cancel their Runs.
func TestTwoUsersNeverSeeEachOthersRunsOrRecipeDrafts(t *testing.T) {
	s := kitchenWith(t, rice)
	s.Invite("bob@example.com")
	s.Model.Script(fakellm.CallTool("submit_recipe", submittedLasagne()), fakellm.Reply("Done."))
	s.PastesRecipe(pastedLasagne)
	run := s.Page().Path
	draft := apptest.Link(t, s.Page().Body, "Check the Recipe")

	s.SwitchesTo("bob@example.com")
	s.ChoosesLanguage("English")
	for _, path := range []string{run, run + "/events", draft, draft + "/discard", draft + "/discard/sheet"} {
		if res := s.Get(t, path); res.StatusCode != http.StatusNotFound {
			t.Errorf("another User opening %s got %d, want 404", path, res.StatusCode)
		}
	}
	if res := s.PostForm(t, run+"/cancel", nil); res.StatusCode != http.StatusNotFound {
		t.Errorf("another User cancelling %s got %d, want 404", run, res.StatusCode)
	}
	if res := s.PostForm(t, draft+"/discard", nil); res.StatusCode != http.StatusNotFound {
		t.Errorf("another User discarding %s got %d, want 404", draft, res.StatusCode)
	}
	s.Open("/runs")
	if shown := apptest.Text(s.Page().Body); strings.Contains(shown, "Lasagne") {
		t.Errorf("another User's Runs page lists the Run:\n%s", shown)
	}
}

// A Recipe Draft shows only once its parse Run has ended, since the model may still
// change it.
func TestARecipeDraftShowsOnlyOnceItsRunHasEnded(t *testing.T) {
	s := kitchenWith(t, rice)
	release := make(chan struct{})
	s.Model.Script(fakellm.CallTool("submit_recipe", submittedLasagne()), fakellm.Reply("Done.").After(release))
	form := apptest.Form(t, s.Get(t, "/recipes/paste").Body, "paste-form")
	form.Values.Set("text", pastedLasagne)
	s.PostForm(t, form.Action, form.Values)
	var id int64
	for id == 0 { // the draft is saved before the model's last turn, which waits on release
		s.Scan(t, &id, `SELECT coalesce(max(id), 0) FROM recipe_draft`)
	}

	draft := fmt.Sprintf("/recipe-drafts/%d", id)
	if res := s.Get(t, draft); res.StatusCode != http.StatusNotFound {
		t.Errorf("the Recipe Draft of a Run going opened with %d, want 404", res.StatusCode)
	}
	close(release)
	s.Settle()
	s.Open(draft)
	draftHolds(t, s, map[string]string{"ing_name_0": "beef mince", "ing_quantity_0": "500"})
}

// pastesInTheSheet checks the sheet opens focused on its field.
func pastesInTheSheet(t *testing.T, b *apptest.Browser, text string) {
	t.Helper()
	b.Open(t, "/recipes")
	if err := b.Locator(`a.fab[aria-label="Paste a recipe"]`).Click(); err != nil {
		t.Fatalf("press the +: %v", err)
	}
	field := b.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Paste a recipe"}).GetByLabel("Paste a recipe")
	if err := playwright.NewPlaywrightAssertions().Locator(field).ToBeFocused(); err != nil {
		t.Errorf("the paste sheet doesn't focus its field: %v", err)
	}
	if err := field.Fill(text); err != nil {
		t.Fatalf("paste: %v", err)
	}
	b.Click(t, "Read it")
}

// A paste refused in the sheet stays in it, saying why with its field focused, over the
// Recipe Library.
func TestBrowserAPasteRefusedInTheSheetStaysInIt(t *testing.T) {
	b := signedUpBrowser(t)
	pastesInTheSheet(t, b, "   ")
	sheet := b.GetByRole("dialog", playwright.PageGetByRoleOptions{Name: "Paste a recipe"})
	field := sheet.GetByLabel("Paste a recipe")
	expect := playwright.NewPlaywrightAssertions()
	if err := expect.Locator(field).ToHaveAttribute("aria-invalid", "true"); err != nil {
		t.Fatalf("the refused paste isn't marked aria-invalid: %v", err)
	}
	if err := expect.Locator(field).ToBeFocused(); err != nil {
		t.Errorf("the refused paste isn't focused: %v", err)
	}
	if err := expect.Locator(sheet).ToContainText("Paste a recipe to read."); err != nil {
		t.Errorf("the sheet doesn't say why: %v", err)
	}
	b.IsAt(t, "/recipes")
}

// A Run's conversation folds what Dandori sent the model, the paste among it, under "See
// what I sent", and what the model sent a tool under its message's Details, closed until
// the User opens them.
func TestBrowserARunsInputAndTraceDataAreFoldedUntilOpened(t *testing.T) {
	h := apptest.Start(t)
	h.Invite("ada@example.com")
	b := h.Browser(t)
	b.SignUp(t, "ada@example.com")
	// Chevrons turn at once, so a shot shows where they end.
	if err := b.EmulateMedia(playwright.PageEmulateMediaOptions{ReducedMotion: playwright.ReducedMotionReduce}); err != nil {
		t.Fatal(err)
	}
	r := submittedLasagne()
	r["ingredients"] = r["ingredients"].([]map[string]any)[:4] // Ada has no rice
	h.Model.Script(fakellm.CallTool("submit_recipe", r), fakellm.Reply("Parsed the lasagne."))

	b.FollowsRun(t, func() { pastesInTheSheet(t, b, pastedLasagne) })
	expect := playwright.NewPlaywrightAssertions()
	paste := b.Locator("pre", playwright.PageLocatorOptions{HasText: "Lasagne for 4"}).First()
	prompt := b.GetByText("Known Ingredients:")
	input := b.GetByText("\"active_minutes\": 30")
	for _, hidden := range []playwright.Locator{paste, prompt, input} {
		if err := expect.Locator(hidden).ToBeHidden(); err != nil {
			t.Errorf("a Run's page shows what is folded before it is opened: %v", err)
		}
	}
	b.Shot(t, "run-closed")

	for _, summary := range []playwright.Locator{b.GetByText("See what I sent", playwright.PageGetByTextOptions{Exact: playwright.Bool(true)}), b.Locator(".say-model .say-details > summary").First()} {
		if err := summary.Click(); err != nil {
			t.Fatal(err)
		}
	}
	for _, shown := range []playwright.Locator{paste, prompt, input} {
		if err := expect.Locator(shown).ToBeVisible(); err != nil {
			t.Errorf("a Run's page doesn't show what is folded once it is opened: %v", err)
		}
	}
	b.ShotPage(t, "run-open")
}

// ruleBasedKitchen's Runs ask the rule-based model, as in mise run dev.
func ruleBasedKitchen(t *testing.T, language string) *apptest.Scenario {
	t.Helper()
	s := apptest.NewScenario(t, apptest.WithConfig(func(c *app.Config) {
		c.Runs = runs.Config{LLM: rulellm.LLM{}, Model: "the rule-based model"}
	}))
	s.Invite("ada@example.com")
	s.SignsIn("ada@example.com")
	s.ChoosesLanguage(language)
	return s
}

// Named after its first line, and taking an Ingredient the User knows in the unit they
// know it in.
func TestTheRuleBasedModelReadsAnyPasteIntoARecipeDraft(t *testing.T) {
	s := ruleBasedKitchen(t, "English")
	s.Open("/ingredients")
	s.AddsIngredient(apptest.IngredientFormValues{Name: "Olive oil", Unit: "g", UsualLocation: "pantry", Kcal: "900", Protein: "0", Carbs: "0", Fat: "100"})

	s.PastesRecipe("  Nonna's ragù\nSlow-cooked for hours.")
	s.Sees("Model the rule-based model")
	s.Sees("Here is the Recipe: Nonna's ragù")
	s.Follows("Check the Recipe")
	draftHolds(t, s, map[string]string{
		"name": "Nonna's ragù", "ing_name_2": "Olive oil", "ing_quantity_2": "10", "ing_kcal_2": "",
		"ing_name_1": "chickpeas", "ing_quantity_1": "240", "ing_kcal_1": "120", "ing_protein_1": "7", "ing_carbs_1": "16",
		"ing_fat_1": "2.5", "ing_fibre_1": "",
	})
}

func TestTheRuleBasedModelWritesInTheUsersLanguage(t *testing.T) {
	s := ruleBasedKitchen(t, "Italiano")
	s.PastesRecipe("Ragù della nonna")
	s.Follows("Controlla la Ricetta")
	draftHolds(t, s, map[string]string{"name": "Ragù della nonna", "ing_name_0": "pasta secca", "ing_quantity_0": "160"})
}

func TestTheRuleBasedModelReadsAPasteThatListsIngredientsAsThePromptDoes(t *testing.T) {
	s := ruleBasedKitchen(t, "English")
	s.PastesRecipe("Pasta e aglio\n- garlic (2 cloves)\n- olive oil (15 ml)")
	s.Follows("Check the Recipe")
	draftHolds(t, s, map[string]string{"name": "Pasta e aglio", "ing_name_2": "olive oil", "ing_unit_2": "ml"})
}
