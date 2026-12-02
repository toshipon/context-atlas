# 学習：地図から始める最初の 20 問（ADR 0090）

`atlas init` と `atlas index` で各プロジェクトのファイルから索引を作り、`atlas quiz --limit 20` が最初に出す問題を、`atlas quiz answer --json` で正解と解説ごと書き出した。採点は作者（実装者）が手で行った。基準は「新しく来た人・引き継いだ人がこの問題に答えられると、仕様・構成・決定の理由を自分の言葉で説明できるようになるか」「選択肢がもっともらしく、名前や長さで答えが分からないか」の 2 つで、どちらかを満たさないものを「弱い」とした。

| プロジェクト                                                                         | 出題できる問題 | 書き出した問題 | 価値あり | 割合 |
| ------------------------------------------------------------------------------------ | -------------: | -------------: | -------: | ---: |
| context-atlas 自身（このリポジトリを `atlas init --ignore-fixtures` で索引）         |             76 |             20 |       17 |  85% |
| big-picture（`examples/synthetic-big-picture-project`、ソースに `"sections": true`） |            103 |             20 |       17 |  85% |
| 合計                                                                                 |                |             40 |       34 |  85% |

| プロジェクト       | 地図の問題 | 最も多い型 | 名前の一致で解ける問題 | 変更前（3f9cf80）の地図の問題 | 変更前の名前の一致 |
| ------------------ | ---------: | ---------: | ---------------------: | ----------------------------: | -----------------: |
| context-atlas 自身 |    11 / 20 |     4 / 20 |                      0 |  0 / 20（15 問が ADR の理由） |                 12 |
| big-picture        |    11 / 20 |     4 / 20 |                      0 |   0 / 20（12 問が変更の影響） |                  2 |

「名前の一致で解ける問題」は、最初に示したものの名前の語（3 文字以上、`atlas`・`internal`・`module`・`azurerm` など大半の名前にある語を除く）を正解だけが含み、ほかの選択肢がどれも含まない問題の数。日本語の言葉の中の一致（「模擬売買」の定義にある「売買」）は数えられていない。

変更前の big-picture はソースに `sections` を指定していない索引で測った。`sections` が無いと文書の流れと用語は索引に入らず、地図の問題は部品の役割だけになる。

地図の問題の価値：自身は 11 問のうち 10 問（コマンド 4 問のうち 1 問が弱い）、big-picture は 11 問のうち 8 問。自身は main（ADR 0081 のファイルの役割を含む）を取り込んだ後の索引で測った。

## 画面

![big-picture：用語の意味（回答後）](learning-0090/bigpicture-term-answered.png)

![context-atlas：部品の役割（回答前）](learning-0090/self-part-question.png)

## context-atlas 自身（このリポジトリを `atlas init --ignore-fixtures` で索引）

出題できる問題 76 問のうち、最初に出る 20 問。価値あり 17 / 20。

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
  - a) A dry run says where to and when.
  - b) `ATLAS_OFFLINE=1` forbids the network and every model.
  - c) **（正解）** Phases 0 to 2 were written in TypeScript.
  - d) The spec's security section is a list of principles.

### 5. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：packages/explorer/src/context.ts
- 選択肢：
  - a) packages/explorer/client/mount.ts
  - b) **（正解）** packages/explorer/src/views/diagram.ts
  - c) packages/explorer/src/chat.ts
  - d) packages/explorer/src/chatwidth.ts

### 6. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：packages/explorer/src/views/chat.ts
- 関係の種類：code:imports
- 選択肢：
  - a) packages/explorer/src/views/audit.ts
  - b) packages/explorer/src/views/compare.ts
  - c) **（正解）** packages/explorer/src/views/common.ts
  - d) packages/explorer/src/views/bridge.ts

### 7. `command-does`（recognition）— 価値あり

- 学習目標：プロジェクトのコマンドや機能が何をするかを言える。
- これを知ると何ができるか：それぞれが何をするかが分かれば、どれを使えばよいか、それについての質問をどこへ持っていけばよいかが分かる。
- 問い：これは何をしますか？プロジェクトの文書が書いているものを選んでください。
- 機能：atlas status
- 選択肢：
  - a) writes .atlas/explorer.html; open it in a browser
  - b) an answer, every sentence cited
  - c) the features the documents name
  - d) **（正解）** what the index holds and how it was built

### 8. `part-role`（recognition）— 価値あり

