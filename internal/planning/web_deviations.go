package planning

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/profile"
	"github.com/simopzz/dandori/internal/web"
)

// pathSlot's day is in the clock's zone.
func (h Handlers) pathSlot(w http.ResponseWriter, r *http.Request) (s domain.Slot, ok bool) {
	on, err := time.ParseInLocation(time.DateOnly, r.PathValue("on"), h.Clock.Now().Location())
	s = domain.Slot{On: on, Kind: domain.SlotKind(r.PathValue("kind"))}
	if err != nil || !slices.Contains(domain.SlotKinds, s.Kind) {
		http.NotFound(w, r)
		return s, false
	}
	return s, true
}

func pathID(w http.ResponseWriter, r *http.Request) (id int64, ok bool) {
	return idOr404(w, r, r.PathValue("id"))
}

func idOr404(w http.ResponseWriter, r *http.Request, v string) (id int64, ok bool) {
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
}

// originOf is fromPlan unless the URL says Today.
func originOf(r *http.Request) deviationOrigin {
	if r.URL.Query().Get("from") != "today" {
		return fromPlan
	}
	return fromToday(assumedSinceOf(r))
}

func assumedSinceOf(r *http.Request) time.Time {
	seconds, err := strconv.ParseInt(r.URL.Query().Get(assumedSinceParam), 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(seconds, 0)
}

func (h Handlers) deviationFormOf(ctx context.Context, slot domain.Slot, from deviationOrigin) (deviationForm, error) {
	f := deviationForm{Slot: slot, From: from}
	var err error
	if f.DeviationStatus, err = h.Service.DeviationStatusAt(ctx, slot, h.Clock.Now()); err != nil {
		return f, err
	}
	if f.Passed {
		if f.AssumedMovements, err = h.Service.AssumedMovementsSince(ctx, slot.On, h.Clock.Now()); err != nil {
			return f, err
		}
	}
	if f.Refusal = f.RefusalToLog(); f.Refusal != nil {
		return f, nil
	}
	n, err := h.Service.mealOutStart(ctx, f.Deviation)
	if err != nil {
		return f, err
	}
	f.MealOut = profile.MealOutFormOf(n, "")
	if !f.Passed {
		return f, nil
	}
	if f.Swap.Lots, f.Swap.Known, err = h.Service.SwapChoices(ctx, slot); err != nil {
		return f, err
	}
	if d := f.Deviation; d != nil && d.Kind == domain.Swapped {
		for _, ri := range d.SwapItems {
			f.Swap.Lines = append(f.Swap.Lines, domain.SwapLine{IngredientID: idValue(ri.Ingredient.ID), Quantity: web.Number(ctx, ri.Quantity.Number())})
		}
	}
	if len(f.Swap.Lines) == 0 {
		f.Swap.Lines = []domain.SwapLine{{}}
	}
	return f, nil
}

func idValue(id int64) string {
	if id == 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

// postedSwapLines are the lines of Stock Items `r` posts, in order, each by its fields
// (domain.SwapLineFields), as many as it has Ingredients.
func postedSwapLines(r *http.Request) []domain.SwapLine {
	var lines []domain.SwapLine
	for i := 0; ; i++ {
		ing, qty := domain.SwapLineFields(i)
		if _, ok := r.PostForm[ing]; !ok {
			return lines
		}
		lines = append(lines, domain.SwapLine{IngredientID: r.PostFormValue(ing), Quantity: r.PostFormValue(qty)})
	}
}

// ShowDeviation is for a browser without htmx.
func (h Handlers) ShowDeviation(w http.ResponseWriter, r *http.Request) { h.showDeviation(w, r, false) }

func (h Handlers) ShowDeviationSheet(w http.ResponseWriter, r *http.Request) {
	h.showDeviation(w, r, true)
}

func (h Handlers) showDeviation(w http.ResponseWriter, r *http.Request, sheet bool) {
	slot, ok := h.pathSlot(w, r)
	if !ok {
		return
	}
	f, err := h.deviationFormOf(r.Context(), slot, originOf(r))
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load a Slot's Deviation", err)
		return
	}
	if sheet {
		httpx.Render(w, r, h.Log, http.StatusOK, deviationSheetBody(f))
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, deviationPage(h.Clock.Now(), f))
}

func (h Handlers) LogDeviation(w http.ResponseWriter, r *http.Request) {
	slot, ok := h.pathSlot(w, r)
	if !ok {
		return
	}
	kind := domain.DeviationKind(r.PostFormValue("kind"))
	if _, ok := deviationNames[kind]; !ok {
		http.NotFound(w, r)
		return
	}
	if kind == domain.Swapped {
		h.logSwap(w, r, slot)
		return
	}
	typed := profile.PostedMealOut(r, "")
	ended, problems, err := h.Service.LogDeviation(r.Context(), slot, kind, typed.NutritionValues)
	if err != nil || len(problems) > 0 {
		h.deviationRefused(w, r, slot, "log a Deviation", err, refusedMealOut, func(f *deviationForm) {
			typed.Problems = problems
			f.MealOut = typed
		})
		return
	}
	said := msgSlotSkipped
	if kind == domain.MealOut {
		said = msgMealOutLogged
		web.CountDemoMilestone(r.Context(), web.DemoMealOutLogged)
	}
	h.deviationSaved(w, r, slot, said, ended)
}

// Asked to add a line, logSwap answers with the sheet holding one more, logging nothing,
// as a browser without htmx asks too.
func (h Handlers) logSwap(w http.ResponseWriter, r *http.Request, slot domain.Slot) {
	lines := postedSwapLines(r)
	typed := func(f *deviationForm) {
		f.Swap.Lot, f.Swap.Open = r.PostFormValue("lot"), true
		if len(lines) > 0 {
			f.Swap.Lines = lines
		}
	}
	if r.PostFormValue("add") != "" {
		f, err := h.deviationFormOf(r.Context(), slot, originOf(r))
		if err != nil {
			httpx.ServerError(w, r, h.Log, "load a Slot's Deviation", err)
			return
		}
		typed(&f)
		f.Swap.Lines = append(f.Swap.Lines, domain.SwapLine{})
		web.Answer{Status: http.StatusOK, Page: deviationPage(h.Clock.Now(), f), Fragment: deviationSheetBody(f)}.Write(w, r, h.Log)
		return
	}
	var lot *domain.LotKey
	if _, ok := r.PostForm["lot"]; ok {
		k := domain.ParseLotKey(r.PostFormValue("lot"))
		lot = &k
	}
	ended, problems, err := h.Service.LogSwap(r.Context(), slot, lot, lines)
	if err != nil || len(problems) > 0 {
		h.deviationRefused(w, r, slot, "log a swap", err, refusedSwap, func(f *deviationForm) {
			typed(f)
			f.Swap.Errs = map[string]string{}
			for field, problem := range problems {
				f.Swap.Errs[field] = web.T(r.Context(), web.ProblemMessage(problem, swapProblems))
			}
		})
		return
	}
	h.deviationSaved(w, r, slot, msgSlotSwapped, ended)
}

// RemoveDeviation removes only the Deviation whose id it posts, when it posts one.
func (h Handlers) RemoveDeviation(w http.ResponseWriter, r *http.Request) {
	slot, ok := h.pathSlot(w, r)
	if !ok {
		return
	}
	var (
		ended EndedPlanning
		err   error
	)
	onlyID, ok := undoneDeviationID(w, r)
	if !ok {
		return
	}
	if onlyID != 0 {
		ended, err = h.Service.UndoDeviation(r.Context(), slot, onlyID)
	} else {
		ended, err = h.Service.RemoveDeviation(r.Context(), slot)
	}
	if err != nil {
		h.deviationRefused(w, r, slot, "remove a Deviation", err, refusedMealOut, nil)
		return
	}
	h.deviationSaved(w, r, slot, msgDeviationRemoved, ended)
}

const undoField = "deviation_id"

// undoneDeviationID is 0 when `r` posts none, and answers 404 for one that isn't an id.
func undoneDeviationID(w http.ResponseWriter, r *http.Request) (id int64, ok bool) {
	v := r.PostFormValue(undoField)
	if v == "" {
		return 0, true
	}
	return idOr404(w, r, v)
}

// htmx closes the sheet and the page refreshes what it shows of the Plan; its page leads
// back to where the change shows. The Notice of a Deviation logged offers Undo while it
// can be removed.
func (h Handlers) deviationSaved(w http.ResponseWriter, r *http.Request, slot domain.Slot, said web.Message, ended EndedPlanning) {
	ctx := r.Context()
	a := web.Answer{
		Trigger: DeviationSaved + ", " + web.CloseSheet,
		Notice:  web.Capitalised(web.Tf(ctx, said, web.T(ctx, web.SlotKindNames[slot.Kind]), web.ShortDate(ctx, slot.On))),
	}
	if m, ok := endedPlanningMessages[ended]; ok {
		a.Notice += " " + web.T(ctx, m)
	}
	f := deviationForm{Slot: slot, From: originOf(r)}
	var err error
	if f.DeviationStatus, err = h.Service.DeviationStatusAt(ctx, slot, h.Clock.Now()); err != nil {
		httpx.ServerError(w, r, h.Log, "load the Cycle of a Slot", err)
		return
	}
	a.RedirectTo = f.backURL()
	if f.Removable() {
		a.NoticeAction = &web.NoticeAction{
			Label:  web.T(ctx, msgUndoDeviation),
			URL:    string(deviationURL(slot, "/remove", f.From)),
			Fields: url.Values{undoField: {strconv.FormatInt(f.Deviation.ID, 10)}},
		}
	}
	a.Write(w, r, h.Log)
}

func (h Handlers) deviationRefused(w http.ResponseWriter, r *http.Request, slot domain.Slot, what string, err error, refusal httpx.Refusal, typed func(*deviationForm)) {
	if err != nil {
		rf, ok := h.refusalOf(w, r, deviationRefusals, err, what)
		if !ok {
			return
		}
		refusal = rf.reason
	}
	f, loadErr := h.deviationFormOf(r.Context(), slot, originOf(r))
	if loadErr != nil {
		httpx.ServerError(w, r, h.Log, "load a Slot's Deviation", loadErr)
		return
	}
	f.Refusal = err
	if typed != nil {
		typed(&f)
	}
	errs := f.Swap.Errs
	if len(errs) == 0 {
		errs = map[string]string{}
		for field, p := range f.MealOut.Problems {
			errs[field] = string(p)
		}
	}
	httpx.Refused(r, refusal, errs)
	web.Answer{Status: http.StatusUnprocessableEntity, Page: deviationPage(h.Clock.Now(), f), Fragment: deviationSheetBody(f)}.Write(w, r, h.Log)
}

// ShowDeviationOf finds a removed Deviation too, as a Movement it caused links it.
func (h Handlers) ShowDeviationOf(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	d, err := h.Service.DeviationOf(r.Context(), id)
	switch {
	case errors.Is(err, ErrNoDeviation):
		http.NotFound(w, r)
		return
	case err != nil:
		httpx.ServerError(w, r, h.Log, "load a Deviation", err)
		return
	}
	to := deviationURL(d.Slot, "", fromPlan)
	switch d.Kind {
	case domain.NotPrepared:
		to = notPreparedURL(d.PrepSessionID, "", fromPlan)
	case domain.Discarded:
		to = discardURL(d.ID, "")
	}
	http.Redirect(w, r, string(to), http.StatusSeeOther)
}
