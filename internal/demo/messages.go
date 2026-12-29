package demo

import "github.com/simopzz/dandori/internal/web"

var (
	msgStartingTitle = web.Message{En: "The demo is starting · Dandori", It: "La demo si sta avviando · Dandori"}
	msgStarting      = web.Message{En: "The demo is starting", It: "La demo si sta avviando"}
	msgStartingText  = web.Message{
		En: "Its kitchens are being made ready. This page opens by itself when they are, in a few minutes.",
		It: "Si stanno preparando le sue cucine. Questa pagina si apre da sola appena sono pronte, tra qualche minuto.",
	}
	msgStoryReached = web.Message{
		En: "Their story has reached %s. It ends on %s.",
		It: "La loro storia è arrivata a %s. Finisce %s.",
	}
	msgEntryTitle = web.Message{En: "Try the demo · Dandori", It: "Prova la demo · Dandori"}
	msgEntry      = web.Message{En: "Try Dandori", It: "Prova Dandori"}
	msgEntryLede  = web.Message{
		En: "You're lent a kitchen already well under way, yours alone for a while. No sign-up, no email.",
		It: "Ti prestiamo una cucina già ben avviata, solo tua per un po'. Niente registrazione, niente email.",
	}
	msgKitchenLanguageHint = web.Message{
		En: "The kitchen's Language is fixed: its Ingredients and Recipes are written in it.",
		It: "La lingua della cucina non si cambia: Ingredienti e Ricette sono scritti in questa lingua.",
	}
	// msgTryIn is shown in the Language it names.
	msgTryIn     = web.Message{En: "Try it in English", It: "Provala in italiano"}
	msgFullTitle = web.Message{En: "The demo is full · Dandori", It: "La demo è al completo · Dandori"}
	msgFull      = web.Message{En: "The demo is full", It: "La demo è al completo"}
	// msgFullIn is given the Language's own name.
	msgFullIn = web.Message{
		En: "Every Demo Kitchen in %s is in use. Try again in a few minutes.",
		It: "Tutte le Cucine Demo in %s sono in uso. Riprova tra qualche minuto.",
	}
	// msgFreeIn is given the Language's own name.
	msgFreeIn              = web.Message{En: "There's a kitchen free in %s.", It: "C'è una cucina libera in %s."}
	msgLandingPage         = web.Message{En: "Dandori's front page", It: "La pagina iniziale di Dandori"}
	msgAddressAtLimitTitle = web.Message{En: "Kitchens already open · Dandori", It: "Cucine già aperte · Dandori"}
	msgAddressAtLimit      = web.Message{En: "Kitchens already open", It: "Cucine già aperte"}
	msgAddressAtLimitText  = web.Message{
		En: "There are already Demo Kitchens open from this network. Try again in a few minutes.",
		It: "Da questa rete ci sono già Cucine Demo aperte. Riprova tra qualche minuto.",
	}
	msgClearedTitle = web.Message{En: "Your Demo Kitchen was cleared · Dandori", It: "La tua Cucina Demo è stata sgomberata · Dandori"}
	msgCleared      = web.Message{En: "Your Demo Kitchen was cleared", It: "La tua Cucina Demo è stata sgomberata"}
	msgRestarted    = web.Message{
		En: "The demo restarted, which puts every kitchen back as it was.",
		It: "La demo è stata riavviata, e ogni cucina è tornata com'era.",
	}
	msgAwayAnHour = web.Message{
		En: "You were away for an hour, so it was put back as it was for whoever comes next.",
		It: "Non la usavi da un'ora, quindi è stata rimessa com'era per chi viene dopo.",
	}
	msgTakenOver = web.Message{
		En: "You were away over 10 minutes while every kitchen was in use, so it was put back and lent to someone else.",
		It: "Non la usavi da più di 10 minuti e ogni cucina era in uso, quindi è stata rimessa com'era e prestata a qualcun altro.",
	}
	msgTakenByOwnAddress = web.Message{
		En: "You were away over 10 minutes and another kitchen was asked for from your network, so it was put back as it was.",
		It: "Non la usavi da più di 10 minuti e dalla tua rete è stata chiesta un'altra cucina, quindi è stata rimessa com'era.",
	}
	msgStartAgainFailed = web.Message{
		En: "Starting again didn't finish: it was put back as it was, but you weren't let back in.",
		It: "Il nuovo inizio non è andato a buon fine: è stata rimessa com'era, ma non siamo riusciti a farti rientrare.",
	}
	msgFreshKitchen = web.Message{En: "Get a fresh kitchen", It: "Prendi una cucina nuova"}
)

