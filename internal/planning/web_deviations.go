package planning

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/profile"
	"github.com/simopzz/dandori/internal/web"
)

// pathSlot is the Slot the path of `r` names, by its day, in the clock's zone, and its
// kind; when it names none it answers 404 and `ok` is false.
func (h Handlers) pathSlot(w http.ResponseWriter, r *http.Request) (s domain.Slot, ok bool) {
	on, err := time.ParseInLocation(time.DateOnly, r.PathValue("on"), h.Clock.Now().Location())
	s = domain.Slot{On: on, Kind: domain.SlotKind(r.PathValue("kind"))}
	if err != nil || !slices.Contains(domain.SlotKinds, s.Kind) {
		http.NotFound(w, r)
		return s, false
	}
	return s, true
}

// originOf is the DeviationOrigin `r`'s URL names: Today, or FromPlan whatever else
// it says.
func originOf(r *http.Request) DeviationOrigin {
	if r.URL.Query().Get("from") != "today" {
		return FromPlan
	}
	return FromToday(AssumedSinceOf(r))
}

// AssumedSinceOf is the moment TodayURL gave the URL of `r`, zero for none.
func AssumedSinceOf(r *http.Request) time.Time {
	seconds, err := strconv.ParseInt(r.URL.Query().Get(assumedSinceParam), 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(seconds, 0)
}

// deviationFormOf is the sheet of `slot`, opened from `from`: its Meal Out form holds the
// values of the Meal Out standing on it, or else the Profile's estimate, and it says why
// no Deviation can be logged on it, if none can.
func (h Handlers) deviationFormOf(ctx context.Context, slot domain.Slot, from DeviationOrigin) (deviationForm, error) {
	f := deviationForm{Slot: slot, From: from}
	var err error
	if f.DeviationStatus, err = h.Service.DeviationStatusAt(ctx, slot, h.Clock.Now()); err != nil {
		return f, err
	}
	if f.Refusal = f.RefusalToLog(); f.Refusal != nil {
		return f, nil
	}
	n, err := h.Service.mealOutStart(ctx, f.Deviation)
	f.MealOut.NutritionValues = ingredients.NutritionFormValues(n)
	return f, err
}

// ShowDeviation is the Deviation of the Slot in the path, or the forms logging one, as a
// page of its own, for a browser without htmx.
func (h Handlers) ShowDeviation(w http.ResponseWriter, r *http.Request) { h.showDeviation(w, r, false) }

// ShowDeviationSheet is ShowDeviation as the body of the sheet over the page.
func (h Handlers) ShowDeviationSheet(w http.ResponseWriter, r *http.Request) {
	h.showDeviation(w, r, true)
}

// showDeviation answers with the Deviation of the Slot in the path: as its sheet's body
// when `sheet`, else as a page.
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

// LogDeviation logs the Deviation posted on the Slot in the path, in place of the one
// standing, if any, or answers with the Slot's sheet saying why it can't, a Meal Out's
// bad values on their fields.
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
	typed := ingredients.PostedNutrition(r)
	ended, problems, err := h.Service.LogDeviation(r.Context(), slot, kind, typed)
	if err != nil || len(problems) > 0 {
		h.deviationRefused(w, r, slot, "log a Deviation", err, func(f *deviationForm) {
			f.MealOut = profile.MealOutForm{NutritionValues: typed, Errs: profile.MealOutErrs(r.Context(), problems)}
		})
		return
	}
	said := msgSlotSkipped
	if kind == domain.MealOut {
		said = msgMealOutLogged
	}
	h.deviationSaved(w, r, slot, said, ended)
}

// RemoveDeviation removes the Deviation of the Slot in the path, or answers with the
// Slot's sheet saying why it can't.
func (h Handlers) RemoveDeviation(w http.ResponseWriter, r *http.Request) {
	slot, ok := h.pathSlot(w, r)
	if !ok {
		return
	}
	ended, err := h.Service.RemoveDeviation(r.Context(), slot)
	if err != nil {
		h.deviationRefused(w, r, slot, "remove a Deviation", err, nil)
		return
	}
	h.deviationSaved(w, r, slot, msgDeviationRemoved, ended)
}

// deviationSaved answers a write to `slot`'s Deviation with the Notice `said`, which
// names the Slot, and what of planning it `ended`: htmx closes the sheet and the page
// refreshes what it shows of the Plan, and a plain browser lands where the sheet was
// opened from.
func (h Handlers) deviationSaved(w http.ResponseWriter, r *http.Request, slot domain.Slot, said web.Message, ended EndedPlanning) {
	ctx := r.Context()
	a := web.Answer{
		Trigger: DeviationSaved + ", " + web.CloseSheet, RedirectTo: "/plan",
		Notice: web.Capitalised(web.Tf(ctx, said, web.T(ctx, web.SlotKindNames[slot.Kind]), web.ShortDate(ctx, slot.On))),
	}
	if m, ok := endedPlanningMessages[ended]; ok {
		a.Notice += " " + web.T(ctx, m)
	}
	if a.Redirects(r) {
		f := deviationForm{Slot: slot, From: originOf(r)}
		var err error
		if f.DeviationStatus, err = h.Service.DeviationStatusAt(ctx, slot, h.Clock.Now()); err != nil {
			httpx.ServerError(w, r, h.Log, "load the Cycle of a Slot", err)
			return
		}
		a.RedirectTo = f.backURL()
	}
	a.Write(w, r, h.Log)
}

// deviationRefused answers a write to `slot`'s Deviation, doing `what`, that `err`
// refused, or a value did when nil: the Slot's sheet, or its page, saying why, with what
// `typed`, unless nil, gives it back.
func (h Handlers) deviationRefused(w http.ResponseWriter, r *http.Request, slot domain.Slot, what string, err error, typed func(*deviationForm)) {
	refusal := refusedMealOut
	switch {
	case err == nil:
	case errors.Is(err, ErrSlotTooOld):
		refusal = refusedTooOld
	case errors.Is(err, ErrLoggedAhead):
		refusal = refusedAhead
	case errors.Is(err, ErrOutsideOpenCycle):
		refusal = refusedOutside
	default:
		httpx.ServerError(w, r, h.Log, what, err)
		return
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
	httpx.Refused(r, refusal, f.MealOut.Errs)
	web.Answer{Status: http.StatusUnprocessableEntity, Page: deviationPage(h.Clock.Now(), f), Fragment: deviationSheetBody(f)}.Write(w, r, h.Log)
}
