//go:build eval

package eval_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/anthropic"
	"github.com/simopzz/dandori/internal/app"
	"github.com/simopzz/dandori/internal/apptest"
	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/runs"
)

// evalDir is .eval at the repo's root, which git ignores.
const evalDir = "../../../.eval"

var evalFixtures = []string{"realistic", "empty"}

// The fixed Cycle every Run plans: the Delivery comes late on Saturday 31 October, after
// any dinner, so its Slots are the ten full days from Sunday 1 to Tuesday 10 November.
const evalCycleDays = 10

// evalCycle is typed in each Language.
var evalCycle = map[string]apptest.CycleFormValues{
	"en": {DeliveryOn: "10/31/2026", DeliveryFrom: "10pm", DeliveryTo: "11pm", Ends: "11/10/2026"},
	"it": {DeliveryOn: "31/10/2026", DeliveryFrom: "22:00", DeliveryTo: "23:00", Ends: "10/11/2026"},
}

// evalFixture is a User's rows as docs/agents/eval.md exports them, each a JSON object of
// its table's columns: those a fixture leaves out keep the signed-up User's values in
// Profile, and the rows keep their ids.
type evalFixture struct {
	Profile           json.RawMessage `json:"profile"`
	Ingredients       json.RawMessage `json:"ingredients"`
	Recipes           json.RawMessage `json:"recipes"`
	RecipeIngredients json.RawMessage `json:"recipe_ingredients"`
}

// evalRun is what one planning Run gave, read from the app's database once its Plan
// Proposal is approved.
type evalRun struct {
	Fixture string      `json:"fixture"`
	Status  runs.Status `json:"status"`
	// Failure is the failed Run's reason and text, as its Trace tells them.
	Failure   string             `json:"failure,omitempty"`
	Summary   string             `json:"summary"`
	Misses    []evalMiss         `json:"misses"`
	Drafts    int                `json:"recipe_drafts"`
	Usage     []agent.Usage      `json:"usage"`
	Sessions  []evalSession      `json:"prep_sessions"`
	Days      []domain.PlanDay   `json:"days"`
	Judgement *judgement         `json:"judgement,omitempty"`
	JudgeErr  string             `json:"judge_error,omitempty"`
	Scores    *plateScores       `json:"scores,omitempty"`
	Measures  map[string]measure `json:"measures,omitempty"`
}

type evalMiss struct {
	Rule   string `json:"Rule"`
	Target string `json:"Target"`
}

// evalSession is a Prep Session, with what one of its Portions holds and when each
// is eaten.
type evalSession struct {
	On            string           `json:"on"`
	Kind          domain.SlotKind  `json:"kind"`
	Name          string           `json:"name"`
	ActiveMinutes float64          `json:"active_minutes"`
	Ingredients   []evalIngredient `json:"ingredients"`
	Eaten         []struct {
		On   string          `json:"on"`
		Kind domain.SlotKind `json:"kind"`
	} `json:"eaten"`
}

