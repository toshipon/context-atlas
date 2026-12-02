# 学習：理由と影響の問題を増やす（ADR 0097）

ADR 0090 の計測（`docs/measurements/learning-0090.md`）と同じ方法で測り直した。各プロジェクトのファイルから `atlas init` と `atlas index` で索引を作り（context-atlas 自身は `--ignore-fixtures`、big-picture はソースに `"sections": true`）、出題できる問題をすべて `atlas quiz --json` で一覧し、`atlas quiz answer <id> a --json` で正解と解説ごと書き出した。順番は新しい学習者に `atlas quiz` が出す順。採点は作者（実装者）が手で行い、基準は ADR 0090 と同じ（新しく来た人がこの問題に答えられると、仕様・構成・決定の理由を自分の言葉で説明できるようになるか、選択肢がもっともらしく、名前や長さで答えが分からないか）。

使ったスクリプトは `learning-0097/` に置いた（`measure.py` が索引を作って問題を書き出し、`stats.py` が数え、`listing.py` が採点用の一覧を書く）。変更前は main（cb20b35）で作った `atlas`、変更後はこのブランチの `atlas` で、同じソース（このブランチの clean clone）を索引した。

## 理由と影響の割合

| プロジェクト                                                     | 変更前の問題数 | 変更前の理由＋影響 | 変更後の問題数 | 変更後の理由 | 変更後の影響 | 変更後の理由＋影響 |
| ---------------------------------------------------------------- | -------------: | -----------------: | -------------: | -----------: | -----------: | -----------------: |
| context-atlas 自身（B）                                          |             73 |         8（11.0%） |            100 |           32 |            3 |        35（35.0%） |
| 架空の AWS 案件（A、`synthetic-aws-project`）                    |              4 |          4（100%） |              5 |            4 |            1 |          5（100%） |
| 架空の複数環境の案件（M、`synthetic-multi-environment-project`） |              2 |                  0 |              2 |            0 |            0 |                  0 |
| big-picture（`synthetic-big-picture-project`）                   |            103 |        13（12.6%） |            103 |            5 |            8 |        13（12.6%） |

2026-11-30 の再インタビューで見た B（main のソース、main の `atlas`）は 76 問中 理由 5 問・影響 3 問（10.5%）だった。上の変更前の 73 問は、このブランチのソースを main の `atlas` で索引した数。

B の変更後の 100 問の内訳：`proposal-reason` 24、`part-role` 22、`role-part` 20、`connection` 13、`command-does` 10、`decision-context` 8、`change-reaches` 3。増えた 27 問は、提案中（Status: proposed）の ADR 66 件のうち 24 件の「なぜ提案したか」（`proposal-reason`）と、理由の文の選び方を変えて出せるようになった決定 3 件（`decision-context` 5 → 8）。影響の問題は増えていない（3 問のまま）。

A は `setting-source`（「ADR 0003・ORD-57・runbook のどれが今の設定か」）が 1 問増えて 5 問。M は 2 問とも部品のつながりで、決定・提案・食い違い・理由のコメントが索引にない。big-picture の決定はすべて確定していて、理由の文も変わらないため、問題は同じ。

main（ファイルの値と sections を既定で読む ADR 0095）を取り込んだ後に同じ方法で数え直すと、B は 107 問中 理由 37 問・影響 6 問（40.2%）、名前だけで解ける問題は 0。A と M は上と同じ（5 問と 2 問）。下の採点は取り込み前の 100 問のもの。

## 名前だけで解ける問題

| プロジェクト | 変更前 | 変更後 |
| ------------ | -----: | -----: |
| B            |      0 |      0 |
| A            |      0 |      0 |
| M            |      0 |      0 |
| big-picture  |      0 |      0 |