- 学習目標：プロジェクトの部品が何のためにあるかを言える。
- これを知ると何ができるか：部品ごとの役割が分かれば、変更や質問をどこへ持っていけばよいかが分かる。
- 問い：この部品は何のためにありますか？README かパッケージのコメントが書いているものを選んでください。
- 部品：internal/archtest
- 選択肢：
  - a) This package is what the sources that read over HTTP share: one way to ask, which is a GET, with the caller's credential, within limits on…
  - b) This package is a repository on GitHub as a source: its issues and pull requests, the comments on them, and the commits of each pull…
  - c) **（正解）** This package holds the rules about the shape of this module that nothing else enforces: which package may reach the outside world, what…
  - d) This package is a Git working tree as a source: files with the revision they are at, what changed since a commit, and commit messages as…

### 9. `role-part`（relationships）— 価値あり

- 学習目標：ある仕事をプロジェクトのどの部品が担うかを言える。
- これを知ると何ができるか：プロジェクトのふるまいを変えるとき、どこから手を付ければよいかが分かる。
- 問い：これを担うのはどの部品ですか？README かパッケージのコメントが書いているものを選んでください。
- 担うこと：This package reads and writes JSON the way JavaScript's JSON.parse and JSON.stringify do: an object keeps the order of its keys, numbers…
- 選択肢：
  - a) **（正解）** internal/jsonx
  - b) internal/paritytest
  - c) internal/query
  - d) internal/pipeline

### 10. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0072: A sheet of what would be sent, and the evidence of a build
- 決定：A dry run says where to and when.
- 選択肢：
  - a) The spec proposes TypeScript, Node.js, pnpm, Zod, JSON storage, React/Vite, Cytoscape.js, Vitest, Playwright and GitHub Actions.
  - b) **（正解）** The reviewers among the personas of 2026-11-29 approve a tool by a document: what leaves the machine, to where, when, and how it is stopped.
  - c) In the interviews of 2026-11-29 (five personas using the real binary), three things of the command line got in the way.
  - d) ADR 0064 left out two questions the people of the interviews of 2026-11-29 asked for: "What changes if ORD-57 goes through, and is it still…

### 11. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：packages/explorer/src/learning.ts
- 選択肢：
  - a) **（正解）** packages/explorer/src/projects.ts
  - b) packages/explorer/src/width.ts
  - c) packages/explorer/src/views/wikilayout.ts
  - d) packages/explorer/src/vnode.ts

### 12. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：packages/explorer/src/views/page.ts
- 関係の種類：code:imports
- 選択肢：
  - a) packages/explorer/src/views/why.ts
  - b) **（正解）** packages/explorer/src/views/overview.ts
  - c) packages/explorer/src/views/wikidiagram.ts
  - d) packages/explorer/src/views/wikilayout.ts

### 13. `command-does`（recognition）— 弱い：README の表の切れ端（「what would be sent」）が答えで、何をするかが言えていない

- 学習目標：プロジェクトのコマンドや機能が何をするかを言える。
- これを知ると何ができるか：それぞれが何をするかが分かれば、どれを使えばよいか、それについての質問をどこへ持っていけばよいかが分かる。
- 問い：これは何をしますか？プロジェクトの文書が書いているものを選んでください。
- 機能：atlas summarize
- 選択肢：
  - a) **（正解）** what would be sent
  - b) the features the documents name
  - c) an answer, every sentence cited
  - d) one file to share

### 14. `part-role`（recognition）— 弱い：補助的なパッケージ（文字列の扱い）で、最初の 20 問に入れるほどではない

- 学習目標：プロジェクトの部品が何のためにあるかを言える。
- これを知ると何ができるか：部品ごとの役割が分かれば、変更や質問をどこへ持っていけばよいかが分かる。
- 問い：この部品は何のためにありますか？README かパッケージのコメントが書いているものを選んでください。
- 部品：internal/jstext
- 選択肢：
  - a) **（正解）** This package gives Go strings the behaviour the reference implementation got from JavaScript strings: length and order in UTF-16 code…
  - b) This package is the `atlas` command line: the commands, the configuration file, and which domains and languages are wired in.
  - c) This package holds the providers that ask a model over HTTP: the Anthropic Messages API (ADR 0027) and the Chat Completions API of OpenAI…
  - d) This package holds the rules about the shape of this module that nothing else enforces: which package may reach the outside world, what…

### 15. `role-part`（relationships）— 価値あり

- 学習目標：ある仕事をプロジェクトのどの部品が担うかを言える。
- これを知ると何ができるか：プロジェクトのふるまいを変えるとき、どこから手を付ければよいかが分かる。
- 問い：これを担うのはどの部品ですか？README かパッケージのコメントが書いているものを選んでください。
- 担うこと：This package is the read path over an index: search, inspection, bounded context for a question, and impact.
- 選択肢：
  - a) **（正解）** internal/query
  - b) internal/domaindocs
  - c) internal/domainfeatures
  - d) internal/domaincode

