# Boosted pages, with fragments only to keep your place

Every link and form rides an `hx-boost` on `<body>`: htmx fetches the page and swaps the body, so the handlers answer htmx and a plain browser the same way (redirect after a write, the page re-rendered with 422 on a rejection) and none of them branch on `HX-Request`, but for "Leave the demo": htmx can't follow a redirect to another site, so it is sent there with `HX-Redirect`. A boosted swap scrolls to the top, which is right for moving between pages and wrong for acting on one row of a long list. Only there, such as a Stock item halfway down the Stock page, does a form swap a fragment of its own, so the user keeps their place and sees an error beside the row it is about.

## Considered Options

- **A fragment per form** (how the Profile form started): each form needs a fragment template, an `HX-Request` branch in its handler and a test for each path, mostly to show what a full page would have shown.
- **Plain full-page loads**: no htmx code at all, but every write reloads the page and loses the user's place in a list.

## Consequences

- Whether htmx wants a fragment is one rule, `httpx.IsPartial`, which `web.Answer` applies: htmx sent the request, and not as a boosted one swapping the whole body (`HX-Request-Type: full`, which htmx 4 also sends for an `hx-select`). A boosted request gets what a plain browser does, so a form posting to a handler that also answers a sheet's fragment can't swap that fragment in for the whole page.
- A rejection (422) keeps the address of the page the form was on (`hx-status:422="push:false"`), since a form's action may answer only a POST: pushing it would make reload and Back fail.
- htmx's settling is off (`defaultSettleDelay:0`). Settling briefly gives a swapped-in element the attributes of the old one with the same id, so a script in the new page, such as the one reopening a rejected add form's sheet, would see the old page.
- A morph leaves `open` as the User left it (`morphIgnore`): the server renders every fold and sheet closed, so a morph would otherwise close one the User opened.
- A boosted swap unloads nothing, and re-runs no script: it lives in `.js` files (ADR 0002), which the head loads once. Behaviour across the page is a listener delegated on `document`, which works across swaps as it is. Anything long-lived on one element stops when a swap removes it: the live Trace's stream comes from an htmx extension that cleans up then, and the rest from a custom element, which stops in its `disconnectedCallback`.
- Each of the Profile's sections swaps itself (`web.SectionBody`), though the page is short: each is saved on its own, and a boosted swap would render the page again, losing what the User has typed in the sections they haven't saved.
