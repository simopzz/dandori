---
version: 1
slug: "internal-web-layout-templ"
primary_target: "internal/web/layout.templ"
related_targets: []
---

Scope: the whole app's shell and shared components (internal/web), Operate mode, code-led. Every page issue (#471–#476) builds on it.

Audience and task: one person cooking for themselves, on a phone and a desktop equally; they open Dandori to see what's next and correct only what went otherwise.

## Direction contract

THESIS: a day and a Cycle are grids of time, so the interface shows its grid. One visible construction grid holds every page; the next thing to do is set monumental, and every Slot carries the colour of its time of day. Refuses the meal-planner default of a week of rounded cards.

OWN-WORLD: white ground under faint grid hairlines; ink #111 for type, 2px rules, the current tab and today's column, reversed; one signal orange for next / now only. Slot colours, the same on every page: breakfast pink, lunch green, snack purple, dinner blue, thaw/freezer ice; a Prep Session is an ink block. Flat colour blocks, square corners, no shadows. One grotesque (Hanken Grotesk) at a real type scale, tabular numerals; 段取り in a Japanese gothic (Zen Kaku Gothic New).

STATE: printed words, not hue. Stamps: ASSUMED (dashed), CHANGED, TENTATIVE (dashed), SUCCEEDED, SENT BACK, VOID. Red only for VOID. A soft Target miss is a highlighter-yellow cell, never red. Warm hues are signals; a Slot is cool, purple or pink.

STORY: open Dandori, see what's next and when without reading; the day and the Cycle are one glance away; correct only what went otherwise.

FIRST VIEWPORT (Today): the next time huge in orange, what it is and its two actions; the day's 24-hour strip of Slot colours with the now line; then the day's Slots as board rows (time, Slot colour, what, stamp). Shell: from 900px a left rail (段取り, dateline, tabs, Runs at its foot, current tab reversed in ink); on a phone a slim top bar (段取り + dateline) and a bottom tab bar, current reversed.

FORM: catalog world crouwel-grid-specimen, dealt in the second bolder re-roll; board rows from Split-Flap Concourse, stamped states from The Pass. seed:17072593674cbc66

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance.

Decisions (2026-12-03): Section numbers are dropped; old Tag/ToneTag/Seal are restyled as stamps and pages migrate to Stamp in their own issues.