### 16. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0071: Offline, and the providers of the Chat Completions API
- 決定：`ATLAS_OFFLINE=1` forbids the network and every model.
- 選択肢：
  - a) M8 asks that a fixture outside AWS pass the same suite with no change under `internal/core`.
  - b) **（正解）** Two personas of the interviews of 2026-11-29 review what may leave a machine before a tool is allowed in their company.
  - c) ADR 0057 left two records of the AWS ground truth unmade: a risk (in the ground truth, a model's inference from `deletion_protection =…
  - d) The owner asked for architecture diagrams that show each cloud resource with its official icon (AWS, Azure, Google Cloud), "draw.io based…

### 17. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：packages/explorer/src/threads.ts
- 選択肢：
  - a) packages/explorer/test/nothing.test.ts
  - b) packages/explorer/test/places.test.ts
  - c) **（正解）** packages/explorer/client/chat.ts
  - d) packages/explorer/test/prompt.test.ts

### 18. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：packages/explorer/src/views/lists.ts
- 関係の種類：code:imports
- 選択肢：
  - a) packages/explorer/src/views/entity.ts
  - b) packages/explorer/src/views/explanations.ts
  - c) **（正解）** packages/explorer/src/places.ts
  - d) packages/explorer/src/views/diagram.ts

### 19. `command-does`（recognition）— 価値あり

- 学習目標：プロジェクトのコマンドや機能が何をするかを言える。
- これを知ると何ができるか：それぞれが何をするかが分かれば、どれを使えばよいか、それについての質問をどこへ持っていけばよいかが分かる。
- 問い：これは何をしますか？プロジェクトの文書が書いているものを選んでください。
- 機能：atlas sync
- 選択肢：
  - a) for an agent: a server on standard input and output
  - b) `atlas mcp`: a local Model Context Protocol server over standard input and output.
  - c) builds .atlas/atlas-index.json; later runs update it
  - d) **（正解）** what changed at the remote sources, indexed, and the page; for a schedule (docs/keeping-up-to-date.md)

### 20. `part-role`（recognition）— 弱い：補助的なパッケージ（JSON の検証）で、最初の 20 問に入れるほどではない

- 学習目標：プロジェクトの部品が何のためにあるかを言える。
- これを知ると何ができるか：部品ごとの役割が分かれば、変更や質問をどこへ持っていけばよいかが分かる。
- 問い：この部品は何のためにありますか？README かパッケージのコメントが書いているものを選んでください。
- 部品：internal/schema
- 選択肢：
  - a) This package is the `atlas` command line: the commands, the configuration file, and which domains and languages are wired in.
  - b) This package has the two functions of JavaScript's Math that search scores are computed with.
  - c) This package reads project documentation in Markdown: decision records, requirement headings and the project a README names.
  - d) **（正解）** This package validates JSON values against declarative schemas.

## big-picture（`examples/synthetic-big-picture-project`、ソースに `"sections": true`）

出題できる問題 103 問のうち、最初に出る 20 問。価値あり 17 / 20。

### 1. `flow-step`（relationships）— 弱い：障害パターンの列挙で、順番に意味がない

- 学習目標：サービスの処理の流れを、文書が並べている手順どおりにたどれる。
- これを知ると何ができるか：順番が分かれば、何かがおかしいときに、依頼や処理がどこまで進んでいるかが分かる。
- 問い：この流れで、この手順のすぐ次に来るのはどれですか？
- 流れ：主要障害パターン別の対応手順
- 手順：Front Door の 5xx が増えたら、WAF ポリシーの遮断ログを確かめる。 誤検知なら除外ルールを足す。
- 選択肢：
  - a) Key Vault の秘密の期限が切れたら、新しい秘密を登録してアプリを再起動する。
  - b) **（正解）** API Management の応答が遅いときは、流量制御のポリシーと Container Apps の api の CPU を確かめる。
  - c) 復旧したら、運営画面のお知らせで利用者に知らせる。
  - d) 障害の記録を残し、翌営業日に振り返る。

### 2. `term-meaning`（recognition）— 価値あり

- 学習目標：サービスの言葉が何を意味するかを、用語の一覧の定義どおりに言える。
- これを知ると何ができるか：サービスの言葉が分かれば、文書を読むときも、関わる人と話すときも推測に頼らずに済む。
- 問い：このプロジェクトで、この言葉は何を意味しますか？
- 用語：運用担当者
- 選択肢：
  - a) 外貨建ての銘柄を円に直すための、日ごとのレート。
  - b) 銘柄の価格が条件に合ったときに送る通知。
  - c) ミライ資産ノートを使って、自分の資産を記録する利用者。
  - d) **（正解）** 運営画面を使って、サービスを運用する社内の担当者。

