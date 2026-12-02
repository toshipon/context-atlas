# Environment roots beside modules and an unrelated root

What ADR 0025 changed, measured on `examples/synthetic-multi-environment-project` against its
hand-written ground truth (`ground-truth/environments.json`), and on the two projects in several
environments the explorer was already tested with.

```sh
node docs/measurements/multi-environment.js .            # after: this tree
git archive 994b248 packages/explorer/src | tar -x -C /tmp/before
# copy packages/explorer/test/golden/multienv.data.json and the ground truth into /tmp/before
node docs/measurements/multi-environment.js /tmp/before  # before: the explorer of 994b248
```

Both read the same data document (`packages/explorer/test/golden/multienv.data.json`, written by
`go test ./internal/integration -run ExplorerDocuments -update`). The numbers are counts over a
fixed document, so one run each is the measurement; they do not vary between runs.

## The fixture

| Directory                                           | What it is (ground truth)                                    |
| --------------------------------------------------- | ------------------------------------------------------------ |
| `infra/envs/dev`, `stg`, `prod`                     | environments: each calls modules, has a variable file        |
| `infra/envs/edge`                                   | a CDN root beside them, applied on its own                   |
| `bootstrap`                                         | the root of the state storage                                |
| `infra/modules/network`, `monitoring`, `app`, `waf` | modules the environments call by path                        |
| `infra/modules/dns`, `keyvault`                     | modules called by a pinned reference (`git::…`), not by path |
| `infra/modules/storage`                             | a module nothing calls                                       |

`enable_overseer` is passed to the monitoring module by stg and prod and not by dev; dev declares
the variable and uses it nowhere; only prod's variable file sets it. `log_retention_days` is not
declared in dev, and is set by the variable files of stg and prod.

## Environments

|                                    | Before (994b248)                                                              | After                         |
| ---------------------------------- | ----------------------------------------------------------------------------- | ----------------------------- |
| Directories taken for environments | 7: dev, edge, prod, stg, dns, keyvault, storage                               | 3: dev, prod, stg             |
| Precision                          | 3/7 = 0.43                                                                    | 3/3 = 1.00                    |
| Recall                             | 3/3 = 1.00                                                                    | 3/3 = 1.00                    |
| Families                           | `infra/envs` [dev, edge, prod, stg], `infra/modules` [dns, keyvault, storage] | `infra/envs` [dev, prod, stg] |
| Named as applied on its own        | —                                                                             | `infra/envs/edge`             |

Why: dns, keyvault and storage are called by nothing in the index and declare the same names, which
was all ADR 0022 asked for; now a segment `modules` rules them out. edge declares `var.location`
and a resource group like the environments, which made it their counterpart; now it shares 2 of
its 7 declarations with each of them (the environments have 14, 16 and 18), far below half, and
is alike with none. dev and prod share 14 of prod's 18.

## The page of the family

|                                                                              | Before                                                             | After                                           |
| ---------------------------------------------------------------------------- | ------------------------------------------------------------------ | ----------------------------------------------- |
| Rows (all families)                                                          | 11                                                                 | 7                                               |
| Marked "differs"                                                             | 7                                                                  | 4                                               |
| Of them, false (same by the ground truth, or no setting of the environments) | 3: `local.tags`, `output.resource_group_name`, `var.frontdoor_sku` | 0                                               |
| Listed apart as declared in only some environments                           | 0                                                                  | 1: `var.log_retention_days` (only in prod, stg) |

`local.tags` and `output.resource_group_name` read the same in dev, stg and prod; they were marked
because edge does not declare them. `var.frontdoor_sku` is declared by edge alone. The 4 marked
after are `var.address_space`, `var.app_replicas`, `var.enable_overseer` and, among the two
environments that declare it, `var.log_retention_days`: the four the ground truth says differ.

## What a cell says

The five settings of the ground truth in three environments: 15 cells. Before, no cell had a
state (the one `absent` cell said "Not declared here."); after, every cell has the state the ground
truth names (15 of 15), with the record that sets it or the declaration that is left.

The row `var.enable_overseer` on the page of the family, as the page shows it (text of the cell):

| Environment | Before                                                                                                        | After                                                                                                                                                                                                                |
| ----------- | ------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| dev         | `var.enable_overseer defaults to false.` (variables.tf)                                                       | `Not set in this environment. Its declaration says: var.enable_overseer infra/envs/dev` — `var.enable_overseer defaults to false.` (infra/envs/dev/variables.tf:17-20) — `Nothing in this environment refers to it.` |
| edge        | `Not declared here.`                                                                                          | (not a column)                                                                                                                                                                                                       |
| prod        | `enable_overseer is true in infra/envs/prod/terraform.tfvars.`, then `var.enable_overseer defaults to false.` | `Set in this environment:` `enable_overseer is true in infra/envs/prod/terraform.tfvars.` (terraform.tfvars:6)                                                                                                       |
| stg         | `var.enable_overseer defaults to false.`                                                                      | `Not set in this environment. Its declaration says: var.enable_overseer infra/envs/stg` — `var.enable_overseer defaults to false.` (infra/envs/stg/variables.tf:17-20)                                               |

The module's variable (`config:infra/modules/monitoring/var.enable_overseer`) in dev, which
passes nothing to the module, now says "Not set in this environment" with the module's own
declaration and its default (infra/modules/monitoring/variables.tf:17-21); in stg it names the
variable of stg that is passed, and its default.

## The other projects in several environments

| Project                          | Families before and after                                              | Rows marked "differs", before → after |
| -------------------------------- | ---------------------------------------------------------------------- | ------------------------------------- |
| Azure fixture                    | `env` [dev, prod], the same                                            | 15 → 6                                |
| Large synthetic project, scale 1 | `aws/env` [dev, prod, stg], `azure/env` [dev, dr, prod, stg], the same | 10 → 10 and 13 → 13                   |

In the Azure fixture the 9 rows no longer marked are those declared in prod only (`import`,
`moved`, `removed`, `output.app_identity_principal_id`, `var.allowed_source_ranges`,
`var.container_apps_sizing`, `var.deploy_client_secret`, `var.ops_contact`) and
`var.enable_vault_diagnostics`, declared in dev only: they are listed apart. The 6 still marked are
the 6 that were marked among the settings both environments declare (`local.tags`,
`var.address_space`, `var.cost_center`, `var.log_retention_days`, `var.shared_key_vault_name`,
`var.shared_resource_group_name`). In the large project every environment declares every
setting, so nothing moved.

## What holds the numbers

`packages/explorer/test/places.test.ts` (the environments and families of the fixture, and the
families a configuration names) and `packages/explorer/test/multienv.test.ts` (the state of
every cell of the ground truth, the settings that differ, those listed apart, the words in both
languages) fail if they move.
