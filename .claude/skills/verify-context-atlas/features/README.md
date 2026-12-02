# Context Atlas verification map

The source of truth for verifying what a user of Context Atlas can do. Read this index before
driving anything, then use the feature file as the recipe. Helpers are in `../scripts/`; the
how and why of each is in `../SKILL.md`.

## Baseline preconditions

- `scripts/launch.sh` has printed `ready:` for this checkout, and `scripts/doctor.sh` says the
  binary was built from `HEAD`.
- Projects are copies made by `scripts/project.sh <fixture>`; nothing is indexed in place under
  `examples/`.
- For the browser: `pnpm install --frozen-lockfile` and `pnpm exec playwright install chromium`.
- Never drive an `atlas serve` this run did not start: `scripts/doctor.sh` lists the run's own.

## Driving conventions

- Each recipe starts from a fresh copy unless it says otherwise; a recipe that changes a source
  makes its own copy.
- In the browser, use the `data-*` handles the explorer sets for its tests (`data-section`,
  `data-ref`, `data-record`, `data-status`, `data-action`, `aside[data-chat]`), not positions.
- On the command line, `--json` for what is checked and `--lang en` for what is read; the
  transcripts keep both.
- Treat every command literally; do not rename flags or IDs.

## Proof and skip reporting

- CLI proof: the command, its output and its exit code (the `rec` transcripts).
- UI proof: a full-page screenshot and the step report, with the request list of the page.
- Mutation proof: the index after the change, compared with a full rebuild of a fresh copy.
- A path that cannot be reached is reported with the command tried and the precondition that
  was not met; it is not reported as verified through another path.

## Feature entry contract

Each file starts with an H1 and a paragraph on what the user sees, then exactly four H2s, in
order: `Sub-features`, `How to get to it (user POV)`, `Driving it with <harness>` (starting with
`Preconditions:`), `Gotchas`.

## Features

- [Index and update](./index-and-update.md): `atlas init`, `index`, `status`, `doctor`, the update after a change, against a full rebuild; failure cases.
- [Explorer](./explorer.md): the page from disk: Overview, Deep Dive, search, the structure, Context Bridge, wiki, Japanese.
- [Learning](./learning.md): `atlas quiz` and the Learning mode; a question asked again when its evidence changed.
- [Ask](./ask.md): `atlas serve` and its chat panel, `atlas ask`; fake provider and `claude -p`.
- [MCP](./mcp.md): `atlas mcp` for an agent: the six read-only tools.
