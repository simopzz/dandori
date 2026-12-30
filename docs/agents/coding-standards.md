# Coding standards

Rules code review checks against. Each says what it protects.

## UI

- **Pages are built from the shared templ components** in `internal/web`
  (`Layout`, `PageHeader`, `Section`, `Rows`, `Field`, `Button`, `Stamp`, … catalogued
  in [`docs/design.md`](../design.md)). *Protects: one look across pages, and
  new pages built in it.*
- **The third copy of a piece of UI is a component.** Markup repeated with
  only its content changing, across features or within one, becomes one
  component before a third copy lands: in `internal/web`, catalogued in
  `docs/design.md`, when another feature could use it, or in the feature's
  `web_` file otherwise, as the Profile's `sectionForm` is. *Protects: how a
  piece looks and behaves changes in one place, and a new copy can't drift
  from its siblings.*
- **Colours, spaces and radii are tokens.** No raw colour value (hex,
  `rgb()`) in a `.templ` file or in `app.css` outside its `:root` token block;
  `internal/web/colours_test.go` enforces it in CI. Spaces and radii use
  `--space-*` and `--radius`. *Protects: a palette changed in one place, and
  dark mode as one block later.*
- **Pages show only Messages.** Every string a page shows is a `web.Message`
  with its English and Italian, shown with `web.T(ctx, m)` in the request's
  Language; a template shows no text of its own, and a label or an error
  passed to a component is a Message too. `internal/web/i18n_test.go`
  enforces both translations and no text of a template's own in CI.
  *Protects: every page speaks the User's Language (ADR-0015).*
- **Pages speak the glossary.** What a page shows uses `GLOSSARY.md`'s
  terms, never a word it lists under _Avoid_;
  `internal/web/glossary_test.go` enforces it in CI. A word used in its
  ordinary sense, not as the avoided synonym, goes in that test's
  `ordinarySense` list with the reason, the landing page's Messages are in
  everyday words and not checked, and the same holds for Go names
  and test names, with `nameSense` as their list. *Protects: the user
  reads the same words the model and the code use.*
- **No per-feature restyling of base elements.** No selectors like
  `.profile input` or `.stock-form select` in `app.css`: change the base style
  for everyone, or add a component. The exceptions are the feature components
  `docs/design.md` names (the Recipe form's `ingredient-grid`, `ingredient-row`,
  `ingredient-details` and `draft-steps`, and the rest it catalogues per page); a new one is catalogued there first. *Protects: a form control looks and
  behaves the same on every page.*
- **A new page, sheet or state joins the dev story.** An issue that adds a
  page, a sheet or a new state of one adds that state to the story in
  `internal/story/story.go` and its row to the states table in
  `internal/story/states.go`, naming the button that opens its sheet if one
  does, then runs `mise run seed-doc`
  (`docs/agents/seed.md`). *Protects: every page can be reviewed and
  screenshotted in the states a User reaches after weeks of use.*
- **A change to a page's look updates both design files.** `docs/design.md`
  says how a page is built and `.impeccable/design-full.md` how it looks, to
  the size and timing: a PR that changes one's subject updates the other's in
  the same commit. One that changes a token, a named rule or a Do or Don't in
  `design-full.md` then runs `mise run design-map`, which rebuilds the root
  `DESIGN.md` from it. *Protects: the Impeccable design skill, which reads
  only `DESIGN.md` and `design-full.md`, designs from the look the app has.*
- **The accessibility baseline in `docs/design.md` holds**: AA contrast,
  44px touch targets, visible focus, reduced motion, and meaning never carried
  by colour alone.

## htmx

