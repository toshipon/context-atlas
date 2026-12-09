---
id: adr-0142
date: 2026-11-30
---

# ADR 0142: An impact names the decisions about it first, in one line, and counts tests by directory

- Status: proposed. The owner asked for it (V4 of the interviews of 2026-11-30) and has not
  reviewed this record. The text of `atlas impact` changes, and the recorded outputs of the
  command line with it (ADR 0010); what `--json` and the `impact` tool return does not. No
  principle of `docs/architecture.md` changes.
- Date: 2026-11-30
- Builds on: ADR 0063 (impact), ADR 0066 (a proposal said with its standing), ADR 0084 and 0107
  (the text to paste), ADR 0096 (a quote marked as English).

## Context

On this repository `atlas impact internal/query --lang ja` printed, under what bears on the
change, the whole Decision section of ADR 0010 and ADR 0070 with their `**` and backquotes, cut
with "…", and not ADR 0063, which is about `internal/query/impact.go` (中村). ADR 0010 lists every
package; ADR 0070 reaches the target only through another record; ADR 0063 is proposed, and only
confirmed decisions were said. The 34 tests (74 on another target) were listed one a line (田中).

## Decisions

1. **The decisions that name it first.** A record is ranked by the share of its references that
   are to the target or to a part of it (`part_of`, transitively); the target, a part of it and a
   record read from a file that is a part of it come first. Decisions and the documents of the
   text are listed in that order; the JSON keeps the order of the walk.
2. **What is proposed, as proposed.** A decision record that is a proposal is said as "Proposed
   in “…”" (「提案」) beside "Decided in" (「決定」), so that a reader sees a proposal that names
   the change without taking it for a decision.
3. **Only what names it, without --full.** The text says at most three, and only those that name
   the target or a part of it; the rest are counted in "and N more decision records; --full lists them".
4. **A title and one line.** A decision is said by its title and the first sentence of what it
   decides, without the marks of Markdown and its leading number, cut at 160 UTF-16 code units at
   a word. In Japanese that sentence, as the source wrote it, is marked 原文（英語）「…」 when it is
   English.
5. **Tests by directory.** More than three tests are counted by the directory each is in, with the
   first three names, and "--full lists every test"; `--full` lists each as before.

## Consequences

- `internal/cli/cli_impact_decisions_test.go` fails without these decisions.
- 14 invocations of the recorded outputs of the code and research fixtures change (accepted with
  `-accept`): the decisions lose their marks, a proposal is said, and the documents of a
  directory start with what is in it.
