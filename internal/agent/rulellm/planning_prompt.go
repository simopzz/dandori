package rulellm

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/domain"
)

// The rules read a planning Run's prompt as internal/planning writes it: a change to that
// wording breaks it, and the demo's and the story's tests say so.
var (
	promptEnds       = regexp.MustCompile(`ending on \w+ (\d{1,2} \w+ \d{4})\.`)
	promptFrom       = regexp.MustCompile(`Plan every Slot from ` + promptSlot + ` on\.`)
	promptToday      = regexp.MustCompile(`(?m)^Today is \w+ (\d{1,2} \w+ \d{4})\. The user's Language is (\w+)\.$`)
	promptExcluded   = regexp.MustCompile(`(?m)^- (?:Excludes|Allergic to): (.+)\.$`)
	promptOwns       = regexp.MustCompile(`(?m)^- Owns: (.+)\.$`)
	promptIngredient = regexp.MustCompile(`(?m)^- Ingredient (\d+): (.+?), in (\w+), usually in the (\w+)(, use directly from frozen)?(, a Staple)?`)
	promptRecipe     = regexp.MustCompile(`(?m)^- Recipe (\d+): (.+?), (\d+) Portions as written, .*; for ([a-z, ]+); needs ([a-z_, ]+)\. Ingredients: (.*)\.$`)
	promptNeeds      = regexp.MustCompile(`([\d.e+]+) \w+ .+? \(Ingredient (\d+)\)`)
	promptDeviated   = regexp.MustCompile(`^- ` + promptSlot + `: `)
	promptPortion    = regexp.MustCompile(`(?m)^- Portion (-?\d+): (.+), (pantry|fridge|freezer), each `)
	promptStock      = regexp.MustCompile(`(?m)^- ([\d.e+]+) \w+ .+ \(Ingredient (\d+)\), (\w+)$`)
	promptEatsMade   = regexp.MustCompile(`^- ` + promptSlot + `: (.+) at ([\d.]+)×, prepared at ` + promptSlot + `$`)
	promptEatsSetOut = regexp.MustCompile(`^- ` + promptSlot + `: ([\d.e+]+) \w+ (.+), set out at ` + promptSlot + `$`)
	promptEatsHeld   = regexp.MustCompile(`^- ` + promptSlot + `: Portion (-?\d+), (.+)$`)
)

// promptSlot is a domain.Slot as a string.
const promptSlot = `(\w+) on \w{3} (\d{1,2} \w{3})`

const (
	deviationsHeading = "Deviations on the Slots to plan:"
	kitchenHeading    = "\nWhat the kitchen will hold at "
	eatsHeading       = " What the Plan eats from "
	rejectedHeading   = " What the rejected one would have eaten from "
	notesAskedChanges = ", to change what the user's Planning Notes ask."
	changesReported   = "because the user reported changes to their meals"
	currentCycle      = "\nThis Cycle is current: "
	deliveryOrdered   = "\nIts Delivery is ordered, so it brings only these"
)

// planningPrompt is what a planning Run's first turn tells.
type planningPrompt struct {
	language domain.Language
	today    time.Time
	// last is the Cycle's last day, whose year the prompt's other dates are read by.
	last time.Time
	// slots are those to fill, in order: none with a Deviation.
	slots       []domain.Slot
	owned       domain.Appliances
	excluded    []string // the foods excluded or allergic to
	ingredients []domain.Ingredient
	recipes     []domain.Recipe
	// portions are those without a Slot.
	portions []heldPortion
	stock    map[domain.StockKey]domain.Quantity
	// arrived is whether the Cycle is current, and stockFixed whether its Delivery brings
	// no more than `stock`.
	arrived, stockFixed bool
	eats                []plannedEating
	// rejectedEats is what the Plan Proposal the User rejected last would have eaten.
	rejectedEats []plannedEating
	// changesAsked is whether the Run changes the Plan only because the User asks, and
	// repairsDeviation whether a Deviation, or a discard, awaits it.
	changesAsked, repairsDeviation bool
}

type heldPortion struct {
	id       int64
	name     string
	location domain.StorageLocation
}

// plannedEating is a Slot of the Plan being replaced or rejected, eating `name`:
// `portionID`'s, or else a Portion prepared at `prepared`, of a Recipe at `size` or
// `quantity` of an Ingredient.
type plannedEating struct {
	slot, prepared domain.Slot
	name           string
	size, quantity float64
	portionID      int64
}

