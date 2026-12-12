package planning

import (
	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/web"
)

// The Cycle page's Messages, and opening and dropping a Cycle's.
var (
	msgCycle      = web.Message{En: "Cycle", It: "Ciclo"}
	msgCycleTitle = web.Message{En: "Cycle · Dandori", It: "Ciclo · Dandori"}
	msgDelivery   = web.Message{En: "Delivery", It: "Consegna"}
	msgWindow     = web.Message{En: "%s, %s to %s", It: "%s, dalle %s alle %s"}
	msgEndDate    = web.Message{En: "End date", It: "Data di fine"}
	msgNoCycle    = web.Message{
		En: "No Cycle is upcoming. Open one to plan the stretch your next Delivery has to last.",
		It: "Nessun Ciclo in arrivo. Aprine uno per pianificare il periodo che la prossima Consegna deve coprire.",
	}
	msgOpenCycle      = web.Message{En: "Open a Cycle", It: "Apri un Ciclo"}
	msgOpenCycleTitle = web.Message{En: "Open a Cycle · Dandori", It: "Apri un Ciclo · Dandori"}
	msgOpenHint       = web.Message{
		En: "A Cycle lasts until its end date: ten days after its Delivery unless you choose another, up to 14.",
		It: "Un Ciclo dura fino alla data di fine: dieci giorni dopo la Consegna, se non ne scegli un'altra, fino a 14.",
	}
	msgDeliveryDate = web.Message{En: "Delivery date", It: "Data della Consegna"}
	msgWindowFrom   = web.Message{En: "Window from", It: "Fascia dalle"}
	msgWindowTo     = web.Message{En: "Window to", It: "Fascia alle"}
	msgOptional     = web.Message{En: "optional", It: "facoltativa"}
	msgOpen         = web.Message{En: "Open the Cycle", It: "Apri il Ciclo"}
	msgOpened       = web.Message{En: "Cycle opened.", It: "Ciclo aperto."}
	msgUpcoming     = web.Message{En: "A Cycle is already upcoming. Drop it to open another.", It: "C'è già un Ciclo in arrivo. Eliminalo per aprirne un altro."}
	msgSeeUpcoming  = web.Message{En: "See the upcoming Cycle", It: "Vedi il prossimo Ciclo"}
	msgNoTargets    = web.Message{En: "Planning needs your Targets.", It: "Per pianificare servono i tuoi Obiettivi."}
	msgSetTargets   = web.Message{En: "Set your Targets", It: "Imposta i tuoi Obiettivi"}
	msgDropCycle    = web.Message{En: "Drop the Cycle", It: "Elimina il Ciclo"}
	msgDropAsk      = web.Message{En: "Drop the Cycle whose Delivery comes on %s?", It: "Eliminare il Ciclo con la Consegna di %s?"}
	msgDrop         = web.Message{En: "Drop", It: "Elimina"}
	msgDropped      = web.Message{En: "Cycle dropped.", It: "Ciclo eliminato."}
)

// The Kitchen Check's Messages, the planning Run's and the Plan Proposal's.
var (
	msgPlanCycle    = web.Message{En: "Plan the Cycle", It: "Pianifica il Ciclo"}
	msgKitchenCheck = web.Message{En: "Kitchen Check", It: "Controllo della cucina"}
	msgCheckTitle   = web.Message{En: "Kitchen Check · Dandori", It: "Controllo della cucina · Dandori"}
	msgCheckHint    = web.Message{
		En: "The Cycle of the Delivery on %s is planned from what the kitchen holds now. Count what has drifted, then plan.",
		It: "Il Ciclo della Consegna di %s è pianificato da ciò che la cucina contiene ora. Conta ciò che è cambiato, poi pianifica.",
	}
	msgConfirmAndPlan = web.Message{En: "Confirm the kitchen and plan", It: "Conferma la cucina e pianifica"}
	msgBusy           = web.Message{
		En: "Another planning Run is going, or a Plan Proposal is waiting for you. Plan once it is decided.",
		It: "C'è già un Run di pianificazione in corso, o una Proposta di Piano che ti aspetta. Pianifica quando sarà decisa.",
	}
	msgSeeCycle     = web.Message{En: "See the Cycle", It: "Vedi il Ciclo"}
	msgPlanProposal = web.Message{En: "Plan Proposal", It: "Proposta di Piano"}
	msgPortions     = web.Message{En: "%s: %d Portions", It: "%s: %d Porzioni"}
	msgOnePortion   = web.Message{En: "%s: 1 Portion", It: "%s: 1 Porzione"}
	msgPortionsAt   = web.Message{En: "%s: %d Portions at %s", It: "%s: %d Porzioni a %s"}
	msgOnePortionAt = web.Message{En: "%s: 1 Portion at %s", It: "%s: 1 Porzione a %s"}
	msgSize         = web.Message{En: "%s×", It: "%s×"}
	msgNameOn       = web.Message{En: "%s on %s", It: "%s di %s"}
	msgMinutes      = web.Message{En: "%d active of %d minutes", It: "%d attivi su %d minuti"}
	msgNoSlot       = web.Message{En: "No Slot", It: "Nessun Pasto"}
	msgSlots        = web.Message{En: "Slots", It: "Pasti"}
	msgPrepSessions = web.Message{En: "Prep Sessions", It: "Sessioni di preparazione"}
	msgToFreezer    = web.Message{En: "To the freezer at put-away", It: "Nel congelatore quando riponi la Consegna"}
	msgIngredients  = web.Message{En: "Ingredients", It: "Ingredienti"}
	msgPortionsHead = web.Message{En: "Portions", It: "Porzioni"}
	msgKcalUnit     = web.Message{En: "kcal", It: "kcal"}

	msgNothingToFreezer = web.Message{En: "Nothing to the freezer", It: "Niente nel congelatore"}

	msgPlanningKind = web.Message{En: "Planning a Cycle", It: "Pianificazione di un Ciclo"}
)

