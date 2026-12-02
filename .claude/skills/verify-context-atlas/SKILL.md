---
name: verify-context-atlas
description: Prove that Context Atlas works by building the atlas binary from this checkout and driving it the way a user does - the command line (init, index, update, search, inspect, context, quiz, status, doctor), the explorer opened from disk and served by `atlas serve` with its chat panel (fake provider, or `claude -p`), and `atlas mcp` - on copies of the synthetic fixtures, leaving transcripts, JSON and screenshots as evidence. Use before claiming a user-facing feature of Context Atlas works, when evaluating the project against its specification, or after changing the CLI, the pipeline, the explorer, serve or MCP.
---

# verify-context-atlas

Context Atlas has four surfaces, all from one Go binary: the `atlas` command line (primary), the
explorer page (`atlas explore` writes `.atlas/explorer.html`, opened from disk), `atlas serve`
(the same page on `127.0.0.1` with a chat panel that asks a model) and `atlas mcp` (a JSON-RPC
server on standard input and output). There is no database and no long-lived service except
`atlas serve`. Every helper below lives in `.claude/skills/verify-context-atlas/scripts/` and is
run from anywhere inside the repository. The features and their recipes are in
[`features/README.md`](features/README.md): read it before driving anything.

The static gates (`go test ./...`, `pnpm check`, `pnpm e2e`) are a different, narrower claim.
Since ADR 0056 the measures among them (M3, M4, M8, M12, M13, the Deep Dive) are taken on the index
the pipeline builds from each fixture's source, with what it still lacks listed in
`testdata/built-index-gaps.json`; most browser tests still draw the hand-written ground truth.
This skill drives the binary a user runs, end to end.

## Launch

```sh
S=.claude/skills/verify-context-atlas/scripts
$S/launch.sh [evidence-dir]          # builds atlas (CGO_ENABLED=0 -trimpath) into a new run
```

Ready means it printed `ready: <run>/bin/atlas built from <sha>`. It creates a scratch run
`$TMPDIR/verify-context-atlas-<stamp>-XXXX` (binary, copied projects, pid files), names the
evidence directory (default `<repo>/.verify-evidence/<stamp>`, git-ignored) and records the
current run in `$TMPDIR/verify-context-atlas.current`, which every other helper reads. Two runs
can exist side by side: each has its own binary and projects, and `atlas serve` takes port 0.
A helper always acts on the run named in that file; to drive an older run, export
`VERIFY_RUN=<its dir>` first.

Projects are copies of a fixture's `source/`, never the fixture itself:

```sh
P=$($S/project.sh synthetic-aws-project | tail -1)                     # atlas init + atlas index
P=$($S/project.sh synthetic-big-picture-project .claude/skills/verify-context-atlas/configs/big-picture.json | tail -1)
G=$($S/project.sh synthetic-aws-project --ground-truth | tail -1)      # the hand-written index instead
$S/allow-agent.sh "$P"                # lets the copy's text go to a model (ask/serve/summarize refuse otherwise); re-indexes
```

The explorer driver needs the repository's Node dependencies and Playwright's Chromium once:
`pnpm install --frozen-lockfile && pnpm exec playwright install chromium`.

`atlas serve` is the one process that lives on:

```sh
$S/serve.sh start fake   "$P" --provider fake      # no model; deterministic
$S/serve.sh start claude "$P" --allow-network      # claude -p, the default provider; sends the copy's text
$S/serve.sh stop fake
```

Ready means `ready: <name> at http://127.0.0.1:<port>/` - the address was printed and the page
answered 200. Send the text of synthetic fixtures only to `claude -p`.

## Doctor

```sh
$S/doctor.sh [project-dir]
```

Read-only. Says whether the binary was built from the current `HEAD` (`STALE` otherwise: launch
again), runs `atlas doctor` on the project (config, sources, index readable by its owner only, no
secret in it) and checks that every server this run started still answers on its port. Run it
first when anything looks wrong.

## Drive

