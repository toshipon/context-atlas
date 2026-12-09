---
id: adr-0064
date: 2026-11-29
---

# ADR 0064: Questions about reasons and impact first, a set of ten to start, and an area to ask in

- Status: proposed. Implemented; the owner asked for it ("クイズを理由と影響中心に", W5 of the
  interviews of 2026-11-29) and has not reviewed this record. ADR 0012 is kept as it is: no question
  rests on a record that is unknown, inferred, proposed or disputed, but for what a comment says
  (ADR 0024). "What changes if ORD-57 goes through?" is not asked; decision 2 says why and what it
  needs from the owner.
- Changed by: ADR 0086 (which templates there are, what they are asked from, the order and the gate a question passes).
- Date: 2026-11-29
- Builds on: ADR 0012, ADR 0024, ADR 0057.

## Context

In the interviews of 2026-11-29 all five people opened the quiz on the AWS fixture and met first
"Which entity is this statement about? Recorded status: accepted." Of the 141 questions of that
index, 6 were about a reason (`atlas quiz --json`): the rest asked which entity a statement or a
description belongs to, or where an edge leads. They asked instead "Why 14 days?", "What changes if
ORD-57 goes through?" and "If A changes, which B is reached?" The index holds what is needed for
the first two since ADR 0057: a decision tied to the setting by a confirmed claim, the context its
record states, and an issue that proposes another value, as a proposal.

## Decisions

1. **Why it is so.** From a confirmed decision about a setting and the record of the decision
   (a claim of `confirmed_decision` whose subjects are both), `decision-reason` asks which record
   gives the reason the setting is as it is. The wrong answers are entities of the decision's kind
   that no record of any standing ties to the setting. From a decision that has a confirmed
   decision of its own and a confirmed statement of its context (a claim that opens with
   `Context: `, as `internal/domaindocs` writes it), `decision-context` asks which reason the record
   gives for what it decided; the wrong answers are the contexts of other decisions.
2. **What a proposal would change is not asked.** The link between ORD-57 and the setting it
   asks to change is a record of the status `proposal` (ADR 0057, decision 5); a question that
   rests on it breaks ADR 0012 and M6 (`internal/integration/learning_test.go`:
   `TestQuestionsOfTheFixturesAreEvidenceBacked`, `TestUndocumentedRationaleIsNotAskedAbout`, which
   names the proposal of ORD-57). The same holds for a disagreement (`conflict`). Asking what a
   proposal asks, never whether it is decided, as ADR 0024 does for a comment, would be a second
   exception to ADR 0012: it is left for the owner to rule on, with a draft of the question and its
   test written and taken out of this change (`proposal-change`, `conflict-subject`).
3. **What a change reaches.** `impact-dependent` is not asked of an entity whose dependents reach it
   by `part_of` alone (a directory, a file, the project): that is where it is, not what it does.
4. **Reasons and impact first.** New questions are asked in tiers: reasons (`decision-reason`,
   `decision-context`, `decision-statement`, `comment-says`), then impact and the other questions
   of rationale, then relationships, then recognition, and last the questions that
   ask which entity a statement or a description belongs to (`claim-subject`, `describe`). Within a
   tier the templates take turns, the easiest of each first. The levels are unchanged.
5. **A set of ten to start.** `atlas quiz --set intro` asks the first ten new questions of the
   tiers of reasons, impact and relationships; the explorer has the same set behind one button.
6. **An area.** A question records the directories of the documents its evidence is in (`areas`).
   `atlas quiz --area <directory>` and a choice of the explorer ask only questions with evidence in
   that directory or under it.

## Measured

On the index `atlas init` and `atlas index` build from the AWS fixture (counted with
`atlas quiz --json --level <level> --limit 100`, each level):

|                                                                              | before (da83629)                                    | after                                                              |
| ---------------------------------------------------------------------------- | --------------------------------------------------- | ------------------------------------------------------------------ |
| questions                                                                    | 141                                                 | 137                                                                |
| about a reason (`decision-reason`, `decision-context`, `decision-statement`) | 3                                                   | 6                                                                  |
| the other questions of rationale (true or false about a decision)            | 3                                                   | 3                                                                  |
| what a change reaches (`impact-dependent`)                                   | 22, 7 of them of a directory, a file or the project | 15                                                                 |
| the first question asked                                                     | `claim-subject` ("Recorded status: accepted.")      | `decision-context` (ADR 0005)                                      |
| `--set intro`                                                                | none                                                | 10: 6 of reasons, 2 of rationale, 2 of impact; none of recognition |

On the ground truth: the AWS fixture has one question of rationale more and two of impact fewer, the
code fixture 15 of impact fewer (each asked what reaches a directory or a file), the research
fixture is unchanged (`internal/integration/learning_test.go`).

## Consequences

- The data document holds `areas` in each question; `docs/explorer-contract.md` says so.
- A document that holds fewer questions than the index gives (`Limited`) holds those asked first.
- What is asked next is worked out in `internal/learning/progress.go` and again in
  `packages/explorer/src/learning.ts`; `tests/integration/learning-conformance.test.ts` holds them
  together.
