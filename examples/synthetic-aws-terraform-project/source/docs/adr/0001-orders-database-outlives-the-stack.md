# ADR 0001: The orders database outlives the stack

Status: Accepted

## Context

Synthetic fixture. The orders of Kumo are kept for seven years. The database that holds them is
declared in `modules/data/main.tf` as `aws_db_instance.orders`.

## Decision

The orders database cannot be destroyed by Terraform: `lifecycle.prevent_destroy` is set,
deletion protection is on, and a final snapshot is taken when it is replaced. Production keeps
backups for 35 days (KUMO-198); other environments keep the default of seven.

## Consequences

Removing the database takes a change to `modules/data/main.tf` that is reviewed on its own.
