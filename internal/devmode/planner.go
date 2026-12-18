package devmode

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/agent/fakellm"
	"github.com/simopzz/dandori/internal/domain"
)

// The planner below reads a planning Run's prompt as internal/planning writes it: a
// change to that wording breaks the seed, and the seed's test says so.
var (
	promptEnds     = regexp.MustCompile(`ending on \w+ (\d{1,2} \w+ \d{4})\.`)
	promptFrom     = regexp.MustCompile(`Plan every Slot from (\w+) on \w{3} (\d{1,2} \w{3}) on\.`)
	promptRecipe   = regexp.MustCompile(`(?m)^- Recipe (-?\d+): (.+?), \d+ Portions as written, .*; for ([a-z, ]+); needs `)
	promptDeviated = regexp.MustCompile(`^- (\w+) on \w{3} (\d{1,2} \w{3}): `)
	promptSetOut   = regexp.MustCompile(`(?m)^- Ingredient (\d+): .+?, in (\w+), usually in the fridge`)
)

// plannerThinking is a summary of the planner's thinking as the API streams it, a
// paragraph at a time.
var plannerThinking = []string{
	"**Reading the Cycle**\n\nThe Cycle runs a week, four Slots a day. ",
	"Breakfast and the snack want one Portion each, eaten as they are made.\n\n",
	"**Batching dinners**\n\nEach dinner can make two Portions: one eaten then, the other at lunch three days on, ",
	"so lunches are never back to back with the dinner they came from.\n\n",
	"**Checking the draft**\n\nI'll rotate the Recipe Library through the dinners and check the draft before submitting it.",
}

const deviationsHeading = "Deviations on the Slots to plan:"

// PlanningTurns think, then call check_plan with what draftPlan builds from the Run's
// prompt, then submit_plan, then say `summary`.
func PlanningTurns(summary string, size float64, breakfastsPreparedOn string) []fakellm.Step {
	return []fakellm.Step{
		fakellm.Then(func(req agent.Request) fakellm.Step {
			draft, err := draftPlan(firstTurnOf(req), size, breakfastsPreparedOn)
			if err != nil {
				return fakellm.Fail(fmt.Errorf("the seed's planner: %w", err))
			}
			return fakellm.CallTool("check_plan", draft).Thinks(plannerThinking...)
		}),
		fakellm.CallTool("submit_plan", map[string]any{"draft_id": 1}),
		fakellm.Reply(summary),
	}
}

// firstTurnOf is a planning Run's stable block, then its prompt.
func firstTurnOf(req agent.Request) string {
	var texts []string
	for _, b := range req.Messages[0].Content {
		texts = append(texts, b.Text)
	}
	return strings.Join(texts, "\n\n")
}

