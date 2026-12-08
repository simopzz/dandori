package domain

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// SlotNutrition is what one Slot eats: the values of the Portion a Plan fills it with, or
// what its Deviation counts (SlotNutritionOf).
type SlotNutrition struct {
	Slot      Slot
	Nutrition NutritionWithFloors
}

// SlotNutrition is what `p` puts in each Slot, `unslotted` being the Portions without a
// Slot it may put in them. One it puts in a Slot that isn't among `unslotted` is left
// out: SlotViolations says why.
func (p Plan) SlotNutrition(unslotted []Portion) []SlotNutrition {
	var out []SlotNutrition
	for _, slot := range p.PlannedSlots() {
		if slot.PrepSession != nil {
			out = append(out, SlotNutrition{Slot: slot.Slot, Nutrition: slot.PrepSession.NutritionPerPortion()})
			continue
		}
		id := slot.PortionID
		if slot.PlannedPortion != nil {
			id = PlannedID(slot.PlannedPortion.ID)
		}
		if i := slices.IndexFunc(unslotted, func(portion Portion) bool { return portion.ID == id }); i >= 0 {
			out = append(out, SlotNutrition{Slot: slot.Slot, Nutrition: NutritionWithFloors{Nutrition: unslotted[i].Nutrition}})
		}
	}
	return out
}

// PlanDay is what one day's Slots eat, as far as Plans and Meal Outs fill them:
// FilledSlots is how many they fill, none on a day no Plan covers, and all of them on a
// day skipped whole, which eats 0. PartlyPlanned is a Plan's first day it fills only from
// a later Slot on: shown, never judged against the Targets.
type PlanDay struct {
	On            time.Time
	Nutrition     NutritionWithFloors
	FilledSlots   int
	PartlyPlanned bool
}

// Days is each day from `first` to `last`, at midnight, with what `slotNutrition` puts in
// its Slots.
func Days(slotNutrition []SlotNutrition, first, last time.Time) []PlanDay {
	var days []PlanDay
	for on := first; !on.After(last); on = on.AddDate(0, 0, 1) {
		var ns []NutritionWithFloors
		for _, e := range slotNutrition {
			if e.Slot.On.Format(time.DateOnly) == on.Format(time.DateOnly) {
				ns = append(ns, e.Nutrition)
			}
		}
		days = append(days, PlanDay{On: on, Nutrition: sum(ns), FilledSlots: len(ns)})
	}
	return days
}

// sum is `ns` added up: a value is known when any of `ns` knows it, and only at least
// that much when another doesn't know it or knows only at least so much. Unknown when
// none knows it, never 0. Calories and protein every food knows, so they are
// never floors.
func sum(ns []NutritionWithFloors) NutritionWithFloors {
	add := func(value func(NutritionWithFloors) (Amount, bool)) (Amount, bool) {
		var total float64
		var known, floor bool
		for _, n := range ns {
			a, f := value(n)
			if !a.Known {
				floor = true
				continue
			}
			known, total, floor = true, total+a.Value, floor || f
		}
		if !known {
			return Unknown, false
		}
		return Known(total), floor
	}
	var s NutritionWithFloors
	s.Kcal, _ = add(func(n NutritionWithFloors) (Amount, bool) { return n.Kcal, false })
	s.Protein, _ = add(func(n NutritionWithFloors) (Amount, bool) { return n.Protein, false })
	s.Carbs, _ = add(func(n NutritionWithFloors) (Amount, bool) { return n.Carbs, false })
	s.Fat, _ = add(func(n NutritionWithFloors) (Amount, bool) { return n.Fat, false })
	s.Fibre, s.FibreFloor = add(func(n NutritionWithFloors) (Amount, bool) { return n.Fibre, n.FibreFloor })
	s.Sugar, s.SugarFloor = add(func(n NutritionWithFloors) (Amount, bool) { return n.Sugar, n.SugarFloor })
	return s
}

