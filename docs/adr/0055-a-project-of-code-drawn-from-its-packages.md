---
id: adr-0055
date: 2026-11-29
---

# ADR 0055: A project of code drawn from its packages, its commands as features, decisions said in a sentence

- Status: proposed. Implemented; the owner has not reviewed it. No core principle of
  `docs/architecture.md` changes. It adds a third source of the drawing of the wiki (ADR 0039, 0045) and a subject of `wiki-section`, and changes what every explanation is told (ADR 0027).
- Date: 2026-11-29
- Builds on: ADR 0027, ADR 0029, ADR 0035, ADR 0039, ADR 0042, ADR 0045.

## Context

The owner ran Context Atlas on this repository (a clean clone of `main` at e570f1d, `init
--ignore-fixtures`, `sections`, `agentExtraction` and `features` on, `index`, `summarize` with
`claude -p`, `explore --lang ja`). A project with many design documents reads well; a project that
is mostly code and draws no figure of itself did not:

1. No drawing. The overview had no context of the system, and the page of the architecture showed
   the headings 層ごとの流れ and システムの構成図 over nothing: no document draws the system and no
   infrastructure declares it, the two sources the drawing had.
2. No features. 4 機能 had no page and the overview no list of them: no document names a feature,
   while the README shows sixteen commands, recorded as capabilities.
3. The decisions were raw English Markdown on the page in Japanese: `**`, backticks, bodies cut
   in the middle, and "This decision record has no context section…".
4. The summary began with 「最初の領域はインフラストラクチャ・アズ・コードで…」: what the tool is
   came only in the second section. The model had written 「`Context Atlas` は…のプラットフォーム
   です」 first, and the check dropped it (`term_not_in_cited_lines`): it cited line 3 of the README,
   and the name is on line 1. The summary also repeated the README's status, 「モデルは呼ばれず」,
   which ADR 0027 and 0048 had made untrue.

## Decisions

1. **Without a drawing of a document or of the infrastructure, the wiki draws the code**
   (`architecture.source` is `code`, `internal/wiki/code.go`). A box is a package (a directory,
   or a package a manifest declares); packages whose names share five letters or more are one box
   (`source (7)`, `domain (7)`, `agent (3)`). Tests, fixtures, examples and tools are left out by
   their names, and so is what no program reaches when a program is known (`cmd/`). The layers
   are named in the words of the page (`named`): コマンドと入口 (the programs and packages named
   `cli`, `mcp`, `serve`…), 処理, 中核 (a package named `core`, `domain`, `model`…), 保存と外部との
   接続 (`storage`, `store`…, and the packages named `source`, `adapter`, `client`…), and 共通の部品
   (what many use and that uses nothing but such packages), which is listed apart like the parts
   of operations. Eight boxes of 処理 are shown, the most connected, and one box for the rest.
2. **Who uses it and what it reaches are read from names, by a table** (`outsideNames`): a
   developer runs a program under `cmd/`, an agent talks to a package named `mcp`, a package
   whose name holds `github`, `jira`, `confluence`, `gdrive`… reaches that service, and one named
   like `agentcmd` or `agenthttp` a model. The drawing says so in its caption: an inference.
3. **An arrow is an import, and none is drawn that another way draws.** Arrows between boxes are
   reduced transitively (never through the box of the rest): `cmd → store` goes when `cmd → api →
store` is drawn. An import carries no words.
4. **A heading of the page of the architecture is shown only over what it heads.**
5. **Without features a document names, the commands the README shows are the features of the
   wiki**: capabilities named by a program and a word, the program shared by two of them at least,
   each once, in the order of the README. Their page says it is a command the README shows; the
   page of features says that no document names features.
6. **The main decisions are said in one or two sentences** (`wiki-section`, subject
   `decisions`): the six that other records refer to the most, decided before proposed, each
   with the lines of its decision and of its context, in the language asked, under the check of
   every explanation. The page shows them and folds the rest by their titles. Without what a
   model wrote, the page lists the titles, and only a page in English adds what each decided,
   without its Markdown: what a record says is not translated.
7. **The summary names the service first.** The project task asks to cite the line of the title
   that names it; the overview begins with a sentence of the summary that names the project, or
   borrows the first such sentence of the overview, which the overview then leaves out.
8. **The later of two excerpts is followed.** Every explanation is told that where excerpts
   disagree about what the project is or does now, the later one is followed (a decision record
   over a README's status, a higher number or a later date over an earlier one), and that a
   status a later excerpt contradicts is never repeated; when it cannot tell, it says the excerpts
   disagree. The summary of the project is told the twelve latest decisions (`facts.decisions`).
   This is asked of a model, not checked: a check that knows which of two lines is later would
   need dates the index does not keep.
9. **`atlas index` asks no model**, as before (ADR 0027): "Agent extraction: not run … no model
   provider" stays true of the binary, and nothing above needs it. The README's status was also
   corrected.

## Measured

This repository, explored by the same steps before (e570f1d) and after (this branch), with
`claude -p`; pictures in `docs/screenshots/dogfood-0055/`:

| What                          | Before                                                | After                                                                                            |
| ----------------------------- | ----------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| First sentence of the summary | 「最初の領域はインフラのコードで…」                   | 「Context Atlas は、複雑なプロジェクトを理解するためのローカルファーストのプラットフォームです」 |
| Stale status in the summary   | 「いまは非公開で開発の途中にあり、モデルは呼ばれず…」 | absent (once with the README unchanged, and with it corrected)                                   |
| Context of the system         | none                                                  | developers, agents; a model, GitHub, Jira, Confluence, Google Drive                              |
| Containers                    | two empty headings                                    | 16 boxes in 4 layers inside the boundary, 3 shared listed apart                                  |
| 4 機能                        | no page                                               | 16 commands, each a page with a sentence a model wrote                                           |
| Design decisions              | 8 raw English bodies                                  | 6 decisions in 1–2 Japanese sentences, cited; 48 folded by title                                 |
| Explanations                  | 7 asked, 89 of 104 sentences kept                     | 25 asked, 162 of 186 kept (2 min 46 s)                                                           |

Asked of each picture, as a newcomer in three minutes: what the tool is, who uses it, its main
features, how it is built. Before, one of four from the first screen (who uses it, in prose), what
it is in the second section, the features in prose only and no drawing. After, four of four from
the first screen and the drawing below it.

The fixtures: the big-picture fixture (a project of many documents) draws as before; its wiki
plans 31 pages (one more: the decisions) and the multi-cloud fixture asks 22 explanations. The
module-instances plan is 71,398 tokens, 4,800 more: the rule of decision 8 on every prompt. The Go
fixture is drawn from its packages (`internal/integration/code_drawing_test.go`).

## Left

- In the containers of this repository the line from `agent` to the model passes over the box of
  the rest; the limits of `maze.test.ts` hold the fixtures, not this drawing.
- Which eight boxes of 処理 are shown is decided by how connected they are: `learning` is in the
  box of the rest.
- The table of names (decisions 1 and 2) is English words of package names; a project that names
  its packages otherwise is drawn with fewer layers and no one outside.
