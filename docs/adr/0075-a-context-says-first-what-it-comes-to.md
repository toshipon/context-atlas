---
id: adr-0075
date: 2026-11-29
---

# ADR 0075: A context says first what it comes to, at half the budget

- Status: proposed. It is implemented; the owner has not reviewed it. The default budget is the
  ruling most worth making: "Measured" has the grid. No core principle of
  `docs/architecture.md` changes.
- Date: 2026-11-29
- Builds on: ADR 0007 (atlas retrieves, the reader answers), ADR 0015 (the limits of a context),
  ADR 0074 (search).

## Context

On 2026-11-29 five personas used `atlas context` on the synthetic fixtures:

- A context of the AWS fixture was about 8,700 estimated tokens, while every document of the
  project is about 1,100 (小林). Nothing said that reading the project whole was cheaper.
- A question about `desired_count` got the conflict about the backup retention, two steps away,
  among its gaps, with nothing to tell it from what was asked (佐々木).
- A reader had to read every record to learn whether the records answer the question at all.

## Decisions

1. **A summary comes first** (`query.SummarizeContext`, pure, from the context alone). What the
   question is about is the seeds given, or the seeds search found with at least half the best
   score. The summary says:
   - `answer`: `found` when a confirmed claim is about what was asked. For a question that asks
     why (why, reason, rationale, なぜ, 理由, どうして, なんで, 根拠) only a `confirmed_decision`
     counts, and otherwise `reason` is `no_rationale_recorded` (直接の答え：なし（理由の記録なし）);
     for any other question it is `nothing_confirmed`.
   - `conflicts`: the conflicts among the gaps about what was asked or what is one step from it.
     A conflict of an edge is about where the edge ends.
   - `impact`: what has an edge to what was asked, other than its parts.
   - `reference` and `referenceConflicts`: the entities further than one step, and their
     conflicts. The text lists them last, under 参考; the records in the JSON are unchanged.
2. **What the sources cost.** `atlas status` and `atlas context` say what reading every indexed
   document whole costs (`wholeSources.estimatedTokens`): the sizes the state of the last run
   remembers, in bytes divided by four, only when that state is of the index that is there. When
   a context costs more, it says to read the sources instead (`cheaperToReadWhole`).
3. **Half the budget.** The default `maxTokens` is 8,000 (16,000 since ADR 0015). The explorer's
   default is the same, as before.

The summary and the cost go into the output of `atlas context --json` and the `context` tool of
`atlas mcp` (`summary` after `question`, then `wholeSources`). The explorer does not show them yet.

## Measured

`maxTokens` by itself, everything else as `main` with ADR 0074, on the indexes `atlas index`
builds from the fixtures. M4 counts the curated questions of the AWS fixture with at least 90%
of their evidence in the context; the others count the files a right answer rests on that the
context names, and the questions whose context names all of them.

| `maxTokens` | M4 (of 10), mean / most tokens | Azure files (53), questions (14) | AWS Terraform (35), (13) | CloudFormation (30), (12) |
| ----------- | ------------------------------ | -------------------------------- | ------------------------ | ------------------------- |
| 16,000      | 9, 12,879 / 14,947             | 49, 11                           | 30, 8                    | 30, 12                    |
| 12,000      | 9, 10,605 / 11,474             | 47, 9                            | 30, 8                    | 30, 12                    |
| 10,000      | 9, 9,070 / 9,790               | 47, 9                            | 29, 7                    | 29, 11                    |
| **8,000**   | **9, 7,171 / 7,948**           | **45, 7**                        | **28, 6**                | **29, 11**                |
| 6,000       | 9, 5,620 / 5,956               | 41, 5                            | 28, 6                    | 28, 10                    |
| 4,000       | 8, 3,796 / 4,219               | 40, 5                            | 27, 5                    | 25, 8                     |

M4 does not fall until 4,000. 8,000 is the lowest budget at which no fixture loses more than four
files and AWS keeps M4; it halves what a reader is handed. The Azure, AWS Terraform and
CloudFormation questions cross more files and lose some; `--max-tokens 16000` gives them back,
and the context says it was cut and where to go on. If the owner prefers no loss on any fixture,
12,000 keeps all but two Azure files.

What the sources cost, by the rule above: AWS 1,146 tokens, Azure 4,524, AWS Terraform 3,931,
CloudFormation 2,948. Every context of these fixtures costs more than its sources, so every one
says to read them instead; that is true of projects this small.

## Left

- The explorer's Deep Dive does not show the summary.
- What is "one step" is an edge of the context. A record two edges away can matter (a decision
  that `decided` the setting a document references); it is listed under 参考, not hidden.
