---
id: adr-0096
date: 2026-11-30
---

# ADR 0096: One table of the words of a record in Japanese, and a quote in English said to be one

- Status: proposed. It is implemented; the owner has not reviewed it. No core principle of
  `docs/architecture.md` changes: `internal/core` names no word of a domain, and what a source
  says is still never translated (ADR 0019, ADR 0037).
- Date: 2026-11-30
- Builds on: ADR 0019 (Japanese), ADR 0037 (sentences an extractor writes), ADR 0070 (no English
  left in Japanese), ADR 0079 (the lines of a drawing), ADR 0084 (impact to paste), ADR 0087
  (the types of relationship in the words of the page).

## Context

On 2026-11-30 five personas used `main` (`cb20b35`) in Japanese, on the AWS fixture, the
multi-environment fixture and this repository. All five said the Japanese could not be shown to
a customer or an auditor as it is:

- `atlas status --lang ja` said 「ギャップ：unknown 0 件、conflict 2 件、insufficient_evidence 0 件…」.
  The explorer says the same kinds as 不明, 矛盾, 確かめられない根拠.
- The words of a type of relationship were written four times (`packages/explorer/src/i18n/ja.ts`
  twice, `internal/wiki/markdown.go`, `internal/cli/japanese.go`), and the command line said them
  as the end of a verb with nothing before it: 「経由：と食い違う（矛盾）」.
- The overview and `#/gaps` of the multi-environment fixture said 「module.dns は not read from a
  directory of this source. What it declares, and what its outputs are, is not recorded。」 three
  times: the general pattern `setting-is` ("X is Y.") came before `module-not-read` and took the
  sentence first.
- `ATLAS_LANG=ja` was not read; the draw.io file and the wiki written with `--lang ja` kept their
  legend, their note and their notice in English; a page of the wiki showed `&lt;file&gt;` inside a
  span of code.
- What a source wrote in English (the title of an ADR, a package comment, the lines of evidence)
  stood in a Japanese page as if the page said it.

## Decisions

1. **One table.** `internal/terms` holds the Japanese word of a status, a kind of gap, a type of
   relationship (the core types and those a vocabulary adds, by the name after its prefix), a
   type of entity (the core types and the types of the domains that are not a provider's
   resource) and a family of resources. The command line (`status`, `impact`), the draw.io file
   and the wiki take their words from it; the explorer takes them from
   `packages/explorer/src/i18n/terms.ts`, which `go test ./internal/terms -update` writes from the
   table and a test holds to it, since the explorer imports only its own files. A word that is
   not in the table is shown as it is written. English is unchanged.
2. **A relationship is a noun.** A line of `impact` says what leads to a dependent as
   「経由：<関係>の関係（<状態>）」: 「経由：矛盾の関係（矛盾）」, 「経由：一部の関係（確定した事実）」.
3. **A sentence of an extractor is said whole, once a module.** A test reads every data
   document of `packages/explorer/test/golden/` in Japanese and fails on four English words in a
   row that a pattern left outside what it quotes (decision 6). On the overview and `#/gaps`, the
   unknowns of the modules (and of the stacks) that are not read are said in one sentence
   「モジュール dns・keyvault は読んでいないため、宣言と出力は記録されていません（infra/envs/dev・…）。」
   with the directories that call them, the records folded under it on `#/gaps`.
4. **The language of a run.** `ATLAS_LANG` comes before `LC_ALL`, `LC_MESSAGES` and `LANG`;
   `--lang` comes before all of them. What the command line says of its own (`--help`, the
   errors of `projects add`, of `--confirmed-only`, of `serve`, the lines of `export`) is in
   Japanese when the language is; the draw.io file says its legend, its note and the words of a
   line, the families of a box and the names of its pages in Japanese, and the wiki its notice
   and the family under a box. In Markdown, a span of code (a run of backticks closed by the
   next run of the same length) is not escaped; outside one every backslash and backtick is.
5. **A quote in English is said to be one.** On a Japanese page, prose of a source that has no
   Japanese in it (the title of an entity, a description or a statement no pattern says, what a
   README or a package comment says inside a sentence of an extractor, the lines of evidence) is
   shown as it came as 原文（英語）「…」, the form the quiz uses (ADR 0097); the title of an entity
   and the quoted lines carry `lang="en"`, and the summary of quoted lines says 原文（英語）. A
   name, a path or a value (no two words in a row) is not marked. Nothing is
   translated. `atlas summarize` keeps no explanation of the title of a decision or of the role of
   a directory today, so nothing is shown before the quote; no new kind of explanation is made for
   it here.
6. **The narrowest pattern says a sentence.** Of the patterns that match a sentence, the one that
   takes the fewest characters says it, whatever their order, and a pattern may decline what it
   took (a reason of a withheld value it does not know). The reasons a value is not repeated, a
   value in a file of values, and the `removed`, `import` and `moved` blocks get patterns.

## Left

- A one-line summary of an ADR or of a package comment is not a kind of explanation; when one is
  added, decision 5 shows it first.
