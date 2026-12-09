---
id: adr-0004
date: 2026-11-27
---

# ADR 0004: Record model, claim status and provenance

- Status: accepted
- Date: 2026-11-27

## Context

The spec requires that every claim has provenance and one of six statuses, that missing rationale
is never fabricated, and that stale or inaccessible sources are tracked. The spec's entity list
also includes Evidence, Source, Question and LearningProgress (critique A3).

## Decision

### Record kinds

The knowledge index has five record kinds.

| Kind           | Role                                                                                                                                                                                             |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `Source`       | A place evidence comes from (a repository, an issue tracker). Holds an adapter ID and availability. It never holds a local path, URL credentials or tokens; those belong to local configuration. |
| `Evidence`     | A pointer to original material: source-relative locator, revision, SHA-256 of the fetched text, capture time, an optional summary of at most 300 characters, availability. No document bodies.   |
| `Entity`       | A graph node: project, requirement, component, resource, configuration, decision, constraint, risk, issue, or a domain-defined type.                                                             |
| `Relationship` | A typed, directed edge between two entities.                                                                                                                                                     |
| `Claim`        | A statement about one or more entities that is not an edge: a property value, a rationale, a disagreement, a known gap.                                                                          |

Questions and learner progress are not part of this index (phase 4, separate stores).

### Every assertion carries the same four fields

Entities, relationships and claims are all assertions. Each has `status`, `evidenceIds`,
`confidence` and `assertedBy` (`human`, `extractor` or `agent`, plus an ID), and the same rules
apply to all three.

| Status               | Evidence required | Meaning                                                                 |
| -------------------- | ----------------- | ----------------------------------------------------------------------- |
| `confirmed_fact`     | at least 1        | Stated by the cited evidence.                                           |
| `confirmed_decision` | at least 1        | A decision recorded in the cited evidence.                              |
| `proposal`           | any               | Suggested, not adopted.                                                 |
| `inference`          | any               | Derived by reasoning; the evidence is the basis, not a statement of it. |
| `conflict`           | at least 2        | The cited evidence disagrees.                                           |
| `unknown`            | exactly 0         | A known gap. If evidence existed it would be one of the statuses above. |

Two further rules:

- A record asserted by an `agent` cannot be `confirmed_fact` or `confirmed_decision`. Models
  propose; a human or deterministic code confirms. This stops an injected instruction in a source
  document from promoting a claim, and it keeps undocumented rationale out of quizzes, which draw
  only on confirmed records. **This rule is provisional.** It is adopted so that work can proceed;
  the owner has not explicitly approved it, and it can be revisited (ADR 0000, D5). The known
  alternative is to allow confirmation once a deterministic quote check has matched the claim
  against its evidence. The rule is one field in `EVIDENCE_RULES`, so changing it is cheap.
- The rules live in one table (`EVIDENCE_RULES`) that the schema reads. The schema rejects records
  that break them, so an index that loads is an index that obeys them.

### Availability and evidence state

Evidence is `available`, `stale` or `inaccessible`. A source is `available` or `inaccessible`.
The effective availability of evidence is derived: inaccessible if its source is, otherwise its own
value. Nothing stores the derived value.

`provenanceOf(graph, record)` resolves a record to its evidence and sources and reports
`evidenceState`: `sufficient` when the number of currently available evidence items meets the
status's minimum, otherwise `insufficient`. A `confirmed_fact` whose only evidence has become
inaccessible stays `confirmed_fact` in the index and is reported as `insufficient`; consumers
decide what to do with it (retrieval lists it as a gap; quizzes must skip it).

### What is not checked yet

The schema guarantees that confirmed records cite evidence and that the citations resolve. It does
not check that the evidence text supports the statement. That needs the evidence content and is
phase 2 work (deterministic extractors produce it by construction; a quote check covers the rest).

## Consequences

- Hand-written fixtures are verbose, because every entity states its status and evidence.
- Locator, revision and hash exist only on evidence (critique A10). Entity-level invalidation in
  phase 5 follows `evidenceIds`.
