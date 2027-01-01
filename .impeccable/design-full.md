---
name: Dandori
description: A meal-planning co-pilot whose days and Cycles are grids of time, so the interface shows its grid.
world: "crouwel-grid-specimen"
colors:
  ground: "#ffffff"
  grid-hairline: "#ececec"
  surface: "#ffffff"
  ink: "#111111"
  soft-ink: "#595959"
  rule: "#111111"
  row-hairline: "#bdbdbd"
  fill: "#111111"
  fill-hover: "#3b3b3b"
  on-fill: "#ffffff"
  next: "#ff4f1f"
  next-text: "#c93a0c"
  void: "#cc0033"
  miss: "#fdf2b0"
  veil: "#11111166"
  slot-breakfast: "#ff6fb5"
  slot-lunch: "#00b37a"
  slot-snack: "#8a3ffc"
  slot-dinner: "#3a4bff"
  slot-thaw: "#7fd4ff"
  slot-prep: "#111111"
typography:
  display:
    fontFamily: "Hanken Grotesk, Zen Kaku Gothic New, Hiragino Kaku Gothic ProN, Noto Sans JP, system-ui, sans-serif"
    fontSize: "7.5rem"
    fontWeight: 800
    lineHeight: 0.8
    letterSpacing: "-0.04em"
    fontFeature: "pnum"
  headline:
    fontFamily: "Hanken Grotesk, Zen Kaku Gothic New, Hiragino Kaku Gothic ProN, Noto Sans JP, system-ui, sans-serif"
    fontSize: "2.25rem"
    fontWeight: 800
    lineHeight: 1.05
    letterSpacing: "-0.03em"
  headline-desktop:
    fontFamily: "Hanken Grotesk, Zen Kaku Gothic New, Hiragino Kaku Gothic ProN, Noto Sans JP, system-ui, sans-serif"
    fontSize: "3rem"
    fontWeight: 800
    lineHeight: 1.05
    letterSpacing: "-0.03em"
  title:
    fontFamily: "Hanken Grotesk, Zen Kaku Gothic New, Hiragino Kaku Gothic ProN, Noto Sans JP, system-ui, sans-serif"
    fontSize: "1.5rem"
    fontWeight: 800
    lineHeight: 1.15
    letterSpacing: "-0.015em"
  subtitle:
    fontFamily: "Hanken Grotesk, Zen Kaku Gothic New, Hiragino Kaku Gothic ProN, Noto Sans JP, system-ui, sans-serif"
    fontSize: "1.125rem"
    fontWeight: 700
    lineHeight: 1.3
  body:
    fontFamily: "Hanken Grotesk, Zen Kaku Gothic New, Hiragino Kaku Gothic ProN, Noto Sans JP, system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.5
    fontFeature: "tnum"
  label:
    fontFamily: "Hanken Grotesk, Zen Kaku Gothic New, Hiragino Kaku Gothic ProN, Noto Sans JP, system-ui, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 600
  dateline:
    fontFamily: "Hanken Grotesk, Zen Kaku Gothic New, Hiragino Kaku Gothic ProN, Noto Sans JP, system-ui, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 600
    letterSpacing: "0.08em"
  stamp:
    fontFamily: "Hanken Grotesk, Zen Kaku Gothic New, Hiragino Kaku Gothic ProN, Noto Sans JP, system-ui, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 800
    lineHeight: 1.25
    letterSpacing: "0.08em"
  mono:
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, monospace"
    fontSize: "0.875rem"
rounded:
  none: "0"
spacing:
  space-1: "0.25rem"
  space-2: "0.5rem"
  space-3: "0.75rem"
  space-4: "1rem"
  space-5: "1.5rem"
  space-6: "2.5rem"
  space-7: "4rem"
  grid-phone: "1.5rem"
  grid-desktop: "2.5rem"
  tap: "2.75rem"
  rule: "2px"
  measure: "50rem"
  rail: "12.5rem"
