# Model providers and offline mode

Only `atlas summarize`, `atlas ask` and `atlas serve` ask a model, and only what a source with
`"agentExtraction": true` holds is sent (ADR 0027, 0048). Every provider below but `fake`
sends what it is given off this machine and is asked only by a command given
`--allow-network`. Every value comes from the environment of whoever runs the command, never from
`.atlas/config.json`. The keys below are placeholders.

## Forbid everything: `ATLAS_OFFLINE=1`

```sh
export ATLAS_OFFLINE=1
atlas doctor          # ok  offline  ATLAS_OFFLINE=1: no command connects to a service ...
atlas index --allow-network   # error: Offline (ATLAS_OFFLINE=1): nothing is sent ...
```

While it is set, `--allow-network` is refused by every command and no provider is built but
`fake`, including a program that `ATLAS_MODEL_LOCAL=1` calls local (ADR 0071).

## Azure OpenAI

```sh
export ATLAS_MODEL_PROVIDER=azure-openai
export AZURE_OPENAI_ENDPOINT=https://<resource>.openai.azure.com
export AZURE_OPENAI_API_KEY=<key>
export ATLAS_AZURE_OPENAI_DEPLOYMENT=<deployment>
# optional, default 2024-10-21
export ATLAS_AZURE_OPENAI_API_VERSION=2024-10-21

atlas summarize --dry-run          # the files and lines that would be sent
atlas summarize --allow-network
atlas ask "where are orders sent?" --allow-network
```

The request is a POST to
`<endpoint>/openai/deployments/<deployment>/chat/completions?api-version=<version>` with the key
in the `api-key` header. The provider is recorded as `azure-openai:<deployment>`.

## OpenAI, or a service that speaks its API

```sh
export ATLAS_MODEL_PROVIDER=openai
export OPENAI_API_KEY=<key>
export ATLAS_OPENAI_MODEL=<model>
# optional: another service with the same API, https or this machine
export ATLAS_OPENAI_URL=https://<host>/v1
```

The request is a POST to `<ATLAS_OPENAI_URL>/chat/completions` with the key as a bearer token.

## The others

| Provider    | What it needs                                                                                         |
| ----------- | ----------------------------------------------------------------------------------------------------- |
| `command`   | A program of this machine, `--command "<program>"` or `ATLAS_MODEL_COMMAND`; without one, `claude -p` |
| `anthropic` | `ANTHROPIC_API_KEY`; `ATLAS_MODEL` and `ATLAS_ANTHROPIC_URL` are optional                             |
| `fake`      | Nothing. It asks no model, for trying the commands                                                    |

`ATLAS_MODEL_LOCAL=1` with `ATLAS_MODEL_PROVIDER=command` is your word that the program sends
nothing off this machine; `ask`, `serve` and `summarize` then send to it without
`--allow-network`. atlas does not check that word, and `atlas doctor` warns about it.
