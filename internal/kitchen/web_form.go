package kitchen

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"strings"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/web"
)

// CountForm is the Count sheet's body as shown.
type CountForm struct {
	// Query and Found are the search, shown until an Ingredient is chosen; Staple is the
	// Staple it named, if it found nothing else.
	Query  string
	Found  []domain.Ingredient
	Staple string
	// Ingredient is the one chosen, if any, and the rest its form: Believed is what
	// Dandori believes each Storage Location with Movements of it holds, Stated and Note
	// are as typed, and Errs why each field was refused, in the User's Language.
	Ingredient *domain.Ingredient
	Location   domain.StorageLocation
	Believed   map[domain.StorageLocation]domain.Quantity
	Stated     string
	Note       string
	Errs       map[string]string
	// Back is where it lands a browser without htmx.
	Back Back
}

// postedCountForm is the Count form posted in `r` for `ing`, as typed, with why each
// field was refused, by `problems`.
func postedCountForm(r *http.Request, ing domain.Ingredient, problems map[string]domain.Problem) CountForm {
	ctx := r.Context()
	f := CountForm{
		Ingredient: &ing, Location: domain.StorageLocation(r.PostFormValue("location")),
		Stated: strings.TrimSpace(r.PostFormValue("stated")), Note: r.PostFormValue("note"),
		Errs: map[string]string{}, Back: backOf(r.PostForm),
	}
	if _, refused := problems["location"]; refused {
		f.Errs["location"], f.Location = web.T(ctx, msgChooseWhere), ing.UsualLocation
	}
	if problem, refused := problems["stated"]; refused {
		f.Errs["stated"] = web.T(ctx, web.ProblemMessage(problem, problemMessages))
	}
	return f
}

// Back is where a Stock Item's Count or move lands a browser without htmx once saved.
type Back string

const (
	// BackToKitchen lands it where the Kitchen page's own Count and move do.
	BackToKitchen Back = ""
	// backToToday lands it on Today.
	backToToday Back = "/"
)

// backOf is the Back the form `values` came with: backToToday when they ask for it, and
// BackToKitchen whatever else they say, so no other page can be landed on.
func backOf(values url.Values) Back {
	if Back(values.Get("back")) == backToToday {
		return backToToday
	}
	return BackToKitchen
}

// MoveForm is the form that moves a Stock Item, as shown.
type MoveForm struct {
	Ingredient domain.Ingredient
	From       domain.StorageLocation
	// Believed is what Dandori believes each Storage Location holds of the Ingredient;
	// To, Quantity and Note are as typed, and Errs why each field was refused, in the
	// User's Language.
	Believed map[domain.StorageLocation]domain.Quantity
	To       domain.StorageLocation
	Quantity string
	Note     string
	Errs     map[string]string
	// Back is where it lands a browser without htmx.
	Back Back
}

// postedMoveForm is the form posted in `r` that moves `ing` from a Storage Location,
// which held `held`, as typed, with why each field was refused, by `problems`.
func postedMoveForm(r *http.Request, ing domain.Ingredient, from domain.StorageLocation, held map[domain.StorageLocation]domain.Quantity, problems map[string]domain.Problem) MoveForm {
	ctx := r.Context()
	f := MoveForm{
		Ingredient: ing, From: from, Believed: held, To: domain.StorageLocation(r.PostFormValue("to")),
		Quantity: strings.TrimSpace(r.PostFormValue("quantity")), Note: r.PostFormValue("note"),
		Back: backOf(r.PostForm),
	}
	f.Errs = moveErrs(ctx, problems, web.Tf(ctx, msgMoreThanHeld, web.Quantity(ctx, held[from], ing.Unit)), moveProblemMessages)
	if f.Errs["to"] != "" {
		f.To = ""
	}
	return f
}

