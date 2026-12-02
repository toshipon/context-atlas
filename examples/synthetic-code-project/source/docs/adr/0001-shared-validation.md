# ADR 0001: Validate SKUs in one place

Status: accepted
Date: 2026-03-04

## Context

The web front end and the import job each had their own rule for what a valid SKU is, and the
two rules had drifted apart.

## Decision

Keep the rule in `packages/shared/src/validate.ts` and have every TypeScript package import it.

## Consequences

A change to the rule reaches every package that imports the shared library.
