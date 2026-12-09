---
id: adr-0001
date: 2026-11-27
---

# ADR 0001: Stack and tooling

- Status: accepted. ADR 0010 supersedes it for everything except the explorer: the index, search
  and the command line are written in Go.
- Date: 2026-11-27

## Context

The spec proposes TypeScript, Node.js, pnpm, Zod, JSON storage, React/Vite, Cytoscape.js, Vitest,
Playwright and GitHub Actions. Phases 0–1 need only the language, the schema library and the
development tooling.

## Decision

- **Language:** TypeScript 6.0 with `strict`, `noUncheckedIndexedAccess`,
  `exactOptionalPropertyTypes`, `verbatimModuleSyntax` and `erasableSyntaxOnly`.
  TypeScript 7 is the current release, but `typescript-eslint` 8 declares
  `typescript >=4.8.4 <6.1.0`, and type-aware lint is worth more to this project than the newer
  compiler. Decided on 2026-11-27 (ADR 0000, D4). Revisit when the linter supports 7.
- **Runtime:** Node.js 24 (`.node-version` is the single source for local and CI). ESM only.
- **Package manager:** pnpm 10 workspace, version pinned through `packageManager`.
- **Validation:** Zod 4. Schemas are the source of truth; TypeScript types are inferred from them.
- **No build step yet.** Packages export their TypeScript sources (`exports` → `./src/index.ts`).
  Vitest and `tsc --noEmit` consume them directly. `erasableSyntaxOnly` keeps the sources runnable
  by Node's type stripping. An emitted build is added with the CLI (phase 2), when something first
  needs to run outside the test runner.
- **Checks:** `tsc --noEmit`, ESLint 10 with `typescript-eslint` strict type-checked rules,
  Prettier, Vitest. One root command, `pnpm check`, runs all four. CI runs the same command.
- **CI:** GitHub Actions, `permissions: contents: read`, actions pinned by commit SHA, frozen
  lockfile, no publish or deploy step.
- **Deferred:** React, Vite, Cytoscape.js and Playwright are installed in phase 3.

## Consequences

- Type-only constructs that need emit (enums, parameter properties, namespaces) are unavailable.
  String literal unions and plain objects replace them.
- Relative imports use `.ts` extensions (`allowImportingTsExtensions`). The future build must set
  `rewriteRelativeImportExtensions`.
- Dependency lifecycle scripts stay disabled (pnpm 10 default); nothing in the current dependency
  set needs them.