数え方は ADR 0090 と同じ：最初に示したものの名前の語（3 文字以上）を正解だけが含み、ほかの選択肢がどれも含まない問題の数。同じ型の問題で最初に示す名前の半分より多くにある語（ADR の題の「adr」など）と、`atlas`・`internal`・`module`・`azurerm`・`main` は除く（`stats.py`）。2 つ目以降に示すもの（決定の文）との一致は数えていない。A の 1 問目（決定の「14 days」と正解の「14 days」）と、B の 18 問目（決定の「dry run」と正解の「dry run」）はその一致で解けるので、下の採点では「弱い」にした。

## 入門セット

| プロジェクト | 変更前                                  | 変更後                                                                                                                                                                                                                    |
| ------------ | --------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A            | 4 問、足りない理由は出ない              | 5 問。「入門セットは 10 問ですが、このプロジェクトから出せるのは全部で 5 問です。インデックスが、根拠を読める確定したレコードとして持っていないものからは出題しません（推測 12 件、提案 2 件、不明 10 件、矛盾 2 件）。」 |
| M            | 2 問、足りない理由は出ない              | 2 問、同じ形で理由を言う                                                                                                                                                                                                  |
| B            | 10 問（識別 4・関係 3・理由 2・影響 1） | 10 問（識別 4・関係 3・理由 2・影響 1。理由は `decision-context` と `proposal-reason` が 1 問ずつ）                                                                                                                       |

## 価値の判定

B の最初の 20 問：価値あり 14 / 20（70%）。弱い 6 問のうち 3 問が理由の問題（`proposal-reason` 2、`decision-context` 1）、ほかは ADR 0090 の計測でも弱いとしたもの（`command-does` の README の切れ端、補助的なパッケージ）と、再輸出だけのファイルが答えの `change-reaches`。ADR 0090 の計測（17 / 20）より低いのは、理由の問題が 3 問から 6 問に増え、そのうち 3 問が弱いため。

B の理由の問題 32 問すべて：価値あり 18 / 32（56%）。弱い 14 問は、理由の文が経緯を言うだけのもの（「On 2026-11-29 a persona read the explorer of Context Atlas itself.」「The roadmap lists nine units and leaves their design open.」）、短くて何が問題だったかを言わないもの（「The context was good.」「Three things went wrong.」）、前の文を受けていて単独では意味が通らないもの（「the same error had other shapes」）、決定の文と語を共有するもの。Context の最初の 3 文のうち、ほかの記録と書き出しが同じでなく、前の文を指さず、括弧が閉じていて、3 語以上あるものを選んでいる（ADR 0097、決定 1）が、経緯の文と理由の文を見分ける規則はない。

A の 5 問：価値あり 3 / 5。

