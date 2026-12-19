package runs

import (
	"github.com/simopzz/dandori/internal/agent"
	"github.com/simopzz/dandori/internal/web"
)

var (
	msgRunTitle = web.Message{En: "%s · Dandori", It: "%s · Dandori"}
	msgRuns     = web.Message{En: "Runs", It: "Run"}
	msgNoRuns   = web.Message{En: "No Runs yet.", It: "Ancora nessuna Run."}
	msgNoMatch  = web.Message{En: "No Run matches.", It: "Nessuna Run corrisponde."}
	msgSearch   = web.Message{En: "Search by Recipe or Cycle", It: "Cerca per Ricetta o Ciclo"}
	msgKinds    = web.Message{En: "Kind of Run", It: "Tipo di Run"}
	msgAllKinds = web.Message{En: "All", It: "Tutte"}
	msgCancel   = web.Message{En: "Cancel", It: "Annulla"}
	msgTryAgain = web.Message{En: "Try again", It: "Riprova"}
	// msgSeeFurther is for a browser without JavaScript.
	msgSeeFurther = web.Message{En: "See how it's going", It: "Guarda a che punto è"}

	msgStatus          = web.Message{En: "Status", It: "Stato"}
	msgStartedAt       = web.Message{En: "Started", It: "Iniziata"}
	msgTook            = web.Message{En: "Took", It: "Durata"}
	msgSoFar           = web.Message{En: "%s so far", It: "%s finora"}
	msgItMade          = web.Message{En: "It made", It: "Ha creato"}
	msgNothing         = web.Message{En: "Nothing", It: "Niente"}
	msgNothingYet      = web.Message{En: "Nothing yet", It: "Ancora niente"}
	msgMade            = web.Message{En: "Made %s", It: "Ha creato %s"}
	msgAnd             = web.Message{En: "and", It: "e"}
	msgSeconds         = web.Message{En: "%d s", It: "%d s"}
	msgMinutes         = web.Message{En: "%d min", It: "%d min"}
	msgHours           = web.Message{En: "%d h %d min", It: "%d h %d min"}
	msgInThisRun       = web.Message{En: "In this Run", It: "In questa Run"}
	msgTechnical       = web.Message{En: "Technical details", It: "Dettagli tecnici"}
	msgModel           = web.Message{En: "Model", It: "Modello"}
	msgModelTurns      = web.Message{En: "Model turns", It: "Turni del modello"}
	msgTokenUse        = web.Message{En: "Tokens", It: "Token"}
	msgMostOutput      = web.Message{En: "Most output in one turn", It: "Massimo in uscita in un turno"}
	msgOutputOfCeiling = web.Message{En: "%d of %d", It: "%d su %d"}
	msgToolCalls       = web.Message{En: "Tool calls", It: "Chiamate agli strumenti"}
	msgRetries         = web.Message{En: "Retries", It: "Nuovi tentativi"}
	msgNoToolCalls     = web.Message{En: "None", It: "Nessuna"}
	msgTokens          = web.Message{
		En: "%d in, %d out, %d of them thinking; %d read from the cache, %d written to it",
		It: "%d in entrata, %d in uscita, di cui %d di ragionamento; %d letti dalla cache, %d scritti",
	}

	// The conversation: the model on the left, Dandori on the right.
	msgConversation = web.Message{En: "Conversation", It: "Conversazione"}
	msgTheModel     = web.Message{En: "The model", It: "Il modello"}
	msgDandori      = web.Message{En: "Dandori", It: "Dandori"}
	msgSeeWhatISent = web.Message{En: "See what I sent", It: "Guarda cosa ho inviato"}
	msgDetails      = web.Message{En: "Details", It: "Dettagli"}
	msgOpening      = web.Message{En: "Here is what to do, and what you need for it.", It: "Ecco cosa fare, e quello che ti serve."}
	msgWorking      = web.Message{En: "The model is working", It: "Il modello sta lavorando"}
	msgThoughtFor   = web.Message{En: "Thought for %s", It: "Ha ragionato per %s"}
	msgLastWord     = web.Message{En: "last word %s ago", It: "ultima parola %s fa"}
	msgNoWordYet    = web.Message{En: "nothing from it yet", It: "ancora niente"}
	msgSilent       = web.Message{
		En: "Nothing from the model for %s: it may still be working, and nothing has failed.",
		It: "Niente dal modello da %s: potrebbe star ancora lavorando, e niente è fallito.",
	}
	// A tool no kind tells of, by its name, and Dandori's answer to it.
	msgToolAsked    = web.Message{En: "The model asks Dandori: %s", It: "Il modello chiede a Dandori: %s"}
	msgAnswered     = web.Message{En: "Dandori answers.", It: "Dandori risponde."}
	msgAnsweredWord = web.Message{En: "Answered", It: "Risposto"}
	msgRefused      = web.Message{En: "Dandori sends it back.", It: "Dandori lo rimanda indietro."}
	msgSentBack     = web.Message{En: "Sent back", It: "Rimandato"}
	msgRetrying     = web.Message{En: "Asking the model again (%d of %d), after waiting %s", It: "Chiedo di nuovo al modello (%d di %d), dopo un'attesa di %s"}
	msgWaitedMs     = web.Message{En: "%d ms", It: "%d ms"}
	msgEndedAt      = web.Message{En: "Ended at %s", It: "Finita alle %s"}
)

