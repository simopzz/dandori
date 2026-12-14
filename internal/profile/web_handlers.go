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
// every other page for Users who have chosen.
type Handlers struct {
	Service *Service
	Clock   clock.Clock
	Log     *slog.Logger
	// Email is the signed-in User's email, which the Profile shows.
	Email func(context.Context) (string, error)
}

// Why a Language is refused.
const (
	refusedNoLanguage    httpx.Refusal = "no Language chosen"
	refusedLanguageStays httpx.Refusal = "Language stays: the User has written Food Terms in it"
	refusedParsing       httpx.Refusal = "Language stays: a parse Run is going"
	refusedTargets       httpx.Refusal = "Targets refused"
	refusedTimes         httpx.Refusal = "times of day refused"
	refusedMealOut       httpx.Refusal = "Meal Out estimate refused"
)

// LanguageChosen serves `next` in the signed-in User's Language, once they have chosen
// one; until then every page asks for it first.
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

// ShowLanguageChoice asks a signed-in User for their Language, with the one the pages
// were switched to chosen. One who has chosen goes to Today.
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

// goneToTodayIfChosen sends a User who has chosen their Language to Today, and reports
// whether it did, or answered with an error.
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

// refuseLanguage refuses a change of Language, keeping the User's, and says `why`.
func (h Handlers) refuseLanguage(w http.ResponseWriter, r *http.Request, why httpx.Refusal, msg web.Message) {
	h.answerRefused(w, r, why, nil, func(f *profileForms) templ.Component {
		f.Language.Err = msg
		return nil
	})
}

// savedForms is each section of the Profile page as saved, in the Language of the page.
func (h Handlers) savedForms(ctx context.Context) (f profileForms, err error) {
	f.Language = LanguageForm{Language: web.LanguageOf(ctx)}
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

// page is the Profile page showing `forms`.
func (h Handlers) page(ctx context.Context, forms profileForms) (templ.Component, error) {
	email, err := h.Email(ctx)
	return profilePage(h.Clock.Now(), email, forms), err
}

// answerSaved answers a `section` saved, with a Notice: as htmx the `section`, shown as
// saved, and as a plain post the Profile page it lands on.
func (h Handlers) answerSaved(w http.ResponseWriter, r *http.Request, section templ.Component) {
	web.Answer{RedirectTo: "/profile", Notice: web.T(r.Context(), msgSaved), Fragment: section}.Write(w, r, h.Log)
}

// answerRefused answers a section refused, which saved nothing, with 422 and `why`, by
// field in `errs`: the Profile page with each section as saved but the one `show` sets as
// typed, or as htmx the section `show` returns. The Language has no section of its own to
// swap, so a refused one answers with the page.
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

// shownTargets is `t` as the Targets form shows it, only its tolerance until it is saved.
func shownTargets(t domain.Targets) TargetsForm {
	f := TargetsForm{Saved: t.Saved(), Values: map[string]string{}}
	for field, n := range t.ByField() {
		if f.Saved || field == domain.TargetTolerance {
			f.Values[field] = strconv.Itoa(n)
		}
	}
	return f
}

// SaveTargets saves the Targets posted, answering with the Targets section saved or
// refused as typed; a plain post lands on the Profile page.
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
	errs := map[string]string{}
	for field, problem := range problems {
		errs[field] = web.T(ctx, web.ProblemMessage(problem, numberProblems))
	}
	h.answerRefused(w, r, refusedTargets, errs, func(f *profileForms) templ.Component {
		f.Targets = TargetsForm{Values: typed, Errs: errs, Saved: f.Targets.Saved}
		return targetsForm(f.Targets)
	})
}

// shownSlotTimes is `t` as the times-of-day form shows it, as the Language writes a time,
// and whether a change waits for tomorrow, `changeWaits`.
func shownSlotTimes(ctx context.Context, t domain.SlotTimes, changeWaits bool) SlotTimesForm {
	f := SlotTimesForm{Values: map[string]string{}, ChangeWaits: changeWaits}
	for k, at := range t {
		f.Values[string(k)] = web.TimeOfDay(ctx, at)
	}
	return f
}