| ADR（B、提案中か決定か） | 正解にした理由の文（先頭）                                                                               | 判定                               |
| ------------------------ | -------------------------------------------------------------------------------------------------------- | ---------------------------------- |
| 0001 決定                | The spec proposes TypeScript, Node.js, pnpm, Zod, …                                                      | 価値あり                           |
| 0004 決定                | The spec's entity list also includes Evidence, Source, …                                                 | 弱い：細部で、決めた理由にならない |
| 0006 決定                | The core must serve an AWS project and an unrelated project …                                            | 価値あり                           |
| 0007 決定                | The owner cannot use it on work projects and private repositories …                                      | 価値あり                           |
| 0010 決定                | Phases 0 to 2 were written in TypeScript.                                                                | 価値あり                           |
| 0066 決定                | ADR 0012 let no question rest on such a record, …                                                        | 価値あり                           |
| 0071 決定                | Two personas of the interviews of 2026-11-29 review what may leave a machine …                           | 価値あり                           |
| 0072 決定                | `atlas ask` had no dry run at all.                                                                       | 弱い：決定の文と「dry run」を共有  |
| 0008 提案                | The roadmap names eleven units of work and leaves their design open.                                     | 弱い：経緯                         |
| 0009 提案                | The roadmap lists nine units and leaves their design open.                                               | 弱い：経緯                         |
| 0011 提案                | ADR 0007 deferred a local MCP server …                                                                   | 価値あり                           |
| 0012 提案                | The specification's one hard rule is that undocumented rationale is never quizzed as fact.               | 価値あり                           |
| 0014 提案                | `atlas index` built the whole index from nothing in every run …                                          | 価値あり                           |
| 0018 提案                | Decision records are often written there rather than in a repository.                                    | 価値あり                           |
| 0019 提案                | Everything Context Atlas says in its own voice was English, …                                            | 価値あり                           |
| 0023 提案                | On a real Terraform project the owner searched for concepts and missed.                                  | 価値あり                           |
| 0026 提案                | ADR 0021 made a project of the README at the root of a source …                                          | 弱い：経緯                         |
| 0028 提案                | Three things went wrong.                                                                                 | 弱い：短い                         |
| 0031 提案                | Looking at the whole list, the same error had other shapes: …                                            | 弱い：前の文を受けている           |
| 0032 提案                | Of the 24 features of users it showed, several were not: …                                               | 価値あり                           |
| 0045 提案                | After ADR 0044 every part of the owner's drawing was in its layer, and the drawing was still unreadable. | 価値あり                           |
| 0049 提案                | The context was good.                                                                                    | 弱い：短い                         |
| 0050 提案                | Of five questions on a real project, three were answered right, …                                        | 弱い：何が足りないかを言わない     |
| 0051 提案                | A question of values went back to "no record".                                                           | 弱い：単独では意味が通らない       |
| 0053 提案                | The owner asked to make the design "fit the concept of the app".                                         | 価値あり                           |
| 0054 提案                | ADR 0053 fixed what was wrong and kept the look: …                                                       | 弱い：経緯                         |
| 0056 提案                | The evaluation of 2026-11-29 … found that the tests of the specification's …                             | 価値あり                           |
| 0057 提案                | Core has the relationship types `decided_by`, `satisfies`, …                                             | 弱い：切れていて理由に届かない     |
| 0065 提案                | On 2026-11-29 a persona read the explorer of Context Atlas itself.                                       | 弱い：経緯                         |
| 0078 提案                | A Drive folder costs a request per folder, a Confluence page four …                                      | 価値あり                           |
| 0090 提案                | None asked what the tool is for, what its commands do, …                                                 | 価値あり                           |
| 0097 提案                | On 2026-11-30 five people used the quiz again on `main` at cb20b35.                                      | 弱い：経緯                         |

## 選択肢の言語と ID（`--lang ja`）

変更前（main）の A の 1 問目：

```
    決定の記録：ADR 0003: Database backup retention (decision:adr-0003)
    決定：Set the backup retention period to 14 days.
    対象：backup_retention_period (config:infra/aws_db_instance.orders/backup_retention_period)
      a) The orders database must survive the loss of one availability zone without manual intervention.
```

変更後：

```
    決定の記録：ADR 0003: Database backup retention
    決定：原文（英語）「Set the backup retention period to 14 days.」
    対象：backup_retention_period
      a) 原文（英語）「The orders database must survive the loss of one availability zone without manual intervention.」
```

設定の linker が自分の言葉で書く文は explorer と同じ日本語で言う（「ORD-57 は 35 days を求めていて、閉じていません。設定は 14 です。」）。ID は回答後の「根拠にしたレコード」と `--json` に出る。

## 学習の記録の置き場所

`atlas quiz answer` と `atlas quiz run` は、書くたびに「回答は、このマシンにあるプロジェクトの .atlas/atlas-learning.json に、インデックスと並べて記録しています。」と出し、`--json` に `learningFile` を出す。個人設定側へは移さない（ADR 0097、決定 7）。

## 残っていること

- 理由の文が経緯を言うだけのことがある（B の理由の問題の 44%）。経緯と理由を見分ける規則はなく、ADR の Context の書き方に依存する。
- 決定の文（2 つ目に示すもの）と正解の語の一致はゲートが見ていない（A の 1 問目、B の 18 問目）。
- 影響の問題は増えていない（B で 3 問）。提案中の ADR が何を変えるかは、索引に `references` しかなく、言及と変更の区別がつかないため問わない。
- M は決定・提案・食い違い・理由のコメントがなく、出せる問題が 2 問のまま。

## B の最初の 20 問