// Deciding on a Plan Proposal's Messages, the Plan's and a failed planning Run's.
var (
	msgApprove      = web.Message{En: "Approve", It: "Approva"}
	msgApproved     = web.Message{En: "Plan approved.", It: "Piano approvato."}
	msgPlanningNote = web.Message{En: "Planning Note", It: "Nota di pianificazione"}
	msgReject       = web.Message{En: "Reject", It: "Rifiuta"}
	msgRejected     = web.Message{En: "Plan Proposal rejected.", It: "Proposta di Piano rifiutata."}
	// Why approving a Plan Proposal was refused, by the hard rule it breaks now.
	msgStartsInThePast = web.Message{
		En: "This Plan Proposal starts at a Slot that has passed, so it can't be approved. Reject it with a Planning Note to have it planned again, or reject it and plan the Cycle again.",
		It: "Questa Proposta di Piano inizia da un Pasto già passato, quindi non può essere approvata. Rifiutala con una Nota di pianificazione per ripianificarla, oppure rifiutala e pianifica di nuovo il Ciclo.",
	}
	msgMoreThanHeld = web.Message{
		En: "This Plan Proposal needs more food than the kitchen holds, so it can't be approved. Reject it with a Planning Note to have it planned again, or reject it and plan the Cycle again.",
		It: "Questa Proposta di Piano richiede più cibo di quanto ce ne sia in cucina, quindi non può essere approvata. Rifiutala con una Nota di pianificazione per ripianificarla, oppure rifiutala e pianifica di nuovo il Ciclo.",
	}
	msgNoEveningToThaw = web.Message{
		En: "This Plan Proposal needs frozen food thawed on an evening that has passed, so it can't be approved. Reject it with a Planning Note to have it planned again, or reject it and plan the Cycle again.",
		It: "Questa Proposta di Piano richiede cibo surgelato da scongelare in una sera già passata, quindi non può essere approvata. Rifiutala con una Nota di pianificazione per ripianificarla, oppure rifiutala e pianifica di nuovo il Ciclo.",
	}
	msgSplitAfterPutAway = web.Message{
		En: "This Plan Proposal sends food to the freezer at put-away, and the Delivery is already put away, so it can't be approved. Reject it with a Planning Note to have it planned again, or reject it and plan the Cycle again.",
		It: "Questa Proposta di Piano mette cibo nel congelatore quando riponi la Consegna, che è già stata riposta, quindi non può essere approvata. Rifiutala con una Nota di pianificazione per ripianificarla, oppure rifiutala e pianifica di nuovo il Ciclo.",
	}
	msgApplianceNotOwned = web.Message{
		En: "This Plan Proposal needs an appliance your Profile doesn't list, so it can't be approved. Reject it with a Planning Note to have it planned again, or reject it and plan the Cycle again.",
		It: "Questa Proposta di Piano richiede un elettrodomestico che il tuo Profilo non elenca, quindi non può essere approvata. Rifiutala con una Nota di pianificazione per ripianificarla, oppure rifiutala e pianifica di nuovo il Ciclo.",
	}
	msgBreaksARule = web.Message{
		En: "This Plan Proposal no longer fits the kitchen as it is now, so it can't be approved. Reject it with a Planning Note to have it planned again, or reject it and plan the Cycle again.",
		It: "Questa Proposta di Piano non si adatta più alla cucina com'è ora, quindi non può essere approvata. Rifiutala con una Nota di pianificazione per ripianificarla, oppure rifiutala e pianifica di nuovo il Ciclo.",
	}
	msgPlanned     = web.Message{En: "This Cycle already has a Plan.", It: "Questo Ciclo ha già un Piano."}
	msgNothingLeft = web.Message{En: "Every Slot of this Cycle has passed: there's nothing left to plan.", It: "Tutti i Pasti di questo Ciclo sono passati: non resta nulla da pianificare."}
	msgFailed      = web.Message{En: "Planning failed: %s", It: "La pianificazione non è riuscita: %s"}
	msgSeeTrace    = web.Message{En: "See its Trace", It: "Vedi la Traccia"}
	msgPlanAgain   = web.Message{En: "Plan again", It: "Pianifica di nuovo"}

	msgAskForChanges = web.Message{En: "Ask for changes", It: "Chiedi modifiche"}
	msgAskHint       = web.Message{
		En: "Dandori plans the Cycle again from the next Slot, told your note. The Plan stays as it is until you approve the new Plan Proposal.",
		It: "Dandori pianifica di nuovo il Ciclo dal prossimo Pasto, seguendo la tua nota. Il Piano resta com'è finché non approvi la nuova Proposta di Piano.",
	}
	msgNoNote        = web.Message{En: "Say what to change.", It: "Scrivi cosa cambiare."}
	msgChangesFrom   = web.Message{En: "Changes from the Plan: %s", It: "Modifiche al Piano: %s"}
	msgPlanAgainHint = web.Message{
		En: "Dandori plans again, with or without a note. A note tells it what to change.",
		It: "Dandori pianifica di nuovo, con o senza una nota. Una nota gli dice cosa cambiare.",
	}
	msgPlanAroundIt     = web.Message{En: "Plan around it", It: "Pianifica di conseguenza"}
	msgPlanAroundItHint = web.Message{
		En: "Dandori plans the Cycle again from the next Slot, with or without a note. The Plan stays as it is until you approve the new Plan Proposal.",
		It: "Dandori pianifica di nuovo il Ciclo dal prossimo Pasto, con o senza una nota. Il Piano resta com'è finché non approvi la nuova Proposta di Piano.",
	}
	msgOneChangeAwaits = web.Message{En: "1 reported change awaits a Plan Proposal", It: "1 modifica segnalata attende una Proposta di Piano"}
	msgChangesAwait    = web.Message{En: "%d reported changes await a Plan Proposal", It: "%d modifiche segnalate attendono una Proposta di Piano"}
	msgChangesAwaitTag = web.Message{En: "Changes reported", It: "Modifiche segnalate"}

	msgOutOfDateTag  = web.Message{En: "Out of date", It: "Non aggiornato"}
	msgPlanOutOfDate = web.Message{
		En: "What carries over into this Cycle has changed since it was planned. Plan it again.",
		It: "Ciò che resta per questo Ciclo è cambiato da quando è stato pianificato. Pianificalo di nuovo.",
	}
	msgCheckKitchenFirst = web.Message{En: "Check the kitchen first", It: "Controlla prima la cucina"}
	msgBeingPlannedTag   = web.Message{En: "Being planned", It: "In pianificazione"}
	msgSeeProgress       = web.Message{En: "See progress", It: "Vedi l'avanzamento"}
	msgPlanningCycle     = web.Message{En: "Planning the Cycle of %s", It: "Pianificazione del Ciclo del %s"}
)

// The Messages of the links between the current and the upcoming Cycle.
var (
	msgCycles             = web.Message{En: "Cycles", It: "Cicli"}
	msgCurrentDates       = web.Message{En: "Current Cycle · %s", It: "Ciclo in corso · %s"}
	msgUpcomingDates      = web.Message{En: "Upcoming Cycle · %s", It: "Prossimo ciclo · %s"}
	msgProposalWaitingTag = web.Message{En: "Plan Proposal waiting", It: "Proposta di Piano in attesa"}
	msgFailedTag          = web.Message{En: "Failed", It: "Fallita"} // as the Runs pages say it
)

