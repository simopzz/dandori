# How common Ingredients are sold

Research for [#792](https://github.com/simopzz/dandori/issues/792), done on 2 January 2027. It asks whether one editable typical pack size per Ingredient describes how an Italian kitchen's food is bought, and where it breaks.

## The answer

Of 46 Ingredients, one typical size:

| Result | Ingredients | Share |
| :- | -: | -: |
| serves well as it is | 15 | 33% |
| serves well if it means the unit that is opened (one tin, one pot), measured drained | 8 | 17% |
| serves well once the User has set it to the size they buy, as shops sell two or more common ones | 13 | 28% |
| is only ever an estimate, as the food is loose or each pack weighs differently | 10 | 22% |

So one size is right from the start for about a third, for about half if it means the opened unit, and for about three quarters once edited. The last fifth is most of the fresh meat and fish, and much of the fruit and vegetables. For those, a typical size can say roughly how much will come, not how much came.

The groups are this research's judgement of the evidence in the table, not a published figure, and no Ingredient is weighted by how often it is bought.

## The traps

**1. The pack's weight varies.** Chicken breast, mince, salmon fillet and a wedge of Parmigiano are often sold at the weight that was cut. GS1 Italy has [a barcode for packs with no fixed weight](https://gs1it.org/files/sharing/1463590337/123/istruzioni-peso-variabile.pdf), which carries the price. In Open Food Facts about half the distinct raw chicken breast products (53%), mince (46%) and Parmigiano or Grana (46%) have a barcode of that kind. Entries of the same kind of food read [392 g](https://world.openfoodfacts.org/product/2198230004290), [271 g](https://world.openfoodfacts.org/product/2328130003776) and [1.2 kg](https://world.openfoodfacts.org/product/2214280009587) for chicken breast; [228 g](https://world.openfoodfacts.org/product/2190147004066) and [478 g](https://world.openfoodfacts.org/product/2093410009990) for salmon. Fixed trays exist too: [Coop Firenze](https://prenotalaspesa.coopfirenze.it/carne/pollo-tacchino-e-coniglio/pollo/) has bocconcini and fillets at 400 g.

**2. Several sizes are common.** Frozen peas come in [450 g, 700 g, 750 g, 1 kg and 1.5 kg](https://prenotalaspesa.coopfirenze.it/surgelati-e-gelati/verdure-e-minestroni/legumi-surgelati/) in one shop, eggs in [4, 6 and 10](https://prenotalaspesa.coopfirenze.it/uova-latte-e-latticini/uova/), fette biscottate in [315 g and 630 g](https://prenotalaspesa.coopfirenze.it/colazione/fette-biscottate/). The larger is often double the smaller, so a wrong size is wrong by a lot.

**3. A multipack is bought whole and opened one unit at a time.** Tuna is [3 tins of 56 g](https://prenotalaspesa.coopfirenze.it/alimenti-in-scatola-e-confezionati/pesce-e-carne-in-scatola/tonno/), chickpeas [3 tins of 230 g](https://prenotalaspesa.coopfirenze.it/olio-sughi-e-condimenti/conserve/conserve-di-verdure-e-legumi/), mozzarella [3 balls of 125 g](https://prenotalaspesa.coopfirenze.it/salumi-e-formaggi/formaggi-confezionati/mozzarelle/), yogurt [2 or 8 pots of 125 g](https://prenotalaspesa.coopfirenze.it/uova-latte-e-latticini/yogurt-e-dessert/yogurt-intero-bianco/). Two numbers matter: 168 g of tuna is what arrives, 56 g is what has to be used up once opened. Taking 168 g as the pack would make two sealed tins look open.

**4. Net and drained weights differ, and labels mix them.** An Ingredient is measured drained. A tin of chickpeas is [400 g net, 240 g drained](https://world.openfoodfacts.org/product/3560070361083); mackerel is 125 g and about 90 g; an 80 g tin of tuna holds [56 g](https://world.openfoodfacts.org/product/8003294502030/tonno-al-naturale). The same shop lists [cannellini named "400 gr"](https://prenotalaspesa.coopfirenze.it/olio-sughi-e-condimenti/conserve/conserve-di-verdure-e-legumi/0100766086900.html) at 240 g, and [mackerel named "125 gr"](https://prenotalaspesa.coopfirenze.it/alimenti-in-scatola-e-confezionati/pesce-e-carne-in-scatola/altro-pesce-in-scatola/0100123500020.html) at 90 g. A User who copies the large number from the tin records 67% too many chickpeas.

**5. Counted in pieces, sold by weight.** Bananas are sold as [800 g, 900 g or 1 kg](https://prenotalaspesa.coopfirenze.it/frutta-verdura-e-legumi/frutta-fresca/banane/), lemons as [700 g, 750 g or 1 kg](https://prenotalaspesa.coopfirenze.it/frutta-verdura-e-legumi/frutta-fresca/agrumi/). An Italian health authority counts [one banana as 150 g, and 200 g of zucchine as 2 or 3](https://www.aslroma1.it/uploads/files/01_33_Frutta_e_Verdura__1_.pdf), so a 900 g pack is about 6 bananas; the number that comes still varies. Eggs are the exception: sold by the piece, with [a medium egg between 53 and 63 g](https://eur-lex.europa.eu/eli/reg_del/2023/2465).

**6. Loose food has no pack.** At the counter, or from an open crate, the User chooses the amount. Online the same food gets a nominal weight: "Zucchine chiare" are [800 g](https://prenotalaspesa.coopfirenze.it/frutta-verdura-e-legumi/verdura-fresca/zucchine/0100181060010.html) in one shop, and a [600 g tray](https://glovoapp.com/en/it/pescara/stores/conad-psr) in another. What arrives against that nominal weight could not be checked.

**7. One Ingredient, several forms.** "Chickpeas" are 240 g drained from a tin, or [500 g dried](https://world.openfoodfacts.org/product/8001735016818); Parmigiano is a wedge, or 100 g grated. Spinach is a fresh bag or a 1 kg frozen one. If one Ingredient covers both forms, no single size fits it, and for dried pulses the grams do not mean the same food.

**8. Opening a pack does not always start a clock.** This follows from the sizes, and is not something a source states. An opened tray of chicken or a tin of chickpeas must be used soon; an open bag of frozen peas, 500 g of pasta or a jar of honey need not be. The same "500 g pack" should push the Plan for one and not for the other. Likewise, frozen spinach in cubes can be taken out a few at a time, which a frozen tray of chicken cannot.

## The table

**Group**: A, one size serves; B, one size serves if it is the opened unit, drained; C, several common sizes, so the User's own; D, an estimate only. **OFF** is the share of Italian Open Food Facts products of that kind at a size, among those with a size recorded. **Coop** is Coop Firenze's online shop, **Conad**, **Penny** and **Cicalia** the other shops in Sources.

| Ingredient | Group | Sizes commonly sold | How | Evidence |
| :- | :-: | :- | :- | :- |
| Petto di pollo a fette | D | 250–400 g, family trays 600–800 g | Tray, often variable | Coop 250, 300, 400; Conad 400; half of OFF's products variable |
| Bocconcini di pollo | D | 300–400 g | Tray, fixed or variable | Coop 400; OFF 220–500, thin (11) |
| Macinato di bovino | D | 350–550 g | Tray, often variable | Coop 450–500; Conad 350; OFF 350–500, thin (15) |
| Salmone, fillet | D | 150–400 g; frozen 250 g | Counter or tray; frozen as 2 x 125 g | Coop 400 (fresh); OFF 250 frozen |
| Uova | C | 6 and 10, also 4 | Carton, by the piece | OFF 80 of 6, 32 of 10, 24 of 4 |
| Tonno al naturale | B | 80 g tin (56 g drained), also 160 g (112 g) | Single, or 2, 3, 4 or 6 together | Coop 3 x 56, 112; OFF 3 x 80 g most common |
| Sgombro al naturale | B | 120–125 g tin (about 90 g drained) | Single tin | Coop 90, 98, 63; OFF 120, 125 |
| Ceci | B | 400 g tin (240 g drained), 3 x 230 g | Single or 3 together | Coop; OFF 26% at 400 g, mixed with dried |
| Fagioli | B | 400 g tin (240 g drained), 3 x 230 g | Single or 3 together | Coop; OFF 22% at 400 g, mixed with dried |
| Lenticchie | B | 400 g tin (240 g drained), 230 g | Single tin | Coop 230; OFF 34% at 400 g, mixed with dried |
| Piselli surgelati | C | 450 g and 1 kg, also 600–750 g, 1.5 kg | Bag | OFF 33% each |
| Spinaci surgelati | C | 450 g and 1 kg, also 400–900 g | Bag, leaf or cubes | OFF 30% 1 kg, 24% 450 g |
| Fagiolini surgelati | C | 450 g and 600 g, also 1 kg | Bag | OFF 35% 600 g, 30% 450 g |
| Broccoli surgelati | C | 400–600 g | Bag | Coop 400; OFF most often 600 |
| Frutti di bosco surgelati | A | 300 g | Bag | Coop 300; OFF 300, thin |
| Misto per soffritto surgelato | A | 150 g, also 300 g | Bag or box | OFF 71% |
| Ricotta | A | 250 g, also 2 x 100 g | Tub | OFF 45%; Coop 7 of 12 |
| Yogurt greco | B | 150 g pot, also 500 g and 1 kg | Single pot | OFF 48% at 150 g |
| Yogurt bianco | B | 2 x 125 g, 500 g | Multipack or large pot | OFF 24% and 19% |
| Latte | A | 1 l, also 500 ml | Bottle or carton | OFF 75% |
| Mozzarella | B | 125 g ball (drained), 3 x 125 g | Single or 3 or 4 together | Coop; OFF spread |
| Parmigiano, Grana | D | Wedges of about 200–350 g, grated 100 g | Wedge, often variable | OFF nearly half variable |
| Burro | C | 250 g and 125 g | Block | OFF 42% and 30% |
| Pane in cassetta integrale | A | 400 g, also 500 g | Bag | Coop 400; OFF's largest group |
| Pane fresco | D | About 500 g, also 250 g and 1 kg | Loaf, or by weight | Coop |
| Fette biscottate integrali | C | 315–324 g and 630–648 g | Box (36 slices in 315 g) | OFF 36% and 19%; Coop |
| Fiocchi d'avena | A | 500 g | Bag or box | OFF 53% |
| Granola | C | 375 g, also 250–500 g | Bag or box | Coop 10 of 12 (with muesli) at 375; OFF spread |
| Pasta di semola | A | 500 g, also 1 kg | Box or bag | OFF 68% |
| Riso | A | 1 kg, also 500 g | Box | OFF 58% and 24% |
| Passata | A | 680–700 g | Bottle | OFF 43%; Coop 680, 700, 1 kg |
| Pelati | A | 400 g tin (240 g drained), 800 g | Tin | OFF 51% |
| Burro di arachidi | A | 340–350 g | Jar | Coop 350; OFF 28%, sport brands 500 g–1 kg |
| Marmellata | A | 330–370 g | Jar | OFF 48%; Coop 370 |
| Miele | C | 400 g, 500 g and 250 g | Jar | OFF 22%, 27% and 17% |
| Mandorle | C | 100–250 g, also 400 g and more | Bag | OFF: no size over 16% |
| Cioccolato fondente | A | 100 g | Bar | OFF 52%; Coop |
| Olio extravergine | C | 750 ml and 1 l, also 500 ml | Bottle | OFF 37%, 25% and 18% |
| Banane | D | 700 g–1 kg | Loose or bunch | Coop 800–1000; Conad and Penny 700 |
| Limoni | D | 500 g–1 kg | Net or loose | Coop 700–1000; Conad 700 |
| Patate dolci | D | 800 g–1 kg | Loose or tray | Coop 800; Cicalia "1 kg circa"; thin |
| Patate | C | 1, 1.5, 2 and 2.5 kg | Bag | Coop, 1.5 kg most common; OFF 2 kg |
| Pomodori ciliegini | C | 250–500 g | Punnet | Coop 300, 400; Conad, Cicalia 500 |
| Cipolle | A | 1 kg, also 500 g | Net | Coop, Cicalia |
| Carote | A | 1 kg, also 500–750 g | Bag | Coop, Cicalia |
| Zucchine | D | 600–900 g | Tray or loose | Conad and Penny 600; Coop 800–900 |

Pelati are in A although they have a drained weight, as a recipe usually takes the tin with its juice. An Ingredient measured drained would put them in B.

## How well a model guesses

Before any lookup, the model that did this research wrote one size for each of the 46. Against the table's sources:

- **33 (72%) matched** the most common size in Open Food Facts or Coop Firenze, within 5%.
- **9 (20%) were a real size but not the most common**: macinato (400 g), salmone (250 g), frozen spinach and green beans (450 g), Parmigiano (250 g), olio (1 l), banane (1 kg), limoni (500 g), patate dolci (1 kg).
- **4 (9%) missed**: frozen broccoli (guessed 450 g), granola (350 g), mandorle (200 g), zucchine (500 g).

It guessed the drained weights of tuna, mackerel and pulses correctly. Packaged food was mostly right; the errors are mainly in fresh food, and in frozen food with several sizes.

This is a small informal check. One model guessed once and scored itself, two sources allow a generous match, and a match with the most common size is not a match with what a User buys. It supports letting the agent suggest a size the User can edit. It does not support trusting one for groups C and D.

## Sources and limits

- **[Open Food Facts' data export](https://world.openfoodfacts.org/data)** of 28 December 2026: 275,294 products tagged as sold in Italy, sorted into Ingredients by name and category with simple filters, so some neighbouring products slip in. Volunteers enter it, it counts products and not sales, and most entries have no size. Variable-weight packs were counted once per item code, as each purchase otherwise looks like a new product.
- **[Coop Firenze's online shop](https://prenotalaspesa.coopfirenze.it/)**: the products shown first (at most 12) in 36 categories. One regional chain, whose own brand comes first.
- **Conad on Glovo** in [Brescia](https://glovoapp.com/en/it/brescia/stores/conad-vbs), [Parma](https://glovoapp.com/en/it/parma/stores/conad-pmf), [Pescara](https://glovoapp.com/en/it/pescara/stores/conad-psr) and [Milan](https://glovoapp.com/en/it/milano/stores/conad-mil), [Penny on Glovo](https://glovoapp.com/en/it/valenza/stores/penny-vlz), and [Cicalia](https://www.cicalia.com/it/1012-verdura-fresca): a few dozen products.
- ALDI, Carrefour and Bennet refuse automated access, so they were left out. Open Food Facts' search needs an account; its export is what it offers instead.
- **Thin evidence**: how far a tray's weight strays from its listed weight, which no source shows; how loose food is sold in the shop itself; bocconcini, mince, sweet potatoes and zucchine, with few entries each.
