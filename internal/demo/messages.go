package demo

import "github.com/simopzz/dandori/internal/web"

var (
	msgStartingTitle = web.Message{En: "The demo is starting · Dandori", It: "La demo si sta avviando · Dandori"}
	msgStarting      = web.Message{En: "The demo is starting", It: "La demo si sta avviando"}
	msgStartingText  = web.Message{
		En: "Its kitchens are being made ready. This page opens by itself when they are, in a minute or so.",
		It: "Si stanno preparando le sue cucine. Questa pagina si apre da sola appena sono pronte, in un minuto o poco più.",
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
	msgFreshKitchen = web.Message{En: "Get a fresh kitchen", It: "Prendi una cucina nuova"}
)
