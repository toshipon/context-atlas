# Ledger service (synthetic)

Ledger is a made-up service used as a test fixture. Nothing here describes a real system,
account or person.

## Architecture

- `ledger-api`: a container service that answers requests.
- `ledger-db`: a PostgreSQL database that keeps the ledger.

Infrastructure is one Terraform root in `infra/`. Each environment is applied with its own
variable file: `terraform apply -var-file=env/dev.tfvars`, and the same with `stg` and `prod`.
