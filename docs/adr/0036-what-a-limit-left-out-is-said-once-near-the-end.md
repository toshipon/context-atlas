---
id: adr-0036
date: 2026-11-28
---

# ADR 0036: What a limit left for the next run is said once, near the end

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  moves what ADR 0029 (decision 3) put under the generated summary.
- Date: 2026-11-28
- Builds on: ADR 0029 (what could not be explained is kept and shown), ADR 0028 (the budget of
  summarize), ADR 0030 (how the system is built, right after the summary).

## Context

On the owner's project one run of `atlas summarize` reached its limit of 60 requests. The 22
explanations it left out were listed under the generated summary, one line each, and pushed down
how the system is built, which ADR 0030 put right after the summary.

## Decisions

1. **Under the summary only the head.** What could not be explained is said where the summary is
   only when it is the summary of the project or the explanation of the architecture: what a reader
   starts from is missing, and they should know it there.
2. **The rest is one line near the end**, in a section beside "about the index": how many
   explanations the limits of the run left for the next run, how many could not be written, and that
   running `atlas summarize` again writes the rest and uses what was written. The list is folded
   under it.
3. **`atlas summarize` says it too.** After its plan and at its end, it says how many explanations
   did not fit within the limits of this run and that running it again writes them; its JSON has
   `nextRun`. A run that writes some explanations writes the rest on the next run, since what it
   wrote is reused while its excerpts do not change (ADR 0027).
4. **The browser rubric checks it**: nothing a limit left out is listed between the summary and how
   the system is built.

## Measured

On the big-picture fixture, summarized with the fake and limited to 8 requests: at 3ec7be0 the 32
explanations left out were listed under the summary and the check fails; now none is, one line near
the end says 32, and `atlas summarize` ends with "次回に回しました：この実行の上限に収まらなかった
説明 32 件…".

## Open to revisit

1. The default limit stays 60 requests; a large project takes several runs, each reusing what the
   one before wrote.
