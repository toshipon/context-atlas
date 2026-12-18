---
id: adr-0190
date: 2026-12-18
tags: [retrieval, decision-records]
relates: [adr-0187, adr-0007, adr-0189]
---

# ADR 0190: Settled records that no current one reaches fold into a summary, when asked

- Status: proposed. The owner asked for the hypothesis to be measured; the owner has not reviewed
  this record. It adds an option to `atlas context` and an argument to the tool `context` of
  `atlas mcp`, both off by default. Nothing changes when they are not given, but the help line
  of `atlas context`. No principle of `docs/architecture.md` changes.
- Date: 2026-12-18
- Builds on: ADR 0007 (atlas retrieves, whoever asked answers), ADR 0187 (a replaced decision is
  never given as the rule), ADR 0189 (no hash of a detected secret).

## Context

The hypothesis: a context for an agent holds old parts that have nothing to do with the work at
hand, such as chains of replaced decision records and discussions that were closed. Folding them
into summary nodes would make what is handed over much smaller, and leave out no decision that
holds now.

The idea of telling the records in use from those not in use, and of folding the second into
summaries kept apart from the graph, comes from the published description of another tool's
design. This record and its code were written from that description only; no code of that tool
was read.

## Decision

1. **What is live and what is settled is decided by kind** (`internal/query/settled.go`,
   `StandingOf`):
   - a decision record is live unless another supersedes it (ADR 0186); then it is settled. Its
     recorded status does not settle it: only a replacement does;
   - an issue, and a change of a tracker, is settled when the state its tracker records is one
     of a short list (closed, done, merged, resolved and the like, in English and Japanese), and
     live otherwise;
   - everything else (files, resources, requirements, settings) is neither: it is never folded,
     and nothing spreads through it;
   - what is drawn only from the document of a settled record (the headings of a replaced ADR,
     the file that holds it) is a part of it, settled and in use with it. What holds records of
     another document by `part_of`, such as a directory whose evidence lies in one of its files,
     is never a part.
2. **In use is what a live record reaches.** A live record reaches a settled one it has an edge
   to, or to a part of; a settled record in use reaches the same way, and so on (`UnusedSettled`).
   The direction counts: a replaced decision that names its replacement does not put itself in
   use. `supersedes` puts nothing in use, nor another edge beside it between the same two
   records, such as the mention with which a decision says what it replaces. A closed issue that
   a current decision cites is in use: it is why the decision holds.
3. **Unused records joined by an edge are one group** (`FoldGroups`), a part always with its
   record. A context folds a group of which it holds two or more records into one summary; a
   group of which it holds one stays as it was.
4. **The summary lies beside the records, not among them.** `folded` of the context lists each
   summary: an ID, the signature, the size of the group in the index, the records of the context
   it covers, how many of each type, the settled records it names (the newest first, at most 20,
   with the date, the state, what replaced a decision and the decision that is the rule now), the
   first and the last day, and what left with the records (claims, relationships, evidence). No
   edge of the index is rewritten, the walk does not read the summaries, and the reach of rule 2
   is worked out on the index alone. What a context leaves out is what is about folded records
   only: a claim about a kept record stays, and so does evidence a kept record cites. A replaced
   decision that was folded leaves `replaced` (ADR 0187); its summary names what replaced it. The
   context ends its answering rules with `query.FoldedRule`.
5. **No model writes a summary.** It is made of the names, IDs, dates, states and edges the index
   holds, in a fixed order, so that it may be used where no model may be called.
6. **A summary is the same while what it covers is the same.** Its signature is the SHA-256 of
   the IDs, types, names and statuses of the records it covers and the content hashes of their
   evidence, and its ID is the first 16 digits of it. The same records give the same summary,
   and a changed one gives another ID. Nothing is stored: working a summary out costs less than
   reading one back, and no reader needs one kept. Evidence whose lines held a secret has no
   content hash (ADR 0189), so the signature is taken over none; a summary holds no statement,
   description or text of a source, only the names of records, which the scan has already passed.
7. **It is asked for**: `atlas context --fold-settled`, and `foldSettled` of the tool `context`.
   A context that was not asked is written as before. The judgment of a context (ADR 0151) walks
   again with the larger budget when the first walk was cut, and that walk folds too, so the
   summary of the context does not answer from a record it left out.

## Consequences

- Measured on this repository (`docs/measurements/fold-settled.md`): nothing folds. Of its 125
  decision records one is replaced, and current decisions cite it, so it is in use. The
  hypothesis does not hold for a project that keeps few replaced records, which this one is.
- Measured on a synthetic project with a long history (six chains of four decisions, thirty
  issues): the output of `atlas context` is 72% smaller over five questions, and every current
  decision of the contexts stays.
- What the budget of the walk spent on folded records is not given to others: a folded context
  is smaller, not fuller. Walking again past the folded records is left for when a measurement
  asks for it.
- Whether to fold by default is left to the owner, after a measurement on a project with a long
  history of its own.
- The explorer does not fold: its context is for a person, who can see the whole.
