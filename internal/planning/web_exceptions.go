package planning

import (
	"context"
	"errors"
	"net/http"
	"slices"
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

// originOf is the ExceptionOrigin `r`'s URL names: FromToday, or FromPlan whatever else
// it says.
func originOf(r *http.Request) ExceptionOrigin {
	if ExceptionOrigin(r.URL.Query().Get("from")) == FromToday {
		return FromToday
	}
	return FromPlan
}

// exceptionFormOf is the sheet of `slot`, opened from `from`: its Meal Out form holds the
// values of the Meal Out standing on it, or else the Profile's estimate, and it says why
// no Exception can be logged on it, if none can.
func (h Handlers) exceptionFormOf(ctx context.Context, slot domain.Slot, from ExceptionOrigin) (exceptionForm, error) {
	f := exceptionForm{Slot: slot, From: from}
	var err error
	if f.ExceptionStatus, err = h.Service.ExceptionStatusAt(ctx, slot, h.Clock.Now()); err != nil {
		return f, err
	}
	if f.Refusal = f.RefusalToLog(); f.Refusal != nil {
		return f, nil
	}
	n, err := h.Service.mealOutStart(ctx, f.Exception)
	f.MealOut.NutritionValues = ingredients.NutritionFormValues(n)
	return f, err
}

// ShowException is the Exception of the Slot in the path, or the forms logging one, as a
// page of its own, for a browser without htmx.
func (h Handlers) ShowException(w http.ResponseWriter, r *http.Request) { h.showException(w, r, false) }

// ShowExceptionSheet is ShowException as the body of the sheet over the page.
func (h Handlers) ShowExceptionSheet(w http.ResponseWriter, r *http.Request) {
	h.showException(w, r, true)
}

// showException answers with the Exception of the Slot in the path: as its sheet's body
// when `sheet`, else as a page.
func (h Handlers) showException(w http.ResponseWriter, r *http.Request, sheet bool) {
	slot, ok := h.pathSlot(w, r)
	if !ok {
		return
	}
	f, err := h.exceptionFormOf(r.Context(), slot, originOf(r))
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load a Slot's Exception", err)
		return
	}
	if sheet {
		httpx.Render(w, r, h.Log, http.StatusOK, exceptionSheetBody(f))
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, exceptionPage(h.Clock.Now(), f))
}

// LogException logs the Exception posted on the Slot in the path, in place of the one
// standing, if any, or answers with the Slot's sheet saying why it can't, a Meal Out's
// bad values on their fields.
func (h Handlers) LogException(w http.ResponseWriter, r *http.Request) {
	slot, ok := h.pathSlot(w, r)
	if !ok {
		return
	}
	kind := domain.ExceptionKind(r.PostFormValue("kind"))
	if _, ok := exceptionNames[kind]; !ok {
		http.NotFound(w, r)
		return
	}
	typed := ingredients.PostedNutrition(r)
	problems, err := h.Service.LogException(r.Context(), slot, kind, typed)
	if err != nil || len(problems) > 0 {
		h.exceptionRefused(w, r, slot, "log an Exception", err, func(f *exceptionForm) {
			f.MealOut = profile.MealOutForm{NutritionValues: typed, Errs: profile.MealOutErrs(r.Context(), problems)}
		})
		return
	}
	said := msgSlotSkipped
	if kind == domain.MealOut {
		said = msgMealOutLogged
	}
	h.exceptionSaved(w, r, slot, said)
}

// RemoveException removes the Exception of the Slot in the path, or answers with the
// Slot's sheet saying why it can't.
func (h Handlers) RemoveException(w http.ResponseWriter, r *http.Request) {
	slot, ok := h.pathSlot(w, r)
	if !ok {
		return
	}
	if err := h.Service.RemoveException(r.Context(), slot); err != nil {
		h.exceptionRefused(w, r, slot, "remove an Exception", err, nil)
		return
	}
	h.exceptionSaved(w, r, slot, msgExceptionRemoved)
}

// exceptionSaved answers a write to `slot`'s Exception with the Notice `said`, which
// names the Slot: htmx closes the sheet and the page refreshes what it shows of the Plan,
// and a plain browser lands where the sheet was opened from.
func (h Handlers) exceptionSaved(w http.ResponseWriter, r *http.Request, slot domain.Slot, said web.Message) {
	ctx := r.Context()
	a := web.Answer{
		Trigger: ExceptionSaved + ", " + web.CloseSheet, RedirectTo: "/plan",
		Notice: web.Capitalised(web.Tf(ctx, said, web.T(ctx, web.SlotKindNames[slot.Kind]), web.ShortDate(ctx, slot.On))),
	}
	if a.Redirects(r) {
		f := exceptionForm{Slot: slot, From: originOf(r)}
		var err error
		if f.ExceptionStatus, err = h.Service.ExceptionStatusAt(ctx, slot, h.Clock.Now()); err != nil {
			httpx.ServerError(w, r, h.Log, "load the Cycle of a Slot", err)
			return
		}
		a.RedirectTo = f.backURL()
	}
	a.Write(w, r, h.Log)
}

// exceptionRefused answers a write to `slot`'s Exception, doing `what`, that `err`
// refused, or a value did when nil: the Slot's sheet, or its page, saying why, with what
// `typed`, unless nil, gives it back.
func (h Handlers) exceptionRefused(w http.ResponseWriter, r *http.Request, slot domain.Slot, what string, err error, typed func(*exceptionForm)) {
	refusal := refusedMealOut
	switch {
	case err == nil:
	case errors.Is(err, ErrSlotPassed):
		refusal = refusedPassed
	case errors.Is(err, ErrOutsideOpenCycle):
		refusal = refusedOutside
	default:
		httpx.ServerError(w, r, h.Log, what, err)
		return
	}
	f, loadErr := h.exceptionFormOf(r.Context(), slot, originOf(r))
	if loadErr != nil {
		httpx.ServerError(w, r, h.Log, "load a Slot's Exception", loadErr)
		return
	}
	f.Refusal = err
	if typed != nil {
		typed(&f)
	}
	httpx.Refused(r, refusal, f.MealOut.Errs)
	web.Answer{Status: http.StatusUnprocessableEntity, Page: exceptionPage(h.Clock.Now(), f), Fragment: exceptionSheetBody(f)}.Write(w, r, h.Log)
}
