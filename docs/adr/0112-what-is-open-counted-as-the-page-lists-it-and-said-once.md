---
id: adr-0112
date: 2026-11-30
---

# ADR 0112: What is open, counted as the page lists it and said once

- Status: proposed. The owner asked for the change on 2026-11-30 (the fifth interview) and has not
  reviewed this record. No principle of `docs/architecture.md` changes.
- Date: 2026-11-30
- Changes: ADR 0077 (the cards and the page of what is open), ADR 0083 (the cards of
  `atlas projects list`), ADR 0084 (a disagreement said by a claim and drawn by a relationship is
  one row).

## Context

On the AWS fixture, `atlas status` said 2 conflicts and `atlas projects list` 2 disagreements and
2 proposals, while `#/gaps` and the cards of the Overview said 1 and 1. The page lists a
disagreement that a claim says and a relationship draws once (ADR 0084, `query.SaidTwice`); the
command line counted records. The card of the decisions said 2, and the page showed one decision,
ADR 0003: the card counts every decision recorded, and the page shows those that bear on what is
open. The disagreement and the proposal of the fixture are about the same decision (ADR 0003) and
the same ticket (ORD-57), and the page said both blocks twice, once under each.

## Decisions

1. **One unit: an item of the page of what is open.** `query.CardsOf` counts the items of
   `query.Audit`, so the command line and the page count the same thing by the same code; `status`
   counts a disagreement a claim says and a relationship draws once, in its text and in
   `gaps.conflict`. `status` and `projects list` say the unit in a line ("A disagreement or a
   proposal is counted once, as an item of the list of the explorer, however many records say
   it."), and the cards say it under the counts of disagreements and proposals.
2. **The card of the decisions says how many bear on what is open.** It still counts every
   decision recorded, and links to their list; under the count it says how many of them bear on a
   disagreement or a proposal (`bearing` in the cards a served page is given).
3. **What shares its decisions and tickets is one card.** On the page of what is open, the
   disagreements and proposals whose decisions and open tickets are the same (and not none) are
   said in one card, titled by what it holds ("矛盾 + 未決の提案"): each record with its line, then
   the decisions, the tickets and the lines once. The card is in the section of its first record;
   the other section points to it. A section shown alone holds the whole card. What the data
   document holds does not change: this is how the page says it.

## Consequences

- The recorded outputs of the reference change for `status` (its line of gaps and the new line)
  and for nothing else of the data of a command (`-accept`).
- A row of the page is no longer one record: a test that counts rows counts the records inside a
  card as well (`data-audit-record`).
