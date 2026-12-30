package profile

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/httpx"
	"github.com/simopzz/dandori/internal/web"
)

// Handlers serve the Language choice at the first sign-in and the Profile page, and keep
// every other page for Users who have chosen their Language.
type Handlers struct {
	Service *Service
	Clock   clock.Clock
	Log     *slog.Logger
	Email   func(context.Context) (string, error)
}

const (
	refusedNoLanguage    httpx.Refusal = "no Language chosen"
	refusedLanguageStays httpx.Refusal = "Language stays: the User has written Food Terms in it"
	refusedParsing       httpx.Refusal = "Language stays: a parse Run is going"
	refusedTargets       httpx.Refusal = "Targets refused"
	refusedTimes         httpx.Refusal = "times of day refused"
	refusedMealOut       httpx.Refusal = "Meal Out estimate refused"
)

// LanguageChosen asks for the Language first on every page until the User has chosen one.
func (h Handlers) LanguageChosen(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l, ok, err := h.Service.Language(r.Context())
		if err != nil {
			httpx.ServerError(w, r, h.Log, "load the User's Language", err)
			return
		}
		if !ok {
			http.Redirect(w, r, "/language", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r.WithContext(web.WithLanguage(r.Context(), l)))
	})
}

// ShowLanguageChoice has the Language the pages were switched to chosen. One who has
// chosen goes to Today.
func (h Handlers) ShowLanguageChoice(w http.ResponseWriter, r *http.Request) {
	if h.goneToTodayIfChosen(w, r) {
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, languageChoicePage(h.Clock.Now(), LanguageForm{Language: web.LanguageOf(r.Context())}))
}

// ChooseLanguage makes the first choice of Language; changing it later is the Profile's.
func (h Handlers) ChooseLanguage(w http.ResponseWriter, r *http.Request) {
	if h.goneToTodayIfChosen(w, r) {
		return
	}
	l, ok := domain.ParseLanguage(r.PostFormValue("language"))
	if !ok {
		httpx.Refused(r, refusedNoLanguage, nil)
		httpx.Render(w, r, h.Log, http.StatusUnprocessableEntity, languageChoicePage(h.Clock.Now(), LanguageForm{Language: web.LanguageOf(r.Context()), Err: msgChooseOne}))
		return
	}
	if !h.setLanguage(w, r, l) {
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h Handlers) Show(w http.ResponseWriter, r *http.Request) {
	forms, err := h.savedForms(r.Context())
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the User's Profile", err)
		return
	}
	page, err := h.page(r.Context(), forms)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the User's Profile", err)
		return
	}
	httpx.Render(w, r, h.Log, http.StatusOK, page)
}

func (h Handlers) ChangeLanguage(w http.ResponseWriter, r *http.Request) {
	l, ok := domain.ParseLanguage(r.PostFormValue("language"))
	if !ok {
		h.refuseLanguage(w, r, refusedNoLanguage, msgChooseOne)
		return
	}
	if !h.setLanguage(w, r, l) {
		return
	}
	web.Answer{RedirectTo: "/profile", Notice: web.T(web.WithLanguage(r.Context(), l), msgSaved)}.Write(w, r, h.Log)
}

// goneToTodayIfChosen reports whether it went to Today, or answered with an error.
func (h Handlers) goneToTodayIfChosen(w http.ResponseWriter, r *http.Request) bool {
	_, ok, err := h.Service.Language(r.Context())
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the User's Language", err)
		return true
	}
	if ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
	return ok
}

// setLanguage sets the User's Language to `l` and remembers it in this browser, for the
// pages after signing out. When it can't, it answers and is false.
func (h Handlers) setLanguage(w http.ResponseWriter, r *http.Request, l domain.Language) bool {
	err := h.Service.SetLanguage(r.Context(), l)
	if errors.Is(err, ErrLanguageStays) {
		h.refuseLanguage(w, r, refusedLanguageStays, msgLanguageStays)
		return false
	}
	if errors.Is(err, ErrParseRunGoing) {
		h.refuseLanguage(w, r, refusedParsing, msgParsing)
		return false
	}
	if err != nil {
		httpx.ServerError(w, r, h.Log, "set the User's Language", err)
		return false
	}
	web.KeepLanguage(w, r, l)
	return true
}

