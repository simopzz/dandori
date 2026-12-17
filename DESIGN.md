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
  slot-breakfast: "#ad86dc"
  slot-lunch: "#00b37a"
  slot-snack: "#a3239a"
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
    size: "3.5rem"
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
    padding: "0.5rem 0.25rem"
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
    padding: "0.75rem 1.5rem"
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
  run-panel:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.none}"
    padding: "0.75rem 1rem"
    width: "22rem"
---

# Design System: Dandori

<!-- impeccable:design-map -->
Name: Dandori
World: crouwel-grid-specimen
Colors: primary: ink #111111; secondary: next #ff4f1f; tertiary: void #cc0033; neutral: ground #ffffff; slot: slot-breakfast #ad86dc; primary: fill #111111; primary: fill-hover #3b3b3b (+14 more in the sidecar)
Fonts: Hanken Grotesk (display, headline, headline-desktop, title, subtitle, body, label, dateline, stamp); ui-monospace (mono)
Spacing: space-1 0.25rem, space-2 0.5rem, space-3 0.75rem, space-4 1rem, space-5 1.5rem, space-6 2.5rem, space-7 4rem, grid-phone 1.5rem, grid-desktop 2.5rem, tap 2.75rem, rule 2px, measure 50rem (+1 more in the frontmatter)
Radius: none 0
North Star: "The Grid Specimen"
Rules:
- The Next/Now Rule. Orange marks next and now, and nothing else.
- The VOID Rule. Red means VOID: a failure, a broken hard rule or a refused field.
- The Slot Ownership Rule. The Slot colours belong to the Slots, and a Slot's name always goes with its colour, shown or `sr-only`.
- The Warm Signal Rule. Warm hues are signals: red for VOID, orange for next/now, yellow for a miss. A Slot never takes red, orange or yellow, so a signal never reads as a meal.
- The Highlighter Miss Rule. A soft miss on a Target is a highlighter-yellow cell, never red: on the Plan, a day's value more than 25% off, or the average off at all, the whole cell filled, so a missed day stands out across the row.
- The Floor Rule. Nothing a User reads to act on is set under 0.875rem.
- The Tracking Rule. Letter-spacing opens only the small capitals (+0.08em) and tightens only the titles (the display -0.04em, `h1` -0.03em, `h2` and a Section's heading -0.015em).
- The Flat Ground Rule. Rules, reversal and the veil carry all depth.
Don't:
- Don't use orange for a button, a link, a selection or a heading.
- Don't make a destructive action or a soft miss red, or hatch a miss: fill its cell yellow.
- Don't give a Slot a red, orange or yellow colour: warm hues are signals.
- Don't use a Slot colour as decoration, or without the Slot's name.
- Don't add rounded corners, drop shadows, blending gradients, a second grotesque, or an icon font.
- Don't build cards: rows and sections on the grid replace them.
- Don't nest a heading under a Group (the ladder is `h1`, `h2`, `h3`).
- Don't carry state by hue alone.
- Don't put an eyebrow or kicker over a title, a Section, a sheet or a row.
Do:
- Do let the grid, rules and hairlines separate things, all straight on the ground.
- Do line big things up with the grid cell.
- (+6 more)
Map: docs/design.md
Map: DESIGN.md
Map: internal/web/static/app.css
Full: .impeccable/design-full.md (read a section when you need its detail)
