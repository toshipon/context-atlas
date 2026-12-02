# Kumo platform (synthetic)

A made-up platform. Nothing here describes a real system, subscription or person.

- `infra/envs/dev`, `infra/envs/stg` and `infra/envs/prod` are the environments: each calls the
  modules under `infra/modules/` and has a variable file of its own.
- `infra/envs/edge` is the CDN in front of all of them, applied on its own. It is not an
  environment.
- `bootstrap` holds the storage of the Terraform state.
