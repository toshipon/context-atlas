# Synthetic workspace fixture

A made-up service, "Nagare", kept as a workspace: two repositories side by side and no README at
the top. Nothing here describes a real system, account or person. It stands in for a project
whose Overview showed nothing for what it is for and what it can do (ADR 0026).

- `source/nagare-infra/` is an infrastructure repository: Terraform for Azure, four modules under
  `modules/` (network, container apps, database, monitoring) and two environments under `env/`
  that call all four. Its README is written in Japanese and has nothing under its title: what it
  is for is in `## 概要`, and its design principles in `### 設計原則` under
  `## モジュール設計方針`. It has no section about what it can do and no commands.
- `source/nagare-docs/` is a documentation repository: a README with a title and
  `## ドキュメント執筆ルール` and nothing about what it is for, a decision record in `adr/` and a
  design document.
- `ground-truth/documents.json` holds, by hand, what the READMEs say (the projects, what each is
  for, the principles with their lines), the decision record, the resources of each module with
  the group the Azure vocabulary gives its type (`null` for a type the vocabulary does not
  declare), and the environments with the modules they call.

The tables were written from the files, never by running an extractor, and are not edited to
make a number come out. `internal/integration/workspace_fixture_test.go` measures the index
against them, `packages/explorer/test/views.test.ts` measures the Overview of its data document,
and `docs/measurements/workspace.md` says what was measured.
