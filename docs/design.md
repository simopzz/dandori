# Design system

Dandori's look is **Grid**: a day and a Cycle are grids of time, so the interface
shows its grid. One visible construction grid holds every page, white under faint
hairlines; ink sets the type and the 2px rules; the next thing to do is set
monumental in one signal orange; and every Slot carries the colour of its time of
day. Flat colour blocks, square corners, no shadows. It refuses the meal-planner
default of a week of rounded cards.

Every page is built from the templ components in `internal/web`
(`components.templ`, `layout.templ`) and styled by one plain stylesheet,
`internal/web/static/app.css`, organised as tokens → base → shared components,
then a section per feature. There is no CSS build step: the templ components
already do the reuse, the tokens and guardrails keep the styles consistent, and
there is nothing to install or run. The app cuts the stylesheet's comments as it
serves it, so they cost the browser nothing. A class goes with the last markup
that names it: `internal/web/classes_test.go` fails CI on one in `app.css` that no
template or Go code gives an element. A component's template counts even when
nothing calls the component, so delete an unused component with its rules.

HTML and CSS come first, and script does only what they can't: say which button
was pressed, open a `<dialog>` as a modal, round a width to whole columns, keep
a choice across pages. A feature's script sits beside its templates and what
features share in `internal/web/static/app.js`; none of it is in a template (see
[coding standards](agents/coding-standards.md#script)).

This file says how a page is built. How each thing looks, to the exact size and
timing, is in `.impeccable/design-full.md`, which the Impeccable design skill reads
through its map, the root `DESIGN.md`. A change to a page's look updates both
(see [coding standards](agents/coding-standards.md#ui)).

## Tokens

Every colour, space, size and radius is a custom property on `:root` at the top of
`app.css`. That block (and a `:root` block inside a media query, which reassigns
tokens) is the only place a colour value may be written;
`internal/web/colours_test.go` fails CI on a hex or `rgb()` colour anywhere
else in `app.css` or in any `.templ` file. Tokens are named for their role, so
dark mode, out of scope for now, can later be one `prefers-color-scheme` block.

| Token | Value | Use |
| --- | --- | --- |
| `--color-bg` | `#ffffff` | the ground |
| `--color-grid` | `#ececec` | the construction grid's hairlines, one cell apart |
| `--color-surface` | `#ffffff` | what sits on the grid: rows, tables, fields, sheets |
| `--color-text` | `#111111` ink | text, 18.9:1 |
| `--color-text-soft` | `#595959` | hints, metadata, 7:1 |
| `--color-rule` | ink | the 2px rules under headings, a field's box, a sheet's edge |
| `--color-hairline` | `#bdbdbd` | between rows, darker than the grid they run over |
| `--color-fill` / `--color-fill-hover` | ink / `#3b3b3b` | a primary button, the current tab, a chosen segment, a Notice |
| `--color-on-fill` | `#ffffff` | on ink and on VOID |
| `--color-next` | `#ff4f1f` signal orange | **next / now only**: the monumental time, the now line; 3.3:1, so large type only |
| `--color-next-text` | `#c93a0c` | next / now set small, 5.1:1 |
| `--color-void` | `#cc0033` | **VOID only**: a failure or a broken hard rule, 5.8:1 |
| `--color-slot-breakfast` … `-dinner` | pink `#ff6fb5`, green `#00b37a`, purple `#8a3ffc`, blue `#3a4bff` | each Slot's colour, the same on every page |
| `--color-slot-thaw` / `--color-slot-prep` | ice `#7fd4ff` / ink | a thaw and the freezer / a Prep Session, an ink block |
| `--color-miss` | `#fdf2b0` highlighter yellow | **a soft Target miss only**: the whole cell, ink on it 16.6:1 |
| `--color-veil` | ink at 40% | over the page behind a sheet |

**Orange means next / now**, and nothing else: the next time on Today, the now
line on a day's strip. Not a button, not a selection, not a heading: a page
where orange is everywhere has lost its next thing. A selected day is outlined
in ink.

**Red means VOID**: a failure or a broken hard rule, a refused field. Not a
destructive action: what protects one is the dialog that asks first. A soft Target miss is never red: it is a **highlighter
yellow** cell (`grid-miss`), worth weighing, not wrong. Forced colours drop the yellow, so there a
miss is outlined in dots.

**Yellow means a Target missed**, and nothing else, over or under: the figure on it stays
ink, followed by an `under` or `over` icon that says which way.

**Warm means look, cool means when.** The warm hues are signals: red for VOID,
orange for next / now, yellow for a miss. A Slot never takes red, orange or yellow:
the Slots are cool, purple or pink, so a signal never reads as a meal. A Slot's
colour never carries it alone: its name goes with it (a key, a grid row's head, a
board row), or its place on the hours (the strip, which repeats the named board under
it), so a User who can't tell two Slot colours apart still reads every Slot.

**State is printed words, not hue**: a `Stamp` (see below) says ASSUMED,
CHANGED, TENTATIVE, SENT BACK or VOID. An ordinary state, such as a Run that
succeeded or a Delivery that came, is plain words or none.

**The Slot colours** belong to the Slots: a `SlotKey`, a block on a day's strip,
a Plan's row key. Never decoration. The `slot-breakfast` … `slot-prep` classes
set `--slot-colour` for any element that draws one.

Type: one grotesque, **Hanken Grotesk** (variable, SIL OFL), self-hosted in
`static/fonts`, at a real scale: `--text-xs` 0.75rem (the dateline and stamps,
in capitals) through `--text-3xl` 3rem (a page's title on desktop), and
`--text-display` for the monumental (7.5rem on a phone, 10rem on desktop).
Numerals are tabular everywhere. 段取り and the dateline's kanji fall through to
**Zen Kaku Gothic New** 700, subset to the kana and kanji the pages show
(`web.go` says how to fetch it again with new ones). The grotesque is
`font-display: optional` and preloaded, so text never rewraps as it swaps in.

Nothing a User reads to act is under `--text-sm` (0.875rem): labels, errors,
tab names, a row's details, table heads. Only the dateline and a stamp are
smaller, both bold capitals. Letter-spacing opens only those capitals and
tightens only the titles (`h1`, `h2`, a section's heading);
`internal/web/type_test.go` checks both, a size token's value included.

The grid: `--grid` is one cell, 1.5rem on a phone and 2.5rem from 900px; the
rail is five desktop cells wide and the page starts one cell after it, so big
things line up with the ground. Space: `--space-1` … `--space-7` (0.25rem to
4rem). Shape: `--radius` 0, `--rule` 2px, `--underline` 1.5px. Size: `--tap` (44px) is the smallest
touch target; `--measure` the content column; `--rail-width`,
`--topbar-height` and `--tabs-height` size the shell; `--sheet-width` a side
sheet; `--icon` (20px) and `--icon-small` (12px) an icon; `--slot-key` the width of
a Slot key and its column.

Breakpoints: a component leaves its phone layout at 640px, the shell at 900px, and
a side column stands beside the page from 1200px. One exception: the Plan's
`PanelSheet`, the only one, stands beside its grid from 1440px, where the grid still
holds a week beside it. Write a new one `@media (width < 640px)` or
`@media (width >= 640px)`, in px, with no further width.

`themeColour` in `internal/web/web.go` and the manifest's colours repeat
`--color-bg` because the browser can't read a custom property there;
`colours_test.go` checks they stay in step.

## Icons

Icons are paths on a 20×20 grid in `icons.go`, stroked 2 wide with square ends,
drawn 20px in the text colour and `aria-hidden`: straight lines on whole units,
square where a circle would be. One drawn smaller (a fold's chevron, an icon in a
tag) is 10 or 12px.

**An icon before words sits on the middle of their lowercase letters**, not on
the middle of their line nor of their capitals: most of what follows an icon is
lowercase, and an icon centred higher reads as sitting high. One rule in
`app.css` places it, for a `Row`, a `TextLink` and an `AddButton`'s choice led by one:
the line aligns on baselines and the icon moves down half its height less half
an `ex`. An icon placed before words anywhere else joins that rule.

**A kind of line has a fixed icon**, its meaning in words beside it or
`sr-only`, the same on every page: `under` (▼), `over` (▲) and `changed` (■)
for what is worth weighing, `repeat` for a Portion eaten back to back,
`book-open` for a new Recipe, and `list` for
the Grocery List. A reminder on Today leads with the icon of the page it links
to, its tab's: `calendar` (Cycle) for opening a Cycle and for how planning one
stands, `list` for ordering the next Delivery from its Grocery List, `user`
(Profile) for the Targets planning needs; a failed one, urgent, has the `Seal`
instead. A new kind of line gets its own icon here before it lands on a page.

## Layout

- **The grid ground** is behind every page: `body` draws one cell's hairlines
  across the whole screen. Rows, tables and headings run over it on their rules
  and hairlines; only what is boxed is white on it: fields, segments, sheets,
  stamps. No cards, no shadows, no rounded corners.
- **The shell** (`Layout`): from 900px a left rail, white with a 2px ink edge,
  with the wordmark at its head linking Today and the dateline under it, the tabs as
  words and Runs at its foot; the current tab is reversed, white on an ink block. On a phone, a
  slim top bar (`--topbar-height`) with the wordmark on the left and the
  dateline on the right, and a bottom
  tab bar, each tab an icon over its name, the current one reversed the same
  way. Before the Language is chosen there are no tabs: a phone shows no bar,
  desktop the rail's head, over the Language switch before signing in. Tabs are Today, Cycle, Recipes, Kitchen and
  Profile. Runs is secondary: at the rail's foot on desktop, and on a phone not
  a tab but a link on the Profile. A page passes its `Tab` to `Layout`, which
  marks it `aria-current="page"`.
- **The wordmark** (`wordmark`), the same on every page: 段取り at 700 over "dandori",
  lowercase in soft ink (`wordmark-latin`), as wide as the kanji. Each letter is an
  element that flex spreads over the kanji's width, so it fits at any size without
  letter-spacing. The letters are `aria-hidden`: an `sr-only` "Dandori" names the link.
- **One column** (`--measure`, 50rem, twenty desktop cells) on the grid, left-aligned one cell after
  the rail on desktop; a page that needs the width widens: with `SideColumn` (the
  Profile's list of contents), or as the Plan's `plan-board` does, its grid beside
  its day panel.
- **The dateline** (`dateline`) is the page's Japanese name and today's short date, in
  capitals on one line (`台所 · WED, NOV 25`, `台所 · MER 25 NOV`). `PageHeader` holds it
  and CSS places it in the shell: in the top bar on a phone, and from 900px in the
  rail's head, three cells tall, left-aligned under the wordmark and a 1px hairline that
  ends `--space-5` before the rail's edge. It is never boxed: a box makes it a Stamp.
- **Every page opens with a `PageHeader`**: the title, the page's only `h1`, in the
  grotesque at 800, with nothing above it. It is three cells tall on a phone and two on
  desktop, and a Section's heading whole cells, so a page's first rules land on lines of
  the grid; a lede or a title of two lines makes it taller.
- **Content is grouped into `Section`s**: a heading on a 2px ink rule with the
  content straight under it, as a board. They aren't numbered: their order
  carries nothing. In a form, use `FieldGroup`, its fieldset twin.
- **The heading ladder** is three steps and no more: the page's `h1` is its
  `PageHeader`, an `h2` a `Section`, an `h3` a part of one. Below an `h3`,
  content is `Rows`, captioned by a `RowsHead` where there is more than one list.
- **Lists are `Rows`**: the board's lines, separated by hairlines over the grid, the
  name first in 600, quantities in tabular numbers.
- **Tables** carry each column's unit and Target in its head ("Protein, g" over
  "≥ 130"), so the cells hold numbers alone. A bound is written ≥ or ≤, with
  "at least" or "at most" for a screen reader; a value known only as a floor
  is "29+", and an unknown one a dash, both through `Amount`. Rows that repeat
  collapse into a range ("Fri, Oct 30 – Thu, Nov 5: no Plan"). A date in a
  cell stays on one line, and on a phone the columns sit 8px apart, the last
  with no gap at the edge, so a table of four figures fits 360px. A table wider
  than the column scrolls in a box of its own, its first column sticky, never
  the page.
- **Dates**: the long form in headings (`web.Date`, "Friday, November 6"), the
  short form in rows, tables and the dateline (`web.ShortDate`, "Fri, Nov 6"), and the year
  only when it isn't this one (`web.ShortDateInYear`).
- **How a row says it opens**, the same everywhere: a name that goes
  somewhere is underlined, as a link, whether to a page or a sheet (a sheet
  has a page of its own without JS); what opens inside the row (`EditRow`,
  `FoldRow`, `Disclosure`) has a chevron instead. A board whose
  every line opens (`LineRows`: the Kitchen, the Recipes, the Grocery List)
  underlines a name on hover only; on Today's, where some lines don't, what a
  line opens is underlined at rest.

## Busy

A request that takes time shows it, the same way on every page, once it has
taken **300 ms**, so a quick click doesn't flicker; both go when it ends,
answered or failed. Neither needs anything from a page.

- **The busy bar**: a 4px bar across the whole top of the screen, over the
  rail on desktop, where ink blocks march steadily to the right
  while any htmx request is in flight, boosted navigation included. It is
  `Document`'s, shown by CSS while an element holds htmx's `htmx-request`.
- **The pressed button**: on top of being disabled (`hx-disable` on `<body>`),
  the button that sent the request, a form's submitter, is marked
  `aria-busy="true"`: a primary `Button`'s stripes run along, a
  `TextButton` or `DestructiveButton` turns soft ink with a dotted underline.
  CSS can't tell which button was pressed, so a listener in `app.js` marks
  it.

A request no one waits on, marked `data-quiet`, shows neither: Today refreshing
itself.

Don't add an `hx-indicator` of a page's own for a slow request. Work that calls
the model is a Run, and shows its Trace instead.

## Refreshing

Today keeps itself current while it stays open, without the User asking: when
it becomes visible again (a tab brought back, an app resumed, a Back restored
from the cache) if rendered a minute ago or more, or on an earlier day (the
server answers 204 otherwise), and every 5 minutes while visible, as often as
the kitchen beat. It morphs in place, keeping the scroll, the folds and sheets
left open (`morphIgnore` holds `open`), with no busy bar. It never interrupts:
not while a sheet is open, a field is changed or another request is in flight.
A failure, or the redirect to sign-in of an expired session, leaves the page as
it is, silently. It asks with the `since` it shows and is no visit, so "Since
you last looked" only grows on an open page.

## Notices

A **floating Notice** says something happened as asked ("Moved 300 g of rice
to the freezer."), the same way on every page. It never says something went
wrong: a refusal stays on its field, and a failure is an `Alert`.

- **Where**: at the top of the screen on every width, above everything; on
  desktop it is centred over the column, right of the rail. Over an open sheet
  it sits at the sheet's foot on every width, so the title and `Close` stay
  free, and a phone's keyboard lifts it. While one offering an action holds
  there, the sheet keeps room for it under its last control. Several stack,
  newest first.
- **What**: an ink block, the check, white text and a `Close` with the
  44px target; a white line round its inside edge is its time, draining
  clockwise. It drops in, and after about 5 seconds rises out and is
  gone. Hovering it, or focus in it, stops its time, never its drop, so one
  landing under the pointer still shows. `role="status"`, so it is announced.
- **One offering an action** (Undo on a Deviation's Notice): the answer's
  `NoticeAction` (a label, a URL and the fields it posts) adds a button boxed
  in white, kept apart from `Close`. Such a Notice has no time and no line: it
  holds until the User acts on it or closes it. The action is a plain form,
  boosted, so the page it lands on says what it did, in a Notice of its own,
  without JS too; without JS the held Notice goes with the next page, as
  `Close` needs the script.
- **How a page gives one**: a plain post answers with
  `web.RedirectWithNotice(w, r, path, text)`, and the page it lands on shows it
  once (a cookie the `web.NoticeShownOnce` middleware reads and forgets once a page
  renders, not on a redirect or a static file), without JS too; reloading that page doesn't
  show it again. An htmx answer wraps its fragment in
  `web.FragmentWithNotice(fragment, text)` (an `<hx-partial>` into `#notices`),
  or passes no fragment to only confirm. A page that confirms with no write, such
  as the Ingredient just picked, renders with `web.WithNotice(ctx, text)`.
- **Its script**: `app.js` raises the Notices into the top layer as a popover,
  after the sheets, as a page loads and after each swap. An open sheet makes
  the rest of the page inert, so they go inside the top sheet, still drawn
  over it, and leave it as it starts to close (on `beforetoggle`, while they
  still have their animations), keeping their time. They move before a swap
  adds a Notice, so it lands in a live region already in place, and is
  announced. It takes a Notice away when its time (the `notice-time` animation
  in `app.css`) ends, or on `Close`. It keeps the height a phone's keyboard
  covers in `--keyboard-height`, which lifts a sheet's Notices. With no JS the
  Notice still shows, stops while hovered and goes when its time runs out, all
  in CSS; only `Close` needs the script.
- **Closing a sheet with it**: an answer to a form in a sheet that is done, as a
  move is, triggers `web.CloseSheet` with `HX-Trigger`, and that sheet closes.
  The same form on a page of its own has no sheet to close: `web.SheetSwap`
  gives it its swap only in the sheet, so there it is boosted and redirects to
  where the change shows, with the Notice.

## The demo's footer

Every page of the demo ends, inside `main`, with a `footer` (`.page-foot`) holding one
small, soft `TextLink`, which `Layout` adds: to `/privacy`, and on that
page, which has no tabs, back to the demo. The privacy page
(`internal/web/privacy.templ`, `OnPrivacy`) looks like a signed-out page, in a lent kitchen
too: the `LanguageSwitch`, a lede, then a `Section` of prose, 65ch wide at most, for each
question, the last a link to simopzz.dev, the pages' one way to get in touch.

## The landing page

`/` with no session (`internal/landing`) is the app's day strip at the size of the page, one
Wednesday walked through, on `Document` without the shell. Its words are everyday
ones, not the glossary's, and its Messages are the only ones the glossary's guardrail skips.

- `landing-top` holds the wordmark, the `LanguageSwitch`, GitHub and Sign in.
- `landing-opening`'s `h1` is a strip of its own: when to start cooking on ink, up to dinner
  on dinner's blue. Under it, what Dandori does, "Try the demo" and the video, over a still
  of Today.
- `landing-video` (`d-video`) is that still under a play button as large as it. Pressed, the
  phone's or the desktop's video takes the still's box, with the browser's controls and the
  focus: nothing of it is fetched before, and the still shows until its first frame. Its story as text is for a screen reader alone,
  until the video fails: then the still stays, and the story shows under it after a line
  saying the video isn't available. Without script that is how it starts.
- `walk` is a `walk-band` for each Slot, and for the cooking before dinner, in its colour,
  its name filling it from the page's edge. A `walk-leg` under one says what Dandori does
  then: the hour and the idea as an `h3`, with a picture. Snack has none. From 900px the
  picture stands beside the words, its top level with the hour's capitals. The bands are
  `aria-hidden`: the headings name the hours at which Dandori does something.
- `walk-bar` stays at the top of the walk with the hour of the part at the now line and "Try
  the demo". The now line (`walk-now`) is the bar's lower edge, over a band's colour but
  behind the words and pictures that pass it. Without script the clock keeps the first hour.
- `d-walk` turns the walk sideways (`data-sideways`) from 900px wide and 640px tall, unless
  the main pointer is a finger or motion is reduced; elsewhere, and without script, it runs
  down the page. `walk-view` then stays on the screen while the page scrolls, a pixel down
  moving `walk-lane` a pixel sideways, and a sideways swipe moves it too while there is
  more of the day that way. The now line stands at the page's edge, beside the clock. A
  band's name stands up it, and a leg's words and picture are side by side, no taller than
  the lane, the hour right under the clock's once the leg is at the line. The day ends on
  the AI's roles, whole and right of the line. A window resized on the way keeps its place in the day. `--shape` is the picture's width over its height.
- `landing-end` is an ink block: the name's meaning, who built it, invitations, the links,
  the demo, then the privacy page and the version.

Its pictures are `mise run shots`' (`docs/agents/seed.md`), in the page's Language, the
phone's under 640px. It loads no Faro, and a boosted swap keeps the head of the page it
leaves: so its links into the app aren't boosted, and htmx asking for it is told to load it
afresh.

It is production's only indexed page: every other response but `/static/` sends
`X-Robots-Tag: noindex`. Its canonical link and `og:url` are its one address, whichever the
Language; its description, `msgWhatItDoes`, is in the page's.

Its own pieces: `landing-words` is a column of words, 40rem wide at most, of `landing-text`
at 1.25rem and `landing-note` small in soft ink; `landing-demo` is "Try the demo" at 4rem
tall over what it asks of a visitor; `landing-shot` boxes a picture in 2px ink;
`landing-links` is a line of links at least 44px each; `landing-roles` lists who does what
in planning, each on a 2px rule, in three columns under the words and picture from 900px; `landing-foot` is the small last line.

## The demo's guide

In the demo alone, an ink strip on every page of a lent kitchen walks the
Visitor through one story: Friday's dinner becomes a Meal Out, the Cycle is
planned around it, and they decide (`internal/demo/guide.go`). `web_guide.js`
tells the step from the marks on the page, the Cycle's above all, and keeps it in
a cookie: a page that says nothing of the story leaves it as it was.

- **Where**: at the foot, right of the rail on desktop and above the tabs on a
  phone. Pages and sheets keep room for it by `--guide-height`. Over an open
  sheet it stays where it was, in view and usable; a Notice sits above it.
- **What**: a `Demo` stamp and the demo's time, always; four numbered steps, the
  one at hand white, those done grey with a check, those to come outlined; what
  to do now, and at most one button. "Hide the guide" folds it to its first line,
  and it stays folded from page to page.
- **What to press next** has an orange outline, `--color-next`, which pulses
  three times and holds, or stands still without motion. The page marks it with `web.GuideMarked`, and
  the guide says the words of the mark on screen and scrolls to it. Folded, it
  outlines nothing. A focused element shows its focus ring instead.
- **Ways out**: "Start again" and "Leave the demo" at the end of the first line
  from 640px, and on a phone only once the story ends, in place of the steps, as
  they stand in the Profile. The end adds "How it's built" to what to do.

## Refusals

- **The server's refusal is the only error a User sees.** Every `<form>` has
  `novalidate` (a guardrail checks), so the browser never stops a post with its
  own bubble, unstyled and in the browser's language rather than the User's.
  Controls keep `required` for what it tells a screen reader. The post is
  refused with a 422, each refused field marked `aria-invalid` with why under
  it, in the User's Language.
- **A rejected form longer than a screen opens with an `ErrorSummary`**: an
  `Alert` listing each refusal, in the form's order, as a link to its field,
  focused as the page loads (the GOV.UK error summary). Only the full-page
  forms have one: the Recipe form, written, edited or checked from a Recipe
  Draft, and the Add Portions page. A form in a sheet, or a short one (a
  Count, a Move, an Ingredient), focuses its first refused field instead.

## Components

All in package `web`. Feature pages compose these; they don't style base
elements themselves.

| Component | Use it for |
| --- | --- |
| `Document(title, headTags)` | The html every full page is in, its head included, with no shell: for `Layout`, and the landing page. `headTags` are its tags for search engines and shared links; only the landing page has any, and in the demo every page has the demo's. |
| `PreviewCard(title, description)` | The `og:` and `twitter:` tags of a page's preview where its link is shared, with the social preview picture: the landing page's and the demo's. |
| `Layout(title, tab)` | Every full page of the app. The browser's tab shows `title` before "· Dandori". Renders the head and the shell, whose tabs a page before signing in and choosing a Language (`SignedOut`) leaves out. |
| `PageHeader(ja, title, today)` | The top of every page; `today` is the app's clock's time, which the dateline shows as the date. Children, if any, are a `<p class="lede">` under the title. |
| `PageHeaderUnseen(ja, title, today)` | A `PageHeader` whose title only a screen reader reads, for a page whose first content says what it is: Today, led by its next time. |
| `PageHeaderBeside(ja, title, beside, today)` | A `PageHeader` whose title has `beside` after it, in the body face and smaller, what the page is of ("Cycle · Thu, Nov 5 – Sat, Nov 14"); where it doesn't fit it goes under the title, without its dot. |
| `SideColumn(side)` | A page with a list of its contents (the Profile): the children are the main column, and `side` comes first on a phone; from 1200px `side` is a column of its own on the right, sticky, so it stays in view while the main column scrolls, and the page widens to hold both. |
| `Section(title)` | A group of a page's content: its heading on a 2px ink rule, the content under it. |
| `KeyedSection(title, key)` | A `Section` whose heading is led by a colour that keys all it holds: the Kitchen's Freezer, led by `FreezerKey()`, the freezer's Thaw Ice as a bar, decorative beside its name. |
| `FieldGroup(legend, hint)` | A group of a form's fields, a `Section` as a fieldset. `hint` follows the legend in brackets, as a `Field`'s does: `optional` for a group that may be left empty (a Recipe's Steps). |
| `FieldGroupAction(id, legend, action)` | A `FieldGroup` with a secondary action beside its legend, for one that changes what the legend names (the Count form's `Choose another`); on a long legend it drops to the next line, at the far end. `id` is the legend text's, which alone names the group. |
| `Hint()` | A quiet paragraph explaining what follows. |
| `ScriptHint()` | A `Hint` that shows only where the rule-based model answers Runs and says so, which is the demo, saying what there isn't real: under a Run's facts, in the note sheet, by the Planning Brief and the recipe to paste. |
| `Empty()` | What a list or a page says when it has nothing in it: it says what would be here, why it isn't, and links the one action that fills it. Today, before it has a Plan, says so large over the next step's button instead, then each thing planning still needs, a link named for its action. |
| `Disclosure(summary, open)` | A group of a page's content a click away (the add form above the Ingredients side sheet's list): a quiet summary line with a chevron, closed until opened, or open when it holds what the User is at, such as a refused form. |
| `RowsHead(label)` | A small soft caption over a `Rows`, on a 1px ink line (a day's Slots, then its Prep Sessions). |
| `Rows()` | A list of `Row`s, `EditRow`s or `FoldRow`s. |
| `LineRows()` | A board's lines: a list of `LineRow`s. |
| `LineRow()` | One line of a `LineRows`, its one child laying out the whole line: a `row-link`, such as a `SheetRowLink`, a checkbox's label or plain text. Class the child `line`, the shared board line, and lay it out with spans of class `line-key` (an empty key, where a line without a `SlotBar` stands among lines with one), `line-name` at 600, `line-quantity` at 700 in tabular numerals, end-aligned, or in its place `line-where` (where an Ingredient is usually kept, in soft ink), and `line-details` in soft ink, under the name on a phone and after the quantity from 640px. A link's or a label's name is underlined on hover. A class of the feature's beside `line` (`stock-line`, `ingredient-line`, `grocery-line`) sets only its `grid-template-columns`, `--line-name: 2` when a key or a checkbox leads the line, and what is its own. The Library's `recipe-line`, Today's `board-link` and the day panel's `slot-link` lay out their own parts instead. |
| `Row()` | A read-only line. Lay it out with spans of class `row-title` (the name, or a link), `row-figure` (a quantity), `row-meta` (a second line of details) and a `row-action` form. With an action, from 640px the title, the figure right after it and the action at the end share the first line, and the details are the line under them. A kind of line (a soft miss) leads with its `Icon`, and its `row-meta` lines up under the title, as its `row-action` does on a phone; from 640px that ends the title's line. |
| `RowTitle(name, tagged, tag, changed)` | A `Row`'s `row-title`: the name, and when `tagged`, `tag` after it as a plain `Stamp` (a `New` Ingredient, a "new Recipe"), then `Changed` when a Plan Proposal `changed` it. |
| `SlotLine(kind, slotTime, portionName, changed, size, figures, sources...)` | A Slot and the Portion filling it, as a `Row`'s line: the Portion as its `RowTitle`, marked when `changed`; its `size` and `figures` (calories and protein through `Amount`) as the `row-figure`; the Slot's kind, its time, `slotTime`, where shown (Today), and `sources`, words for where the Portion comes from ("cooked", "from Thu, in the fridge", "already in the kitchen", "new Recipe", "start at 12:35 pm"), as its `row-meta`. Leave out what isn't shown with `""` or a nil `figures`. It is also the summary of a `FoldRow` that opens to the Slot's Prep Session. |
| `QuantityFigure(q, unit)` | A `Row`'s `row-figure` holding a quantity in its Ingredient's unit, after whatever title the row has (an Ingredient's name, a Stock Item's Movements link). |
| `IngredientLine(ing, q, changed)` | An amount of an Ingredient laid out as a `Row`'s: its name as the `RowTitle`, with a `New` Stamp when not yet saved and marked when a Plan Proposal `changed` it, then `q` as its `QuantityFigure`. Inside a `Row` that may add its own `row-meta` and actions: a Plan's freezer splits, a put-away line. |
| `IngredientRows(ingredients)` | A list of a Recipe's or a Prep Session's Ingredients, each its name and quantity in its unit, an Ingredient not yet saved with a `New` Stamp. |
| `IngredientRowsWith(ingredients, meta)` | `IngredientRows` with what `meta` gives of an Ingredient, unless nil, as its row's `row-meta`: a planner's Recipe Draft's new Ingredients with their proposed values, through `Amount`. |
| `Amount(a, atLeast, unit)` | Every nutritional value a page shows: the number, then `unit` unless it is `""`; a dash with `sr-only` "unknown" when it isn't known; "29+" when only a floor is known, which a screen reader says "at least 29". `AmountText(a, unit)` is a value with no floor as plain text, for a sentence. Never write "unknown" or "at least" for a value by hand. |
| `Seal()` | A square of VOID red before an urgent `Row`'s `row-title`. Decorative: the row's text (a VOID `Stamp`) says why it is urgent. |
| `EditRow(open, summary)` | A line that opens in place (`<details>`) to edit, raised on the surface while open: `summary` is the line, children the edit form. Pass `open` when the form was rejected, so its errors show. |
| `FoldRow(summary)` | A `Row` that opens in place to read (a Prep Session, opening to its Ingredients and Portions): its summary is a Row's `row-title`, `row-figure` and `row-meta`, with a chevron that turns. Unlike an `EditRow` it changes nothing, so it says no "Change" and isn't raised. |
| `Field(label, hint, err)` | Any labelled control: the control is the children; `hint` follows the label in brackets (`optional`, a unit); `err` shows under it. A field that may be left blank says `optional`, and a value's unit (`g`, `kcal`, `minutes`) is always in the hint, never in the label or a paragraph; a paragraph says only what a group of values is per (`Per Portion.`). The label sits 4px (`--space-1`) above its own field. |
| `FieldInfo(label, tooltip, err, controlID)` | A `Field` with a small information mark; its wrapping tooltip appears on hover, and on a tap or Enter; keyboard focus alone doesn't open it. |
| `FieldInfoCheck(label, tooltip, err, controlID)` | A checkbox with its information mark, label and control aligned on one line. |
| `SearchField(label)` | The search box over a list, the input the child: a square box with the magnifying glass inside, so it doesn't read as one of the rows. `label` is for a screen reader; the input's placeholder says it on screen. |
| `ListSearch(id, action, listURL, listID, label)` | A `SearchField` in a form that swaps the list as the User types and opens `action` searched without htmx, the input the child. |
| `TimeField(label, name, value, err)` | A `Field` for a time of day (a Slot time, a Delivery window), typed in either 24- or 12-hour form and shown in the Language's (`web.TimeOfDay`); never a native `type="time"`, which follows the browser's locale. |
| `DateField(label, hint, name, value, err)` | A `Field` for a day, shown in the Language's order (`domain.FormatDate`); never a native `type="date"`. `hint` follows the label: a day that may be left blank says `optional`, and isn't `required`. |
| `WholeNumberField(label, name, min, value, err)` | A `Field` for how many (the Portions counted, moved or discarded), which takes the focus as its form opens. |
| `CellField(label, err)` | A `Field` in a grid whose column heads name it; the label shows only on a phone. |
| `Check(label, hint)` | A checkbox, the child, before its label (marking an Ingredient a Staple); the whole line is its target. Every checkbox is a square in 2px ink, reversed with a white check when ticked. |
| `Checks(legend, hint, name, choices, ticked, err)` | Ticking any of a fixed list of kinds (the kinds of Slot or of appliance a Recipe takes): one `Check` per `Choice`, in as many columns as the width allows, a kind of Slot led by its colour. `web.SlotKindChoices` and `web.ApplianceKindChoices` give the lists. |
| `Select(name, none, choices, selected, err, attrs)` | Picking one of a list too long for a `Segmented` (a unit, a Storage Location, an Ingredient, a Portion Lot), inside a `Field`: a `<select>` led by `none`, the option picking nothing, with one option per `Choice`. `attrs` add its id, `required`, or what it does as it changes. Never write the `<select>` and its options out by hand. |
| `FieldError(err)` | An error outside a `Field`, e.g. for a whole list. |
| `FieldRow()` | A few short `Field`s side by side, wrapping on a phone. Their controls line up even when one label wraps onto two lines. |
| `Actions()` | The row of buttons ending a form; the primary one first. |
| `ActionsApart()` | An `Actions` with one more action that isn't part of the form, at the far end of the row, always in the same place (the Count form's `Movements`). |
| `Button(attrs)` | The primary action of a form, a block of ink, a step lighter under the pointer. At most one in view; its words name what it does ("Save Ingredient", "Read the recipe"), never a bare Save or Add. On a page of forms each saved on its own, as the Profile's sections are, each ends in a `TextButton` that says what it saves ("Save appliances"), and only the one the User must fill first has a `Button`: the Targets, until they are saved. |
| `TextButton(attrs)` | A secondary action, underlined text. Its target is wider than its text, which, alone, still lines up with the column; beside another, the two keep their targets apart. With `disabled` and `aria-disabled="true"` it is an action shown but unavailable for now (Today's put-away Count and Move before the Delivery arrives): soft ink, no underline, standing where its link will. |
| `TextButtonFold(label, open)` | Details, or a step of a sheet's form, that open in place with a chevron (a Run's Technical details). In `Actions` beside a `Button`, it opens onto a line of its own. Closed unless it holds what the User is at, such as a refused form. A secondary action of a page that needs something first opens a sheet instead, so the page doesn't move: a `TextButton` ending in "…" with `commandfor` an `AddSheet` (Reject…, Ask for changes…). |
| `TextLink(attrs)` | A secondary action that writes nothing, looking like a `TextButton`. Unlike one in a form, it isn't what Enter presses. It may lead with an `Icon` when it is a page's way to a page of its own (the Cycle page's Grocery List), the icon on the middle of its words' lowercase letters. |
| `DestructiveButton(attrs)` | Remove, delete, discard, cancel: ink text with a double underline (red is VOID's alone). Deleting or discarding what the User wrote asks once, naming what will go; nothing is removed by a single tap. Its Delete or Discard is a `RemoveLink` to a `RemoveStep`, whose own `DestructiveButton` does it. Cancelling a Run stays one tap: the User didn't write it. So does Remove in a Deviation's sheet, itself a tap away: it gives the Slot back to the Plan, and logging it again is as quick. So does a Portion Lot's Discard, which its Notice's Undo takes back, and Remove on a discard. |
| `RemoveLink(id, href, src)` | A `DestructiveButton`'s look on a `SideSheetLink`: opens the `SideSheet` `id` on the `RemoveStep` at `src`, or without htmx goes to `href`, the step as a page of its own. |
| `RemoveStep(question, removeLabel, action, back, attrs)` | The step that asks once: `question` names what will go ("Delete the Recipe Rice bowl?"), and its form posts to `action` with a `DestructiveBlockButton` saying `removeLabel`, after Back; children are its hidden fields, `attrs` the htmx swap of a sheet's body if any. In its dialog the two sit at the far end and Back closes it; as a page, `back` gives Back as a `TextLink` and they start the line. Back, not Cancel: cancelling is the glossary's word for a Run, a Delivery and a Cycle. |
| `DestructiveBlockButton(attrs)` | A `RemoveStep`'s decision, its one block: a `Button` edged with a double rule, the double line that marks destructive. Only there: elsewhere a destructive action is a `DestructiveButton`. |
| `Segmented(legend, name, choices, selected, err)` | Choosing one of two to four options at a glance (moving a Portion), the chosen one reversed in ink. `legend` shows over them as a `Field`'s label; leave it empty when the group around it already names them (the Profile's Language). For more, or in a long form, use a `Select`. |
| `SegmentedLinks(label)` | A `Segmented` whose options each open something instead of filling in a form, so what is shown is reachable from the others (a Stock Item's Movements in each Storage Location). Children are `SegmentLink`s; `label` is for a screen reader. |
| `SegmentLink(current, attrs)` | One option of `SegmentedLinks`, marked `aria-current` and shown as the chosen segment when `current`. `attrs` give its `href`, and in a sheet the swap of its body. |
| `Alert()` | Something went wrong: a rejected form, a failure. Boxed in VOID red, its first line bold. |
| `ErrorSummary(refusedFields)` | The top of a rejected form longer than a screen (see [Refusals](#refusals)): an `Alert` linking to each `web.RefusedField`'s control by its id, taking focus as the page loads. A refused `Checks` or `Segmented` gives its first box its `name` as id to link to. |
| Floating Notice | Something happened as asked ("Profile saved."), floating at the top of the screen, or at the foot of an open sheet: `web.RedirectWithNotice` for a plain post, `web.FragmentWithNotice` for an htmx answer, `web.WithNotice` for a page. An `Answer`'s `NoticeAction` makes it offer an action, as Undo, and hold. `Layout` shows it; see [Notices](#notices). There is no in-flow notice: one in the page or sheet it confirms pushed the form down, and the list changing behind a sheet may be off-screen. |
| `ButtonLink(attrs)` | A `Button` that is a link: a state's one step forward when it only goes to another page (Open a Cycle, Plan the Cycle). Dropping sits apart after it, in `ActionsApart`. |
| `Changed()` | What a Plan Proposal changes of the Plan it replaces, worth weighing: a CHANGED `Stamp`, after a changed day's, Slot's, Prep Session's or freezer split's title. Not in the Plan's grid, where a day is narrower than its word: there the `changed` icon says it. |
| `FilterChip(label, clearLabel, clear)` | What a list is narrowed by (the Library filtered by an Ingredient), `label` in plain words in a 2px ink square on white, and an `x` cross that links to `clear`, the list unfiltered, `clearLabel` its `sr-only` words. Not a Stamp: it names a filter, not a state. |
| `Stamp(kind)` | A state printed in bold capitals in a 2px square, the children its word in the User's Language, agreeing with what it stamps (a Delivery *provvisoria*, a Run *fallita*): `StampPlain` in ink, a fact neither unsure nor a verdict (a Delivery ORDERED, a Plan Proposal a Run made WAITING FOR YOU); `StampAssumed` and `StampTentative` dashed in soft ink, as not yet sure; `StampChanged` in ink; `StampSentBack` a double ink line; `StampSucceeded` reversed in ink; `StampVoid` reversed in VOID red, a failure or a broken hard rule. The word is the state: never colour alone. Not for an ordinary state, nor one the heading or the buttons beside it already say. |
| `SlotKey(kind)` | A Slot's colour as a bar, its name for a screen reader, before what fills the Slot on a board row or a Plan's row (`SlotLine` leads with the bar, decorative there as its name is shown). A thaw or a Prep Session on a strip uses the `slot-thaw` and `slot-prep` classes. |
| `SlotBar(kind)` | A Slot's colour as a bar, decorative, beside the Slot's name in words (a Portion Lot's next Slot on the Kitchen page); an empty `kind` is an empty bar outlined in Row Hairline, filling no Slot. |
| `AddButton(choices)` | A page's primary add action, one per page: a block of ink showing the icon and Title of the first `AddChoice`, whose sheet it opens. With more than one, a chevron joined to it opens a menu (a native popover of radios, so it needs no JS) that chooses another: choosing changes what the button adds and opens nothing. An empty list repeats its choices as `TextLink`s under what is missing. On a phone a page with one ends far enough below it for its last row to scroll clear of it. The first choice is the most frequent, and a new page starts on it again. An `AddChoice` whose sheet doesn't hold its body gives `Src` and `Href`, as a `SideSheetLink` does. One with only `Href` is a link to a page, for a form too long for a sheet. A page leads with what the User comes to find, its list; its add forms open from the button (paste and write on the Recipe Library), not above it. |
| `AddSheet(id, title, open)` | The sheet of an add form: from the bottom on a phone, from the right on desktop, over the veil, as every sheet is. Every add form is one, whichever choice of the `AddButton` opens it. Every sheet is modal, a `<dialog>` opened with `showModal()`: the page behind it is inert and holds still, Tab stays in it, and a tap on the veil or Esc closes it, the top one where one sheet is open over another. A sheet taller than the screen scrolls itself, and only itself. Once the User has typed or chosen in its form since it opened, or since its last save for a sheet that keeps working (the Count), a tap on the veil leaves it open with what they typed; typing in a search box doesn't count. Esc and Close still close it, discarding the changes. Pass `open` when the form was rejected: it reopens with focus on the first field marked `aria-invalid`. |
| `SideSheet(id, title)` | A sheet of content any page can open without leaving it (the Ingredients): from the right, the screen's full height and up to 60% of its width, on desktop; from the bottom on a phone, as `AddSheet`'s; over the same veil, and modal as every sheet is, keeping a changed form on a tap on the veil (see `AddSheet`). Its body is empty until opened. A page renders it once, then opens it with `SideSheetLink`s. One sheet pattern holds for every sheet: a sheet holding a `RemoveStep` is the one exception, a dialog in the middle of the screen, as a destructive confirmation is the one thing that interrupts. |
| `TitledSideSheet(id)` | A `SideSheet` named after what it opened on: each body swapped into it begins with its `SheetHead(id, title)`, the title on a 2px rule with Close at the end (a Stock Item's or a Portion Lot's sheet, "rice · Pantry"). |
| `PanelSheet(id, open)` | A sheet that stands open beside a page's main content from 1440px, boxed in ink and sticky as the page scrolls (the Plan's day panel), and below that is a `SideSheet`, closed until a link swaps its body. Its children are its body's one element, with the id `PanelSheetBodyID(id)`, holding an `h2` with the id `id-title`, which names it, first: opened as a sheet, its Close stands at the end of that `h2`'s line. A link to it is a plain link to the page asked for what it shows, which with htmx selects that element from the page and swaps it into the sheet's body, opening the sheet below 1440px with `PanelSheetOpens(id)`. `open` opens it as the page loads below 1440px, for a page asked for what it shows; without JS it shows in place. |
| `SheetBody(id)` | The body of a sheet whose content swaps in place: every `SideSheet`'s, and an `AddSheet`'s that keeps working through several saves, as the Kitchen's Count does, or that loads as it opens, as Add Portions does. A form in it swaps it (`hx-target` on `SheetBodyID(id)`); a rejected one comes back with focus on its first field marked `aria-invalid`, or else the one marked `autofocus`, the sheet staying open. A swap into part of the body, such as a search's results, leaves the focus where it is. |
| `autofocus` | Only for a sheet's first field as the sheet opens, or a page whose one job is that field: the Count page's search, a Count's or a Move's quantity. A page of a longer form, such as Add Portions without htmx, focuses nothing: on a phone the keyboard would cover half the page, and a screen reader would start past the `h1`. |
| `SectionBody(id)` | A section of a page whose form swaps it in place, the form the children: each of the Profile's sections, saved on its own. The form targets `#id` with `innerHTML`; a rejected one comes back with focus on its first field marked `aria-invalid`. |
| `SideSheetLink(id, href, src)` | Opens the sheet `id`, loading its `SheetBody` from `src`, a fragment, and focuses its field marked `autofocus`, or else its first. Without htmx it is a plain link to `href`, a page of the same content. Placed inside another sheet, it opens over that sheet, which stays open beneath it. |
| `SideSheetLinkWith(id, href, src, attrs)` | A `SideSheetLink` with more attributes, such as an `hx-include` adding to `src` what the page around it says at that moment. |
| `SheetButtonLink(id, href, src)` | A `SideSheetLink` drawn as a `Button`: a sheet's one step forward that opens another sheet, as a Stock Item's Count from its sheet. |
| `SheetTextLink(id, href, src)` | A `SideSheetLink` drawn as a `TextButton`: a secondary action that opens a sheet, as Today's "Report a change…". |
| `SheetRowLink(class, id, href, src)` | A `SideSheetLink` that is a whole row's line, laid out by `class`: a row that opens the sheet of what it lists (the Kitchen's `line stock-line`). A link to a sheet already open beneath the one it is in closes its own, going back to that sheet. |
| `SheetRowLinkWith(class, id, href, src, attrs)` | A `SheetRowLink` with more attributes, such as the demo guide's mark. |
| `Version()` | The commit the app was built from, short: the foot of the Profile and of the landing page. |
| `LanguageSwitch(u)` | The pages before a User has chosen their Language (the landing page, sign-in, the Language choice) and the privacy page: a link to each Language, named in itself, staying at `u`. The choice is remembered in this browser; until one is made, the pages speak the browser's own. |
| `LiveMark()` | Four cells an orange fill steps along once a second, before an orange `live-line` saying what is at work now: a Run going, the demo starting. |
| `StartAgain(id)` | In the demo only, a `DestructiveButton`, since it discards what the Visitor changed, that puts the Visitor's Demo Kitchen back as it was and leads to Today: in the Profile, beside a Run's failure and in the demo's guide. Outside the demo it renders nothing. |
| `LeaveDemo(id)` | A `TextButton` that frees the Visitor's Demo Kitchen and leads to the landing page, where "Sign out" stands outside the demo, and in the demo's guide. |
| `Markdown(text)` | Text an agent wrote in Markdown, such as a Run's notes. Raw HTML in it is left out. |
| `Verbatim(text)` | Text shown exactly as it was, its lines kept, on the surface: what the User pasted (on a Run and its Recipe Draft), what a Run's model sent a tool and what the tool said. |
| `Icon(name)` | A line icon on a 20×20 grid, inline SVG in the text colour (see [Icons](#icons)). Draw new ones in `icons.go`; an unknown name fails the render. |

Two layout classes go on elements a component can't wrap, such as a
`<form>`: `stack` spaces its children evenly in a column (a form's fields and
alert), and `section` gives a group a `Section`'s spacing without its heading.

Base elements (`input`, `select`, `textarea`, `table`, `dl`, `h1`–`h3`, lists)
are styled once in `app.css`: every text input, select and textarea a square
2px ink box (`--radius` 0) on white, a refused one's box a step heavier and VOID red, the
dense grids' cells included; a read-only textarea as tall as its text, on the page's ground; `dl` as a two-column list
of facts.

Five feature-shaped components, and Today's and the Plan's, live in `app.css` because nothing else needs
them yet: the Profile's `appliance-grid`, an `appliance-line` per kind on a
hairline: its `Check`, then the note on its model (`appliance-model`) beside it
under column heads (`appliance-grid-head`), or under it on a phone, where the
heads are hidden and the note's placeholder, "Model (optional)", says on screen
what it is, as a `SearchField`'s does, a hidden label naming it for a screen
reader at every width. The note shows only while its kind is ticked; hidden, it
still posts; the Recipe form (`ingredient-grid`, `ingredient-heads`, `ingredient-row`, `quantity-input`, `ingredient-details`, `draft-steps`), and `cycle-switch`, the link from a Cycle to the other open one at the end of
its actions, its Stamp wrapping under its dates where it doesn't fit. Today adds four, its own: the `no-plan` heading, what is missing
while the User has no Plan, large over its next step, or that their Plan Proposal is ready, over
Review the Plan Proposal; the `hero`, the next time monumental in
orange (`hero-time`, the one display use, an "@" before it at 0.7 of its size, so it doesn't
read as the time now; the line shrinks to fit a column narrower than it, its "am" or "pm" small after it), with what it is and when in
orange capitals (`hero-when`) under it, first in the markup so a screen reader
says it first; then its title, details and actions; the `strip`, the day's 24 hours as a ruled bar holding a block per
Slot a Portion fills in the Slot's colour, a Prep Session in ink from its
start, tonight's thaws on a thin lane under it at dinner, the orange now line
and the hours under it, hidden from a screen reader as the board under it lists
the same; and the board's `board-line`, a row's time, Slot colour, what fills
it and its Stamp in fixed columns, what has passed soft and stamped ASSUMED. What fills the
Slot is the title, named once; the Slot's name leads the details under it, then where a
Portion not cooked then comes from, or when to start it (`board-start`), in ink: the first
until it is assumed eaten, the second until the Slot's time. A Slot is a
`row-split` that never folds and works the same all day. Where a Prep Session of a Recipe
fills it, its line is a `board-link`, the title underlined, opening that Prep Session's
sheet, as the hero's button does, so the steps are one press away before, during and after;
"Not prepared…" is in that sheet. Any other line is plain (`board-static`). Each other Prep
Session of a Recipe there is a link on a line of its own under it (`board-also`), with its
own start. The pencil, a link of its own, opens the Slot's sheet to log a Deviation, which
starts, once the Slot has passed, with what Dandori assumed there (`assumed-facts`): what was
used, then the Portions, never mixed. So "Since you last looked" lists only what the board
doesn't show: the days before, and thaws. A
Deviation reads in the Portion's place, "Meal Out · 1000 kcal" or "Skipped", and
a Slot without either "Nothing planned". Under the board comes what awaits the User, a
Delivery due and the reminders, one of the upcoming Cycle with its Delivery date, and then what
they only look up: the put-away and "Since you last looked". The reminder that a Plan needs a new Plan
Proposal ends with Plan again, a `TextButton` that starts planning at once, and the one
that reported changes await one with Plan around the changes.

The Plan adds four of its own. The `plan-board` holds the Cycle's grid, its
legend and what follows them beside the day panel, a `PanelSheet`, from 1440px,
the page widened to hold both; below, the day panel is a sheet, and the grid has
the measure to itself. The `plan-grid` is the Cycle as one table in a
box of its own (`plan-grid-box`) that scrolls sideways when the days don't fit,
starting at today, the Slot column sticky. While
they don't, `grid-more` is a bar joined to the box's top, at every width: "2
earlier days" at its start and "4 more days" at its end, a day cut at an edge
counted, each a `TextButton` with an arrow that slides the grid to them, and gone
at zero. The table is a column per day, its head the
weekday over the date linking the day's panel, today's reversed in ink between
heavier rules, the days past soft, the chosen day's cells outlined by one heavy
rule on their edge, the Delivery's day naming it and counting its freezer
splits; a row per kind of Slot, led by its colour as a bar over its name, each
cell the Portion's name, up to three lines, under it a 1rem flame where a Prep Session
of a Recipe is cooked at the Slot, whatever it is eaten at, so the Slot takes cooking
time, its words `sr-only` ("cooking at this Slot"; where a Portion comes from is the
day panel's to say), a struck flame and "Not prepared" for one logged so, and a `repeat`
icon with "eaten back to back" `sr-only` after it when the Portion is eaten back to back,
an icon the legend's checkbox hides, the browser remembering it, and the `changed` icon,
"changed from the Plan" `sr-only`, for what a Plan Proposal changes, freezer splits in a
day's head included: the CHANGED Stamp is wider than a day, so it stays out of the grid;
then a row per Target, its head the unit over the bounds over "Average" and the
average of the days judged, so it stays in view in the sticky column, each day's
value through `Amount`, soft at 400 for a day planned from a later Slot (not judged),
yellow with a 1rem `under` or `over` icon after it when more than 25% off (the average,
the head's last line, when off at all). The
`grid-legend` under it says what yellow means, and each icon, a soft figure
and a "+" when the grid shows one. A Slot with a Deviation shows its icon and kind
in soft ink in the cell, and one a planned day lists with nothing planned a dash, and an unplanned Cycle has the grid without
its Targets and legend. In the day panel a Slot still to come, or of the last seven days, is a `slot-link`,
its line as a `SheetRowLink` with a pencil at its end, opening the same sheet as
Today's. A Slot no Portion fills has an empty key there, as on Today's board, its
Deviation in the Portion's place, or "Nothing planned" in soft ink, `slot-unplanned`.
The sheet of a Slot with a Deviation opens on it as an `item-held`, then Remove
and Change, with no Remove once the Slot of one logged ahead has passed; logging one has Log a Meal Out as its ink button and Skip this Slot
beside it. A Prep Session of a Recipe is one row, its name, Portions × size and minutes, a
`SheetRowLink` with an open book at its end where a Slot has its pencil, opening its sheet, a `TitledSideSheet` named after it: its facts as a
`lede`, its Ingredients scaled to the Plan, "Eaten later", the Recipe's steps as written
(headed "Steps as written for 4 Portions" when the Prep Session cooks another amount),
then "Not prepared…", opening that sheet over it, once prepared, and a link to the
Recipe as written, none for a Recipe Draft. One logged
so is a row of its own under the Prep Sessions, its name and "Not prepared", opening the
same sheet. That sheet lists, as a `FieldGroup` each, the Slots that ate one of its
Portions, each a `Segmented` Meal Out or Skipped over the Meal Out's fields, under one
Log not prepared; logged, it stays open on what that did, pointing to Add Portions
and the Kitchen for what was cooked instead, with Remove. The
`proposal-band` is a pending Plan Proposal in an ink band above the grid: its
parts top to bottom on one left edge at every width: its title, the
planner's note clamped to two lines until read whole, "Read the planner's note" only when
they cut it short (`d-planner-note` measures it; without JS it is always there), which
days it changes and its Recipe Drafts, then Approve, a white block on the ink, and Reject….

The note sheet, one per page, is where a Planning Note is written, so asking for a Plan or
deciding on one moves nothing on the page: the hint, the note, its button, then, set apart
and in regular weight, the Cycle's earlier notes. A button that plans at once and its "Add
a note…" wrap as one (`plan-now`). Reject… opens it as "Reject this Plan", Ask for changes… with its
note required, and "Add a note…" from beside Plan around the changes or Plan again, each a `Button`
that plans at once with no note, on the Cycle's page and, for Plan again, on the failed
Run's. A refused note comes back with the sheet open and the note as typed, as a refused
Approve opens the rejection; as the sheet covers the page's `Alert`, it opens on the same
one, or on its field's error when a required note is missing. A refused press with no
note leaves the sheet closed under the page's `Alert`.

A Plan that needs a new Plan Proposal is OUT OF DATE, a plain `Stamp`, since nothing
failed: on the link to its Cycle, then leading a line that says why above its grid, and
one above Mark ordered on its Grocery List. Plan again takes Ask for changes' place.
Reported changes awaiting a Plan Proposal are CHANGES REPORTED, a plain `Stamp` in the
same places, leading how many there are above the grid; the Grocery List calls its Plan
out of date. Plan around the changes then takes Ask for changes' and Plan again's place.

The Grocery List adds its own. Its header is the Cycle's: the Delivery's
line, Back to the Cycle on the same line. `grocery` holds its Sections,
fourteen cells wide from 900px. Its board lines are `line`s, each a
`grocery-line`: the name, then the quantity, as wide as it is, both the checkbox and
it on the first line of a name that wraps. While the Delivery is tentative a
`grocery-line-tick` leads with a checkbox kept only in the page, the
whole line its label, and a ticked line reads as done, soft ink at 400 with its
name struck through. Once it is ordered the checkboxes and the hint go; once it
arrives the Section is "In the Delivery". A Staple's line has where it is usually kept as
its `line-where`.

The Profile adds its own. Once food is written in the Language, its Section states it with
no choice; saving the first exclusion or allergy, or clearing the last, swaps that Section
too. Each kind of Slot's time field is a `field-label-keyed`, its
label led by its `SlotKey` 1rem tall, two by two on a phone. From 1200px `page-contents` is the `SideColumn`
beside the sections, six cells wide (`.profile .side-columns`), a `RowsHead` over a link
to each section, 600 on hairlines; narrower, the `SideColumn` is hidden
(`.profile .side-column`), and each section's anchor stops a cell below the top
(`.profile [id]`). On a phone `runs-link` closes the page, the way to the Runs the
tabs show from 900px.

Before signing in, the rail from 900px holds the `LanguageSwitch` as tabs. The sign-in form
ends with its button and "Try the demo" as a `TextLink`, for who has no invitation. Its page
(`page-signed-out`), with little on it, is a column eighteen cells wide from 900px,
three cells in from the rail and three down, level with the rail's first tab, on any
screen.

The error pages add two. `error-stamp` spaces the page's Stamp between its title and its
lede, and `error-trace` sets a failure's trace in its `Verbatim` box, mono 600, selected
whole on a click.

The Kitchen adds its own. `kitchen-search` holds the search over what the kitchen
holds, twelve cells wide from 900px, filtering the list as the User types and keeping
its words when the list is listed again after a write. A Storage
Location's board lines are `line`s, each a `stock-line` that opens the sheet of what it
lists: a key (a Portion Lot's next Slot as a `SlotBar`, an empty one when it fills none,
nothing for a Stock Item), the name, how much, then when it was counted or the next Slot
it fills as its `line-details`. What the Count sheet's search finds are `stock-line`s
too, each with a `line-where`. A Stock Item's
or a Portion Lot's sheet opens on `item-held`, how much it holds at the phone's title
size, then `item-facts` (a Lot's values per Portion), Count as its one ink button
and Move, then its Movements under a `RowsHead`, a Stock Item's by Storage
Location, chosen with `SegmentedLinks` under it; it is listed again after each write while open.

The Recipes and Ingredients add their own. The Library's board lines
stand under `recipe-lines-head`, each a `recipe-line`: its Slot kinds as `SlotKey`s in
`slot-lanes`, a lane per kind so an empty one is a gap, the name, total minutes, then
kcal per Portion. A Recipe's page opens on `recipe-facts`, ruled as `run-facts` is, then
`nutrition-figures`, the values per Portion as equal columns of figures, then
`recipe-method`, its Ingredients beside its `step-lines` from 1200px, the page widened.
The Recipe form's `ingredient-heads` name its Ingredient rows' columns from 640px, and
`quantity-input` puts the unit after a quantity's input. The Ingredients sheet lists
each as an `ingredient-line`, a `line` whose `SheetRowLink` opens a
`TitledSideSheet` over the list holding its edit form; saving closes it and lists the
Ingredients again.

The Runs pages add their own. The Runs page's `run-search` sets the search beside
the kind of Run, as `SegmentedLinks`, and `run-lines` are its board lines of fixed
columns: when a Run started, its title over its kind and what it made, then its status
`Stamp` unless it succeeded, when going under the title on a phone. A Run's page opens with `run-facts`, one
band ruled in ink, a cell each for its status, how long it took and what it made, linked
and stamped with what became of it, a thing with no page of its own naming its items
(what it made on a line of its own on a phone); `run-actions` under it holds Technical
details, a `TextButtonFold` onto when it started, the model, its turns, tokens, tool calls
counted by what Dandori answered them, and retries, beside the kind's own actions (Open
the Cycle, Plan again), Try again or Cancel. In the demo a `Hint` under the band says a
script stands in for the AI model, the model is "Demo script", and nothing measured shows:
no time taken, no tokens, no time thought; nor does Try again. The `conversation` follows, two fixed
columns under its `conversation-heads`, the model's on the left and Dandori's on the
right, held at the top as it scrolls: each `say` a square block, the model's flat in the
grid's grey, Dandori's white in a 2px ink rule led by its Stamp (DRAFTED, CHECKED, STORED,
SENT BACK, BREAKS RULES in VOID); a line of the Run's own (a retry, why it failed, its end
stamped with its status unless it succeeded) runs across both on a hairline. What a message tells verbatim is a small `Details`
link away, its target reaching 44px without growing the line. What the model thought in a
turn is a note on its side, no block: "Thought for 2:28", a link of the same kind, opening
to the summary in soft ink. A Run going ends in `conversation-now`: first
`conversation-live`, the model at work in orange, as it is now, after a `LiveMark`, four
square cells an orange fill steps along once a second (the first lit and still under
reduced motion),
with the step and how long it has taken in bold, and when the model last sent something
in soft ink (in ink after 30 s of silence), ticking each second; under its words, while
the model thinks, `say-thought-live`, the latest paragraph of its summary in soft ink,
rewritten in place outside the log. A Run that ends stays on its page, which morphs into
its ended state, so the reader keeps their place, their focus and the folds they opened.
Where the live line was, `run-offer` then says what is ready, beside a `ButtonLink` to it
("The new Plan is ready for you to decide.", See the Plan Proposal; "The Recipe is ready to
check.", Check the Recipe), only while what the Run left waits for the User. It is a
`role="status"` there from the start, empty, so a screen reader says the offer after the
log's last line, that the Run ended. A Run that failed or was cancelled offers nothing there.

## Accessibility baseline

- Text and controls meet WCAG AA contrast. On white: ink 18.9:1, soft ink
  7:1, VOID red 5.8:1, `--color-next-text` 5.1:1; `--color-next` is 3.3:1, so
  orange text is large (the monumental time) or `--color-next-text`. White on
  ink 18.9:1, on the hover's `#3b3b3b` 11:1, on VOID 5.8:1.
- Non-text indicators reach 3:1: the rules, a field's box, the current tab's
  ink block and the focus ring are ink, 18.9:1. The Slot colours are never
  alone: a Slot's name is beside its key, or `sr-only` in it.
- Touch targets are at least `--tap` (44px).
- Focus is always visible: a 3px ink ring with a 2px gap on every control,
  inputs included, so a field focused as a sheet opens doesn't look refused,
  and a focused field stands out from an invalid one, which keeps its heavier
  VOID box and `aria-invalid`. On a floating Notice the ring is white, as ink is
  lost there.
- `prefers-reduced-motion` turns off transitions and animations: a sheet
  appears without sliding, the busy bar's blocks and a busy button's stripes
  stand still. The bar still waits its 300 ms. A floating Notice appears and
  goes with no transition, its line still and whole, and still goes when its
  time runs out.
- Meaning is never carried by colour alone: an error says what is wrong and
  is marked `!`, an invalid field has a heavier box and `aria-invalid`, an
  urgent row has the seal *and* text, a state is a `Stamp`'s word, a soft miss
  is yellow and says so, the current tab is reversed *and* `aria-current`.
- Icons, the seal and the Slot key's bar are `aria-hidden` or carry `sr-only`
  words; what they mean is said in text.

## Do and don't

- **Do** build a page from the components above; add a component to
  `internal/web` when a piece will recur, and catalogue it here.
- **Do** use tokens for every colour, space and radius.
- **Do** let the grid and the rules separate things: a 2px rule under a
  heading, hairlines between rows, all over the grid; not cards.
- **Do** keep orange for next / now, red for VOID, yellow for a Target missed,
  and the Slot colours for the Slots.
- **Do** keep to one primary `Button` in view; everything else is a
  `TextButton` or `DestructiveButton`.
- **Do** print a state worth acting on as a `Stamp`, and an ordinary one as plain
  words or nothing.
- **Don't** write a colour value outside the token block, or in a template.
- **Don't** restyle base elements for one feature (`.profile input`,
  `.stock-form select`): change the base style or add a component.
- **Don't** mark a soft Target miss red, or hatch it: fill its cell yellow.
- **Don't** nest a heading under an `h3`, or write a nutritional value
  without `Amount`.
- **Don't** add rounded corners, shadows, gradients that blend, a second
  grotesque, or an icon font.
- **Don't** script what HTML or CSS can do, or write script in a template: it
  goes in a `.js` file beside it, or in `app.js` if features share it.
