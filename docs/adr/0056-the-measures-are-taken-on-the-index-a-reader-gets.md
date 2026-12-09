---
id: adr-0056
date: 2026-11-29
---

# ADR 0056: The measures are taken on the index a reader gets

- Status: proposed. Implemented; the owner decided the direction ("テストを実物に向けて、決定・要件・矛盾をつなぐ") and has not reviewed this record. No core principle of `docs/architecture.md` changes.
- Date: 2026-11-29
- Builds on: ADR 0000, ADR 0006, ADR 0010, ADR 0012.

## Context

The evaluation of 2026-11-29 (`docs/evaluation/2026-11-29-status.md`, sections 0 and 3) found
that the tests of the specification's measures read each fixture's `ground-truth/atlas-index.json`,
an index written by hand, and that the index `atlas init` and `atlas index` build from the same
fixture's `source/` is a different thing:

- AWS fixture: 29 of the 44 edges of the ground truth; no `decided_by`, `satisfies`,
  `implements`, issue, risk, constraint or project and component; no conflict between the
  runbook's 7 days and Terraform's 14.
- M4 on the built index: 7 of 10 questions at 90% of their evidence or more; M13: 15 of 20.
- Research fixture: none of the 8 entities of its ground truth.

The tests were green and the product did not do what they measured. The measures said what a
hand-written index would give a reader, not what a reader gets.

## Decisions

1. **A measure of the specification is taken on the built index.** `fixtures.Built`
   (`internal/evaluation/fixtures/built.go`) copies a fixture's `source/` into a directory of its
   own and runs `atlas init` and `atlas index` there, in process, with the domains of this build,
   no environment and a fixed clock. M4 (`internal/integration/evaluation_test.go`), M13
   (`search_quality_test.go`), M8 (`TestFixtureContractOnTheBuiltIndex`), the comparison of the
   whole index with its ground truth (`TestTheBuiltIndexAgainstTheGroundTruth`), M12 (the diagram
   of `packages/explorer/test/golden/aws-built.data.json`) and, in a browser, M3 and the Deep Dive
   of the backup retention (`tests/e2e/built.e2e.ts`) are taken on it.
2. **The ground truth is what the built index is compared with.** The curated questions and
   queries stay as they were written. A piece of evidence of the ground truth is found in another
   index by where it is: the same path, and lines that overlap where both name lines
   (`evaluation.Project.Truth`). The ID the pipeline gives a record is its own; an entity of the
   ground truth is found by its ID, a relationship by its two ends and its type, and a claim by
   its status and subjects.
3. **What the built index does not give yet is listed, and the list only shrinks.**
   `testdata/built-index-gaps.json` holds, per measure and fixture, each gap in words. A test
   fails when it finds a gap the list does not hold, and when the list holds one it no longer
   finds. CI stays green with the gaps visible; closing one is a change of that file in the same
   commit as the code that closed it. Adding a gap is a regression, and says so in the diff.
4. **The tests of how the explorer draws keep the ground truth where they need records the
   pipeline does not make yet** (a disputed claim, a project with components, a proposal):
   `writeAwsExplorer` and the golden documents `aws`, `research` and `code`. They test drawing,
   not extraction, and say so; the acceptance is `built.e2e.ts`.
5. **`internal/tools/evaluate` measures the built index**; `--ground-truth` measures the
   hand-written one, to compare.

## Measured

Before any change to the pipeline (the gaps the first commit lists):

| Measure   | Fixture  | On the ground truth        | On the built index                                                   |
| --------- | -------- | -------------------------- | -------------------------------------------------------------------- |
| M4        | AWS      | 10 of 10 at ≥ 90%          | 7 of 10; missing the runbook (q02), the wiki (q05), the README (q08) |
| M13       | AWS      | 20 of 20 in top 5          | 15 of 20, all 5 because the entity is not in the index               |
| M13       | research | 20 of 20                   | 0 of 20: no entity of the study                                      |
| M13       | code     | 19 of 20                   | 17 of 20                                                             |
| truth     | AWS      | —                          | 7 entities, 15 relationships, 4 claims of the ground truth missing   |
| M8        | research | passes                     | no project, no dataset; the seed is not in the index                 |
| M3        | AWS      | 3 interactions             | no component under the project                                       |
| Deep Dive | AWS      | decision, disputed, 5 gaps | no decision, requirement, issue, nothing disputed, no gap            |

One gap cannot close from the fixture's files: q05 rests on `ev:wiki-dr-policy`, a page of a wiki
that is not in `source/` and is recorded as inaccessible.

## Left

- The pipeline makes none of the missing records; the following changes make them, each closing
  entries of the list.
- The research fixture has no extractor of its domain; whether to write one or how M8 treats it
  is decided apart.
