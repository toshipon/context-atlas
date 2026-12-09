---
id: adr-0063
date: 2026-11-29
---

# ADR 0063: Impact through what a thing implements and the package it is in, said by kind

- Status: proposed. The output of `atlas impact` (and of the `impact` tool) changes, and the
  recorded outputs of the command line with it (ADR 0010). No core principle of
  `docs/architecture.md` changes: impact still never reads "nothing depends on it" from
  "nobody looked" (ADR 0007).
- Date: 2026-11-29
- Builds on: ADR 0007, ADR 0010, ADR 0055, ADR 0057.

## Context

On 2026-11-29 five personas used Context Atlas on real projects. Two read `atlas impact`:

- `atlas impact resource:infra/aws_ecs_service.api` on the AWS fixture did not list
  `component:orders-api`. The index records `resource:infra/aws_ecs_service.api implements
component:orders-api`; impact walks only the edges that point at the target, and this one
  leaves it.
- `atlas impact file:internal/wiki/architecture.go` on this repository listed decision records
  and documents only. A file is `part_of` its package (`dir:internal/wiki`) and what imports
  it imports the package (`file:internal/cli/wiki.go code:imports dir:internal/wiki`), so no
  importer and no test was reached.
- Both read a flat list of a hundred lines, nearest first, with the limits and the gaps at the
  end and no word on what to do about them. One asked for text to paste into a review.

## Decisions

1. **A change to a thing is a change to what it implements and to the package it is in.**
   Before the walk, impact adds to its seeds, one step and no further, what the target
   `implements` and, when the target is part of a package of code (`code:directory` or
   `code:package`), that package. They are dependents at distance 1, reached through the edge
   that leaves the target. The walk goes on from them as it does from the target, against the
   direction of the edges.
2. **Of the package, only its tests are listed among its own files.** A file of the package
   that is not a test is not affected by a change to another file of it; it is left out, with
   what only it leads to. A test is a file named as tests are named (`_test.go`, `.test.ts`,
   `.spec.ts`, `test_*.py`, `_test.py`, …) or under a directory `test`, `tests` or
   `__tests__`; the table is in `internal/query/impact.go`.
3. **The answer is said by kind.** Each dependent is one of `code` (code and configuration),
   `test` or `document`, and the conflicts of the walk are listed apart. A record of a core type
   is a `document` when it is a decision, a requirement, an issue, a risk, a capability or a
   constraint, and `code` otherwise (a component is code wherever it is written down). A record
   of no core type (a file, a section) is a `test` or a `document` by its path, and `code`
   otherwise. The JSON gains `groups` (the identifiers of each kind) and `counts`;
   `dependents` stays as it was, nearest first. The text begins with one sentence of the
   counts, and says "no test is recorded" when none is, then lists each kind under its heading.
   It is written to be pasted.
4. **Each reason the answer is incomplete says how to resolve it.** The JSON gains
   `incomplete`: one entry per reason (`limit`, `gap`, `not_analysed`), each with what to run:
   a larger `--depth` or `--max-entities` for a limit, `atlas inspect <id>` for a gap,
   `atlas inspect` on the entities whose analysis records an unknown. The text says the same
   under "Incomplete because".

## Consequences

- The recorded outputs of `impact` in `testdata/parity/cli/` are written again
  (`-accept`); every difference is one of the four decisions.
- An answer for a file of code is larger: its package, the files that import the package and
  their tests. The limits of ADR 0007 still apply and say when they cut.
- `internal/query/query_test.go` and `internal/cli` hold each decision to a test that fails
  without it.
