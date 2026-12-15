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

// Why the app refuses a Cycle's or a Deviation's values, or approving a Plan Proposal for
// what its error carries; cycleRefusals and deviationRefusals hold the rest.
const (
	refusedCycle   httpx.Refusal = "Cycle refused"
	refusedBroken  httpx.Refusal = "the Plan Proposal breaks a hard rule now"
	refusedClash   httpx.Refusal = "a Recipe Draft clashes with the Recipe Library"
	refusedMealOut httpx.Refusal = "Meal Out refused"
	refusedSwap    httpx.Refusal = "swap refused"
)

// cycleFields are in the form's order.
var cycleFields = []string{domain.CycleDelivery, domain.CycleFrom, domain.CycleTo, domain.CycleEnds}

type Handlers struct {
	Service *Service
	Kitchen *kitchen.Service
	Clock   clock.Clock
	Log     *slog.Logger
}

// kitchenPages answer the Counts and moves of Portions this feature saves.
func (h Handlers) kitchenPages() kitchen.Handlers {
	return kitchen.Handlers{Service: h.Kitchen, Clock: h.Clock, Log: h.Log}
}

func (h Handlers) RunPage() runs.KindPage {
	return runs.KindPage{
		Kind:      planningKind,
		Tab:       web.CycleTab,
		About:     h.about,
		Name:      msgPlanningKind,
		Opening:   msgPlanningOpening,
		Describe:  h.describeRuns,
		Tools:     runTools,
		ResultURL: h.resultURL,
		Reasons:   planningReasons,
	}
}

