package domain

import "time"

type PlanProposal struct {
	ID int64
	// FirstSlot is the Slot it replaces the Cycle's Plan from: its Plan fills none
	// before it.
	FirstSlot Slot
	// LastSlot is the Cycle's last as it was planned: its Plan leaves it empty when it
	// has a Deviation.
	LastSlot Slot
	Plan     Plan
	Status   PlanProposalStatus
	// DecidedAt is zero exactly while it is Pending. Of an approved one, it decides
	// whether its freezer splits count (Delivery.SetsSplits).
	DecidedAt time.Time
	// Summary is the planner's own account of the Plan.
	Summary string
	// Targets are as they stood when it was planned.
	Targets Targets
	// Verdict is as judged when it was submitted: without Violations, and without
	// LotsForAfterCycle, which isn't stored.
	Verdict PlanVerdict
}

type PlanProposalStatus string

// The database checks these.
const (
	Pending  PlanProposalStatus = "pending"
	Approved PlanProposalStatus = "approved"
	Rejected PlanProposalStatus = "rejected"
	Replaced PlanProposalStatus = "replaced"
)

// ApprovedPlan takes `approved`, of any Cycles, oldest first.
func ApprovedPlan(approved []PlanProposal) Plan {
	var plan Plan
	for _, p := range approved {
		plan = plan.With(p.FirstSlot, p.LastSlot, p.Plan)
	}
	return plan
}

// Plan is what `approved`, `c`'s own oldest first, leave in place as far as `c` lasts.
// Its freezer splits are those of the last approved before its Delivery arrived, which it
// is put away by.
func (c Cycle) Plan(approved []PlanProposal, times SlotTimesByDay) Plan {
	var plan Plan
	for _, p := range approved {
		splits := plan.FreezerSplits
		plan = plan.With(p.FirstSlot, p.LastSlot, p.Plan)
		if !c.Delivery.SetsSplits(p.DecidedAt) {
			plan.FreezerSplits = splits
		}
	}
	if !c.Until.IsZero() {
		plan = plan.Until(c.Until, times)
	}
	return plan
}