// What cancelled a planning Run when the User didn't, on its page.
var (
	msgClosedBy     = web.Message{En: "The Delivery of %s arrived and closed its Cycle.", It: "La Consegna di %s è arrivata e ha chiuso il suo Ciclo."}
	msgCycleDropped = web.Message{En: "Its Cycle was dropped.", It: "Il suo Ciclo è stato eliminato."}
)

// What a Deviation did to a planning Run or its Plan Proposal, on the Run's page, %s
// being its deviationCauses.
var (
	msgProposalReplacedBy = web.Message{En: "Its Plan Proposal was replaced %s.", It: "La sua Proposta di Piano è stata sostituita %s."}
	msgRunCancelledBy     = web.Message{En: "It was cancelled %s.", It: "È stato annullato %s."}
)

// causeMessages name a Deviation as what replaced a Plan Proposal or cancelled a planning
// Run: `logged`, or `removed`.
type causeMessages struct{ logged, removed web.Message }

// of is `c`'s message for a Deviation logged, or `removed`.
func (c causeMessages) of(removed bool) web.Message {
	if removed {
		return c.removed
	}
	return c.logged
}

// deviationCauses name each kind of Deviation as what replaced a Plan Proposal or
// cancelled a planning Run, logged or removed, by its day and its Slot's name.
var deviationCauses = map[domain.DeviationKind]causeMessages{
	domain.MealOut: {
		web.Message{En: "by the Meal Out on %s, %s", It: "dal Pasto Fuori di %s, %s"},
		web.Message{En: "by removing the Meal Out on %s, %s", It: "togliendo il Pasto Fuori di %s, %s"},
	},
	domain.Skipped: {
		web.Message{En: "by the skipped Slot on %s, %s", It: "dal Pasto saltato di %s, %s"},
		web.Message{En: "by removing the skipped Slot on %s, %s", It: "togliendo il Pasto saltato di %s, %s"},
	},
	domain.Swapped: {
		web.Message{En: "by the swapped Slot on %s, %s", It: "dal Pasto sostituito di %s, %s"},
		web.Message{En: "by removing the swapped Slot on %s, %s", It: "togliendo il Pasto sostituito di %s, %s"},
	},
}

// discardCauses name a discard from a Portion Lot, by its name, as what replaced a Plan
// Proposal or cancelled a planning Run, logged or removed.
var discardCauses = causeMessages{
	web.Message{En: "by discarding %s", It: "buttando %s"},
	web.Message{En: "by removing the discard of %s", It: "togliendo lo scarto di %s"},
}

// What names a Count of a Portion Lot, by its name, where it is and its day, or a move of
// one, by its name, where it went and its day, as what replaced a Plan Proposal or
// cancelled a planning Run.
var (
	msgCountCause = web.Message{En: "by the Count of %s %s on %s", It: "dalla Conta di %s %s di %s"}
	msgMoveCause  = web.Message{En: "by the move of %s %s on %s", It: "dallo spostamento di %s %s di %s"}
)

// The Plan Proposal's soft misses' Messages, and the heads of its figures.
var (
	msgUnused       = web.Message{En: "%s: %d of %d left unused, %s", It: "%s: %d di %d non usate, %s"}
	msgMadeForAfter = web.Message{En: "%s: %d made for after the Cycle, %s", It: "%s: %d preparate per dopo il Ciclo, %s"}
	msgCaloriesWord = web.Message{En: "calories", It: "calorie"}
	msgProteinWord  = web.Message{En: "protein", It: "proteine"}
	msgFibreWord    = web.Message{En: "fibre", It: "fibre"}
	msgSugarWord    = web.Message{En: "sugar", It: "zuccheri"}

	msgCalories  = web.Message{En: "Calories, kcal", It: "Calorie, kcal"}
	msgProtein   = web.Message{En: "Protein, g", It: "Proteine, g"}
	msgFibre     = web.Message{En: "Fibre, g", It: "Fibre, g"}
	msgSugar     = web.Message{En: "Sugar, g", It: "Zuccheri, g"}
	msgAverage   = web.Message{En: "Average", It: "Media"}
	msgRange     = web.Message{En: "%s–%s", It: "%s–%s"}
	msgAtLeast   = web.Message{En: "at least", It: "almeno"}
	msgAtMost    = web.Message{En: "at most", It: "al massimo"}
	msgGramsUnit = web.Message{En: "g", It: "g"}
	msgUnderWord = web.Message{En: "under", It: "sotto"}
	msgOverWord  = web.Message{En: "over", It: "sopra"}
)

// planningReasons are why a planning Run fails beside the reasons every Run can; %s is
// what was said more, verbatim.
var planningReasons = map[agent.FailureReason]web.Message{
	agent.NoResult: {En: "The model ended without a Plan Proposal.", It: "Il modello ha finito senza una Proposta di Piano."},
	brokeHardRules: {
		En: "The planner submitted three Plans breaking hard rules:\n%s",
		It: "Il pianificatore ha proposto tre Piani che violano regole rigide:\n%s",
	},
}

// cycleProblems say why a field of opening a Cycle is refused, in its own words.
var cycleProblems = map[domain.Problem]web.Message{
	domain.NotAfterFrom:     {En: "Must be after the window's start.", It: "Deve essere dopo l'inizio della fascia."},
	domain.AlreadyEnded:     {En: "This window has already ended.", It: "Questa fascia è già finita."},
	domain.NotAfterDelivery: {En: "Must be after the Delivery's date.", It: "Deve essere dopo la data della Consegna."},
	domain.TooLong:          {En: "At most 14 days after the Delivery's date.", It: "Al massimo 14 giorni dopo la data della Consegna."},
}

