package ingredients

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/web"
)

// nutrients are the add form's nutritional value fields, in the order it shows them.
var nutrients = []string{"kcal", "protein", "carbs", "fat", "fibre", "sugar"}

// AddForm is the add form as shown: what was typed, and why it was refused by field in
// the User's Language.
type AddForm struct {
	Name, Unit, UsualLocation string
	// NutritionValues are the nutritional values as typed, by field.
	NutritionValues map[string]string
	UseFromFrozen   bool
	Staple          bool
	Errs            map[string]string
	// SuggestedName is the Ingredient the name typed is close to, which the User may have
	// meant; PickedName is the one they said they meant, which adds nothing.
	SuggestedName, PickedName string
	// Counting says the User is adding it to count it, from a Count's offer.
	Counting bool
}

// EditForm is the edit form of the Ingredient ID, when it was posted and refused: the
// form as typed, and why it was refused, by field, or why the Ingredient wasn't deleted.
type EditForm struct {
	ID int64
	AddForm
	DeleteErr string
	// RecipesListIt says it was refused because Recipes list it, so the form links
	// to them.
	RecipesListIt bool
}

// editFormOf is the edit form of `ing` as it is, before anything is typed.
func editFormOf(ing domain.Ingredient) EditForm {
	return EditForm{ID: ing.ID, AddForm: AddForm{
		Name: ing.Name, Unit: string(ing.Unit), UsualLocation: string(ing.UsualLocation), UseFromFrozen: ing.UseFromFrozen, Staple: ing.Staple, NutritionValues: NutritionFormValues(ing.Nutrition),
	}}
}

// NutritionFormValues is `n` as its fields show it, by field, an unknown value blank.
func NutritionFormValues(n domain.Nutrition) map[string]string {
	values := map[string]string{}
	for field, a := range map[string]domain.Amount{
		"kcal": n.Kcal, "protein": n.Protein, "carbs": n.Carbs, "fat": n.Fat, "fibre": n.Fibre, "sugar": n.Sugar,
	} {
		if a.Known {
			values[field] = strconv.FormatFloat(a.Value, 'f', -1, 64)
		}
	}
	return values
}

// parseAddForm reads the add form posted in `r` as an Ingredient, and the form as typed
// with why each field is refused, if any is.
func parseAddForm(r *http.Request) (domain.Ingredient, AddForm) {
	ctx := r.Context()
	f := AddForm{
		Name:          strings.TrimSpace(r.PostFormValue("name")),
		Unit:          r.PostFormValue("unit"),
		UsualLocation: r.PostFormValue("usual"),
		UseFromFrozen: r.PostFormValue("use_from_frozen") != "",
		Staple:        r.PostFormValue("staple") != "",
		Counting:      r.PostFormValue("counting") != "",
	}
	f.NutritionValues = PostedNutrition(r)
	nutrition, problems := domain.ParseNutrition(f.NutritionValues)
	f.Errs = NutritionErrs(ctx, problems)
	ing := domain.Ingredient{
		Name: f.Name, Unit: domain.Unit(f.Unit), UsualLocation: domain.StorageLocation(f.UsualLocation), UseFromFrozen: f.UseFromFrozen, Staple: f.Staple,
		Nutrition: nutrition,
	}
	for field, problem := range ing.Problems() {
		if _, refused := f.Errs[field]; refused {
			continue
		}
		f.Errs[field] = web.T(ctx, ProblemMessage(field, problem))
	}
	return ing, f
}

// PostedNutrition is the nutritional values posted in `r` as typed, by field.
func PostedNutrition(r *http.Request) map[string]string { return PostedNutritionWithPrefix(r, "") }

// PostedNutritionWithPrefix is PostedNutrition of the fields named with `prefix` before
// them, by field without it.
func PostedNutritionWithPrefix(r *http.Request, prefix string) map[string]string {
	values := map[string]string{}
	for _, field := range nutrients {
		values[field] = strings.TrimSpace(r.PostFormValue(prefix + field))
	}
	return values
}

// NutritionErrs is why each nutritional value is refused, by field, in the User's
// Language, from `problems`, which may hold other fields too.
func NutritionErrs(ctx context.Context, problems map[string]domain.Problem) map[string]string {
	errs := map[string]string{}
	for _, field := range nutrients {
		if problem, refused := problems[field]; refused {
			errs[field] = web.T(ctx, web.ProblemMessage(problem, problemMessages))
		}
	}
	return errs
}

// RefusedFields are those of `errs`, the refused fields of NewIngredientFields or
// NutritionFields, in the order they show them, each linking to the id `named` gives it.
func RefusedFields(ctx context.Context, named func(string) string, errs map[string]string) []web.RefusedField {
	var refusedFields []web.RefusedField
	refuse := func(field string, label web.Message) {
		if err := errs[field]; err != "" {
			refusedFields = append(refusedFields, web.RefusedField{ID: named(field), Label: web.T(ctx, label), Err: err})
		}
	}
	refuse("unit", msgUnit)
	refuse("usual", msgUsual)
	refuse("use_from_frozen", msgUseFromFrozen)
	for _, field := range nutrients {
		refuse(field, nutrientNames[field])
	}
	return refusedFields
}

// ProblemMessage says why `field` of an Ingredient is refused for `problem`.
func ProblemMessage(field string, problem domain.Problem) web.Message {
	switch field {
	case "name":
		return msgNameRequired
	case "unit":
		return msgUnitRequired
	case "usual":
		return msgUsualRequired
	case "use_from_frozen":
		return msgUseFromFrozenRequired
	}
	return web.ProblemMessage(problem, problemMessages)
}
