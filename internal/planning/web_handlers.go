package planning

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/a-h/templ"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/kitchen"
	"github.com/simopzz/dandori/internal/recipes"
	"github.com/simopzz/dandori/internal/runs"
	"github.com/simopzz/dandori/internal/web"
)

// Why the app refuses opening, planning or deciding on a Cycle.
const (
	refusedCycle     httpx.Refusal = "Cycle refused"
	refusedUpcoming  httpx.Refusal = "a Cycle is already upcoming"
	refusedTargets   httpx.Refusal = "the Targets aren't set"
	refusedBusy      httpx.Refusal = "another planning Run is going or a Plan Proposal is pending"
	refusedPast      httpx.Refusal = "the Plan Proposal's first Slot has passed"
	refusedPlanned   httpx.Refusal = "the Cycle already has a Plan"
	refusedNoneLeft  httpx.Refusal = "no Slot of the Cycle is left to plan"
	refusedClash     httpx.Refusal = "a Recipe Draft clashes with the Recipe Library"
	refusedNoNote    httpx.Refusal = "asking for changes needs a Planning Note"
	refusedNoPlan    httpx.Refusal = "the Cycle has no Plan"
	refusedPending   httpx.Refusal = "a Plan Proposal of the Cycle is pending"
	refusedGoing     httpx.Refusal = "a planning Run of the Cycle is going"
	refusedOrdered   httpx.Refusal = "the Delivery is marked ordered"
	refusedArrived   httpx.Refusal = "the Delivery has arrived"
	refusedMealOut   httpx.Refusal = "Meal Out refused"
	refusedTooOld    httpx.Refusal = "the Slot is too old"
	refusedAhead     httpx.Refusal = "the Deviation was logged ahead, and its Slot has passed"
	refusedChanged   httpx.Refusal = "the Deviation was changed or removed since"
	refusedOutside   httpx.Refusal = "the Slot is in no open Cycle"
	refusedSwap      httpx.Refusal = "swap refused"
	refusedSwapAhead httpx.Refusal = "a swap is logged only once its Slot has passed"
)

// cycleFields are the fields of opening a Cycle, in the form's order.
var cycleFields = []string{domain.CycleDelivery, domain.CycleFrom, domain.CycleTo, domain.CycleEnds}

// Handlers serve the Cycle page, opening a Cycle, dropping it, and the Kitchen Check that
// starts planning it.
type Handlers struct {
	Service *Service
	Kitchen *kitchen.Service
	Clock   clock.Clock
	Log     *slog.Logger
}

// RunPage is what the Runs pages tell of a planning Run: a succeeded one left a Plan
// Proposal, which the Cycle page shows.
func (h Handlers) RunPage() runs.KindPage {
	return runs.KindPage{
		Kind:      planningKind,
		Tab:       web.PlanTab,
		About:     h.about,
		Name:      msgPlanningKind,
		Opening:   msgPlanningOpening,
		Describe:  h.describeRuns,
		Tools:     runTools,
		ResultURL: h.resultURL,
		Reasons:   planningReasons,
	}
}