components:
  button-primary:
    backgroundColor: "{colors.fill}"
    textColor: "{colors.on-fill}"
    rounded: "{rounded.none}"
    padding: "0 1.5rem"
    height: "{spacing.tap}"
  button-primary-hover:
    backgroundColor: "{colors.fill-hover}"
    textColor: "{colors.on-fill}"
  button-text:
    backgroundColor: "transparent"
    textColor: "{colors.ink}"
    padding: "0 0.5rem"
    height: "{spacing.tap}"
  button-text-disabled:
    textColor: "{colors.soft-ink}"
  input:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.none}"
    padding: "0.5rem 0.75rem"
    height: "{spacing.tap}"
  tab:
    backgroundColor: "{colors.ground}"
    textColor: "{colors.ink}"
    height: "4rem"
  tab-current:
    backgroundColor: "{colors.fill}"
    textColor: "{colors.on-fill}"
  segment-chosen:
    backgroundColor: "{colors.fill}"
    textColor: "{colors.on-fill}"
    height: "{spacing.tap}"
  stamp:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    typography: "{typography.stamp}"
    rounded: "{rounded.none}"
    padding: "0.125rem 0.375rem"
  stamp-plain:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
  stamp-tentative:
    textColor: "{colors.soft-ink}"
  stamp-succeeded:
    backgroundColor: "{colors.fill}"
    textColor: "{colors.on-fill}"
  stamp-void:
    backgroundColor: "{colors.void}"
    textColor: "{colors.on-fill}"
  stamp-on-ink:
    backgroundColor: "transparent"
    textColor: "{colors.on-fill}"
  filter-chip:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.none}"
    padding: "0 0 0 0.5rem"
  filter-chip-clear-hover:
    backgroundColor: "{colors.fill}"
    textColor: "{colors.on-fill}"
  alert:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    padding: "0.75rem 1rem"
  notice:
    backgroundColor: "{colors.fill}"
    textColor: "{colors.on-fill}"
    width: "24rem"
  fab:
    backgroundColor: "{colors.fill}"
    textColor: "{colors.on-fill}"
    rounded: "{rounded.none}"
    height: "3.5rem"
    padding: "0 1rem"
  sheet:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    width: "min(44rem, 60vw)"
  slot-key:
    backgroundColor: "{colors.slot-dinner}"
    width: "0.375rem"
    height: "1.75rem"
  panel-sheet:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    padding: "1rem 1rem 1.5rem"
    width: "22rem"
  plan-grid-slot-column:
    backgroundColor: "{colors.surface}"
    width: "7.75rem"
  plan-grid-cell:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    padding: "0.5rem"
    width: "5.5rem"
    height: "4.25rem"
  plan-grid-today:
    backgroundColor: "{colors.fill}"
    textColor: "{colors.on-fill}"
  grid-mark:
    backgroundColor: "{colors.slot-prep}"
    size: "0.625rem"
  proposal-band:
    backgroundColor: "{colors.fill}"
    textColor: "{colors.on-fill}"
    padding: "1rem 1.5rem"
  button-on-ink:
    backgroundColor: "{colors.on-fill}"
    textColor: "{colors.fill}"
    rounded: "{rounded.none}"
    height: "{spacing.tap}"
  button-on-ink-hover:
    backgroundColor: "{colors.grid-hairline}"
    textColor: "{colors.fill}"
  run-facts:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.none}"
    padding: "0.5rem 0.75rem"
  say-model:
    backgroundColor: "{colors.grid-hairline}"
    textColor: "{colors.ink}"
    rounded: "{rounded.none}"
    padding: "0.5rem 0.75rem"
    width: "38rem"
  say-dandori:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.none}"
    padding: "0.5rem 0.75rem"
    width: "38rem"
  conversation-live:
    backgroundColor: "{colors.next}"
    textColor: "{colors.next-text}"
    typography: "{typography.label}"
    height: "0.5rem"
---

# Design System: Dandori

The frontmatter holds the tokens and is normative. The prose says where each one goes and why.

This file says how each thing looks, to the exact size and timing. How a page is built (the CSS token names, the templ components, the CI guardrails) is in `docs/design.md`. A change to a page's look updates both, and one to a token, a named rule or a Do or Don't then rebuilds the `DESIGN.md` map with `mise run design-map`.

## Overview

**Creative North Star: "The Grid Specimen"**

A day and a Cycle are grids of time, so the interface shows its grid. Every page sits on white, ruled with faint hairlines one cell apart, and big things line up with those cells. Ink sets the type and draws the rules. Whatever is current is reversed into an ink block. Content reads like a departures board: a heading on a heavy rule, then hairline rows straight under it.

Colour is scarce and each colour means one thing: orange for next/now, red for VOID, highlighter yellow for a Target missed, and one colour per Slot, each cool, purple or pink. Everything else is ink and white. State is printed as a word in a square (a Stamp), not carried by hue. The density is that of an operating tool, with one grotesque, tabular numerals, square corners and no shadows. The world refuses the meal-planner default of a week of rounded cards.

**Key Characteristics:**
- A visible construction grid behind every page; big things land on its cells.
- Ink on white: 2px rules under headings and round boxes, 1px hairlines between rows.
- The current thing is reversed: white on an ink block.
- Colour is semantic and scarce: orange for next/now, red for VOID, yellow for a Target missed, one cool, purple or pink colour per Slot.
- State is a printed Stamp in bold capitals.
- Square corners, flat colour, no drop shadows.

## Colors

Ink on white, with four reserved signals: orange for time, red for failure, yellow for a Target missed, and the Slots' own colours. Warm means look, cool means when: the warm hues are the signals, and the Slots are cool, purple or pink.

### Primary
- **Ink** (`ink`, `rule`, `fill`): type, 2px rules, a field's box, a sheet's edge, and every reversed block (primary button, current tab, chosen segment, Notice, add button). 18.9:1 on white.
- **Lifted Ink** (`fill-hover`): a primary or add button under the pointer, and the second stripe of a busy button. White on it is 11:1.

### Secondary
- **Signal Orange** (`next`): the next time on Today, the now line, a going Run's live mark, and in the demo the outline of what to press next. It is 3.3:1, so it is for large type and marks, never small words.
- **Burnt Signal** (`next-text`): next/now set small. 5.1:1.

### Tertiary
- **VOID Red** (`void`): the VOID stamp, an Alert's box, a refused field's box and error line, a failed Trace Event's kind, and the urgent row's Seal. 5.8:1.

### Miss
- **Miss Highlighter** (`miss`): a cell, a Target's average or a day panel's row whose value missed a Target softly, and the legend's swatch of it, and nothing else, over or under. Ink on it is 16.6:1. No Slot is yellow, so it is not close to any Slot colour.

### Slot Colours
Breakfast Pink, Lunch Green, Snack Purple, Dinner Blue, Thaw Ice (a thaw and the freezer), and Prep Ink (a Prep Session is an ink block). They colour a Slot key, a block on a day's strip, a Plan grid row's head bar, the small square of the Delivery day's freezer mark (Thaw Ice), and the Kitchen's Freezer heading (Thaw Ice) and a Portion Lot's next Slot.

### Neutral
- **Paper White** (`ground`, `surface`): the ground, and fields, segments, sheets, stamps and open rows on it.
- **Grid Hairline** (`grid-hairline`): the construction grid.
- **Row Hairline** (`row-hairline`): between rows and table cells, darker than the grid under it.
- **Soft Ink** (`soft-ink`): hints, metadata, a row's details, `dt`, dashed stamps, a disabled text button. 7:1.
- **Veil** (`veil`, ink at 40%): behind an open sheet.

