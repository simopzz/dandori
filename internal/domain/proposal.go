package domain

import "time"

// PlanProposal is a set of changes to a Cycle's Plan from its FirstSlot to its last, made
// by a planning Run, that takes effect only once the User approves it.
type PlanProposal struct {
	ID int64
	// FirstSlot is the Slot it replaces the Cycle's Plan from: its Plan fills no Slot
	// before it.
	FirstSlot Slot
	// LastSlot is the Slot it replaces the Cycle's Plan to, the Cycle's last as it was
	// planned: its Plan leaves it empty when it has a Deviation.
	LastSlot Slot
	Plan     Plan
	// Status is Pending until the User approves or rejects it, or something Replaces it.
	Status PlanProposalStatus
	// DecidedAt is when it stopped being Pending: zero exactly while it is. For an
	// approved one, it decides whether its freezer splits count (Delivery.SetsSplits).
	DecidedAt time.Time
	// Summary is the planner's own account of the Plan.
	Summary string
	// Targets are the User's Targets as they stood when it was planned.
	Targets Targets
	// Verdict is its own Plan Verdict, as judged when it was submitted: without
	// Violations, and without LotsForAfterCycle, which isn't stored.
	Verdict PlanVerdict
}

// PlanProposalStatus is where a Plan Proposal is: pending until the User decides on it or
// something ends it.
type PlanProposalStatus string

// The statuses a Plan Proposal has, as the database checks them.
const (
	Pending  PlanProposalStatus = "pending"
	Approved PlanProposalStatus = "approved"
	Rejected PlanProposalStatus = "rejected"
	Replaced PlanProposalStatus = "replaced"
)

// ApprovedPlan is what `approved`, Plan Proposals of any Cycles oldest first, leave in
// place: each replacing the Plan from its FirstSlot to its LastSlot (Plan.With).
func ApprovedPlan(approved []PlanProposal) Plan {
	var plan Plan
	for _, p := range approved {
		plan = plan.With(p.FirstSlot, p.LastSlot, p.Plan)
	}
	return plan
}

// Plan is `c`'s Plan by `times`, what `approved`, its own approved Plan Proposals oldest
// first, leave in place as far as `c` lasts: Until the next Cycle's Delivery arrives. Its
// freezer splits are those of the last one approved before its Delivery arrived, which it
// is put away by (Delivery.SetsSplits).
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