// UpToNow brings the signed-in User's kitchen up to now, Deliveries arrived included,
// then serves `next`, so a page is never wrong because the scheduler was late.
func (h Handlers) UpToNow(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h.Service.BringUpToNow(r.Context(), h.Clock.Now()); err != nil {
			httpx.ServerError(w, r, h.Log, "bring the kitchen up to now", err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// resultURL is the Cycle page of the Cycle the planning Run `runID` planned, or the Cycle
// page once that Cycle has closed or been dropped.
func (h Handlers) resultURL(ctx context.Context, runID int64) (string, error) {
	c, _, err := h.Service.CycleOfRun(ctx, runID, h.Clock.Now())
	if errors.Is(err, ErrNoCycle) {
		return "/plan", nil
	}
	return string(cycleURL(c.ID)), err
}

// about is what a planning Run's page tells of its Cycle, while it is open: its name with
// a link back, after a failure, if the Run is the Cycle's latest, Plan again, and the
// Deviation that cancelled it or replaced its Plan Proposal, if one did. Once the Cycle
// has closed or been dropped, it is only what ended either.
func (h Handlers) about(ctx context.Context, run runs.Run) (templ.Component, error) {
	var why endCause
	if run.CancelledBy != nil {
		if err := json.Unmarshal(run.CancelledBy, &why); err != nil {
			return nil, err
		}
	}
	var replacedBy *deviationCause
	if run.Status == runs.Succeeded {
		outputs, err := h.Service.RunOutputsOf(ctx, []int64{run.ID}, h.Clock.Now().Location())
		if err != nil {
			return nil, err
		}
		for _, o := range outputs {
			replacedBy = o.replacedBy
		}
	}
	ended := runEnded(why, replacedBy)
	c, latest, err := h.Service.CycleOfRun(ctx, run.ID, h.Clock.Now())
	if errors.Is(err, ErrNoCycle) {
		return ended, nil
	}
	return runAbout(c, run.Status == runs.Failed && latest, ended), err
}

// Show is the Cycle page: the current Cycle, or the upcoming one when none is, with how
// planning it stands, or that there's none.
func (h Handlers) Show(w http.ResponseWriter, r *http.Request) {
	h.cycle(w, r, http.StatusOK, 0, nil)
}

// ShowCycle is the Cycle page of the Cycle in the path, while it is upcoming or current;
// once it has closed, or been dropped, it redirects to the Cycle page.
func (h Handlers) ShowCycle(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	h.cycle(w, r, http.StatusOK, id, nil)
}

// cycle answers with the Cycle page of the Cycle `id`, the current one, or the upcoming
// one when none is, for 0, with `status`, saying why a decision or planning was refused,
// if it was, with any Planning Note posted still typed. A Cycle `id` neither upcoming nor
// current redirects a GET to the Cycle page, and shows that page otherwise. With both a
// current and an upcoming Cycle, it links the two.
func (h Handlers) cycle(w http.ResponseWriter, r *http.Request, status int, id int64, refusal error) {
	ctx, now := r.Context(), h.Clock.Now()
	current, upcoming, err := h.Service.OpenCycles(ctx, now)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the User's Cycles", err)
		return
	}
	v := cycleView{Cycle: cmp.Or(current, upcoming), Refusal: refusal, Note: r.PostFormValue("note"), now: now}
	if day, err := time.ParseInLocation(time.DateOnly, r.URL.Query().Get("day"), now.Location()); err == nil {
		v.Day, v.DayAsked = day, true
	}
	switch {
	case id == 0:
	case current != nil && current.ID == id:
		v.Cycle = current
	case upcoming != nil && upcoming.ID == id:
		v.Cycle = upcoming
	case r.Method == http.MethodGet:
		http.Redirect(w, r, "/plan", http.StatusSeeOther)
		return
	}
	if v.Cycle != nil {
		if v.Planning, err = h.Service.PlanningOf(ctx, *v.Cycle, now); err != nil {
			httpx.ServerError(w, r, h.Log, "load how planning the Cycle stands", err)
			return
		}
		if v.Planning.FailedRun != nil {
			v.Failure = h.RunPage().Failure(ctx, *v.Planning.FailedRun)
		}
	}
	if current != nil && upcoming != nil {
		v.Links = &cycleLinks{Current: *current, Upcoming: *upcoming, Planning: v.Planning}
		if !v.upcoming() {
			if v.Links.Planning, err = h.Service.PlanningOf(ctx, *upcoming, now); err != nil {
				httpx.ServerError(w, r, h.Log, "load how planning the upcoming Cycle stands", err)
				return
			}
		}
	}
	httpx.Render(w, r, h.Log, status, cyclePage(now, v))
}

// Approve approves the Plan Proposal in the path, landing on the Cycle page and its Plan,
// or answers with the Cycle page saying why it can't be.
func (h Handlers) Approve(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	cycleID, err := h.Service.CycleOfProposal(r.Context(), id)
	if err == nil {
		err = h.Service.Approve(r.Context(), id, h.Clock.Now())
	}
	if err != nil {
		h.refused(w, r, cycleID, "approve a Plan Proposal", err)
		return
	}
	web.Answer{Notice: web.T(r.Context(), msgApproved), RedirectTo: string(cycleURL(cycleID))}.Write(w, r, h.Log)
}

// Reject rejects the Plan Proposal in the path: with a Planning Note it lands on the
// planning Run it starts, without one on the Cycle page. It answers with the Cycle page
// saying why it can't.
func (h Handlers) Reject(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	cycleID, err := h.Service.CycleOfProposal(r.Context(), id)
	var runID int64
	if err == nil {
		runID, err = h.Service.Reject(r.Context(), id, r.PostFormValue("note"), h.Clock.Now())
	}
	switch {
	case err != nil:
		h.refused(w, r, cycleID, "reject a Plan Proposal", err)
	case runID != 0:
		web.Answer{RedirectTo: fmt.Sprintf("/runs/%d", runID)}.Write(w, r, h.Log)
	default:
		web.Answer{Notice: web.T(r.Context(), msgRejected), RedirectTo: string(cycleURL(cycleID))}.Write(w, r, h.Log)
	}
}

// PlanAgain starts another planning Run of the Cycle in the path, told the Planning Note
// posted, if any, landing on it, or answers with the Cycle page saying why it can't.
func (h Handlers) PlanAgain(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	runID, err := h.Service.PlanAgain(r.Context(), id, r.PostFormValue("note"), h.Clock.Now())
	if err != nil {
		h.refused(w, r, id, "plan a Cycle again", err)
		return
	}
	web.Answer{RedirectTo: fmt.Sprintf("/runs/%d", runID)}.Write(w, r, h.Log)
}

// AskForChanges starts a planning Run of the Cycle in the path, told the Planning Note
// posted, landing on it, or answers with the Cycle page saying why it can't: a note left
// empty on its field, unless reported changes await a Plan Proposal.
func (h Handlers) AskForChanges(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	runID, err := h.Service.AskForChanges(r.Context(), id, r.PostFormValue("note"), h.Clock.Now())
	switch {
	case errors.Is(err, ErrNoNote):
		httpx.Refused(r, refusedNoNote, map[string]string{"note": web.T(r.Context(), msgNoNote)})
		h.cycle(w, r, http.StatusUnprocessableEntity, id, err)
	case err != nil:
		h.refused(w, r, id, "ask for changes to a Plan", err)
	default:
		web.Answer{RedirectTo: fmt.Sprintf("/runs/%d", runID)}.Write(w, r, h.Log)
	}
}

// refused answers a decision or a replan of the Cycle `id` that failed with `err`, doing
// `what`: unknown when there's nothing to decide or plan, the Cycle's page saying why
// when a rule refused it.
func (h Handlers) refused(w http.ResponseWriter, r *http.Request, id int64, what string, err error) {
	var refusal httpx.Refusal
	switch {
	case errors.Is(err, ErrNoProposal), errors.Is(err, ErrNoCycle), errors.Is(err, ErrNotToPlanAgain), errors.Is(err, ErrNoPlan):
		http.NotFound(w, r)
		return
	case errors.Is(err, ErrStartsInThePast):
		refusal = refusedPast
	case errors.Is(err, ErrBusy):
		refusal = refusedBusy
	case errors.Is(err, ErrPlanned):
		refusal = refusedPlanned
	case errors.Is(err, ErrNothingLeft):
		refusal = refusedNoneLeft
	case clashed(err):
		refusal = refusedClash
	default:
		httpx.ServerError(w, r, h.Log, what, err)
		return
	}
	httpx.Refused(r, refusal, nil)
	h.cycle(w, r, http.StatusUnprocessableEntity, id, err)
}

// ShowRecipeDraft is the pending Plan Proposal's Recipe Draft in the path, as a page.
func (h Handlers) ShowRecipeDraft(w http.ResponseWriter, r *http.Request) { h.showDraft(w, r, false) }

// ShowRecipeDraftSheet is ShowRecipeDraft as the body of the sheet over the Cycle page.
func (h Handlers) ShowRecipeDraftSheet(w http.ResponseWriter, r *http.Request) {
	h.showDraft(w, r, true)
}

// showDraft answers with the Recipe Draft in the path: as its sheet's body when `sheet`,
// else as a page. One the User's pending Plan Proposal doesn't prepare is unknown.
func (h Handlers) showDraft(w http.ResponseWriter, r *http.Request, sheet bool) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	rec, cycleID, err := h.Service.RecipeDraft(r.Context(), id)
	if errors.Is(err, ErrNoProposal) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load a Recipe Draft", err)
		return
	}
	if sheet {
		httpx.Render(w, r, h.Log, http.StatusOK, recipes.ProposalRecipeDraftDetails(rec))
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, draftPage(h.Clock.Now(), rec, cycleID))
}

