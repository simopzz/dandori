package story

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/simopzz/dandori/internal/domain"
)

type words struct{ en, it string }

func (w words) in(language domain.Language) string {
	if language == domain.Italian {
		return w.it
	}
	return w.en
}

// storyIngredient's values are per 100 g or ml, or per piece, in whole numbers, which
// every Language's forms read the same.
type storyIngredient struct {
	name                                    words
	unit                                    domain.Unit
	usual                                   domain.StorageLocation
	kcal, protein, carbs, fat, fibre, sugar string
	staple, frozen                          bool
	// counted is found in its usual Storage Location when the User adds it, "" for none.
	counted string
}

func (ing storyIngredient) form(language domain.Language) url.Values {
	l := language
	f := url.Values{
		"name": {ing.name.in(l)}, "unit": {string(ing.unit)}, "usual": {string(ing.usual)},
		"kcal": {ing.kcal}, "protein": {ing.protein}, "carbs": {ing.carbs}, "fat": {ing.fat},
		"fibre": {ing.fibre}, "sugar": {ing.sugar},
		// Kept as named, should the form ask whether it is one already known.
		"confirm": {ing.name.in(l)},
	}
	if ing.staple {
		f.Set("staple", "on")
	}
	if ing.frozen {
		f.Set("use_from_frozen", "on")
	}
	if ing.counted != "" {
		f.Set("counting", "1")
	}
	return f
}

// recipeRow's ingredient is the English name.
type recipeRow struct{ ingredient, quantity string }

type storyRecipe struct {
	name                    words
	portions, active, total string
	slots, appliances       []string
	rows                    []recipeRow
	steps                   []words
}

func (r storyRecipe) form(language domain.Language, ingredients []storyIngredient) url.Values {
	l := language
	f := url.Values{
		"name": {r.name.in(l)}, "portions": {r.portions}, "active": {r.active}, "total": {r.total},
		"slots": r.slots, "appliances": r.appliances,
	}
	for _, s := range r.steps {
		f.Add("steps", s.in(l))
	}
	for i, row := range r.rows {
		f.Set(fmt.Sprintf("ing_name_%d", i), ingredientNamed(ingredients, row.ingredient).name.in(l))
		f.Set(fmt.Sprintf("ing_quantity_%d", i), row.quantity)
	}
	return f
}

func ingredientNamed(ingredients []storyIngredient, en string) storyIngredient {
	for _, ing := range ingredients {
		if ing.name.en == en {
			return ing
		}
	}
	panic("story: the story's catalogue has no Ingredient " + en)
}

