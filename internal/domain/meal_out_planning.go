package domain

// MealOutPlanning is how far planning around a Slot's Meal Out has got.
type MealOutPlanning struct {
	Logged bool
	// GoingRunID is the planning Run going for the Slot's Cycle, 0 for none.
	GoingRunID      int64
	ProposalPending bool
	// Decided is whether the Meal Out awaits no Plan Proposal, or the User rejected the
	// Cycle's latest.
	Decided bool
	// UpcomingID is the upcoming Cycle, 0 for none. UpcomingBusy is whether it is being
	// planned or has a Plan Proposal pending, which keeps the Slot's from being planned.
	UpcomingID                    int64
	UpcomingBusy, UpcomingHasPlan bool
}
