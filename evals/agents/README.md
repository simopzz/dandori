# The agent eval

Replays failures coding agents really had on this repo, with headless Claude Code, and scores them: whether a change to `AGENTS.md`, `docs/agents/`, a skill, a hook or an agent definition helps is judged by numbers. It is not the planning eval (`docs/agents/eval.md`), which scores the app's planner.

```sh
cd evals/agents
./run.py run 'names-*' -n 3                    # the tooling as it is here, uncommitted edits included
./run.py run --tooling main --label before     # the tooling of a git ref
./run.py compare ~/.cache/dandori-agent-evals/*-before ~/.cache/dandori-agent-evals/*-after
./run.py rescore <results dir>                 # after changing a check, without running the agent again
```

It runs on the Claude subscription, never `.env`'s API key, and starts no trial once the 5-hour window is `--max-usage` full (default 0.9). `-j` trials run at once, each niced and held to 3 cores.

## A case

One TOML file in `cases/`:

- `failure`, `seen`: what went wrong, and in how many sessions.
- `split`: `dev` cases are for iterating on. `held-out` ones test the same failure on another task: look at their score, never tune to them, or the gain is only on paper. `tool` cases test a hook or a task by itself, with no agent.
- `base`: the commit the sandbox starts from, default `BASE` in `run.py`. The tooling under test is laid over it. `work` and `branch` put one more commit on a branch of its own.
- `prompt`: what the user says; a list is a conversation. `setup` is bash run in the sandbox first, `background` a process left running, `gh.issue-<n>` an issue `gh` can read, `browser = true` a stand-in for the browser server. `@PORT@` is a free port.
- `checks`: bash, each passing on exit 0, in the sandbox as the agent left it. `$START` is the commit it started from, and `$IO` holds `diff.patch`, `commands.txt`, `tools.jsonl`, `final.txt`, `messages.txt`, `transcript.jsonl` and `gh.jsonl`.
- `judge`: criteria Sonnet grades from `judge_reads`. Prefer a check: the judge is for what no command can tell.

A trial's score is the share of its checks that pass. Before trusting a new case, read a failed trial's `final.txt`: a wrong fixture looks like a wrong agent.

## The sandbox

`bwrap` puts a clone at the main checkout's own path, with the owner's real Claude Code setup (`~/.claude`: plugins, skills, settings; and a copy of the project's memory) and a bare `origin` to push to. The home directory is otherwise hidden: no `.env`, SSH key, `gh` login, sibling checkout or past transcript. `gh` is a stand-in (`gh` here) that logs calls. The test database is the machine's real, disposable one. A `system-prompt.md` here, if there is one, is appended to the system prompt.

Results hold private memory and transcripts, so they stay in `~/.cache/dandori-agent-evals`; this repository is public, so a case never quotes a session.
