// Every word on the page, each as [English, Italian].
const COPY = {
  title: ["Dandori: what to cook today, and when to start", "Dandori: cosa cucinare oggi, e quando iniziare"],
  skip: ["Skip to content", "Vai al contenuto"],
  language: ["Language", "Lingua"],
  signin: ["Sign in", "Accedi"],
  demo: ["Try the demo", "Prova la demo"],
  demoNote: ["No sign-up. You get a temporary kitchen of your own.", "Senza registrazione. Hai una cucina temporanea tutta tua."],
  by: [
    'A personal project by <a href="https://simopzz.dev">Simone Pedrazzi</a>, software engineer.',
    'Un progetto personale di <a href="https://simopzz.dev">Simone Pedrazzi</a>, software engineer.',
  ],
  play: ["Watch the video", "Guarda il video"],
  playNote: ["Under a minute, silent, with captions", "Meno di un minuto, muto, sottotitoli in inglese"],
  breakfast: ["Breakfast", "Colazione"],
  lunch: ["Lunch", "Pranzo"],
  snack: ["Snack", "Spuntino"],
  dinner: ["Dinner", "Cena"],

  // Direction 1: day
  dayTitle: ["Dinner’s at 7:30. <br>Start cooking at 6:55.", "Si cena alle 19:30. <br>Ai fornelli dalle 18:55."],
  dayLede: [
    "Dandori plans your meals around one grocery delivery. Every day it tells you what to eat, what to cook and when to start. When something changes, it replans.",
    "Dandori organizza i tuoi pasti attorno a una sola consegna della spesa. Ogni giorno ti dice cosa mangiare, cosa cucinare e quando iniziare. Se cambia qualcosa, rifà il piano.",
  ],
  // its bolder versions: clock, then strip
  clockTitle: ["Dinner’s at 7:30. Start cooking at <b>6:55</b>", "Si cena alle 19:30. Ai fornelli dalle <b>18:55</b>"],
  cookAt: ["Start cooking at 6:55.", "Ai fornelli dalle 18:55."],
  dinnerAt: ["Dinner’s at 7:30.", "Si cena alle 19:30."],
  cooking: ["Cooking", "Ai fornelli"],
  hoursTitle: ["Here’s how a Wednesday goes.", "Ecco come va un mercoledì."],
  h1: ["<time>7:30 am</time> You had breakfast. Nothing to log.", "<time>07:30</time> Hai fatto colazione. Niente da segnare."],
  p1: [
    "Dandori assumes the day goes to plan. If you skipped the porridge or had something else, tap the pencil and correct that one thing.",
    "Dandori dà per scontato che la giornata vada come previsto. Se hai saltato il porridge o hai mangiato altro, tocca la matita e correggi solo quello.",
  ],
  h2: ["<time>12:30 pm</time> Cook today’s lunch and Friday’s is made too.", "<time>12:30</time> Cucini il pranzo di oggi ed è pronto anche quello di venerdì."],
  p2: [
    "A flame marks a meal to cook. The others are already made: Wednesday’s soup comes back for Friday’s lunch, and Wednesday’s salmon for Saturday’s. Cooking once covers several meals over the next few days.",
    "La fiamma segna i pasti da cucinare. Gli altri sono già pronti: la pasta e ceci di mercoledì torna venerdì a pranzo, il pollo di mercoledì sabato. Cucini una volta e copri più pasti nei giorni dopo.",
  ],
  batch: ["Same batch", "Già pronta"],
  batchNote: ["The black arrow is added. The rest is the app.", "La freccia nera è aggiunta. Il resto è l’app."],
  h3: ["<time>3:00 pm</time> A friend invites you out on Friday.", "<time>15:00</time> Venerdì ti invitano a cena."],
  p3: [
    "Say you’re eating out, and Dandori suggests how to use the food that was planned. Friday’s chilli moves to Saturday, and a lasagne from the freezer covers Thursday’s lunch. Your plan stays as it is until you approve the new one.",
    "Segna che ceni fuori e Dandori ti propone come usare il cibo già previsto. La zuppa di venerdì passa a sabato e una lasagna dal freezer copre il pranzo di giovedì. Finché non approvi, il tuo piano resta com’è.",
  ],
  h4: ["<time>6:55 pm</time> Start the salmon.", "<time>18:55</time> Inizia il pollo."],
  p4: [
    "Dinner is at 7:30, and Dandori has worked out when to begin. Tonight the lasagne also comes out of the freezer, ready for lunch tomorrow.",
    "La cena è alle 19:30 e Dandori ha già calcolato quando iniziare. Stasera esce dal congelatore anche la lasagna, pronta per il pranzo di domani.",
  ],
  dayNote: ["The same Wednesday, seen at lunchtime.", "Lo stesso mercoledì, visto all’ora di pranzo."],
  h5: [
    "<time>Thursday, 9:00 am</time> Claude drafts the next plan. Code checks it. You decide.",
    "<time>Giovedì, 09:00</time> Claude prepara il prossimo piano. Il codice lo controlla. Decidi tu.",
  ],
  r1: ["Claude drafts", "Claude propone"],
  r1p: [
    "It works from your recipes, your goals and what’s in your kitchen, and it can propose new recipes.",
    "Parte dalle tue ricette, dai tuoi obiettivi e da quello che hai in cucina, e può proporre ricette nuove.",
  ],
  r2: ["The app checks", "L’app controlla"],
  r2p: [
    "Its own code tests every draft. A plan can’t use a portion before it’s cooked, or an appliance you don’t own. A draft that breaks a rule goes back to Claude.",
    "Il suo codice verifica ogni bozza. Un piano non può usare una porzione prima che sia cucinata, né un elettrodomestico che non hai. Una bozza che viola una regola torna a Claude.",
  ],
  r3: ["You approve", "Tu approvi"],
  r3p: [
    "Nothing changes until you say yes. You can read every step the AI took, and it never buys anything.",
    "Non cambia niente finché non dici di sì. Puoi leggere ogni passaggio dell’AI, e non compra mai nulla.",
  ],

  // Direction 2: sheet
  sheetTitle: ["A meal plan that survives your week.", "Un piano dei pasti che regge gli imprevisti."],
  sheetLede: [
    "Dandori plans your cooking around one grocery delivery, tells you what to do today, and replans when something changes.",
    "Dandori organizza i pasti attorno a una sola consegna della spesa, ti dice cosa fare oggi e rifà il piano se cambia qualcosa.",
  ],
  doubtsTitle: ["Four ways a meal plan falls apart", "Quattro modi in cui un piano salta"],
  q1: ["“What was I cooking tonight?”", "“Stasera cosa dovevo cucinare?”"],
  a1: ["The salmon. Start at 6:55.", "Il pollo. Inizia alle 18:55."],
  d1: [
    "Dandori shows what’s next, when to start cooking it and what to take out of the freezer.",
    "Dandori ti mostra cosa viene dopo, quando iniziare a cucinare e cosa tirare fuori dal congelatore.",
  ],
  q2: ["“I can’t cook every meal.”", "“Non posso cucinare a ogni pasto.”"],
  a2: ["Cook lunch on Wednesday and Friday’s is made too.", "Cucini il pranzo mercoledì ed è pronto anche quello di venerdì."],
  q3: ["“I’m out on Friday.”", "“Venerdì ceno fuori.”"],
  a3: ["Then Friday’s chilli can move to Saturday.", "Allora la zuppa di venerdì può passare a sabato."],
  q4: ["“I’m not logging everything I eat.”", "“Non mi metto a segnare tutto quello che mangio.”"],
  a4: ["You don’t have to. Correct only what went differently.", "Non serve. Correggi solo quello che è andato diversamente."],
  saysoTitle: ["The AI doesn’t get the last word", "L’ultima parola non è dell’AI"],
  saysoLede: ["Claude drafts the plans. This is who can do what.", "Claude prepara i piani. Ecco chi può fare cosa."],
  powersHead: ["Who can", "Chi può"],
  claude: ["Claude", "Claude"],
  app: ["The app", "L’app"],
  you: ["You", "Tu"],
  yes: ["Yes", "Sì"],
  no: ["No", "No"],
  w1: ["Draft a plan", "Preparare un piano"],
  w2: ["Send back a draft that breaks a rule", "Respingere una bozza che viola una regola"],
  w3: ["Approve a plan", "Approvare un piano"],
  w4: ["Buy the groceries", "Comprare la spesa"],
  rules: [
    "Claude works from your recipes, your goals and what’s in your kitchen, and can propose new recipes. The app’s own code then checks every draft: a plan can’t use a portion before it’s cooked, or an appliance you don’t own.",
    "Claude parte dalle tue ricette, dai tuoi obiettivi e da quello che hai in cucina, e può proporre ricette nuove. Poi il codice dell’app controlla ogni bozza: un piano non può usare una porzione prima che sia cucinata, né un elettrodomestico che non hai.",
  ],
  steps: ["You can read every step the AI took, beside the app’s answers:", "Puoi leggere ogni passaggio dell’AI, accanto alle risposte dell’app:"],

  // The end, the same in both
  meaning: ["Dandori: arranging a task so it runs smoothly.", "Dandori: organizzare un lavoro perché fili liscio."],
  me: [
    "I’m Simone Pedrazzi, a senior software engineer. Dandori is my personal project, built with Go, htmx, PostgreSQL and Claude.",
    "Sono Simone Pedrazzi, senior software engineer. Dandori è un mio progetto personale, fatto con Go, htmx, PostgreSQL e Claude.",
  ],
  invite: [
    'Cooking with it for real takes an invitation. You can ask me for one through <a href="https://simopzz.dev">simopzz.dev</a>.',
    'Per usarlo davvero in cucina serve un invito. Puoi chiedermelo tramite <a href="https://simopzz.dev">simopzz.dev</a>.',
  ],
  aboutMe: ["About me", "Chi sono"],
  howBuilt: ["How it’s built", "Com’è fatto"],
  code: ["The code on GitHub", "Il codice su GitHub"],
  madeUp: ["The screens are from the real app, with made-up data.", "Le schermate sono dell’app vera, con dati inventati."],

  // Alternative text
  altToday: [
    "Dandori’s Today page at 12:30 pm: lunch now is red lentil soup, above a strip of the day’s meals and their times.",
    "La pagina Oggi di Dandori alle 12:30: adesso a pranzo c’è pasta e ceci, sopra una striscia con i pasti del giorno e i loro orari.",
  ],
  altPlan: [
    "The plan as a grid of days and meals. Red lentil soup is cooked for Wednesday’s lunch and eaten again at Friday’s, with no flame.",
    "Il piano come griglia di giorni e pasti. La pasta e ceci si cucina per il pranzo di mercoledì e torna a quello di venerdì, senza fiamma.",
  ],
  altDay: [
    "Wednesday’s schedule: salmon with potatoes and peas at 7:30 pm, start at 6:55 pm. Out of the freezer tonight: lasagne, for lunch tomorrow.",
    "Il programma di mercoledì: pollo con riso e zucchine alle 19:30, inizia alle 18:55. Dal congelatore stasera: lasagne, per pranzo di domani.",
  ],
  altChange: [
    "A proposed plan waiting for an answer, with the buttons Approve and Reject with a note. Turkey chilli on Saturday and lasagne on Thursday are marked as changed.",
    "Una proposta di piano in attesa di risposta, con i pulsanti Approva e Rifiuta con una nota. La zuppa di lenticchie di sabato e le lasagne di giovedì sono segnate come modificate.",
  ],
  altAssumed: [
    "The morning’s schedule: porridge with apple at 7:30 am is stamped Assumed, with a pencil beside it to correct it.",
    "Il programma della mattina: il porridge con mela delle 07:30 ha il timbro Presunto, con accanto una matita per correggerlo.",
  ],
  altRun: [
    "The AI’s steps beside the app’s answers: the model asks to check a draft plan, and Dandori answers that it keeps every hard rule and misses 14 soft ones.",
    "I passaggi dell’AI accanto alle risposte dell’app: il modello chiede di controllare una bozza di piano e Dandori risponde che rispetta ogni regola rigida ma ne manca 14 flessibili.",
  ],
};