// The regular User's catalogue, which their Italian twin reads in Italian.
var (
	regularIngredients = []storyIngredient{
		{name: words{"rolled oats", "fiocchi d'avena"}, unit: domain.Grams, usual: domain.Pantry, kcal: "380", protein: "13", carbs: "60", fat: "7", fibre: "10", sugar: "1", counted: "900"},
		{name: words{"greek yogurt", "yogurt greco"}, unit: domain.Grams, usual: domain.Fridge, kcal: "97", protein: "9", carbs: "4", fat: "5", fibre: "0", sugar: "4"},
		{name: words{"apple", "mela"}, unit: domain.Pieces, usual: domain.Pantry, kcal: "80", protein: "0", carbs: "21", fat: "0", fibre: "4", sugar: "16"},
		{name: words{"banana", "banana"}, unit: domain.Pieces, usual: domain.Pantry, kcal: "105", protein: "1", carbs: "27", fat: "0", fibre: "3", sugar: "14"},
		{name: words{"granola", "granola"}, unit: domain.Grams, usual: domain.Pantry, kcal: "450", protein: "10", carbs: "64", fat: "17", fibre: "7", sugar: "20", counted: "400"},
		{name: words{"chicken breast", "petto di pollo"}, unit: domain.Grams, usual: domain.Fridge, kcal: "120", protein: "23", carbs: "0", fat: "3", fibre: "0", sugar: "0", counted: "600"},
		{name: words{"turkey mince", "macinato di tacchino"}, unit: domain.Grams, usual: domain.Fridge, kcal: "150", protein: "20", carbs: "0", fat: "8", fibre: "0", sugar: "0"},
		{name: words{"salmon fillet", "filetto di salmone"}, unit: domain.Grams, usual: domain.Fridge, kcal: "208", protein: "20", carbs: "0", fat: "13", fibre: "0", sugar: "0"},
		{name: words{"eggs", "uova"}, unit: domain.Pieces, usual: domain.Fridge, kcal: "72", protein: "6", carbs: "0", fat: "5", fibre: "0", sugar: "0", counted: "6"},
		{name: words{"basmati rice", "riso basmati"}, unit: domain.Grams, usual: domain.Pantry, kcal: "350", protein: "8", carbs: "78", fat: "1", fibre: "1", sugar: "0", counted: "1000"},
		{name: words{"pasta", "pasta"}, unit: domain.Grams, usual: domain.Pantry, kcal: "355", protein: "12", carbs: "72", fat: "2", fibre: "3", sugar: "3", counted: "1000"},
		{name: words{"potatoes", "patate"}, unit: domain.Grams, usual: domain.Pantry, kcal: "77", protein: "2", carbs: "17", fat: "0", fibre: "2", sugar: "1"},
		{name: words{"red lentils", "lenticchie rosse"}, unit: domain.Grams, usual: domain.Pantry, kcal: "330", protein: "24", carbs: "50", fat: "2", fibre: "11", sugar: "2", counted: "500"},
		{name: words{"chickpeas", "ceci"}, unit: domain.Grams, usual: domain.Pantry, kcal: "120", protein: "7", carbs: "16", fat: "3", fibre: "6", sugar: "1"},
		{name: words{"kidney beans", "fagioli rossi"}, unit: domain.Grams, usual: domain.Pantry, kcal: "110", protein: "8", carbs: "16", fat: "1", fibre: "6", sugar: "0"},
		{name: words{"passata", "passata di pomodoro"}, unit: domain.Grams, usual: domain.Pantry, kcal: "30", protein: "1", carbs: "5", fat: "0", fibre: "2", sugar: "4"},
		{name: words{"courgette", "zucchina"}, unit: domain.Grams, usual: domain.Fridge, kcal: "17", protein: "1", carbs: "3", fat: "0", fibre: "1", sugar: "3"},
		{name: words{"spinach", "spinaci"}, unit: domain.Grams, usual: domain.Fridge, kcal: "23", protein: "3", carbs: "4", fat: "0", fibre: "2", sugar: "0"},
		{name: words{"onion", "cipolla"}, unit: domain.Pieces, usual: domain.Pantry, kcal: "44", protein: "1", carbs: "10", fat: "0", fibre: "2", sugar: "5"},
		{name: words{"frozen peas", "piselli surgelati"}, unit: domain.Grams, usual: domain.Freezer, kcal: "80", protein: "5", carbs: "14", fat: "0", fibre: "5", sugar: "5", frozen: true, counted: "750"},
		{name: words{"feta", "feta"}, unit: domain.Grams, usual: domain.Fridge, kcal: "264", protein: "14", carbs: "4", fat: "21", fibre: "0", sugar: "4"},
		{name: words{"almonds", "mandorle"}, unit: domain.Grams, usual: domain.Pantry, kcal: "580", protein: "21", carbs: "22", fat: "50", fibre: "12", sugar: "4", counted: "200"},
		{name: words{"olive oil", "olio d'oliva"}, unit: domain.Millilitres, usual: domain.Pantry, kcal: "820", protein: "0", carbs: "0", fat: "91", fibre: "0", sugar: "0", staple: true},
		{name: words{"salt", "sale"}, unit: domain.Grams, usual: domain.Pantry, kcal: "0", protein: "0", carbs: "0", fat: "0", fibre: "0", sugar: "0", staple: true},
		{name: words{"cumin", "cumino"}, unit: domain.Grams, usual: domain.Pantry, kcal: "375", protein: "18", carbs: "44", fat: "22", fibre: "11", sugar: "2", staple: true},
	}
	regularRecipes = []storyRecipe{
		{name: words{"Porridge with apple", "Porridge con mela"}, portions: "2", active: "5", total: "10", slots: []string{"breakfast"}, appliances: []string{"hob"},
			rows:  []recipeRow{{"rolled oats", "120"}, {"greek yogurt", "300"}, {"apple", "2"}},
			steps: []words{{"Simmer the oats in water.", "Cuoci l'avena in acqua."}, {"Top with yogurt and the apple, sliced.", "Aggiungi lo yogurt e la mela a fette."}}},
		{name: words{"Yogurt with granola", "Yogurt con granola"}, portions: "1", active: "2", total: "2", slots: []string{"breakfast", "snack"}, appliances: nil,
			rows:  []recipeRow{{"greek yogurt", "200"}, {"granola", "40"}, {"banana", "1"}},
			steps: []words{{"Spoon the granola and the banana over the yogurt.", "Versa la granola e la banana sullo yogurt."}}},
		{name: words{"Chicken with rice and courgette", "Pollo con riso e zucchine"}, portions: "4", active: "15", total: "35", slots: []string{"lunch", "dinner"}, appliances: []string{"hob"},
			rows:  []recipeRow{{"chicken breast", "600"}, {"basmati rice", "320"}, {"courgette", "600"}, {"olive oil", "20"}},
			steps: []words{{"Cook the rice.", "Cuoci il riso."}, {"Sear the chicken and the courgette in the oil.", "Rosola il pollo e le zucchine nell'olio."}}},
		{name: words{"Red lentil soup", "Zuppa di lenticchie rosse"}, portions: "4", active: "10", total: "40", slots: []string{"lunch", "dinner"}, appliances: []string{"hob"},
			rows:  []recipeRow{{"red lentils", "300"}, {"passata", "400"}, {"onion", "1"}, {"cumin", "5"}, {"olive oil", "20"}},
			steps: []words{{"Soften the onion in the oil with the cumin.", "Appassisci la cipolla nell'olio con il cumino."}, {"Simmer with the lentils and passata until soft.", "Cuoci con le lenticchie e la passata finché sono morbide."}}},
		{name: words{"Pasta with chickpeas", "Pasta e ceci"}, portions: "4", active: "10", total: "20", slots: []string{"lunch", "dinner"}, appliances: []string{"hob"},
			rows:  []recipeRow{{"pasta", "360"}, {"chickpeas", "400"}, {"passata", "400"}, {"olive oil", "20"}},
			steps: []words{{"Boil the pasta.", "Cuoci la pasta."}, {"Warm the chickpeas in the passata and toss.", "Scalda i ceci nella passata e condisci."}}},
		{name: words{"Salmon with potatoes and peas", "Salmone con patate e piselli"}, portions: "2", active: "10", total: "35", slots: []string{"lunch", "dinner"}, appliances: []string{"oven"},
			rows:  []recipeRow{{"salmon fillet", "300"}, {"potatoes", "500"}, {"frozen peas", "200"}, {"olive oil", "15"}},
			steps: []words{{"Roast the potatoes for 20 minutes.", "Arrostisci le patate per 20 minuti."}, {"Add the salmon and the peas, roast 12 minutes more.", "Aggiungi il salmone e i piselli, altri 12 minuti."}}},
		{name: words{"Turkey chilli", "Chili di tacchino"}, portions: "4", active: "15", total: "45", slots: []string{"lunch", "dinner"}, appliances: []string{"hob"},
			rows:  []recipeRow{{"turkey mince", "500"}, {"kidney beans", "400"}, {"passata", "500"}, {"onion", "1"}, {"cumin", "5"}, {"basmati rice", "240"}},
			steps: []words{{"Brown the mince with the onion.", "Rosola il macinato con la cipolla."}, {"Simmer with the beans, passata and cumin.", "Cuoci con i fagioli, la passata e il cumino."}, {"Serve over the rice.", "Servi sul riso."}}},
		{name: words{"Spinach and feta frittata", "Frittata di spinaci e feta"}, portions: "2", active: "10", total: "20", slots: []string{"lunch", "dinner"}, appliances: []string{"hob"},
			rows:  []recipeRow{{"eggs", "6"}, {"spinach", "200"}, {"feta", "100"}, {"potatoes", "300"}},
			steps: []words{{"Wilt the spinach.", "Fai appassire gli spinaci."}, {"Pour in the beaten eggs, crumble the feta over and cook through.", "Versa le uova sbattute, sbriciola la feta e cuoci."}}},
		{name: words{"Roasted chickpeas", "Ceci arrostiti"}, portions: "2", active: "5", total: "30", slots: []string{"snack"}, appliances: []string{"oven"},
			rows:  []recipeRow{{"chickpeas", "400"}, {"olive oil", "10"}, {"cumin", "3"}},
			steps: []words{{"Roast with the oil and cumin until crisp.", "Arrostisci con olio e cumino finché sono croccanti."}}},
		{name: words{"Apple with almonds", "Mela con mandorle"}, portions: "1", active: "2", total: "2", slots: []string{"snack"}, appliances: nil,
			rows:  []recipeRow{{"apple", "1"}, {"almonds", "25"}},
			steps: []words{{"Slice the apple and serve with the almonds.", "Taglia la mela e servila con le mandorle."}}},
	}
)

