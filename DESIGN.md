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
  hatch: "#8c8c8c"
  veil: "#11111166"
  slot-breakfast: "#ffd400"
  slot-lunch: "#00b37a"
  slot-snack: "#ff8fb1"
  slot-dinner: "#3a4bff"
  slot-thaw: "#7fd4ff"
  slot-prep: "#111111"
typography:
  display:
    fontFamily: "Hanken Grotesk, Zen Kaku Gothic New, Hiragino Kaku Gothic ProN, Noto Sans JP, system-ui, sans-serif"
    fontSize: "7.5rem"
    fontFeature: "tnum"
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
    typography: "{typography.label}"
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
  stamp-tentative:
    textColor: "{colors.soft-ink}"
  stamp-succeeded:
    backgroundColor: "{colors.fill}"
    textColor: "{colors.on-fill}"
  stamp-void:
    backgroundColor: "{colors.void}"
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
    size: "3.5rem"
  sheet:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    width: "min(44rem, 60vw)"
  slot-key:
    backgroundColor: "{colors.slot-dinner}"
    width: "0.375rem"
    height: "1.75rem"
---

# Design System: Dandori

## Overview

**Creative North Star: "The Grid Specimen"**

A day and a Cycle are grids of time, so the interface shows its grid. Every page sits on a white ground ruled with faint hairlines one cell apart (1.5rem on a phone, 2.5rem from 900px), and everything big lines up with it: the rail is five desktop cells wide, the column twenty, and the page starts one cell after the rail. Ink sets the type and draws 2px rules, and anything current (the tab, a chosen segment, a primary button) is reversed into an ink block. The content sits on the grid as a departures board does: a heading on a heavy rule, then hairline-separated rows straight under it.

The world uses very little colour, and each colour means one thing. One signal orange marks next and now. One red marks VOID. Each Slot has its own colour, the same on every page. Everything else is ink and white. State is printed as a word in a square (a Stamp), not shown by hue. A soft miss on a Target is hatched, because it is something to weigh, not an alarm.

The density is that of an operating tool. One grotesque runs at a real scale with tabular numerals throughout. Corners are square. Depth comes from rules and reversal, never from shadow. The world refuses the meal-planner default of a week of rounded cards.

**Key Characteristics:**
- A visible construction grid behind every page; big things land on its cells.
- Ink on white: 2px rules under headings and round boxes, 1px hairlines between rows.
- The current thing is reversed: white on an ink block.
- Colour is semantic and scarce: orange for next/now, red for VOID, one colour per Slot.
- State is a printed Stamp in bold capitals.
- Square corners, flat colour, no drop shadows.

## Colors

A monochrome ink-on-white ground with three reserved signals: orange for time, red for failure, and the Slots' own colours.