func readPlanningPrompt(req agent.Request) (*planningPrompt, error) {
	content := req.Messages[0].Content
	if len(content) != 2 {
		return nil, errors.New("a planning Run's first turn isn't its stable block and its prompt")
	}
	stable, prompt := content[0].Text, content[1].Text
	p := &planningPrompt{owned: domain.Appliances{}, stock: map[domain.StockKey]domain.Quantity{}}
	p.readUser(stable)
	if err := p.readCycle(prompt); err != nil {
		return nil, err
	}
	// The last such heading: a Planning Note before it may hold anything.
	if i := strings.LastIndex(prompt, kitchenHeading); i >= 0 {
		p.readKitchen(prompt[i:])
	}
	return p, nil
}

func (p *planningPrompt) readUser(stable string) {
	for _, m := range promptExcluded.FindAllStringSubmatch(stable, -1) {
		if m[1] != "none" {
			p.excluded = append(p.excluded, strings.Split(m[1], ", ")...)
		}
	}
	if m := promptOwns.FindStringSubmatch(stable); m != nil {
		for _, k := range domain.ApplianceKinds { // each maybe with a note, which may hold brackets
			if regexp.MustCompile(`(^|, )` + string(k) + `( \(|, |$)`).MatchString(m[1]) {
				p.owned[k] = ""
			}
		}
	}
	byID := map[int64]domain.Ingredient{}
	for _, m := range promptIngredient.FindAllStringSubmatch(stable, -1) {
		ing := domain.Ingredient{ID: number(m[1]), Name: m[2], Unit: domain.Unit(m[3]), UsualLocation: domain.StorageLocation(m[4]), UseFromFrozen: m[5] != "", Staple: m[6] != ""}
		p.ingredients = append(p.ingredients, ing)
		byID[ing.ID] = ing
	}
	for _, m := range promptRecipe.FindAllStringSubmatch(stable, -1) {
		r := domain.Recipe{ID: number(m[1]), Name: m[2], PortionsAsWritten: int(number(m[3]))}
		for k := range strings.SplitSeq(m[4], ", ") {
			r.SlotKinds = append(r.SlotKinds, domain.SlotKind(k))
		}
		if m[5] != "none" {
			for k := range strings.SplitSeq(m[5], ", ") {
				r.Appliances = append(r.Appliances, domain.ApplianceKind(k))
			}
		}
		for _, n := range promptNeeds.FindAllStringSubmatch(m[6], -1) {
			r.Ingredients = append(r.Ingredients, domain.RecipeIngredient{Ingredient: byID[number(n[2])], Quantity: quantity(n[1])})
		}
		p.recipes = append(p.recipes, r)
	}
}

func (p *planningPrompt) readCycle(prompt string) error {
	ends, from, today := promptEnds.FindStringSubmatch(prompt), promptFrom.FindStringSubmatch(prompt), promptToday.FindStringSubmatch(prompt)
	if ends == nil || from == nil || today == nil {
		return errors.New("the prompt names no Cycle's end, first Slot to plan or today")
	}
	var err error
	if p.last, err = time.Parse("2 January 2006", ends[1]); err != nil {
		return err
	}
	if p.today, err = time.Parse("2 January 2006", today[1]); err != nil {
		return err
	}
	p.language = domain.English
	if today[2] == "Italian" {
		p.language = domain.Italian
	}
	first, err := p.slot(from[1], from[2])
	if err != nil {
		return err
	}
	deviated := map[domain.Slot]bool{}
	if _, after, ok := strings.Cut(prompt, deviationsHeading); ok {
		for _, line := range strings.Split(after, "\n")[1:] {
			m := promptDeviated.FindStringSubmatch(line)
			if m == nil {
				break
			}
			s, err := p.slot(m[1], m[2])
			if err != nil {
				return err
			}
			deviated[s] = true
		}
	}
	for on := first.On; !on.After(p.last); on = on.AddDate(0, 0, 1) {
		for _, k := range domain.SlotKinds {
			if s := (domain.Slot{On: on, Kind: k}); !s.Before(first) && !deviated[s] {
				p.slots = append(p.slots, s)
			}
		}
	}
	return nil
}

