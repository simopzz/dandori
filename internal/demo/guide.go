package demo

import (
	"context"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/a-h/templ"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/story"
	"github.com/simopzz/dandori/internal/web"
)

// web_guide.js sets both: guideFoldCookie is "folded" once the Visitor folded the guide,
// guideStepCookie the guideStep they have reached.
const (
	guideFoldCookie = "guide"
	guideStepCookie = "guide-step"
)

const guideID = "demo-guide"

const howItsBuiltURL = "https://github.com/simopzz/dandori#how-its-built"

// cyclePath is the current Cycle's page, which `planning` serves.
const cyclePath = "/plan"

type guideStep string

const (
	sayOut   guideStep = "out"
	askAPlan guideStep = "ask"
	watchRun guideStep = "watch"
	decide   guideStep = "decide"
	storyEnd guideStep = "done"
)

type numberedStep struct {
	step guideStep
	name web.Message
}

var numberedSteps = []numberedStep{{sayOut, msgSayOut}, {askAPlan, msgAskAPlan}, {watchRun, msgWatchRun}, {decide, msgDecide}}

// guideWords show at their `step` while the element `mark` is on screen in the page or
// its top sheet, or, for "", while none of the step's others' is.
type guideWords struct {
	step guideStep
	// beside, unless "", is a mark that must be on screen too.
	beside     web.GuideMark
	mark       web.GuideMark
	title      web.Message
	text       []web.Message
	button     web.Message
	href       string
	offersFold bool
}

type guide struct {
	step guideStep
	// words are every step's, as web_guide.js moves the step on without asking
	// the server.
	words []guideWords
}

func wordsOn(path string, scripted bool) []guideWords {
	text := func(ms ...web.Message) []web.Message { return ms }
	first := guideWords{step: sayOut, title: msgInvited, text: text(msgInvitedText), button: msgOpenCycle, href: cyclePath}
	if path == "/" {
		first = guideWords{step: sayOut, title: msgHello, text: text(msgHelloText), button: msgStartWithFriday, href: cyclePath, offersFold: true}
	}
	var going []web.Message
	sendBack := text(msgSendBackText)
	if scripted {
		going = text(msgFifteenSeconds, web.ScriptStandsIn, web.PlanChecksAreReal)
		sendBack = append(sendBack, msgScriptReadsNoNote)
	}
	return []guideWords{
		first,
		{step: sayOut, mark: web.GuideFriday, title: msgInvited, text: text(msgPressFriday)},
		{step: sayOut, mark: web.GuideSlot, title: msgYourFriday, text: text(msgPressSlot)},
		{step: sayOut, mark: web.GuideMealOut, title: msgSayMealOut, text: text(msgPressMealOut)},

		{step: askAPlan, title: msgCycleChanged, text: text(msgOpenAndPlanAround), button: msgOpenCycle, href: cyclePath},
		{step: askAPlan, mark: web.GuideNextFirst, title: msgNextFirst, text: text(msgNextFirstText)},
		{step: askAPlan, beside: web.GuideSlot, mark: web.GuideCloseDay, title: msgFridayIsMealOut, text: text(msgCloseDay)},
		{step: askAPlan, mark: web.GuidePlanAround, title: msgCycleChanged, text: text(msgPressPlanAround)},

		{step: watchRun, title: msgPlanBeingMade, text: going, button: msgOpenCycle, href: cyclePath},
		{step: watchRun, mark: web.GuideProgress, title: msgPlanBeingMade, text: going},
		{step: watchRun, mark: web.GuideRun, title: msgPlanBeingMade, text: going},

		{step: decide, title: msgYouDecide, text: text(msgYouDecideText), button: msgSeeProposal, href: cyclePath},
		{step: decide, mark: web.GuideProposal, title: msgPlanReady, text: text(msgPlanReadyText)},
		{step: decide, mark: web.GuideApprove, title: msgYouDecide, text: text(msgYouDecideText)},
		{step: decide, mark: web.GuideSendBack, title: msgSendBack, text: sendBack},

		{step: storyEnd, title: msgStoryEnd, text: text(msgStillYours, msgSeeRecipesAndList)},
		{step: storyEnd, mark: web.GuideNextCycle, title: msgStoryEnd, text: text(msgStillYours, msgNextUnplanned)},
	}
}

// withGuide gives the page asked for in a lent kitchen its guide.
func (d *Demo) withGuide(r *http.Request) *http.Request {
	zone := d.Clock.Now().Location()
	y, m, wednesday := story.Now(zone).Date()
	friday := domain.Slot{On: time.Date(y, m, wednesday+2, 0, 0, 0, 0, zone), Kind: domain.Dinner}
	fold, err := r.Cookie(guideFoldCookie)
	folded := err == nil && fold.Value == "folded"
	strip := templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		return guideStrip(guide{stepReached(r), wordsOn(r.URL.Path, web.RulesAnswer(ctx))}, folded).Render(ctx, w)
	})
	return r.WithContext(web.WithGuide(r.Context(), web.Guide{MealOutSlot: friday, Strip: strip}))
}

// stepReached is the first for a cookie missing or naming no step.
func stepReached(r *http.Request) guideStep {
	c, err := r.Cookie(guideStepCookie)
	if err != nil {
		return sayOut
	}
	for _, step := range []guideStep{askAPlan, watchRun, decide, storyEnd} {
		if c.Value == string(step) {
			return step
		}
	}
	return sayOut
}

// stepIndex is past every numbered step at the story's end.
func (g guide) stepIndex() int {
	if i := slices.IndexFunc(numberedSteps, func(n numberedStep) bool { return n.step == g.step }); i >= 0 {
		return i
	}
	return len(numberedSteps)
}