### 1. `command-does`（recognition）— 価値あり

- 学習目標：プロジェクトのコマンドや機能が何をするかを言える。
- これを知ると何ができるか：それぞれが何をするかが分かれば、どれを使えばよいか、それについての質問をどこへ持っていけばよいかが分かる。
- 問い：これは何をしますか？プロジェクトの文書が書いているものを選んでください。
- 機能：atlas quiz
- 選択肢：
  - a) `atlas mcp`: a local Model Context Protocol server over standard input and output.
  - b) **（正解）** questions to answer now; no answers shown
  - c) writes .atlas/config.json there
  - d) builds .atlas/atlas-index.json; later runs update it

### 2. `part-role`（recognition）— 価値あり

- 学習目標：プロジェクトの部品が何のためにあるかを言える。
- これを知ると何ができるか：部品ごとの役割が分かれば、変更や質問をどこへ持っていけばよいかが分かる。
- 問い：この部品は何のためにありますか？README かパッケージのコメントが書いているものを選んでください。
- 部品：internal/core
- 選択肢：
  - a) This package holds the injection attempts every path from a source to a reader is tested with (M9): text in a source that tries to steer…
  - b) This package holds stand-ins for the remote APIs the tracker sources read, for tests and for measurements: a handler over data a test makes…
  - c) **（正解）** This package holds the record model of the knowledge index and what follows from it alone: the schemas, the type registry, the graph…
  - d) This package carries the explorer: one HTML page, built from the TypeScript sources in packages/explorer, with one place for the data of a…

### 3. `role-part`（relationships）— 価値あり

- 学習目標：ある仕事をプロジェクトのどの部品が担うかを言える。
- これを知ると何ができるか：プロジェクトのふるまいを変えるとき、どこから手を付ければよいかが分かる。
- 問い：これを担うのはどの部品ですか？README かパッケージのコメントが書いているものを選んでください。
- 担うこと：This package is the `atlas` command line: the commands, the configuration file, and which domains and languages are wired in.
- 選択肢：
  - a) internal/serve
  - b) **（正解）** internal/cli
  - c) internal/schema
  - d) internal/query

### 4. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0010: Go for the indexer, the queries and the CLI
- 決定：One Go module at the root of the repository, `github.com/toshipon/context-atlas`, with no dependency outside the standard library.
- 選択肢：
  - a) The context had no maze and the layers of the containers were in their order.
  - b) The context was good.
  - c) The Overview is a page of record cards and lists.
  - d) **（正解）** Phases 0 to 2 were written in TypeScript.

### 5. `proposal-reason`（rationale）— 価値あり

- 学習目標：プロジェクトの記録がなぜそれを提案しているかを、記録が書いている理由で説明でき、まだ決まっていないことを言える。
- これを知ると何ができるか：なぜ提案されたかが分かれば、ある変更が同じ必要に応えるものかを判断でき、提案を決定と取り違えずに済む。
- 問い：この記録はまだ提案中で、決まっていません。なぜこれを提案しているのですか？記録が書いている理由はどれですか？
- 提案中の記録：ADR 0014: The incremental index
- 提案していること：A run has two kinds of work.
- 選択肢：
  - a) The owner and the projects Context Atlas is meant for work in Japanese: decision records, requirements, wiki pages, comments in Terraform…
  - b) Phase 4 is Learning: questions about a project at four levels, a learner's progress kept apart from the index, spaced repetition, the gaps…
  - c) **（正解）** `atlas index` built the whole index from nothing in every run: every document was read, every extractor run on it, every result checked.
  - d) Decision records are often written there rather than in a repository.

### 6. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：packages/explorer/src/vnode.ts
- 選択肢：
  - a) **（正解）** packages/explorer/client/chat.ts
  - b) packages/explorer/src/i18n/en.ts
  - c) packages/explorer/src/i18n/index.ts
  - d) packages/explorer/src/document.ts