### 3. `role-part`（relationships）— 価値あり

- 学習目標：ある仕事をプロジェクトのどの部品が担うかを言える。
- これを知ると何ができるか：プロジェクトのふるまいを変えるとき、どこから手を付ければよいかが分かる。
- 問い：これを担うのはどの部品ですか？README かパッケージのコメントが書いているものを選んでください。
- 担うこと：個人投資家向けの資産管理サービス「ミライ資産ノート」の要件と設計のドキュメント。
- 選択肢：
  - a) mirai-infra
  - b) mirai-docs/adr
  - c) **（正解）** mirai-docs

### 4. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0003: 文書は 1 文で 1 つのことだけ言う
- 決定：1 文で 1 つのことだけ言う。
- 選択肢：
  - a) 配信事業者は終値のファイルを毎朝 1 回だけ配る。
  - b) アプリは四つ、ジョブは一つで、運用担当者は二人しかいない。
  - c) **（正解）** 要件定義書の一文が長く、読む人によって受け取り方が違っていた。
  - d) API の流量制御とバージョンの切り替えをアプリの外で行いたい。

### 5. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：module.network
- 選択肢：
  - a) **（正解）** module.identity
  - b) module.api_management
  - c) module.container_apps
  - d) module.service_bus

### 6. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：module.network
- 関係の種類：depends_on
- 選択肢：
  - a) **（正解）** azurerm_resource_group.main
  - b) azurerm_monitor_diagnostic_setting.import
  - c) azurerm_container_app_job.import
  - d) azurerm_storage_account.prices

### 7. `flow-step`（relationships）— 弱い：Private Endpoint を作る手順の並びは任意で、誤答の手順も次に来うる

- 学習目標：サービスの処理の流れを、文書が並べている手順どおりにたどれる。
- これを知ると何ができるか：順番が分かれば、何かがおかしいときに、依頼や処理がどこまで進んでいるかが分かる。
- 問い：この流れで、この手順のすぐ次に来るのはどれですか？
- 流れ：設定手順
- 手順：network モジュールで、Private Endpoint 用のサブネットを作る。
- 選択肢：
  - a) Container Apps から名前が引けることを確かめる。
  - b) postgresql に Private Endpoint を作る。
  - c) redis に Private Endpoint を作る。
  - d) **（正解）** key_vault に Private Endpoint を作り、プライベート DNS ゾーンに登録する。

### 8. `term-meaning`（recognition）— 価値あり

- 学習目標：サービスの言葉が何を意味するかを、用語の一覧の定義どおりに言える。
- これを知ると何ができるか：サービスの言葉が分かれば、文書を読むときも、関わる人と話すときも推測に頼らずに済む。
- 問い：このプロジェクトで、この言葉は何を意味しますか？
- 用語：取込
- 選択肢：
  - a) 保有数量に最新の終値と為替レートを掛けた、円での金額。
  - b) 配信事業者が営業日の終わりに配る、銘柄ごとの価格。
  - c) **（正解）** 外部から届いたファイルを検証して、データベースに登録する処理。
  - d) 実際の注文を出さずに、売買した場合の損益を試すこと。

### 9. `role-part`（relationships）— 価値あり

- 学習目標：ある仕事をプロジェクトのどの部品が担うかを言える。
- これを知ると何ができるか：プロジェクトのふるまいを変えるとき、どこから手を付ければよいかが分かる。
- 問い：これを担うのはどの部品ですか？README かパッケージのコメントが書いているものを選んでください。
- 担うこと：ここには設計判断を一件ずつ記録する。
- 選択肢：
  - a) **（正解）** mirai-docs/adr
  - b) mirai-docs
  - c) mirai-infra

### 10. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0005: 模擬売買は実際の注文を出さない
- 決定：模擬売買は実際の注文を出さず、その日の終値で約定したとみなす。
- 選択肢：
  - a) アプリは四つ、ジョブは一つで、運用担当者は二人しかいない。
  - b) **（正解）** ミライ資産ノートは証券会社ではなく、注文を取り次ぐことができない。
  - c) API の流量制御とバージョンの切り替えをアプリの外で行いたい。
  - d) 要件定義書の一文が長く、読む人によって受け取り方が違っていた。

### 11. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：module.identity
- 選択肢：
  - a) module.network
  - b) module.key_vault
  - c) module.monitoring
  - d) **（正解）** module.container_apps

