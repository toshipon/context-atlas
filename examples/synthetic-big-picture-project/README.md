# Synthetic big-picture fixture

A made-up service, "ミライ資産ノート" (Mirai), kept as a workspace of two repositories side by
side, in the shape of a real project whose generated summaries missed the big picture (ADR 0029).
Nothing here describes a real system, account or person.

- `source/mirai-infra/` is Terraform for Azure: two environments under `env/` that call eleven
  modules under `modules/`: Front Door with a WAF policy, API Management, Container Apps, Service
  Bus, PostgreSQL, Redis, Key Vault, a managed identity, monitoring, the network, and the job that
  imports exchange rates with its storage.
- `source/mirai-docs/` is a repository of Japanese documents named for the features of the
  service, in the shape of the owner's: `02_要件定義/<分類>要件_<機能名>要件定義書.md` (14, among
  them a requirements document of the common API of 14 sections of details: authentication,
  `User-Agent`, status codes), `03_設計/<分類>設計_<機能名>設計書.md` (10, and
  `非機能要件_システム構成.md`), an empty `01_全体/`, `adr/`, and a README that lists `make`
  commands, which are the work of the repository, not features of the service.
- `ground-truth/big-picture.json` says, by hand, which facts a summary of the project and an
  explanation of its architecture must contain to give the big picture, each with the terms that
  state it and where it is written.
- `ground-truth/features.json` says, by hand, the 15 features and foundations the documents name,
  with their documents, parts, entry points and the components their documents name.
- `ground-truth/overview-rubric.json` asks four questions someone new to the project has three
  minutes for, with the facts each answer needs.

The tables were written from the files, never by running the code they measure, and are not
edited to make a number come out. `internal/integration/big_picture_fixture_test.go`,
`features_fixture_test.go` and `tests/e2e/overview-rubric.e2e.ts` measure against them, and
`docs/measurements/big-picture.md` says what was measured. The first shape of this fixture (one
long API requirements document and one batch design, commit `bd75f3c`) reproduced the owner's
two observations; the numbers of both shapes are there.