### Primary
- **Ink** (#111111): type, the 2px rules, a field's box, a sheet's edge, and the fill of every reversed block: the primary button, the current tab, a chosen segment, a Notice, the add button. 18.9:1 on white.
- **Lifted Ink** (#3b3b3b): a primary button or the add button under the pointer; also the second stripe of a busy button. White on it is 11:1.

### Secondary
- **Signal Orange** (#ff4f1f): next and now only. It is used for the monumental next time on Today and the now line on a day's strip. At 3.3:1 it is for large type only.
- **Burnt Signal** (#c93a0c): next/now set small, 5.1:1 on white.

### Tertiary
- **VOID Red** (#cc0033): a failure or a broken hard rule. Used for the VOID stamp, an Alert's box, a refused field's box and its error line, a failed Trace Event's kind, and the urgent row's Seal. 5.8:1 on white.

### Slot Colours
- **Breakfast Yellow** (#ffd400), **Lunch Green** (#00b37a), **Snack Pink** (#ff8fb1), **Dinner Blue** (#3a4bff), **Thaw Ice** (#7fd4ff, a thaw and the freezer), **Prep Ink** (#111111, a Prep Session is an ink block). These colour a Slot's key bar, its block on a day's strip, and a Plan's row key. A Slot's name always goes with its colour, either shown or `sr-only`.

### Neutral
- **Paper White** (#ffffff): the ground and the surface. Fields, segments, sheets, stamps and open rows are white on the grid.
- **Grid Hairline** (#ececec): the construction grid's lines, one cell apart.
- **Row Hairline** (#bdbdbd): between rows and table cells. It is darker than the grid it runs over.
- **Soft Ink** (#595959): hints, metadata, a row's details, `dt`, dashed (not yet sure) stamps, a disabled text button. 7:1.
- **Hatch Grey** (#8c8c8c): the 1px lines of a hatched cell.
- **Veil** (#11111166, ink at 40%): over the page behind an open sheet.

### Named Rules
**The Next/Now Rule.** Orange marks next and now, and nothing else: the next time on Today and the now line. Never use it for a button, a selection, a heading or a link. A selected day is outlined in ink.

**The VOID Rule.** Red means VOID: a failure, a broken hard rule or a refused field. Never use it for a destructive action. A Delete button is ink with a double underline, and what protects it is the step that asks first.

**The Slot Ownership Rule.** The Slot colours belong to the Slots: a Slot key, a block on a day's strip, a Plan's row key. They are never decoration, and they never stand without the Slot's name.

**The Hatched Miss Rule.** A soft miss on a Target is a hatched cell (1px grey lines at 135°, 6px apart) and is never red. A Portion eaten back to back is hatched at 45°, 4px apart.

## Typography

**Display Font:** Hanken Grotesk (variable 100–900, self-hosted, `font-display: optional`, preloaded)
**Body Font:** Hanken Grotesk
**Japanese:** Zen Kaku Gothic New 700, subset to the kana and kanji the pages show (段取り, the pages' Japanese names)
**Mono:** ui-monospace, SFMono-Regular, Menlo

**Character:** a single grotesque does all the work. Weight and size make the hierarchy, from 800 titles tightened at negative tracking down to 600 labels. Numerals are tabular everywhere, so times and quantities line up in columns.

### Hierarchy
- **Display** (7.5rem on a phone, 14rem from 900px): the monumental next time on Today, in Signal Orange. It is the only display use.
- **Headline** (800, 2.25rem on a phone, 3rem on desktop, line-height 1.05, -0.03em): a page's `h1`, its only one, balanced.
- **Title** (800, 1.5rem, line-height 1.15, -0.015em): a Section's heading over its 2px ink rule, and a sheet's title.
- **Subtitle** (700, 1.125rem, line-height 1.3): a Group's `h3`. This is the third and last heading step.
- **Body** (400, 1rem, line-height 1.5): everything else. A row's title is set at 600.
- **Label** (600, 0.875rem): field labels, tab names, table heads (700). 0.875rem is the floor for anything a User reads to act on.
- **Stamp** (800, 0.75rem, 0.08em, uppercase): a Stamp's word. This is the only size under the floor.

### Named Rules
**The Floor Rule.** Nothing a User reads to act on is set under 0.875rem. Only capitals at 0.75rem bold go below it.

**The Tracking Rule.** Letter-spacing opens only the small capitals (+0.08em) and tightens only the titles (`h1` -0.03em, `h2` and a Section's heading -0.015em). Everything else is tracked at normal.

## Layout

The construction grid is the layout. `body` draws one cell's hairlines across the whole screen: 1.5rem cells on a phone and 2.5rem from 900px. On desktop a fixed left rail of 12.5rem (five cells) holds 段取り at its head (three cells tall), the tabs as words under it, and Runs at its foot. The page starts one cell after the rail, with one cell of top padding, in a single left-aligned column of 50rem (twenty desktop cells). On a phone there is a 3rem top bar (段取り left, the dateline right) and a fixed 4rem bottom tab bar, each tab an icon over its name. From 1200px a page with a decision beside a long list adds a sticky side column (20–26rem) to the right of the main column, with one cell of gap between them.

Spacing steps are 0.25, 0.5, 0.75, 1, 1.5, 2.5 and 4rem. Sections are 2.5rem apart, and a page header ends 2.5rem above the first section. Rows have 0.75rem of vertical padding. A form's fields stack 1rem apart, and its actions sit 1.5rem below them. Every target is at least 44px. A table on a phone narrows its column gaps to 8px so that four figures fit in 360px.

Breakpoints are 600px (a row's action joins its first line), 640px (40rem: tables and cell labels), 900px (rail and desktop grid) and 1200px (side column).

## Elevation & Depth

The world is flat. No surface casts a shadow. Depth comes from three devices: white boxes sitting on the ruled ground, ink-reversed blocks, and the veil behind a modal sheet. An open edit row lifts by being boxed in a 2px ink rule on white. A refused field thickens its red box with a 1px inset line rather than taking a shadow. Overlays (sheets, Notices, the add menu) stack by z-order and the top layer, and each is a flat block with a 2px ink edge or an ink fill.

### Named Rules
**The Flat Ground Rule.** Rules, reversal and the veil carry all depth. A drop shadow never does.

## Shapes

Every corner is square (radius 0): buttons, fields, stamps, sheets, the add button, the Seal and the icons themselves. Line weight sets rank. A 2px ink rule marks a heading, a box, an edge or a stamp. A 1px ink line marks a Group or a rows caption, weaker than a Section and stronger than a row. A 1px grey hairline goes between rows. A dashed line means not yet sure (a tentative stamp, an open row's summary). A double line means sent back, or destructive (a Delete's underline). Icons are drawn on a 20×20 grid with a 2-unit stroke and square ends, in straight lines on whole units, with squares where circles would be. The only patterns are hard-stop line patterns: the grid, the hatches and the busy stripes.

## Components

### Buttons
Each form has one block of ink. Everything else is underlined words.
- **Shape:** square (0), 2px border in the fill colour, 44px tall, 1.5rem side padding, 600 weight.
- **Primary:** an ink block with white text, one per form. It moves down 1px when pressed.
- **Hover / Focus:** Lifted Ink under the pointer (0.15s background transition). Focus is a 3px ink ring with a 2px gap.
- **Busy:** after 300ms a primary button's ink/lifted-ink stripes run along it (0.4s loop). A text button turns soft with a dotted underline.
- **Text button:** ink text, 1.5px underline at 0.2em offset, thickening to 3px under the pointer. Its padding widens the target and a negative margin returns it, so the text lines up with the column. When disabled it is soft ink with no underline.
- **Destructive:** a text button with a double underline. It stays ink and is never red.
- **Add (FAB):** a 3.5rem square ink block with a white +, fixed at the bottom right. An optional chevron segment, split off by a 1px white line, opens a flat menu of choices boxed in a 2px ink rule.

### Stamps
State is printed as a word in a box.
- **Style:** bold capitals at 0.75rem, 0.08em tracking, in a 2px ink square on white, with 0.125rem × 0.375rem padding.
- **States:** ASSUMED and TENTATIVE are dashed in soft ink. CHANGED is in ink. SENT BACK has a 4px double ink line. SUCCEEDED is reversed in ink. VOID is reversed in VOID red. The word is the state, and the colour never carries it alone.
- **Seal:** a 0.75rem square of VOID red before an urgent row's title, always paired with text that says why.

### Rows and Sections
These are the board's lines.
- **Section:** a 1.5rem 800 heading on a 2px ink rule, with the content straight under it. Sections are unnumbered.
- **Row:** a hairline-separated line on the grid, at least 44px tall. The title is set at 600, the figure in soft ink, and the details as a soft 0.875rem second line. From 600px an action ends the first line.
- **Edit row:** opens in place. While open it is boxed in a 2px ink rule on white, and its summary gets a dashed hairline. A link name is underlined. What opens in place has a chevron that turns over 0.15s.
- **Group:** an `h3` that folds, over a 1px ink rule.
- **Figures:** equal-width tabular columns under a soft head line, which names the value and unit over its Target.

### Inputs / Fields
- **Style:** a square 2px ink box on white, 44px tall, 0.5rem × 0.75rem padding, with the label 4px above it at 600, 0.875rem. A hint follows the label in soft ink, and a unit goes in the hint.
- **Focus:** a 3px ink ring with a 2px offset, so a focused field never reads as refused.
- **Error:** the box turns VOID red and gets a 1px inset line (a step heavier). The error line below is VOID red, 600, 0.875rem, led by a bold "!".
- **Search:** the same box with the square magnifier inside it on the left.
- **Segmented:** square toggles in one 2px ink box, split by 2px rules. The chosen one is reversed in ink.

### Navigation
- **Desktop rail:** white, with a 2px ink right edge. The tabs are words at 1rem, 600, each 44px tall. The current tab is a full-width ink block with white text. Under the pointer a tab is underlined. Runs sits at the foot.
- **Phone:** a 3rem top bar with a 2px ink bottom rule, holding the wordmark and the dateline (the page's Japanese name and today's date). A fixed bottom bar of five tabs, 4rem tall, each an icon over a 0.875rem name, the current one reversed in ink.

### Sheets, Alerts, Notices
- **Sheet:** a modal `<dialog>` over the veil. On a phone it rises from the bottom (max 90dvh, 2px ink top edge). On desktop it slides from the right (min(44rem, 60vw), full height, 2px ink left edge). Both move 0.22s on cubic-bezier(0.2, 0.8, 0.2, 1). Its head is the title on a 2px rule with Close at the end. A removal step is the one centred dialog.
- **Alert:** a white box with a 2px VOID red border. Its first line is bold.
- **Notice:** an ink block at the top of the screen, at most 24rem wide, holding the check, white text and Close. A 2px white line round its inside edge drains clockwise over 5s. It drops in and rises out, and stops while hovered or focused.
- **Busy bar:** a 4px bar across the top in which ink blocks march to the right. It appears only after 300ms.

### Slot Key
The Slot's colour as a 0.375rem × 1.75rem bar before what fills the Slot, with the Slot's name for a screen reader. The same colour is used for a strip's block and a cell. A Slot nothing fills keeps its place as an empty bar outlined in Row Hairline.

### Today
- **Next time:** the monumental display (7.5rem on a phone, 14rem from 900px), 800, line-height 0.8, -0.04em, proportional figures, in Signal Orange; "am"/"pm" after it at 2.25rem. Under it, what it is and when ("NEXT · PREP SESSION · IN 40 MIN", "NOW · LUNCH") in 0.875rem 800 capitals at +0.08em in Burnt Signal; then its title (an `h2`, 1.5rem, 3rem from 900px), its details in Soft Ink, and its actions: "Open the steps", the ink button, when it has a Recipe, and "It went otherwise…", a text button shown disabled until Exceptions are logged. The page's `h1` is for a screen reader only.
- **Day strip:** the day's 24 hours, two cells tall in a 2px ink box: a block per Slot a Portion fills, an hour wide in its colour; a Prep Session in ink from its start to its Slot; tonight's thaws on a half-cell lane under it, at dinner, in Thaw Ice; a 3px orange now line through both; the hours 0, 6, 12, 18, 24 under it in Soft Ink. It is hidden from a screen reader: the board under it lists the same.
- **Board row:** a row of fixed columns: the time (4.5rem, 700) and the Slot key down both its lines, the Slot's name with its Stamp at the line's end, and under them what fills it and where it comes from, to the row's end. What has passed is Soft Ink at 400, and stamped ASSUMED unless nothing filled it or the kitchen didn't hold its Portion.
- **Before a Plan:** "No Plan yet" at the headline size, then the next step as the one ink button, then what planning needs as rows of links.

## Do's and Don'ts

### Do:
- **Do** let the grid, rules and hairlines separate things: a 2px ink rule under a heading, 1px hairlines between rows, all straight on the ground.
- **Do** line big things up with the grid cell (1.5rem on a phone, 2.5rem from 900px).
- **Do** reverse the current thing (tab, chosen segment, primary button) into an ink block.
- **Do** keep orange for next/now, red for VOID, and the Slot colours for the Slots.
- **Do** print a state as a Stamp, its word in the User's Language.
- **Do** hatch a soft Target miss.
- **Do** give each form one primary ink button. Every other action is underlined text.
- **Do** set numerals tabular and keep anything a User acts on at 0.875rem or larger.
- **Do** write every colour as a token in the `:root` block of `app.css`.

### Don't:
- **Don't** use orange for a button, a link, a selection or a heading.
- **Don't** make a destructive action or a soft miss red.
- **Don't** use a Slot colour as decoration, or without the Slot's name.
- **Don't** add rounded corners, drop shadows, blending gradients, a second grotesque, or an icon font.
- **Don't** build cards: rows and sections on the grid replace them.
- **Don't** nest a heading under a Group (the ladder is `h1`, `h2`, `h3`).
- **Don't** carry state by hue alone.
