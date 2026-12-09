---
id: adr-0002
date: 2026-11-27
superseded_by: [adr-0010]
---

# ADR 0002: Package layout

- Status: superseded by ADR 0010, which keeps the same boundaries as Go packages under
  `internal/`.
- Date: 2026-11-27

## Context

The spec lists twelve packages, one app and two integrations, and also says "avoid premature
package fragmentation". A package boundary costs a manifest, an export surface and a hop for every
reader, so each one should mark a boundary that already exists.

## Decision

Phase 1 has two packages.

| Package                       | Contents                                                                                                                                  | Why it is separate                                                                                           |
| ----------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| `@context-atlas/core`         | Zod schemas, type registry, graph, provenance, bounded retrieval, bounded evidence fetch, adapter SDK interfaces, canonical serialization | Must run in a browser (the explorer) and in Node. Depends only on Zod. Imports of `node:*` are a lint error. |
| `@context-atlas/storage-json` | Reading and writing the index file                                                                                                        | Uses the Node filesystem. Keeping it out of `core` is what keeps `core` browser-safe.                        |

Everything else in the spec's tree is created when its first real consumer exists:

| Spec package                                                                           | Arrives in              | Note                                                                                                                        |
| -------------------------------------------------------------------------------------- | ----------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| `schema`, `adapter-sdk`                                                                | not planned as packages | Modules inside `core`. Split out `adapter-sdk` only if third-party adapter authors need an independently versioned surface. |
| `source-filesystem`, `source-git`, `source-github`, `source-jira`, `domain-aws`, `cli` | phase 2                 |                                                                                                                             |
| `apps/explorer`                                                                        | phase 3                 |                                                                                                                             |
| `learning-engine`                                                                      | phase 4                 |                                                                                                                             |
| `agent-interface`, `integrations/*`                                                    | phase 6                 |                                                                                                                             |

Other layout rules:

- `examples/<name>/` holds synthetic fixtures: a `source/` tree (the pretend project), a
  `domain.json` (the domain definition as data) and `ground-truth/atlas-index.json` (the index an
  ideal extractor would produce).
- `tests/` holds cross-package tests: `integration/` and `architecture/` (structural rules, such as
  "no domain vocabulary in core").
- Package-local unit tests live in `packages/<name>/test/`.

## Consequences

- One root `tsconfig.json` and one Vitest config cover the workspace. Project references are not
  needed at this size.
- The browser-safety of `core` is enforced by a lint rule and an architecture test, not by a
  separate `tsconfig` without Node types. If that proves too weak, give `core` its own `tsconfig`.
