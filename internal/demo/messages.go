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
	msgKitchenLanguage     = web.Message{En: "The kitchen's Language", It: "Lingua della cucina"}
	msgKitchenLanguageHint = web.Message{
		En: "Its Ingredients and Recipes are written in it, so it stays as you choose it.",
		It: "Ingredienti e Ricette sono scritti in questa lingua, che resta quella che scegli.",
	}
	msgTryTheDemo = web.Message{En: "Try the demo", It: "Prova la demo"}
	msgFull       = web.Message{
		En: "Every Demo Kitchen in that Language is lent. Try again in a few minutes.",
		It: "Tutte le Cucine Demo in quella lingua sono in prestito. Riprova tra qualche minuto.",
	}
)
