package landing

import "github.com/simopzz/dandori/internal/web"

var (
	msgTitle      = web.Message{En: "Dandori: what to cook today, and when to start", It: "Dandori: cosa cucinare oggi, e quando iniziare"}
	msgSignIn     = web.Message{En: "Sign in", It: "Accedi"}
	msgGitHub     = web.Message{En: "GitHub", It: "GitHub"}
	msgCookAt     = web.Message{En: "Start cooking at 6:55.", It: "Ai fornelli dalle 18:55."}
	msgDinnerAt   = web.Message{En: "Dinner's at 7:30.", It: "Si cena alle 19:30."}
	msgWhatItDoes = web.Message{
		En: "Dandori plans your week of meals around one grocery run. Every day it tells you what to eat, what to cook and when to start. When something changes, it replans.",
		It: "Dandori organizza i pasti della settimana attorno a una sola spesa. Ogni giorno ti dice cosa mangiare, cosa cucinare e quando iniziare. Se cambia qualcosa, rifà il piano.",
	}
	msgNoSignUp = web.Message{
		En: "No sign-up. You get a temporary kitchen of your own.",
		It: "Senza registrazione. Hai una cucina temporanea tutta tua.",
	}
	// msgPersonalProjectBy goes before the owner's name, and msgEngineer after it.
	msgPersonalProjectBy = web.Message{En: "A personal project by", It: "Un progetto personale di"}
	msgEngineer          = web.Message{En: "software engineer", It: "software engineer"}
)

var (
	msgPlayVideo   = web.Message{En: "Play the video", It: "Guarda il video"}
	msgVideo       = web.Message{En: "A video of Dandori", It: "Un video di Dandori"}
	msgVideoFormat = web.Message{
		En: "Under a minute, silent, with captions.",
		It: "Meno di un minuto, senza audio, con didascalie in inglese.",
	}
	msgScreensAreReal = web.Message{
		En: "The screens are from the real app, with made-up data and a script standing in for the AI model.",
		It: "Le schermate sono dell'app vera, con dati inventati e uno script che fa le veci del modello di IA.",
	}
	msgVideoUnavailable = web.Message{
		En: "The video isn't available. This is what it shows:",
		It: "Il video non è disponibile. Ecco cosa mostra:",
	}
	msgVideosStory = web.Message{En: "What the video shows", It: "Cosa mostra il video"}
)

// The video's captions. TestTheLandingPageHasTheCaptionsWithTheirTimes, in scripts/video,
// holds the English to the words drawn in it.
var (
	msgCaptionPlans      = web.Message{En: "Dandori plans your meals and tells you when to start cooking.", It: "Dandori organizza i tuoi pasti e ti dice quando metterti ai fornelli."}
	msgCaptionInvitation = web.Message{En: "Friday: friends invite you out. Tell Dandori.", It: "Venerdì gli amici ti invitano a cena. Dillo a Dandori."}
	msgCaptionDraft      = web.Message{En: "The AI model drafts a new plan. Dandori's own code checks it.", It: "Il modello di IA prepara un nuovo piano. Il codice di Dandori lo controlla."}
	msgALittleLater      = web.Message{En: "A little later", It: "Poco dopo"}
	msgCaptionApproval   = web.Message{En: "Nothing changes until you approve it.", It: "Non cambia niente finché non lo approvi."}
	msgCaptionDefrosting = web.Message{En: "It even reminds you to defrost Thursday's lunch.", It: "Ti ricorda anche di scongelare il pranzo di giovedì."}
	msgCaptionReady      = web.Message{En: "Thursday's lunch is ready.", It: "Il pranzo di giovedì è pronto."}
)

var (
	msgAWednesday = web.Message{En: "Here's how a Wednesday goes.", It: "Ecco come va un mercoledì."}
	msgWednesday  = web.Message{En: "Wednesday", It: "Mercoledì"}
	msgThursday   = web.Message{En: "Thursday", It: "Giovedì"}
	msgCooking    = web.Message{En: "Cooking", It: "Ai fornelli"}

	msgNothingToLog     = web.Message{En: "You had breakfast. Nothing to log.", It: "Hai fatto colazione. Niente da segnare."}
	msgNothingToLogText = web.Message{
		En: "Dandori assumes the day goes to plan. If you skipped the porridge or had something else, tap the pencil and correct that one thing.",
		It: "Dandori dà per scontato che la giornata vada come previsto. Se hai saltato il porridge o hai mangiato altro, tocca la matita e correggi solo quello.",
	}
	msgCookOnce     = web.Message{En: "Cook today's lunch and Friday's is made too.", It: "Cucini il pranzo di oggi ed è pronto anche quello di venerdì."}
	msgCookOnceText = web.Message{
		En: "A flame marks a meal to cook. The others are already made: Wednesday's soup comes back for Friday's lunch, and Wednesday's salmon for Saturday's. Cooking once covers several meals over the next few days.",
		It: "La fiamma segna i pasti da cucinare. Gli altri sono già pronti: la pasta e ceci di mercoledì torna venerdì a pranzo, il pollo di mercoledì sabato. Cucini una volta e copri più pasti nei giorni dopo.",
	}
	msgInvitedOut     = web.Message{En: "A friend invites you out on Friday.", It: "Venerdì ti invitano a cena."}
	msgInvitedOutText = web.Message{
		En: "Say you're eating out, and Dandori suggests how to use the food that was planned. Friday's chilli moves to Saturday, and a lasagne from the freezer covers Thursday's lunch. Your plan stays as it is until you approve the new one.",
		It: "Segna che ceni fuori e Dandori ti propone come usare il cibo già previsto. La zuppa di venerdì passa a sabato e una lasagna dal congelatore copre il pranzo di giovedì. Finché non approvi, il tuo piano resta com'è.",
	}
	msgStartCooking     = web.Message{En: "Start the salmon.", It: "È ora di cucinare il pollo."}
	msgStartCookingText = web.Message{
		En: "Dinner is at 7:30, and Dandori has worked out when to begin. Tonight the lasagne also comes out of the freezer, ready for lunch tomorrow.",
		It: "La cena è alle 19:30 e Dandori ha già calcolato quando iniziare. Stasera esce dal congelatore anche la lasagna, pronta per il pranzo di domani.",
	}
	msgSeenAtLunch = web.Message{En: "The same Wednesday, seen at lunchtime.", It: "Lo stesso mercoledì, visto all'ora di pranzo."}
)

