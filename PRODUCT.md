# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

A few invited Users, each one person cooking for themselves, who want to eat structured, healthy meals without planning and cooking becoming a second job. Each User has their own Dandori and shares nothing with the others: their own kitchen, Recipes and Language (English or Italian).

They use it on a phone and on a desktop about equally, on every surface. It installs as a standalone PWA.

Today it is invite-only. A public sign-up, and with it a page meant for strangers, may come within the year, so the product's identity has to hold up for people who weren't invited.

## Product Purpose

Dandori (段取り, arranging a task so it runs smoothly) is a meal-planning co-pilot. It plans batch-cooked meals around one supermarket Delivery at a time (a Cycle, about ten days). It knows what is in the kitchen and when, tells the User what to do today, and adapts when the week doesn't go to plan.

Success is a User who eats to their Targets across a Cycle and only corrects what went otherwise, instead of tracking everything by hand.

## Positioning

- **Cook once, eat three times.** A dinner yields three Portions: one now, one for lunch two days later, one for the freezer.
- **Plan per Delivery.** Planning covers what one Delivery has to last, against what the kitchen will hold when it arrives.
- **What wasn't contradicted happened.** Dandori assumes the Plan went as planned at each Slot's time, and the User corrects only what went otherwise.
- **The agent proposes, the User approves.** The Plan changes only through a Plan Proposal the User approves, and every agent Run shows a live Trace of its steps.
- **Nothing is bought for you.** Dandori fills the cart but never checks out.

## Operating Context

- The Cycle loop: Today prompts planning three days before the next Delivery. The planner proposes a Plan (Prep Sessions, which Portion fills each Slot, the freezer split), which the User approves or rejects with a Planning Note. The User orders from the Grocery List, puts the Delivery away as Today directs, then follows Today's Slots each day: what to eat, when to start preparing, what to thaw tonight, and what was assumed.
- Deviations (a Meal Out, a skipped Slot, a swap, a Prep Session not prepared, a Portion thrown away) lead to a Plan Proposal that repairs the rest.
- Recipes are pasted and parsed by the agent into Recipe Drafts that the User checks. They lean toward low-care cooking: the oven or the Instant Pot does the work.
- The Profile holds Targets, Dietary Restrictions, appliances, Slot times, the Meal Out estimate and the Planning Brief.
- Sign-in is by magic link only.

## Capabilities and Constraints

- Stack: Go, templ and htmx 4, one plain stylesheet with no CSS build step (templ components already do the reuse, tokens and guardrails keep it consistent, and there is nothing to install or run), PostgreSQL with pgvector on Supabase, and Claude. Pages are boosted, and fragments are used only to keep the User's place (ADR-0009).
- Roadmap: M1, done, is one real Cycle on v2 (Ingredients, the Kitchen Ledger, Recipes, the Profile, planning, the Grocery List, the Plan over time, Deviations). M2 adds Cart Fill through a browser extension and the Kitchen Check. Weight Check-ins, Cooking Mode and searching Recipes by meaning come later (`vision.md`).
- Each installation has one content Language per User. A User's Language is fixed once their kitchen holds a food term (ADR-0015). Every page is translated into English and Italian.
- Targets are aimed at, not enforced: only hard rules (exclusions, allergies, appliances) stop a Plan (ADR-0018).
- Terminology is defined in `GLOSSARY.md` and appears in the UI as written there (Cycle, Slot, Portion, Plan Proposal, Prep Session, Run, Trace…).

## Brand Commitments

- The name **Dandori** and its meaning, 段取り: arranging a task so it runs smoothly.
- The glossary's domain terms appear in the UI as they are.
- Nothing else is binding. The README banner art (`assets/banner.png`), the current visual world (`docs/design.md`) and the current voice may all be replaced in a redesign.

## Evidence on Hand

- Product docs: `README.md`, `vision.md`, `GLOSSARY.md`, `docs/adr/`.
- Assets: `assets/banner.png`, and PWA icons in `internal/web/static/`.
- There are no testimonials, user counts, press or pricing. None may be invented.

## Product Principles

1. **Today answers "what now".** Lead with the next action, with the plan behind it one step away.
2. **Correct the exceptions; don't log the routine.** The User touches only what went otherwise.
3. **The agent is accountable.** Every change it proposes can be inspected before it is approved, and every Run can be traced.
4. **Show where a Plan lands without scolding.** A miss on a Target is something to weigh. Only a broken hard rule or a failure is an alarm.
5. **Domain words are the interface.** Use the glossary's terms consistently, so the screen and the model never disagree.

## Accessibility & Inclusion

- English and Italian at parity: text must fit both languages.
- Usable by screen reader and keyboard: the existing components carry `sr-only` words, accessible button names and modal focus handling, and future work keeps that standard.
- Touch targets of at least 44px.
