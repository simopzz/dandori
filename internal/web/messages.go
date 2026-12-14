package web

import (
	"context"

	"github.com/simopzz/dandori/internal/domain"
)

// The shell's and the shared components' Messages.
var (
	msgToday          = Message{En: "Today", It: "Oggi"}
	msgCycle          = Message{En: "Cycle", It: "Ciclo"}
	msgRecipes        = Message{En: "Recipes", It: "Ricette"}
	msgKitchen        = Message{En: "Kitchen", It: "Cucina"}
	msgProfile        = Message{En: "Profile", It: "Profilo"}
	msgRuns           = Message{En: "Runs", It: "Run"}
	msgMainNav        = Message{En: "Main", It: "Principale"}
	msgLanguageSwitch = Message{En: "Language", It: "Lingua"}
	msgChange         = Message{En: "Change", It: "Modifica"}
	msgChooseAdd      = Message{En: "Choose what to add", It: "Scegli cosa aggiungere"}
	msgClose          = Message{En: "Close", It: "Chiudi"}
	msgBack           = Message{En: "Back", It: "Indietro"}
	msgCloseNotice    = Message{En: "Close notice", It: "Chiudi avviso"}
	msgErrorSummary   = Message{En: "Some fields need fixing:", It: "Alcuni campi sono da correggere:"}
	msgUnknown        = Message{En: "unknown", It: "non noto"}
	msgAtLeast        = Message{En: "at least", It: "almeno"}
	msgNew            = Message{En: "New", It: "Nuovo"}
	msgChanged        = Message{En: "changed", It: "modificato"}
)

// The error pages' Messages.
var (
	msgNotFoundTitle     = Message{En: "Nothing here", It: "Qui non c'è niente"}
	msgNotFoundPageTitle = Message{En: "Nothing here · Dandori", It: "Qui non c'è niente · Dandori"}
	msgNotFoundStamp     = Message{En: "Not found", It: "Non trovato"}
	msgNotFoundLede      = Message{
		En: "Nothing in your Dandori is at this address. What it led to may have been deleted, or the link may be mistyped.",
		It: "Nel tuo Dandori non c'è niente a questo indirizzo. Quello a cui portava potrebbe essere stato eliminato, o il link potrebbe essere sbagliato.",
	}
	msgRefusedTitle     = Message{En: "Refused", It: "Rifiutato"}
	msgRefusedPageTitle = Message{En: "Refused · Dandori", It: "Rifiutato · Dandori"}
	msgRefusedStamp     = Message{En: "Sent back", It: "Rimandato"}
	msgRefusedLede      = Message{
		En: "Dandori can't take this request as it was sent, so nothing was saved. Go back, reload the page and try again.",
		It: "Dandori non può accettare questa richiesta così com'è stata inviata, quindi non è stato salvato niente. Torna indietro, ricarica la pagina e riprova.",
	}
	msgFailedTitle     = Message{En: "Something went wrong", It: "Qualcosa è andato storto"}
	msgFailedPageTitle = Message{En: "Something went wrong · Dandori", It: "Qualcosa è andato storto · Dandori"}
	msgFailedStamp     = Message{En: "Failed", It: "Fallito"}
	msgFailedLede      = Message{
		En: "Dandori failed to answer this request. Try again in a moment.",
		It: "Dandori non è riuscito a rispondere a questa richiesta. Riprova tra poco.",
	}
	msgFailedTrace     = Message{En: "If it keeps failing", It: "Se continua a fallire"}
	msgFailedTraceHint = Message{
		En: "Quote this trace when you report it: it finds what went wrong in the server's log.",
		It: "Cita questa traccia quando lo segnali: serve a trovare cosa è andato storto nel log del server.",
	}
	msgGoToday  = Message{En: "Go to Today", It: "Vai a Oggi"}
	msgGoSignIn = Message{En: "Sign in", It: "Accedi"}
)

// problems say why a typed value is refused, the same for every field.
var problems = map[domain.Problem]Message{
	domain.Required:   {En: "Required.", It: "Obbligatorio."},
	domain.NotANumber: {En: "Type a number.", It: "Scrivi un numero."},
	domain.Negative:   {En: "Can't be below 0.", It: "Non può essere sotto 0."},
	domain.TooPrecise: {En: "One decimal place at most.", It: "Al massimo un decimale."},
	domain.NotATime:   {En: "Type a time, like 1:00 pm or 13:00.", It: "Scrivi un'ora, come 13:00."},
	domain.NotADate:   {En: "Type a date, like 11/02/2026.", It: "Scrivi una data, come 02/11/2026."},
}

