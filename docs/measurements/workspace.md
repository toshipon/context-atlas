# Workspace: what the fixture measures

`examples/synthetic-workspace-project` is a made-up service kept as a workspace: an
infrastructure repository (`nagare-infra/`, Terraform for Azure, four modules and two
environments, a Japanese README with nothing under its title, `## 概要` and `### 設計原則`) and
a documentation repository (`nagare-docs/`, a README with a title and `## ドキュメント執筆ルール`
only, a decision record, a design document), side by side, with no README at the top (ADR 0026).
`internal/integration/workspace_fixture_test.go` measures the index against tables written by
hand (`ground-truth/documents.json`); it fails when a number moves.

```sh
go test ./internal/integration -run TestWorkspaceFixture -v
pnpm exec vitest run packages/explorer/test/workspace.test.ts
pnpm exec vitest run --config vitest.e2e.config.ts tests/e2e/workspace.e2e.ts
```

## Before and after

Before: `origin/main` at `994b248`, built and run on the same fixture with the same
configuration (one filesystem source at the root). After: this change.

| Measure                                                                   | Before  | After   |
| ------------------------------------------------------------------------- | ------- | ------- |
| Projects of the workspace, of 2                                           | 0       | 2       |
| Projects with the name, the purpose, its lines and the standing right     | 0       | 2       |
| Purposes not recorded, of 1, with an unknown claim that says so           | 0       | 1       |
| Principles extracted as decisions / right (text, line, inference), of 6   | 0 / 0   | 6 / 6   |
| Decision records with the standing of the tables, of 1                    | 1       | 1       |
| Resources of the modules: extracted / of the group the tables give, of 13 | 13 / 13 | 13 / 13 |
| Module calls of the environments extracted, of 8                          | 8       | 8       |
| Records confirmed that the tables leave unconfirmed                       | 0       | 0       |

What the numbers rest on:

- **Projects.** Before, a project was made only of a README at the root of a source, and the
  fixture has none. After, each repository's README names a project, as an inference.
- **Purpose.** The infrastructure README's purpose is the paragraph of `## 概要` (lines 5-6),
  cited with the title. The docs README says nothing about what it is for, and the index says
  so in a claim with status `unknown`; the Overview says 記録なし / Not recorded and what to
  write.
- **Principles.** Three items of `### 設計原則` (inside `## モジュール設計方針`, read once) and
  three of `## ドキュメント執筆ルール`. None is confirmed: a README states a rule, not that it
  was decided.
- **Groups.** Ten resources are of a type the Azure vocabulary declares, and their group is the
  vocabulary's; three (`azurerm_subnet_network_security_group_association`,
  `azurerm_postgresql_flexible_server`, `azurerm_postgresql_flexible_server_database`) are of no
  group, as the tables say, and the Overview names them instead of counting them in a group.

## The Overview

`packages/explorer/test/workspace.test.ts` reads the Overview of the fixture's data document
(`packages/explorer/test/golden/workspace.data.json`, written by the command line) against the
same tables: the two projects and the one notice of a purpose not recorded; under the
infrastructure project the four modules, each with the counts per group the tables give
(network: Network 4 and one of no group; container_apps: Compute 2, Security 1; database:
Network 1 and two of no group; monitoring: Monitoring 2), each linking to a record with evidence
and used by dev and prod; the environments `nagare-infra/env` (dev, prod); three principles under
it, and three principles and the decision record under the docs project. The same is read in
Japanese.

`tests/e2e/workspace.e2e.ts` indexes the fixture with the command line, opens the explorer in
Chromium in English and in Japanese, reads the same from the page, follows a module to its
record and its evidence, and writes pictures of the two parts, kept in
`docs/screenshots/workspace/`.
