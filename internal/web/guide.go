package web

import (
	"context"

	"github.com/a-h/templ"

	"github.com/simopzz/dandori/internal/domain"
)

// GuideMark names an element of a page that the demo's guide speaks of. The mark is there
// at every step of the guide: app.css outlines it only at the step it is to press next.
type GuideMark string

const (
	GuideFriday     GuideMark = "friday"
	GuideSlot       GuideMark = "slot"
	GuideMealOut    GuideMark = "meal-out"
	GuideCloseDay   GuideMark = "close-day"
	GuidePlanAround GuideMark = "plan-around"
	GuideRun        GuideMark = "run"
	GuideProposal   GuideMark = "proposal"
	GuideApprove    GuideMark = "approve"
	GuideSendBack   GuideMark = "send-back"
)

// Guide is what the demo adds to each page of a lent kitchen.
type Guide struct {
	// MealOutSlot is the Slot whose Meal Out the guide's story starts from.
	MealOutSlot domain.Slot
	Strip       templ.Component
}

type guideKey struct{}

func WithGuide(ctx context.Context, g Guide) context.Context {
	return context.WithValue(ctx, guideKey{}, g)
}

func guideOf(ctx context.Context) (Guide, bool) {
	g, ok := ctx.Value(guideKey{}).(Guide)
	return g, ok
}

// GuideMarked adds `mark`, unless "", to `attrs` where there is a guide.
func GuideMarked(ctx context.Context, mark GuideMark, attrs templ.Attributes) templ.Attributes {
	if _, ok := guideOf(ctx); !ok || mark == "" {
		return attrs
	}
	marked := templ.Attributes{"data-guide": string(mark)}
	for name, value := range attrs {
		marked[name] = value
	}
	return marked
}

// GuideMarkedForSlot is GuideMarked on the guide's Meal Out Slot alone.
func GuideMarkedForSlot(ctx context.Context, slot domain.Slot, mark GuideMark, attrs templ.Attributes) templ.Attributes {
	if g, ok := guideOf(ctx); !ok || !g.MealOutSlot.Equal(slot) {
		return attrs
	}
	return GuideMarked(ctx, mark, attrs)
}
