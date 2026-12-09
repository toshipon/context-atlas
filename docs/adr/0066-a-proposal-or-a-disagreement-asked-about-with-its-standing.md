---
id: adr-0066
date: 2026-11-29
---

# ADR 0066: A proposal or a disagreement, asked about with its standing

- Status: accepted. The owner decided it on 2026-11-29 ("入れてよい（状態つきで問う）"). It changes
  ADR 0012 for proposals and disagreements only; the rule that no reason is asked about as a fact
  when no source states it is kept.
- Changed by: ADR 0086 (which templates there are, what they are asked from, the order and the gate a question passes).
- Date: 2026-11-29
- Changes: ADR 0012 (what a question may rest on). Builds on ADR 0024, ADR 0057, ADR 0064.

## Context

ADR 0064 left out two questions the people of the interviews of 2026-11-29 asked for: "What
changes if ORD-57 goes through, and is it still a proposal?" and "Where do the runbook and the
settings disagree?". The index holds both since ADR 0057, as records of the status `proposal`
(ORD-57 `affects` the backup retention, and a claim of what it asks) and `conflict` (the runbook
`contradicts` the setting, and a claim of the two values). ADR 0012 let no question rest on such a
record, and M6 counted any that did as not backed by evidence.

A proposal and a disagreement are not facts about the project, but that they are recorded is: a
proposal is an issue that asks for a change, a disagreement is two lines that say different
things, and both have evidence that can be read. What may not be taught is that a proposal was
decided, or that one side of a disagreement is right.

## Decisions

1. **A proposal is asked about as what it asks, with its standing.** `proposal-change` is written
   where a claim of the status `proposal` about two entities and an `affects` edge of that status
   from the second to the first stand together, every piece of the evidence of both can be read,
   and both entities are confirmed. It shows the proposer and the statement of the claim (under
   "Recorded as a proposal"), says "This is still a proposal: it is not decided", and asks which
   entity would change if it were accepted as it asks. Its wrong answers are confirmed entities
   that no record of any standing ties to either.
2. **A disagreement is asked about as what it is about, with its standing.** `conflict-subject` is
   written where a claim of the status `conflict` about one entity and a `contradicts` edge of that
   status to it stand together, under the same conditions. It shows the source and the statement
   (under "Recorded as a disagreement"), says that the records say they disagree, and asks what
   about. Neither side is called right.
3. **The two records and nothing else.** Each question rests on its claim and its edge. No other
   question rests on a proposal or a conflict, and a proposal or a conflict is never a wrong
   answer. What is unknown or inferred is still asked about only as ADR 0024 allows (what a
   comment says). `notAsked` still counts every record that is not confirmed: none is asked about
   as a fact.
4. **After the answer, the standing and the lines.** The explanation says that the proposal is not
   a decision, or that neither side is right; the records follow with their status and the lines
   they cite, in the explorer and on the command line (`atlas quiz answer`). The records a question
   rests on are not listed again among what it does not ask about.
5. **M6 says it.** `TestQuestionsOfTheFixturesAreEvidenceBacked` accepts a record that is proposed
   or disputed only in a question of the template of its standing whose prompt says it, and only
   when all its evidence can be read; `TestAProposalOrAConflictIsAskedOnlyWithItsStanding` fails
   without the conditions of decision 3. Both questions are among the reasons asked first
   (ADR 0064).

## Measured

On the index `atlas init` and `atlas index` build from the AWS fixture: one `proposal-change`
(ORD-57, the answer `backup_retention_period`) and one `conflict-subject` (`docs/runbook.md`, the
same setting); 139 questions against 137. On the ground truth of the AWS fixture, one of impact
more (ORD-57; the ground truth has no `contradicts` edge, so no disagreement is asked). The research
and code fixtures are unchanged.

## Consequences

- AGENTS.md, the README and the roadmap say the rule as it now is.
- The words of both templates are in `internal/learning/japanese.go` and the explorer's catalogue.
