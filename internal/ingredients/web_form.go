package ingredients

import (
	"context"
	"maps"
	"net/http"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/web"
)

// nutrients are in the order the add form shows them.
var nutrients = []string{"kcal", "protein", "carbs", "fat", "fibre", "sugar"}

type AddForm struct {
	Name, Unit, UsualLocation string
	NutritionValues           map[string]string
	UseFromFrozen             bool
	Staple                    bool
	Errs                      map[string]string
	// SuggestedName is the Ingredient the name typed is close to, which the User may have
	// meant; PickedName is the one they said they meant, which adds nothing.
	SuggestedName, PickedName string
	// Counting says the User is adding it to count it, from a Count's offer.
	Counting bool
}

// EditForm's DeleteErr is why the Ingredient wasn't deleted.
type EditForm struct {
	ID int64
	AddForm
	DeleteErr string
	// RecipesListIt has the form link to the Recipes that list it.
	RecipesListIt bool
}

func editFormOf(ing domain.Ingredient) EditForm {
	return EditForm{ID: ing.ID, AddForm: AddForm{
		Name: ing.Name, Unit: string(ing.Unit), UsualLocation: string(ing.UsualLocation), UseFromFrozen: ing.UseFromFrozen, Staple: ing.Staple, NutritionValues: nutritionValues(ing.Nutrition),
	}}
}

// nutritionValues leaves an unknown value blank.
func nutritionValues(n domain.Nutrition) map[string]string {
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
	if r.PostFormValue("confirm") == f.Name {
		f.SuggestedName = r.PostFormValue("suggested") // still shown if another field is refused
	}
	f.NutritionValues = postedNutrition(r.PostFormValue)
	nutrition, problems := domain.ParseNutrition(f.NutritionValues)
	f.Errs = nutritionErrs(ctx, problems)
	ing := domain.Ingredient{
		Name: f.Name, Unit: domain.Unit(f.Unit), UsualLocation: domain.StorageLocation(f.UsualLocation), UseFromFrozen: f.UseFromFrozen, Staple: f.Staple,
		Nutrition: nutrition,
	}
	for field, problem := range ing.Problems() {
		if _, refused := f.Errs[field]; refused {
			continue
		}
		f.Errs[field] = web.T(ctx, problemMessage(field, problem))
	}
	return ing, f
}

func postedNutrition(get func(string) string) map[string]string {
	values := map[string]string{}
	for _, field := range nutrients {
		values[field] = strings.TrimSpace(get(field))
	}
	return values
}

// nutritionErrs' `problems` may hold other fields too.
func nutritionErrs(ctx context.Context, problems map[string]domain.Problem) map[string]string {
	errs := map[string]string{}
	for _, field := range nutrients {
		if problem, refused := problems[field]; refused {
			errs[field] = web.T(ctx, web.ProblemMessage(problem, problemMessages))
		}
	}
	return errs
}

func problemMessage(field string, problem domain.Problem) web.Message {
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

type NutritionForm struct{ Values, Errs map[string]string }

func NutritionFormOf(n domain.Nutrition) NutritionForm {
	return NutritionForm{Values: nutritionValues(n)}
}

func PostedNutrition(r *http.Request) NutritionForm {
	return NutritionForm{Values: postedNutrition(r.PostFormValue)}
}

// Refuse keeps the fields already refused. `problems` may hold other fields too.
func (f NutritionForm) Refuse(ctx context.Context, problems map[string]domain.Problem) NutritionForm {
	errs := nutritionErrs(ctx, problems)
	maps.Copy(errs, f.Errs)
	f.Errs = errs
	return f
}

// RefusedFields are in the order `f` shows them, each linking to the id `named` gives it.
func (f NutritionForm) RefusedFields(ctx context.Context, named func(string) string) []web.RefusedField {
	var refusedFields []web.RefusedField
	for _, field := range nutrients {
		if err := f.Errs[field]; err != "" {
			refusedFields = append(refusedFields, web.RefusedField{ID: named(field), Label: web.T(ctx, nutrientNames[field]), Err: err})
		}
	}
	return refusedFields
}

// Focus marks a NewIngredientForm's fields as those a refused form hands the focus to.
type NewIngredientForm struct {
	Unit, UsualLocation   string
	Nutrition             NutritionForm
	UseFromFrozen, Staple bool
	Errs                  map[string]string
	Focus                 bool
	// UnitAttrs go on the unit's control, for the form to follow the unit chosen.
	UnitAttrs, UsualLocationAttrs templ.Attributes
	// problems are why the values typed didn't parse, for Refuse to say.
	problems map[string]domain.Problem
}

func NewIngredientFormOf(ing domain.Ingredient) NewIngredientForm {
	return NewIngredientForm{
		Unit: string(ing.Unit), UsualLocation: string(ing.UsualLocation), UseFromFrozen: ing.UseFromFrozen, Staple: ing.Staple,
		Nutrition: NutritionFormOf(ing.Nutrition),
	}
}

// PostedNewIngredient reads each field by `get` under the name it has
// in NewIngredientFields.
func PostedNewIngredient(name string, get func(string) string) (domain.Ingredient, NewIngredientForm) {
	f := NewIngredientForm{
		Unit: get("unit"), UsualLocation: get("usual"), Staple: get("staple") != "",
		Nutrition: NutritionForm{Values: postedNutrition(get)},
	}
	f.UseFromFrozen = get("use_from_frozen") != "" && f.UsualLocation == string(domain.Freezer)
	nutrition, problems := domain.ParseNutrition(f.Nutrition.Values)
	f.problems = problems
	return domain.Ingredient{
		Name: name, Unit: domain.Unit(f.Unit), UsualLocation: domain.StorageLocation(f.UsualLocation), UseFromFrozen: f.UseFromFrozen, Staple: f.Staple,
		Nutrition: nutrition,
	}, f
}

// Refuse says first why values didn't parse, then what `problems` holds, which may hold
// other fields too.
func (f NewIngredientForm) Refuse(ctx context.Context, problems map[string]domain.Problem) NewIngredientForm {
	f.Nutrition = f.Nutrition.Refuse(ctx, f.problems).Refuse(ctx, problems)
	errs := map[string]string{}
	for _, field := range []string{"unit", "usual", "use_from_frozen"} {
		if problem, refused := problems[field]; refused {
			errs[field] = web.T(ctx, problemMessage(field, problem))
		}
	}
	maps.Copy(errs, f.Errs)
	f.Errs = errs
	return f
}

func (f NewIngredientForm) Refused() bool { return len(f.Errs) > 0 || len(f.Nutrition.Errs) > 0 }

// RefusedFields are in the order `f` shows them, each linking to the id `named` gives it.
func (f NewIngredientForm) RefusedFields(ctx context.Context, named func(string) string) []web.RefusedField {
	var refusedFields []web.RefusedField
	refuse := func(field string, label web.Message) {
		if err := f.Errs[field]; err != "" {
			refusedFields = append(refusedFields, web.RefusedField{ID: named(field), Label: web.T(ctx, label), Err: err})
		}
	}
	refuse("unit", msgUnit)
	refuse("usual", msgUsual)
	refuse("use_from_frozen", msgUseFromFrozen)
	return append(refusedFields, f.Nutrition.RefusedFields(ctx, named)...)
}