// ShowKitchenCheck is the Kitchen Check before planning the Cycle in the path.
func (h Handlers) ShowKitchenCheck(w http.ResponseWriter, r *http.Request) {
	h.kitchenCheck(w, r, http.StatusOK, nil)
}

// kitchenCheck answers with the Kitchen Check of the Cycle in the path, with `status`,
// saying why planning is refused, if it is. A Cycle neither upcoming nor current
// is unknown.
func (h Handlers) kitchenCheck(w http.ResponseWriter, r *http.Request, status int, refusal error) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	ctx, now := r.Context(), h.Clock.Now()
	c, err := h.Service.FindOpen(ctx, id, now)
	if errors.Is(err, ErrNoCycle) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the Cycle to plan", err)
		return
	}
	contents, err := h.Kitchen.Searched(ctx, now, "")
	if err != nil {
		httpx.ServerError(w, r, h.Log, "add up the Kitchen Ledger", err)
		return
	}
	httpx.Render(w, r, h.Log, status, kitchenCheckPage(now, c, contents, refusal))
}

// ConfirmKitchenCheck confirms the Kitchen Check of the Cycle in the path and starts its
// planning Run, landing on the Run's page and its live Trace, or answers with the Kitchen
// Check saying why it can't.
func (h Handlers) ConfirmKitchenCheck(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	runID, err := h.Service.StartPlanning(r.Context(), id, h.Clock.Now())
	switch {
	case errors.Is(err, ErrBusy):
		httpx.Refused(r, refusedBusy, nil)
		h.kitchenCheck(w, r, http.StatusUnprocessableEntity, err)
	case err != nil:
		h.refused(w, r, id, "start planning the Cycle", err)
	default:
		web.Answer{RedirectTo: fmt.Sprintf("/runs/%d", runID)}.Write(w, r, h.Log)
	}
}