// Average is `days`' nutrition averaged over them, a floor staying a floor: what a day
// doesn't know counts as at least none.
func Average(days []PlanDay) NutritionWithFloors {
	ns := make([]NutritionWithFloors, len(days))
	for i, d := range days {
		ns[i] = d.Nutrition
	}
	avg := sum(ns)
	for _, a := range []*Amount{&avg.Kcal, &avg.Protein, &avg.Carbs, &avg.Fat, &avg.Fibre, &avg.Sugar} {
		a.Value /= float64(len(days))
	}
	return avg
}

// Of is `n`'s value of `target`, and whether it is only at least that.
func (n NutritionWithFloors) Of(target TargetKind) (Amount, bool) {
	switch target {
	case TargetKcal:
		return n.Kcal, false
	case TargetProtein:
		return n.Protein, false
	case TargetFibre:
		return n.Fibre, n.FibreFloor
	case TargetSugar:
		return n.Sugar, n.SugarFloor
	}
	panic("unknown Target " + target)
}

// Aim is `t`'s daily goal for `target`.
func (t Targets) Aim(target TargetKind) int {
	switch target {
	case TargetKcal:
		return t.Kcal
	case TargetProtein:
		return t.Protein
	case TargetFibre:
		return t.Fibre
	case TargetSugar:
		return t.Sugar
	}
	panic("unknown Target " + target)
}

// Bounds are the least and the most `target` allows a day: calories within the tolerance
// either side, protein and fibre floors with no most, sugar a ceiling with no least.
func (t Targets) Bounds(target TargetKind) (lo, hi float64) {
	aim := float64(t.Aim(target))
	switch target {
	case TargetKcal:
		return aim * float64(100-t.Tolerance) / 100, aim * float64(100+t.Tolerance) / 100
	case TargetSugar:
		return 0, aim
	}
	return aim, math.Inf(1)
}

// Missed reports whether `n`'s value of `target` misses `t`, rounded to whole as it is
// shown. One unknown never does, and one known only to be at least an amount does only
// when that is already too much.
func (t Targets) Missed(target TargetKind, n NutritionWithFloors) bool {
	a, floor := n.Of(target)
	if !a.Known {
		return false
	}
	v := math.Round(a.Value)
	lo, hi := t.Bounds(target)
	return v > hi || (!floor && v < lo)
}

// maxOff is how far a planned day may be off a Target, as a fraction of it.
const maxOff = 0.25

// The soft rules: a Plan breaking one is still stored, the miss shown for the User to
// weigh (ADR-0018).
const (
	RuleTargetAverage Rule = "target-average"
	RuleDayOff        Rule = "day-off"
	RuleBackToBack    Rule = "back-to-back"
	RuleUnusedPortion Rule = "unused-portion"
)

// Miss is a soft rule a Plan breaks, and where. For the Targets' rules: the Target, and
// its average over the planned days as Value, or how far the day On is off it in percent,
// Under it or over, Floor when only at least that. Back to back: Name eaten on Days.
// Unused: UnusedCount Portions of Name carried into the Cycle left without a Slot in
// Location, of the Held there.
type Miss struct {
	Rule         Rule
	Target       TargetKind
	Value        int
	Floor, Under bool
	On           time.Time
	Name         string
	Location     StorageLocation
	// plan_proposal.misses stores it under its old name, Count.
	UnusedCount int `json:"Count"`
	Held        int
	Days        []time.Time
}

// Describe is `m` as the planner reads it, against `t`: the page says it in Messages,
// which the domain can't reach.
func (m Miss) Describe(t Targets) string {
	least := ""
	if m.Floor {
		least = "at least "
	}
	switch m.Rule {
	case RuleTargetAverage:
		if m.Target == TargetKcal {
			lo, hi := t.Bounds(TargetKcal)
			return fmt.Sprintf("Calories average %s%d a day against %.0f–%.0f", least, m.Value, lo, hi)
		}
		name := string(m.Target) // a Target's code is a plain English word
		return fmt.Sprintf("%s averages %s%d g a day against %d g", strings.ToUpper(name[:1])+name[1:], least, m.Value, t.Aim(m.Target))
	case RuleDayOff:
		way := "over"
		if m.Under {
			way = "under"
		}
		return fmt.Sprintf("%s: %s%d%% %s %s", m.On.Format(PlannerDayLayout), least, m.Value, way, m.Target)
	case RuleBackToBack:
		days := make([]string, len(m.Days))
		for i, d := range m.Days {
			days[i] = d.Format(PlannerDayLayout)
		}
		return fmt.Sprintf("%s eaten back to back, %s", m.Name, strings.Join(days, " and "))
	}
	return fmt.Sprintf("%s: %d of %d left unused, in the %s", m.Name, m.UnusedCount, m.Held, m.Location)
}