// draftPlan rotates the Recipe Library's Recipes through the Slots: breakfast and the
// snack prepare one Portion eaten then, and dinner a batch of two, the second eaten again
// at lunch three days later, clear of back to back as the planner is told to keep it
// (three, not two, so the story's Monday Meal Out empties Thursday's lunch, not
// Wednesday's, which is now), or kept in the freezer when that lunch isn't planned. The
// first dinner's second Portion is eaten at the next day's lunch instead, back to back,
// so each Plan shows that soft miss once. A lunch no dinner fills prepares its own, and a
// Slot no Recipe is for sets out an Ingredient usually in the fridge. A Slot with a
// Deviation is left empty. The dinner of `breakfastsPreparedOn`, a date or "" for none,
// prepares the next two breakfasts too.
func draftPlan(prompt string, size float64, breakfastsPreparedOn string) (map[string]any, error) {
	slots, err := slotsToPlan(prompt)
	if err != nil {
		return nil, err
	}
	byKind := map[domain.SlotKind][]int64{}
	for _, m := range promptRecipe.FindAllStringSubmatch(prompt, -1) {
		id, _ := strconv.ParseInt(m[1], 10, 64)
		for k := range strings.SplitSeq(m[3], ", ") {
			byKind[domain.SlotKind(k)] = append(byKind[domain.SlotKind(k)], id)
		}
	}
	// What a Slot no Recipe is for eats: the last Ingredient usually in the fridge, set
	// out as it is.
	var setOut map[string]any
	if all := promptSetOut.FindAllStringSubmatch(prompt, -1); all != nil {
		m := all[len(all)-1]
		id, _ := strconv.ParseInt(m[1], 10, 64)
		quantity := 1
		if domain.Unit(m[2]) != domain.Pieces {
			quantity = 150
		}
		setOut = map[string]any{"ingredient_id": id, "quantity": quantity}
	}
	turn := map[domain.SlotKind]int{}
	next := func(k domain.SlotKind, also domain.SlotKind) (int64, bool) {
		var fit []int64
		for _, id := range byKind[k] {
			if also == "" || slices.Contains(byKind[also], id) {
				fit = append(fit, id)
			}
		}
		if len(fit) == 0 {
			return 0, false
		}
		id := fit[turn[k]%len(fit)]
		turn[k]++
		return id, true
	}
	planned := map[domain.Slot]bool{}
	for _, s := range slots {
		planned[s] = true
	}
	eaten := map[domain.Slot]bool{} // filled by an earlier Prep Session
	var sessions []map[string]any
	portion := func(s domain.Slot) map[string]any {
		eaten[s] = true
		return map[string]any{"location": domain.Fridge, "eat_on": s.On.Format(time.DateOnly), "eat_kind": string(s.Kind)}
	}
	dinners := 0
	for _, s := range slots {
		if eaten[s] {
			continue
		}
		session := map[string]any{"on": s.On.Format(time.DateOnly), "kind": string(s.Kind), "size": size}
		portions := []map[string]any{portion(s)}
		if s.Kind == domain.Dinner {
			id, ok := next(domain.Dinner, domain.Lunch)
			if !ok {
				return nil, errors.New("no Recipe is for both lunch and dinner")
			}
			session["recipe_id"] = id
			days := 3
			if dinners == 0 {
				days = 1
			}
			dinners++
			again := domain.Slot{On: s.On.AddDate(0, 0, days), Kind: domain.Lunch}
			if planned[again] {
				portions = append(portions, portion(again))
			} else {
				portions = append(portions, map[string]any{"location": domain.Freezer})
			}
		} else if id, ok := next(s.Kind, ""); ok {
			session["recipe_id"] = id
		} else if setOut != nil {
			delete(session, "size")
			maps.Copy(session, setOut)
		} else {
			return nil, fmt.Errorf("no Recipe is for %s, and no Ingredient is in the fridge", s.Kind)
		}
		session["portions"] = portions
		sessions = append(sessions, session)
		if s.Kind == domain.Dinner && session["on"] == breakfastsPreparedOn {
			id, ok := next(domain.Breakfast, "")
			if !ok {
				return nil, errors.New("no Recipe is for breakfast")
			}
			sessions = append(sessions, map[string]any{
				"on": session["on"], "kind": session["kind"], "size": size, "recipe_id": id,
				"portions": []map[string]any{
					portion(domain.Slot{On: s.On.AddDate(0, 0, 1), Kind: domain.Breakfast}),
					portion(domain.Slot{On: s.On.AddDate(0, 0, 2), Kind: domain.Breakfast}),
				},
			})
		}
	}
	return map[string]any{"prep_sessions": sessions}, nil
}

// slotsToPlan are every Slot from the first `prompt` names to the Cycle's last, but for
// those it lists with a Deviation.
func slotsToPlan(prompt string) ([]domain.Slot, error) {
	ends := promptEnds.FindStringSubmatch(prompt)
	from := promptFrom.FindStringSubmatch(prompt)
	if ends == nil || from == nil {
		return nil, errors.New("the prompt names no Cycle's end or first Slot to plan")
	}
	last, err := time.Parse("2 January 2006", ends[1])
	if err != nil {
		return nil, err
	}
	day := func(dayMonth string) (time.Time, error) {
		on, err := time.Parse("2 Jan 2006", dayMonth+" "+strconv.Itoa(last.Year()))
		if err == nil && on.After(last) { // December's, of a Cycle ending in January
			on = on.AddDate(-1, 0, 0)
		}
		return on, err
	}
	first, err := day(from[2])
	if err != nil {
		return nil, err
	}
	deviated := map[domain.Slot]bool{}
	if _, heading, ok := strings.Cut(prompt, deviationsHeading); ok {
		_, list, _ := strings.Cut(heading, "\n")
		for line := range strings.SplitSeq(list, "\n") {
			m := promptDeviated.FindStringSubmatch(line)
			if m == nil {
				break
			}
			on, err := day(m[2])
			if err != nil {
				return nil, err
			}
			deviated[domain.Slot{On: on, Kind: domain.SlotKind(m[1])}] = true
		}
	}
	var slots []domain.Slot
	started := false
	for on := first; !on.After(last); on = on.AddDate(0, 0, 1) {
		for _, k := range domain.SlotKinds {
			s := domain.Slot{On: on, Kind: k}
			started = started || k == domain.SlotKind(from[1])
			if started && !deviated[s] {
				slots = append(slots, s)
			}
		}
	}
	return slots, nil
}
