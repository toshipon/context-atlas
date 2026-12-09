---
id: adr-0106
date: 2026-11-30
---

# ADR 0106: What a file is for, first; its commits as its history; the sentences of inspect in Japanese

- Status: proposed. The owner asked for it after the fifth interviews of 2026-11-30 (Z1, items 4
  and 5), and has not reviewed this record. It changes ADR 0081 (where the page of a file says
  what the file is for) and ADR 0096 (the words of the command line in Japanese). No core
  principle of `docs/architecture.md` changes: nothing a source says is translated.
- Date: 2026-11-30
- Changes: ADR 0081, 0096.

## Context

Five people used `atlas` on `main` at `a050975`, on the synthetic multi-environment fixture (M)
and this repository (B).

- The page `#/entity/file:internal/wiki/architecture.go` of B began with
  「ファイル internal/wiki/architecture.go。」 and nothing more, for the third time in a row. ADR
  0081 records what a file is for (`claim:file:<path>/role`: its first comment, or the role of
  its directory, and `claim:file:<path>/declares`: the names it declares), and the page listed
  them among its claims, under 確定, with "Named in commit 6f07964: …" between them. A commit
  that names a file says when it was touched, not what it is.
- `atlas inspect file:infra/envs/prod/terraform.tfvars --lang ja` on M printed
  "File infra/envs/prod/terraform.tfvars.", "The imports of … were not analysed: …" and
  `[unknown]`; `inspect` of a value of a sensitive variable printed "db_admin_password is set in …
  to a value that is withheld because …" and `confirmed_fact`. The explorer says each of these in
  Japanese, by the patterns of `JAPANESE_PATTERNS` (ADR 0037); the command line had no copy of
  them.

## Decisions

1. **The head of a page says what the entity is for.** Where `claim:<id>/role` or
   `claim:<id>/declares` is about an entity, the head of its page shows them, each as a statement
   with its status and its evidence, under the name and before the description. They stay among
   its claims as well.
2. **What a commit says is history.** A claim whose ID holds `/named-in/` (the reference linker
   and the tracker write them for a commit that names a record) is listed under 履歴 (History)
   at the end of the claims of a page, and under no standing.
3. **The command line says the sentences of an extractor by the explorer's patterns.**
   `internal/terms/sentences.go` holds the same patterns as
   `packages/explorer/src/i18n/sentences.ts`, with two more on both sides, which both left in
   English: the entity of a line of a file of values ("db_admin_password as set in
   infra/envs/prod/terraform.tfvars.") is said 「infra/envs/prod/terraform.tfvars で設定した
   db_admin_password。」, and what a commit that names a record says ("Named in commit 6f07964:
   "…".") is said 「commit 6f07964 で名前が挙がっています：原文（英語）「…」」, the message a
   source's words.
   A pattern is matched only in a record an extractor asserted and of the kind it names, the
   narrowest first. `atlas inspect` says the description of an
   entity and the statements of its claims through them when the language is Japanese. A line
   of a claim, an entity, a relationship or a connection says its status in the words of
   `internal/terms` (`[確定した事実]`), and so does the line of the provenance of an entity. JSON
   is unchanged.
4. **The two copies are held to one file.** `go test ./internal/terms -update` writes
   `internal/terms/testdata/sentences.json`: every description and statement an extractor wrote
   into a golden data document of the explorer, with the pattern that says it and what it says.
   The Go test fails when the file is not what the patterns say, and
   `packages/explorer/test/sentences-conformance.test.ts` fails when the explorer says one of
   them differently.

## Left

- `atlas context` lists the statements of its claims as they were written; only their status is
  said in Japanese. The same call of `terms.SentenceInJapanese` would say them.