var (
	regularBrief = words{
		"Batch-cook dinners and eat them again at lunch the next day. Fish once a week. Quick breakfasts.",
		"Cucina le cene in quantità e mangiale di nuovo a pranzo il giorno dopo. Pesce una volta a settimana. Colazioni veloci.",
	}
	regularExclusions = words{"cream, mushrooms", "panna, funghi"}
	regularAllergies  = words{"peanuts", "arachidi"}
	regularNote       = words{
		"Less chicken this week, please: twice at most. And keep the lentil soup for the weekend.",
		"Meno pollo questa settimana, per favore: al massimo due volte. E tieni la zuppa di lenticchie per il fine settimana.",
	}
	regularSummaries = []words{
		{"A first week around four batch dinners, each eaten again at lunch, with porridge most mornings.", "Una prima settimana attorno a quattro cene in quantità, ciascuna mangiata di nuovo a pranzo, con il porridge quasi ogni mattina."},
		{"The same rhythm as last week, with the salmon on Thursday and the chilli twice.", "Lo stesso ritmo della settimana scorsa, con il salmone giovedì e il chili due volte."},
		{"Lighter lunches this week: the frittata and the soup take turns.", "Pranzi più leggeri questa settimana: la frittata e la zuppa si alternano."},
		{"Chicken on three dinners, the soup midweek, porridge and yogurt in turn.", "Pollo a tre cene, la zuppa a metà settimana, porridge e yogurt a turno."},
		{"Chicken twice at most, as you asked, and the lentil soup kept for the weekend.", "Pollo al massimo due volte, come hai chiesto, e la zuppa di lenticchie tenuta per il fine settimana."},
		{"Next week starts with the chicken, then fish on Wednesday.", "La prossima settimana comincia con il chili, poi pesce giovedì."},
	}
	replannedSummary = words{"The dinners move around Monday's Meal Out.", "Le cene si spostano attorno al Pasto Fuori di lunedì."}
	regularPaste     = words{
		"Banana bread\n\nServes 8. 3 ripe bananas, 250 g flour, 2 eggs, 80 g butter, 100 g sugar, 1 tsp baking soda.\nMash the bananas, mix everything, bake 50 minutes at 180 °C.",
		"Pane alla banana\n\nPer 8. 3 banane mature, 250 g di farina, 2 uova, 80 g di burro, 100 g di zucchero, 1 cucchiaino di bicarbonato.\nSchiaccia le banane, mescola tutto, inforna 50 minuti a 180 °C.",
	}
	regularFailedPaste = words{
		"Grandma's lasagne\n\nThe one with the béchamel, for 6.",
		"Lasagne della nonna\n\nQuella con la besciamella, per 6.",
	}
	regularLasagne = words{"Lasagne", "Lasagne"}
)