// The pending Plan Proposal's Messages: the Cycle's header, the averages and soft misses,
// rejecting, and the days.
var (
	msgDates            = web.Message{En: "%s – %s", It: "%s – %s"}
	msgDays             = web.Message{En: "Days", It: "Giorni"}
	msgEarlierDay       = web.Message{En: "%d earlier day", It: "%d giorno precedente"}
	msgEarlierDays      = web.Message{En: "%d earlier days", It: "%d giorni precedenti"}
	msgMoreDay          = web.Message{En: "%d more day", It: "%d altro giorno"}
	msgMoreDays         = web.Message{En: "%d more days", It: "altri %d giorni"}
	msgEarlierNotes     = web.Message{En: "Earlier Planning Notes", It: "Note di pianificazione precedenti"}
	msgRejectHint       = web.Message{En: "With a note, Dandori plans again. Without one, it only rejects.", It: "Con una nota, Dandori pianifica di nuovo. Senza, rifiuta soltanto."}
	msgFromSlot         = web.Message{En: "%s, from %s", It: "%s, da %s in poi"}
	msgFromKind         = web.Message{En: "from %s", It: "da %s"}
	msgLegendCooks      = web.Message{En: "cooking at this Slot", It: "si cucina a questo Pasto"}
	msgLegendUnjudged   = web.Message{En: "a day planned from a later Slot, not judged", It: "un giorno pianificato da un Pasto successivo, non valutato"}
	msgOneChangeWaitsOn = web.Message{En: "1 reported change waits until you decide on the upcoming Cycle's Plan Proposal.", It: "1 modifica segnalata aspetta che tu decida sulla Proposta di Piano del prossimo ciclo."}
	msgChangesWaitOn    = web.Message{En: "%d reported changes wait until you decide on the upcoming Cycle's Plan Proposal.", It: "%d modifiche segnalate aspettano che tu decida sulla Proposta di Piano del prossimo ciclo."}
	msgOnDay            = web.Message{En: "on %s", It: "il %s"}
	msgInTheKitchen     = web.Message{En: "already in the kitchen", It: "già in cucina"}
	msgCookedThatDay    = web.Message{En: "cooked", It: "cucinata"}
	msgCookedOn         = web.Message{En: "from %s, %s", It: "da %s, %s"}
	msgEatenLater       = web.Message{En: "Eaten later", It: "Mangiate più avanti"}
	msgPortionsSized    = web.Message{En: "%d at %s", It: "%d da %s"}
	msgTotalActive      = web.Message{En: "%d min · %d active", It: "%d min · %d attivi"}
	msgAfterTheCycle    = web.Message{En: "After the Cycle", It: "Dopo il Ciclo"}

	msgNewRecipe         = web.Message{En: "New Recipe", It: "Nuova Ricetta"}
	msgNewRecipeNamed    = web.Message{En: "New Recipe: %s", It: "Nuova Ricetta: %s"}
	msgNewRecipeSource   = web.Message{En: "new Recipe", It: "nuova Ricetta"}
	msgOneNewIngredient  = web.Message{En: "1 new Ingredient", It: "1 nuovo Ingrediente"}
	msgNewIngredients    = web.Message{En: "%d new Ingredients", It: "%d nuovi Ingredienti"}
	msgBackToTheProposal = web.Message{En: "Back to the Plan Proposal", It: "Torna alla Proposta di Piano"}
	msgUnfitRecipeDraft  = web.Message{
		En: "The new Recipe %s no longer fits your Recipe Library or Ingredients, which have changed since it was drafted, so this Plan Proposal can't be approved. Reject it with a Planning Note to have it planned again.",
		It: "La nuova Ricetta %s non è più compatibile con il tuo Ricettario o i tuoi Ingredienti, cambiati da quando è stata scritta, quindi questa Proposta di Piano non può essere approvata. Rifiutala con una Nota di pianificazione per ripianificarla.",
	}
)

// The Cycle's grid's and its day panel's Messages, and its Plan Proposal's band's.
var (
	msgTodayWord        = web.Message{En: "today", It: "oggi"}
	msgNotJudged        = web.Message{En: "not judged", It: "non valutato"}
	msgShow             = web.Message{En: "Show", It: "Mostra"}
	msgToFreezerCount   = web.Message{En: "%d to the freezer", It: "%d in congelatore"}
	msgEatenBackToBack  = web.Message{En: "eaten back to back", It: "mangiata di seguito"}
	msgNothingPlannedOn = web.Message{En: "Nothing is planned on this day.", It: "Niente di pianificato in questo giorno."}
	msgThawTonight      = web.Message{En: "Thaw tonight", It: "Da scongelare stasera"}
	msgThawForTomorrow  = web.Message{En: "for %s tomorrow", It: "per %s di domani"}
	msgTargetFit        = web.Message{En: "Against your Targets", It: "Rispetto ai tuoi Obiettivi"}
	msgWaitingForYou    = web.Message{En: "Waiting for you", It: "Ti aspetta"}
	msgReadTheNote      = web.Message{En: "Read the planner's note", It: "Leggi la nota del pianificatore"}
	msgRejectWithNote   = web.Message{En: "Reject with a note", It: "Rifiuta con una nota"}
	msgLegendMiss       = web.Message{
		En: "more than 25%% off a Target, or an average that misses it",
		It: "oltre il 25%% fuori da un Obiettivo, o una media che lo manca",
	}
	msgLegendFloor = web.Message{En: "29+: some Ingredients have no value", It: "29+: alcuni Ingredienti non hanno valori"}
)

