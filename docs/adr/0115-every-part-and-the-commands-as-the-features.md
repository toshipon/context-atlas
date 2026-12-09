---
id: adr-0115
date: 2026-11-30
---

# ADR 0115: Every part, the most depended on first, and the commands as the features

- Status: proposed. The owner asked for each item (Z5 of the interviews of 2026-11-30) and has
  not reviewed this record. The index does not change, nor any principle of
  `docs/architecture.md`: every new line is read from records the index already holds, and each
  is said to be an inference where it is one. Whether `"features"` is on by default is left as it
  is: the owner is being asked.
- Date: 2026-11-30
- Changes: ADR 0081, decisions 2 (the roles, up to 40, cut by the budget) and 3 (what the page of
  a command lists); ADR 0062 (the count of `atlas features` of a project of code).

## Context

On 2026-11-30 five personas used Context Atlas a fifth time, on `main` at a050975, one of them on
Context Atlas itself (`atlas init --ignore-fixtures`, `"features": true`, `atlas index`). A
question asked three times in a row, "which package does what, and what breaks where I change
it", had no answer:

- `atlas context "どのパッケージが何をしているか"` said "役割（40 件中 17 件。残りは打ち切った先に
  あります）" and stopped at `internal/domainlibrary`: the roles were the shallowest directories in
  the order of their paths, up to 40, and the budget cut them. `query`, `pipeline`, `mcp` and
  `serve` were not shown. After them came hundreds of identifiers of files and documents.
- The card of the Overview named six main parts, two of each layer, and the part `source` (four
  packages in one box) without what it is for; the counts beside it said 36 parts.
- `atlas features` said "機能の名前を持つ文書がありません。README が示すコマンド（17 件）" with
  `count` 0, and each command was a line of the README and nothing else.

## Decisions

1. **A question about the structure lists every part.** `query.Parts` are the directories a claim
   says what they are for (`claim:<dir>/role`), every one, ordered by how many other directories
   import them (a `code:imports` edge from a file of one to the other or to a file of it), then
   the shallowest, then by path. The seeds of such a question are the first 40 of them. The
   context gains `parts` (`id`, `name`, `role`, `statement`, `dependents`), which the budget does
   not cut. The text prints every part one line each, "Roles (52, the most depended on first):",
   with "(34 depend on it)" after a name; the rest of the context (what refers to the parts,
   what else it holds, what the budget left out) is counted by kind, directories, files,
   sections of documents, decision records and others, and `--json` lists it. A question of
   anything else is answered as before.

2. **The commands of a README are the features of a project of code.** When no document names a
   feature, `atlas features` counts the commands the README shows as the features (`count`), and
   each command says, beside the code named for it (ADR 0081): the packages, the directories of
   that code; the tests, files of tests (named as `codeName` leaves them out) whose name holds the
   word of the command as a word of its own (`serve_test.go`, `cli_serve_test.go`), up to 8; the
   decision records with a relationship to the command or to that code, or whose title names the
   command, the most related first, up to 5. All are read from the graph when asked; each is an
   inference. A command none of these is recorded for says so, and that no file or directory of
   code is named for its word.

3. **The page of a command in the wiki says the same.** A page of the wiki whose subject is a
   capability has `command` (`packages`, `files`, `tests`, `decisions`, by IDs), which the plan
   of the wiki (`internal/wiki`) takes from decision 2. The explorer and the Markdown of
   `atlas export --format wiki` draw four sections from it, each "記録なし" when empty.

4. **The card of the Overview lists every part of a drawing of the code.** For a drawing whose
   `source` is `code`, the card lists every package the boxes stand for, one line each (a box of
   several packages, each of them, by the directories its records name), with what the claim of
   the directory says, or "説明の記録なし（書くなら package のコメントに）". Past 12 lines they
   are folded by layer. A drawing of documents or of infrastructure is listed as before.

## Consequences

- `internal/cli` (`TestAQuestionAboutThePackagesListsTheirRolesFirst`,
  `TestTheCommandsOfTheReadmeAreTheFeatures`) and `packages/explorer/test/commands.test.ts` hold
  each decision to a test that fails without it.
- The statements are still the English of the source. A Japanese line of what a package is for,
  and of the title of a decision record, is the subject of ADR 0120.
- Five commands of this repository (`init`, `index`, `status`, `export`, `doctor`) are
  implemented by no file named for them; they say so.
