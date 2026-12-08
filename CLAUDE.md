# CLAUDE.md

This repo's instructions for every agent:

@AGENTS.md

## Claude Code

The `chrome-devtools` server's tools are `mcp__chrome-devtools__*`, deferred: load the ones you need with ToolSearch (`select:mcp__chrome-devtools__get_css_styles,...`). The server is in the user's own config (`claude mcp get chrome-devtools`): if the tools are missing, ask them to run `/mcp`. The `grafana` server's `mcp__grafana__*` are deferred too. If those are missing, the user hasn't approved `.mcp.json` yet: ask them to run `/mcp`, which also signs in to Grafana Cloud.
