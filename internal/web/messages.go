package web

import (
	"context"

	"github.com/simopzz/dandori/internal/domain"
)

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
	msgStartAgain     = Message{En: "Start again", It: "Ricomincia"}
	msgLeaveDemo      = Message{En: "Leave the demo", It: "Esci dalla demo"}
	msgBackToDemo     = Message{En: "Back to the demo", It: "Torna alla demo"}
)

var (
	msgPrivacyPageTitle = Message{En: "Privacy · Dandori", It: "Privacy · Dandori"}
	msgPrivacyLede      = Message{
		En: "What Dandori's front page and its demo record when you visit them.",
		It: "Cosa registrano la pagina iniziale di Dandori e la sua demo quando le visiti.",
	}
	msgRecorded         = Message{En: "What's recorded", It: "Cosa viene registrato"}
	msgRecordedRequests = Message{
		En: "Each request: when it came, the page it asked for, how it was answered, and which browser and languages your browser says you use. On the front page, also the site whose link you followed: its name, such as linkedin.com, never the page. Your IP address is not recorded.",
		It: "Ogni richiesta: quando è arrivata, la pagina richiesta, com'è stata la risposta, e quale browser e quali lingue il tuo browser dice che usi. Nella pagina iniziale, anche il sito da cui arrivi: il suo nome, come linkedin.com, mai la pagina. Il tuo indirizzo IP non viene registrato.",
	}
	msgRecordedCounts = Message{
		En: "The demo also counts the kitchens it lends, and how many of them log a Meal Out, ask for a Plan and decide on a Plan Proposal, without saying which. While you have a Demo Kitchen it holds your IP address in memory, so one network can't take them all, and forgets it when the kitchen goes back.",
		It: "La demo conta anche le cucine che presta, e quante registrano un Pasto Fuori, chiedono un Piano e decidono su una Proposta di Piano, senza dire quali. Finché hai una Cucina Demo tiene il tuo indirizzo IP in memoria, perché una sola rete non le prenda tutte, e lo dimentica quando la cucina torna indietro.",
	}
	msgKeptWhere     = Message{En: "Where, and for how long", It: "Dove, e per quanto"}
	msgKeptWhereText = Message{
		En: "In Grafana Cloud, in Germany, for 14 days. The server also keeps a log of its own errors, without your IP address.",
		It: "Su Grafana Cloud, in Germania, per 14 giorni. Anche il server tiene un registro dei propri errori, senza il tuo indirizzo IP.",
	}
	msgWhatYouChange     = Message{En: "What you change in the demo", It: "Quello che cambi nella demo"}
	msgWhatYouChangeText = Message{
		En: "It stays in your Demo Kitchen until the kitchen is put back as it was, for good: when you leave or start again, or after you've been away, about an hour at most.",
		It: "Resta nella tua Cucina Demo finché la cucina non viene rimessa com'era, per sempre: quando esci o ricominci, o quando non la usi, dopo un'ora circa al massimo.",
	}
	msgCookies     = Message{En: "Cookies", It: "Cookie"}
	msgCookiesText = Message{
		En: "The demo's cookies tell it which kitchen is yours: it can't work without them. The others only make the pages work, such as remembering your Language and where you are in the guide. None is for counting visits, and no other company's script runs on these pages.",
		It: "I cookie della demo le dicono qual è la tua cucina: senza, non può funzionare. Gli altri servono solo a far funzionare le pagine, come ricordare la tua lingua e a che punto sei della guida. Nessuno serve a contare le visite, e in queste pagine non c'è nessuno script di altre aziende.",
	}
	msgContact     = Message{En: "Questions", It: "Domande"}
	msgContactLink = Message{En: "Write to me through simopzz.dev", It: "Scrivimi tramite simopzz.dev"}
)

var (
	Privacy    = Message{En: "Privacy", It: "Privacy"}
	TryTheDemo = Message{En: "Try the demo", It: "Prova la demo"}
	msgVersion = Message{En: "Version %s", It: "Versione %s"}
)

