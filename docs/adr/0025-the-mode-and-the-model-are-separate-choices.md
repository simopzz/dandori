# The mode and the model are separate choices

What the server is and who answers its Runs are set apart. The mode is production, dev mode (`DANDORI_DEV_NOW`, `internal/devmode`), which must never be deployed, or the public demo (`DANDORI_DEMO_KITCHENS`, `internal/demo`), which is. The model is `DANDORI_LLM`: `rules`, the rule-based model (`internal/agent/rulellm`), our own code working out a Run's answer from its prompt, or `claude`. "Demo" had come to name all three, and the demo got its made-up history by importing the dev mode. What the two modes share, the story, its cast and the fake Supabase Auth, is `internal/story`, below both.

The demo uses the rule-based model for now, because of cost and abuse: anyone can start a Run there without an invite, and each would be a paid Claude call. It is a decision about the demo, not part of what a demo is, so the pages ask two questions: `web.InDemo` for what is true of any demo (Start again, no Faro, no time taken since its clock stands still, one paste at a time), and `web.RulesAnswer` for what is true only while the rules answer (the lines saying a script stands in, no token counts, the fixed paste example).

## Considered Options

- **Claude in the demo**: it needs spending limits first, which nothing here has. Until then demo mode refuses `DANDORI_LLM=claude` and `ANTHROPIC_API_KEY`, so a mistake in its settings can't spend money.
- **One setting for both**, a mode implying its model: a local run asks either model in any mode but the demo, and the demo's choice may change.

## Consequences

- Only the demo sets `web.RulesAnswer`. A local run on the rules shows its pages as production does, so they can be worked on without paying for Claude.
- `rulellm` reads the prompts `planning` and `recipes` write and imports neither: a change to their wording can break it, and the demo's and the story's tests say so.
