---
id: adr-0175
date: 2026-12-03
---

# ADR 0175: The details of the seventh interviews: drawings, pages and features

- Status: proposed. The owner asked for these after the seventh interviews of 2026-12-02 (W4) and
  has not reviewed this record. No core principle of `docs/architecture.md` changes: everything
  added is said as what a record or a line states, or as an inference that says it is one.
- Date: 2026-12-03
- Builds on: ADR 0025, ADR 0034, ADR 0074, ADR 0081, ADR 0096, ADR 0115, ADR 0125, ADR 0173.

## Context

- On M (the multi-environment fixture, with prod calling its own copy of `infra/modules/keyvault`),
  `inspect` of `module.dns` and the gaps of the explorer said only that the module is not read;
  `git::https://…//infra/modules/dns?ref=v1.4.0` was never said. `atlas impact
infra/modules/keyvault` said 「影響する環境：prod」 and nothing of dev and stg.
- On context-atlas itself (B), `atlas features` said 「記録なし」 for `atlas init`, `index` and
  `status` four times in a row: no file is named for those words, though each command is defined
  with `usage: "atlas init …"`.
- The page of `internal/cli/ask.go` opened with the description of its package, cited at
  `internal/cli/args.go:1-2`, and the list under it said that nothing was recorded; `` `atlas` ``
  in the sentence broke the text into a column.
- The wiki of B said 「出典がその後変わっています」 on 19 pages and the Overview, and never which.
- The line of the security group was 「TCP 5432（推測）」 in the drawing and
  「TCP 5432・aws_security_group.db が許可（推測）」 in its title and in the wiki; a box said
  `ecs_service` over `api`; a box whose setting a runbook contradicts looked like any other;
  a drawing by resource cut by a limit said "Cut by …" in English.
- 「セキュリティグループ」 found two settings before `aws_security_group.db`, all three scoring the
  same, and said it found them through "securitygroup".

## Decisions

1. **Where a module is fetched from.** A module call whose `source` is `git::<repository>//<path>?ref=<ref>`
   is said by `inspect` in one line, "Fetched from: the repository …, path …, fixed at v1.4.0"
   (「取得元：リポジトリ …、パス …、固定版 v1.4.0」), read from the value claim of `source`
   (`terraform.RemoteSourceOf`). The data document holds them as `remoteModules`, and the gaps say
   them under the modules that are not read: the explorer names no source system (ADR 0006).
2. **What an impact leaves out.** An impact of a directory, a file or an entity under the path a
   remote source names says the environments that call that source instead, apart from those it
   reaches: 「dev・stg はリモートの固定版（v1.4.0）を参照しているため対象外」;
   `environments.notReached` in `--json`. It is said only when the paths agree; whether the
   remote repository is this one is not known, and nothing more is claimed.
3. **A command is implemented by the code that says its usage.** Without a document of features
   (ADR 0115), a file of code whose line says `usage: "<program> <word> …"` implements the command
   `<program> <word>` of the README, an inference citing that line. The linker keeps the program,
   the word and the hash of each such line through the facts of the run (`LinkInput.Facts`), so
   that an update writes what a full rebuild writes.
4. **The page of a file says first what the file does.** A file that says nothing of itself is
   said first by the commands it implements, 「atlas ask を実装するファイル（推定）」, before the
   description of its package (which keeps saying whose it is); the list of what is said of it says
   nothing is recorded only when the head says nothing either; a piece of code stays in its
   sentence.
5. **A stale explanation names what changed.** `changedSources` of an explanation in the data
   document lists the documents whose cited lines changed, cannot be read or are gone; the wiki and
   the explanations name them next to the note. A full rebuild of what did not change changes no
   source (`TestAnExplanationSaysWhichOfItsSourcesChanged`).
6. **A drawing says what the wiki says.** The words of a rule on its line are the words of its
   title and of the wiki, on two lines where one is too wide (ADR 0125 drew what it lets through
   only); a box of a resource says its type and name in the order of its address
   (`aws_ecs_service` over `.api`, the provider no longer dropped); a box whose record or setting
   is contradicted is drawn with the dash and the mark of a disputed record; the line of a drawing
   cut by a limit is said in Japanese.
7. **A resource of the kind a search names comes first among equals.** Of hits that score the
   same for a reader, one whose type a term names comes first, in search and in the explorer
   alike; the score is not changed, so no measured rank moves. A word of the vocabulary found
   joined is said as the table writes it (「セキュリティグループ → security group」).

## Consequences

- The data documents of the multi-environment fixture hold `remoteModules`; the explorer page and
  its size and hash in the recorded outputs change, and were recorded again with `-accept`.
- The recorded outputs of searches are unchanged: decision 7 orders only hits of equal score.