// The Grocery List's Messages.
var (
	msgGroceryList      = web.Message{En: "Grocery List", It: "Lista della spesa"}
	msgGroceryListTitle = web.Message{En: "Grocery List · Dandori", It: "Lista della spesa · Dandori"}
	msgGroceryHint      = web.Message{
		En: "What the Plan needs beyond what the kitchen will hold when the Delivery arrives. Tick each line as you fill the cart.",
		It: "Ciò che serve al Piano oltre a quanto la cucina avrà all'arrivo della Consegna. Spunta ogni riga mentre riempi il carrello.",
	}
	msgToBuy           = web.Message{En: "To buy", It: "Da comprare"}
	msgInTheDelivery   = web.Message{En: "In the Delivery", It: "Nella Consegna"}
	msgNothingToBuy    = web.Message{En: "The kitchen will hold all the Plan needs.", It: "La cucina avrà tutto ciò che serve al Piano."}
	msgBroughtNothing  = web.Message{En: "The Delivery brought nothing.", It: "La Consegna non ha portato nulla."}
	msgCheckYouHave    = web.Message{En: "Check you still have", It: "Controlla di avere ancora"}
	msgBackToTheCycle  = web.Message{En: "Back to the Cycle", It: "Torna al Ciclo"}
	msgPlanFirst       = web.Message{En: "Plan the Cycle first: its Grocery List follows its Plan.", It: "Prima pianifica il Ciclo: la sua Lista della spesa segue il suo Piano."}
	msgMarkOrdered     = web.Message{En: "Mark ordered", It: "Segna come ordinata"}
	msgMarkOrderedHint = web.Message{
		En: "Once you've checked out on the supermarket's site: this fixes the list, which no longer follows the Plan.",
		It: "Dopo aver concluso l'acquisto sul sito del supermercato: la lista resta così e non segue più il Piano.",
	}
	msgListOutOfDate = web.Message{
		En: "This list follows a Plan that is out of date: plan the Cycle again before you order, if you can.",
		It: "Questa lista segue un Piano non aggiornato: se puoi, pianifica di nuovo il Ciclo prima di ordinare.",
	}
	msgUndoOrdered     = web.Message{En: "Undo ordered", It: "Annulla ordinata"}
	msgUndoOrderedHint = web.Message{
		En: "You can undo this until the Delivery arrives. The list then follows the Plan again.",
		It: "Puoi annullare fino all'arrivo della Consegna. La lista torna allora a seguire il Piano.",
	}
	msgMarkedOrdered  = web.Message{En: "Delivery marked ordered.", It: "Consegna segnata come ordinata."}
	msgTentativeAgain = web.Message{En: "Delivery tentative again.", It: "Consegna di nuovo provvisoria."}
	msgOrderedNoPlan  = web.Message{
		En: "The Cycle has no Plan yet, so there's nothing to buy.",
		It: "Il Ciclo non ha ancora un Piano, quindi non c'è niente da comprare.",
	}
	msgOrderedPending = web.Message{
		En: "Decide on the Cycle's Plan Proposal first: approving it would change the list.",
		It: "Prima decidi sulla Proposta di Piano del Ciclo: approvarla cambierebbe la lista.",
	}
	msgOrderedGoing = web.Message{
		En: "Wait for the Cycle to be planned first: its Plan Proposal could change the list.",
		It: "Prima aspetta che il Ciclo sia pianificato: la sua Proposta di Piano potrebbe cambiare la lista.",
	}
	msgOrderedArrived = web.Message{
		En: "The Delivery has arrived: its Grocery List stays as it came.",
		It: "La Consegna è arrivata: la sua Lista della spesa resta com'è arrivata.",
	}
	msgDeliveredStamp   = web.Message{En: "Delivered", It: "Consegnata"}
	msgNeverOrderedTag  = web.Message{En: "Never marked ordered", It: "Mai segnata come ordinata"}
	msgUndoOrderedFirst = web.Message{
		En: "The Cycle's Delivery is marked ordered: undo that on its Grocery List to drop the Cycle.",
		It: "La Consegna del Ciclo è segnata come ordinata: annullalo nella sua Lista della spesa per eliminare il Ciclo.",
	}
)

// deliveryTags are what the Tag after a Delivery's window says of each state until
// it arrives.
var deliveryTags = map[domain.DeliveryState]web.Message{
	domain.Tentative: {En: "Tentative", It: "Provvisoria"},
	domain.Ordered:   {En: "Ordered", It: "Ordinata"},
}

// A planning Run's page: its opening, what it made, and each exchange with a tool in
// plain words.
var (
	msgPlanningOpening = web.Message{
		En: "Plan this Cycle. I sent your Profile, your Targets, your Recipe Library and what the kitchen will hold when the Delivery comes.",
		It: "Pianifica questo Ciclo. Ho inviato il tuo Profilo, i tuoi Obiettivi, il tuo Ricettario e cosa ci sarà in cucina all'arrivo della Consegna.",
	}
	msgOpenTheCycle            = web.Message{En: "Open the Cycle", It: "Apri il Ciclo"}
	msgAPlanProposal           = web.Message{En: "a Plan Proposal", It: "una Proposta di Piano"}
	msgARecipeDraft            = web.Message{En: "a Recipe Draft", It: "una Bozza di Ricetta"}
	msgRecipeDraftsCount       = web.Message{En: "%d Recipe Drafts", It: "%d Bozze di Ricetta"}
	msgApprovedWord            = web.Message{En: "Approved", It: "Approvata"}
	msgRejectedWord            = web.Message{En: "Rejected", It: "Rifiutata"}
	msgReplacedWord            = web.Message{En: "Replaced", It: "Sostituita"}
	msgAsksDraftRecipe         = web.Message{En: "Draft a new Recipe:", It: "Scrivi in bozza una nuova Ricetta:"}
	msgSavedAsRecipeDraft      = web.Message{En: "Saved as a Recipe Draft.", It: "Salvata come Bozza di Ricetta."}
	msgSentBackWord            = web.Message{En: "Sent back", It: "Rimandato"}
	msgAsksCheckPlan           = web.Message{En: "Check this draft Plan.", It: "Controlla questa bozza di Piano."}
	msgAsksCheckOne            = web.Message{En: "Check this draft Plan: 1 Prep Session, on %s.", It: "Controlla questa bozza di Piano: 1 Sessione di preparazione, %s."}
	msgAsksCheckPlanDay        = web.Message{En: "Check this draft Plan: %d Prep Sessions on %s.", It: "Controlla questa bozza di Piano: %d Sessioni di preparazione, %s."}
	msgAsksCheckPlanSpan       = web.Message{En: "Check this draft Plan: %d Prep Sessions from %s to %s.", It: "Controlla questa bozza di Piano: %d Sessioni di preparazione da %s a %s."}
	msgCheckedWord             = web.Message{En: "Checked", It: "Controllata"}
	msgChecked                 = web.Message{En: "Checked.", It: "Controllata."}
	msgKeepsHardRules          = web.Message{En: "Draft Plan %d keeps every hard rule.", It: "La bozza di Piano %d rispetta ogni regola rigida."}
	msgKeepsHardRulesMisses    = web.Message{En: "Draft Plan %d keeps every hard rule, and misses %d soft ones.", It: "La bozza di Piano %d rispetta ogni regola rigida, ma manca %d regole flessibili."}
	msgBreaksWord              = web.Message{En: "Breaks rules", It: "Viola regole"}
	msgBreaksHardRule          = web.Message{En: "Draft Plan %d breaks a hard rule.", It: "La bozza di Piano %d viola una regola rigida."}
	msgKeepsHardRulesMissesOne = web.Message{En: "Draft Plan %d keeps every hard rule, and misses a soft one.", It: "La bozza di Piano %d rispetta ogni regola rigida, ma manca una regola flessibile."}
	msgPlanOneToFix            = web.Message{En: "It can't be read: 1 thing to fix.", It: "Non si riesce a leggere: 1 cosa da sistemare."}
	msgBreaksHardRules         = web.Message{En: "Draft Plan %d breaks %d hard rules.", It: "La bozza di Piano %d viola %d regole rigide."}
	msgPlanToFix               = web.Message{En: "It can't be read: %d things to fix.", It: "Non si riesce a leggere: %d cose da sistemare."}
	msgNoChecksLeft            = web.Message{En: "No checks left: submit the best draft Plan so far.", It: "Controlli finiti: invia la bozza di Piano migliore finora."}
	msgAsksSubmitPlan          = web.Message{En: "Make draft Plan %d the Plan Proposal.", It: "Fai della bozza di Piano %d la Proposta di Piano."}
	msgStoredWord              = web.Message{En: "Stored", It: "Salvata"}
	msgStoredAsProposal        = web.Message{En: "Stored as your Plan Proposal.", It: "Salvata come tua Proposta di Piano."}
	msgNoDraftPlan             = web.Message{En: "There is no draft Plan %d: check one first.", It: "Non c'è una bozza di Piano %d: prima controllane una."}
	msgAlreadyStored           = web.Message{En: "A Plan Proposal is already stored.", It: "Una Proposta di Piano è già salvata."}
	msgNotStored               = web.Message{En: "Not stored.", It: "Non salvata."}
)