var (
	msgGuide     = web.Message{En: "The demo's guide", It: "La guida della demo"}
	msgDemo      = web.Message{En: "Demo", It: "Demo"}
	msgDemoTime  = web.Message{En: "Wed 25 Nov, 12:30", It: "Mer 25 nov, 12:30"}
	msgHideGuide = web.Message{En: "Hide the guide", It: "Nascondi la guida"}
	msgShowGuide = web.Message{En: "Show the guide", It: "Mostra la guida"}
	msgHowBuilt  = web.Message{En: "How it's built", It: "Com'è fatta"}
	msgStepDone  = web.Message{En: "Done:", It: "Fatto:"}
	msgSayOut    = web.Message{En: "Say you're out", It: "Segna che sei fuori"}
	msgAskAPlan  = web.Message{En: "Ask for a Plan", It: "Chiedi un Piano"}
	msgWatchRun  = web.Message{En: "Watch it", It: "Guardalo"}
	msgDecide    = web.Message{En: "Decide", It: "Decidi"}

	msgHello     = web.Message{En: "This kitchen is yours for a while.", It: "Questa cucina è tua per un po'."}
	msgHelloText = web.Message{
		En: "Change what you like: nobody else sees it. Its clock always says Wednesday, 12:30.",
		It: "Cambia quello che vuoi: nessun altro la vede. Il suo orologio segna sempre mercoledì, 12:30.",
	}
	msgStartWithFriday = web.Message{En: "Start with Friday", It: "Comincia da venerdì"}
	msgJustLookAround  = web.Message{En: "Just look around", It: "Solo uno sguardo"}
	msgInvited         = web.Message{En: "On Friday you're invited to dinner.", It: "Venerdì sei a cena fuori."}
	msgInvitedText     = web.Message{
		En: "The Plan has you cooking that evening. Open the Cycle to change it.",
		It: "Il Piano ti fa cucinare, quella sera. Apri il Ciclo per cambiarlo.",
	}
	msgOpenCycle    = web.Message{En: "Open the Cycle", It: "Apri il Ciclo"}
	msgPressFriday  = web.Message{En: "Press Friday's dinner in the grid.", It: "Premi la cena di venerdì nella griglia."}
	msgYourFriday   = web.Message{En: "This is your Friday.", It: "Questo è il tuo venerdì."}
	msgPressSlot    = web.Message{En: "Press its dinner to say it goes otherwise.", It: "Premi la cena per dire che andrà diversamente."}
	msgSayMealOut   = web.Message{En: "Say you're out that evening.", It: "Segna che ceni fuori."}
	msgPressMealOut = web.Message{
		En: "Press “Log a Meal Out”. The numbers are your usual guess, fine as they are.",
		It: "Premi “Registra un Pasto Fuori”. I numeri sono la tua stima solita, vanno bene così.",
	}
	msgFridayIsMealOut = web.Message{En: "Friday's dinner is a Meal Out now.", It: "La cena di venerdì ora è un Pasto Fuori."}
	msgCloseDay        = web.Message{
		En: "Nothing gets cooked for it. Close the day to see it in the Cycle.",
		It: "Non si cucina nulla. Chiudi il giorno per vederlo nel Ciclo.",
	}
	msgCycleChanged      = web.Message{En: "The Cycle has changed, its Plan hasn't.", It: "Il Ciclo è cambiato, il suo Piano no."}
	msgOpenAndPlanAround = web.Message{
		En: "Open the Cycle and press “Plan around it”: Dandori works out the days that are left.",
		It: "Apri il Ciclo e premi “Pianifica di conseguenza”: Dandori sistema i giorni che restano.",
	}
	msgPressPlanAround = web.Message{
		En: "Friday's dinner is a Meal Out now. Press “Plan around it”, and Dandori works out the days that are left.",
		It: "La cena di venerdì ora è un Pasto Fuori. Premi “Pianifica di conseguenza”, e Dandori sistema i giorni che restano.",
	}
	msgNextFirst     = web.Message{En: "The next Cycle is being planned.", It: "Si sta pianificando il prossimo Ciclo."}
	msgNextFirstText = web.Message{
		En: "Dandori plans one Cycle at a time: decide on its Plan Proposal first, then plan around Friday.",
		It: "Dandori pianifica un Ciclo alla volta: decidi prima sulla sua Proposta di Piano, poi pensa a venerdì.",
	}
	msgPlanBeingMade  = web.Message{En: "A new Plan is being made.", It: "Sta nascendo un nuovo Piano."}
	msgFifteenSeconds = web.Message{En: "It takes about 15 seconds.", It: "Ci vogliono circa 15 secondi."}
	msgPlanReady      = web.Message{En: "The new Plan is ready.", It: "Il nuovo Piano è pronto."}
	msgPlanReadyText  = web.Message{
		En: "It keeps every hard rule. Now it needs your yes.",
		It: "Rispetta tutte le regole rigide. Ora manca il tuo sì.",
	}
	msgYouDecide     = web.Message{En: "You decide.", It: "Decidi tu."}
	msgYouDecideText = web.Message{
		En: "The planner's note says what moves. Approve the Plan Proposal, or send it back.",
		It: "La nota del pianificatore dice cosa si sposta. Approva la Proposta di Piano, o rimandala indietro.",
	}
	msgSeeProposal       = web.Message{En: "See the Plan Proposal", It: "Vedi la Proposta di Piano"}
	msgSendBack          = web.Message{En: "Send it back if you like.", It: "Rimandala pure indietro."}
	msgSendBackText      = web.Message{En: "With a note you get a different Plan.", It: "Con una nota avrai un Piano diverso."}
	msgScriptReadsNoNote = web.Message{
		En: "This demo's script can't read it. In the real app, the AI model does.",
		It: "Lo script di questa demo non la legge. Nell'app vera, il modello di IA sì.",
	}
	msgStoryEnd      = web.Message{En: "That's Dandori: life changes, the Plan follows.", It: "Questo è Dandori: la vita cambia, il Piano la segue."}
	msgStillYours    = web.Message{En: "The kitchen is still yours.", It: "La cucina è ancora tua."}
	msgNextUnplanned = web.Message{
		En: "The next Cycle has no Plan yet: open it to ask for one, or look at the Recipes and the Grocery List.",
		It: "Il prossimo Ciclo non ha ancora un Piano: aprilo per chiederlo, o guarda le Ricette e la Lista della spesa.",
	}
	msgSeeRecipesAndList = web.Message{En: "Look at the Recipes and the Grocery List.", It: "Guarda le Ricette e la Lista della spesa."}
)
