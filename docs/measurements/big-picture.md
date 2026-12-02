# The big-picture fixture

What `internal/integration/big_picture_fixture_test.go`, `features_fixture_test.go` and
`tests/e2e/overview-rubric.e2e.ts` measure on `examples/synthetic-big-picture-project` (ADR
0029). Deterministic: one run says it all. No model was called; the fake provider stands in.

The fixture is a workspace of two repositories in the shape of the owner's project, with names
of its own: `mirai-infra`, Terraform for Azure in two environments calling eleven modules (Front
Door with a WAF policy, API Management, Container Apps, Service Bus, PostgreSQL, Redis, Key
Vault, a managed identity, monitoring, the network, the job that imports exchange rates), and
`mirai-docs`, Japanese documents named `<分類>要件_<機能名>要件定義書.md` in `02_要件定義/` and
`<分類>設計_<機能名>設計書.md` in `03_設計/`, an empty `01_全体/`, `adr/`, and a README that lists
`make` commands. One requirements document of the API holds 14 sections of common details
(authentication, `User-Agent`, status codes, pagination). Nothing in it is real.

Three tables were written by hand from the files, before the code they measure:
`ground-truth/big-picture.json` (14 facts a summary of the project must hold, 14 an explanation of
the architecture must), `ground-truth/features.json` (15 features and foundations with their
documents, parts, entry points and the components their documents name) and
`ground-truth/overview-rubric.json` (four questions a newcomer has three minutes for).

## What a model is given

A summary cannot say what its excerpts do not hold, so the facts of the rubric are counted in
the lines of the excerpts the fake was given, read from the log of a run of `atlas summarize`.

The fixture had a first shape (commit `bd75f3c`: one requirements document, one long API
requirements document, one batch design of the exchange-rate import), which reproduced the
owner's two observations; it was then given the shape of the owner's documents.

| Shape, kind                 | Planner of ADR 0028                               | Planner of ADR 0029                 |
| --------------------------- | ------------------------------------------------- | ----------------------------------- |
| first shape, project        | 5 of 14 facts; 24 excerpts, 3 files, 22 from one  | 14 of 14; 24 excerpts, 14 files, 6  |
| first shape, architecture   | 6 of 14; 24 excerpts, 5 files, 9 from one (batch) | 14 of 14; 23 excerpts, 8 files, 12  |
| owner's shape, project      | 4 of 14; 24 excerpts, 5 files, 15 from one        | 14 of 14; 48 excerpts, 31 files, 5  |
| owner's shape, architecture | 13 of 14 (no virtual network); 24, 8 files, 9     | 14 of 14; 24 excerpts, 14 files, 11 |

Before, the summary of the project was given the sections whose headings matched, in the order
of their IDs, which puts a file named in ASCII (`API要件...`) first: 22 of 24 excerpts were the API
details. After, it is given the READMEs at the top, the overviews, the lists of features and use
cases, the scope and the users, and the flows of the documents about the whole, from many files
in turn, at most a quarter of 24 from one; then the titles of the other documents, by their
heading only. The most from one file in the architecture, 12, is `env/dev/main.tf`, which holds
the call of each of the 12 components: one declaration of each component is what the planner
asks for.

Since ADR 0035 a line about upkeep loses only its clauses about upkeep: the overview of the
fixture says in one line what the service is and how its Word files are made, and the excerpts of
the summary keep `ミライ資産ノートは個人投資家向けの資産管理サービスで` (they lost the whole line
before). The summary is asked to name the service first; the browser rubric fails when neither of
its first two sentences holds the name and what the service is.

The summary of the project is given no part about how a repository is built and kept (ADR 0030):
a README at the top is given as its opening and each of its other parts, and a part whose heading
says how to use, build, set up or lay out the repository (使い方, ビルド, フォルダ構成, usage...) is
left out. The README of the documents says how to render them (`make all`, `make pdf` with
pandoc, to SharePoint); before, its title was given whole and all of that with it (6 of 6 terms of
upkeep in the excerpts); now none is. The parts of the README of the infrastructure that the
whole title held are now pieces of their own, so the 48 excerpts come from 21 files, not 23.

The 48 excerpts of the project are short (a section of two to six lines): about 2,300 tokens on
this fixture. The project is given twice the excerpts of another kind because what a system is
lies in many short parts of many documents; on the owner's shape a count of 24 left out the
scope (対象外) for want of room, not of tokens.

## Features

Each set is pairs of a feature and what the index says of it; found against the truth.

