package main

import (
	"time"
)

type shot struct {
	// offCameraSteps is nil unless the User does something before the clock moves
	// to `at`.
	offCameraSteps func(c *camera)
	// at is "" for the time of the shot before.
	at string
	// timeLabel is "" for the day and hour of the clock.
	timeLabel string
	caption   string
	length    time.Duration
	// film is nil for the closing card. Its steps make up `length`.
	film func(c *camera)
}

const (
	fridaySheetPath      = "/plan?day=2026-11-27"
	fridayDinnerLink     = `#plan-day a[href="/plan/slots/2026-11-27/dinner/deviation"]`
	approveButton        = "#approve button"
	conversationSelector = ".conversation-heads"
	thawRow              = "#today-plan .row:has(.slot-thaw)"
)

var storyboard = []shot{
	{
		at: "2026-11-25T12:30", caption: "Dandori tells you what to eat, and when to start cooking.", length: 5 * time.Second,
		film: func(c *camera) {
			c.open("/")
			c.hold(5*time.Second, "Now · lunch", "12:30 pm", "Red lentil soup", "Snack", "start at 4:28 pm")
		},
	},
	{
		at: "2026-11-25T15:00", caption: "It assumes the day went to plan. Nothing to log.", length: 5 * time.Second,
		film: func(c *camera) {
			c.open("/")
			c.hold(5*time.Second, "Porridge with apple", "Breakfast", "assumed", "Red lentil soup", "Lunch", "assumed")
		},
	},
	{
		caption: "Eating out on Friday? Say so.", length: 5 * time.Second,
		film: func(c *camera) {
			c.open(fridaySheetPath)
			c.click(fridayDinnerLink)
			c.tap("#log-meal-out button", 2*time.Second, "Dinner on Friday, November 27", "Log a Meal Out")
			c.hold(3*time.Second, "Friday, November 27", "Meal Out", "Dinner", "Meal Out logged for dinner on Fri, Nov 27.")
		},
	},
	{
		caption: "The AI model drafts a new plan. Dandori's own code checks it.", length: 6 * time.Second,
		film: func(c *camera) {
			c.open("/plan")
			c.click("#plan-around-it button")
			c.filmUntilShown(conversationSelector, 2500*time.Millisecond, 3500*time.Millisecond,
				"Lasagne from the freezer goes to Thursday's lunch.", "Check this draft Plan", "keeps every hard rule", "The model is working")
		},
	},
	{
		timeLabel: "A little later", caption: "Nothing changes until you approve it.", length: 6 * time.Second,
		film: func(c *camera) {
			c.open("/plan")
			c.reloadUntilPlanProposal()
			c.tap(approveButton, 4*time.Second, "Plan Proposal", "Changes from the Plan: Thu, Nov 26 – Sat, Nov 28", "Approve")
			c.waitUntilGone(approveButton)
			c.hold(2*time.Second, "Cycle", "Ask for changes…", "Lunch", "Lasagne")
		},
	},
	{
		at: "2026-11-25T18:55", caption: "Tonight: cook the salmon, take out the lasagne.", length: 5 * time.Second,
		film: func(c *camera) {
			c.open("/")
			c.hold(1500*time.Millisecond, "preparing for 7:30 pm", "Salmon with potatoes and peas")
			c.scrollTo(thawRow, 0.5)
			c.hold(2700*time.Millisecond, "Out of the freezer tonight", "Lasagne, for lunch tomorrow")
		},
	},
	{
		// Friday's Meal Out sent the upcoming Cycle back to be planned, and Sunday's shot
		// needs its Plan.
		offCameraSteps: func(c *camera) {
			c.moveClock("2026-11-26T09:00")
			c.open("/plan")
			c.click(`a:has-text("Upcoming Cycle")`)
			c.click(`a:text-is("Plan the Cycle")`)
			c.click("#plan-cycle [type=submit]")
			c.click(`a:text-is("Open the Cycle")`)
			c.reloadUntilPlanProposal()
			c.click(approveButton)
			c.waitUntilGone(approveButton)
		},
		at: "2026-11-26T12:30", caption: "Thursday's lunch is ready.", length: 4 * time.Second,
		film: func(c *camera) {
			c.open("/")
			c.hold(4*time.Second, "Now · lunch", "Lasagne", "already in the kitchen")
		},
	},
	{
		at: "2026-11-27T19:30", caption: "Friday, you're out.", length: 3 * time.Second,
		film: func(c *camera) {
			c.open("/")
			c.hold(3*time.Second, "Now · dinner", "Meal Out")
		},
	},
	{
		at: "2026-11-28T19:00", caption: "Friday's chilli is Saturday's dinner.", length: 4 * time.Second,
		film: func(c *camera) {
			c.open("/")
			c.hold(4*time.Second, "preparing for 7:30 pm", "Turkey chilli", "Dinner")
		},
	},
	{
		at: "2026-11-29T12:05", caption: "Sunday: one grocery run for the week.", length: 5 * time.Second,
		film: func(c *camera) {
			c.open("/")
			c.hold(1200*time.Millisecond, "Chicken with rice and courgette")
			c.scrollTo("#put-away", 0.12)
			c.hold(3*time.Second, "Put the Delivery away", "almonds", "apple", "banana")
		},
	},
	{
		at: "2026-11-30T07:30", caption: "Monday's lunch is already made.", length: 4 * time.Second,
		film: func(c *camera) {
			c.open("/")
			c.hold(4*time.Second, "12:30 pm", "Chicken with rice and courgette", "Lunch", "from Sun, Nov 29, in the fridge")
		},
	},
	{caption: "Try the demo: dandori.simopzz.com", length: 3 * time.Second},
}