| Helper                                                              | What it drives                                                                                                                                                                                                                                                  | Evidence                                          |
| ------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------- |
| `journey-aws.sh`                                                    | The MVP journey on the CLI: index from source, search, inspect, context, impact, explore, quiz + answer, a source change, `status --changes`, the update, the update compared with a full rebuild of a fresh copy, `status --verify`, the quiz after the change | `journey-aws.txt`, `aws-*.json`                   |
| `journey-failures.sh`                                               | Unreadable file, deleted file, unindexed change, a GitHub source without `--allow-network`, the runbook's injection attempt, conflicts in what the pipeline wrote                                                                                               | `journey-failures.txt`                            |
| `node $S/explorer.mjs file <project> <name> [entity] [question]`    | Explorer from disk: Overview, links to the property, search, Deep Dive, Context Bridge + clipboard, Learning (one answer), network requests                                                                                                                     | `<name>-*.png`, `<name>-report.json`, prompt text |
| `node $S/explorer.mjs served <url> <name> [question]`               | The chat panel of `atlas serve`: one question, the answer, its sources and badges, requests                                                                                                                                                                     | `<name>-chat-answer.txt/png`, report              |
| `node $S/explorer.mjs shots <project> <name> [route...]`            | Full-page screenshots, e.g. `'?lang=ja#/wiki/architecture'`                                                                                                                                                                                                     | `<name>-<route>.png`                              |
| `$S/mcp.sh <name> <project> '<tool> <json-args>'...`                | `atlas mcp`: initialize, tools/list, each call, and a call to a tool that does not exist                                                                                                                                                                        | `mcp-<name>.jsonl`                                |
| `python3 $S/measure-live.py <atlas> <project> <fixture-dir> [runs]` | M13 (curated queries), M4 (curated questions, by evidence locator) and M10 (timings) on the pipeline's index                                                                                                                                                    | JSON on stdout                                    |
| `$S/self.sh`                                                        | Context Atlas on its own repository (git adapter, `--ignore-fixtures`)                                                                                                                                                                                          | `self.txt`                                        |

A journey reports a failure; it is never loosened to pass. `explorer.mjs` exits 1 when a step
fails, and the Deep Dive step fails when the property's Deep Dive names no decision - which is
the case on the pipeline's index of the AWS fixture today (see `features/explorer.md`).

MCP tool arguments are those of `internal/cli/testdata/mcp-tools.json`: `inspect` and `impact`
take `entityId`, `context` takes `question` and `seedIds`.

## Evidence

Everything goes to `$VERIFY_EVIDENCE` (printed by `launch.sh`, also in `<run>/env`):
`run-info.txt` (commit, toolchain), one transcript per journey (`$ command`, output, `[exit n]`,
with the run directory written as `$RUN`), JSON documents, screenshots, `serve-<name>.log`,
`mcp-<name>.jsonl`. The standard of proof:

- Drive the user's path: `atlas` commands and the page, not Go functions or test helpers.
- Capture the action and the state it left: the update and the index it wrote, compared with a
  full rebuild; the answer and the learner's progress after it; the request list of the page.
- Check side effects, not only output: `.atlas/atlas-index.json` and `atlas-state.jsonl` after
  an update, the clipboard after "copy", the requests a page made.
- An update and a full rebuild differ in the time of each run (`*At` fields: records that did
  not change keep the time they were made). `journey-aws.sh` compares the bytes, then the bytes
  without those fields; the repository's tests compare bytes under a fixed clock.
- `--provider fake` calls no model: it quotes the excerpts and plants two sentences the check
  must drop. It proves the plumbing and the check, not answer quality. `claude -p` proves a real
  model answered; it sends the project's text to Anthropic.

## Cleanup

```sh
$S/cleanup.sh
```

Stops every server of the run by the pid it recorded (never by name), deletes the scratch run
and keeps `$VERIFY_EVIDENCE`. It refuses to delete a directory that is not a
`verify-context-atlas-*` run. Run it after every attempt, failed or not.

## Keeping it true

- When a command, an option, a `data-*` handle of the explorer or an MCP argument changes, run
  launch -> one feature -> cleanup on the default branch again; the Drive table breaks first.
- A new user-facing feature gets a file in `features/`; a removed one loses its file.
- A drive that fails for the harness's own reasons (a renamed selector or flag) is a bug of this
  skill: fix it in a pull request of its own, not around it in the task at hand.
