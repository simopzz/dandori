package recipes

import "github.com/simopzz/dandori/internal/domain"

// pasteExamples are the one recipe in each Language the paste form holds where the pages
// say a script answers, which rulellm knows by its first line. It is no Recipe of the
// story's, so a Visitor can add it.
var pasteExamples = map[domain.Language]string{
	domain.English: "Shakshuka\n\nServes 2, 30 minutes.\n4 eggs, 400 g passata, 1 onion, 1 red pepper, 1 tbsp olive oil, 1 tsp cumin.\nSoften the onion and pepper in the oil with the cumin. Add the passata and simmer 10 minutes. Crack in the eggs, cover and cook 5 minutes.",
	domain.Italian: "Uova al pomodoro\n\nPer 2, 30 minuti.\n4 uova, 400 g di passata di pomodoro, 1 cipolla, 1 peperone rosso, 1 cucchiaio d'olio d'oliva, 1 cucchiaino di cumino.\nFai appassire la cipolla e il peperone nell'olio con il cumino. Aggiungi la passata e cuoci 10 minuti. Rompi dentro le uova, copri e cuoci 5 minuti.",
}
