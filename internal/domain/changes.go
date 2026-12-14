package domain

import "slices"

// Changes are the Slots from `from` on that `p` and `current` fill with other food, in
// order, and the index of each of `p`'s Prep Sessions `current` has none alike.
// `portions` name the Portions without a Slot either Plan puts in one.
func (p Plan) Changes(current Plan, from Slot, portions []Portion) (slots []Slot, changedPrepSessions []int) {
	mine, theirs := p.fills(portions), current.fills(portions)
	for key, f := range mine {
		if !f.slot.Before(from) && theirs[key] != f {
			slots = append(slots, f.slot)
		}
	}
	for key, f := range theirs {
		if _, ok := mine[key]; !ok && !f.slot.Before(from) {
			slots = append(slots, f.slot)
		}
	}
	slices.SortFunc(slots, func(a, b Slot) int {
		if a.Before(b) {
			return -1
		}
		return 1
	})
	for i, ps := range p.PrepSessions {
		if !slices.ContainsFunc(current.PrepSessions, func(o PrepSession) bool { return alike(ps, o) }) {
			changedPrepSessions = append(changedPrepSessions, i)
		}
	}
	return slots, changedPrepSessions
}

// SplitChanges are the indexes of `p`'s freezer splits `current` has none alike, and
// whether the two differ at all: `changed` is true too when `p` only drops one.
func (p Plan) SplitChanges(current Plan) (changedSplits []int, changed bool) {
	alike := func(a FreezerSplit) func(FreezerSplit) bool {
		return func(b FreezerSplit) bool { return a.Ingredient.ID == b.Ingredient.ID && a.Quantity == b.Quantity }
	}
	for i, fs := range p.FreezerSplits {
		if !slices.ContainsFunc(current.FreezerSplits, alike(fs)) {
			changedSplits = append(changedSplits, i)
		}
	}
	dropped := slices.ContainsFunc(current.FreezerSplits, func(fs FreezerSplit) bool {
		return !slices.ContainsFunc(p.FreezerSplits, alike(fs))
	})
	return changedSplits, len(changedSplits) > 0 || dropped
}

type fill struct {
	slot      Slot
	name      string
	nutrition Nutrition
}

// fills is by Slot.key.
func (p Plan) fills(portions []Portion) map[string]fill {
	out := map[string]fill{}
	for _, ps := range p.PrepSessions {
		for _, pp := range ps.Portions {
			if pp.Slot != nil {
				out[pp.Slot.key()] = fill{slot: *pp.Slot, name: ps.Name(), nutrition: ps.NutritionPerPortion().Nutrition}
			}
		}
	}
	for _, k := range p.UnslottedPortions {
		if i := slices.IndexFunc(portions, func(portion Portion) bool { return portion.ID == k.PortionID }); i >= 0 {
			out[k.Slot.key()] = fill{slot: k.Slot, name: portions[i].Name, nutrition: portions[i].Nutrition}
		}
	}
	return out
}

func alike(a, b PrepSession) bool {
	return a.Slot.Equal(b.Slot) && a.Name() == b.Name() && a.Size == b.Size && a.Quantity == b.Quantity &&
		slices.Equal(portionKeys(a), portionKeys(b))
}

// portionKeys is sorted, so the order Portions are listed in doesn't count.
func portionKeys(ps PrepSession) []string {
	keys := make([]string, len(ps.Portions))
	for i, pp := range ps.Portions {
		keys[i] = string(pp.Location)
		if pp.Slot != nil {
			keys[i] += " " + pp.Slot.key()
		}
	}
	slices.Sort(keys)
	return keys
}