func (h Handlers) refuseLanguage(w http.ResponseWriter, r *http.Request, why httpx.Refusal, msg web.Message) {
	h.answerRefused(w, r, why, nil, func(f *profileForms) templ.Component {
		f.Language.Err = msg
		return nil
	})
}

func (h Handlers) savedLanguageForm(ctx context.Context) (LanguageForm, error) {
	stays, err := h.Service.LanguageStays(ctx)
	return LanguageForm{Language: web.LanguageOf(ctx), Stays: stays}, err
}

func (h Handlers) savedForms(ctx context.Context) (f profileForms, err error) {
	if f.Language, err = h.savedLanguageForm(ctx); err != nil {
		return f, err
	}
	p, err := h.Service.Profile(ctx)
	if err != nil {
		return f, err
	}
	changeWaits, err := h.Service.SlotTimesChangeWaits(ctx)
	if err != nil {
		return f, err
	}
	f.SlotTimes = shownSlotTimes(ctx, p.SlotTimes.After, changeWaits)
	f.Targets = shownTargets(p.Targets)
	f.MealOutEstimate = MealOutFormOf(p.MealOutEstimate, "")
	f.DietaryRestrictions.Exclusions, f.DietaryRestrictions.Allergies = p.Exclusions, p.Allergies
	f.Appliances = p.Appliances
	f.PlanningBrief, err = h.Service.PlanningBrief(ctx)
	return f, err
}

func (h Handlers) page(ctx context.Context, forms profileForms) (templ.Component, error) {
	email, err := h.Email(ctx)
	return profilePage(h.Clock.Now(), email, forms), err
}

func (h Handlers) answerSaved(w http.ResponseWriter, r *http.Request, section templ.Component) {
	web.Answer{RedirectTo: "/profile", Notice: web.T(r.Context(), msgSaved), Fragment: section}.Write(w, r, h.Log)
}

// answerRefused answers 422: the Profile page with each section as saved but the one
// `show` sets as typed, or as htmx the section `show` returns. The Language has no
// section of its own to swap, so a refused one answers with the page.
func (h Handlers) answerRefused(w http.ResponseWriter, r *http.Request, why httpx.Refusal, errs map[string]string, show func(*profileForms) templ.Component) {
	httpx.Refused(r, why, errs)
	forms, err := h.savedForms(r.Context())
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the User's Profile", err)
		return
	}
	section := show(&forms)
	page, err := h.page(r.Context(), forms)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load the User's Profile", err)
		return
	}
	web.Answer{Status: http.StatusUnprocessableEntity, Page: page, Fragment: section}.Write(w, r, h.Log)
}

// shownTargets shows only the tolerance until the Targets are saved.
func shownTargets(t domain.Targets) TargetsForm {
	f := TargetsForm{Saved: t.Saved(), Values: map[string]string{}}
	for field, n := range t.ByField() {
		if f.Saved || field == domain.TargetTolerance {
			f.Values[field] = strconv.Itoa(n)
		}
	}
	return f
}

func (h Handlers) SaveTargets(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	typed := map[string]string{}
	for _, field := range domain.TargetFields {
		typed[field] = r.PostFormValue(field)
	}
	t, problems, err := h.Service.SetTargets(ctx, typed)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "save the User's Targets", err)
		return
	}
	if len(problems) == 0 {
		h.answerSaved(w, r, targetsForm(shownTargets(t)))
		return
	}
	errs := numberErrs(ctx, problems)
	h.answerRefused(w, r, refusedTargets, errs, func(f *profileForms) templ.Component {
		f.Targets = TargetsForm{Values: typed, Errs: errs, Saved: f.Targets.Saved}
		return targetsForm(f.Targets)
	})
}

func shownSlotTimes(ctx context.Context, t domain.SlotTimes, changeWaits bool) SlotTimesForm {
	f := SlotTimesForm{Values: map[string]string{}, ChangeWaits: changeWaits}
	for k, at := range t {
		f.Values[string(k)] = web.TimeOfDay(ctx, at)
	}
	return f
}