- **htmx 4, not htmx 2.** The vendored `htmx.min.js` is 4.0.1: inheritance
  is explicit (`hx-target:inherited`), `hx-disable` disables elements during
  a request (htmx 2's `hx-disabled-elt`), events are colon-named
  (`htmx:after:swap`), and every status but 204/304 swaps. The
  `htmx-guidance` skill is the reference; `internal/web/htmx_test.go`
  rejects htmx 2's names in CI. *Protects: markup that silently does
  nothing under the version we ship.*
- **Pages are boosted; a targeted fragment only keeps your place.** Links
  and forms ride the `hx-boost` on `<body>`, and handlers answer the same
  way for htmx and a plain browser: redirect after a write, re-render the
  page with 422 on a rejection. A form swaps a fragment of its own
  (`httpx.IsPartial`, through `web.Answer`) only when the boosted jump to
  the top would lose the user's place, such as a row deep in a list. A
  boosted request is answered as a plain browser is. See
  [ADR 0009](../adr/0009-boosted-pages-with-fragments-only-to-keep-your-place.md).
  *Protects: one way to answer a request, and fragment code only where it
  pays.*
- **Every htmx request has a no-JS path.** A form keeps `method` and
  `action`, which `internal/web/htmx_test.go` checks. *Protects: the app
  works before htmx loads and when it fails.*
- **Validation errors come back with 422 and what was typed**, as the page
  or as the form's fragment. *Protects: input is never lost, and tests can
  tell failure from success.*
- **A write can't be submitted twice.** `hx-disable` on `<body>` disables a
  form's buttons while its request is in flight; a form that opts out of
  the boost keeps the same. *Protects: no duplicate writes.*
- **A slow request shows the shared busy state**, not an `hx-indicator` of
  its own: `Document`'s busy bar and the pressed button, after 300 ms
  ([Busy](../design.md#busy)). Work that calls the model runs as a Run and
  shows its Trace instead. *Protects: the user knows something is
  happening, the same way on every page.*
- **Use a shipped extension before writing JS.** Streaming, preloading and
  similar behaviour come from htmx's own extensions (`hx-sse.js` for SSE),
  vendored next to `htmx.min.js`; hand-written script is for what htmx can't
  do ([Script](#script)). *Protects: one way to talk to the
  server, and less hand-rolled code to maintain.*

## Script

- **Script lives in a `.js` file beside the templates that use it, never in
  a template.** A feature's is in its package, named after its `.templ` file
  (`planning/web_plan_grid.js`): `internal/scripts.go` embeds every
  `web_*.js`. What features share is in `internal/web/static/app.js`:
  `whenParsed`, the sheets, a select that disables a field, the busy button,
  the page's `lang` and the Notices. `Document` loads every file on every
  page, blocking, `app.js` first after htmx (ADR 0002);
  `internal/app/static_test.go` fails CI on a feature's file no page loads.
  The files share one global scope, so a file's own names go in a block. A
  template has no inline `<script>` body and no `hx-on` attribute, and Go
  code holds no JavaScript: the only `<script>` elements load a file by
  `src`. An `hx-trigger` filter, one expression in `[…]`, is the one
  exception, as htmx evaluates it before the request: no statement, no
  handler. `internal/web/script_test.go` fails CI on either in a `.templ`
  file. Biome lints and formats every `.js` file but the vendored ones with
  its recommended rules in `mise run guardrails`; `biome check --write`
  fixes the format. *Protects: script that is linted, formatted, found
  beside its markup and edited with the editor's JavaScript support.*
- **One element's behaviour is a custom element; the page's is a listener
  delegated on `document`.** A custom element is named `d-…`, starts what it
  needs (an observer, a timer, a listener) in `connectedCallback` and stops
  it in `disconnectedCallback`, so a boosted swap that removes it stops it.
  One that reads its children starts through `whenParsed`, as on a full page
  load it upgrades before they are parsed. A listener delegated on
  `document`, added once as its file loads, acts on the elements a `data-`
  attribute or an existing class marks, so it works across boosted swaps
  without running again. A sheet stays a `<dialog class="sheet">`: Safari
  has no customized built-ins (`is=`). *Protects: nothing left running for a
  page that's gone, and nothing added twice.*
- **Server values reach script as `data-` attributes** on the element
  concerned: a translated string, an event name, an element id. *Protects:
  templates that stay markup, and script that stays script.*

## Files

- **A feature's file holds one tier, named by its prefix**: `web_`,
  `service` or `store`, as ADR-0006 states. `internal/web/tiers_test.go`
  enforces the prefixes, that only a `web_` file imports `internal/web` or
  `internal/httpx`, that only a `store` file calls the database, and that a
  `store` file's exported functions are reads, with the unexported functions
  they call: a write another feature may
  call lives in a `service` file, beside the rules it must hold. The flow
  runs handlers to Service to store, never back: a `store` file calls no
  function its package declares in a `service` or `web_` file, so it loads
  and leaves what to make of it to the Service. *Protects: SQL or a page link
  landing in the wrong tier shows in the file name and fails CI, and a store
  stays the bottom of its feature.*
- **A file is named for the main concept it holds**, after its tier
  prefix. *Protects: the file a concept lives in is found by its name.*

## Features

ADR-0006's feature order and each table's owner are held by
`internal/web/order_test.go` and `internal/web/owners_test.go` in CI. Review
holds what a parser would check badly:

- **A page shows another feature's view as a whole section**, the one that
  feature exports taking its read model, not assembled from that feature's
  parts. Besides its sections it takes only that feature's read-model types
  and addresses: URL functions, the htmx events its views reload on, the ids
  of sheets on its pages. A fieldset is a section of a form when it is
  exported with its parser and its problem messages: the form takes its
  type, posted, refused and shown whole (`ingredients.NutritionForm`,
  `profile.MealOutForm`). *Protects: the feature that owns what a view shows
  owns the view, and every page showing it shows the same.*
- **A URL into a feature above is an unexported constant whose comment
  names the feature that serves it**, and a Seam-1 test follows it and
  checks the page it reaches answers. *Protects: an untyped link up the
  order still breaks a test, not a User, when its route moves.*
- **An upward read is a function type its consumer declares beside its
  constructor**, with a comment naming the feature that provides it, wired
  in `app`. A third such read is a change to ADR-0006. *Protects: the links
  up the order stay few and are found where the consumer is built.*

## Names

These hold for type, function, method, field, parameter and result names,
test names included. Locals and receivers keep Go's short names.
`internal/web/glossary_test.go` enforces their mechanical part in CI:
`TestNamesAvoidWhatTheGlossaryAvoids` fails a name that uses a word
`GLOSSARY.md` avoids, and `TestIDsSayWhose` fails an integer field,
parameter or result named just a glossary term. Code review checks the rest:
`mise run names` lists every name the diff adds, or whose behaviour it changes,
and the review says what each reads as without its doc comment.

- **A name says what the thing is or returns, as a glossary noun.** It
  fails as an adjective with no noun (`AssumedRow`, `Kept`), as a name that
  only repeats its receiver (`Plan.Planned`), as a term without its owner
  (`Verdict` for the Plan Verdict), as a name that says something false
  (`Plan.Replace`, which replaces nothing), or as a word the code uses for
  something else (`At` for a `Slot`, where `At` is a time). A field may take
  its noun from the type that holds it: `DaySlots.First` is the first Slot.
  A middleware is named for the state it guarantees the request is in
  (`LanguageChosen`, `SignedIn`, `UpToNow`), which is not an
  adjective with no noun.
  *Protects: code reads in the model's words, without its doc comment.*
- **A function that acts is a verb and what it acts on**: `loadDiscardedLots`,
  never `loadDiscarded`, even in a package or on a receiver that hints at the
  rest. One that does a second thing says so, or leaves it to its caller. A bool
  result or field is a claim about a named thing: `deliveryDue`, not `due`.
  *Protects: a call site says what happens to what.*
- **A name that holds an id says whose**: `PortionID`, never `Portion` for
  an `int64`, nor a bare `id` only the comment explains
  (`KitchenLedger.IngredientHeldAtWrite(now, id)` takes an `ingredientID`). A bare
  `id` stays where the function and its receiver already say whose it is.
  *Protects: an id is never read as the thing it points at.*
- **A concept the code names has a glossary term, or a Go name built from
  the glossary's phrases.** A domain concept gets a term in `GLOSSARY.md`;
  machinery (the beat, `agent.Brief`, the floating Notice) gets a name built
  from the phrases the glossary uses. *Protects: no concept has a name only
  the code knows.*

## Types

- **A closed set of values is its own type with named constants**, as
  `domain.SlotKind`, `domain.StorageLocation` and `domain.Unit` are: a
  status, a kind, a reason. Code compares and maps the constants, never the
  string literals. *Protects: a typo fails to compile, and finding every
  use of one value is one search.*

## Comments

These hold for every hand-written language; the last two are for Go and templ.

- **A comment says what the code can't show**: a why, a contract, a trap or a
  limit. A *why* is a reason or constraint; a *contract* is what a caller can't
  see from the signature ("0 when none is", what it locks, what an error leaves
  unwritten); a *trap* is what looks wrong and is deliberate; a *limit* is a
  `shortcut:`. Everything else goes uncommented, exported names and types too:
  `// Role is who said a Message.` over `type Role string` says nothing new. A
  package comment stays, as what the package owns. Where only a comment makes a
  name clear, rename it ([Names](#names)). *Protects: a comment that is there
  is worth reading.*
- **A comment is about the code under it, as it is now.** Who calls it, the
  issue that brought it and what it replaced are found by search and
  `git blame`. Two pointers elsewhere stay: the feature named at a link up the
  order ([Features](#features)), and the ADR behind something surprising.
  *Protects: a comment goes stale only when its own code changes.*
- **A test's comment explains its scenario**: the worked example, or why its
  numbers are what they are. What is checked is the test's name. *Protects: a
  test's claim is written once.*
- **A comment is three lines at most**, unless it is a contract that can't be
  split. Design reasoning goes in an ADR, and how a page behaves in
  [`docs/design.md`](../design.md). *Protects: reasoning is found where
  decisions are kept.*
- **Go comments fill each line** up to the width `TestCommentsWrap` enforces,
  in `scripts/wrap`: it fails a line that stops while the next one's first
  word would still fit, and `mise run format` fills it. Its lone-word rule: when
  a last line would hold one word, the line before gives it one, as `mise run
  format` does, or reword. A list, indented code and a paragraph ended by a bare `//` stop where they
  like. *Protects: comments that read as prose, without lines that stop
  early.*
- **A comment writes a parameter, named result or receiver as `name`**, in
  backticks, with a field or method on it inside them (`p.Slots`): in a doc
  comment or one in the body, a closure's and a type parameter's too. Types,
  functions, fields and glossary terms stay plain, as does a name used as the
  word it is ("from that Slot on"). `TestCommentNames`, in `scripts/wrap`,
  fails on a bare one that isn't a word. *Protects: a name that is also a word
  (`from`, `at`, `now`, `held`) reads as the name, not as part of the
  sentence.*

## Tests

- **A test helper's lookup fails with `t.Fatalf` naming what is missing**,
  never by indexing with an unchecked `strings.Index` result. *Protects: a
  changed page fails the test that reads it, instead of panicking it.*