### 7. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：packages/explorer/src/views/lists.ts
- 関係の種類：code:imports
- 選択肢：
  - a) packages/explorer/src/seen.ts
  - b) **（正解）** packages/explorer/src/data.ts
  - c) packages/explorer/src/threads.ts
  - d) packages/explorer/src/search.ts

### 8. `command-does`（recognition）— 価値あり

- 学習目標：プロジェクトのコマンドや機能が何をするかを言える。
- これを知ると何ができるか：それぞれが何をするかが分かれば、どれを使えばよいか、それについての質問をどこへ持っていけばよいかが分かる。
- 問い：これは何をしますか？プロジェクトの文書が書いているものを選んでください。
- 機能：atlas status
- 選択肢：
  - a) writes .atlas/explorer.html; open it in a browser
  - b) an answer, every sentence cited
  - c) the features the documents name
  - d) **（正解）** what the index holds and how it was built

### 9. `part-role`（recognition）— 価値あり

- 学習目標：プロジェクトの部品が何のためにあるかを言える。
- これを知ると何ができるか：部品ごとの役割が分かれば、変更や質問をどこへ持っていけばよいかが分かる。
- 問い：この部品は何のためにありますか？README かパッケージのコメントが書いているものを選んでください。
- 部品：internal/archtest
- 選択肢：
  - a) This package is what the sources that read over HTTP share: one way to ask, which is a GET, with the caller's credential, within limits on…
  - b) This package is a repository on GitHub as a source: its issues and pull requests, the comments on them, and the commits of each pull…
  - c) **（正解）** This package holds the rules about the shape of this module that nothing else enforces: which package may reach the outside world, what…
  - d) This package is a Git working tree as a source: files with the revision they are at, what changed since a commit, and commit messages as…

### 10. `role-part`（relationships）— 価値あり

- 学習目標：ある仕事をプロジェクトのどの部品が担うかを言える。
- これを知ると何ができるか：プロジェクトのふるまいを変えるとき、どこから手を付ければよいかが分かる。
- 問い：これを担うのはどの部品ですか？README かパッケージのコメントが書いているものを選んでください。
- 担うこと：This package reads and writes JSON the way JavaScript's JSON.parse and JSON.stringify do: an object keeps the order of its keys, numbers…
- 選択肢：
  - a) **（正解）** internal/jsonx
  - b) internal/paritytest
  - c) internal/query
  - d) internal/pipeline

### 11. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0007: What to take from DeepWiki
- 決定：Context Atlas takes from DeepWiki what serves understanding, decision traceability and safe change, and nothing else.
- 選択肢：
  - a) The owner's words: not one page that holds everything, but a way to keep what the explorer shows up to date, without a person running…
  - b) The reviewers among the personas of 2026-11-29 approve a tool by a document: what leaves the machine, to where, when, and how it is stopped.
  - c) Two personas of the interviews of 2026-11-29 review what may leave a machine before a tool is allowed in their company.
  - d) **（正解）** The owner cannot use it on work projects and private repositories: its documentation offers private repositories only through the hosted…

### 12. `proposal-reason`（rationale）— 弱い：理由が「The context was good.」だけで、何が問題だったかが言えていない

- 学習目標：プロジェクトの記録がなぜそれを提案しているかを、記録が書いている理由で説明でき、まだ決まっていないことを言える。
- これを知ると何ができるか：なぜ提案されたかが分かれば、ある変更が同じ必要に応えるものかを判断でき、提案を決定と取り違えずに済む。
- 問い：この記録はまだ提案中で、決まっていません。なぜこれを提案しているのですか？記録が書いている理由はどれですか？
- 提案中の記録：ADR 0049: Containers drawn at their size, lines kept short, words kept clear
- 提案していること：The containers are no wider than a figure.
- 選択肢：
  - a) Phases 0 to 2 were written in TypeScript.
  - b) **（正解）** The context was good.
  - c) Three things went wrong.

### 13. `change-reaches`（impact）— 弱い：答えが再輸出だけのファイル（index.ts）で、変更が何に効くかを教えない

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：packages/explorer/src/views/overview.ts
- 選択肢：
  - a) **（正解）** packages/explorer/src/index.ts
  - b) packages/explorer/src/learning.ts
  - c) packages/explorer/src/live.ts
  - d) packages/explorer/src/lookup.ts

