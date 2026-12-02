# ADR 0002: Production backup retention

Status: accepted
Date: 2026-03-02

## Context

Month-end reconciliation can find an error up to four weeks after it was made. The default of
7 days is enough for dev and stg, where nothing is reconciled.

## Decision

Set the backup retention period of the production database to 35 days.

## Consequences

Backup storage of production grows about five times.