| Set                                           | Truth | Found | Right | Precision, recall |
| --------------------------------------------- | ----- | ----- | ----- | ----------------- |
| Features and what is not one (every set)      | 40    | 40    | 40    | 1.0, 1.0          |
| Category of each                              | 40    | 40    | 40    | 1.0, 1.0          |
| Documents, by role                            | 52    | 52    | 52    | 1.0, 1.0          |
| Sub-features                                  | 14    | 14    | 14    | 1.0, 1.0          |
| Entry points (screens, endpoints, menus)      | 28    | 28    | 28    | 1.0, 1.0          |
| Components its documents name                 | 25    | 25    | 25    | 1.0, 1.0          |
| What is not known (no design, no entry, open) | 14    | 12    | 12    | 1.0, 0.86         |
| What the documents are, rules alone           | 40    | 40    | 38    | 0.95, 0.95        |
| The same, with the fake's verdicts            | 40    | 40    | 40    | 1.0, 1.0          |
| The feature a mechanism is part of, rules     | 2     | 1     | 1     | 1.0, 0.5          |
| The same, with the model's word (fake)        | 2     | 2     | 2     | 1.0, 1.0          |
| Features of users the map shows, no model     | 12    | 12    | 11    | 0.92, 0.92        |
| The same, with the fake's verdicts            | 12    | 12    | 12    | 1.0, 1.0          |

ADR 0034 adds 延滞解約者の再加入防止, a restriction the service imposes on its users whose
overview holds no word of a rule; the rules take it for a rule by its name, and the fake, which
follows the new instruction of the judgment, agrees.

Before ADR 0033 (the binary of 397c237 on this fixture as it is now; ADR 0033 adds 口座開設フロー
and 取引銘柄の制限設定, features an investor operates whose names hold a word of a mechanism and of
a rule): a mechanism or a rule a word decided was never asked again, so both were missing from the
map even with a model (cards 10 right of 11, recall 10 of 12), and a mechanism a model judged had
no feature (損益計算). Now every mechanism and rule a word decided is judged too, and a judged
mechanism is put under a feature by strong evidence or by the model's cited word. By the rules
alone 口座開設フロー is still a mechanism (its claims of no design and no entry are not made, so 2
of 14 are not found) and 損益計算 a card whose kind is not decided.