### 14. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：packages/explorer/src/views/wiki.ts
- 関係の種類：code:imports
- 選択肢：
  - a) packages/explorer/src/views/flows.ts
  - b) **（正解）** packages/explorer/src/data.ts
  - c) packages/explorer/src/views/freshness.ts
  - d) packages/explorer/src/views/features.ts

### 15. `command-does`（recognition）— 弱い：README の表の切れ端（「what would be sent」）が答えで、何をするかが言えていない（ADR 0090 の計測と同じ）

- 学習目標：プロジェクトのコマンドや機能が何をするかを言える。
- これを知ると何ができるか：それぞれが何をするかが分かれば、どれを使えばよいか、それについての質問をどこへ持っていけばよいかが分かる。
- 問い：これは何をしますか？プロジェクトの文書が書いているものを選んでください。
- 機能：atlas summarize
- 選択肢：
  - a) **（正解）** what would be sent
  - b) the features the documents name
  - c) an answer, every sentence cited
  - d) one file to share

### 16. `part-role`（recognition）— 弱い：補助的なパッケージ（文字列の扱い）で、最初の 20 問に入れるほどではない（ADR 0090 の計測と同じ）

- 学習目標：プロジェクトの部品が何のためにあるかを言える。
- これを知ると何ができるか：部品ごとの役割が分かれば、変更や質問をどこへ持っていけばよいかが分かる。
- 問い：この部品は何のためにありますか？README かパッケージのコメントが書いているものを選んでください。
- 部品：internal/jstext
- 選択肢：
  - a) **（正解）** This package gives Go strings the behaviour the reference implementation got from JavaScript strings: length and order in UTF-16 code…
  - b) This package is the `atlas` command line: the commands, the configuration file, and which domains and languages are wired in.
  - c) This package holds the providers that ask a model over HTTP: the Anthropic Messages API (ADR 0027) and the Chat Completions API of OpenAI…
  - d) This package holds the rules about the shape of this module that nothing else enforces: which package may reach the outside world, what…

### 17. `role-part`（relationships）— 価値あり

- 学習目標：ある仕事をプロジェクトのどの部品が担うかを言える。
- これを知ると何ができるか：プロジェクトのふるまいを変えるとき、どこから手を付ければよいかが分かる。
- 問い：これを担うのはどの部品ですか？README かパッケージのコメントが書いているものを選んでください。
- 担うこと：This package is the read path over an index: search, inspection, bounded context for a question, and impact.
- 選択肢：
  - a) **（正解）** internal/query
  - b) internal/domaindocs
  - c) internal/domainfeatures
  - d) internal/domaincode

### 18. `decision-context`（rationale）— 弱い：決定の文（「A dry run says …」）と正解が「dry run」を共有していて、語の一致で選べる

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0072: A sheet of what would be sent, and the evidence of a build
- 決定：A dry run says where to and when.
- 選択肢：
  - a) Phase 2 left two source adapters open: GitHub and Jira.
  - b) **（正解）** `atlas ask` had no dry run at all.
  - c) The roadmap lists nine units and leaves their design open.
  - d) Phases 0 to 2 were written in TypeScript.

### 19. `proposal-reason`（rationale）— 弱い：理由が「3 問は正しく答えられた」で、何が足りなかったかが言えていない

- 学習目標：プロジェクトの記録がなぜそれを提案しているかを、記録が書いている理由で説明でき、まだ決まっていないことを言える。
- これを知ると何ができるか：なぜ提案されたかが分かれば、ある変更が同じ必要に応えるものかを判断でき、提案を決定と取り違えずに済む。
- 問い：この記録はまだ提案中で、決まっていません。なぜこれを提案しているのですか？記録が書いている理由はどれですか？
- 提案中の記録：ADR 0050: Answers that are not fragments, the lines that set a value, and studies told apart
- 提案していること：Every sentence is asked to make sense on its own: no "also", "too" or も, nothing that refers back to another sentence.
- 選択肢：
  - a) After ADR 0044 every part of the owner's drawing was in its layer, and the drawing was still unreadable.
  - b) **（正解）** Of five questions on a real project, three were answered right, with the right sources.
  - c) The coordinator built the wiki of the owner's project after ADR 0039 and graded it before showing it.
  - d) The Overview is a page of record cards and lists.