### Named Rules
**The Next/Now Rule.** Orange marks next and now, and nothing else. A selected day is outlined in ink.

**The VOID Rule.** Red means VOID: a failure, a broken hard rule or a refused field. A Delete button is ink with a double underline, and the step that asks first is what protects it.

**The Slot Ownership Rule.** The Slot colours belong to the Slots, and a Slot's name always goes with its colour, shown or `sr-only`.

**The Warm Signal Rule.** Warm hues are signals: red for VOID, orange for next/now, yellow for a miss. A Slot never takes red, orange or yellow, so a signal never reads as a meal. A Slot's colour never carries it alone: its name goes with it (a key, a grid row's head, a board row), or its place on the hours (the strip, which repeats the named board under it), so a User who can't tell two Slot colours apart still reads every Slot.

**The Highlighter Miss Rule.** A soft miss on a Target is a highlighter-yellow cell, never red: on the Plan, a day's value more than 25% off, or the average off at all, the whole cell filled, so a missed day stands out across the row. Its figure stays ink, followed by a 1rem outlined up or down arrow icon in ink that says which way, for colour-blind users and in forced colours. A legend under the grid shows a yellow swatch beside what it means. In forced colours, which drop the yellow, a miss is a dotted box inside its cell, apart from the chosen day's outline, and today's head stays reversed in system colours.

## Typography

Hanken Grotesk (variable 100–900, self-hosted, `font-display: optional`, preloaded) does all the work. Zen Kaku Gothic New 700 sets the Japanese, subset to the kana and kanji the pages show. Weight and size make the hierarchy, and numerals are tabular so times and quantities line up.

### Hierarchy
- **Display**: the monumental next time on Today, after an "@" at 0.7 of its size on the digits' baseline, in Signal Orange, 10rem from 900px. Its figures are proportional, as a tabular 1 leaves a gap this large. In a column narrower than its widest ("@ 10:00 pm") it shrinks to fit. It has no other use.
- **Headline**: a page's only `h1`, balanced.
- **Title**: a Section's heading over its 2px rule, and a sheet's title.
- **Subtitle**: an `h3` in a Section, the last heading step.
- **Body**: everything else. A row's title is set at 600. A hint is soft ink at 0.875rem, the floor.
- **Label**: field labels, tab names, table heads (at 700).
- **Dateline**: the page's Japanese name (at 0.875rem, untracked) and today's short date, in capitals on one line (`台所 · MON, DEC 7`). It sits in the shell, never over a title: under the wordmark in the rail, and in the phone's top bar.
- **Stamp**: a Stamp's word, uppercase.
- **Wordmark**: 段取り at 700 over "dandori", lowercase at 400 in soft ink, its letters spread to the kanji's width: 1.25rem over 0.875rem in the phone's top bar, 1.5rem over 1rem at the rail's head.

### Named Rules
**The Floor Rule.** Nothing a User reads to act on is set under 0.875rem. Only 0.75rem capitals go below it: a Stamp and the dateline.

