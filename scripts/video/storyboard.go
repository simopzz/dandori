package main

import (
	"time"
)

type shot struct {
	// at is "" for the time of the shot before.
	at string
	// timeLabel is "" for the day and hour of the clock.
	timeLabel string
	caption   string
	film      func(c *camera)
}

const (
	openStepsButton   = ".hero a.btn"
	openSheet         = "dialog[open]"
	cycleTab          = `nav a[href="/plan"]:visible`
	fridayLink        = `#plan-grid a[href*="day=2026-11-27"]:visible`
	fridayDinnerLink  = `#plan-day a[href="/plan/slots/2026-11-27/dinner/deviation"]`
	mealOutButton     = "#log-meal-out button"
	approveButton     = "#approve button"
	conversationHeads = ".conversation-heads"
	planProposal      = "#plan-proposal"
	checkedLine       = `:text("keeps every hard rule, and misses")`
	lasagneCell       = `#plan-grid :text("Lasagne"):visible`
	thawedPortion     = "#today-plan .row:has(.slot-thaw) .row-meta > span"

	// readingTime is how long what a caption is about stays once nothing moves.
	readingTime = 2500 * time.Millisecond

	closingCaption      = "Try it yourself: dandori.simopzz.com"
	closingCardDuration = 3 * time.Second
)

var storyboard = []shot{
	{
		at: "2026-11-25T18:00", caption: "Dandori plans your meals and tells you when to start cooking.",
		film: func(c *camera) {
			// Else the Meal Out's Notice says that it replaced the upcoming Cycle's Plan
			// Proposal, which the video doesn't tell of.
			c.open("/plan")
			c.clickOffCamera(`a:has-text("Upcoming Cycle")`)
			c.clickOffCamera(`button:text-is("Reject…")`)
			c.clickOffCamera("#reject [type=submit]")
			c.waitUntilGone(approveButton)
			c.open("/")
			c.hold(1500*time.Millisecond, "Prep Session", "6:55", "Salmon with potatoes and peas")
			c.press(openStepsButton)
			c.hold(readingTime, "Salmon with potatoes and peas", "Ingredients", "Steps")
		},
	},
	{
		caption: "Friday: friends invite you out. Tell Dandori.",
		film: func(c *camera) {
			c.press(openSheet + ` :text-is("Close")`)
			c.press(cycleTab)
			c.hold(700*time.Millisecond, "Delivered on", "Fri")
			c.press(fridayLink)
			c.hold(1200*time.Millisecond, "Friday, November 27")
			c.press(fridayDinnerLink)
			c.hold(1500*time.Millisecond, "Dinner on Friday, November 27", "Log a Meal Out")
			c.press(mealOutButton)
			c.hold(readingTime, "Friday, November 27", "Meal Out", "Dinner", "Meal Out logged for dinner on Fri, Nov 27. Undo")
		},
	},
	{
		caption: "The AI model drafts a new plan. Dandori's own code checks it.",
		film: func(c *camera) {
			c.press(openSheet + ` :text-is("Close")`)
			c.press("#plan-around-it button")
			c.filmUntilShown(conversationHeads, 1500*time.Millisecond, time.Second,
				"Lasagne from the freezer goes to Thursday's lunch.", "Check this draft Plan", "keeps every hard rule", "The model is working")
			c.closeUpOn(checkedLine)
			c.hold(readingTime, "Checked", "keeps every hard rule")
		},
	},
	{
		timeLabel: "A little later", caption: "Nothing changes until you approve it.",
		film: func(c *camera) {
			c.open("/plan")
			c.reloadUntilPlanProposal()
			c.hold(500*time.Millisecond, "Plan Proposal")
			c.closeUpOn(planProposal)
			c.hold(readingTime, "Plan Proposal", "Changes from the Plan", "Approve")
			c.press(approveButton)
			c.waitUntilGone(approveButton)
			c.pullBack()
			c.pointAt(lasagneCell)
			c.hold(readingTime, "Cycle", "Ask for changes…", "Lunch", "Lasagne")
		},
	},
	{
		at: "2026-11-25T18:55", caption: "It even reminds you to defrost Thursday's lunch.",
		film: func(c *camera) {
			c.open("/")
			c.hold(700*time.Millisecond, "Salmon with potatoes and peas")
			c.scrollTo(thawedPortion, 0.5)
			c.closeUpOn(thawedPortion)
			c.pointAt(thawedPortion)
			c.hold(readingTime, "Out of the freezer tonight", "Lasagne, for lunch tomorrow")
		},
	},
	{
		at: "2026-11-26T12:30", caption: "Thursday's lunch is ready.",
		film: func(c *camera) {
			c.open("/")
			c.hold(readingTime, "Now · lunch", "Lasagne", "already in the kitchen")
		},
	},
}