// Logging a Deviation.
var (
	msgMealOutKcal      = web.Message{En: "Meal Out · %s kcal", It: "Pasto Fuori · %s kcal"}
	msgNothingPlanned   = web.Message{En: "Nothing planned", It: "Niente di pianificato"}
	msgDeviationTitle   = web.Message{En: "Report a change · Dandori", It: "Segnala una modifica · Dandori"}
	msgDeviation        = web.Message{En: "Report a change", It: "Segnala una modifica"}
	msgOpenToLog        = web.Message{En: "Report a change", It: "Segnala una modifica"}
	msgOpenDeviation    = web.Message{En: "Change what you reported", It: "Modifica ciò che hai segnalato"}
	msgLogAheadHint     = web.Message{En: "The Plan prepares nothing for this Slot, so what it would have made for later Slots goes too.", It: "Il Piano non prepara nulla per questo Pasto, quindi salta anche ciò che avrebbe preparato per i Pasti dopo."}
	msgLogAfterHint     = web.Message{En: "If Dandori took a Portion as eaten at this Slot, it goes back in the kitchen, without a Slot.", It: "Se Dandori ha dato per mangiata una Porzione a questo Pasto, torna in cucina, senza un Pasto."}
	msgLogMealOut       = web.Message{En: "Log a Meal Out", It: "Registra un Pasto Fuori"}
	msgSaveMealOut      = web.Message{En: "Save the Meal Out", It: "Salva il Pasto Fuori"}
	msgSkipSlot         = web.Message{En: "Skip this Slot", It: "Salta questo Pasto"}
	msgChangeDeviation  = web.Message{En: "Change", It: "Modifica"}
	msgRemoveDeviation  = web.Message{En: "Remove", It: "Togli"}
	msgMealOutLogged    = web.Message{En: "Meal Out logged for %s on %s.", It: "Pasto Fuori registrato per %s di %s."}
	msgSlotSkipped      = web.Message{En: "%s on %s skipped.", It: "Pasto saltato: %s di %s."}
	msgDeviationRemoved = web.Message{En: "Reported change removed from %s on %s.", It: "Modifica segnalata tolta da %s di %s."}
	msgUndoDeviation    = web.Message{En: "Undo", It: "Annulla"}
	msgChangedSince     = web.Message{En: "It was changed or removed since: this is how the Slot stands.", It: "Nel frattempo è stata modificata o tolta: ecco com'è ora questo Pasto."}
	msgBackToToday      = web.Message{En: "Back to Today", It: "Torna a Oggi"}
	msgSlotTooOld       = web.Message{En: "This Slot is more than seven days old: what happened at it can no longer be changed.", It: "Questo Pasto è di più di sette giorni fa: ciò che è successo non si può più modificare."}
	msgLoggedAhead      = web.Message{En: "You reported this before the Slot, so the Plan never happened there: you can change it, not remove it.", It: "L'hai segnalato prima del Pasto, quindi lì il Piano non è avvenuto: puoi modificarlo, non toglierlo."}
	msgOutsideOpenCycle = web.Message{En: "This Slot is outside your open Cycles: open a Cycle that holds it first.", It: "Questo Pasto è fuori dai tuoi Cicli aperti: prima apri un Ciclo che lo comprenda."}
	msgSwapAhead        = web.Message{En: "What you ate instead can be reported once the Slot has passed.", It: "Ciò che hai mangiato al suo posto si può segnalare quando il Pasto è passato."}
)

// Logging a swap.
var (
	msgSwappedFor       = web.Message{En: "Swapped for %s", It: "Sostituito con %s"}
	msgSlotSwapped      = web.Message{En: "%s on %s swapped.", It: "Pasto sostituito: %s di %s."}
	msgAteSomethingElse = web.Message{En: "Ate something else", It: "Ho mangiato altro"}
	msgSwapHint         = web.Message{
		En: "Either a Portion the kitchen held, or Ingredients eaten as they are: it leaves the kitchen and counts toward the day.",
		It: "Una Porzione che la cucina aveva, oppure Ingredienti mangiati così come sono: esce dalla cucina e conta per la giornata.",
	}
	msgSwapPortion     = web.Message{En: "A Portion", It: "Una Porzione"}
	msgPickPortion     = web.Message{En: "Pick one", It: "Scegline una"}
	msgLotIn           = web.Message{En: "%s × %d %s", It: "%s × %d %s"}
	msgNoLotsThen      = web.Message{En: "The kitchen held no Portion at this Slot.", It: "La cucina non aveva Porzioni a questo Pasto."}
	msgSwapForPortion  = web.Message{En: "Swapped for this Portion", It: "Sostituito con questa Porzione"}
	msgSwapIngredients = web.Message{En: "Or Ingredients eaten as they are", It: "Oppure Ingredienti mangiati così come sono"}
	msgSwapIngredient  = web.Message{En: "Ingredient", It: "Ingrediente"}
	msgSwapQuantity    = web.Message{En: "Quantity", It: "Quantità"}
	msgPickIngredient  = web.Message{En: "Pick one", It: "Scegline uno"}
	msgIngredientIn    = web.Message{En: "%s (%s)", It: "%s (%s)"}
	msgAddLine         = web.Message{En: "Add a line", It: "Aggiungi una riga"}
	msgSwapForStock    = web.Message{En: "Swapped for these", It: "Sostituito con questi"}
)