// TestEvalPlanning plans each fixture in .eval EVAL_RUNS times with the real model and
// scores the Plans: `mise run eval-planning`, never `mise run check`, as it spends money.
func TestEvalPlanning(t *testing.T) {
	var missing []string
	for _, key := range []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "TYPESAFE_API_KEY"} {
		if os.Getenv(key) == "" {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("the planning eval needs %v in .env (see .env.example): nothing was planned", missing)
	}
	repeat := 3
	if n := os.Getenv("EVAL_RUNS"); n != "" {
		var err error
		if repeat, err = strconv.Atoi(n); err != nil || repeat < 1 {
			t.Fatalf("EVAL_RUNS = %q, want a whole number from 1", n)
		}
	}
	model := cmp.Or(os.Getenv("EVAL_MODEL"), runs.DefaultModel)
	judgeModel := cmp.Or(os.Getenv("EVAL_JUDGE_MODEL"), defaultJudgeModel)
	effort := agent.Effort(os.Getenv("EVAL_EFFORT"))
	if effort != "" && !slices.Contains([]agent.Effort{agent.EffortLow, agent.EffortMedium, agent.EffortHigh, agent.EffortXHigh, agent.EffortMax}, effort) {
		t.Fatalf("EVAL_EFFORT = %q, want low, medium, high, xhigh or max", effort)
	}

	fixtures := map[string]evalFixture{}
	for _, name := range evalFixtures {
		doc, err := os.ReadFile(filepath.Join(evalDir, name+".json"))
		if errors.Is(err, os.ErrNotExist) {
			t.Logf("skipping the %s fixture: no %s.json in .eval (docs/agents/eval.md)", name, name)
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		var f evalFixture
		if err := json.Unmarshal(doc, &f); err != nil {
			t.Fatalf("%s.json: %v", name, err)
		}
		fixtures[name] = f
	}
	if len(fixtures) == 0 {
		t.Fatal("no fixture in .eval: docs/agents/eval.md says how to make them")
	}

	var mu sync.Mutex
	var planned []*evalRun
	t.Run("plan", func(t *testing.T) {
		for _, name := range evalFixtures {
			f, ok := fixtures[name]
			if !ok {
				continue
			}
			for i := range repeat {
				t.Run(fmt.Sprintf("%s/%d", name, i+1), func(t *testing.T) {
					r := planFixture(t, name, f, model, effort)
					if r.Status == runs.Succeeded {
						r.Judgement, r.JudgeErr = judge(judgeModel, r)
					}
					mu.Lock()
					planned = append(planned, r)
					mu.Unlock()
				})
			}
		}
	})

	names := map[string]bool{}
	for _, r := range planned {
		for _, s := range r.Sessions {
			for _, i := range s.Ingredients {
				names[i.Name] = true
			}
		}
	}
	// A failed Jev still leaves the report of the Runs paid for, without their scores.
	tags, err := tagFoodGroups(slices.Sorted(maps.Keys(names)))
	if err != nil {
		t.Errorf("Jev: %v", err)
	}
	group := map[string]string{}
	for _, tag := range tags {
		group[tag.Name] = tag.Group
	}
	for _, r := range planned {
		if r.Status == runs.Succeeded && err == nil {
			s := scorePlate(r.eaten(), evalCycleDays, group)
			r.Scores = &s
		}
		r.Measures = r.measures(model)
	}
	slices.SortFunc(planned, func(a, b *evalRun) int { return cmp.Compare(a.Fixture, b.Fixture) })
	path, err := writeEvalReport(evalReport{
		At: clock.Real(evalZone(t)).Now(), Model: model, Effort: effort, JudgeModel: judgeModel, RunsPerFixture: repeat,
		Runs: planned, Tags: tags,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("report: %s", path)
}

// planFixture loads `f` for a new User, opens the fixed Cycle, plans it with `model` and
// approves the Plan Proposal. An `effort` replaces the planner's own.
func planFixture(t *testing.T, name string, f evalFixture, model string, effort agent.Effort) *evalRun {
	start := time.Date(2026, time.October, 31, 12, 0, 0, 0, evalZone(t))
	s := apptest.NewScenario(t, apptest.WithClockAt(start), apptest.WithConfig(func(c *app.Config) {
		var llm agent.LLM = anthropic.New()
		if effort != "" {
			llm = effortLLM{llm, effort}
		}
		c.Runs = runs.Config{LLM: llm, Model: model}
	}))
	const email = "eval@example.com"
	s.Invite(email)
	s.SignsIn(email)
	s.ChoosesLanguage("English")
	language := loadFixture(t, s.Harness, email, f) // first: opening a Cycle needs Targets
	s.OpensCycle(evalCycle[language])               // landing on its Kitchen Check
	cyclePath := strings.TrimSuffix(s.Page().Path, "/check")
	s.StartsPlanning()
	s.Settle()
	s.Open(cyclePath)
	approved := strings.Contains(s.Page().Body, `id="approve"`)
	if approved {
		s.Submits("approve")
	}

	var doc []byte
	s.Scan(t, &doc, planSQL)
	r := &evalRun{Fixture: name}
	if err := json.Unmarshal(doc, r); err != nil {
		t.Fatal(err)
	}
	if r.Status == runs.Succeeded && !approved {
		t.Fatalf("the planning Run succeeded, and %s offers no Plan Proposal to approve", cyclePath)
	}
	return r
}

func evalZone(t *testing.T) *time.Location {
	loc, err := time.LoadLocation(clock.DefaultZone)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// loadFixture writes the rows as they are, but for their user_id, and moves the ids'
// sequences past them, for the Recipes and Ingredients approving a Plan adds. It returns
// the User's Language.
func loadFixture(t *testing.T, h *apptest.Harness, email string, f evalFixture) (language string) {
	var userID string
	h.Scan(t, &userID, `SELECT id::text FROM "user" WHERE email = $1`, email)
	var signedUp []byte
	h.Scan(t, &signedUp, `SELECT to_jsonb(p) FROM profile p WHERE user_id = $1`, userID)
	h.Exec(t, `DELETE FROM profile WHERE user_id = $1`, userID)
	h.Exec(t, `INSERT INTO profile SELECT * FROM jsonb_populate_record(null::profile, $1::jsonb || $2::jsonb || jsonb_build_object('user_id', $3::uuid))`,
		signedUp, cmp.Or(string(f.Profile), "{}"), userID)
	for _, table := range []struct {
		name string
		rows json.RawMessage
	}{{"ingredient", f.Ingredients}, {"recipe", f.Recipes}, {"recipe_ingredient", f.RecipeIngredients}} {
		if len(table.rows) == 0 {
			continue
		}
		overriding := "OVERRIDING SYSTEM VALUE"
		if table.name == "recipe_ingredient" {
			overriding = "" // it has no identity
		}
		h.Exec(t, fmt.Sprintf(`INSERT INTO %[1]s %[2]s SELECT * FROM jsonb_populate_recordset(null::%[1]s,
			(SELECT coalesce(jsonb_agg(row || jsonb_build_object('user_id', $2::uuid)), '[]') FROM jsonb_array_elements($1::jsonb) row))`,
			table.name, overriding), string(table.rows), userID)
	}
	for _, table := range []string{"ingredient", "recipe"} {
		var at int64
		h.Scan(t, &at, fmt.Sprintf(`SELECT setval(pg_get_serial_sequence('%[1]s', 'id'), coalesce((SELECT max(id) FROM %[1]s), 0) + 1, false)`, table))
	}
	h.Scan(t, &language, `SELECT language FROM profile WHERE user_id = $1`, userID)
	return language
}

// planSQL reads the User's one planning Run. Each Prep Session holds what one of its
// Portions does: a Recipe's quantities scaled by its size, or the quantity it sets out
// for each.
const planSQL = `
SELECT jsonb_build_object(
	'status', r.status,
	'summary', coalesce(pp.summary, ''),
	'failure', coalesce((SELECT concat_ws(': ', te.data->>'reason', te.data->>'text') FROM trace_event te WHERE te.run_id = r.id AND te.kind = 'failed' ORDER BY te.seq DESC LIMIT 1), ''),
	'misses', coalesce(pp.misses, '[]'),
	'days', coalesce(pp.days, '[]'),
	'recipe_drafts', coalesce(cardinality(pp.recipe_draft_names), 0),
	'usage', coalesce((SELECT jsonb_agg(te.data->'usage' ORDER BY te.seq) FROM trace_event te WHERE te.run_id = r.id AND te.kind = 'tokens'), '[]'),
	'prep_sessions', coalesce((
		SELECT jsonb_agg(jsonb_build_object(
			'on', s.prepared_on, 'kind', s.prepared_kind,
			'name', coalesce(rc.name, i.name),
			'active_minutes', coalesce(rc.active_minutes, 0),
			'ingredients', CASE WHEN rc.id IS NULL
				THEN jsonb_build_array(jsonb_build_object('name', i.name, 'unit', i.unit, 'quantity', s.quantity))
				ELSE (SELECT jsonb_agg(jsonb_build_object('name', ri_i.name, 'unit', ri.unit, 'quantity', ri.quantity * s.size / rc.portions) ORDER BY ri.position)
					FROM recipe_ingredient ri JOIN ingredient ri_i ON ri_i.id = ri.ingredient_id WHERE ri.recipe_id = rc.id)
				END,
			'eaten', coalesce((SELECT jsonb_agg(jsonb_build_object('on', p.eat_on, 'kind', p.eat_kind) ORDER BY p.position)
				FROM planned_portion p WHERE p.prep_session_id = s.id AND p.eat_on IS NOT NULL), '[]')
		) ORDER BY s.id)
		FROM prep_session s
		LEFT JOIN recipe rc ON rc.id = s.recipe_id
		LEFT JOIN ingredient i ON i.id = s.ingredient_id
		WHERE s.plan_proposal_id = pp.id), '[]')
)
FROM run r
LEFT JOIN plan_proposal pp ON pp.run_id = r.id
WHERE r.kind = 'planning'
ORDER BY r.id DESC LIMIT 1`

// eaten are the Portions of lunches and dinners, once each time one is eaten.
func (r *evalRun) eaten() []evalPortion {
	var out []evalPortion
	for _, s := range r.Sessions {
		for _, e := range s.Eaten {
			if e.Kind == domain.Lunch || e.Kind == domain.Dinner {
				out = append(out, evalPortion{Name: s.Name, Ingredients: s.Ingredients})
			}
		}
	}
	return out
}

// measures are the Run's numbers the report ranges over, by name.
func (r *evalRun) measures(model string) map[string]measure {
	m := map[string]measure{"run failed": 0, "cost ($)": runCost(model, r.Usage)}
	if r.Status != runs.Succeeded {
		m["run failed"] = 1
		return m
	}
	m["Recipes drafted"] = measure(r.Drafts)
	var active float64
	for _, s := range r.Sessions {
		active += s.ActiveMinutes
	}
	m["active minutes a day"] = measure(active / evalCycleDays)
	for _, miss := range r.Misses {
		m[missMeasure+strings.TrimSpace(miss.Rule+" "+miss.Target)]++
	}
	for _, target := range []struct {
		name   string
		amount func(domain.Nutrition) domain.Amount
	}{
		{"kcal", func(n domain.Nutrition) domain.Amount { return n.Kcal }},
		{"protein (g)", func(n domain.Nutrition) domain.Amount { return n.Protein }},
		{"fibre (g)", func(n domain.Nutrition) domain.Amount { return n.Fibre }},
		{"sugar (g)", func(n domain.Nutrition) domain.Amount { return n.Sugar }},
	} {
		var sum float64
		for _, d := range r.Days {
			sum += target.amount(d.Nutrition.Nutrition).Value
		}
		m["daily "+target.name] = measure(sum / float64(len(r.Days)))
	}
	if s := r.Scores; s != nil {
		for _, g := range mainGroups {
			m[g+" meals per 7 days"] = measure(s.PerSevenDays[g])
		}
		m["vegetable share of the plate"] = s.VegetableShare
		m["whole-grain share of grains"] = s.WholeGrainShare
	}
	if j := r.Judgement; j != nil {
		for _, c := range rubric {
			m["judge: "+c.name] = measure(j.score(c.name))
		}
	}
	return m
}

// missMeasure begins the name of each measure counting a Miss: the report counts it 0 in
// a Run without it.
const missMeasure = "miss: "

// claudePrices are dollars per million tokens, from the Claude API's pricing as of
// December 2026; a cache write is 1.25 times input, for the five minutes the app caches.
var claudePrices = map[string]struct{ input, output, cacheRead float64 }{
	"claude-opus-5-5":   {4, 20, 0.20},
	"claude-sonnet-5-5": {2, 10, 0.10},
	"claude-haiku-5-5":  {0.10, 0.50, 0.01},
	"claude-fable-5-2":  {8, 40, 0.20},
}

// runCost is NaN for a `model` without a price: add it to claudePrices.
func runCost(model string, usage []agent.Usage) measure {
	p, ok := claudePrices[model]
	if !ok {
		return measure(math.NaN())
	}
	var cost float64
	for _, u := range usage {
		request := float64(u.Input)*p.input + float64(u.Output)*p.output + float64(u.CacheRead)*p.cacheRead + float64(u.CacheWrite)*p.input*1.25
		if model == "claude-haiku-5-5" && u.Input+u.CacheRead+u.CacheWrite > 100_000 {
			request *= 5 // its price for a longer prompt
		}
		cost += request
	}
	return measure(cost / 1e6)
}

// effortLLM sends every request at `effort`, so the eval tries another effort without the
// planner's changing.
type effortLLM struct {
	agent.LLM
	effort agent.Effort
}

func (l effortLLM) Send(ctx context.Context, req agent.Request) (agent.Response, error) {
	req.Effort = l.effort
	return l.LLM.Send(ctx, req)
}