// ProblemMessage says why a typed value is refused for `problem`: as `fieldMessages`
// says, a field's own wording, or else as every field does.
func ProblemMessage(problem domain.Problem, fieldMessages map[domain.Problem]Message) Message {
	if m, ok := fieldMessages[problem]; ok {
		return m
	}
	return problems[problem]
}

// SlotKindNames are each SlotKind's name, as a page shows it.
var SlotKindNames = map[domain.SlotKind]Message{
	domain.Breakfast: {En: "breakfast", It: "colazione"},
	domain.Lunch:     {En: "lunch", It: "pranzo"},
	domain.Snack:     {En: "snack", It: "spuntino"},
	domain.Dinner:    {En: "dinner", It: "cena"},
}

// ApplianceKindNames are each ApplianceKind's name, as a page shows it.
var ApplianceKindNames = map[domain.ApplianceKind]Message{
	domain.Oven:           {En: "oven", It: "forno"},
	domain.Hob:            {En: "hob", It: "piano cottura"},
	domain.Microwave:      {En: "microwave", It: "microonde"},
	domain.AirFryer:       {En: "air fryer", It: "friggitrice ad aria"},
	domain.PressureCooker: {En: "pressure cooker", It: "pentola a pressione"},
	domain.SlowCooker:     {En: "slow cooker", It: "slow cooker"},
	domain.Blender:        {En: "blender", It: "frullatore"},
	domain.FoodProcessor:  {En: "food processor", It: "robot da cucina"},
	domain.StandMixer:     {En: "stand mixer", It: "planetaria"},
	domain.Grill:          {En: "grill", It: "griglia"},
	domain.Toaster:        {En: "toaster", It: "tostapane"},
	domain.Steamer:        {En: "steamer", It: "vaporiera"},
}

// SlotKindChoices are the kinds of Slot as choices, each with its icon and colour, in
// day order.
func SlotKindChoices(ctx context.Context) []Choice {
	choices := kindChoices(ctx, domain.SlotKinds, SlotKindNames)
	for i := range choices {
		choices[i].Slot = true
	}
	return choices
}

// ApplianceKindChoices are the kinds of appliance as choices, in the list's order, each
// with its icon.
func ApplianceKindChoices(ctx context.Context) []Choice {
	return kindChoices(ctx, domain.ApplianceKinds, ApplianceKindNames)
}

// kindChoices are `all` as choices named by `names`, each with the icon named by
// its code.
func kindChoices[K ~string](ctx context.Context, all []K, names map[K]Message) []Choice {
	choices := make([]Choice, len(all))
	for i, k := range all {
		choices[i] = Choice{Value: string(k), Label: T(ctx, names[k]), Icon: string(k)}
	}
	return choices
}

// TimesCount is how many of something alike, such as Portions of a Lot: "× 3".
var TimesCount = Message{En: "× %d", It: "× %d"}

// InLocations say where in each Storage Location, as Italian takes each Storage Location
// with its own preposition.
var InLocations = map[domain.StorageLocation]Message{
	domain.Pantry:  {En: "in the pantry", It: "in dispensa"},
	domain.Fridge:  {En: "in the fridge", It: "in frigo"},
	domain.Freezer: {En: "in the freezer", It: "nel congelatore"},
}

// ToLocations say where a move went, as Italian takes each Storage Location with its
// own preposition.
var ToLocations = map[domain.StorageLocation]Message{
	domain.Pantry:  {En: "to the pantry", It: "in dispensa"},
	domain.Fridge:  {En: "to the fridge", It: "in frigo"},
	domain.Freezer: {En: "to the freezer", It: "nel congelatore"},
}

// unitQuantities write a quantity of each Unit.
var unitQuantities = map[domain.Unit]Message{
	domain.Grams:       {En: "%s g", It: "%s g"},
	domain.Millilitres: {En: "%s ml", It: "%s ml"},
	domain.Pieces:      {En: "%s pieces", It: "%s pezzi"},
	domain.PortionUnit: {En: "%s", It: "%s"},
}

// msgOnePiece is one piece, which alone isn't plural.
var msgOnePiece = Message{En: "1 piece", It: "1 pezzo"}

// Quantity is `q` of `unit` as the request's Language writes it.
func Quantity(ctx context.Context, q domain.Quantity, unit domain.Unit) string {
	if unit == domain.Pieces && q == domain.QuantityOf(1) {
		return T(ctx, msgOnePiece)
	}
	return Tf(ctx, unitQuantities[unit], Number(ctx, q.Number()))
}