// Discarding Portions from a Portion Lot.
var (
	msgDiscard      = web.Message{En: "Discard", It: "Butta"}
	msgDiscardTitle = web.Message{En: "Discard · Dandori", It: "Butta · Dandori"}
	msgDiscardLot   = web.Message{En: "Discard %s", It: "Butta %s"}
	msgDiscardOf    = web.Message{En: "Discard of %s", It: "Scarto di %s"}
	msgDiscardHint  = web.Message{
		En: "This Portion Lot holds %d. Those with no Slot go first, then the one with the latest.",
		It: "Questo Lotto di Porzioni ne contiene %d. Vanno prima quelle senza Pasto, poi quella col Pasto più lontano.",
	}
	msgDiscardHowMany        = web.Message{En: "How many to discard", It: "Quante buttare"}
	msgNote                  = web.Message{En: "Note", It: "Nota"}
	msgDiscardLogged         = web.Message{En: "Discarded %s × %d.", It: "Buttate: %s × %d."}
	msgDiscarded             = web.Message{En: "Discarded %s × %d", It: "Buttate %s × %d"}
	msgDiscardRemoved        = web.Message{En: "Discard of %s removed.", It: "Scarto di %s tolto."}
	msgDiscardTooOld         = web.Message{En: "This discard is more than seven days old: it can no longer be removed.", It: "Questo scarto è di più di sette giorni fa: non si può più togliere."}
	msgDiscardRemovedAlready = web.Message{En: "This discard was removed.", It: "Questo scarto è stato tolto."}
	msgBackToKitchen         = web.Message{En: "Back to the Kitchen", It: "Torna alla Cucina"}
	msgLotHoldsOnly          = web.Message{En: "This Portion Lot holds %d.", It: "Questo Lotto di Porzioni ne contiene %d."}
)

// discardProblems say why how many to discard is refused. More than the Lot holds needs
// what it holds: msgLotHoldsOnly says that.
var discardProblems = map[domain.Problem]web.Message{
	domain.Required:     {En: "Say how many to discard.", It: "Di' quante buttare."},
	domain.NothingMoved: {En: "Say how many to discard.", It: "Di' quante buttare."},
	domain.NotWhole:     {En: "Must be a whole number.", It: "Deve essere un numero intero."},
	domain.TooLarge:     {En: "Must be at most 99.", It: "Deve essere al massimo 99."},
}

// swapProblems say why a swap's field is refused.
var swapProblems = map[domain.Problem]web.Message{
	domain.SwapsBoth:    {En: "A swap is a Portion or Ingredients, not both.", It: "Una sostituzione è una Porzione o degli Ingredienti, non entrambi."},
	domain.NotHeldThen:  {En: "The kitchen no longer held this Portion at this Slot.", It: "A questo Pasto la cucina non aveva più questa Porzione."},
	domain.ListedTwice:  {En: "Already listed.", It: "Già indicato."},
	domain.NotAboveZero: {En: "Must be above 0.", It: "Deve essere sopra 0."},
	domain.NotWhole:     {En: "Type a whole number.", It: "Scrivi un numero intero."},
	domain.TooLarge:     {En: "Too large.", It: "Troppo grande."},
}

// endedPlanningMessages say what of planning a Deviation ended, after what was saved.
var endedPlanningMessages = map[EndedPlanning]web.Message{
	EndedProposal: {En: "The Plan Proposal waiting for you was replaced.", It: "La Proposta di Piano che ti aspettava è stata sostituita."},
	EndedRun:      {En: "The planning Run going was cancelled.", It: "Il Run di pianificazione in corso è stato annullato."},
}

// deviationNames name each kind of Deviation.
var deviationNames = map[domain.DeviationKind]web.Message{
	domain.MealOut: {En: "Meal Out", It: "Pasto Fuori"},
	domain.Skipped: {En: "Skipped", It: "Saltato"},
	domain.Swapped: {En: "Swapped", It: "Sostituito"},
}

// Logging a Prep Session not prepared.
var (
	msgNameNotPrepared      = web.Message{En: "%s not prepared", It: "%s non preparato"}
	msgNotPreparedPageTitle = web.Message{En: "Not prepared · Dandori", It: "Non preparato · Dandori"}
	msgNotPrepared          = web.Message{En: "Not prepared", It: "Non preparato"}
	msgNotPreparedOpen      = web.Message{En: "Not prepared…", It: "Non preparato…"}
	msgBackToThePlan        = web.Message{En: "Back to the Plan", It: "Torna al Piano"}
	msgNotPreparedFacts     = web.Message{
		En: "What it used up is back in the kitchen, and its Portions are gone.",
		It: "Ciò che ha usato è di nuovo in cucina, e le sue Porzioni non ci sono più.",
	}
	msgCookedInstead   = web.Message{En: "Cooked something else instead?", It: "Hai cucinato altro al suo posto?"}
	msgAddPortions     = web.Message{En: "Add Portions", It: "Aggiungi Porzioni"}
	msgOpenTheKitchen  = web.Message{En: "Open the Kitchen", It: "Apri la Cucina"}
	msgNotPreparedHint = web.Message{
		En: "It gives back what it used up and takes away its Portions. Say what happened instead at each Slot that ate one.",
		It: "Restituisce ciò che ha usato e toglie le sue Porzioni. Di' cosa è successo invece a ogni Pasto che ne ha mangiata una.",
	}
	msgLogNotPrepared      = web.Message{En: "Log not prepared", It: "Registra come non preparato"}
	msgWhatHappenedInstead = web.Message{En: "What happened instead", It: "Cosa è successo invece"}
	msgSayWhatHappened     = web.Message{En: "Say what happened instead.", It: "Di' cosa è successo invece."}
	msgNotPreparedLogged   = web.Message{En: "%s on %s not prepared.", It: "%s di %s: non preparato."}
	msgNotPreparedRemoved  = web.Message{En: "Not prepared removed from %s on %s.", It: "Non preparato tolto da %s di %s."}
	msgNotPreparedTooOld   = web.Message{
		En: "This Prep Session is more than seven days old: whether it was prepared can no longer be changed.",
		It: "Questa Sessione di preparazione è di più di sette giorni fa: non si può più cambiare se è stata preparata.",
	}
	msgNotPreparedSwapAte = web.Message{
		En: "A swap you reported ate one of its Portions: change that Slot first.",
		It: "Una sostituzione che hai segnalato ha mangiato una delle sue Porzioni: prima modifica quel Pasto.",
	}
	msgNotPreparedRemovedAlready = web.Message{
		En: "It was removed since: this is how the Prep Session stands.",
		It: "Nel frattempo è stato tolto: ecco com'è ora questa Sessione di preparazione.",
	}
)