// Once Friday's dinner is a Meal Out, these leave the demo's script nothing but the
// frozen lasagne for Thursday's lunch, and Friday's Recipe for Saturday's dinner.
var (
	// regularDinnerOnlyRecipe is Friday's Recipe, which could fill Thursday's
	// lunch otherwise.
	regularDinnerOnlyRecipe = words{"Turkey chilli", "Zuppa di lenticchie rosse"}
	// regularFrozenPortionEaten comes before the lasagne by name, as the script
	// takes them.
	regularFrozenPortionEaten = words{"Chicken with rice and courgette", "Chili di tacchino"}
	// regularUsedUpIngredient is the English name of what Monday's Meal Out left over,
	// enough to cook its dinner's Recipe on Thursday.
	regularUsedUpIngredient = map[domain.Language]string{domain.English: "pasta", domain.Italian: "eggs"}
)

// Stress texts: long, and one line unbroken.
var (
	stressBrief = strings.Repeat("Plan around my training: heavier dinners on Monday, Wednesday and Friday, lighter ones on the rest. "+
		"I cook on Sunday afternoons and on Wednesday evenings only, so batch everything into those two sessions. ", 4) +
		"Never repeat the same dinner two days running, and keep breakfasts under ten minutes."
	stressExclusions = "cream, mushrooms, coriander, blue cheese, anchovies, liver, tongue, tripe, radicchio, capers, aubergine, celery"
	stressAllergies  = "peanuts, tree nuts, sesame, shellfish, mustard"
	stressSummary    = "Small Portions all week, around Tuesday's Deviations."
	stressNotes      = []string{
		"Fewer lunches from the freezer. They taste tired by the third day.",
		"Too much rice. Swap some of it for potatoes. Keep the portions as they are.",
		"Breakfasts are fine, but the snacks repeat too often. Vary them. Use the yogurt before it goes off.",
		strings.Repeat("no-more-than-two-batch-dinners-in-a-row-and-keep-the-soup-for-sunday-", 4) + "please-and-many-thanks-k",
		"Wednesday is too heavy. Move the chilli to Friday. Put the frittata on Wednesday instead. Keep Sunday as it is. Thanks.",
		"Less pasta overall. Two times at most.",
		"The salmon should be on the day of the Delivery, while it is fresh. Everything else can stay.",
		"Better. One more change: no frittata on Saturday. Use the chickpeas instead. Keep the portions smaller at lunch. And no snack on Sunday, I'm out.",
	}
)