// ShowOpen is the form opening a Cycle, saying first why it would be refused, if it
// would be.
func (h Handlers) ShowOpen(w http.ResponseWriter, r *http.Request) {
	now := h.Clock.Now()
	refusal := h.Service.RefusalToOpen(r.Context(), now)
	if refusal != nil && !errors.Is(refusal, ErrUpcoming) && !errors.Is(refusal, ErrNoTargets) {
		httpx.ServerError(w, r, h.Log, "check the User can open a Cycle", refusal)
		return
	}
	form := OpenForm{Refusal: refusal}
	if err := h.linkUpcoming(r.Context(), now, &form); err != nil {
		httpx.ServerError(w, r, h.Log, "load the upcoming Cycle", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, openPage(now, form))
}

// linkUpcoming gives `f` the upcoming Cycle at `now`, while it refuses opening for it.
func (h Handlers) linkUpcoming(ctx context.Context, now time.Time, f *OpenForm) (err error) {
	if errors.Is(f.Refusal, ErrUpcoming) {
		_, f.Upcoming, err = h.Service.OpenCycles(ctx, now)
	}
	return err
}

// Open opens the Cycle posted, landing on its Kitchen Check, or answers with the form as
// typed, refused on each field or as a whole.
func (h Handlers) Open(w http.ResponseWriter, r *http.Request) {
	ctx, now := r.Context(), h.Clock.Now()
	typed := map[string]string{}
	for _, field := range cycleFields {
		typed[field] = r.PostFormValue(field)
	}
	id, problems, err := h.Service.Open(ctx, web.LanguageOf(ctx), typed, now)
	form := OpenForm{Values: typed, Errs: map[string]string{}, Refusal: err}
	switch {
	case errors.Is(err, ErrUpcoming):
		httpx.Refused(r, refusedUpcoming, nil)
	case errors.Is(err, ErrNoTargets):
		httpx.Refused(r, refusedTargets, nil)
	case err != nil:
		httpx.ServerError(w, r, h.Log, "open a Cycle", err)
		return
	case len(problems) == 0:
		web.Answer{Notice: web.T(ctx, msgOpened), RedirectTo: string(kitchenCheckURL(id))}.Write(w, r, h.Log)
		return
	default:
		for field, problem := range problems {
			form.Errs[field] = web.T(ctx, web.ProblemMessage(problem, cycleProblems))
		}
		httpx.Refused(r, refusedCycle, form.Errs)
	}
	if err := h.linkUpcoming(ctx, now, &form); err != nil {
		httpx.ServerError(w, r, h.Log, "load the upcoming Cycle", err)
		return
	}
	web.Answer{Status: http.StatusUnprocessableEntity, Page: openPage(now, form)}.Write(w, r, h.Log)
}

// ShowDrop is the step asking before dropping the upcoming Cycle in the path, as a page.
func (h Handlers) ShowDrop(w http.ResponseWriter, r *http.Request) { h.showDrop(w, r, false) }

// ShowDropSheet is ShowDrop as the body of the sheet over the Cycle page.
func (h Handlers) ShowDropSheet(w http.ResponseWriter, r *http.Request) { h.showDrop(w, r, true) }

// showDrop answers with the step asking before dropping the Cycle in the path: as its
// sheet's body when `sheet`, else as a page. A Cycle the User has none upcoming of
// is unknown.
func (h Handlers) showDrop(w http.ResponseWriter, r *http.Request, sheet bool) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	now := h.Clock.Now()
	c, err := h.Service.FindUpcoming(r.Context(), id, now)
	if errors.Is(err, ErrNoCycle) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the Cycle to drop", err)
		return
	}
	if sheet {
		httpx.Render(w, r, h.Log, http.StatusOK, dropStep(c, ""))
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, dropPage(now, c))
}

