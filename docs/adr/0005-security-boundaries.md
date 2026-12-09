---
id: adr-0005
date: 2026-11-27
---

# ADR 0005: Security boundaries

- Status: accepted
- Date: 2026-11-27

## Context

The spec's security section is a list of principles. This ADR turns each into a boundary in the
code and states which are enforced in phase 1. `docs/security.md` is the living threat model and
tracks the status of each control.

## Decision

### Trust boundaries

1. **Source content → core.** Everything read through a source adapter is untrusted data. It is
   typed `UntrustedText`, it is never executed or interpreted as instructions, and it is not
   persisted. Core hashes it itself and does not trust an adapter-reported hash.
2. **Index file → core.** The index on disk is untrusted until it has passed the schema. Loading
   validates; there is no unvalidated load.
3. **Core → external agent or network.** Anything that leaves the machine needs explicit
   authorization. In phase 1 the only such path is a network-backed source adapter, and
   `fetchEvidence` refuses those unless the caller sets `allowNetwork`.
4. **Core → artifacts (index, exports, prompts).** Artifacts hold metadata and locators, not
   bodies, and must not hold credentials or local absolute paths.

### Controls enforced by structure in phase 1

- The source adapter interface has no write method.
- Locators are source-relative; absolute paths, drive letters, backslashes, and `.`/`..` segments
  fail schema validation.
- Text fields and locator paths have length limits and reject control characters, format
  characters (zero-width, direction overrides, tag characters), private-use characters, lone
  surrogates and line or paragraph separators. Tab and newline are allowed in text.
- Agent-asserted records cannot be confirmed (ADR 0004).
- Retrieval and fetch are bounded: depth, entity count, evidence count, estimated tokens, document
  count, concurrency, per-fetch timeout and per-document size all have defaults and hard maximums.
- Failed fetches report a reason code, never the adapter's error message, which could contain
  paths or tokens.
- The index loader refuses symbolic links and oversized files.
- `core` has no Node imports and no network or telemetry code. All packages are `private`.
- CI has read-only permissions and no publish step.

### Deferred, with the phase that owns them

| Control                                                                    | Phase |
| -------------------------------------------------------------------------- | ----- |
| Filesystem adapter root containment and symlink policy                     | 2     |
| Secret scanning of extracted metadata before it is saved                   | 2     |
| Credential resolution for GitHub and Jira adapters; least-privilege scopes | 2     |
| Fencing untrusted text in assembled prompts; injection evaluation set      | 3     |
| HTML and Markdown sanitization, export content policy, CSP                 | 3     |
| Learner state isolation                                                    | 4     |
| Purge by source                                                            | 5     |
| Per-source authorization for agent-based extraction                        | 6     |

## Consequences

- Phase 1 contains a synthetic injection attempt in a fixture, and tests show it has no path to
  change a record. That is a property of having no interpreter of document text yet, not a tested
  defense. The defense is phase 3 work and must not be reported as done.
