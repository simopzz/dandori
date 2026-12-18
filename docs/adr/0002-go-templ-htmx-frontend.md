# Go + templ + HTMX frontend, no SPA

The backend is Go and the UI is server-rendered with templ and HTMX, using SSE for the live agent trace. This keeps a single deployable binary and avoids a second toolchain; the app is installable as a PWA. What HTML, CSS and htmx can't do is plain JavaScript in hand-written files: each feature's sits beside its templates, in its package (ADR 0006), and what features share in `internal/web/static/app.js`. Every page loads them all, blocking, after htmx and `app.js` first: no framework, no build step and no Node. Behaviour on one element is a custom element named `d-…`, which starts in `connectedCallback` and stops in `disconnectedCallback`; behaviour across the page is a listener delegated on `document`. Templates hold no script, inline or in `hx-on` attributes, and pass what a behaviour needs as `data-` attributes. Biome, a single binary installed through mise, lints and formats them in `mise run guardrails`.

## Considered Options

- **A SPA** (SvelteKit/React/Next.js): unnecessary for an app each User uses alone, and a second toolchain.
- **Script inline in templates**, in `<script>` blocks and `hx-on` attributes, as the app's first twenty or so behaviours were: no syntax check, lint, format or editor support, so a typo showed only when a browser test or a User hit it.
- **Alpine.js**, often paired with htmx: htmx 4's `hx-alpine-compat` extension makes the pairing work, holding Alpine's init until after a swap and keeping its state across morphs and the history cache. But only about 3 of the 20 behaviours are the reactive state Alpine is good at; the rest measure layout, drive `<dialog>`s or listen to the whole page, which Alpine would only rename. Its ~15 KB, and the `unsafe-eval` it needs under a Content-Security-Policy, aren't worth that.
- **One `app.js` for every feature**, as it was at first: a feature's behaviour sat away from the markup it acts on.
- **Each page loading only the files it needs**: a script that arrives in a boosted swap runs again on each visit, adding its `document` listeners twice and making `customElements.define` throw. An ES module runs once per URL but is always deferred, which brings back the Plan grid's jump at first paint (below). All the script is about 6.4 KB gzipped, so there is little to save.

## Consequences

- Alpine is weighed again for Cooking Mode alone (Wake Lock, timers, steps), when it is specified: a reactive island is what Alpine fits.
- The script has no type check, which would need Node (JSDoc with `tsc`).
- A sheet stays a `<dialog class="sheet">` driven by delegated listeners, since Safari doesn't support customized built-ins (`is=`).
- The script loads blocking, not with `defer`: deferred, it ran after the first paint on a slow connection (Slow 4G, 4× CPU), which showed the Plan grid unfitted and scrolled to its first day, then jumped it into place. Blocking, a custom element on a full page load upgrades at its opening tag, before its children are parsed, so one that reads them waits for `DOMContentLoaded` while the document is loading (`whenParsed` in `app.js`); a boosted swap inserts whole fragments, so it starts at once.
