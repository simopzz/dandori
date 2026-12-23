package demo

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/a-h/templ"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/story"
	"github.com/simopzz/dandori/internal/web"
)

// guideCookie is "folded" once the Visitor folded the guide: web_guide.js sets it.
const guideCookie = "guide"

const guideID = "demo-guide"

const howItsBuiltURL = "https://github.com/simopzz/dandori#how-its-built"

// cyclePath is the current Cycle's page, which `planning` serves.
const cyclePath = "/plan"

// deviationSaved is the event `planning` triggers once a Deviation is logged or removed.
const deviationSaved = "deviation-saved"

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

// guideWords show while the element `mark` is on screen in the page or its top sheet, or,
// for "", while none of the others' is.
type guideWords struct {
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
	step  guideStep
	words []guideWords
}

func guideOf(p domain.MealOutPlanning, path string, scripted bool) guide {
	text := func(ms ...web.Message) []web.Message { return ms }
	nextCycle := fmt.Sprintf("%s/cycles/%d", cyclePath, p.UpcomingCycleID)
	switch {
	case !p.Logged:
		first := guideWords{title: msgInvited, text: text(msgInvitedText), button: msgOpenCycle, href: cyclePath}
		if path == "/" {
			first = guideWords{title: msgHello, text: text(msgHelloText), button: msgStartWithFriday, href: cyclePath, offersFold: true}
		}
		return guide{sayOut, []guideWords{
			first,
			{mark: web.GuideFriday, title: msgInvited, text: text(msgPressFriday)},
			{mark: web.GuideSlot, title: msgYourFriday, text: text(msgPressSlot)},
			{mark: web.GuideMealOut, title: msgSayMealOut, text: text(msgPressMealOut)},
		}}
	case p.GoingRunID != 0:
		var says []web.Message
		if scripted {
			says = text(msgFifteenSeconds, web.ScriptStandsIn, web.PlanChecksAreReal)
		}
		return guide{watchRun, []guideWords{
			{title: msgPlanBeingMade, text: says, button: msgWatchRun, href: fmt.Sprintf("/runs/%d", p.GoingRunID)},
			{mark: web.GuideRun, title: msgPlanBeingMade, text: says},
		}}
	case p.ProposalPending:
		sendBack := text(msgSendBackText)
		if scripted {
			sendBack = append(sendBack, msgScriptReadsNoNote)
		}
		return guide{decide, []guideWords{
			{title: msgYouDecide, text: text(msgYouDecideText), button: msgSeeProposal, href: cyclePath},
			{mark: web.GuideProposal, title: msgPlanReady, text: text(msgPlanReadyText)},
			{mark: web.GuideApprove, title: msgYouDecide, text: text(msgYouDecideText)},
			{mark: web.GuideSendBack, title: msgSendBack, text: sendBack},
		}}
	case p.Decided:
		last := guideWords{title: msgStoryEnd, text: text(msgStillYours, msgSeeRecipesAndList)}
		if p.UpcomingCycleID != 0 && !p.UpcomingCycleBusy && !p.UpcomingCycleHasPlan {
			last.text = text(msgStillYours, msgNextUnplanned)
			if path != nextCycle {
				last.button, last.href = msgOpenNextCycle, nextCycle
			}
		}
		return guide{storyEnd, []guideWords{last}}
	}
	closeDay := guideWords{beside: web.GuideSlot, mark: web.GuideCloseDay, title: msgFridayIsMealOut, text: text(msgCloseDay)}
	if p.UpcomingCycleBusy {
		first := guideWords{title: msgNextFirst, text: text(msgNextFirstText)}
		if path != nextCycle {
			first.button, first.href = msgOpenNextCycle, nextCycle
		}
		return guide{askAPlan, []guideWords{first, closeDay}}
	}
	return guide{askAPlan, []guideWords{
		{title: msgCycleChanged, text: text(msgOpenAndPlanAround), button: msgOpenCycle, href: cyclePath},
		closeDay,
		{mark: web.GuidePlanAround, title: msgCycleChanged, text: text(msgPressPlanAround)},
	}}
}

// withGuide gives the page asked for, in the kitchen `ln` lends, its guide. A guide that
// fails to load is logged, and the page shows without it.
func (s server) withGuide(r *http.Request, ln loan) *http.Request {
	y, m, wednesday := story.Now(s.Clock.Now().Location()).Date()
	friday := domain.Slot{On: time.Date(y, m, wednesday+2, 0, 0, 0, 0, s.Clock.Now().Location()), Kind: domain.Dinner}
	c, err := r.Cookie(guideCookie)
	folded := err == nil && c.Value == "folded"
	strip := templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		p, err := s.app.MealOutPlanningFor(db.WithUser(ctx, s.kitchens[ln.kitchen].ID), friday)
		if err != nil {
			s.log.ErrorContext(ctx, "load the demo's guide", "err", err)
			return nil
		}
		return guideStrip(guideOf(p, r.URL.Path, web.RulesAnswer(ctx)), folded).Render(ctx, w)
	})
	return r.WithContext(web.WithGuide(r.Context(), web.Guide{MealOutSlot: friday, Strip: strip}))
}

// stepIndex is past every numbered step at the story's end.
func (g guide) stepIndex() int {
	if i := slices.IndexFunc(numberedSteps, func(n numberedStep) bool { return n.step == g.step }); i >= 0 {
		return i
	}
	return len(numberedSteps)
}