### 20. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：packages/explorer/src/threads.ts
- 選択肢：
  - a) packages/explorer/src/views/page.ts
  - b) packages/explorer/src/views/lists.ts
  - c) packages/explorer/src/views/overview.ts
  - d) **（正解）** packages/explorer/src/views/chat.ts

## A の 5 問

### 1. `decision-context`（rationale）— 弱い：決定の文（「14 days」）と正解だけが数を共有していて、数の一致で選べる

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0003: Database backup retention
- 決定：Set the backup retention period to 14 days.
- 対象：backup_retention_period
- 選択肢：
  - a) The orders database must survive the loss of one availability zone without manual intervention.
  - b) REQ-002 requires the orders database to survive the loss of one availability zone.
  - c) **（正解）** REQ-001 requires at least 14 days of automated backups.

### 2. `setting-source`（rationale）— 価値あり

- 学習目標：設定について記録が挙げている値のうち、今どれに設定されているかと、ほかの値が何なのかを言える。
- これを知ると何ができるか：新しく来た人は、先に読んだ未完了の課題や古い文書の値を設定の値だと思いがちだ。どれが設定されていて、なぜなのかを知っていれば、頼る前に確かめられる。
- 問い：この設定について、プロジェクトの記録が別々の値を挙げています。今はどれに設定されていますか？
- 設定：backup_retention_period
- 選択肢：
  - a) **（正解）** 14 days (ADR 0003)
  - b) 7 days (docs/runbook.md)
  - c) 35 days (ORD-57)

### 3. `conflict-subject`（rationale）— 価値あり

- 学習目標：2 つのソースが何について食い違っているかを言える。どちらが正しいとも言いません。
- これを知ると何ができるか：ソースが食い違っているところでは、最初に読んだほうが間違っているかもしれない。どこが食い違っているかを知っていれば、動く前に両方を確かめられる。
- 問い：レコードによると、このソースと別のソースが食い違っています。何について食い違っていますか？
- ソース：docs/runbook.md
- 矛盾として記録されていること：docs/runbook.md says 7 days at line 5; the configuration sets 14.
- 選択肢：
  - a) **（正解）** backup_retention_period
  - b) ingress.protocol
  - c) ingress.security_groups
  - d) ingress.from_port

### 4. `proposal-change`（impact）— 価値あり

- 学習目標：提案が求めるとおりに通ったら何が変わるかと、それがまだ決まっていないことを言える。
- これを知ると何ができるか：新しく来た人は、提案を決まったことのように聞いてしまいがちだ。何が変わるのかと、まだ決まっていないことを知っていれば、それを前提に作り込むことも、見落とすこともない。
- 問い：これはまだ提案中で、決まっていません。求めるとおりに通ったら、どれが変わりますか？
- 提案：ORD-57
- 提案として記録されていること：ORD-57 asks for 35 days and is not closed; the configuration sets 14.
- 選択肢：
  - a) desired_count
  - b) vpc_security_group_ids
  - c) **（正解）** backup_retention_period
  - d) cluster

### 5. `decision-context`（rationale）— 弱い：決定の「Multi-AZ」と正解の「availability zone」が対応していて、語の知識で選べる

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0005: Multi-AZ database
- 決定：Run the orders database as a Multi-AZ deployment.
- 選択肢：
  - a) Automated database backups must be retained for at least 14 days, so that data can be restored after an error that goes unnoticed for up to…
  - b) REQ-001 requires at least 14 days of automated backups.
  - c) Orders are lost until a backup is restored to a new instance
  - d) **（正解）** REQ-002 requires the orders database to survive the loss of one availability zone.