// PlannerDayLayout is how the planner is told a day, as Slot.String tells it.
const PlannerDayLayout = "Mon 2 Jan"

// JudgedDays are the days of `days` the Targets are judged over: those not
// planned partly.
func JudgedDays(days []PlanDay) []PlanDay {
	var judged []PlanDay
	for _, d := range days {
		if !d.PartlyPlanned {
			judged = append(judged, d)
		}
	}
	return judged
}

// Misses are the Targets `t` misses over the days judged of `days`: the average against
// each Target, then each day more than maxOff off one. None when no day is judged.
func (t Targets) Misses(days []PlanDay) []Miss {
	judged := JudgedDays(days)
	if len(judged) == 0 {
		return nil
	}
	var ms []Miss
	avg := Average(judged)
	for _, target := range TargetKinds {
		if t.Missed(target, avg) {
			a, floor := avg.Of(target)
			ms = append(ms, Miss{Rule: RuleTargetAverage, Target: target, Value: int(math.Round(a.Value)), Floor: floor})
		}
	}
	for _, d := range judged {
		for _, target := range TargetKinds {
			if m, off := t.DayOff(target, d); off {
				ms = append(ms, m)
			}
		}
	}
	return ms
}

// DayOff is how far `d` is off `target` past maxOff, and whether it is, or can be known
// to be: calories either way, protein and fibre under, sugar over. A day planned only
// partly never is.
func (t Targets) DayOff(target TargetKind, d PlanDay) (Miss, bool) {
	a, floor := d.Nutrition.Of(target)
	if !a.Known || d.PartlyPlanned {
		return Miss{}, false
	}
	aim, v := float64(t.Aim(target)), math.Round(a.Value)
	lo, hi := t.Bounds(target)
	m := Miss{Rule: RuleDayOff, Target: target, On: d.On, Value: int(math.Round(math.Abs(v-aim) / aim * 100)), Floor: floor}
	switch {
	case !math.IsInf(hi, 1) && v > aim*(1+maxOff):
		return m, true
	case lo > 0 && !floor && v < aim*(1-maxOff):
		m.Under = true
		return m, true
	}
	return Miss{}, false
}

// SoftMisses are the soft rules `p` breaks beside the Targets: Portions of one Prep
// Session eaten within two days of each other, and Portions carried into the Cycle left
// without a Slot, `held` being the Portion Lots the kitchen holds without one. A Prep
// Session kept, of the Plan `p` replaces, counts its Portions eaten with those `p` puts
// in Slots again, and is back to back only where `p` puts one close to another. Those `p`
// makes with no Slot are no miss: they are LotsForAfterCycle, as are those of a kept Prep
// Session it leaves without one, held by PlannedID. Those of an earlier Cycle's Prep
// Session, held by PlannedID too, are carried into it.
func (p Plan) SoftMisses(held []PortionLot, kept Plan) []Miss {
	var ms []Miss
	for _, ps := range p.PrepSessions {
		var eats []eating
		for _, pp := range ps.Portions {
			if pp.Slot != nil {
				eats = append(eats, eating{On: pp.Slot.On, Placed: true})
			}
		}
		ms = append(ms, backToBack(ps.Name(), eats)...)
	}
	for _, ps := range kept.PrepSessions {
		var eats []eating
		for _, pp := range ps.Portions {
			if pp.Slot != nil {
				eats = append(eats, eating{On: pp.Slot.On})
			}
			for _, k := range p.UnslottedPortions {
				if pp.ID != 0 && k.PortionID == PlannedID(pp.ID) {
					eats = append(eats, eating{On: k.Slot.On, Placed: true})
				}
			}
		}
		ms = append(ms, backToBack(ps.Name(), eats)...)
	}
	var unused []Miss
	for _, lot := range held {
		if slices.ContainsFunc(kept.PrepSessions, func(ps PrepSession) bool {
			return slices.ContainsFunc(ps.Portions, func(pp PlannedPortion) bool { return pp.ID != 0 && slices.Contains(lot.IDs, PlannedID(pp.ID)) })
		}) {
			continue // Planned Portions: made this Cycle, not carried into it
		}
		left := 0
		for _, id := range lot.IDs {
			if !slices.ContainsFunc(p.UnslottedPortions, func(k UnslottedPortion) bool { return k.PortionID == id }) {
				left++
			}
		}
		if left > 0 {
			unused = append(unused, Miss{Rule: RuleUnusedPortion, Name: lot.Name, Location: lot.Location, UnusedCount: left, Held: lot.Count()})
		}
	}
	return append(ms, unused...)
}

