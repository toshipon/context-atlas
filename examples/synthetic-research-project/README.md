# Synthetic research fixture

A made-up sleep and memory study. No real participants, data or institution.

This fixture exists to show that the core is domain-independent: it uses a `research` domain
definition and runs through the same integration tests as the AWS fixture, with no change under
`packages/`.

- `source/` is the pretend project: a protocol, an analysis plan, a data description and meeting
  notes.
- `domain.json` is the research domain definition as data.
- `ground-truth/atlas-index.json` is the hand-written index.

| Case                 | Where                                                             |
| -------------------- | ----------------------------------------------------------------- |
| Documented rationale | The protocol explains the planned sample size                     |
| Conflict             | The protocol plans 120 participants; the meeting notes stop at 96 |
| Unknown rationale    | Nothing records why the nap condition was dropped                 |
| Inference            | Stopping early probably leaves the main analysis underpowered     |
| Proposal             | The meeting notes propose adding actigraphy; undecided            |
