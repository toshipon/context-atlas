---
id: adr-0143
date: 2026-11-30
---

# ADR 0143: What a run changed, one line of what is not connected, a free port and the build

- Status: proposed. The owner asked for it (V4 of the interviews of 2026-11-30) and has not
  reviewed this record. The text of `atlas projects list`, `atlas ask` and `atlas doctor`, the
  help and the recorded outputs of the command line change (ADR 0010). No principle of
  `docs/architecture.md` changes: nothing connects to a service, and only `internal/serve`
  listens.
- Date: 2026-11-30
- Builds on: ADR 0076 (what was not consulted), ADR 0077 and 0083 (the cards of a project),
  ADR 0108 (doctor and the build), ADR 0048 (questions).

## Context

The interviews of 2026-11-30 found: `projects list` said "949 records made or changed" of a first
index, which is the sum of three kinds and says nothing (田中, twice); every answer of `atlas ask`
ended with eight lines on GitHub, Jira, Confluence and Google Drive (田中, 小林); a model's answer
was shown with its backquotes, and began "Context は…" from the heading of a section; `atlas serve`
on a port in use only said to choose another (山本); there was no `atlas --version` (山本).

## Decisions

1. **The first index by kind, a later one by what it changed.** `atlas index` keeps in the state
   it leaves whether no index was there before (`first`) and how many records of the one that was
   there it did not write again (`removed`). The cards of a project add `first`, `added` (the
   records the run made), `removed` and `records` (entities, relationships, claims). `projects
list` says "the first index: 308 entities, 393 relationships, 248 claims" of a first run and
   "3 added, 5 changed, 1 removed" of a later one. `changed` keeps its meaning.
2. **What is not connected, in one line.** An answer says how to connect a kind of source only when
   the question names what it holds (a ticket, a pull request, a page, a drive: words in the table
   `consultable`); the others are named in one line, "Not connected: … (atlas doctor says how to
   connect them)". `--json` lists all of them, as before. `atlas doctor` gains the check
   `connectors`, which names them and the adapter of each.
3. **An answer as a terminal shows it.** The text of an answer drops backquotes; `--json` keeps the
   sentence as it was written. The prompt asks for the thing the lines are about as the subject of
   a sentence, never the heading of the section they stand under.
4. **A free port.** When the port is in use, `atlas serve` says the first free one of the next 20,
   and the command to use it. Only `internal/serve` listens, still in one function.
5. **The build asked for.** `atlas --version` prints the commit the program was built from and the
   SHA-256 of its file, which `doctor --verify-build` checks.

## Consequences

- `cli_projects_counts_test.go`, `cli_ask_help_test.go`, `cli_serve_port_test.go`,
  `cli_version_test.go` and `TestAnAnswerPromptAsksForTheThingAsTheSubject` fail without them.
- Every recorded run of doctor gains the line of `connectors`, and every help the line of
  `--version` (accepted with `-accept`).
- Not done here: linking `atlas init`, `index` and `status` to the code that registers them, as
  the features page was asked to. The code domain records no unexported name of a file, so a
  command's table entry (`var initCommand = command{…}`) cannot be read without a change to an
  extractor, which needs a record of its own.
