package profile

import (
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/web"
)

var (
	msgChooseLanguage = web.Message{En: "Choose your Language", It: "Scegli la tua lingua"}
	msgChooseTitle    = web.Message{En: "Language · Dandori", It: "Lingua · Dandori"}
	msgChooseLede     = web.Message{
		En: "Dandori speaks it on every page, and writes every Ingredient and Recipe in it.",
		It: "Dandori la parla in ogni pagina, e ci scrive ogni Ingrediente e Ricetta.",
	}
	msgChooseHint = web.Message{
		En: "You can change it on your Profile until you write your first food in it: an Ingredient, Recipe, Recipe Draft or Portion, or an exclusion or allergy.",
		It: "Puoi cambiarla nel tuo Profilo finché non ci scrivi il tuo primo alimento: un Ingrediente, una Ricetta, una Bozza di Ricetta o una Porzione, oppure un'esclusione o un'allergia.",
	}
	msgOpenRuns      = web.Message{En: "See your Runs", It: "Vedi le tue Run"}
	msgOnThisPage    = web.Message{En: "On this page", It: "In questa pagina"}
	msgLanguage      = web.Message{En: "Language", It: "Lingua"}
	msgContinue      = web.Message{En: "Continue", It: "Continua"}
	msgChooseOne     = web.Message{En: "Choose English or Italiano.", It: "Scegli English o Italiano."}
	msgLanguageStays = web.Message{
		En: "You have already written Ingredients, Recipes, Recipe Drafts, Portions, exclusions or allergies in this Language, so it stays.",
		It: "Hai già scritto Ingredienti, Ricette, Bozze di Ricetta, Porzioni, esclusioni o allergie in questa lingua, quindi resta questa.",
	}
	msgParsing = web.Message{
		En: "A recipe is being read in this Language, so it stays until that ends.",
		It: "Una ricetta è in lettura in questa lingua, quindi resta questa finché non finisce.",
	}
	msgProfile      = web.Message{En: "Profile", It: "Profilo"}
	msgProfileTitle = web.Message{En: "Profile · Dandori", It: "Profilo · Dandori"}
	msgSaved        = web.Message{En: "Profile saved.", It: "Profilo salvato."}
	// Each section's Save names it: each is saved on its own.
	msgSave                    = web.Message{En: "Save", It: "Salva"}
	msgSaveLanguage            = web.Message{En: "Save Language", It: "Salva la Lingua"}
	msgSaveTimes               = web.Message{En: "Save the times of day", It: "Salva gli orari"}
	msgSaveTargets             = web.Message{En: "Save Targets", It: "Salva gli Obiettivi"}
	msgSaveMealOut             = web.Message{En: "Save the Meal Out estimate", It: "Salva la stima di un Pasto Fuori"}
	msgSaveDietaryRestrictions = web.Message{En: "Save exclusions and allergies", It: "Salva esclusioni e allergie"}
	msgSaveAppliances          = web.Message{En: "Save appliances", It: "Salva gli elettrodomestici"}
	msgSaveBrief               = web.Message{En: "Save the Planning Brief", It: "Salva le indicazioni per la pianificazione"}
	msgTargets                 = web.Message{En: "Targets", It: "Obiettivi"}
	msgTargetsNeeded           = web.Message{
		En: "Planning needs your Targets.",
		It: "Per pianificare servono i tuoi Obiettivi.",
	}
	msgCarbsAndFat = web.Message{
		En: "Carbs and fat have no Target: they are shown, never aimed at.",
		It: "Carboidrati e grassi non hanno un Obiettivo: si mostrano, senza puntare a un valore.",
	}
	msgKcal              = web.Message{En: "Calories", It: "Calorie"}
	msgKcalHint          = web.Message{En: "kcal a day", It: "kcal al giorno"}
	msgTolerance         = web.Message{En: "Tolerance", It: "Tolleranza"}
	msgToleranceHint     = web.Message{En: "± %", It: "± %"}
	msgProtein           = web.Message{En: "Protein", It: "Proteine"}
	msgFibre             = web.Message{En: "Fibre", It: "Fibre"}
	msgSugar             = web.Message{En: "Sugar", It: "Zuccheri"}
	msgFloorHint         = web.Message{En: "g, at least", It: "g, almeno"}
	msgCeilingHint       = web.Message{En: "g, at most", It: "g, al massimo"}
	msgTimesOfDay        = web.Message{En: "Times of day", It: "Orari"}
	msgTimesFromTomorrow = web.Message{En: "New times apply from tomorrow.", It: "I nuovi orari valgono da domani."}
	msgAfter             = web.Message{En: "Must be after %s.", It: "Deve essere dopo l'ora di %s."}
	msgMealOut           = web.Message{En: "Meal Out estimate", It: "Stima di un Pasto Fuori"}
	msgMealOutHint       = web.Message{
		En: "What a Meal Out counts toward your Targets, unless you give it its own.",
		It: "Quanto conta un Pasto Fuori per i tuoi Obiettivi, se non gli dai una stima sua.",
	}
	msgCarbs    = web.Message{En: "Carbs", It: "Carboidrati"}
	msgFat      = web.Message{En: "Fat", It: "Grassi"}
	msgKcalUnit = web.Message{En: "kcal", It: "kcal"}
	msgGrams    = web.Message{En: "g", It: "g"}
	// msgFibreHint and msgSugarHint say fibre and sugar may be left blank.
	msgFibreHint = web.Message{En: "g, optional", It: "g, facoltative"}
	msgSugarHint = web.Message{En: "g, optional", It: "g, facoltativi"}
	// Each "optional" agrees with its field's label in Italian.
	msgExclusionsHint          = web.Message{En: "optional", It: "facoltativo"}
	msgAllergiesHint           = web.Message{En: "optional", It: "facoltative"}
	msgWishesHint              = web.Message{En: "optional", It: "facoltativi"}
	msgDietaryRestrictions     = web.Message{En: "Exclusions and allergies", It: "Esclusioni e allergie"}
	msgDietaryRestrictionsHint = web.Message{
		En: "One food per line, or separated by commas or semicolons. Every planning Run is told to leave them out.",
		It: "Un alimento per riga, o separati da virgole o punti e virgola. Ogni Run di pianificazione è tenuto a escluderli.",
	}
	msgExclusions     = web.Message{En: "Never eat", It: "Non mangio mai"}
	msgAllergies      = web.Message{En: "Allergies", It: "Allergie"}
	msgAppliances     = web.Message{En: "Appliances", It: "Elettrodomestici"}
	msgAppliancesHint = web.Message{
		En: "Tick the ones you own, with each one's model if you like. A Plan only uses Recipes your appliances can cook.",
		It: "Spunta quelli che hai, con il modello di ciascuno se vuoi. Un Piano usa solo Ricette che i tuoi elettrodomestici possono cucinare.",
	}
	msgAppliance = web.Message{En: "Appliance", It: "Elettrodomestico"}
	msgModel     = web.Message{En: "Model", It: "Modello"}
	msgModelHint = web.Message{En: "optional", It: "facoltativo"}
	// A note's placeholder, shown on a phone, where the column heads are hidden.
	msgModelPlaceholder = web.Message{En: "Model (optional)", It: "Modello (facoltativo)"}
	// A note's label, for a screen reader.
	msgModelOf   = web.Message{En: "Model of the %s", It: "Modello: %s"}
	msgBrief     = web.Message{En: "Planning Brief", It: "Indicazioni per la pianificazione"}
	msgBriefHint = web.Message{
		En: "Your lasting wishes for every Plan: variety, effort, what you enjoy. Every planning Run reads it and follows it as far as the rules of the Plan allow. Saving it starts no planning Run: it applies from the next one.",
		It: "I tuoi desideri durevoli per ogni Piano: varietà, impegno, cosa ti piace. Ogni Run di pianificazione li legge e li segue per quanto le regole del Piano lo permettono. Salvarli non avvia alcun Run: valgono dal prossimo.",
	}
	msgScriptReadsNoBrief = web.Message{
		En: "The demo's script doesn't read these wishes. In the real app, the AI model does.",
		It: "Lo script della demo non legge questi desideri. Nell'app vera, il modello di IA sì.",
	}
	msgWishes           = web.Message{En: "Wishes", It: "Desideri"}
	msgBriefPlaceholder = web.Message{
		En: "Low-care Recipes, about 15 active minutes",
		It: "Ricette che chiedono poca cura, circa 15 minuti attivi",
	}
	msgSigningIn       = web.Message{En: "Signing in", It: "Accesso"}
	msgSignedInAs      = web.Message{En: "Signed in as %s", It: "Accesso effettuato come %s"}
	msgSignOut         = web.Message{En: "Sign out", It: "Esci"}
	msgDemoKitchen     = web.Message{En: "Your Demo Kitchen", It: "La tua Cucina Demo"}
	msgDemoKitchenHint = web.Message{
		En: "Start again puts it back as you found it: what you changed goes. Leave the demo frees it for the next person.",
		It: "Ricomincia la rimette com'era quando l'hai trovata: quello che hai cambiato si perde. Esci dalla demo la lascia libera per chi viene dopo.",
	}
)

var numberProblems = map[domain.Problem]web.Message{
	domain.NotWhole:     {En: "Type a whole number.", It: "Scrivi un numero intero."},
	domain.NotAboveZero: {En: "Must be above 0.", It: "Deve essere sopra 0."},
	domain.TooLarge:     {En: "Must be below 10000.", It: "Deve essere sotto 10000."},
	domain.OutOfRange:   {En: "From 1 to 20.", It: "Da 1 a 20."},
}
