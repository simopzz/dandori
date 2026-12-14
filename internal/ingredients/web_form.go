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
		Name: ing.Name, Unit: string(ing.Unit), UsualLocation: string(ing.UsualLocation), UseFromFrozen: ing.UseFromFrozen, Staple: ing.Staple, NutritionValues: nutritionValues(ing.Nutrition),
	}}
}

// nutritionValues is `n` as its fields show it, by field, an unknown value blank.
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

// postedNutrition is the nutritional values posted, as typed, by field, each read
// by `get`.
func postedNutrition(get func(string) string) map[string]string {
	values := map[string]string{}
	for _, field := range nutrients {
		values[field] = strings.TrimSpace(get(field))
	}
	return values
}

// nutritionErrs is why each nutritional value is refused, by field, in the User's
// Language, from `problems`, which may hold other fields too.
func nutritionErrs(ctx context.Context, problems map[string]domain.Problem) map[string]string {
	errs := map[string]string{}
	for _, field := range nutrients {
		if problem, refused := problems[field]; refused {
			errs[field] = web.T(ctx, web.ProblemMessage(problem, problemMessages))
		}
	}
	return errs
}

// problemMessage says why `field` of an Ingredient is refused for `problem`.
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

// NutritionForm is a form's section of the six nutritional value fields, as
// NutritionFields shows it: the values as typed, by field, and why each was refused, in
// the User's Language.
type NutritionForm struct{ Values, Errs map[string]string }

// NutritionFormOf is the section holding `n`, nothing refused.
func NutritionFormOf(n domain.Nutrition) NutritionForm {
	return NutritionForm{Values: nutritionValues(n)}
}

// PostedNutrition is the section as posted in `r`, nothing refused yet.
func PostedNutrition(r *http.Request) NutritionForm {
	return NutritionForm{Values: postedNutrition(r.PostFormValue)}
}

// Refuse is `f` saying why each of its fields `problems` holds is refused, past those
// already refused; `problems` may hold other fields too.
func (f NutritionForm) Refuse(ctx context.Context, problems map[string]domain.Problem) NutritionForm {
	errs := nutritionErrs(ctx, problems)
	maps.Copy(errs, f.Errs)
	f.Errs = errs
	return f
}

// RefusedFields are the fields `f` refused, in the order it shows them, each linking to
// the id `named` gives it.
func (f NutritionForm) RefusedFields(ctx context.Context, named func(string) string) []web.RefusedField {
	var refusedFields []web.RefusedField
	for _, field := range nutrients {
		if err := f.Errs[field]; err != "" {
			refusedFields = append(refusedFields, web.RefusedField{ID: named(field), Label: web.T(ctx, nutrientNames[field]), Err: err})
		}
	}
	return refusedFields
}

// NewIngredientForm is a section of another form, as NewIngredientFields shows it: a new
// Ingredient's fields as typed, with why each was refused. Focus marks them as those a
// refused form hands the focus to.
type NewIngredientForm struct {
	Unit, UsualLocation   string
	Nutrition             NutritionForm
	UseFromFrozen, Staple bool
	// Errs are why the unit, usual Storage Location and use-from-frozen are refused.
	Errs  map[string]string
	Focus bool
	// UnitAttrs go on the unit's control, for the form to follow the unit chosen.
	UnitAttrs, UsualLocationAttrs templ.Attributes
	// problems are why the values typed didn't parse, for Refuse to say.
	problems map[string]domain.Problem
}

// NewIngredientFormOf is the section holding `ing`, nothing refused.
func NewIngredientFormOf(ing domain.Ingredient) NewIngredientForm {
	return NewIngredientForm{
		Unit: string(ing.Unit), UsualLocation: string(ing.UsualLocation), UseFromFrozen: ing.UseFromFrozen, Staple: ing.Staple,
		Nutrition: NutritionFormOf(ing.Nutrition),
	}
}

// PostedNewIngredient is the new Ingredient `name` as its section was posted, each field
// read by `get` under the name it has in NewIngredientFields: the Ingredient, and the
// section as typed, which Refuse says what is wrong with.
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

// Refuse is `f` saying why each of its fields is refused: those whose values didn't
// parse, then those `problems` holds, which may hold other fields too.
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

// Refused says some field of `f` is refused.
func (f NewIngredientForm) Refused() bool { return len(f.Errs) > 0 || len(f.Nutrition.Errs) > 0 }

// RefusedFields are the fields `f` refused, in the order it shows them, each linking to
// the id `named` gives it.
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
