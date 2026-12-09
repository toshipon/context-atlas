---
id: adr-0072
date: 2026-11-29
---

# ADR 0072: A sheet of what would be sent, and the evidence of a build

- Status: accepted. The owner asked for it after the interviews of 2026-11-29. No core principle of `docs/architecture.md` changes.
- Date: 2026-11-29
- Builds on: ADR 0027, ADR 0048, ADR 0071.

## Context

The reviewers among the personas of 2026-11-29 approve a tool by a document: what leaves the
machine, to where, when, and how it is stopped. `atlas summarize --dry-run` listed the files and
lines, but not where they would go or when the plan was made, and only as lines of a terminal.
`atlas ask` had no dry run at all. Nothing said, on one page, what every command sends, and
nothing wrote the bill of materials and the checksums a reviewer asks of a binary.

## Decisions

1. **A dry run says where to and when.** `atlas summarize --dry-run` prints `Sent to:` (the
   destination of the provider: the scheme and host of its address, or the program of this
   machine) and `Planned at:`, and its JSON holds `destination` and `plannedAt`.
2. **`atlas ask <question> --dry-run`** works out the excerpts a question would send, by the same
   retrieval as a real question, and asks nothing; it prints them with the same two lines. A
   provider that reaches the network needs no `--allow-network` for it, as `summarize --dry-run`
   needs none.
3. **`--report <file>` writes the sheet**, for either dry run and only for a dry run: Markdown
   with the command, when it was planned, the provider and its destination, the sources whose
   text may be sent, every file with its ranges of lines merged, what is not sent because its
   source did not opt in, and how to stop it. It is in the language of the run. It holds no text
   of a source and no absolute path of the machine.
4. **`docs/security-summary.md`** is the page for a reviewer, in Japanese: what leaves the
   machine, when, to where and on what condition, each row named after its control in
   `docs/security.md`, how to stop each, and how to check a build.
5. **`scripts/release-evidence.ts`** writes, for the binaries it is given, the CycloneDX 1.5 SBOM
   of their Go modules (`go version -m`), that of the pnpm packages of the repository
   (`pnpm list`, those only for development `excluded`) and the SHA-256 of every file. It reads
   what is installed, reaches no network, signs nothing and publishes nothing.

## Consequences

- The usage of `summarize` and `ask` names `--dry-run [--report <file>]`; the recorded help was
  written again.
- The dry run of `ask` reads the index and the lines it would send, as a question does.
- `tests/release/evidence.test.ts` runs the script on the binary the tests build.
