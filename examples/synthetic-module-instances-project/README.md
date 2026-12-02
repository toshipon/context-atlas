# Synthetic module-instances project

A synthetic project for ADR 0028. Every name and value is invented.

Terraform for Azure in three environments (`infra/env/dev`, `stg`, `prod`) that call 31 modules
of `infra/modules` 25, 39 and 44 times. Several modules are called more than once under names
that differ by a suffix (`action_group_critical`, `action_group_dev_team_warning`), and some
names are near one another (`network` and `networking`, `cost_budget` and
`cost_management_budget`, `storage_account` and `storage_account_flowlogs`), as in a real
project whose module calls were named one at a time. `source/docs` holds a short specification
in Japanese.

`ground-truth/groups.json` was written by hand from the table of what each module declares: the
box a reader would draw for each module call, and its family. The test of
`internal/integration/module_instances_fixture_test.go` measures the components against it;
`docs/measurements/module-instances.md` records the numbers.