// moveErrs is why each field of a move was refused, by `problems`, in the User's
// Language: `moreThanHeld` if it was more than is held, and `messages` for its quantity's
// other `problems`.
func moveErrs(ctx context.Context, problems map[string]domain.Problem, moreThanHeld string, messages map[domain.Problem]web.Message) map[string]string {
	errs := map[string]string{}
	if _, refused := problems["to"]; refused {
		errs["to"] = web.T(ctx, msgChooseDestination)
	}
	switch problem, refused := problems["quantity"]; {
	case problem == domain.MoreThanHeld:
		errs["quantity"] = moreThanHeld
	case refused:
		errs["quantity"] = web.T(ctx, web.ProblemMessage(problem, messages))
	}
	return errs
}

// PortionLotForm is the form that counts or moves a Portion Lot, as shown: PortionID is
// the id of one of them, which names the Lot, and HowMany, To and Note are as typed, with
// Errs why each field was refused, in the User's Language.
type PortionLotForm struct {
	PortionID         int64
	Lot               domain.PortionLot
	HowMany, To, Note string
	Errs              map[string]string
}

// postedLotForm is the form posted in `r` for `lot`, one of whose Portions is
// `portionID`, as typed in `field`.
func postedLotForm(r *http.Request, portionID int64, lot domain.PortionLot, field string) PortionLotForm {
	return PortionLotForm{
		PortionID: portionID, Lot: lot, HowMany: strings.TrimSpace(r.PostFormValue(field)),
		To: r.PostFormValue("to"), Note: r.PostFormValue("note"), Errs: map[string]string{},
	}
}

// PortionsForm is the Add Portions form as shown: every field as typed, by field, and why
// each field was refused, in the User's Language.
type PortionsForm struct {
	Name, HowMany, Note string
	Location            domain.StorageLocation
	Nutrition           ingredients.NutritionForm
	// Errs are why the name, how many and location are refused.
	Errs map[string]string
}

// postedPortions is the Add Portions form posted in `r`, as typed: its fields by field,
// the values' included for domain.ParsePortions, and the values' section.
func postedPortions(r *http.Request) (map[string]string, ingredients.NutritionForm) {
	nutrition := ingredients.PostedNutrition(r)
	typed := maps.Clone(nutrition.Values)
	for _, field := range []string{"name", "how_many", "note"} {
		typed[field] = strings.TrimSpace(r.PostFormValue(field))
	}
	typed["location"] = r.PostFormValue("location")
	return typed, nutrition
}

// refusedPortionsForm is the Add Portions form as `typed`, its values' section
// `nutrition`, with why each field was refused, by `problems`.
func refusedPortionsForm(ctx context.Context, typed map[string]string, nutrition ingredients.NutritionForm, problems map[string]domain.Problem) PortionsForm {
	f := PortionsForm{
		Name: typed["name"], HowMany: typed["how_many"], Note: typed["note"], Location: domain.StorageLocation(typed["location"]),
		Nutrition: nutrition.Refuse(ctx, problems), Errs: map[string]string{},
	}
	if _, refused := problems["name"]; refused {
		f.Errs["name"] = web.T(ctx, msgPortionNameRequired)
	}
	if problem, refused := problems["how_many"]; refused {
		f.Errs["how_many"] = web.T(ctx, web.ProblemMessage(problem, howManyProblemMessages))
	}
	if _, refused := problems["location"]; refused {
		f.Errs["location"], f.Location = web.T(ctx, msgChooseWhere), ""
	}
	return f
}

// refusedFields are the fields `f` refused, in the order the form shows them, for the Add
// Portions page's ErrorSummary.
func (f PortionsForm) refusedFields(ctx context.Context) []web.RefusedField {
	var refusedFields []web.RefusedField
	refuse := func(id string, label web.Message) {
		if err := f.Errs[id]; err != "" {
			refusedFields = append(refusedFields, web.RefusedField{ID: id, Label: web.T(ctx, label), Err: err})
		}
	}
	refuse("name", msgPortionName)
	refuse("how_many", msgHowMany)
	refuse("location", msgPortionWhere)
	return append(refusedFields, f.Nutrition.RefusedFields(ctx, func(field string) string { return field })...)
}

// refusedErrs are why each field of `f` was refused, by field, its values' included.
func (f PortionsForm) refusedErrs() map[string]string {
	errs := maps.Clone(f.Errs)
	maps.Copy(errs, f.Nutrition.Errs)
	return errs
}