// UpToNow brings the kitchen up to now first, Deliveries arrived included, so a page is
// never wrong because the scheduler was late.
func (h Handlers) UpToNow(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h.Service.BringUpToNow(r.Context(), h.Clock.Now()); err != nil {
			httpx.ServerError(w, r, h.Log, "bring the kitchen up to now", err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// resultURL falls back to the Cycle page once the Run's Cycle has closed or been dropped.
func (h Handlers) resultURL(ctx context.Context, runID int64) (string, error) {
	c, _, err := h.Service.CycleOfRun(ctx, runID, h.Clock.Now())
	if errors.Is(err, ErrNoCycle) {
		return "/plan", nil
	}
	return string(cycleURL(c.ID)), err
}

// about offers Plan again after a failure only on the Cycle's latest Run. Once the Cycle
// has closed or been dropped, it tells only what cancelled the Run or replaced its
// Plan Proposal.
func (h Handlers) about(ctx context.Context, run runs.Run) (templ.Component, error) {
	var why endCause
	if run.CancelledBy != nil {
		if err := json.Unmarshal(run.CancelledBy, &why); err != nil {
			return nil, err
		}
	}
	var replacedBy *reportedChange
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

func (h Handlers) Show(w http.ResponseWriter, r *http.Request) {
	h.cycle(w, r, http.StatusOK, 0, nil)
}

// ShowCycle redirects to the Cycle page once the Cycle has closed or been dropped.
func (h Handlers) ShowCycle(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	h.cycle(w, r, http.StatusOK, id, nil)
}

// cycle shows the current Cycle, or the upcoming one when none is, for `id` 0. A Cycle
// `id` neither upcoming nor current redirects a GET to the Cycle page, and shows that
// page otherwise. A Planning Note posted stays typed.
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

func (h Handlers) AskForChanges(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	runID, err := h.Service.AskForChanges(r.Context(), id, r.PostFormValue("note"), h.Clock.Now())
	if err != nil {
		h.refused(w, r, id, "ask for changes to a Plan", err)
		return
	}
	web.Answer{RedirectTo: fmt.Sprintf("/runs/%d", runID)}.Write(w, r, h.Log)
}

// refused answers unknown when there's nothing to decide, plan or drop, and the Cycle
// page saying why when a rule refused it.
func (h Handlers) refused(w http.ResponseWriter, r *http.Request, id int64, what string, err error) {
	switch {
	case errors.Is(err, ErrNoProposal), errors.Is(err, ErrNoCycle), errors.Is(err, ErrNotToPlanAgain), errors.Is(err, ErrNoPlan):
		http.NotFound(w, r)
		return
	case brokeRules(err):
		httpx.Refused(r, refusedBroken, nil)
	case clashed(err):
		httpx.Refused(r, refusedClash, nil)
	default:
		rf, ok := h.refusalOf(w, r, cycleRefusals, err, what)
		if !ok {
			return
		}
		httpx.Refused(r, rf.reason, rf.fieldErrs(r.Context()))
	}
	h.cycle(w, r, http.StatusUnprocessableEntity, id, err)
}

func (h Handlers) ShowRecipeDraft(w http.ResponseWriter, r *http.Request) { h.showDraft(w, r, false) }

func (h Handlers) ShowRecipeDraftSheet(w http.ResponseWriter, r *http.Request) {
	h.showDraft(w, r, true)
}

// showDraft answers unknown for a Recipe Draft the pending Plan Proposal doesn't prepare.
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

func (h Handlers) ShowKitchenCheck(w http.ResponseWriter, r *http.Request) {
	h.kitchenCheck(w, r, http.StatusOK, nil)
}

// kitchenCheck answers unknown for a Cycle neither upcoming nor current.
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

func (h Handlers) ConfirmKitchenCheck(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	runID, err := h.Service.StartPlanning(r.Context(), id, h.Clock.Now())
	switch {
	case errors.Is(err, ErrBusy):
		if rf, ok := h.refusalOf(w, r, cycleRefusals, err, "start planning the Cycle"); ok {
			httpx.Refused(r, rf.reason, nil)
			h.kitchenCheck(w, r, http.StatusUnprocessableEntity, err)
		}
	case err != nil:
		h.refused(w, r, id, "start planning the Cycle", err)
	default:
		web.Answer{RedirectTo: fmt.Sprintf("/runs/%d", runID)}.Write(w, r, h.Log)
	}
}

func (h Handlers) ShowOpen(w http.ResponseWriter, r *http.Request) {
	now := h.Clock.Now()
	refusal := h.Service.RefusalToOpen(r.Context(), now)
	if _, ok := refusalIn(cycleRefusals, refusal); refusal != nil && !ok {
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

func (h Handlers) linkUpcoming(ctx context.Context, now time.Time, f *OpenForm) (err error) {
	if errors.Is(f.Refusal, ErrUpcoming) {
		_, f.Upcoming, err = h.Service.OpenCycles(ctx, now)
	}
	return err
}

func (h Handlers) Open(w http.ResponseWriter, r *http.Request) {
	ctx, now := r.Context(), h.Clock.Now()
	typed := map[string]string{}
	for _, field := range cycleFields {
		typed[field] = r.PostFormValue(field)
	}
	id, problems, err := h.Service.Open(ctx, web.LanguageOf(ctx), typed, now)
	form := OpenForm{Values: typed, Errs: map[string]string{}, Refusal: err}
	switch {
	case err != nil:
		rf, ok := h.refusalOf(w, r, cycleRefusals, err, "open a Cycle")
		if !ok {
			return
		}
		httpx.Refused(r, rf.reason, nil)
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

func (h Handlers) ShowDrop(w http.ResponseWriter, r *http.Request) { h.showDrop(w, r, false) }

func (h Handlers) ShowDropSheet(w http.ResponseWriter, r *http.Request) { h.showDrop(w, r, true) }

// showDrop answers unknown for a Cycle the User has none upcoming of.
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

func (h Handlers) Drop(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	if err := h.Service.Drop(r.Context(), id, h.Clock.Now()); err != nil {
		h.refused(w, r, id, "drop a Cycle", err)
		return
	}
	web.Answer{Notice: web.T(r.Context(), msgDropped), RedirectTo: "/plan"}.Write(w, r, h.Log)
}

// ShowGroceryList redirects any Cycle but the upcoming or current one to the Cycle page,
// as ShowCycle does once one closes.
func (h Handlers) ShowGroceryList(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	h.groceryList(w, r, http.StatusOK, id, nil)
}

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

func (h Handlers) MarkOrdered(w http.ResponseWriter, r *http.Request) {
	h.ordering(w, r, h.Service.MarkOrdered, msgMarkedOrdered, "mark a Delivery ordered")
}

func (h Handlers) UndoOrdered(w http.ResponseWriter, r *http.Request) {
	h.ordering(w, r, h.Service.UndoOrdered, msgTentativeAgain, "undo marking a Delivery ordered")
}

// ordering answers unknown for a Cycle the User has none upcoming of.
func (h Handlers) ordering(w http.ResponseWriter, r *http.Request, do func(context.Context, int64, time.Time) error, done web.Message, what string) {
	id, ok := httpx.PathID(w, r)
	if !ok {
		return
	}
	err := do(r.Context(), id, h.Clock.Now())
	switch {
	case errors.Is(err, ErrNoCycle):
		http.NotFound(w, r)
	case err == nil:
		web.Answer{Notice: web.T(r.Context(), done), RedirectTo: string(groceryURL(id))}.Write(w, r, h.Log)
	default:
		if rf, ok := h.refusalOf(w, r, cycleRefusals, err, what); ok {
			httpx.Refused(r, rf.reason, nil)
			h.groceryList(w, r, http.StatusUnprocessableEntity, id, err)
		}
	}
}
