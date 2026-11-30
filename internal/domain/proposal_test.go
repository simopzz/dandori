package domain_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/simopzz/dandori/internal/domain"
)

// cooked is an approved Plan Proposal from the Slot `first`, decided at `decided`, that
// cooks chili there, its one Portion eaten at `first`, and splits `split` g of yogurt
// into the freezer.
func cooked(first domain.Slot, decided time.Time, split float64) domain.PlanProposal {
	return domain.PlanProposal{First: first, Status: domain.Approved, DecidedAt: decided, Plan: domain.Plan{
		PrepSessions:  []domain.PrepSession{{At: first, Recipe: &chili, Size: 1, Portions: []domain.PlannedPortion{eaten(new(first))}}},
		FreezerSplits: []domain.RecipeIngredient{{Ingredient: yogurt, Quantity: grams(split)}},
	}}
}

// Approved Plan Proposals, oldest first, leave in place what each plans from its first
// Slot to its last: a later one replaces what an earlier one planned between them, and
// keeps what came before and after, its freezer splits last.
func TestWhatApprovedPlanProposalsLeaveInPlace(t *testing.T) {
	earlier := cooked(slot(3, domain.Lunch), at(2, "10:00"), 100)
	for _, s := range []domain.Slot{slot(4, domain.Lunch), slot(5, domain.Dinner)} {
		earlier.Plan.PrepSessions = append(earlier.Plan.PrepSessions, cooked(s, time.Time{}, 0).Plan.PrepSessions...)
	}
	later := cooked(slot(4, domain.Lunch), at(3, "10:00"), 200)
	got := domain.LeftInPlace([]domain.PlanProposal{earlier, later})
	want := domain.Plan{
		PrepSessions:  []domain.PrepSession{earlier.Plan.PrepSessions[0], earlier.Plan.PrepSessions[2], later.Plan.PrepSessions[0]},
		FreezerSplits: later.Plan.FreezerSplits,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(domain.LeftInPlace(nil), domain.Plan{}) {
		t.Error("no approved Plan Proposal leaves a Plan in place")
	}
}

// A Cycle's Plan is what its approved Plan Proposals leave in place, as far as the Cycle
// lasts, with the freezer splits of the last one approved before its Delivery arrived:
// one approved after keeps the earlier splits.
func TestACyclesPlanIsWhatItsApprovedPlanProposalsLeaveInPlace(t *testing.T) {
	c := cycle(2, "18:00", "20:00", 10)
	first := cooked(slot(3, domain.Lunch), at(2, "10:00"), 100)
	tests := []struct {
		name   string
		later  domain.PlanProposal
		splits float64
	}{
		{"approved before the Delivery arrives, its splits count", cooked(slot(4, domain.Lunch), at(2, "19:00"), 200), 200},
		{"approved after the Delivery arrived, the earlier splits stay", cooked(slot(4, domain.Lunch), at(3, "10:00"), 200), 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := c.PlanOf([]domain.PlanProposal{first, tt.later}, domain.DefaultSlotTimes)
			want := domain.Plan{
				PrepSessions:  []domain.PrepSession{first.Plan.PrepSessions[0], tt.later.Plan.PrepSessions[0]},
				FreezerSplits: []domain.RecipeIngredient{{Ingredient: yogurt, Quantity: grams(tt.splits)}},
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
	t.Run("cut until the next Cycle's Delivery arrives", func(t *testing.T) {
		c := c
		c.Until = cycle(4, "09:00", "10:00", 12).Delivery.Arrives()
		got := c.PlanOf([]domain.PlanProposal{first, cooked(slot(4, domain.Lunch), at(2, "19:00"), 200)}, domain.DefaultSlotTimes)
		want := domain.Plan{PrepSessions: first.Plan.PrepSessions, FreezerSplits: []domain.RecipeIngredient{{Ingredient: yogurt, Quantity: grams(200)}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})
}