// What the states table checks the twins' pages show, as each Language's pages say it.
var (
	seenMealOut        = words{"Meal Out", "Pasto Fuori"}
	seenNotPrepared    = words{"Not prepared", "Non preparato"}
	seenThawed         = words{"Thawed", "Scongelato"}
	seenFailed         = words{"Failed", "Fallita"}
	seenRecipeReady    = words{"The Recipe is ready to check.", "La Ricetta è pronta da controllare."}
	seenPlanReady      = words{"The new Plan is ready for you to decide.", "Il nuovo Piano è pronto: decidi tu."}
	seenWithRice       = words{"With basmati rice", "Con riso basmati"}
	seenNewInDraft     = words{"dried pasta", "pasta secca"}
	seenChanged        = words{"changed from the Plan", "modificato rispetto al Piano"}
	seenProposalWaits  = words{"A Plan Proposal for the current Cycle is waiting", "Una Proposta di Piano per il Ciclo in corso ti aspetta"}
	seenThawTonight    = words{"Thaw tonight Lasagne for lunch tomorrow", "Da scongelare stasera Lasagne per pranzo di domani"}
	seenLasagneChanged = words{"Lasagne changed from the Plan", "Lasagne modificato rispetto al Piano"}
	seenAsWritten      = words{"The Recipe as written", "La Ricetta come è scritta"}

	seenAssumedPortions = words{"2 prepared, 1 eaten", "2 preparate, 1 mangiata"}
)