// phaseNames follow "The model is working · ".
var phaseNames = map[PhaseKind]web.Message{
	PhaseAsking:   {En: "waiting for the model", It: "in attesa del modello"},
	PhaseThinking: {En: "thinking", It: "ragiona"},
	PhaseWriting:  {En: "writing", It: "scrive"},
	PhaseTool:     {En: "waiting for Dandori", It: "in attesa di Dandori"},
	PhaseRetrying: {En: "waiting to ask again", It: "in attesa di richiedere"},
}

var statusNames = map[Status]web.Message{
	Going:     {En: "Going", It: "In corso"},
	Succeeded: {En: "Succeeded", It: "Riuscita"},
	Failed:    {En: "Failed", It: "Fallita"},
	Cancelled: {En: "Cancelled", It: "Annullata"},
}

// statusStamps are the Stamp each status of a Run prints: a failure is VOID, a Run going
// is not yet sure.
var statusStamps = map[Status]web.StampKind{
	Going:     web.StampTentative,
	Succeeded: web.StampSucceeded,
	Failed:    web.StampVoid,
	Cancelled: web.StampPlain,
}

// reasonNames' %s is what was said more, verbatim.
var reasonNames = map[agent.FailureReason]web.Message{
	agent.TurnLimit:            {En: "The model did not finish within %s turns.", It: "Il modello non ha finito in %s turni."},
	agent.ModelRefused:         {En: "The model declined to go on.", It: "Il modello si è rifiutato di continuare."},
	agent.OutOfTokens:          {En: "The model's answer ran too long. This is rare: try again.", It: "La risposta del modello era troppo lunga. Capita di rado: riprova."},
	agent.OutOfTokensInThought: {En: "The model thought too long. This is rare: try again.", It: "Il modello ha ragionato troppo a lungo. Capita di rado: riprova."},
	agent.UnexpectedStop:       {En: "The model stopped for a reason Dandori doesn't know: %s", It: "Il modello si è fermato per un motivo che Dandori non conosce: %s"},
	agent.ModelFailed:          {En: "Asking the model failed: %s", It: "La richiesta al modello è fallita: %s"},
	agent.Crashed:              {En: "Dandori crashed while running it: %s", It: "Dandori si è bloccato: %s"},
	agent.NoModel:              {En: "No model is set up.", It: "Nessun modello è configurato."},
	agent.Interrupted:          {En: "Dandori stopped while it was going.", It: "Dandori si è fermato mentre era in corso."},
}

// PROTOTYPE: what a Run that succeeded offers at the end of its conversation.
var (
	resultTitles = map[Kind]web.Message{
		"planning": {En: "The new Plan is ready for you to decide.", It: "Il nuovo Piano è pronto: decidi tu."},
		"parse":    {En: "The Recipe is ready to check.", It: "La Ricetta è pronta da controllare."},
	}
	resultLinks = map[Kind]web.Message{
		"planning": {En: "See the Plan Proposal", It: "Vedi la Proposta di Piano"},
		"parse":    {En: "Check the Recipe", It: "Controlla la Ricetta"},
	}
)
