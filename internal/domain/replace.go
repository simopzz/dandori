package domain

import "slices"

// KeptAndFreed is what a Plan Proposal of the Slots from `first` to `last` replaces and
// keeps of `p`, `unslottedLots` being the Portion Lots the kitchen holds without a Slot.
// It keeps `p`'s Prep Sessions outside those Slots, their Portions eaten in them left
// without a Slot, and the Portions without a Slot `p` puts in Slots outside them.
// `freeLots` are the Portions the Plan Proposal may put in Slots: `unslottedLots`, less
// those kept in a Slot, then the Portions the Prep Sessions kept before `first` leave
// without a Slot, prepared but not yet in the Kitchen Ledger, a Portion Lot for each such
// Prep Session's Storage Location, by PlannedID, unless `unslottedLots` lists them
// already. `p` is left as it was.
func (p Plan) KeptAndFreed(first, last Slot, unslottedLots []PortionLot) (kept Plan, freeLots []PortionLot) {
	in := func(s Slot) bool { return !s.Before(first) && !last.Before(s) }
	for _, ps := range p.PrepSessions {
		if in(ps.Slot) {
			continue
		}
		ps.Portions = slices.Clone(ps.Portions)
		for i, pp := range ps.Portions {
			if pp.Slot != nil && in(*pp.Slot) {
				ps.Portions[i].Slot = nil
			}
		}
		kept.PrepSessions = append(kept.PrepSessions, ps)
	}
	for _, k := range p.UnslottedPortions {
		if !in(k.Slot) {
			kept.UnslottedPortions = append(kept.UnslottedPortions, k)
		}
	}
	for _, lot := range unslottedLots {
		lot.IDs = slices.DeleteFunc(slices.Clone(lot.IDs), func(id int64) bool {
			return slices.ContainsFunc(kept.UnslottedPortions, func(k UnslottedPortion) bool { return k.PortionID == id })
		})
		if len(lot.IDs) > 0 {
			freeLots = append(freeLots, lot)
		}
	}
	for _, ps := range kept.PrepSessions {
		if !ps.Slot.Before(first) {
			continue
		}
		ps.Portions = slices.DeleteFunc(slices.Clone(ps.Portions), func(pp PlannedPortion) bool {
			return pp.Slot != nil || slices.ContainsFunc(unslottedLots, func(l PortionLot) bool { return slices.Contains(l.IDs, PlannedID(pp.ID)) })
		})
		freeLots = append(freeLots, ps.UnslottedLots()...)
	}
	return kept, freeLots
}

// With is `p` once a Plan Proposal's Plan `q` from the Slot `first` is approved: what
// KeptAndFreed keeps of `p` over the Slots `q` fills, a kept Prep Session's Portion `q`
// puts in a Slot eaten there, then `q`'s Prep Sessions, the Portions without a Slot it
// puts in Slots, and its freezer splits. `p` is left as it was.
func (p Plan) With(first Slot, q Plan) Plan {
	out, _ := p.KeptAndFreed(first, q.last(first), nil)
	for _, k := range q.UnslottedPortions {
		if !out.place(k) {
			out.UnslottedPortions = append(out.UnslottedPortions, k)
		}
	}
	out.PrepSessions = append(out.PrepSessions, q.PrepSessions...)
	out.FreezerSplits = q.FreezerSplits
	return out
}

// place eats the Planned Portion `up` names at `up`'s Slot, and reports whether `p`
// has it.
func (p Plan) place(up UnslottedPortion) bool {
	for _, ps := range p.PrepSessions {
		for i, pp := range ps.Portions {
			if pp.ID != 0 && PlannedID(pp.ID) == up.PortionID {
				at := up.Slot
				ps.Portions[i].Slot = &at
				return true
			}
		}
	}
	return false
}

// last is the last Slot `p` fills, `from` when it fills none later.
func (p Plan) last(from Slot) Slot {
	last := from
	for _, slot := range p.PlannedSlots() {
		if last.Before(slot.Slot) {
			last = slot.Slot
		}
	}
	return last
}

// UnslottedLots is the Portions `ps` prepares without a Slot, a Portion Lot for each
// Storage Location, by PlannedID.
func (ps PrepSession) UnslottedLots() []PortionLot {
	var byLocation []PortionLot
	for _, pp := range ps.Portions {
		if pp.Slot != nil {
			continue
		}
		i := slices.IndexFunc(byLocation, func(l PortionLot) bool { return l.Location == pp.Location })
		if i < 0 {
			lot := PortionLot{Name: ps.Name(), Nutrition: ps.NutritionPerPortion().Nutrition, Location: pp.Location}
			byLocation, i = append(byLocation, lot), len(byLocation)
		}
		byLocation[i].IDs = append(byLocation[i].IDs, PlannedID(pp.ID))
	}
	return byLocation
}