func (h Handlers) SaveSlotTimes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	typed := map[string]string{}
	for _, k := range domain.SlotKinds {
		typed[string(k)] = r.PostFormValue(string(k))
	}
	t, changeWaits, problems, err := h.Service.SetSlotTimes(ctx, typed)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "save the User's times of day", err)
		return
	}
	if len(problems) == 0 {
		h.answerSaved(w, r, slotTimesForm(shownSlotTimes(ctx, t, changeWaits)))
		return
	}
	errs := map[string]string{}
	for field, problem := range problems {
		errs[field] = web.T(ctx, web.ProblemMessage(problem, nil))
		if problem == domain.NotAfterTheOneBefore {
			errs[field] = web.Tf(ctx, msgAfter, web.T(ctx, web.SlotKindNames[domain.SlotKind(field).Before()]))
		}
	}
	h.answerRefused(w, r, refusedTimes, errs, func(f *profileForms) templ.Component {
		f.SlotTimes = SlotTimesForm{Values: typed, Errs: errs, ChangeWaits: f.SlotTimes.ChangeWaits}
		return slotTimesForm(f.SlotTimes)
	})
}

func (h Handlers) SaveMealOutEstimate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	typed := PostedMealOut(r, "")
	n, problems, err := h.Service.SetMealOutEstimate(ctx, typed.NutritionValues)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "save the User's Meal Out estimate", err)
		return
	}
	if len(problems) == 0 {
		h.answerSaved(w, r, mealOutEstimateForm(MealOutFormOf(n, "")))
		return
	}
	h.answerRefused(w, r, refusedMealOut, numberErrs(ctx, problems), func(f *profileForms) templ.Component {
		typed.Problems = problems
		f.MealOutEstimate = typed
		return mealOutEstimateForm(f.MealOutEstimate)
	})
}

func mealOutAmounts(n domain.Nutrition) map[string]domain.Amount {
	return map[string]domain.Amount{
		domain.MealOutKcal: n.Kcal, domain.MealOutProtein: n.Protein, domain.MealOutCarbs: n.Carbs,
		domain.MealOutFat: n.Fat, domain.MealOutFibre: n.Fibre, domain.MealOutSugar: n.Sugar,
	}
}

func MealOutFormOf(n domain.Nutrition, prefix string) MealOutForm {
	values := map[string]string{}
	for field, a := range mealOutAmounts(n) {
		if a.Known {
			values[field] = strconv.FormatFloat(a.Value, 'f', -1, 64)
		}
	}
	return MealOutForm{NutritionValues: values, Prefix: prefix}
}

// PostedMealOut refuses nothing yet: domain.ParseMealOut reads its NutritionValues.
func PostedMealOut(r *http.Request, prefix string) MealOutForm {
	values := map[string]string{}
	for field := range mealOutAmounts(domain.Nutrition{}) {
		values[field] = strings.TrimSpace(r.PostFormValue(prefix + field))
	}
	return MealOutForm{NutritionValues: values, Prefix: prefix}
}

func numberErrs(ctx context.Context, problems map[string]domain.Problem) map[string]string {
	errs := map[string]string{}
	for field, problem := range problems {
		errs[field] = numberErr(ctx, problem)
	}
	return errs
}

// numberErr is "" with no Problem.
func numberErr(ctx context.Context, problem domain.Problem) string {
	if problem == "" {
		return ""
	}
	return web.T(ctx, web.ProblemMessage(problem, numberProblems))
}

func (h Handlers) SaveDietaryRestrictions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	exclusions, allergies, err := h.Service.SetDietaryRestrictions(ctx, r.PostFormValue("exclusions"), r.PostFormValue("allergies"))
	if err != nil {
		httpx.ServerError(w, r, h.Log, "save the User's exclusions and allergies", err)
		return
	}
	language, err := h.savedLanguageForm(ctx)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "load whether the User's Language stays", err)
		return
	}
	h.answerSaved(w, r, savedDietaryRestrictions(DietaryRestrictionsForm{Exclusions: exclusions, Allergies: allergies}, language))
}

func (h Handlers) SaveAppliances(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	notes := map[domain.ApplianceKind]string{}
	for _, k := range domain.ApplianceKinds {
		notes[k] = r.PostFormValue(noteField(k))
	}
	owned, err := h.Service.SetAppliances(ctx, r.PostForm["appliances"], notes)
	if err != nil {
		httpx.ServerError(w, r, h.Log, "save the User's appliances", err)
		return
	}
	h.answerSaved(w, r, appliancesForm(owned))
}

func (h Handlers) SavePlanningBrief(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	brief, err := h.Service.SetPlanningBrief(ctx, r.PostFormValue("brief"))
	if err != nil {
		httpx.ServerError(w, r, h.Log, "save the User's Planning Brief", err)
		return
	}
	h.answerSaved(w, r, planningBriefForm(brief))
}
