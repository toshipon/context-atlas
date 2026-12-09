---
id: adr-0081
date: 2026-11-29
---

# ADR 0081: What a file is for, the roles first, commands to their code, and the reason on the page

- Status: proposed. The owner asked for each item (X3 of the interviews of 2026-11-29) and has
  not reviewed this record. The index of a project of code changes (a claim per file of Go,
  TypeScript or JavaScript, and an edge from code to the commands of its README), and the
  recorded outputs with it (ADR 0010). No core principle of `docs/architecture.md` changes:
  every new claim quotes or lists what a file says, and every new edge is an inference.
- Date: 2026-11-29
- Builds on: ADR 0010, ADR 0014, ADR 0024, ADR 0037, ADR 0055, ADR 0062, ADR 0063, ADR 0065,
  ADR 0075, ADR 0077.

## Context

On 2026-11-29 five personas used Context Atlas a third time, on `main` at 845d6dd, one of them
on Context Atlas itself (`atlas init --ignore-fixtures`, `"features": true`, `atlas index`).

- The Deep Dive of `internal/wiki/architecture.go` said "File internal/wiki/architecture.go."
  and that no claim about it is recorded. The directory has a claim of what it is for
  (ADR 0065); the file has none, and says nothing of what it declares.
- `atlas context "どのパッケージが何をしているか"` began with ADR 0076, a section of an
  evaluation and `AGENTS.md`. The claims `claim:dir:internal/*/role`, which answer the question,
  were in the frontier only.
- The wiki listed sixteen features, the commands the README shows (ADR 0055, 0062). The page of
  each said "README が使い方を示すコマンドです" and nothing else; its Deep Dive said that no
  relationship is recorded and its place was `.`. `atlas features atlas-impact` failed with
  "No feature is named atlas-impact". The card of the Overview named the main parts (`atlas`,
  `cli`, `agent`, …) without a word of what each is for.
- On the AWS Terraform fixture, the Deep Dive of `desired_count` showed its value and its
  reference. `atlas context` says for a question of why it is so "直接の答え：なし（理由の記録
  なし）"; the page did not, nor where a reason would be written.
- The trail of a Deep Dive read "Context Atlas [.] > context-atlas > 最上位のフォルダ", and the
  page of a command said "場所 .".

## Decisions

1. **A file says what it is for by its first comment.** The code structure keeps, as a fact of
   the document (`LinkInput.Facts`, ADR 0014), the first sentence of:
   - a Go file: the first comment before its package clause, whatever it begins with, but for
     a line of a build constraint or a directive (`//go:`, `// +build`) and a comment that
     begins with `Copyright` or `SPDX-License-Identifier`;
   - a file of TypeScript or JavaScript: a `/** … */` that is the first thing in the file and
     is followed by a blank line or an `import`. One followed by a declaration is that
     declaration's, and is not read.

   The claim `claim:file:<path>/role` says "Its file comment says: …" (or "Its package
   comment says: …" when a Go comment begins `Package <name>`), cites its lines and is a
   confirmed fact, as in ADR 0065.

   A file that says nothing of itself gets, instead, the role of its directory where one is
   recorded: "It is in <directory>, whose package comment says: …", citing the lines the claim
   of the directory cites; and the names it declares that other code can use (Go: the exported
   functions, types, variables and constants of the top level, not methods; TypeScript and
   JavaScript: what `export` declares by name), up to 8, in the order of the file but for the
   variables and constants of Go, which come after its types and functions:
   `claim:file:<path>/declares`, "It declares: A, B, C (12 in all).", citing the lines of the
   first 5. Nothing else is read, and no sentence is made up from the names.

   The readers are a table handed to the code structure (`domaincode.Options.FileDescribers`;
   `languages.GoFile`, `languages.EcmascriptFile`). A docstring of Python is not read yet.

2. **A question about the structure starts from the roles.** A question of `atlas context` (and
   of the `context` tool) without seeds asks about the structure when it holds a word of
   `query.asksStructure` (パッケージ, ディレクトリ, フォルダ, 構成, 役割, package, directory,
   folder, structure, layout; not a role or a module, which an IAM role and a module of
   Terraform are). Its seeds are then the directories of
   which a claim says what they are for (`claim:<dir>/role`), the shallowest first and then in
   the order of their paths, up to 40, before what search finds. The summary (ADR 0075) gains
   `roles`: the claims of what a directory is for in the context, in the order of the seeds;
   the text prints them first, one line each, "Roles (n):", and says how many of the seeds the
   budget left out ("Roles (16 of 40; the rest are in the frontier):"). The budget is not
   raised for it. A question of anything else is answered as before.

3. **A command of the README is implemented by the code named for it.** When no document names
   a feature and the README shows commands (ADR 0055, 0062), the features linker records that
   a file of code (`code:file` of an extension of `codeExtensions`) or a directory of code whose
   name, without its extension, is the word of the command `implements` it (core relationship),
   an inference (0.6) citing the line of the README and the file. Tests (named as ADR 0063
   names them) and the files every package has (`index`, `main`, `mod`, `__init__`, `lib`) are
   left out: `atlas index` is implemented by no file named `index.ts`.

   `atlas features <name>` finds a command by its name (`atlas impact`), the end of its
   identifier (`atlas-impact`) or its word (`impact`), and says its line of the README and the
   code that implements it; the JSON of a command gains `code`. The page of a command in the
   wiki lists that code under 実装しているコード (推定), and the card of the Overview says, for
   each main part that is one directory, what a claim says it is for.

4. **The page of a setting or a resource says whether a reason is recorded.** At the head of the
   Deep Dive of a record of the core type `configuration` or `resource`, the explorer says what
   `atlas context` says for a question of why: 理由の記録：あり, with the claims, when a
   `confirmed_decision` is about the record; otherwise 理由の記録：なし, and where to write
   one: a decision record (in the directory where most of the project's decision records are,
   when the index records any), or a comment next to the lines that set it: the line of its
   evidence and those of the settings its value comes through (`references`, `depends_on`), up
   to four. The explorer names no format of a file (ADR 0006): a file of values is named when
   it is one of those lines.

5. **A place of `.` is not shown.** The trail of a Deep Dive does not say where an entity is when
   that is the top directory, and the facts of a Deep Dive leave out 場所 then: the top folder
   is where everything is.

## Consequences

- The recorded outputs of the command line, and the digests of the indexes of generated
  projects and of this repository, are written again where a file of Go, TypeScript or
  JavaScript is indexed and where a README shows commands.
- The Deep Dive of a file says what it is for, or what its directory is for and what it
  declares. The new sentences are shown in Japanese by patterns of `JAPANESE_PATTERNS`
  (ADR 0037).
- `internal/domaincode/languages`, `internal/domaincode`, `internal/domainfeatures`,
  `internal/query` and `internal/cli` hold decisions 1 to 3 to tests that fail without them;
  `packages/explorer/test` holds decisions 3 to 5.
