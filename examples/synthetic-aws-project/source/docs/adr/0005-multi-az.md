# ADR 0005: Multi-AZ database

Status: accepted
Date: 2026-03-02

## Context

REQ-002 requires the orders database to survive the loss of one availability zone.

## Decision

Run the orders database as a Multi-AZ deployment.

## Consequences

The database costs roughly twice as much. Failover is automatic.
