---
id: adr-0006
date: 2026-11-27
---

# ADR 0006: Domain extension model

- Status: accepted
- Date: 2026-11-27

## Context

AWS/SRE is the first domain, not a core dependency. The core must serve an AWS project and an
unrelated project without containing knowledge of either, and domains must be able to add entity
types, relationship types, extractors and visualization hints.

## Decision

- **Core types.** Entity types: `project`, `requirement`, `component`, `resource`,
  `configuration`, `decision`, `constraint`, `risk`, `issue`. Relationship types: `depends_on`,
  `implements`, `satisfies`, `constrained_by`, `decided_by`, `justified_by`, `supersedes`,
  `contradicts`, `affects`, `mitigates`, `references`, and `part_of`. `part_of` is an addition to
  the spec's list (critique A4; decided, ADR 0000 D2): hierarchy navigation is domain-independent, so the core needs one
  containment relation it understands.
- **Domain types are namespaced.** A domain with ID `x` defines types named `x:<name>`. Unprefixed
  names are reserved for core.
- **A domain definition is data.** `DomainDefinition` (ID, version, entity types, relationship
  types, visualization hints) is a Zod-validated JSON document. A domain's code, its extractors,
  is a separate concern behind the `Extractor` interface (implemented from phase 2).
- **`extends`.** A domain entity type may name the core type it specializes. This lets
  domain-independent views ask for "all resources" and receive domain subtypes without knowing
  them.
- **The registry is the gate.** `buildGraph` takes an index and a type registry and fails if a
  record uses a type no registered domain defines. Core never branches on a domain type name.
- **Visualization hints** are restricted to a group label, a shape from a fixed list and a hex
  colour, because they end up in rendered output.

## Enforcement

- An architecture test fails if the sources of `core` mention vocabulary from a specific domain or
  a specific source system.
- Two synthetic fixtures, an AWS/Terraform project and a research study, run through the same
  integration tests. The second fixture was added without changing `packages/`.

## Consequences

- Relationship types do not yet constrain which entity types they may connect. Add endpoint
  constraints when an extractor bug shows they would have caught something.
