# Integrations

How an agent gets context from Context Atlas. There are two ways, and they return the same
documents:

- **The command line.** Every command prints one JSON document with `--json`. An agent that can
  run a command needs nothing else.
- **A local MCP server.** `atlas mcp` serves the read path over standard input and output by the
  Model Context Protocol. It listens on no port, and every tool only reads.

| Agent       | Files                                                    |
| ----------- | -------------------------------------------------------- |
| Claude Code | [`claude-code/`](claude-code/README.md): a skill, MCP    |
| Codex       | [`codex/`](codex/README.md): an `AGENTS.md` section, MCP |

Nothing here is installed for you, and nothing is published. Copy what you want into the project
you work on.

## The tools

| Tool            | Command it mirrors | What it returns                                                              |
| --------------- | ------------------ | ---------------------------------------------------------------------------- |
| `search`        | `atlas search`     | Entities by name, ID, description, configuration path or claim               |
| `inspect`       | `atlas inspect`    | One entity: who asserted it, its evidence locators, its claims and its edges |
| `context`       | `atlas context`    | A bounded context for a question, with its gaps and where it was cut         |
| `impact`        | `atlas impact`     | What depends on an entity, and what makes that list incomplete               |
| `quiz_material` | none               | The confirmed, checkable records a question about the project may rest on    |
| `features`      | `atlas features`   | The features the documents name: entry points, parts, documents, components  |
| `decisions`     | `atlas decisions`  | The decision records newest first, their tags, and what replaced each        |
| `rules`         | `atlas rules`      | The rules of the decision records, each held to the value the index states   |

The data of a tool is the document its command prints with `--json`. `go test ./internal/cli`
compares them on the three fixtures.

## What an agent is given, and what it is not

- **Metadata and locators.** A result names records, their status and where the evidence is. It
  does not hold the text of your sources.
- **Text only on request, only where you allowed it.** `context` quotes the text behind the
  locators when it is called with `evidenceText: true` (`--evidence-text` on the command line),
  and only for a source whose entry in `.atlas/config.json` has `"agentAccess": true`. Everything
  else is listed as withheld.
- **Fenced.** Everything a result takes from a source stands between the lines `<<<ATLAS-DATA`
  and `ATLAS-DATA>>>`, as JSON that cannot close the block. What stands outside is written by
  Context Atlas and is the same for every request. This shows where text from a source ends up.
  It does not show what a model does with it; see `docs/security.md`.
- **No writes.** The server has no tool that changes the index, the project or anything else,
  and no way to register one. Indexing is a command a person runs.

Output an agent reads is a transmission: with a hosted model, what a tool returns has left the
machine. Names, descriptions and statements are short pieces of your sources.

## Before you start

```sh
atlas init     # once: writes .atlas/config.json
atlas index    # builds .atlas/atlas-index.json; run it again when the project changed
atlas doctor   # says what is missing
```

The server reads the configuration and the index anew for every call, so an index that is built
again is served at once. A tool called before `atlas index` says so.

## Explanations written by a local agent program

`summarize/run.sh` is one command that has a program on this machine, such as `claude -p`, write
the explanations of a project, and then writes its explorer again (ADR 0027):

```sh
integrations/summarize/run.sh <project directory> ja             # claude -p, in Japanese
integrations/summarize/run.sh <project directory> en "codex exec"
```

It runs `atlas index`, then `atlas summarize --provider command --dry-run`, which lists every
file and the lines of it that would be sent, and asks before it sends anything. Then it runs
`atlas summarize --provider command --allow-network` and `atlas explore`. Only sources with
`"agentExtraction": true` in `.atlas/config.json` are sent; the headings of their documents,
which the summary of a specification rests on, are recorded unless a source says
`"sections": false`. What was sent and
what came back is kept in `.atlas/summarize-log/`.