// SaveSlotTimes saves the times of day posted, answering with the times-of-day section
// saved or refused as typed; a plain post lands on the Profile page.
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

// SaveMealOutEstimate saves the Meal Out estimate posted, answering with the Meal Out
// estimate section saved or refused as typed; a plain post lands on the Profile page.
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
	h.answerRefused(w, r, refusedMealOut, mealOutErrs(ctx, problems), func(f *profileForms) templ.Component {
		typed.Problems = problems
		f.MealOutEstimate = typed
		return mealOutEstimateForm(f.MealOutEstimate)
	})
}

// mealOutAmounts are `n`'s amounts by the field of MealOutFields each is typed in.
func mealOutAmounts(n domain.Nutrition) map[string]domain.Amount {
	return map[string]domain.Amount{
		domain.MealOutKcal: n.Kcal, domain.MealOutProtein: n.Protein, domain.MealOutCarbs: n.Carbs,
		domain.MealOutFat: n.Fat, domain.MealOutFibre: n.Fibre, domain.MealOutSugar: n.Sugar,
	}
}

// MealOutFormOf is the section MealOutFields holding `n`, its fields named with `prefix`
// before them, nothing refused.
func MealOutFormOf(n domain.Nutrition, prefix string) MealOutForm {
	values := map[string]string{}
	for field, a := range mealOutAmounts(n) {
		if a.Known {
			values[field] = strconv.FormatFloat(a.Value, 'f', -1, 64)
		}
	}
	return MealOutForm{NutritionValues: values, Prefix: prefix}
}

// PostedMealOut is the section MealOutFields as posted in `r`, its fields named with
// `prefix` before them, as typed, nothing refused yet: domain.ParseMealOut reads
// its NutritionValues.
func PostedMealOut(r *http.Request, prefix string) MealOutForm {
	values := map[string]string{}
	for field := range mealOutAmounts(domain.Nutrition{}) {
		values[field] = strings.TrimSpace(r.PostFormValue(prefix + field))
	}
	return MealOutForm{NutritionValues: values, Prefix: prefix}
}

// mealOutErrs is why each value of a Meal Out is refused, by field, from `problems`, in
// the User's Language.
func mealOutErrs(ctx context.Context, problems map[string]domain.Problem) map[string]string {
	errs := map[string]string{}
	for field, problem := range problems {
		errs[field] = mealOutErr(ctx, problem)
	}
	return errs
}

// mealOutErr is why a value of a Meal Out is refused, `problem`, in the User's Language,
// or "" with no Problem.
func mealOutErr(ctx context.Context, problem domain.Problem) string {
	if problem == "" {
		return ""
	}
	return web.T(ctx, web.ProblemMessage(problem, numberProblems))
}

// SaveDietaryRestrictions saves the Dietary Restrictions posted, answering with their
// section as saved, normalised; a plain post lands on the Profile page.
func (h Handlers) SaveDietaryRestrictions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	exclusions, allergies, err := h.Service.SetDietaryRestrictions(ctx, r.PostFormValue("exclusions"), r.PostFormValue("allergies"))
	if err != nil {
		httpx.ServerError(w, r, h.Log, "save the User's exclusions and allergies", err)
		return
	}
	h.answerSaved(w, r, dietaryRestrictionsForm(DietaryRestrictionsForm{Exclusions: exclusions, Allergies: allergies}))
}

// SaveAppliances saves the kinds of appliance ticked, each with its note, answering with
// their section as saved; a plain post lands on the Profile page.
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

// SavePlanningBrief saves the Planning Brief posted, answering with its section as saved;
// a plain post lands on the Profile page.
func (h Handlers) SavePlanningBrief(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	brief, err := h.Service.SetPlanningBrief(ctx, r.PostFormValue("brief"))
	if err != nil {
		httpx.ServerError(w, r, h.Log, "save the User's Planning Brief", err)
		return
	}
	h.answerSaved(w, r, planningBriefForm(brief))
}
