package recipes

import (
	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/web"
)

var (
	msgRecipes      = web.Message{En: "Recipes", It: "Ricette"}
	msgRecipesTitle = web.Message{En: "Recipes · Dandori", It: "Ricette · Dandori"}
	msgNoRecipes    = web.Message{En: "No Recipes yet.", It: "Ancora nessuna Ricetta."}
	msgSearch       = web.Message{En: "Search", It: "Cerca"}
	msgNoMatch      = web.Message{En: "No Recipe is like %s.", It: "Nessuna Ricetta somiglia a %s."}
	msgWith         = web.Message{En: "With %s", It: "Con %s"}
	msgShowAll      = web.Message{En: "Show every Recipe", It: "Mostra tutte le Ricette"}
	msgNoneLists    = web.Message{En: "No Recipe lists %s.", It: "Nessuna Ricetta usa %s."}
	msgWrite        = web.Message{En: "Write a Recipe", It: "Scrivi una Ricetta"}
	msgWriteTitle   = web.Message{En: "Write a Recipe · Dandori", It: "Scrivi una Ricetta · Dandori"}
	msgRecipeTitle  = web.Message{En: "%s · Dandori", It: "%s · Dandori"}
	msgAdded        = web.Message{En: "Added %s to the Recipe Library.", It: "%s aggiunta al Ricettario."}
	msgSave         = web.Message{En: "Save Recipe", It: "Salva la Ricetta"}
	msgSaved        = web.Message{En: "Saved %s.", It: "Salvata: %s."}
	msgEdit         = web.Message{En: "Edit", It: "Modifica"}
	msgEditHeading  = web.Message{En: "Edit a Recipe", It: "Modifica una Ricetta"}
	msgEditTitle    = web.Message{En: "Edit a Recipe · Dandori", It: "Modifica una Ricetta · Dandori"}
	msgDelete       = web.Message{En: "Delete", It: "Elimina"}
	msgDeleted      = web.Message{En: "Deleted %s.", It: "Eliminata: %s."}
	msgDeleteRecipe = web.Message{En: "Delete the Recipe", It: "Elimina la Ricetta"}
	msgDeleteAsk    = web.Message{En: "Delete the Recipe %s?", It: "Eliminare la Ricetta %s?"}
	msgInPlan       = web.Message{En: "%s is in a Plan or a Plan Proposal, so it can't be deleted.", It: "%s è in un Piano o in una Proposta di Piano, quindi non si può eliminare."}

	msgPaste          = web.Message{En: "Paste a recipe", It: "Incolla una ricetta"}
	msgPasteTitle     = web.Message{En: "Paste a recipe · Dandori", It: "Incolla una ricetta · Dandori"}
	msgPasteHint      = web.Message{En: "in any language", It: "in qualsiasi lingua"}
	msgRead           = web.Message{En: "Read it", It: "Leggila"}
	msgOnlyTheExample = web.Message{
		En: "The demo reads only this example, so you can't edit it. In the real app you can paste any recipe.",
		It: "La demo legge solo questo esempio, quindi non si può modificare. Nell'app vera puoi incollare qualsiasi ricetta.",
	}
	msgBeingRead = web.Message{
		En: "A recipe is already being read. Wait for it to finish.",
		It: "C'è già una ricetta in lettura. Aspetta che finisca.",
	}
	msgPasteRequired       = web.Message{En: "Paste a recipe to read.", It: "Incolla una ricetta da leggere."}
	msgPasteTooLong        = web.Message{En: "Paste at most %s characters; this is %s.", It: "Incolla al massimo %s caratteri; questa ne ha %s."}
	msgParseKind           = web.Message{En: "Reading a Recipe", It: "Lettura di una Ricetta"}
	msgRecipeDraftName     = web.Message{En: "Recipe Draft", It: "Bozza di Ricetta"}
	msgRecipeDraftTitle    = web.Message{En: "Recipe Draft · Dandori", It: "Bozza di Ricetta · Dandori"}
	msgWhatYouPasted       = web.Message{En: "What you pasted", It: "Cosa hai incollato"}
	msgAccept              = web.Message{En: "Add to the Recipe Library", It: "Aggiungi al Ricettario"}
	msgDiscard             = web.Message{En: "Discard", It: "Scarta"}
	msgDiscarded           = web.Message{En: "Discarded the Recipe Draft %s.", It: "Bozza di Ricetta scartata: %s."}
	msgDiscardDraft        = web.Message{En: "Discard the Recipe Draft", It: "Scarta la Bozza di Ricetta"}
	msgDiscardAsk          = web.Message{En: "Discard the Recipe Draft %s?", It: "Scartare la Bozza di Ricetta %s?"}
	msgRecipeDraftsToCheck = web.Message{En: "Recipe Drafts to check", It: "Bozze di Ricetta da controllare"}
	msgParsedOn            = web.Message{En: "read %s", It: "letta %s"}

	msgName        = web.Message{En: "Name", It: "Nome"}
	msgPortions    = web.Message{En: "Portions", It: "Porzioni"}
	msgActive      = web.Message{En: "Active time", It: "Tempo attivo"}
	msgTotal       = web.Message{En: "Total time", It: "Tempo totale"}
	msgMinutesUnit = web.Message{En: "minutes", It: "minuti"}
	msgSlotKinds   = web.Message{En: "Eaten at", It: "Si mangia a"}
	msgAppliances  = web.Message{En: "Appliances", It: "Elettrodomestici"}
	msgIngredient  = web.Message{En: "Ingredient", It: "Ingrediente"}
	msgQuantity    = web.Message{En: "Quantity", It: "Quantità"}
	msgStep        = web.Message{En: "Step", It: "Passaggio"}
	// msgOptional agrees in Italian with Steps and Appliances, the groups it hints.
	msgOptional = web.Message{En: "optional", It: "facoltativi"}

	msgIngredients   = web.Message{En: "Ingredients", It: "Ingredienti"}
	msgSteps         = web.Message{En: "Steps", It: "Passaggi"}
	msgPerPortion    = web.Message{En: "Per Portion", It: "Per Porzione"}
	msgAddIngredient = web.Message{En: "Add an Ingredient", It: "Aggiungi un Ingrediente"}
	msgAddStep       = web.Message{En: "Add a step", It: "Aggiungi un passaggio"}
	msgRemoveRow     = web.Message{En: "Remove", It: "Togli"}

	msgNew         = web.Message{En: "New", It: "Nuovo"}
	msgDidYouMean  = web.Message{En: "Did you mean %s?", It: "Intendevi %s?"}
	msgPick        = web.Message{En: "Use %s", It: "Usa %s"}
	msgUnitChanged = web.Message{
		En: "Give it in %s: Dandori doesn't convert.",
		It: "Indicala in %s: Dandori non converte.",
	}
	msgConfirmNew = web.Message{
		En: "Some Ingredients are new: check their values below, then save.",
		It: "Alcuni Ingredienti sono nuovi: controlla i loro valori qui sotto, poi salva.",
	}

	msgNameRequired      = web.Message{En: "Give it a name.", It: "Dalle un nome."}
	msgNameTaken         = web.Message{En: "You already have a Recipe with this name:", It: "Hai già una Ricetta con questo nome:"}
	msgPortionsRefused   = web.Message{En: "Must be a whole number of at least 1.", It: "Deve essere un numero intero, almeno 1."}
	msgPortionsTooLarge  = web.Message{En: "Must be at most 99.", It: "Deve essere al massimo 99."}
	msgMinutesRequired   = web.Message{En: "Say how many minutes.", It: "Indica quanti minuti."}
	msgMinutesRefused    = web.Message{En: "Must be a whole number of minutes.", It: "Deve essere un numero intero di minuti."}
	msgMinutesTooLarge   = web.Message{En: "Must be at most 10080 minutes.", It: "Deve essere al massimo 10080 minuti."}
	msgTotalAboveZero    = web.Message{En: "Must be more than 0.", It: "Deve essere più di 0."}
	msgAboveTotal        = web.Message{En: "Can't be more than the total minutes.", It: "Non può superare i minuti totali."}
	msgSlotKindsRequired = web.Message{En: "Choose at least one kind of Slot.", It: "Scegli almeno un tipo di Pasto."}
	msgNoIngredients     = web.Message{En: "List at least one Ingredient.", It: "Elenca almeno un Ingrediente."}

	msgMinutes  = web.Message{En: "%d min", It: "%d min"}
	msgKcalUnit = web.Message{En: "kcal", It: "kcal"}
	// msgPerPortionLower follows a Library line's calories, where the column's head
	// doesn't name what they are per.
	msgPerPortionLower = web.Message{En: "per Portion", It: "per Porzione"}
	msgGramsUnit       = web.Message{En: "g", It: "g"}
	msgCalories        = web.Message{En: "calories", It: "calorie"}
	msgProtein         = web.Message{En: "protein", It: "proteine"}
	msgCarbs           = web.Message{En: "carbs", It: "carboidrati"}
	msgFat             = web.Message{En: "fat", It: "grassi"}
	msgFibre           = web.Message{En: "fibre", It: "fibre"}
	msgSugar           = web.Message{En: "sugar", It: "zuccheri"}
	msgMakes           = web.Message{En: "Makes", It: "Dosi"}
	msgMakesValue      = web.Message{En: "%d Portions", It: "%d Porzioni"}
	msgMakesOne        = web.Message{En: "1 Portion", It: "1 Porzione"}
	msgActiveShort     = web.Message{En: "Active", It: "Attivi"}
	msgTotalShort      = web.Message{En: "Total", It: "Totale"}
	msgNeeds           = web.Message{En: "Needs", It: "Richiede"}
)