// What the pages say answers Runs where RulesAnswer. PlanChecksAreReal follows
// ScriptStandsIn where there is a Plan.
var (
	ScriptStandsIn = Message{
		En: "In this demo a script stands in for the AI model.",
		It: "In questa demo uno script fa le veci del modello di IA.",
	}
	PlanChecksAreReal = Message{
		En: "The checks on the plan are the real ones.",
		It: "I controlli sul piano sono quelli veri.",
	}
)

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

var problems = map[domain.Problem]Message{
	domain.Required:   {En: "Required.", It: "Obbligatorio."},
	domain.NotANumber: {En: "Type a number.", It: "Scrivi un numero."},
	domain.Negative:   {En: "Can't be below 0.", It: "Non può essere sotto 0."},
	domain.TooPrecise: {En: "One decimal place at most.", It: "Al massimo un decimale."},
	domain.NotATime:   {En: "Type a time, like 1:00 pm or 13:00.", It: "Scrivi un'ora, come 13:00."},
	domain.NotADate:   {En: "Type a date, like 11/02/2026.", It: "Scrivi una data, come 02/11/2026."},
}

// ProblemMessage takes a field's own wording from `fieldMessages`, if it has one.
func ProblemMessage(problem domain.Problem, fieldMessages map[domain.Problem]Message) Message {
	if m, ok := fieldMessages[problem]; ok {
		return m
	}
	return problems[problem]
}

var SlotKindNames = map[domain.SlotKind]Message{
	domain.Breakfast: {En: "breakfast", It: "colazione"},
	domain.Lunch:     {En: "lunch", It: "pranzo"},
	domain.Snack:     {En: "snack", It: "spuntino"},
	domain.Dinner:    {En: "dinner", It: "cena"},
}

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

// SlotKindChoices are in day order.
func SlotKindChoices(ctx context.Context) []Choice {
	choices := kindChoices(ctx, domain.SlotKinds, SlotKindNames)
	for i := range choices {
		choices[i].Slot = true
	}
	return choices
}

// ApplianceKindChoices are in the list's order.
func ApplianceKindChoices(ctx context.Context) []Choice {
	return kindChoices(ctx, domain.ApplianceKinds, ApplianceKindNames)
}

func kindChoices[K ~string](ctx context.Context, all []K, names map[K]Message) []Choice {
	choices := make([]Choice, len(all))
	for i, k := range all {
		choices[i] = Choice{Value: string(k), Label: T(ctx, names[k]), Icon: string(k)}
	}
	return choices
}

// TimesCount is how many of something alike, such as Portions of a Lot: "× 3".
var TimesCount = Message{En: "× %d", It: "× %d"}

// InLocations are each written in full, as Italian takes each Storage Location with its
// own preposition.
var InLocations = map[domain.StorageLocation]Message{
	domain.Pantry:  {En: "in the pantry", It: "in dispensa"},
	domain.Fridge:  {En: "in the fridge", It: "in frigo"},
	domain.Freezer: {En: "in the freezer", It: "nel congelatore"},
}

// ToLocations are each written in full, as Italian takes each Storage Location with its
// own preposition.
var ToLocations = map[domain.StorageLocation]Message{
	domain.Pantry:  {En: "to the pantry", It: "in dispensa"},
	domain.Fridge:  {En: "to the fridge", It: "in frigo"},
	domain.Freezer: {En: "to the freezer", It: "nel congelatore"},
}

var unitQuantities = map[domain.Unit]Message{
	domain.Grams:       {En: "%s g", It: "%s g"},
	domain.Millilitres: {En: "%s ml", It: "%s ml"},
	domain.Pieces:      {En: "%s pieces", It: "%s pezzi"},
	domain.PortionUnit: {En: "%s", It: "%s"},
}

// msgOnePiece is one piece, which alone isn't plural.
var msgOnePiece = Message{En: "1 piece", It: "1 pezzo"}

func Quantity(ctx context.Context, q domain.Quantity, unit domain.Unit) string {
	if unit == domain.Pieces && q == domain.QuantityOf(1) {
		return T(ctx, msgOnePiece)
	}
	return Tf(ctx, unitQuantities[unit], Number(ctx, q.Number()))
}
