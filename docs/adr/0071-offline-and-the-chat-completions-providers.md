---
id: adr-0071
date: 2026-11-29
---

# ADR 0071: Offline, and the providers of the Chat Completions API

- Status: accepted. The owner asked for both after the interviews of 2026-11-29. Flagged for the owner: `AGENTS.md` said "Do not add another provider that calls a service"; this ADR adds two, on the owner's request, inside `internal/agenthttp` and through its one request, and the rule now reads that no provider is added outside that package. No core principle of `docs/architecture.md` changes.
- Date: 2026-11-29
- Builds on: ADR 0016, ADR 0027, ADR 0048, ADR 0052.

## Context

Two personas of the interviews of 2026-11-29 review what may leave a machine before a tool is
allowed in their company. They asked for a way to forbid every connection and every prompt to a
model that a command line cannot undo, and for a command that says which state a machine is in.
They also found that `ATLAS_MODEL_LOCAL=1` lets `ask` send to a program without
`--allow-network` on nothing but the word of whoever set it. One of them said that the only model
their company may use is Azure OpenAI, which atlas could not ask.

## Decisions

1. **`ATLAS_OFFLINE=1` forbids the network and every model.** It is read from the environment of
   whoever runs the command, as the model and the credentials are (ADR 0048), never from
   `.atlas/config.json`. While it is `1`:
   - a command given `--allow-network` ends with the code `offline` before it reads anything, so
     no remote source is asked and no provider that reaches the network is built. An index run
     refuses the network again itself, because the refresh of `atlas serve --refresh` (ADR 0073)
     runs it without passing through the command line;
   - no provider is built but the fake, which asks nothing: not `--provider command` with
     `ATLAS_MODEL_LOCAL=1` either, because that is a word atlas cannot check. `summarize`, `ask`
     and `serve` end with `offline`; `explore` and the rest of the read path work as before.
     Any other value is not offline. The variable is read only where something could leave the
     machine (a run given `--allow-network`, building a provider, `doctor`), so a run that sends
     nothing reads nothing of the environment, as before.
2. **`atlas doctor` says what may leave the machine.** Two checks follow `runtime`: `offline`
   says whether the run is offline and what that forbids, and `model` says which provider the
   environment names. When `ATLAS_MODEL_PROVIDER=command`, `ATLAS_MODEL_COMMAND` and
   `ATLAS_MODEL_LOCAL=1` are set, `model` is a warning: the program is sent to without
   `--allow-network` on a word atlas does not check. Variables are named; no value is shown but
   the name of a provider.
3. **`--provider openai` and `--provider azure-openai`.** Both ask the Chat Completions API with
   the prompt as one user message, and stream when a reader is waiting (ADR 0052).
   - `openai`: `OPENAI_API_KEY` (a bearer token), `ATLAS_OPENAI_MODEL`, and `ATLAS_OPENAI_URL`
     for a service that speaks the same API (default `https://api.openai.com/v1`; the request
     goes to `<address>/chat/completions`).
   - `azure-openai`: `AZURE_OPENAI_ENDPOINT`, `AZURE_OPENAI_API_KEY` (the `api-key` header),
     `ATLAS_AZURE_OPENAI_DEPLOYMENT`, and `ATLAS_AZURE_OPENAI_API_VERSION` (default
     `2024-10-21`); the request goes to
     `<endpoint>/openai/deployments/<deployment>/chat/completions?api-version=<version>`.
   - They live in `internal/agenthttp` and ask through its one request, `send`: a POST of JSON
     to https or to this machine, no redirect followed. `internal/archtest` fails on a file of
     the package that builds a request of its own.
   - They say they reach the network, so every check of the others holds: nothing is sent
     without `--allow-network`, only what a source with `"agentExtraction": true` holds is sent,
     and `summarize` writes every prompt and answer to `.atlas/summarize-log/`.
     `ATLAS_MODEL_PROVIDER` may name them. A failure names what is missing and repeats nothing
     the service said.

## Consequences

- `doctor` prints two more lines in every run; the recorded output of the reference was recorded
  again for them (`testdata/parity/cli/*.json`), and for the usage of `summarize`, `ask` and
  `serve`, which name the two providers.
- No test reaches a service: `internal/agenthttp/openai_test.go` and
  `internal/cli/cli_openai_test.go` ask a local server with made-up answers and keys.
- How to set each up is in `docs/model-providers.md`.