func fieldMessage(field string, problem domain.Problem) web.Message {
	switch {
	case field == "name":
		return msgNameRequired
	case field == "slots":
		return msgSlotKindsRequired
	case field == "ingredients":
		return msgNoIngredients
	case field == "portions" && problem == domain.TooLarge:
		return msgPortionsTooLarge
	case field == "portions":
		return msgPortionsRefused
	case problem == domain.Required:
		return msgMinutesRequired
	case problem == domain.TooLarge:
		return msgMinutesTooLarge
	case problem == domain.NotAboveZero:
		return msgTotalAboveZero
	case problem == domain.AboveTotal:
		return msgAboveTotal
	}
	return msgMinutesRefused
}

var quantityMessages = map[domain.Problem]web.Message{
	domain.Required:     {En: "Say how much.", It: "Indica quanto."},
	domain.NotAboveZero: {En: "Must be more than 0.", It: "Deve essere più di 0."},
	domain.NotWhole:     {En: "Whole grams and millilitres only.", It: "Solo grammi e millilitri interi."},
	domain.TooLarge:     {En: "Must be below 1000000.", It: "Deve essere sotto 1000000."},
}

var rowNameMessages = map[domain.Problem]web.Message{
	domain.Required:    {En: "Name the Ingredient.", It: "Indica l'Ingrediente."},
	domain.ListedTwice: {En: "Already listed in this Recipe.", It: "Già presente in questa Ricetta."},
}

