package today

import (
	"github.com/simopzz/dandori/internal/web"
)

// Today's Messages.
var (
	msgToday         = web.Message{En: "Today", It: "Oggi"}
	msgTodayTitle    = web.Message{En: "Today · Dandori", It: "Oggi · Dandori"}
	msgNoPlanYet     = web.Message{En: "No Plan yet", It: "Ancora nessun Piano"}
	msgCountKitchen  = web.Message{En: "Count your kitchen", It: "Conta la tua cucina"}
	msgAddRecipes    = web.Message{En: "Add Recipes", It: "Aggiungi Ricette"}
	msgSetTargets    = web.Message{En: "Set your Targets", It: "Imposta i tuoi Obiettivi"}
	msgOpenCycle     = web.Message{En: "Open a Cycle", It: "Apri un Ciclo"}
	msgOpenUpcoming  = web.Message{En: "Open the next Cycle", It: "Apri il prossimo Ciclo"}
	msgNeedsTargets  = web.Message{En: "Planning needs your Targets.", It: "Per pianificare servono i tuoi Obiettivi."}
	msgPutAway       = web.Message{En: "Put the Delivery away", It: "Metti via la spesa"}
	msgDeliveryToday = web.Message{En: "Delivery today, %s to %s", It: "Consegna oggi, dalle %s alle %s"}
	msgNotOrderedYet = web.Message{En: "not marked ordered yet", It: "non ancora segnata come ordinata"}
	msgPutAwayLater  = web.Message{
		En: "Count and Move open once the Delivery arrives, to fix what came otherwise.",
		It: "Conta e Sposta si aprono quando arriva la spesa, per correggere ciò che è arrivato diverso.",
	}
)

// offers are what Today says of each OpenCycleOffer about opening a Cycle, where it links
// and the icon leading it, its page's, and the action it names as a button.
var offers = map[OpenCycleOffer]struct {
	text, action web.Message
	href, icon   string
}{
	OpenFirst:    {msgOpenCycle, msgOpenCycle, "/plan/open", "calendar"},
	OpenUpcoming: {msgOpenUpcoming, msgOpenUpcoming, "/plan/open", "calendar"},
	TargetsFirst: {msgNeedsTargets, msgSetTargets, "/profile#targets", "user"},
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
