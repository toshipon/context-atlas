# Synthetic multi-cloud fixture

A made-up order platform, "Kumo". Nothing here describes a real system, account, subscription or
person. The hosts end in `.invalid`, the tenant is all zeros and the work items are invented.

- `source/` is the pretend repository:
  - `infra/azure`: an order service in three environments (`env/dev`, `env/stg`, `env/prod`)
    that call six modules (`network`, `edge`, `app`, `messaging`, `database`, `monitoring`).
    `dev` has no `edge`. Each environment has a `terraform.tfvars` with its sizes, some with the
    reason as a comment and some without.
  - `infra/aws`: a reporting pipeline in two environments (`env/stg`, `env/prod`) that call four
    modules (`network`, `ingest`, `storage`, `alarms`).
  - `docs/spec`: a specification in Japanese (what the system is, who uses it, the main flows,
    the architecture, the environments, operation, requirements), and two decision records in
    `docs/adr`.
- `ground-truth/components.json` holds, written by hand from the Terraform files, what a reader
  of each environment would call its components, the resources of each, and which component
  names another in its declarations (the flows).

The project is indexed with `"sections": true`, `"tfvars": true` and `"agentExtraction": true`
(`internal/integration/multicloud_fixture_test.go`). What it measures is in
`docs/measurements/multicloud.md`.

## How the truth is read

- A component is keyed by the name of the module call it is in (`app`, `messaging`), or, for a
  resource declared in the environment itself, by its family (`management` for the resource
  group, `secrets` for the Key Vault).
- A flow `a -> b` is in the truth when a declaration of `a` names something of `b`: an output of
  its module, a resource of it, or the resource group. A relationship that the vocabulary draws
  the other way (a security group is attached to the function that names it) is not.

Like the queries of the other fixtures, the truth was written before what it measures was run
on it, and it is not edited to make a number come out.
