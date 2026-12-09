---
id: adr-0059
date: 2026-11-29
---

# ADR 0059: Risks from what documents call risks, and dependencies a model proposes

- Status: accepted. The owner decided both on 2026-11-29: risks only from what a document calls a risk, never inferred; dependencies stated in prose are left to agent extraction, and no rule is added for them. No core principle of `docs/architecture.md` changes.
- Date: 2026-11-29
- Builds on: ADR 0004, ADR 0027, ADR 0057, ADR 0058.

## Context

ADR 0057 left two records of the AWS ground truth unmade: a risk (in the ground truth, a model's
inference from `deletion_protection = false`) and `orders-api depends_on orders-db`, which the
README says in a sentence ("The API depends on the database"). The code and research fixtures'
risks are inferences of a model too.

## Decisions

1. **A risk is what a document calls a risk** (`internal/domaindocs/risks.go`). In Markdown, a
   section whose heading is Risk, Risks, Known risks, リスク or a heading ending in one of them
   gives a risk for each item of its lists; a table whose header has a column named Risk or
   リスク gives a risk for each row, wherever it is. The risk is named by the item or the cell,
   is a confirmed fact (the document states it) and cites its line. Every other column of the row
   is a claim about the risk, in the column's words (`Impact: …`). Nothing else makes a risk: no
   value, setting or sentence is read as one.
2. **What a risk affects and what mitigates it, only where the table says so.** A column named
   Affects, Affected, Component, Resource, Target, 影響範囲 or 対象 names what the risk `affects`;
   one named Mitigation, Mitigations, Mitigated by, 対策 or 緩和策 names what `mitigates` it.
   An entity is named there by its identifier (`aws_db_instance.orders`) or by a numbered key
   (`ADR 0003`), as the reference linker names them, and only when one entity answers to it. The
   edge is a confirmed fact and cites the row. The settings linker writes them; a list item
   gives no edge.
3. **Dependencies in prose are a model's to propose.** Agent extraction (ADR 0027: opt-in per
   source, off by default, every record an inference of confidence 0.5) may now propose, beside
   claims, a `depends_on` between two entities found in the document, with the lines that say it
   and the words it quotes from them. It is kept only when both entities are among those the
   model was given, the lines are in the document and not blank, and the quote is in those lines
   (compared without spaces and case). No other type is accepted. No rule reads such sentences.
4. **The AWS fixture says its risk.** `docs/risks.md` holds a table of one risk, the accidental
   deletion of the orders database, the resource it affects and ADR 0003 as what mitigates it.
   The ground truth's risk and its edge now rest on that row and are confirmed facts written by
   the fixture's author; the edge `mitigates` from ADR 0003 is added. The code and research
   fixtures' risks stay a model's inferences in their ground truth, and stay listed as gaps of
   the built index: no document of theirs calls them risks.

## Measured

On the index `atlas init` and `atlas index` build from the AWS fixture's files (ADR 0056), on
`main` before this record (`b1fed9a`) and after:

| Measure                                               | Before                                                                              | After                                                          |
| ----------------------------------------------------- | ----------------------------------------------------------------------------------- | -------------------------------------------------------------- |
| Known gaps, `truth synthetic-aws-project`             | 4: the risk, its `affects`, the README's dependency, why deletion protection is off | 2: the README's dependency, why deletion protection is off     |
| M4: questions at ≥ 90% of their evidence              | 9 of 10, at most 14,919 tokens                                                      | 9 of 10, at most 15,165 (budget 16,000); q05 rests on the wiki |
| M13 AWS: top 5 / top 1                                | 19 / 15 of 20                                                                       | 20 / 15 of 20                                                  |
| M13 code / research                                   | 17 / 1 of 20                                                                        | 17 / 1 of 20                                                   |
| Deep Dive in a browser (`built.e2e.ts`), verify skill | PASS, PASS (8 of 8)                                                                 | PASS, PASS (8 of 8)                                            |

The research fixture's two gaps under `M8` are no longer listed: its built index is not part of M8
(ADR 0058, decision 3); its gaps under `truth` and `M13` stay. The recorded outputs of the two AWS
parity scripts change where they index the new file and print its records.

## Left

- The README's dependency stays a gap of the built index: agent extraction is off by default, and
  the index of `atlas init` and `atlas index` asks no model.