**The Tracking Rule.** Letter-spacing opens only the small capitals (+0.08em) and tightens only the titles (the display -0.04em, `h1` -0.03em, `h2` and a Section's heading -0.015em). The wordmark's "dandori" is spread to fit the kanji, not tracked.

## Layout

`body` draws the grid across the whole screen. From 900px a fixed left rail five cells wide holds the wordmark and the dateline at its head (three cells tall), the tabs as words, and Runs at its foot. The page starts one cell after the rail and one cell down, in a single left-aligned column twenty cells wide. On a phone the page has 1.5rem of top padding and 1rem at the sides, under a 3rem top bar (the wordmark left, the dateline right) and over a fixed 4rem bottom tab bar. A page with a floating add button ends far enough below it for its last row to scroll clear of the button. Runs is not a phone tab: the Profile links it. A page header is at least three cells tall on a phone and two on desktop (Today's, whose title is unseen, takes no room), so the first Section's rule lands on a line of the grid. Only that one: a later Section's rule falls where the content above it ends, which is a known limit of the build, not a licence to break the grid elsewhere. From 1200px a page with a decision beside a long list adds a sticky side column (20–26rem), one cell to the right of the main one.

Sections are 2.5rem apart, and the page header ends 2.5rem above the first. Rows have 0.75rem vertical padding. A form's fields stack 1rem apart, with its actions 1.5rem below. Every target is at least 44px. On a phone a table's column gaps narrow to 8px so four figures fit in 360px.

A wide table sits in a 2px ink box of its own that scrolls sideways, never the page: the Plan grid's box holds a sticky Slot column (7.75rem, wide enough for a Target's average on one line; 5.25rem on a phone with the Slot's colour down its start) at its start and days of at least 5.5rem sharing the room, and it opens scrolled to the day asked for, or else today. While the days don't all fit, they widen so a whole number fills the room after the sticky column, and the box comes to rest on a whole day, never one cut at an edge. From 1440px, where the grid beside it still holds a week, the Plan widens past the measure into a board: the grid on the left and a standing day panel (18–22rem) one cell to its right.

Breakpoints: 640px (a component leaves its phone layout: board lines, a row's action, tables, cell labels), 900px (rail and desktop grid), 1200px (side column), 1440px (the Plan's standing PanelSheet).

## Elevation & Depth

**The Flat Ground Rule.** Rules, reversal and the veil carry all depth. A drop shadow never does. An open edit row lifts by being boxed in a 2px ink rule on white. A refused field thickens its red box with a 1px inset line. Overlays stack by z-order and the top layer, each a flat block with a 2px ink edge or an ink fill. A sticky column draws its edge as a flat 2px inset ink line, because collapsed borders stay behind as it sticks; that line is a rule, not a shadow.

## Shapes

Every corner is square, including the icons. Line weight sets rank: a 2px ink rule for a heading, a box, an edge or a stamp; a 1px ink line for a rows caption; a 1px grey hairline between rows. A dashed line means not yet sure. A double line means sent back, or destructive. Icons sit on a 20×20 grid with a 2-unit square-ended stroke, in straight lines on whole units, with squares where circles would be. The only patterns are hard-stop lines: the grid and the busy stripes.

## Components

### Buttons
At most one ink block is in view. Every other action is underlined words.
- **Primary:** an ink block with a 2px border in its fill, its words at 600 1rem. It moves down 1px when pressed. Under the pointer it turns Lifted Ink (0.15s).
- **Focus** (every control): a 3px ink ring with a 2px gap, so a focused field never reads as refused.
- **Busy:** after 300ms, ink/lifted-ink stripes run along a primary button (0.4s loop). A text button turns soft with a dotted underline.
- **Text:** a 1.5px underline at 0.2em offset, 3px under the pointer. A negative margin returns its padding, so the text lines up with the column. Disabled, it is soft ink with no underline.
- **Destructive:** a text button with a double underline, in ink. In the removal dialog, where it is the one thing asked, it is the dialog's block of ink edged with a double rule (2px white, then 2px ink), at the far end after Back.
- **Add (FAB):** fixed at the bottom right, an icon then what it adds in white at 600 on ink. An optional chevron segment, split off by a 1px white line, opens a flat menu boxed in a 2px ink rule, its options split by hairlines, the chosen one reversed in ink.

### Stamps
- **Style:** bold capitals in a 2px ink square on white. Every printed state is a Stamp: a short label on a row (NEW, STAPLE) is a plain one.
- **States:** PLAIN in ink, a fact neither unsure nor a verdict (ORDERED, CHANGES REPORTED); ASSUMED and TENTATIVE dashed in soft ink; CHANGED in ink; SENT BACK with a 4px double ink line; a good verdict (APPROVED, STORED) reversed in ink; VOID reversed in red. An ordinary state, such as a Run that succeeded or a Delivery that came, is plain words or none.
- **On ink:** inside an ink band a Stamp keeps its 2px square, drawn white on the ink with no ground of its own.
- **Seal:** a 0.75rem square of VOID red before an urgent row's title, always with text that says why.
- **Filter chip:** what a list is narrowed by (the Library filtered by an Ingredient), in plain words, not capitals, in a 2px ink square on white like a Stamp's, then a 44px cross that clears it, reversed in ink under the pointer. It names a filter, not a state, so it is never a Stamp.

### Rows and Sections
- **Section:** a Title heading on a 2px ink rule, content straight under it, unnumbered.
- **Row:** a hairline-separated line at least 44px tall: the title at 600, the figure in soft ink, details as a soft 0.875rem second line. From 640px an action ends the first line.
- **Meta line:** details joined by a middle dot keep the dot with the words before it (a no-break space before "·"), so a wrapped line never starts with the dot.
- **Edit row:** opens in place, boxed in a 2px ink rule while open, its summary on a dashed hairline. Its chevron turns over 0.15s.
- **Figures:** equal-width tabular columns under a soft head line naming the value and unit over its Target.
- **Fold row:** a row that opens in place to read, unboxed, its chevron turning.
- **Rows head:** a small 700 caption over a list, on a 1px ink line.
- **Disclosure:** a group a click away, its summary a quiet 600 line on a hairline with a chevron that turns over when open.

### Fields
- **Style:** a 2px ink box, the label 4px above at 600 0.875rem, then a hint in soft ink, which carries the unit.
- **Error:** the box turns red with a 1px inset line; the error line below is red, 600, 0.875rem, led by a bold "!".
- **Search:** the same box with the square magnifier inside on the left.
- **Segmented:** square toggles in one 2px ink box, split by 2px rules, the box's own ink in a rule-wide gap, so a set that wraps keeps its rules and each option grows to fill its line. An option not chosen underlines under the pointer.
- **Check:** a 1.25rem checkbox, a square in 2px ink reversed with a white check when ticked (soft ink while disabled), before its label, the whole line its target. Checks fill as many 10rem columns as the width allows.
- **Read-only:** A textarea the User can't type in (the demo's recipe to paste) keeps its 2px ink box, transparent on the ground, as tall as its text and with no resize handle.
- **Field row:** Fields side by side (at least 5.5rem each) share their label, control and error rows, so the controls line up when a label wraps.

### Navigation
- **Desktop rail:** a 2px ink right edge. Tabs are words at 1rem 600, 44px tall. The current tab is a full-width ink block; under the pointer a tab is underlined.
- **Phone:** the top bar has a 2px ink bottom rule and holds the wordmark and the dateline (the page's Japanese name and today's date). The bottom bar has five tabs, each an icon over a 0.875rem 600 name. Before a Language is chosen it is hidden.
- **Rail's head:** the wordmark, a 1px hairline and the dateline, centred in it together and left-aligned. The hairline runs from the wordmark's left edge to 1.5rem before the rail's edge, whatever the date's length. The dateline is never boxed: a thin box with small capitals is a Stamp.
- **Page header:** the `h1`, with nothing above it. What a page is of may sit beside the title at 400 1rem in soft ink after a dot, under it without the dot on a narrow screen.
- **Language switch:** on the pages before signing in, each Language named in itself at 0.875rem in soft ink, the current one ink at 700.

### Sheets, Alerts, Notices
- **Sheet:** a modal `<dialog>` over the veil. On a phone it rises from the bottom (max 90dvh, 2px ink top edge); on desktop it slides from the right (full height, 2px ink left edge). Its scrollbar is ink on white, as the page's is. It moves 0.22s on cubic-bezier(0.2, 0.8, 0.2, 1). Its head is the title on a 2px rule with Close at the end. A removal step is the one centred dialog.
- **Panel sheet:** the same sheet, standing open from 1440px as a sticky panel beside the page's main content, boxed in a 2px ink rule, its Close hidden; its heading is a Title on a 2px rule. Opened as a sheet, its Close stands at the end of that Title's line, on its rule. Below 1440px it is a closed sheet that a link swaps and opens; without JS its content shows in place under the page.
- **Alert:** a 2px VOID red border; the first line bold.
- **Verbatim:** a paste or a Trace Event's data, kept as written, in a 1px hairline box.
- **Notice:** at the top of the screen, or at the foot of an open sheet on every width, 1rem in from its edges on a phone and above its keyboard, holding the check, the text and Close. A 2px white inner line drains clockwise over 5s, pausing while hovered or focused. It drops in and rises out.
- **The demo's footer:** in the demo only, a page ends, a section's space below its content, with one underlined link in soft ink at 0.875rem, regular weight, ink on hover: Privacy, or "Back to the demo" on the privacy page.
- **The demo's guide:** in the demo only, an ink strip at the foot, right of the rail on desktop and above a phone's tabs, over an open sheet too. A Demo stamp and the time on its first line, which is all that shows once folded; under it four numbered steps, the one at hand white, those done in the hover ink with a check, those to come outlined. What to press next on the page has a 4px outline in `next`, pulsing three times over 4.2s, then holding, still without motion. From 640px the steps show their names, as wide as each other, the words and their button stand side by side, and the ways out end the first line; below it only the step at hand is named.
- **Busy bar:** 4px across the top, ink blocks 1rem wide on a 2rem period marching right (0.6s loop), shown only after 300ms, and never for a request no one waits on (Today refreshing itself).
- **Reduced motion:** every transition and animation is off. The busy bar stands still and whole and still waits its 300ms; a Notice appears and goes without moving, its line whole.

### Slot Key
A bar before what fills the Slot, with the Slot's name for a screen reader. A Slot nothing fills keeps its place as an empty bar outlined in Row Hairline.

### Today
- **Next time:** the time comes first: the display at 800, line-height 0.8, -0.04em, proportional figures, with "am"/"pm" at 2.25rem. Under it, "NEXT · PREP SESSION · IN 40 MIN" or "NOW · LUNCH", or "NOW · PREPARING FOR 1:00 PM" while the time is the one it is prepared for, in 1rem 800 capitals (1.25rem from 900px) at +0.08em in Burnt Signal; then its title (an `h2`, 1.5rem, 3rem from 900px), its details in soft ink (none for a Portion cooked at the Slot now), and its actions: "Open the steps" (the ink button, when it has a Recipe) and "Report a change…" (a text button, disabled until Deviations are logged). The `h1` is for screen readers only. The markup puts what and when before the time, so a screen reader says "Now · lunch @ 1:00 pm"; the visual order is set in CSS (the time's flex `order`).
- **Day strip:** the day's 24 hours, two cells tall in a 2px ink box. Each Slot a Portion fills is an hour-wide block in its colour; a Prep Session is ink from its start to its Slot; tonight's thaws sit on a half-cell lane underneath, at dinner, in Thaw Ice. A 3px orange now line crosses both, with the hours 0, 6, 12, 18, 24 under it in soft ink. It is hidden from screen readers, as the board lists the same.
- **Board row:** fixed columns: the time (4.5rem, 700) and the Slot key down both lines, what fills the Slot at 600 on a line of its own, and under it, at 0.875rem in soft ink, the Slot's name and where it comes from, then when to start at 600 in ink, until the Slot's time. What has passed is soft ink at 400, stamped ASSUMED at that line's end, or under it where it doesn't fit, with the Slot's name alone, unless nothing filled it or the kitchen didn't hold its Portion. The pencil at a row's end is a target of its own, opening the Slot's sheet, which starts with what was assumed there once it has passed: "Used" and "Portions", a line each. Where a Prep Session of a Recipe fills the Slot, the line opens its steps, its name underlined at rest, at any time of day; any other line is plain text. Another Prep Session there is a 2.75rem line of its own under it, in line with the title, its name underlined and its start in ink. A row never folds and names its dish once.
- **Before a Plan:** "No Plan yet" at headline size, the next step as the one ink button, then what planning still needs as rows of links. With a Plan Proposal waiting, "Your Plan Proposal is ready" over "Review the Plan Proposal", and opening a Cycle, when offered, a reminder under it.

### Plan
- **Cycle head:** the title Cycle, its dates beside it. Under it one line of how the Delivery and the Plan stand (a Stamp where one is due, then its words; "Delivered on Sun, Nov 22" has none), then the Cycle's actions as text buttons, on the same line from 900px while they fit, the link to the other Cycle ("Upcoming Cycle · dates →" with a Stamp of how planning it stands, or "← Current Cycle · dates") apart at the end. A day planned from a later Slot says "from lunch" in its head in the grid. Drop the Cycle (double-underlined) sits under the grid and what follows it, away from the decisions above.
- **Plan grid:** the Cycle as one table, every cell ruled in 1px ink inside the 2px box. A column per day, its head the weekday at 700 over the date at 400, the whole head a link to the day's panel. Today's head is reversed in ink and its column runs between 2px rules; days past are soft ink; the chosen day's column is boxed in one 2px ink rule, none doubling between rows (cell by cell in forced colours). A row per kind of Slot, its head the Slot's colour as a bar over its name at 700, then each cell, the whole of it the day's link, the Portion's name in at most three lines at 0.875rem (four on a phone), broken between words only, a line of marks under it: a 1rem ink flame where a Prep Session of a Recipe is cooked at the Slot, whatever it is eaten at, with "cooking at this Slot" for a screen reader (the one thing the grid says of where food comes from: whether the Slot takes cooking time; the rest is the day panel's), a struck flame and "Not prepared", a `repeat` icon and "eaten back to back" for a screen reader where the Portion is eaten back to back, an icon the legend's checkbox hides, remembered by the browser, and a solid ink square, 0.5rem across, with "changed from the Plan" for a screen reader where a Plan Proposal changes it. The same square, in the ink of the words it follows, ends the line of a day's freezer splits in its head when they change. No Stamp stands in a cell: a day is narrower than its word. A Deviation's cell is its icon and kind in soft ink (a door for Meal Out, a struck square for Skipped, two arrows for Swapped); a Slot of a planned day with nothing planned is a soft dash. Under a 2px rule, a row per Target: its name at 700 over its bounds in soft ink over "Average" at 400 and the average of the days judged at 700, yellow to the head's edges when it misses, up to the 2px rule at its right, which stays whole, then each day's figure at 700 in tabular numerals, soft at 400 on a day planned from a later Slot, which isn't judged. The legend names the flame, the changed square and the soft figure only when the grid shows one.
- **Legend:** under the grid in soft ink at 0.875rem, a yellow ruled swatch before what a miss means, and each icon before its meaning, the `repeat` icon in the checkbox that shows or hides it.
- **Proposal band:** a pending Plan Proposal reversed into an ink band above the grid, read top to bottom on one left edge at every width, its parts 0.5rem apart: its title at 1.25rem, the note clamped to two lines until read whole, "Read the planner's note" as a white text button only when the clamp cuts it short, what it changes, its new Recipes, in the demo that a script stands in for the AI model, then 1rem below them Approve, the band's one primary button reversed again to a white block with ink text (grid-hairline grey under the pointer), and Reject… as a white text button. The focus ring on the band is white.
- **Note sheet:** Reject…, Ask for changes… and the "Add a note…" beside Plan around the changes and Plan again open a sheet over the page, which doesn't move: its title, the refusal's alert when it opens on one, the hint in soft ink (in the demo a second, that its script doesn't read notes), the Planning Note's field, focused, its ink button, then the earlier notes as rows. Plan around the changes and Plan again are ink buttons on the page, with no chevron: one press plans.
- **Day panel:** the chosen day as a PanelSheet: its date as a Title on a 2px rule, then its Slots as rows led by Slot keys, its Prep Sessions, thaws and Target values; a value off its Target is yellow as in the grid. A Prep Session of a Recipe is one row (its name, Portions × size and minutes) with an open book at its end where a Slot has its pencil, the details under the title and figure.
- **Prep Session sheet:** a side sheet named after the Prep Session: its facts as a lede, its Ingredients scaled to the Plan, what is eaten later, the Recipe's steps as written (headed with the Portions they were written for when the Prep Session cooks another amount), then "Not prepared…", opening its sheet over this one, and a link to the Recipe.
- **Grocery List:** the Cycle's header (the Delivery's Stamp and line, Back to the Cycle beside it), then its Sections fourteen cells wide from 900px. Each line to buy is a board line: while the Delivery is tentative, a 1.25rem checkbox kept only in the page, the whole line its label, the name at 600, the quantity at 700 in tabular numerals end-aligned; a name that wraps keeps both on its first line. A ticked line is done: soft ink at 400, its name struck through. Once it is ordered the checkboxes and the hint go; once it arrives the Section is "In the Delivery". A Staple's line has where it is usually kept in soft 0.875rem at the end.

### Kitchen
- **Kitchen search:** the search field over what the kitchen holds, twelve cells wide from 900px. It filters as the User types and works as a GET form without JS. A list listed again after a write keeps what was typed.
- **Stock lines:** each Storage Location is a Section of board lines in fixed columns: a 0.375rem key, the name at 600, how much at 700 in tabular numerals (7rem, end-aligned), then 14rem of soft 0.875rem for when a Stock Item was counted or the next Slot a Portion Lot fills ("Fri, Nov 6 · Snack"). On a phone that last column goes under the name and the key runs down both lines. A Portion Lot's key is its next Slot's colour, or an empty bar outlined in Row Hairline when it fills none. A Stock Item has no key. The whole line opens its sheet and underlines the name under the pointer. The Freezer Section's heading is led by a Thaw Ice bar, keying all it holds.
- **Item sheet:** a row opens a sheet named after the item ("rice · Pantry"). It shows how much it holds at 2.25rem 800 in tabular numerals, a Lot's values per Portion in soft ink, then Count as the ink button and Move as a text button. Then its Movements under a rows head that says they go by where it is kept, the Storage Locations as segmented links under it switching which one's are shown. Count and Move open their own sheets over it. It is listed again after each write while it is open.
- **Count sheet:** its search lists the Ingredients it finds as stock lines with no key: the name at 600, and where it is usually kept in soft 0.875rem at the end, on one line at every width. The whole line opens its form. The form's quantity field names the Ingredient's unit after its label, "How much is there (g)", as Move's does.

### Recipes and Ingredients
- **Library lines:** board lines of fixed columns under soft column heads (Total, Per Portion): the Recipe's Slot kinds as Slot keys side by side in four 0.375rem lanes, breakfast to dinner, so a kind always sits in its own lane and an empty lane is a gap; its name at 600; total minutes (5rem); then kcal per Portion at 700 in tabular numerals with "per Portion" in soft ink (9rem, end-aligned). On a phone the minutes and kcal go under the name and the keys run down both lines. Recipe Drafts to check sit above as lines of their own.
- **Recipe facts:** a Recipe's page opens with a band boxed in a 2px ink rule, its cells split by 2px ink rules, as a Run's: Makes, Active, Total, Eaten at (each kind a `SlotBar` before its name), and Needs when it needs an Appliance; three cells to a row on a phone.
- **Per Portion:** the six values as equal columns of figures (three on a phone): the name at 700 with its unit in soft ink, over the value at 2.25rem 800 in tabular numerals, through `Amount`.
- **Method:** the Ingredients as lines, each quantity at 700 end-aligned, then the steps as numbered lines, each number at 800 in a 2rem column. From 1200px the Ingredients stand beside the steps, sticky, and the page widens.
- **Recipe form:** each Ingredient row is the name, then the quantity with its unit after the input in soft ink, then Remove, under column heads; on a phone the heads go and each field keeps its own label.
- **Ingredient lines:** the Ingredients sheet lists each as a stock line: the name at 600 with a STAPLE Stamp when it is one, kcal per its unit at 700 in tabular numerals with "per 100 g" in soft ink, then where it is usually kept in soft 0.875rem (under the name on a phone). The whole line opens its own sheet over the list, named after it ("rice · Pantry"), holding its edit form, Save Ingredient as the ink button and Delete. Saving closes it and lists the Ingredients again, as searched. Deleting asks in the centred dialog and closes both, handing the focus to the search.
- **Removal step:** the one centred dialog, as tall as what it holds: the question, then Back and the destructive block at the far end. Back closes it; Close in its head does the same.

### Runs
- **Run search:** the search field beside the kind of Run as segmented links, wrapping under it when narrow; the field is as tall as the segments' 2px box.
- **Run lines:** board lines of fixed columns on a 2px ink top rule, split by hairlines: when it started (10rem, soft 0.875rem), its title at 700 over its kind and what it made in soft 0.875rem, set apart by a middle dot that a wrapped line drops (the kind is left out when the title already is it), its status Stamp at the end unless it succeeded. On a phone when goes under the title.
- **Run status Stamps:** GOING tentative (dashed), FAILED in VOID red, CANCELLED plain. A Run that succeeded has none.
- **Facts band:** a Run's page opens with one band boxed in a 2px ink rule, its cells split by 2px ink rules: Status (its Stamp, or "Succeeded" in plain words), Took, It made, each a 700 label over a 700 value (1.25rem from 900px); Nothing made is soft ink at 400, an absence. It made takes the rest of the band, its things linked and stamped with what became of them: a Plan Proposal WAITING FOR YOU plain, APPROVED reversed in ink, REJECTED and REPLACED plain. On a phone It made has a row of its own under a 2px rule. The demo has no Took, and a hint 0.75rem under the band says a script stands in for the AI model.
- **Run actions:** under the band, Technical details (a text-button fold opening onto a 0.875rem list of its own line) beside the kind's own actions as text buttons. Why Dandori cancelled a Run reads above them.
- **Conversation:** two fixed columns under sticky column heads (the model left, Dandori right, 0.875rem 800 on a 2px ink rule, on the ground so lines scroll under them, under the top bar on a phone). Messages are square blocks at most 38rem wide, 0.5rem apart, an exchange (the model's turn after Dandori's answer) 1.25rem from the one before, one cell short of the far side. The model's are flat Grid Hairline grey with no rule; Dandori's are white in a 2px ink rule, each answer led by its Stamp: DRAFTED and a plain CHECKED in ink, CHECKED (keeps every hard rule) and STORED reversed in ink, SENT BACK with the double line, BREAKS RULES in VOID red.
- **Details:** what a message says verbatim is a soft underlined 0.875rem link at the block's end, ink under the pointer, its target 44px tall with negative margins so the line does not grow; open, a Verbatim box on a line of its own, at most 24rem tall, scrolling.
- **Run line:** a line of the Run's own (a retry, why it failed, its end stamped with its status unless it succeeded) runs across both columns on a hairline, in soft 0.875rem.
- **Thought:** what the model thought in a turn is a note on its side, not a block: "Thought for 2:28" as a Details link, opening to the summary in soft ink; "Thinking" in the demo, whose clock stands still.
- **Live line:** a going Run ends in the model at work in Burnt Signal 700 0.875rem in tabular numerals, after a mark of four 0.5rem square cells outlined in 1px Signal Orange, 3px apart, an orange fill stepping along them once a second (1s, cubic-bezier(0.16, 1, 0.3, 1)), each fading after it; under reduced motion the first cell stands lit and still. The step and how long it has taken are bold; when the model last sent something follows at 400 in soft ink, in ink after 30s of silence, ticking each second. It is the Run's now, the one orange on the page.
- **Live thought:** while the model thinks, the latest paragraph of its summary in soft 0.875rem under the live line's words, lined up after the mark, rewritten in place outside the log.
- **Run offer:** once a Run ends, what it left waiting for the User takes the live line's place, 1.5rem below the conversation under a 2px ink rule: what is ready at 700 1.25rem ("The Recipe is ready to check."), then the primary button to it ("Check the Recipe"), 1.5rem apart, the button under the line when narrow. The page stays where the reader was. It goes once the User has decided; a Run that failed or was cancelled has none.

### Profile
- **Sections:** each a Section ending in a text button that says what it saves, in the order Language, Times of day, Targets, Meal Out estimate, Exclusions and allergies, Appliances, Planning Brief, then Signing in. The Targets' is the ink button until they are saved. Once food is written in the Language, its Section states it with no choice, at once when an exclusion or allergy is the first. Sign out is a text button on its own line under who is signed in.
- **Times of day:** each kind of Slot's field label is led by its Slot key (1rem tall), two by two on a phone.
- **Appliances:** a line per kind on a hairline under 700 column heads on a 1px ink line (Appliance, Model): the Check, then its Model field only while it is ticked. Unticked, the field is hidden but still posts. On a phone the heads go and the field sits under its Check.
- **Contents:** from 1200px a column six cells wide to the right, sticky, a rows head ("On this page") over the sections as 600 links on hairlines. Narrower it is hidden.
- **Runs link:** on a phone only, a line at the page's foot between a 2px rule and a hairline, the activity icon before "See your Runs".
- **Version:** the page's last line, 0.875rem in soft ink.

### Before signing in
- **Rail:** from 900px the empty rail holds the Language switch in place of the tabs, each Language a tab and the current one reversed in ink. On a phone the switch stays at the page's top right.
- **Sign-in:** the ink button, then Try the demo as a text link beside it, under it on a phone.

### Landing page
- **Opening:** the h1 in two halves, "Start cooking at 6:55." white on ink and "Dinner's at 7:30." white on dinner's blue, `clamp(min(2rem, 8.2vw), 7.2vw, 5.75rem)`, each inside the page's edge. Under it the lede at 1.25rem, Try the demo as a 4rem tall ink button, and a still of Today in a 2px ink box, beside the words from 900px.
- **Video:** on the middle of that still, an ink square three grid cells wide with a white outlined play triangle half as wide; the whole still is the button, and hovering it lifts the square's ink over 0.15s. The video plays in the still's box, ink filling what its shape leaves from its first frame. Under it one small soft line: its length, and where its screens come from. Failed, the still stays without the square, and under that line "The video isn't available." at 700 opens its story, a numbered list.
- **Bands:** full-width blocks of a Slot's colour, or a Prep Session's ink, each filled by its name at 800 `clamp(4rem, 18vw, 11rem)`: ink on Breakfast and Lunch, white on the rest, pulled left 0.05em so its first letter stands on the page's edge.
- **Legs:** between bands, on the grid ground, the hour at 400 over the idea at 800, both `clamp(2rem, 4.4vw, 3.5rem)`, words at 1.25rem, and the picture, its top level with the hour's capitals. The Plan Proposal's leg is ink. The AI's roles are three lines on 2px ink rules, three columns from 900px, each name 800 1.5rem.
- **Clock's bar:** 4.5rem tall, white under a 2px ink rule, sticky: the page's now, its hour in Signal Orange 800 2.25rem over the day at 700 0.875rem, Try the demo at the end. A 4px orange line along its foot passes behind words and pictures.
- **Sideways:** from 900px wide and 640px tall, with a mouse or trackpad and motion allowed, the walk fills the screen and scrolling moves it left, pixel for pixel, its grid with it. The 4px orange line stands still at the page's edge from the bar's top to the screen's foot, the clock 1rem to its right, a 2px ink rule under the bar. Bands are 20vw wide, the name reading up them at `min(15dvh, 13vw)` from 2.5rem above the foot. Legs are centred in the height, the hour and idea at `min(6dvh, 3.5rem)`, words 28rem wide (34rem over the AI's), starting under the clock when the leg meets the line; the picture beside them then ends one cell from the screen's edge, 30rem to 56rem wide. The opening line of the day is `min(12dvh, 6rem)`. The AI's roles end the day in three columns up to 60rem wide, their words at 1.25rem.
- **End:** an ink block, 段取り at 700 `clamp(5.5rem, 22vw, 17rem)` over the name's meaning, a white button, then a small line with Privacy and the version.

### Error pages
- **Kinds:** a page request answered with a plain-text error gets a page in the shell, keeping its status: 404 不在 "Nothing here" stamped NOT FOUND (plain); any other 4xx 不可 "Refused" stamped SENT BACK; a 5xx 故障 "Something went wrong" stamped FAILED (VOID). A request swapping part of a page keeps the bare text.
- **Layout:** the header with the status beside the title, the Stamp, the lede saying what to do, then one ink button: Go to Today signed in (the tabs shown, none current), Sign in signed out. A failure adds a Section with its trace in a Verbatim box, mono 600 1rem, selected whole on a click.

### App icon
- 段 in Zen Kaku Gothic New 700, white on an ink square, inside the maskable safe zone: reversed as the current tab is. The manifest and `theme-color` stay the ground's white.
- **Favicon:** the browser tab has its own, the same 段 on ink nearly filling the square (0.95 of it, centred by its ink), as a tab masks nothing. It is drawn at 16px and 32px, so its strokes can be made out at 1x and 2x.

## Do's and Don'ts

### Do:
- **Do** let the grid, rules and hairlines separate things, all straight on the ground.
- **Do** line big things up with the grid cell.
- **Do** reverse the current thing (tab, chosen segment, primary button) into an ink block.
- **Do** print a state worth acting on as a Stamp, its word in the User's Language.
- **Do** keep to one primary ink button in view. Every other action is underlined text.
- **Do** write every colour as a token in the `:root` block of `internal/web/static/app.css`.
- **Do** give a table too wide for the column a ruled box of its own that scrolls sideways, its label column sticky.
- **Do** reverse a primary button to a white block when it sits on an ink band.

### Don't:
- **Don't** use orange for a button, a link, a selection or a heading.
- **Don't** make a destructive action or a soft miss red, or hatch a miss: fill its cell yellow.
- **Don't** give a Slot a red, orange or yellow colour: warm hues are signals.
- **Don't** use a Slot colour as decoration, or without the Slot's name.
- **Don't** add rounded corners, drop shadows, blending gradients, a second grotesque, or an icon font.
- **Don't** build cards: rows and sections on the grid replace them.
- **Don't** nest a heading under an `h3` (the ladder is `h1`, `h2`, `h3`).
- **Don't** carry state by hue alone.
- **Don't** put an eyebrow or kicker over a title, a Section, a sheet or a row.
