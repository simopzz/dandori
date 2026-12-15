# Runs stream every call to the model, under one token ceiling

Every call a Run makes to the model is streamed and may write up to 64k output tokens, whatever the Run's kind, and the model's thinking is asked for as a summary and shown on the Run page while it streams. A planning Run failed (#624) only because its first call spent 15.7k of its 16k tokens thinking and was cut off before it answered: the User waited two and a half minutes for nothing. Thinking counts toward `max_tokens` and the API bills only the tokens written, so a high ceiling costs nothing until it is used: it is a guard against a runaway, not a budget to tune.

The ceiling sits in the LLM adapter, one value for every Run kind, at 4× the largest first call seen so far and half of what Opus 5.5 allows. At about 9 ms a token a call that uses it runs near 10 minutes, past what a non-streamed request should hold open, so every request streams, with a 15-minute backstop under the Run's own cancellation. A call that still reaches the ceiling fails its Run, as before: past four times the worst case it means the model went wrong, not that it was short.

Thinking display defaults to `omitted`, which streams nothing while the model thinks, so a streamed call alone would still look stuck. With `summarized` the summary streams as it is written, at no extra cost: the Run page shows its latest paragraph in place on the model's side, as a note rather than a message, with how long the step has taken and when the model last wrote, and folds it into "Thought for …" once the turn ends. Each turn's whole summary is kept as one Trace Event, so a failed Run still shows where its tokens went. It is shown as the model wrote it, untranslated.

A failed Run logs at error severity when Dandori or the model went wrong, and a call past half its ceiling logs a warning; each has its own alert, since Tempo cannot back one.

## Considered options

- **A ceiling per Run kind, set in its Brief beside its effort.** A knob nobody tunes: unused tokens cost nothing, so a lower ceiling for one kind saves nothing.
- **Retrying a call that stopped at its ceiling**, the same or with a higher one. Doubles the cost of what is most likely a model looping, and starting low to raise later saves nothing either.
- **Continuing a cut-off answer.** Opus 5.5 refuses an assistant prefill, and a call cut off while thinking has no answer to continue.
- **Lower effort.** Fewer thinking tokens, and a worse Plan: the failure was the ceiling, not the effort.
- **A task budget** (`output_config.task_budget`, beta). Advisory and over a whole Run's loop, where the failure was one call's ceiling. Worth revisiting if a Run's total cost becomes the problem.
- **Streaming only above some ceiling.** Two paths, and even a 16k call held a silent connection open for two and a half minutes.
- **A timer alone on the Run page, or a prompt that has the planner call tools sooner.** A timer can't tell a stuck Run from a working one; splitting the planning into more turns risks the Plan and doesn't remove a long think.