var (
	msgYouDecide = web.Message{
		En: "Claude drafts the next plan. Code checks it. You decide.",
		It: "Claude prepara il prossimo piano. Il codice lo controlla. Decidi tu.",
	}
	msgClaudeDrafts     = web.Message{En: "Claude drafts", It: "Claude propone"}
	msgClaudeDraftsText = web.Message{
		En: "It works from your recipes, your goals and what's in your kitchen, and it can propose new recipes.",
		It: "Parte dalle tue ricette, dai tuoi obiettivi e da quello che hai in cucina, e può proporre ricette nuove.",
	}
	msgDandoriChecks     = web.Message{En: "Dandori checks", It: "Dandori controlla"}
	msgDandoriChecksText = web.Message{
		En: "Its own code tests every draft. A plan can't use a portion before it's cooked, or an appliance you don't own. A draft that breaks a rule goes back to Claude.",
		It: "Il suo codice verifica ogni bozza. Un piano non può usare una porzione prima che sia cucinata, né un elettrodomestico che non hai. Una bozza che viola una regola torna a Claude.",
	}
	msgYouApprove     = web.Message{En: "You approve", It: "Tu approvi"}
	msgYouApproveText = web.Message{
		En: "Nothing changes until you say yes. You can read every step the AI took, and it never buys anything.",
		It: "Non cambia niente finché non dici di sì. Puoi leggere ogni passaggio dell'IA, e non compra mai nulla.",
	}
	msgScriptInTheDemo = web.Message{
		En: "In the demo, a script stands in for the AI model.",
		It: "Nella demo, uno script fa le veci del modello di IA.",
	}
)

var (
	msgNameMeans  = web.Message{En: "Dandori: arranging a task so it runs smoothly.", It: "Dandori: organizzare un lavoro perché fili liscio."}
	msgWhoBuiltIt = web.Message{
		En: "I'm Simone Pedrazzi, a senior software engineer. Dandori is my personal project, built with Go, htmx, PostgreSQL and Claude.",
		It: "Sono Simone Pedrazzi, senior software engineer. Dandori è un mio progetto personale, fatto con Go, htmx, PostgreSQL e Claude.",
	}
	msgByInvitation = web.Message{
		En: "Cooking with it for real takes an invitation. You can ask me for one through",
		It: "Per usarlo davvero in cucina serve un invito. Puoi chiedermelo tramite",
	}
	msgAboutMe  = web.Message{En: "About me", It: "Chi sono"}
	msgHowBuilt = web.Message{En: "See how it's built", It: "Guarda com'è fatta"}
	msgTheCode  = web.Message{En: "The code on GitHub", It: "Il codice su GitHub"}
)

// Each picture's alternative text. TestThePageSaysWhatItsPicturesShow, in scripts/shots,
// holds the dishes and times to those `mise run shots` finds in the picture.
var (
	altToday = web.Message{
		En: "Dandori's Today page at 12:30 pm: lunch now is red lentil soup, above a strip of the day's meals and their times.",
		It: "La pagina Oggi di Dandori alle 12:30: adesso a pranzo c'è pasta e ceci, sopra una striscia con i pasti del giorno e i loro orari.",
	}
	altAssumed = web.Message{
		En: "The morning's schedule: porridge with apple at 7:30 am is stamped Assumed, with a pencil beside it to correct it.",
		It: "Il programma della mattina: il porridge con mela delle 07:30 ha il timbro Presunto, con accanto una matita per correggerlo.",
	}
	altPlan = web.Message{
		En: "The plan as a grid of days and meals. Red lentil soup is cooked for Wednesday's lunch and eaten again at Friday's, with no flame.",
		It: "Il piano come griglia di giorni e pasti. La pasta e ceci si cucina per il pranzo di mercoledì e torna a quello di venerdì, senza fiamma.",
	}
	altChange = web.Message{
		En: "A proposed plan waiting for an answer, with the buttons Approve and Reject. Turkey chilli on Saturday and lasagne on Thursday are marked as changed.",
		It: "Una proposta di piano in attesa di risposta, con i pulsanti Approva e Rifiuta. La zuppa di lenticchie rosse di sabato e le lasagne di giovedì sono segnate come modificate.",
	}
	altDay = web.Message{
		En: "Wednesday's schedule: salmon with potatoes and peas at 7:30 pm, start at 6:55 pm. Out of the freezer tonight: lasagne, for lunch tomorrow.",
		It: "Il programma di mercoledì: pollo con riso e zucchine alle 19:30, inizia alle 18:55. Dal congelatore stasera: lasagne, per pranzo di domani.",
	}
	altRun = web.Message{
		En: "The first of the AI's steps: the model puts the lasagne at Thursday's lunch and the turkey chilli at Saturday's dinner, then asks Dandori to check this draft plan.",
		It: "I primi passaggi dell'IA: il modello mette le lasagne al pranzo di giovedì e la zuppa di lenticchie rosse alla cena di sabato, poi chiede a Dandori di controllare questa bozza di piano.",
	}
)
