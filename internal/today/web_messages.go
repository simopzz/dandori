package today

import (
	"github.com/simopzz/dandori/internal/planning"
	"github.com/simopzz/dandori/internal/web"
)

// Today's Messages.
var (
	msgToday          = web.Message{En: "Today", It: "Oggi"}
	msgTodayTitle     = web.Message{En: "Today · Dandori", It: "Oggi · Dandori"}
	msgNowAt          = web.Message{En: "Now: %s at %s", It: "Ora: %s alle %s"}
	msgNextAt         = web.Message{En: "Next: %s at %s", It: "A seguire: %s alle %s"}
	msgNextTomorrowAt = web.Message{En: "Next: %s tomorrow at %s", It: "A seguire: %s domani alle %s"}
	msgLaterToday     = web.Message{En: "Later today", It: "Più tardi oggi"}
	msgNoPlan         = web.Message{
		En: "Your Plan shows here once Dandori plans what you eat. To plan it, it needs to know your kitchen, your Recipes and your Targets.",
		It: "Il tuo Piano compare qui quando Dandori pianifica cosa mangi. Per pianificarlo, deve conoscere la tua cucina, le tue Ricette e i tuoi Obiettivi.",
	}
	msgCountKitchen      = web.Message{En: "Count your kitchen", It: "Conta la tua cucina"}
	msgAddRecipes        = web.Message{En: "Add Recipes", It: "Aggiungi Ricette"}
	msgSetTargets        = web.Message{En: "Set your Targets", It: "Imposta i tuoi Obiettivi"}
	msgOpenCycle         = web.Message{En: "Open a Cycle", It: "Apri un Ciclo"}
	msgOpenUpcoming      = web.Message{En: "Open the next Cycle", It: "Apri il prossimo Ciclo"}
	msgOrderingUpcoming  = web.Message{En: "Order the next Delivery", It: "Ordina la prossima Consegna"}
	msgNeedsTargets      = web.Message{En: "Planning needs your Targets.", It: "Per pianificare servono i tuoi Obiettivi."}
	msgFailed            = web.Message{En: "Failed", It: "Fallita"} // as the Runs pages say it
	msgPutAway           = web.Message{En: "Put the Delivery away", It: "Metti via la spesa"}
	msgDeliveryToday     = web.Message{En: "Delivery today, %s to %s", It: "Consegna oggi, dalle %s alle %s"}
	msgNotOrderedYet     = web.Message{En: "not marked ordered yet", It: "non ancora segnata come ordinata"}
	msgThawTonight       = web.Message{En: "Out of the freezer tonight", It: "Dal congelatore stasera"}
	msgForTomorrow       = web.Message{En: "for %s tomorrow", It: "per %s di domani"}
	msgCookedThen        = web.Message{En: "cooked then", It: "cucinata al momento"}
	msgSetOut            = web.Message{En: "set out %s %s", It: "tira fuori %s di %s"}
	msgFromEarlier       = web.Message{En: "from %s, %s", It: "da %s, %s"}
	msgInTheKitchen      = web.Message{En: "already in the kitchen", It: "già in cucina"}
	msgNotInTheKitchen   = web.Message{En: "not in the kitchen", It: "non in cucina"}
	msgStartAt           = web.Message{En: "start at %s", It: "inizia alle %s"}
	msgStartPreparing    = web.Message{En: "Start preparing %s for %s", It: "Inizia a preparare %s per %s"}
	msgRecipeSteps       = web.Message{En: "The Recipe's steps", It: "I passaggi della Ricetta"}
	msgSinceYouLooked    = web.Message{En: "Since you last looked", It: "Da quando hai guardato"}
	msgPreparedPortions  = web.Message{En: "%s prepared", It: "%s: preparazione"}
	msgEatenPortions     = web.Message{En: "%s eaten", It: "%s: a pasto"}
	msgEatenCount        = web.Message{En: "%d eaten", It: "%d a pasto"}
	msgKeptCount         = web.Message{En: "%d kept", It: "%d da parte"}
	msgOutOfTheFreezer   = web.Message{En: "Out of the freezer: %s", It: "Dal congelatore: %s"}
	msgForTomorrowsSlots = web.Message{En: "for tomorrow", It: "per domani"}
	msgPutAwayLater      = web.Message{
		En: "Count and Move open once the Delivery arrives, to fix what came otherwise.",
		It: "Conta e Sposta si aprono quando arriva la spesa, per correggere ciò che è arrivato diverso.",
	}
)

// How planning a Cycle stands, of the current Cycle and of the next.
var (
	msgCurrentUnplanned  = web.Message{En: "The current Cycle is waiting to be planned", It: "Il Ciclo in corso aspetta di essere pianificato"}
	msgUpcomingUnplanned = web.Message{En: "The next Cycle is waiting to be planned", It: "Il prossimo Ciclo aspetta di essere pianificato"}
	msgCurrentGoing      = web.Message{En: "The current Cycle is being planned", It: "Il Ciclo in corso è in pianificazione"}
	msgUpcomingGoing     = web.Message{En: "The next Cycle is being planned", It: "Il prossimo Ciclo è in pianificazione"}
	msgCurrentProposal   = web.Message{En: "A Plan Proposal for the current Cycle is waiting", It: "Una Proposta di Piano per il Ciclo in corso ti aspetta"}
	msgUpcomingProposal  = web.Message{En: "A Plan Proposal for the next Cycle is waiting", It: "Una Proposta di Piano per il prossimo Ciclo ti aspetta"}
	msgCurrentFailed     = web.Message{En: "Planning the current Cycle", It: "Pianificazione del Ciclo in corso"}
	msgUpcomingFailed    = web.Message{En: "Planning the next Cycle", It: "Pianificazione del prossimo Ciclo"}
)

// offers are what Today says of each OpenCycleOffer about opening a Cycle, where it links
// and the icon leading it, its page's.
var offers = map[OpenCycleOffer]struct {
	text       web.Message
	href, icon string
}{
	OpenFirst:    {msgOpenCycle, "/plan/open", "calendar"},
	OpenUpcoming: {msgOpenUpcoming, "/plan/open", "calendar"},
	TargetsFirst: {msgNeedsTargets, "/profile#targets", "user"},
}

// planningStatusMessages are what Today says of how planning stands for a Cycle still to
// plan, of the current Cycle and of the next.
var planningStatusMessages = map[planning.PlanningStatus]struct{ current, upcoming web.Message }{
	planning.Unplanned:       {msgCurrentUnplanned, msgUpcomingUnplanned},
	planning.BeingPlanned:    {msgCurrentGoing, msgUpcomingGoing},
	planning.ProposalWaiting: {msgCurrentProposal, msgUpcomingProposal},
	planning.PlanningFailed:  {msgCurrentFailed, msgUpcomingFailed},
}

// setUp is what planning needs, each named for what the User does at its link.
var setUp = []struct {
	href string
	text web.Message
}{
	{"/kitchen/count", msgCountKitchen},
	{"/recipes", msgAddRecipes},
	{"/profile#targets", msgSetTargets},
}