// eating is a Portion of a Prep Session eaten On a day, Placed by the Plan judged.
type eating struct {
	On     time.Time
	Placed bool
}

// backToBack is the miss of `name` eaten as `eats` says, if two of them are eaten within
// two days of each other, one at least Placed: each day of those, in order.
func backToBack(name string, eats []eating) []Miss {
	slices.SortFunc(eats, func(a, b eating) int { return a.On.Compare(b.On) })
	var close []time.Time
	for i := 1; i < len(eats); i++ {
		a, b := eats[i-1], eats[i]
		if !a.Placed && !b.Placed || math.Round(b.On.Sub(a.On).Hours()/24) >= 2 {
			continue
		}
		for _, d := range []time.Time{a.On, b.On} {
			if len(close) == 0 || !close[len(close)-1].Equal(d) {
				close = append(close, d)
			}
		}
	}
	if len(close) == 0 {
		return nil
	}
	return []Miss{{Rule: RuleBackToBack, Name: name, Days: close}}
}

// LotsForAfterCycle are the Portions `p`'s Prep Sessions make with no Slot, to eat after
// the Cycle, those a Deviation Freed left out, as the Portion Lots the kitchen will hold
// them in: each Prep Session's UnslottedLots, alike Lots of different ones merged, in the
// order `p` first makes each.
func (p Plan) LotsForAfterCycle() []PortionLot {
	var made []PortionLot
	for _, ps := range p.PrepSessions {
		ps.Portions = slices.DeleteFunc(slices.Clone(ps.Portions), func(pp PlannedPortion) bool { return pp.Freed })
		for _, lot := range ps.UnslottedLots() {
			i := slices.IndexFunc(made, lot.alike)
			if i < 0 {
				made = append(made, lot)
				continue
			}
			made[i].IDs = append(made[i].IDs, lot.IDs...)
		}
	}
	return made
}

// PlanDays are a Plan's `days` from its `first` Slot to its `last`, beside the seven days
// before them: what earlier Plans put in Slots before `first`, `earlier`, what the Plan
// puts in its own, `planned`, and what those of `deviations` up to `last` count
// (SlotNutritionOf). A first day it fills only from lunch on is PartlyPlanned.
func PlanDays(earlier, planned []SlotNutrition, deviations []Deviation, first, last Slot) (trailing, days []PlanDay) {
	all := slices.Clone(planned)
	for _, e := range earlier {
		if e.Slot.Before(first) {
			all = append(all, e)
		}
	}
	for _, e := range SlotNutritionOf(deviations) {
		if !last.Before(e.Slot) {
			all = append(all, e)
		}
	}
	trailing = Days(all, first.On.AddDate(0, 0, -7), first.On.AddDate(0, 0, -1))
	days = Days(all, first.On, last.On)
	if first.Kind != SlotKinds[0] && len(days) > 0 {
		days[0].PartlyPlanned = true
	}
	return trailing, days
}
