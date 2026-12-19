---
rules:
  - id: orders-retained
    quote: The orders database and the receipts bucket are kept when their stack is deleted
    subject: OrdersDb
    attribute: DeletionPolicy
    op: '='
    value: Retain
  - id: receipts-retained
    quote: '(`DeletionPolicy: Retain`)'
    subject: Receipts
    attribute: DeletionPolicy
    op: '='
    value: Retain
  - id: orders-snapshot
    quote: '(`UpdateReplacePolicy: Snapshot`)'
    subject: OrdersDb
    attribute: UpdateReplacePolicy
    op: '='
    value: Snapshot
  - id: replica-not-kept
    quote: The replica is not kept
    subject: OrdersReplica
    attribute: DeletionPolicy
    op: '!='
    value: Retain
---

# ADR 0001: The orders database is retained

- Status: accepted
- Date: 2026-08-03

## Context

A stack was deleted by mistake in a rehearsal, and the database went with it (WI-2040). The
orders are what the shop cannot make again.

## Decision

The orders database and the receipts bucket are kept when their stack is deleted
(`DeletionPolicy: Retain`), and a replacement of the database leaves a snapshot
(`UpdateReplacePolicy: Snapshot`). The replica is not kept: it can be made again.

## Consequences

Deleting an environment leaves a database and a bucket behind, which have to be removed by
hand. Backups are kept 35 days in production, as the auditors asked (#318).
