# Free models that could answer the demo's Runs

Research for [#682](https://github.com/simopzz/dandori/issues/682), on the map [#681](https://github.com/simopzz/dandori/issues/681). Every page cited was read on 2026-12-18. No account was made and no model was called, so nothing here says how good a Plan any of these models makes.

## Answer

Two free services fit on paper. Both allow few Runs a day, so either needs something to take over when its quota is spent or it fails.

1. **Cloudflare Workers AI on the Workers Free plan**, with Gemma 4 26B A4B or GLM-4.7-Flash. About 11 to 13 planning Runs a day, 5 or 6 if they run long (estimate). It can't bill: past the daily allowance, calls fail. Prompts are neither kept nor trained on. No card needed.
2. **OpenRouter's `z-ai/glm-5.3:free`**. A much larger model, with a 1M context. 50 requests a day, so about 12 planning Runs, 6 if long. A one-off purchase of $10 in credits raises that to 1,000 requests, about 250 Runs. Weaker on permanence: one US provider serves it, its uptime was 85% over the last day, and nothing promises the listing stays.

Possible, with a question to settle first:

3. **OVHcloud AI Endpoints without a key**. EU-hosted, nothing kept, no account and so nothing to bill, with large models. But 2 requests a minute for the whole server, and no page read says a public app may run on it.
4. **Z.ai's own GLM-4.7-Flash**. Priced free, and its terms allow apps with end users. Its limits are shown only after signing in.

**For pasted recipes alone**, Groq's free tier would also do. Its 8K tokens a minute rule out planning.

**None fits on the VPS itself**: it was provisioned for 2 GB of RAM or more, and the smallest Gemma 4 needs 2.8 GB for its weights alone.

Not usable: Gemini's free tier (its terms bar it for users in the EEA), GitHub Models (retired), Mistral, Cerebras, Hugging Face and Hetzner (no lasting free API), NVIDIA and SambaNova (not for production).

Before choosing 1 or 2 over the scripted planner, run the planning eval's kitchens, or the demo's, through them. Whether a smaller model keeps the hard rules within 6 checks and 3 submits is the open question, and no document answers it.

## What a Run needs

### Measured

| What | Size | From |
| :- | :- | :- |
| Input of a planning Run's first call | 13,638 tokens | production Run 12, [#624](https://github.com/simopzz/dandori/issues/624) |
| Output of that call | 8,360, 14,475 and 16,000 (cut off) tokens, of which 7,607, 11,180 and 15,737 thinking | Runs 11, 7 and 12, #624 |
| Calls in a planning Run | 4 and 8 | Runs 11 and 7, #624 |
| Output of a parse call | about 1,000 tokens | #624 |
| Planning system prompt | 7,220 bytes | `plannerSystem` |
| `check_plan` schema, compacted | 1,880 bytes | `draftPlanSchema` |
| `draft_recipe` and `submit_recipe` schema, compacted | 2,053 bytes | `submitRecipeSchema` |
| A whole draft Plan as JSON | 3,674 bytes for 7 days, 5,117 for 10 | the scripted planner's `draftPlan`, on a made-up prompt |

Token counts are Claude's, for real kitchens. Another model's tokenizer counts differently, and the demo's kitchen may be smaller.

### From the code

- **Tools.** Planning has three: `check_plan` (at most 6 calls), `submit_plan` (the third that breaks a hard rule fails the Run) and `draft_recipe`. Parsing has one, `submit_recipe`.
- **Schemas.** `check_plan` nests an array of objects in an array of objects (`prep_sessions[].portions[]`), with enums, `minItems` and numeric bounds. The Recipe schema nests `ingredients[].new`, with nullable numbers (`["number","null"]`). Neither sets `additionalProperties: false`, which strict modes ask for.
- **Strict schemas aren't required.** The tools check what they are given and return the problems for the model to fix, so plain tool calling is enough. Each bad call costs a turn, and for `check_plan` one of the 6.
- **Turns.** The shortest planning Run is three calls: check, submit, summary. The loop stops at 50.
- **Context.** Every call sends the whole conversation again, so input grows by each draft and its verdict.
- **Retries.** The loop retries 3 times, after 2, 4 and 8 s, or longer if the server names a wait. A limit that takes a minute to clear fails the Run unless the adapter passes that wait on.
- **Streaming.** ADR 0024 streams every call, so the Run page shows signs of life.
- **Language.** Plans and summaries are in English or Italian.
- **Visitors' text.** A pasted recipe is at most 20,000 characters.

### Estimates used below

- **A typical planning Run**: 4 calls, 64k input and 10k output tokens in all.
- **A long one**: 8 calls, 140k input and 20k output.
- **A parse Run**: 2 calls, 5.5k input and 2k output.

These extend the measured first calls by a guess at how the conversation grows. Cached input is counted at full price. A model that thinks more than Claude does at medium effort would lower every Runs-a-day figure.

## The shortlist

| | Cloudflare Workers AI | OpenRouter, GLM-5.3 free | OVHcloud, no key | Z.ai, GLM-4.7-Flash |
| :- | :- | :- | :- | :- |
| Context | 256,000 (Gemma 4), 131,072 (GLM) | 1,048,576 | 131K (gpt-oss-120b), 262K (Qwen3.5-397B) | not checked |
| Tool calls | yes | yes | yes | yes |
| Streaming | yes | yes | yes, with tools | not checked |
| Per minute | 300 requests | 20 requests | 2 requests per IP and model | behind a login |
| Per day | 10,000 Neurons | 50 requests, or 1,000 | none stated | behind a login |
| Planning Runs a day (estimate) | 11 to 13, long 5 to 6 | 12, long 6; or 250, long 125 | one at a time, at least 1.5 to 3.5 minutes each | unknown |
| Card | no | no, for 50 a day | no | unconfirmed |
| Can it bill? | not on the Free plan | not if only `:free` models are named | no account to bill | unconfirmed |
| Prompts | not kept, no training | provider: not kept, no training | not kept, no training | no training, some retention for abuse |
| Where | not stated; global network | US | EU | Singapore company |

### 1. Cloudflare Workers AI

- **Allowance.** [10,000 Neurons a day at no charge](https://developers.cloudflare.com/workers-ai/platform/pricing/), reset at 00:00 UTC. On Workers Free more isn't for sale. Past it, calls fail with [error 3036, HTTP 429](https://developers.cloudflare.com/workers-ai/platform/errors/).
- **Runs a day**, from that page's [Neurons per million tokens](https://developers.cloudflare.com/workers-ai/platform/pricing/):

  | Model | Input, output | Typical Run | Runs a day | Long Runs a day | Parses a day |
  | :- | :- | :- | :- | :- | :- |
  | `gemma-4-26b-a4b-it` | 9,091, 27,273 | 855 | 11 | 5 | 95 |
  | `glm-4.7-flash` | 5,500, 36,400 | 716 | 13 | 6 | 97 |
  | `gpt-oss-120b` | 31,818, 68,182 | 2,718 | 3 | 1 | 32 |
  | `nemotron-3-120b-a12b` | 45,455, 136,364 | 4,273 | 2 | 1 | 19 |

  The allowance is shared: each parse takes from the planning Runs.
- **Models.** [Gemma 4 26B](https://developers.cloudflare.com/workers-ai/models/gemma-4-26b-a4b-it/) and [GLM-4.7-Flash](https://developers.cloudflare.com/workers-ai/models/glm-4.7-flash/) both list function calling and reasoning. `qwen3-30b-a3b-fp8` is as cheap, but its [32,768 context](https://developers.cloudflare.com/workers-ai/models/qwen3-30b-a3b-fp8/) is tight for a long Run.
- **Tool-use scores**, as their makers report them: GLM-4.7-Flash 79.5 on [τ²-Bench](https://huggingface.co/zai-org/GLM-4.7-Flash), Gemma 4 26B 68.2% on [Tau2](https://huggingface.co/google/gemma-4-26B-A4B-it). The two setups may differ, so don't rank them by this.
- **Rate.** [300 requests a minute](https://developers.cloudflare.com/workers-ai/platform/limits/) for text generation.
- **Terms.** The [AI Platform terms](https://www.cloudflare.com/service-specific-terms-developer-platform/) speak of your "end users" and make you responsible for their use. Nothing read there bars a public app on the Free plan. The [Self-Serve agreement](https://www.cloudflare.com/terms/) lets Cloudflare end a free service at its discretion; a new version takes effect on 15 January 2027.
- **Prompts.** [Not retained after the request, not used for training](https://developers.cloudflare.com/workers-ai/platform/data-usage/), with exceptions for safety and the law. Nothing read promises EU processing.
- **Card.** "[No credit card required](https://www.cloudflare.com/plans/)", says the plans page, of Cloudflare in general.
- **Risks.**
  - Models leave the Free plan: [three did in July 2026](https://developers.cloudflare.com/changelog/post/2026-07-28-models-require-workers-paid/). That notice names the two recommended here as staying.
  - Calls can fail for lack of capacity ([error 3040](https://developers.cloudflare.com/workers-ai/platform/errors/)).
  - Users report quotas that stay blocked after the daily reset ([one thread](https://community.cloudflare.com/t/workers-ai-error-4006-persists-after-daily-neuron-reset-free-plan/977591)). Only its search summary could be read.
  - An account moved to Workers Paid, for this or anything else, is billed past the allowance. An account used only for the demo avoids that.

### 2. OpenRouter's free models

- **Limits.** [20 requests a minute, and 50 a day](https://openrouter.ai/docs/api/reference/limits), or 1,000 a day once the account has bought 10 credits ($10) in all. They count for the whole account.
- **Model.** [`z-ai/glm-5.3:free`](https://openrouter.ai/z-ai/glm-5.3:free) supports tools, structured outputs and streaming. The [endpoint listing](https://openrouter.ai/api/v1/models/z-ai/glm-5.3:free/endpoints) shows one provider, Decart, serving it in 4-bit (`fp4`), with 85% uptime over the last day.
- **Prompts.** OpenRouter's page data for that endpoint records no training, no retention and a US data centre. Its zero-retention flag is not marked verified. OpenRouter itself [keeps no prompts unless logging is turned on](https://openrouter.ai/terms), but categorises them in anonymised form.
- **Terms.** [OpenRouter's](https://openrouter.ai/terms) foresee you building it into your products for your customers, and forbid reselling API access. Each model's own terms apply too. [Decart's](https://cogito.decart.ai/legal/terms) could not be read.
- **Billing.** [A paid model in the fallback list is billed](https://openrouter.ai/docs/guides/routing/model-variants/free). Naming only `:free` models, on an account with no credits, leaves nothing to spend. If credits are bought, cap the key's spending.
- **The other free models** are worse choices for a public app:
  - NVIDIA's run under [trial terms](https://assets.ngc.nvidia.com/products/api-catalog/legal/NVIDIA%20API%20Trial%20Terms%20of%20Service.pdf) that exclude production, and [log prompts to improve its products](https://openrouter.ai/nvidia/nemotron-3-ultra-550b-a55b:free).
  - Gemma 4's are served by Google AI Studio, whose free tier is barred for EEA users (below). Whether that reaches through OpenRouter is unconfirmed.
  - `recursive/flint-v1.1:free` takes tools and was at 99.9% uptime, but its terms weren't checked.

### 3. OVHcloud AI Endpoints without a key

- **Limits.** [2 requests a minute, per IP and per model](https://docs.ovhcloud.com/en/guides/public-cloud/ai-machine-learning/ai-endpoints-capabilities). The server is one IP, so every visitor shares them. With calls paced 30 s apart, a 4-call Run takes at least 1.5 minutes and an 8-call one 3.5, and two Runs at once would have to queue.
- **Models.** The [catalogue](https://www.ovhcloud.com/en-gb/public-cloud/ai-endpoints/catalog/) lists gpt-oss-120b and Qwen3.5-397B-A17B with function calling. The [function calling guide](https://docs.ovhcloud.com/en/guides/public-cloud/ai-machine-learning/ai-endpoints-function-calling) shows a streamed tool call in "Anonymous Mode".
- **Prompts and place.** [Appendix 10 of the Public Cloud conditions](https://contract.eu.ovhapis.com/1.0/pdf/Conditions_particulieres_OVH_Stack-gb.pdf) (18 November 2026): models run in the EU, inputs aren't kept past the request or trained on.
- **Unsettled.** Those conditions are written for a Client with an account, and say use is invoiced. OVHcloud's [free API page](https://www.ovhcloud.com/en/public-cloud/free-ai-api/) describes anonymous use as "in the playground environment". Ask OVHcloud before building on it.
- **With a key it isn't free**: keys need [a project with a payment method](https://docs.ovhcloud.com/en/guides/public-cloud/ai-machine-learning/ai-endpoints-getting-started), and use is billed in arrears.

### 4. Z.ai's GLM-4.7-Flash

- **Price.** [Free for input and output](https://docs.z.ai/guides/overview/pricing), not marked as limited in time.
- **Terms.** [Updated 5 December 2026](https://docs.z.ai/legal-agreement/terms-of-use): they allow building applications for end users, and say API content isn't used for training, except for safety and abuse. Content may be kept for those reasons. The company is in Singapore.
- **Unconfirmed.** The [rate limits page](https://docs.z.ai/api-reference/rate-limit) redirects to a signed-in console. Third parties say one request at a time.

## What doesn't fit

| Candidate | Why |
| :- | :- |
| Google Gemini API, free tier | "[You may use only Paid Services when making API Clients available to users in the European Economic Area, Switzerland, or the United Kingdom](https://aistudio.google.com/docs/terms)" (effective 23 March 2026). The demo is open to them. |
| Groq | [8K tokens a minute](https://console.groq.com/docs/rate-limits) on gpt-oss-120b, gpt-oss-20b and Qwen 3.8 27B, below one planning call's 13.6k. The page calls these the Developer plan's base limits, so the free plan's are unconfirmed. Parses fit: at 200K tokens a day, about 26. Its [terms](https://console.groq.com/docs/legal/services-agreement) allow end users and bar training; [data sits in the US](https://console.groq.com/docs/your-data). |
| GitHub Models | [Retired on 30 July 2026](https://docs.github.com/en/github-models/use-github-models/prototyping-with-ai-models). |
| Mistral | [Free mode has no API usage](https://docs.mistral.ai/deployment/ai-studio/tier): calls fail with HTTP 402. |
| Cerebras | [$5 of credit that expires after 30 days](https://inference-docs.cerebras.ai/support/rate-limits), only after adding a payment method. |
| Hetzner Inference API | The [free experiment ended on 8 December 2026](https://docs.hetzner.com/general/company-and-policy/experiments/experiments-platform/). The product has [no free trial](https://www.hetzner.com/ai/inference-api/). |
| Hugging Face | [No monthly credits for free users](https://huggingface.co/docs/inference-providers/pricing). |
| SambaNova | [20 requests and 200,000 tokens a day](https://docs.sambanova.ai/docs/en/models/rate-limits), so 2 to 5 Runs, on preview models that "should not be used in production environments". |
| NVIDIA's API catalog | [Trial only, not in production](https://assets.ngc.nvidia.com/products/api-catalog/legal/NVIDIA%20API%20Trial%20Terms%20of%20Service.pdf). |
| Cohere trial key | [1,000 calls a month](https://docs.cohere.com/docs/rate-limits), about 8 Runs a day. Whether a trial key may serve a public app is unconfirmed. |
| Scaleway | Search results from its own site give 1,000,000 free tokens, then billing: about 13 Runs in all if given once. Its pages refused to load, so this is unconfirmed. |

### A model on the VPS

- **Memory.** `scripts/provision.sh` asks for the cheapest shared x86 server with at least 2 GB of RAM, which the app shares. The server's actual size wasn't checked. [Gemma 4 E2B in 4-bit](https://huggingface.co/ggml-org/gemma-4-E2B-it-GGUF/tree/main) is 2.8 GB, and [E4B](https://huggingface.co/ggml-org/gemma-4-E4B-it-GGUF/tree/main) 4.6 GB, before any context.
- **Quality.** The models that small are the weak ones: E2B scores 24.5% and E4B 42.2% on [Tau2](https://huggingface.co/google/gemma-4-26B-A4B-it), against 68.2% for the 26B.
- **Speed.** Not measured. At an assumed 40 tokens a second, reading a 13.6k prompt takes over 5 minutes, before writing anything.
- **Limits of the map.** A bigger server is a new monthly cost, and inference on this one would take CPU from real Users.

## What an adapter would take

One adapter covers the whole shortlist. All four speak OpenAI-style chat completions, so the base URL, key and model name change and the code doesn't. It would be a package beside `internal/agent/anthropic`, over `net/http`, with no new dependency. My estimate is 200 to 300 lines plus tests. It would have to:

- **Send** the system prompt as a message and the schemas as they are in `tools[].function.parameters`, and join the stable block and the prompt.
- **Return tool results** as `role: "tool"` messages. These carry no error flag, so a failed call has to say so in its text.
- **Read the stream**: assemble tool calls from their pieces, pass reasoning on as `SignThought` and the rest as `SignWritten`. The reasoning field's name differs between providers.
- **Map** `stop`, `tool_calls`, `length` and `content_filter` to the port's stop reasons, and the final usage to `agent.Usage`.
- **Set the output limit itself.** Claude's 64,000 is above what some of these models allow.
- **Tell a spent day from a busy minute.** Both can be HTTP 429. A busy minute is a `RetryableError` with the server's wait; a spent day must fail at once, or hand over.
- **Pace the calls**, for OVHcloud only: one at a time, 30 s apart.

`Effort`, `Cached` and the refusal fallback have no common equivalent, and can be dropped. The existing Anthropic adapter can't simply be pointed elsewhere: it asks for Anthropic's beta fallbacks, adaptive thinking and effort.

`runs.Config` takes one `LLM` for the process, and `recipes.DemoLLM` already stands in for it that way. Handing over to the scripted planner could be a small `LLM` that wraps two others. It would have to hand over before a Run's first answer, since the scripted planner reads the first prompt and plays fixed turns.

## Not confirmed

- How good a Plan any of these models makes, in either Language, and how many calls it takes.
- Whether Cloudflare's endpoint streams tool calls cleanly for the two models named. Its docs list both features, separately.
- Whether failed requests count toward OpenRouter's daily limit.
- The points marked unconfirmed above: Groq's free limits, Z.ai's limits, OVHcloud's view of a public app, Decart's, Cohere's and Scaleway's terms.
