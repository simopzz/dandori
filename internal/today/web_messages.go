package today

import (
	"github.com/simopzz/dandori/internal/web"
)

var (
	msgToday         = web.Message{En: "Today", It: "Oggi"}
	msgTodayTitle    = web.Message{En: "Today · Dandori", It: "Oggi · Dandori"}
	msgNoPlanYet     = web.Message{En: "No Plan yet", It: "Ancora nessun Piano"}
	msgProposalReady = web.Message{En: "Your Plan Proposal is ready", It: "La tua Proposta di Piano è pronta"}
	msgReviewIt      = web.Message{En: "Review it", It: "Esaminala"}
	msgCountKitchen  = web.Message{En: "Count your kitchen", It: "Conta la tua cucina"}
	msgAddRecipes    = web.Message{En: "Add Recipes", It: "Aggiungi Ricette"}
	msgSetTargets    = web.Message{En: "Set your Targets", It: "Imposta i tuoi Obiettivi"}
	msgOpenCycle     = web.Message{En: "Open a Cycle", It: "Apri un Ciclo"}
	msgOpenUpcoming  = web.Message{En: "Open the next Cycle", It: "Apri il prossimo Ciclo"}
	msgNeedsTargets  = web.Message{En: "Planning needs your Targets.", It: "Per pianificare servono i tuoi Obiettivi."}
	msgDeliveryToday = web.Message{En: "Delivery today, %s to %s", It: "Consegna oggi, dalle %s alle %s"}
	msgNotOrderedYet = web.Message{En: "not marked ordered yet", It: "non ancora segnata come ordinata"}
)

// offers link with the icon of the page they lead to.
var offers = map[OpenCycleOffer]struct {
	text, action web.Message
	href, icon   string
}{
	OpenFirst:    {msgOpenCycle, msgOpenCycle, "/plan/open", "calendar"},
	OpenUpcoming: {msgOpenUpcoming, msgOpenUpcoming, "/plan/open", "calendar"},
	TargetsFirst: {msgNeedsTargets, msgSetTargets, "/profile#targets", "user"},
}

// setUpLinks are each named for what the User does there.
var setUpLinks = map[SetUpStep]struct {
	href string
	text web.Message
}{
	CountKitchen: {"/kitchen/count", msgCountKitchen},
	AddRecipes:   {"/recipes", msgAddRecipes},
	SetTargets:   {"/profile#targets", msgSetTargets},
}