// Drop drops the upcoming Cycle in the path, landing on the Cycle page, or answers with
// the Cycle page saying why it can't.
func (h Handlers) Drop(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	err := h.Service.Drop(r.Context(), id, h.Clock.Now())
	if errors.Is(err, ErrNoCycle) {
		http.NotFound(w, r)
		return
	}
	if errors.Is(err, ErrOrdered) {
		httpx.Refused(r, refusedOrdered, nil)
		h.cycle(w, r, http.StatusUnprocessableEntity, id, err)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "drop a Cycle", err)
		return
	}
	web.Answer{Notice: web.T(r.Context(), msgDropped), RedirectTo: "/plan"}.Write(w, r, h.Log)
}

// ShowGroceryList is the Grocery List of the upcoming or current Cycle in the path. Any
// other Cycle, or none of the User's, redirects to the Cycle page, as ShowCycle does once
// one closes.
func (h Handlers) ShowGroceryList(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	h.groceryList(w, r, http.StatusOK, id, nil)
}

// groceryList answers with the Grocery List of the upcoming or current Cycle `id`, with
// `status`, saying why marking its Delivery ordered was refused, if it was. Any other
// Cycle redirects to the Cycle page.
func (h Handlers) groceryList(w http.ResponseWriter, r *http.Request, status int, id int64, refusal error) {
	ctx, now := r.Context(), h.Clock.Now()
	c, err := h.Service.FindOpen(ctx, id, now)
	if errors.Is(err, ErrNoCycle) {
		http.Redirect(w, r, "/plan", http.StatusSeeOther)
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the Cycle of a Grocery List", err)
		return
	}
	list, err := h.Service.GroceryListOf(ctx, c, now)
	if errors.Is(err, ErrNoPlan) {
		httpx.Render(w, r, h.Log, status, groceryPage(now, c, nil, refusal))
		return
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "work out a Grocery List", err)
		return
	}
	httpx.Render(w, r, h.Log, status, groceryPage(now, c, &list, refusal))
}

// MarkOrdered marks the Delivery of the upcoming Cycle in the path ordered, landing on
// its Grocery List, or answers with the list saying why it can't be.
func (h Handlers) MarkOrdered(w http.ResponseWriter, r *http.Request) {
	h.ordering(w, r, h.Service.MarkOrdered, msgMarkedOrdered, "mark a Delivery ordered")
}

// UndoOrdered makes the Delivery of the upcoming Cycle in the path tentative again,
// landing on its Grocery List.
func (h Handlers) UndoOrdered(w http.ResponseWriter, r *http.Request) {
	h.ordering(w, r, h.Service.UndoOrdered, msgTentativeAgain, "undo marking a Delivery ordered")
}

// ordering answers marking ordered, or undoing it, the Delivery of the Cycle in the path
// with `do`, doing `what`: on the Grocery List confirming `done`, or saying why it was
// refused. A Cycle the User has none upcoming of is unknown.
func (h Handlers) ordering(w http.ResponseWriter, r *http.Request, do func(context.Context, int64, time.Time) error, done web.Message, what string) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	err := do(r.Context(), id, h.Clock.Now())
	var refusal httpx.Refusal
	switch {
	case errors.Is(err, ErrNoPlan):
		refusal = refusedNoPlan
	case errors.Is(err, ErrProposalPending):
		refusal = refusedPending
	case errors.Is(err, ErrBeingPlanned):
		refusal = refusedGoing
	case errors.Is(err, ErrArrived):
		refusal = refusedArrived
	}
	switch {
	case errors.Is(err, ErrNoCycle):
		http.NotFound(w, r)
	case refusal != "":
		httpx.Refused(r, refusal, nil)
		h.groceryList(w, r, http.StatusUnprocessableEntity, id, err)
	case err != nil:
		httpx.ServerError(w, r, h.Log, what, err)
	default:
		web.Answer{Notice: web.T(r.Context(), done), RedirectTo: string(groceryURL(id))}.Write(w, r, h.Log)
	}
}
