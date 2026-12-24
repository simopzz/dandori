package web

import (
	"context"

	"github.com/a-h/templ"

	"github.com/simopzz/dandori/internal/domain"
)

// GuideMark names an element of a page that the demo's guide speaks of or tells its step
// from: web_guide.js in `demo` reads how the kitchen stands off the marks alone, so one
// stands only while what it names is so. app.css outlines what to press next.
type GuideMark string

const (
	GuideFriday GuideMark = "friday"
	// GuideFridayOut is in GuideFriday's place once that Slot is a Meal Out.
	GuideFridayOut  GuideMark = "friday-out"
	GuideSlot       GuideMark = "slot"
	GuideMealOut    GuideMark = "meal-out"
	GuideCloseDay   GuideMark = "close-day"
	GuidePlanAround GuideMark = "plan-around"
	// GuideNextFirst links the upcoming Cycle while planning it keeps the current one,
	// which has changes awaiting, from being planned.
	GuideNextFirst GuideMark = "next-first"
	GuideProgress  GuideMark = "progress"
	GuideRun       GuideMark = "run"
	GuideProposal  GuideMark = "proposal"
	GuideApprove   GuideMark = "approve"
	GuideSendBack  GuideMark = "send-back"
	// GuideNextCycle links the upcoming Cycle while it has no Plan.
	GuideNextCycle GuideMark = "next-cycle"
)

// Guide is what the demo adds to each page of a lent kitchen.
type Guide struct {
	// MealOutSlot is the Slot whose Meal Out the guide's story starts from.
	MealOutSlot domain.Slot
	Strip       templ.Component
	// CountMilestone counts the kitchen's first time at a milestone alone.
	CountMilestone func(DemoMilestone)
}

type DemoMilestone string

const (
	DemoKitchenLent     DemoMilestone = "kitchen_lent"
	DemoMealOutLogged   DemoMilestone = "meal_out_logged"
	DemoRunStarted      DemoMilestone = "run_started"
	DemoProposalDecided DemoMilestone = "proposal_decided"
)

// CountDemoMilestone does nothing outside the demo.
func CountDemoMilestone(ctx context.Context, m DemoMilestone) {
	if g, ok := guideOf(ctx); ok {
		g.CountMilestone(m)
	}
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
