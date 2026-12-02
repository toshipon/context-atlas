# Tsumiki platform (synthetic)

Terraform for a made-up service on Azure. Two environments, `env/dev` and `env/prod`, call the
same three modules under `modules/`: `network`, `monitoring` and `app`.

Each environment sets its own values in `terraform.tfvars`. Decisions are recorded under
`docs/adr/`. The reasons for single settings are written as comments next to them, with the
number of the work item that asked for the change.