### 12. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：module.key_vault
- 関係の種類：depends_on
- 選択肢：
  - a) **（正解）** module.network
  - b) module.redis
  - c) module.postgresql
  - d) module.service_bus

### 13. `flow-step`（relationships）— 価値あり

- 学習目標：サービスの処理の流れを、文書が並べている手順どおりにたどれる。
- これを知ると何ができるか：順番が分かれば、何かがおかしいときに、依頼や処理がどこまで進んでいるかが分かる。
- 問い：この流れで、この手順のすぐ次に来るのはどれですか？
- 流れ：決済設計_プレミアムプラン課金_申込フロー_シーケンス図
- 手順：Webhook で 課金の結果を知らせる
- 選択肢：
  - a) プレミアムプランを申し込む
  - b) 課金の開始を依頼する
  - c) 申込の完了をプッシュ通知で知らせる
  - d) **（正解）** 結果をキュー billing-events に入れる

### 14. `term-meaning`（recognition）— 価値あり

- 学習目標：サービスの言葉が何を意味するかを、用語の一覧の定義どおりに言える。
- これを知ると何ができるか：サービスの言葉が分かれば、文書を読むときも、関わる人と話すときも推測に頼らずに済む。
- 問い：このプロジェクトで、この言葉は何を意味しますか？
- 用語：個人投資家
- 選択肢：
  - a) 実際の注文を出さずに、売買した場合の損益を試すこと。
  - b) **（正解）** ミライ資産ノートを使って、自分の資産を記録する利用者。
  - c) 外部から届いたファイルを検証して、データベースに登録する処理。
  - d) 保有数量に最新の終値と為替レートを掛けた、円での金額。

### 15. `role-part`（relationships）— 価値あり

- 学習目標：ある仕事をプロジェクトのどの部品が担うかを言える。
- これを知ると何ができるか：プロジェクトのふるまいを変えるとき、どこから手を付ければよいかが分かる。
- 問い：これを担うのはどの部品ですか？README かパッケージのコメントが書いているものを選んでください。
- 担うこと：ミライ資産ノートの Azure 基盤を Terraform で管理するリポジトリ。
- 選択肢：
  - a) **（正解）** mirai-infra
  - b) mirai-docs
  - c) mirai-docs/adr

### 16. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0006: 為替取込は毎朝 1 回だけ動かす
- 決定：為替取込のジョブは毎朝 6 時に 1 回だけ動かし、失敗したときは運用担当者が手で再実行する。
- 選択肢：
  - a) 要件定義書の一文が長く、読む人によって受け取り方が違っていた。
  - b) **（正解）** 配信事業者は終値のファイルを毎朝 1 回だけ配る。
  - c) API の流量制御とバージョンの切り替えをアプリの外で行いたい。
  - d) アプリは四つ、ジョブは一つで、運用担当者は二人しかいない。

### 17. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：module.key_vault
- 選択肢：
  - a) module.spot_fx_feed
  - b) module.monitoring
  - c) module.service_bus
  - d) **（正解）** module.identity

### 18. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：module.container_apps
- 関係の種類：depends_on
- 選択肢：
  - a) **（正解）** module.identity
  - b) module.front_door
  - c) module.api_management
  - d) module.key_vault

### 19. `flow-step`（relationships）— 価値あり

- 学習目標：サービスの処理の流れを、文書が並べている手順どおりにたどれる。
- これを知ると何ができるか：順番が分かれば、何かがおかしいときに、依頼や処理がどこまで進んでいるかが分かる。
- 問い：この流れで、この手順のすぐ次に来るのはどれですか？
- 流れ：決済設計_プレミアムプラン課金_申込フロー_シーケンス図
- 手順：カードに課金する
- 選択肢：
  - a) 結果をキュー billing-events に入れる
  - b) 申込の完了をプッシュ通知で知らせる
  - c) worker が契約の状態を更新する
  - d) **（正解）** Webhook で 課金の結果を知らせる

### 20. `term-meaning`（recognition）— 弱い：定義に「売買」が入っていて、言葉から推測できる

- 学習目標：サービスの言葉が何を意味するかを、用語の一覧の定義どおりに言える。
- これを知ると何ができるか：サービスの言葉が分かれば、文書を読むときも、関わる人と話すときも推測に頼らずに済む。
- 問い：このプロジェクトで、この言葉は何を意味しますか？
- 用語：模擬売買
- 選択肢：
  - a) 銘柄の価格が条件に合ったときに送る通知。
  - b) ミライ資産ノートを使って、自分の資産を記録する利用者。
  - c) 運営画面を使って、サービスを運用する社内の担当者。
  - d) **（正解）** 実際の注文を出さずに、売買した場合の損益を試すこと。