func (p *planningPrompt) readKitchen(kitchen string) {
	p.arrived = strings.Contains(kitchen, currentCycle)
	p.stockFixed = p.arrived || strings.Contains(kitchen, deliveryOrdered)
	for _, m := range promptPortion.FindAllStringSubmatch(kitchen, -1) {
		p.portions = append(p.portions, heldPortion{id: number(m[1]), name: m[2], location: domain.StorageLocation(m[3])})
	}
	for _, m := range promptStock.FindAllStringSubmatch(kitchen, -1) {
		p.stock[domain.StockKey{IngredientID: number(m[2]), Location: domain.StorageLocation(m[3])}] += quantity(m[1])
	}
	p.eats, p.rejectedEats = p.eatings(kitchen, eatsHeading), p.eatings(kitchen, rejectedHeading)
	p.changesAsked, p.repairsDeviation = strings.Contains(kitchen, notesAskedChanges), strings.Contains(kitchen, changesReported)
}

func (p *planningPrompt) eatings(kitchen, heading string) (eats []plannedEating) {
	_, after, _ := strings.Cut(kitchen, heading)
	for _, line := range strings.Split(after, "\n")[1:] {
		e, ok := p.eating(line)
		if !ok {
			break
		}
		eats = append(eats, e)
	}
	return eats
}

func (p *planningPrompt) eating(line string) (e plannedEating, ok bool) {
	read := func(m []string, prepared int) bool {
		var err error
		if e.slot, err = p.slot(m[1], m[2]); err == nil && prepared > 0 {
			e.prepared, err = p.slot(m[prepared], m[prepared+1])
		}
		return err == nil
	}
	if m := promptEatsMade.FindStringSubmatch(line); m != nil {
		e.name = m[3]
		e.size, _ = strconv.ParseFloat(m[4], 64)
		return e, read(m, 5)
	}
	if m := promptEatsSetOut.FindStringSubmatch(line); m != nil {
		e.quantity, _ = strconv.ParseFloat(m[3], 64)
		e.name = m[4]
		return e, read(m, 5)
	}
	if m := promptEatsHeld.FindStringSubmatch(line); m != nil {
		e.portionID, e.name = number(m[3]), m[4]
		return e, read(m, 0)
	}
	return e, false
}

// slot reads a day without its year, as "27 Nov".
func (p *planningPrompt) slot(kind, dayMonth string) (domain.Slot, error) {
	on, err := time.Parse("2 Jan 2006", dayMonth+" "+strconv.Itoa(p.last.Year()))
	if err == nil && on.After(p.last) { // December's, of a Cycle ending in January
		on = on.AddDate(-1, 0, 0)
	}
	return domain.Slot{On: on, Kind: domain.SlotKind(kind)}, err
}

func number(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func quantity(s string) domain.Quantity {
	v, _ := strconv.ParseFloat(s, 64)
	return domain.QuantityOf(v)
}

// recipeNamed is nil for a name no Recipe has, as an added Portion's may be.
func (p *planningPrompt) recipeNamed(name string) *domain.Recipe {
	i := slices.IndexFunc(p.recipes, func(r domain.Recipe) bool { return r.Name == name })
	if i < 0 {
		return nil
	}
	return &p.recipes[i]
}

func (p *planningPrompt) ingredientNamed(name string) *domain.Ingredient {
	i := slices.IndexFunc(p.ingredients, func(ing domain.Ingredient) bool { return ing.Name == name })
	if i < 0 {
		return nil
	}
	return &p.ingredients[i]
}

// excludes is whether a food excluded or allergic to matches one of `names`: it is in it,
// or alike as many of its words in a row, so "eggs" matches "egg noodles". It errs
// on excluding.
func (p *planningPrompt) excludes(names ...string) bool {
	for _, name := range names {
		words := strings.Fields(strings.ToLower(name))
		for _, food := range p.excluded {
			var runs []string
			for i := range len(words) - strings.Count(food, " ") {
				runs = append(runs, strings.Join(words[i:i+1+strings.Count(food, " ")], " "))
			}
			if _, alike := domain.ClosestIngredientName(p.language, food, runs); alike || strings.Contains(strings.ToLower(name), food) {
				return true
			}
		}
	}
	return false
}

func (p *planningPrompt) excludesRecipe(r domain.Recipe) bool {
	names := []string{r.Name}
	for _, ri := range r.Ingredients {
		names = append(names, ri.Ingredient.Name)
	}
	return p.excludes(names...)
}
