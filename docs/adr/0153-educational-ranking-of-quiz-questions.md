---
id: adr-0153
date: 2026-12-02
---

# ADR 0153: Educational ranking of quiz questions

- Status: proposed. It changes ADR 0086 (how importance is weighed) and ADR 0090 (the order of
  templates, and how new questions of one template are ordered). No core principle of
  `docs/architecture.md` changes.
- Date: 2026-12-02
- Changes: ADR 0086, ADR 0090.

## Context

New questions already take turns by template in `AskOrder` (ADR 0090), and within a template the
most important first (ADR 0086). On the big-picture fixture, map templates share one importance
(`6`), so within `flow-step` and `term-meaning` the order fell through to question ID. Intro
sessions stacked adjacent steps of one flow, and `change-reaches` (impact) came before
`connection` (how parts interact). Comments next to bare Terraform variables were asked whenever
the comment alone gave the variable enough weight.

## Decisions

### 1. Transparent educational signals for importance

`weigh` keeps the signals of ADR 0086 and adds, from records that already exist:

- **Ops / security impact:** a confirmed relationship whose other end is a risk or a constraint
  adds weight to the part it names.
- **Evidence quality:** more than one piece of readable evidence on an entity adds a little
  weight (capped).

Architectural centrality (confirmed non-place links), business relevance (decisions,
requirements, risks, constraints, and what they name), and comments / proposals stay as they
were. No new infrastructure is required.

### 2. Prerequisites inside a flow

A `flow-step` question about an earlier step weighs more than one about a later step of the same
flow (`earlyStepBoost`), so the first steps a newcomer needs come before the later ones when
importance decides.

### 3. Topic diversity when importance ties

Within one template, new questions are still ordered by importance first. When importance is
equal, topics take turns: the educational topic is the flow of a `flow-step`, or otherwise the
first entity ID. Difficulty and question ID remain the last tie-breaks. ID is never the primary
order.

### 4. Interactions before troubleshooting

`AskOrder` (and `ASK_ORDER` in the explorer) puts `connection` before `change-reaches`: after the
map and the reasons, a learner traces how parts connect, then what a change reaches. Quiz levels
and spaced repetition are unchanged.

### 5. No trivia about bare configuration

A `comment-reason` about a `configuration` entity is written only when a decision, proposal,
disagreement, risk or constraint also names it. A setting whose only signal is the comment itself
is not asked. `setting-source` (which value is set when records disagree) is unchanged: that is
design risk, not trivia.

## Consequences

- `internal/learning` and `packages/explorer/src/learning.ts` agree; the conformance tests hold
  them together.
- Importance numbers on existing fixtures move where the new signals apply; golden explorer
  documents that embed a limited bank are rewritten when the first questions change.
- `docs/explorer-contract.md` names topic diversity and the AskOrder change.
