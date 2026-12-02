# ADR 0003: Database backup retention

Status: accepted
Date: 2026-02-10

## Context

REQ-001 requires at least 14 days of automated backups. Until now the database kept 7 days.

## Decision

Set the backup retention period to 14 days.

## Alternatives considered

- 7 days: cheaper, but does not meet REQ-001.
- 35 days: the maximum the service allows. Rejected for now because of storage cost. Revisit if
  audit requirements change.

## Consequences

Backup storage roughly doubles.