// notPreparedCauses name a Prep Session logged not prepared, by its name and day, as what
// replaced a Plan Proposal or cancelled a planning Run, logged or removed.
var notPreparedCauses = causeMessages{
	web.Message{En: "by %s on %s not prepared", It: "da %s di %s non preparato"},
	web.Message{En: "by removing not prepared from %s on %s", It: "togliendo non preparato da %s di %s"},
}

// Messages of what Today shows of planning: TodayPlan, Reminders and AssumedList.
var (
	msgAssumed             = web.Message{En: "assumed", It: "presunto"}
	msgCookedThen          = web.Message{En: "cooked then", It: "cucinata al momento"}
	msgEatenCount          = web.Message{En: "%d eaten", It: "%d a pasto"}
	msgEatenPortions       = web.Message{En: "%s eaten", It: "%s: a pasto"}
	msgForTheNextCycle     = web.Message{En: "%s for the next Cycle", It: "%s per il prossimo Ciclo"}
	msgForTomorrowsSlots   = web.Message{En: "for tomorrow", It: "per domani"}
	msgFromEarlier         = web.Message{En: "from %s, %s", It: "da %s, %s"}
	msgHours               = web.Message{En: "%d h", It: "%d h"}
	msgHoursMinutes        = web.Message{En: "%d h %d min", It: "%d h %d min"}
	msgKeptCount           = web.Message{En: "%d kept", It: "%d da parte"}
	msgNameNotPreparedOpen = web.Message{En: "%s not prepared…", It: "%s non preparato…"}
	msgNextIn              = web.Message{En: "Next · %s · in %s", It: "A seguire · %s · tra %s"}
	msgNextPrepIn          = web.Message{En: "Next · Prep Session · in %s", It: "A seguire · Sessione di preparazione · tra %s"}
	msgNextThawIn          = web.Message{En: "Next · in %s", It: "A seguire · tra %s"}
	msgNextTomorrow        = web.Message{En: "Next · %s · tomorrow", It: "A seguire · %s · domani"}
	msgSlotNothingPlanned  = web.Message{En: "nothing planned", It: "niente di pianificato"}
	msgNotInTheKitchen     = web.Message{En: "not in the kitchen", It: "non in cucina"}
	msgNowPreparing        = web.Message{En: "Now · preparing for %s", It: "Ora · in preparazione per %s"}
	msgNowSlot             = web.Message{En: "Now · %s", It: "Ora · %s"}
	msgOpenSteps           = web.Message{En: "Open the steps", It: "Apri i passaggi"}
	msgOrderingUpcoming    = web.Message{En: "Order the next Delivery", It: "Ordina la prossima Consegna"}
	msgOutOfTheFreezer     = web.Message{En: "Out of the freezer: %s", It: "Dal congelatore: %s"}
	msgPreparedPortions    = web.Message{En: "%s prepared", It: "%s: preparazione"}
	msgPrepFor             = web.Message{En: "For %s at %s · %d min", It: "Per %s alle %s · %d min"}
	msgRecipeSteps         = web.Message{En: "The Recipe's steps", It: "I passaggi della Ricetta"}
	msgSetOut              = web.Message{En: "set out %s %s", It: "tira fuori %s di %s"}
	msgSetOutIt            = web.Message{En: "set out %s", It: "tira fuori %s"}
	msgSinceYouLooked      = web.Message{En: "Since you last looked", It: "Da quando hai guardato"}
	msgStampFailed         = web.Message{En: "Failed", It: "Fallita"} // as the Runs pages say it
	msgStartAt             = web.Message{En: "start at %s", It: "inizia alle %s"}
	msgThaw                = web.Message{En: "Out of the freezer tonight", It: "Dal congelatore stasera"}
	msgThawFor             = web.Message{En: "%s, for %s tomorrow", It: "%s, per %s di domani"}
	msgWaitMinutes         = web.Message{En: "%d min", It: "%d min"}
	msgWentOtherwise       = web.Message{En: "It went otherwise…", It: "È andata diversamente…"}
	msgCurrentUnplanned    = web.Message{En: "The current Cycle is waiting to be planned", It: "Il Ciclo in corso aspetta di essere pianificato"}
	msgUpcomingUnplanned   = web.Message{En: "The next Cycle is waiting to be planned", It: "Il prossimo Ciclo aspetta di essere pianificato"}
	msgCurrentGoing        = web.Message{En: "The current Cycle is being planned", It: "Il Ciclo in corso è in pianificazione"}
	msgUpcomingGoing       = web.Message{En: "The next Cycle is being planned", It: "Il prossimo Ciclo è in pianificazione"}
	msgCurrentProposal     = web.Message{En: "A Plan Proposal for the current Cycle is waiting", It: "Una Proposta di Piano per il Ciclo in corso ti aspetta"}
	msgUpcomingProposal    = web.Message{En: "A Plan Proposal for the next Cycle is waiting", It: "Una Proposta di Piano per il prossimo Ciclo ti aspetta"}
	msgCurrentFailed       = web.Message{En: "Planning the current Cycle", It: "Pianificazione del Ciclo in corso"}
	msgUpcomingFailed      = web.Message{En: "Planning the next Cycle", It: "Pianificazione del prossimo Ciclo"}
	msgCurrentOutOfDate    = web.Message{En: "What carried over changed: plan the current Cycle again", It: "Ciò che è rimasto è cambiato: pianifica di nuovo il Ciclo in corso"}
	msgUpcomingOutOfDate   = web.Message{En: "What carries over changed: plan the next Cycle again", It: "Ciò che resterà è cambiato: pianifica di nuovo il prossimo Ciclo"}
)

// planningStatusMessages are what Reminders say of how planning stands for a Cycle still
// to plan, of the current Cycle and of the next.
var planningStatusMessages = map[PlanningStatus]struct{ current, upcoming web.Message }{
	Unplanned:         {msgCurrentUnplanned, msgUpcomingUnplanned},
	BeingPlanned:      {msgCurrentGoing, msgUpcomingGoing},
	ProposalWaiting:   {msgCurrentProposal, msgUpcomingProposal},
	PlanningFailed:    {msgCurrentFailed, msgUpcomingFailed},
	PlanNeedsProposal: {msgCurrentOutOfDate, msgUpcomingOutOfDate},
}
