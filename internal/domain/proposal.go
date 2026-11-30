package domain

import "time"

// PlanProposal is a set of changes to a Cycle's Plan from its First Slot to its last,
// made by a planning Run, that takes effect only once the User approves it.
type PlanProposal struct {
	ID int64
	// First is the Slot it replaces the Cycle's Plan from: its Plan fills no Slot
	// before it.
	First Slot
	Plan  Plan
	// Status is Pending until the User approves or rejects it, or something Replaces it.
	Status ProposalStatus
	// DecidedAt is when it stopped being Pending: zero exactly while it is. For an
	// approved one, it decides whether its freezer splits count (Delivery.SetsSplits).
	DecidedAt time.Time
	// Summary is the planner's own account of the Plan.
	Summary string
	// Targets are the User's Targets as they stood when it was planned.
	Targets Targets
	// Verdict is its own Verdict, as judged when it was submitted: never Broken, and
	// without MadeForAfter, which isn't stored.
	Verdict Verdict
}

// ProposalStatus is where a Plan Proposal is: pending until the User decides on it or
// something ends it.
type ProposalStatus string

// The statuses a Plan Proposal has, as the database checks them.
const (
	Pending  ProposalStatus = "pending"
	Approved ProposalStatus = "approved"
	Rejected ProposalStatus = "rejected"
	Replaced ProposalStatus = "replaced"
)

// LeftInPlace is what `approved`, Plan Proposals of any Cycles oldest first, leave in
// place: each replacing the Plan from its First Slot to its last (Plan.With).
func LeftInPlace(approved []PlanProposal) Plan {
	var plan Plan
	for _, p := range approved {
		plan = plan.With(p.First, p.Plan)
	}
	return plan
}

// PlanOf is `c`'s Plan by `times`, what `approved`, its own approved Plan Proposals
// oldest first, leave in place as far as `c` lasts: Until the next Cycle's Delivery
// arrives. Its freezer splits are those of the last one approved before its Delivery
// arrived, which it is put away by (Delivery.SetsSplits).
func (c Cycle) PlanOf(approved []PlanProposal, times Times) Plan {
	var plan Plan
	for _, p := range approved {
		splits := plan.FreezerSplits
		plan = plan.With(p.First, p.Plan)
		if !c.Delivery.SetsSplits(p.DecidedAt) {
			plan.FreezerSplits = splits
		}
	}
	if !c.Until.IsZero() {
		plan = plan.Until(c.Until, times)
	}
	return plan
}