// parseReasons are beside the reasons every Run can fail for.
var parseReasons = map[agent.FailureReason]web.Message{
	agent.NoResult: {En: "The model ended without a Recipe Draft.", It: "Il modello ha finito senza una Bozza di Ricetta."},
}

// submit_recipe's exchange is shared with the planner's draft_recipe, which has words of
// its own.
var (
	msgParseOpening       = web.Message{En: "Read this recipe. I sent what you pasted and the Ingredients you have.", It: "Leggi questa ricetta. Ho inviato quello che hai incollato e i tuoi Ingredienti."}
	msgARecipeDraft       = web.Message{En: "a Recipe Draft", It: "una Bozza di Ricetta"}
	msgWaitingForYou      = web.Message{En: "Waiting for you", It: "Ti aspetta"}
	msgRecipeReady        = web.Message{En: "The Recipe is ready to check.", It: "La Ricetta è pronta da controllare."}
	msgCheckRecipe        = web.Message{En: "Check the Recipe", It: "Controlla la Ricetta"}
	msgAddedWord          = web.Message{En: "Added", It: "Aggiunta"}
	msgDiscardedWord      = web.Message{En: "Discarded", It: "Scartata"}
	msgAsksRecipe         = web.Message{En: "Here is the Recipe:", It: "Ecco la Ricetta:"}
	msgRecipeFactsOfOne   = web.Message{En: "1 Portion, %d min active.", It: "1 Porzione, %d min di lavoro."}
	msgRecipeFacts        = web.Message{En: "%d Portions, %d min active.", It: "%d Porzioni, %d min di lavoro."}
	msgDraftedWord        = web.Message{En: "Drafted", It: "In bozza"}
	msgSavedToCheck       = web.Message{En: "Saved as a Recipe Draft for you to check.", It: "Salvata come Bozza di Ricetta da controllare."}
	msgAsksDraftRecipe    = web.Message{En: "Draft a new Recipe:", It: "Scrivi in bozza una nuova Ricetta:"}
	msgSavedAsRecipeDraft = web.Message{En: "Saved as a Recipe Draft.", It: "Salvata come Bozza di Ricetta."}
	msgSentBackWord       = web.Message{En: "Sent back", It: "Rimandata"}
	msgRecipeOneToFix     = web.Message{En: "It can't be saved yet: 1 thing to fix.", It: "Non si può ancora salvare: 1 cosa da sistemare."}
	msgRecipeToFix        = web.Message{En: "It can't be saved yet: %d things to fix.", It: "Non si può ancora salvare: %d cose da sistemare."}
	msgRecipeUnread       = web.Message{En: "It can't be saved as it is.", It: "Così com'è non si può salvare."}
)