Before ADR 0032 (the binary of 88cc44d on this fixture as it is now, ADR 0032 adds nine
documents of the shapes the owner found): a word of the name decided alone and a mechanism took
the feature its headings mentioned most. 25 of 37 kinds were right; the map showed 19 features,
10 of them features of users (precision 0.53): four features of operators (問い合わせ対応,
運営画面, お知らせ一斉送信, 重複口座検知), a data store, two rules (保管期間, 再登録制限), a
reconciliation and 損益計算; and 3 parents, 1 right (Zカード連携 and コンテナ配備フロー under
運営画面, which their headings only mention). Now 36 of 37 kinds, 11 cards of which 10 (with the
fake's verdicts 10 of 10), operators under their own heading, and the one parent shown right;
損益計算's feature is missing, since only a model takes it for a mechanism.

What the documents are, before ADR 0031 (the binary of 43fb8ca on this fixture): a document was
a feature unless a word of a foundation was in its category or name, so 17 of 28 kinds were
right and the map showed 22 features, of which 12 are features a user reaches (precision 0.55):
the review for the app store, the batch of the exchange rates, the rule of permissions, seven
technical documents and 損益計算. Now 27 of 28 and 13 shown, 12 right (0.92): 損益計算 has
no word and no heading that says either way, so it stays a feature whose kind is not decided,
which a model may judge (ADR 0031); the parent of a mechanism is looked for only for those the
rules decided (為替取込 → 模擬売買, by the heading 模擬売買への反映 of its requirements).

Before ADR 0029 the index held no feature: every set found nothing. The fixture has two pairs of
documents of the category `技術` named as the owner's were (ADR 0030): the requirements of
`バックエンド` with the design of `Pyバックエンド`, and the requirements of
`動作保証端末とブラウザのスペック一覧調査` with the design of `動作保証端末とブラウザのスペック一覧`.
Before ADR 0030 each was two features (19 found, 17 right, 4 documents and 4 caveats wrong); a
longer name that begins or ends with a shorter one, when the two are the requirements and the
design of one feature, is now that feature, named by the shorter, with the documents of both. The rules and the fixture
were written by the same author, so 1.0 says the rules read the shape described to them, not that
they read every project; `featureRules` in the configuration adds words where a project names
things otherwise. An update writes what a full rebuild writes after a heading is added under a
list of endpoints, a design is deleted, a requirement is renamed into another category and a line
that names a component is added (`TestAnUpdateOfTheFeaturesEqualsAFullRebuild`).

## The Overview, graded

In a browser (`tests/e2e/overview-rubric.e2e.ts`), in Japanese, 1,360 by 900, with no generated
text: what the records alone give. The text of the page is read from the top as far as 2,500
characters, and a question is answered when that text holds as many of its facts as it needs.

| Question                | Needs  | Before (no features) | After       |
| ----------------------- | ------ | -------------------- | ----------- |
| what the service is     | 1 of 1 | 1, answered          | 1, answered |
| who uses it             | 1 of 2 | 2, answered          | 1, answered |
| five main features      | 5 of 9 | 2, not answered      | 5, answered |
| roughly how it is built | 4 of 8 | 4, answered          | 8, answered |
| Answered                |        | 3 of 4               | 4 of 4      |
| Characters of the page  |        | 19,869               | 5,475       |

Since ADR 0037 the records themselves are folded at the end of the Overview with features, so
the page a reader sees is 5,475 characters, not 19,667; the main flows come between roughly how
it is built and the features, and a card not yet confirmed by a model says so in a few words, so
five of the nine features are still read in the first 2,500 characters. Without features the
project section lists the decisions the fixture gained (ADR 0006 says 運用担当者 and 為替取込, the
方針 of the price alerts names 価格アラート), which is why that column reads two features and two
users; with the flows, the terms and those decisions the page is 19,869 characters.

Since ADR 0030 the counts of records are at the end of the page, not before the summary, so more
of what a reader asks fits in the 2,500 characters of the index without features (roughly how
it is built, 6 to 8 facts). With features, since ADR 0031 the map shows the features a user
reaches by category, whatever the category is called; ホーム画面 (UIUX) and 損益計算 (undecided,
without a model) are cards again, and 為替取込 is a part of 模擬売買 in its folded details, so 8
of 9 are read, not 9.

### The layout (ADR 0030 to 0033)

`checkLayout` in `tests/e2e/overview.ts` measures what the browser draws; the rubric names the
terms of upkeep and the documents that are not features a user reaches by hand. With the fake's
summary, run by `pnpm overview:check` on the fixture as it is now, indexed by the binary of
`main` before ADR 0031 (43fb8ca) and of this branch:

| Check                                                       | 43fb8ca        | 88cc44d       | 397c237       | This branch   |
| ----------------------------------------------------------- | -------------- | ------------- | ------------- | ------------- |
| how it is built starts within a screen (900) of the summary | 310 px, pass   | 310 px, pass  | 310 px, pass  | 310 px, pass  |
| terms of upkeep in the summary of the service               | none, pass     | none, pass    | none, pass    | none, pass    |
| cards among the features of users that are not one          | 10 of 22, FAIL | 7 of 17, FAIL | 0 of 10, pass | 0 of 12, pass |
| central features missing among the features of users        | –              | –             | 2, FAIL       | 0, pass       |
| mechanisms under a feature: wrong, missing                  | –              | 2, 1 (FAIL)   | 0, 1 (FAIL)   | 0, 0 (pass)   |

The 43fb8ca column is of the fixture of ADR 0031, 88cc44d of that of ADR 0032, the others of the
fixture as it is now. At 88cc44d the wrong parents were Zカード連携 and コンテナ配備フロー under
運営画面. At 397c237 the central features missing were 口座開設フロー and 取引銘柄の制限設定, and
the parent missing 損益計算 → 評価額表示. On this branch, without a model, 損益計算 is the one
card among the features of users that is not one, 口座開設フロー is missing (a mechanism by its
name) and 損益計算 has no feature; with the fake's verdicts every check passes. The e2e test holds
both.

The README of the documents now says in its opening that its Word files are made with pandoc. The
excerpts of the summary of 397c237 held it (`pandoc`, measured on the excerpts); now such a line is
shown empty and a sentence that says it is dropped (ADR 0033).

The fake quotes the first line of each excerpt, so it cannot show that the summary of `main` was
handed how the documents are rendered; that is measured on the excerpts (6 terms of upkeep before,
none after, above). On a real project, `pnpm overview:check` reports the three for any explorer
file.

With the fake's explanations the grade is not a measure: the fake's sentences say nothing a
reader can use, and their citations name the files, whose names hold the features. The pictures
are in `tests/e2e/artifacts/overview/` after `pnpm e2e` (not kept in Git).

### Flows, decisions about the service, terms, the records folded (ADR 0037)

`ground-truth/guide.json` says by hand the flows of the documents with their steps in order, the
terms of the list of terms and the decisions, each about the service or about how the documents
are written. `internal/integration/guide_fixture_test.go` measures what the index holds:

| Set                              | Truth | Found | Right |
| -------------------------------- | ----- | ----- | ----- |
| Flows (document and heading)     | 9     | 9     | 9     |
| Their steps, in order            | 9     | 9     | 9     |
| Terms with their definitions     | 10    | 10    | 10    |
| Decisions (records and sections) | 8     | 8     | 8     |

Before ADR 0037 the index held the six decision records and nothing else of these. Four flows
have three steps or more and are the main flows; five have two (the 手順 of the deployment, of the
authorization of Yペイ, of the card integration, of the account application and the 流れ of the
gift card's application).

`checkLayout` checks four more things. With the fake's summary, run by `pnpm overview:check` on
the fixture as it is now, with the binary of 6e9d504 (`main`) and of this branch:

| Check                                             | 6e9d504           | This branch     |
| ------------------------------------------------- | ----------------- | --------------- |
| flows shown, every step cited (3 needed)          | 0, FAIL           | 4 of 4, pass    |
| rules of writing among the decisions of why       | 2 of 5, FAIL      | 0 of 6, pass    |
| lines in English on the Japanese page             | 22, FAIL          | 0, pass         |
| lines of configuration and calls of modules drawn | 61, FAIL          | 0, pass         |
| characters of the page; its height                | 27,556; 20,413 px | 8,263; 8,909 px |
| questions answered in the first 2,500 characters  | 4 of 4            | 4 of 4          |

At 6e9d504 the five decisions of why were ADR 0001 to 0005, two of them rules of writing; the
English lines were the 22 calls of modules of 主な構成 ("Module call declared in …"), and the
lines of configuration their settings. Without a model the four pass the same way. The pictures
are in `docs/screenshots/overview-flows/` (the page of 6e9d504 cut at 16,000 px).

### The flows of the service before the procedures of operations (ADR 0038)

The fixture gains documents of operations in the shape of the owner's (`04_運用/`, and the setting
up of a private endpoint), a 登録の流れ of the portfolio with `**…**`, `<br/>` and long
sentences, and a `<br/>` in the sequence diagram of the charge. `ground-truth/guide.json` says by
hand, for each of the 16 flows, whether it is of the service (8) or of operations (8) and its
feature; the index holds 16 of 16 with their steps in order, the marks taken out. The
documents of the portfolio now name `api_management` and `container_apps` too:
`features.json` says so, and the components the documents name are 25 of 25.

With `pnpm overview:check`, the binary of af4970e (`main`) and of this branch, on the fixture as
it is now:

| Check                                                 | af4970e                                       | This branch                                    |
| ----------------------------------------------------- | --------------------------------------------- | ---------------------------------------------- |
| first three flows shown                               | 主要障害…対応手順, テスト実行フロー, 設定手順 | 模擬売買, 価格アラート, ギフト券 (or 口座開設) |
| procedures of operations among the flows shown        | 3 of 6, FAIL                                  | 0 of 6, pass (8 folded under 運用の手順)       |
| steps showing `**` or `<br/>`                         | 5, FAIL                                       | 0, pass                                        |
| questions answered in the first 2,500, no model       | 3 of 4                                        | 4 of 4                                         |
| questions answered in the first 2,500, fake's summary | 3 of 4                                        | 3 of 4                                         |

Without a model 口座開設フロー is a mechanism by its name (above), so the third flow is ギフト券's;
with the fake's verdicts it is 口座開設フロー's. With the fake's summary the map starts later and
four features are read, as at af4970e three.

## Answers that cannot be used

Tested with fakes and scripts (`internal/agent/answer_test.go`, `internal/cli`): an answer in a
fence, after a preamble, after another object or with braces in its strings is read; an empty
answer, prose, a broken object, one over the limit and one that fails the schema are not, each
with its category (`empty`, `not_json`, `too_long`, `schema`), and are asked for once more, with
the category and a stricter instruction. The owner's 8 of 44 cannot be reproduced without the
owner's answers; the log of a run now says, for each prompt, why its answer could not be used.

## Not measured

- No real model was asked. `integrations/summarize/check-big-picture.sh` runs the same fixture
  through a program such as `claude -p`, scores the kept sentences against the rubric
  (`internal/tools/bigpicture`) and grades the Overview (`pnpm overview:check`); it asks before it
  sends anything.
- The owner's project was not read. Every number is of a synthetic project of its shape.
