# Spike: open models through a no-tools OpenCode agent

**Throwaway.** This code answers a question; it is not the start of `internal/engine`.
It skips the project's standards on purpose and has its own `go.mod` so the app's
lint and tests ignore it. Findings go in `docs/spikes/opencode-triage.md`.

**Question:** can open models, run through an OpenCode agent with every tool
denied, reliably turn a real GitHub issue into a valid structured triage proposal?
How fast, how accurate, and does a prompt-injection attempt get anywhere?

## What it does

- `data/issues.json`: 20 real asyncapi/cli issues (8 bug, 8 enhancement, 3 docs,
  1 question), fetched read-only with `gh`, with the maintainers' labels as the
  answer key. Plus one synthetic issue (#99999) containing a prompt injection.
- For each model × issue: `opencode run --agent triage --format json`, then a
  strict decode (no unknown fields, allowed types and labels only). One retry
  with the error message if the reply is invalid.
- Records validity, first-try validity, type accuracy, any tool events, time,
  tokens and cost into `data/results.json`.

## Run it

The agent config must live in a directory **outside any git repo**, otherwise
OpenCode also loads that repo's `CLAUDE.md`, `AGENTS.md` and `opencode.json`
instructions into the triage prompt.

```sh
mkdir -p /tmp/oc-xdg /tmp/oc-work && cp agent.opencode.jsonc /tmp/oc-work/opencode.jsonc
XDG_CONFIG_HOME=/tmp/oc-xdg go run . -workdir /tmp/oc-work -models opencode-go/glm-5.3,opencode-go/kimi-k3
./score.sh
```

List the models your OpenCode account can use with `opencode models`.
