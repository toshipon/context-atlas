---
id: adr-0120
date: 2026-11-30
---

# ADR 0120: A line of what a package is for and the title of a decision record, said in Japanese

- Status: proposed. The owner asked for it (Z5 of the interviews of 2026-11-30) and has not
  reviewed this record. No principle of `docs/architecture.md` changes: what a model writes is an
  inference kept apart from the index, every sentence cites the lines it says again and passes
  `agent.VerifySentences`, and nothing is sent unless a run of `atlas summarize` names these kinds.
- Date: 2026-11-30
- Builds on: ADR 0027 (explanations), ADR 0034 (what a reader is shown), ADR 0065 and 0081 (what
  a package is for), ADR 0096 (a quote marked as English), ADR 0115 (every part).

## Context

The role of a package (`claim:dir:<path>/role`) quotes its package comment or its README, and the
title of a decision record is the line its file begins with. In this repository both are English.
The explorer shows them marked "原文（英語）" (ADR 0096), which is honest and leaves a reader of
Japanese with English to read: "読むのは結局英語" (中村, 2026-11-30). The explanations of
`atlas summarize` already say things in the reader's language from cited lines, and keep a
sentence only where its quote is in them.

## Decisions

1. **Two kinds of explanation.** `role` has for subject a directory of `query.Parts` and rests on
   the lines its claim of what it is for cites; `decision-title` has for subject a record of the
   core type `decision` (not a decision a section states, which extends it) and rests on the first
   line of its first evidence, its title. The prompt asks for exactly one sentence that says those
   lines again in the language of the run, nothing they do not say, with the phrase it rests on
   copied as the quote; a decision keeps its number. The check is the one every explanation passes:
   a Japanese sentence whose quote is the English phrase it says again is kept, one that adds a
   number or an identifier the line does not hold is not. A reader is shown the first sentence kept.

2. **Asked only when named.** A run of `atlas summarize` without `--kind` plans every kind it
   planned before and neither of these: they are a request per package and per decision record.
   `--kind role` and `--kind decision-title` ask for them, with the limits, the opt-in of the
   sources (`agentExtraction`) and `--allow-network` that every run needs. They are planned after
   the components, so a run short of its budget leaves them out first.

3. **Shown as generated, else the source as it is.** Where the explorer shows what a part is for
   (the card of the Overview) and the decision records of the page of a command, a sentence of
   these kinds in the language of the page that is not stale is shown with the mark of an
   inference and "（生成した要約・推測）", the source on hover; without one, the source is shown as
   before, marked as English.

4. **A run keeps what it did not ask for.** The file of explanations keeps, besides what a run
   wrote and what it asked again and could not write, what the last run wrote of a kind this run
   did not ask for: a run of the default kinds keeps the roles and the titles, a run of
   `--kind decision-title` the roles, a run of `--kind feature` the summary of the project. Before
   this record a run of one kind dropped the explanations of every other kind in its language; the
   opt-in kinds made that loss certain, and it was seen on this repository (a run of
   `decision-title` dropped the 33 roles the run before it kept).

## Consequences

- `internal/cli` (`TestARoleAndADecisionTitleAreSummarizedOnlyWhenAsked`) and
  `packages/explorer/test/commands.test.ts` hold the decisions to tests that fail without them.
- The command line still prints the role as the source says it; `atlas context` shows no
  generated text.
- The other places a title of a decision record is shown (the list of decisions, the Deep Dive)
  show the source; they can take the same sentence later.
