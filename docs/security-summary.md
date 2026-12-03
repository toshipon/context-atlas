# セキュリティの要約（審査担当向け）

Context Atlas（`atlas`）を社内で使ってよいかを判断する人のための 1 枚です。何が、いつ、どこへ出るか、
どう止めるかだけを書きます。統制の一覧と根拠のテストは [security.md](security.md#threats-and-controls)
にあり、下の表の「統制」欄はその表の行名です。

## 前提

- 1 つのバイナリが手元で動きます。テレメトリはありません。外部サービスへの書き込みは一切しません。
- インデックス（`.atlas/atlas-index.json`）はプロジェクトの中に置き、所有者だけが読めるファイルとして書きます。Git には入れません（`atlas doctor` が確かめます）。
- クイズの回答の記録はプロジェクトの中に置きません。実行する人の設定フォルダ（`$XDG_CONFIG_HOME/context-atlas/learning/`、なければ `~/.config/context-atlas/learning/`）に、案件ごとに置きます（ADR 0097）。
- 設定ファイル `.atlas/config.json` はリポジトリに含められるので、そこからはプログラム・接続先・認証情報を一切読みません。これらは実行する人の環境変数からだけ読みます。

## このマシンの外に出るもの

| いつ                                                                                                                                                                                     | 何が                                                                                                                                                                                                                                                                                                         | どこへ                                                                                         | 条件                                                                            | 統制（security.md）                                                                                                                      |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `atlas index` / `atlas status --verify` / `atlas serve --refresh`（GitHub・Jira・Confluence・Google Drive をソースにしたとき。`--refresh` は指定した間隔で問い合わせ直します、ADR 0073） | GET のリクエストと認証情報。本文は受け取るだけで、送りません                                                                                                                                                                                                                                                 | 環境変数で指定したサービスのアドレス                                                           | `--allow-network` を付けたときだけ                                              | Data leaves the machine without consent / A configuration sends a credential somewhere, or names what to send                            |
| `atlas summarize`                                                                                                                                                                        | `"agentExtraction": true` を付けたソースの抜粋（秘密情報は伏せ字）と、レコードの名前                                                                                                                                                                                                                         | `--provider` で指定したモデル（`claude -p` などのプログラム、Anthropic、OpenAI、Azure OpenAI） | `--allow-network` を付けたときだけ。ただし `ATLAS_MODEL_LOCAL=1` は例外（下記） | `atlas summarize` sends private text to a model (ADR 0027)                                                                               |
| `atlas ask` / `atlas serve` の質問欄                                                                                                                                                     | 質問と、同じ条件の抜粋（1 回に最大 12 か所・各 40 行）                                                                                                                                                                                                                                                       | 同上（既定は `claude -p`）                                                                     | 同上                                                                            | `atlas ask` and `atlas serve` send private text to a model, or keep a conversation (ADR 0048)                                            |
| `atlas mcp`                                                                                                                                                                              | インデックスの内容を、起動したエージェントに標準入出力で渡します。本文を引用するのは `"agentAccess": true` のソースだけです                                                                                                                                                                                  | MCP クライアント（そのエージェントが使うモデルへ渡る可能性があります）                         | エージェントが呼び出したとき。読み取りだけ                                      | An agent changes the project through the server, or the server is reached by something else                                              |
| `atlas mcp --projects`（ADR 0116）                                                                                                                                                       | 登録した案件ごとに、呼び出しが名指した 1 つの案件の内容だけを渡します。どの案件の本文を引用するか（`agentAccess`）はその案件の設定で決まり、案件をまたいで混ぜません。応答には必ず案件 ID と表示名が入ります。`list_projects` が渡すのは ID・表示名・最終 index の時刻・件数だけで、ディレクトリは渡しません | 同上                                                                                           | 同上                                                                            | An agent answers about one project from what another holds, or reads a project nobody registered (one server of every project, ADR 0116) |
| `atlas explore` / `atlas export`                                                                                                                                                         | メタデータと所在（`--evidence-text` を付けると、`agentAccess` のソースの本文も含めます）                                                                                                                                                                                                                     | 書き出したファイル。共有するかどうかは人が決めます                                             | コマンドを実行したとき                                                          | An agent reading CLI output or a pasted prompt receives content the owner did not mean to share                                          |

`atlas serve` は 127.0.0.1 だけで待ち受けます。会話はメモリにだけ置き、ディスクには書きません。`atlas index` の
エージェント抽出は、このビルドではプロバイダを持たないため実行されません。

**`ATLAS_MODEL_LOCAL=1` は申告です。** `ATLAS_MODEL_COMMAND` のプログラムが外へ送らないという、実行する人の
申告にすぎず、atlas は確かめません。`atlas doctor` はこの設定を warning として表示します。

## 値を出さないもの

宣言が「表示しない」と言っている値は、インデックスに記録せず、引用もせず、モデルにも送りません（ADR 0095、ADR 0099）。

- Terraform の `sensitive = true` の変数の既定値と、`sensitive = true` の output の値
- CloudFormation の `NoEcho` のパラメータの既定値
- 上の変数やパラメータに、tfvars ファイル、パラメータファイル、ネストしたスタック、ソース内のモジュールの呼び出しが渡す値。宣言を読めずに sensitive かどうか分からない値も同じ扱いです
- 秘密情報らしい名前（`password`、`token` など）の値と、その隣のコメント

インデックスには値を記録せず、「sensitive なので値は示さない」という記録だけを残します（explorer の日本語表示では「〜の既定値は示しません。変数が sensitive と宣言されているためです。」）。その行は、`agentAccess` を付けたソースでも `context --evidence-text`、explorer、`atlas export`（html / wiki / snapshot）、`atlas mcp` の引用に含めず（`value_withheld`）、`atlas ask` と `atlas summarize` がモデルに送る抜粋からも除きます。修正前の `summarize` が書いた説明文にその行を引いた文があれば、表示しません。

secret らしい語（`password`、`passwd`、`pwd`、`secret`、`token`、`api_key`、`access_key`、`private_key`、`credential`。大文字小文字、`_` と `-` の違い、`_` の有無を問いません）を含む行も、設定でも文書でも、同じように引用せず、モデルにも送りません（ADR 0099 の決定 5）。理由は「secret らしい語を含むため」（`secret_like_word`）と記録します。検索用の語も残しません。値が secret でなくても、語を含む行は伏せます（オーナーの判断です）。語の一覧はコードの 1 か所（`pipeline.SecretWords`）にあり、Terraform と CloudFormation で値を伏せる名前の判定も同じ一覧を使います。

変数の description、CloudFormation の Description、コメント、文書の見出しなど、ソースが自分の言葉で書いた文が秘密らしいとき（既知の秘密の形、または上の語のあとに値が続くもの。例：`Master password Inv3nted-77`、`Use api_key Abc-12 to reach`）は、インデックスにも保存しません（ADR 0099 の決定 6）。インデックスには「説明は秘密らしいため出しません」とだけ残すので、explorer、`atlas export` のすべての形式、`search`・`inspect`・`context`、`atlas mcp`、モデルに送る抜粋のどこにも出ません。判定はコードの 1 か所（`pipeline.ReadsAsSecret`）です。

**この版より前の index は作り直してください。** 以前の版が書いたインデックスと explorer には、こうした文がそのまま入っていることがあります。`atlas doctor` の `index-secrets` は、インデックス、`.atlas/atlas-state.jsonl`、`.atlas/explorer.html`、`.atlas/atlas-explanations.json` を同じ判定で調べ、見つかれば「要対応」と件数と場所（レコードの ID と欄、または行。本文は出しません）を出します。見つからないときも、調べた規則の一覧と、調べていない形を出します。以前に書き出した snapshot、ページ、wiki、監査パックは `atlas doctor --scan <ファイルかディレクトリ>` で同じように調べられ、見つかれば `atlas export` で書き出し直すよう言います。そのあいだは `atlas explore` などもそのインデックスを読みません。`atlas index` と `atlas explore` を実行すると、前回の記憶（`.atlas/atlas-state.jsonl`）にかかわらず、その文を含まないものに書き直されます。以前に `atlas export` で書き出して共有したファイルは、atlas からは直せないので、書き出し直して差し替えてください。

語を伴わなくても、形で秘密と分かるものは同じように扱います（ADR 0099 の決定 7）。JWT、`ghp_`・`gho_`・`ghu_`・`ghs_`・`github_pat_` などの GitHub のトークン、Azure の `AccountKey=`・`SharedAccessKey=`・`SharedAccessSignature`・URL の `sig=`、`Authorization:` ヘッダと `Basic`・`Bearer` の値、PEM の `BEGIN … KEY` のブロック、`login admin/…` や `user:pass@host` のようなユーザーとパスワードの組、AWS のアクセスキー ID（`AKIA` などで始まる 20 字以上）、長いランダムな英数字列（大文字・小文字・数字が混ざった 24 字以上）です。インデックスでは `[redacted]` に置き換え、そうした行は `secret_like_word` として引用せず、モデルにも送りません。誤って伏せる行が出ることがあります（オーナーの判断です）。`sensitive = true` の変数と output、`NoEcho` のパラメータは、description もインデックスに保存せず、「説明は出しません。sensitive と宣言されているためです。」とだけ残します。判定はコードの 1 か所です。形の規則は `pipeline` の 1 つの表にあり、保存する文は `pipeline.ReadsAsSecret`、引用・送信する行は `pipeline.HeldLines` で判定します（決定 9 で 1 つにしました）。インデックスの保存、`ask`・`summarize` の除外、`atlas mcp`、explorer、`atlas export`、`doctor`、監査パックのすべてがこれを使います。

ログインに使う語の近くにある値も伏せます（ADR 0099 の決定 8）。`login`・`user`・`id`・`pass`・`pw`・`passphrase`・`secret`・`key`・`token`・`パスワード`・`暗証`・`合言葉` などの語のあと 2 語以内（同じ行、区切りは `:`・`/`・`,`・`、`・`=` と空白）にある 6 文字以上の語（`login: svc / …`、`ID svc, PW …`、`ユーザー svc、パスワード …`、`pass=…`）、`… is the root passphrase`、`ssh svc@host with …`、単独の `svc:…`、語のない 40 文字前後の base64 風の文字列です。`user`・`id`・`key` などよく使う語のあとは、数字か記号を含む語だけを伏せます。誤って伏せる行が出ることがあります（オーナーの判断です）。秘密を検出したインデックス（以前の版が書いたものを含む）は、`ask`・`export` だけでなく `search`・`context`・`inspect`・`impact`・`atlas mcp` などインデックスを読むすべてのコマンドが同じエラー（`secret_detected`）で読みません。`atlas doctor` は「規則 N 件の範囲で検出なし」と、規則の対象外の形を例つきで出し、規則が更新されたあとのインデックスには `secret-rules` で「--full で再 index してください」と出します。伏せた値だけが変わったとき、`atlas diff` は「値は非公開で変わりました」と出します。`atlas ask --dry-run --report` の資料には、このマシンのソースについて送る本文の節があり、秘密の語に近い行は「要確認」として送りません。

引用・送信する行の判定は 1 つの関数（`pipeline.HeldLines`）です（ADR 0099 の決定 9）。`ask` はその行だけを除いて送り、`context --evidence-text`・explorer・`atlas export`・`atlas mcp` は、その行を含む本文を引用しません。秘密の語に近いとして除いた行に続く、値だけに見える短い行（3 語以内、英数字だけ）も除くので、「社外秘のキーは次の通り」の次の 2 行に分けて書いた値も送りません。`askSecret` や `secretscan` のようなコードの名前だけで値を伴わない行は除きません。値を伴う行は、名前の一部でも今までどおり除きます。除いた理由には、反応した語か規則の名前を添えます（本文は出しません）。`atlas ask --dry-run --report` の資料は、先頭で規則の対象外の形（2 行に分かれた値、ラベルのない短い文字列など）がありうることを言い、24 文字未満の孤立した英数字だけの行に ⟵ の印を付けます。インデックスが別の版の規則で書かれているときは、インデックスを読むコマンドが 1 行の警告を出し、`ask`・`summarize`・`serve` の質問はモデルに何も送りません。秘密を検出したインデックスを拒むときは、場所（レコードの ID と欄）を添えます。伏せた値が変わったときは、2 つの snapshot の `atlas diff` が「値は非公開で変わりました」と出します（鍵は `.atlas/snapshot-key`）。

`atlas doctor --json` の `index-secrets` と `export-secrets` は、規則ごとに次の説明と例（架空の値、… で省略）を `rules` に出します。

| 規則                | 何を探すか                                                                 | 例                                                            |
| ------------------- | -------------------------------------------------------------------------- | ------------------------------------------------------------- |
| `private-key-block` | PEM 形式の鍵のブロック。                                                   | `-----BEGIN … KEY----- から -----END … KEY----- まで`         |
| `aws-access-key-id` | AWS のアクセスキー ID。                                                    | `AKIA… (AKIA と英大文字・数字 16 文字以上)`                   |
| `github-token`      | GitHub のトークン。                                                        | `ghp_… (16 文字以上)`                                         |
| `slack-token`       | Slack のトークン。                                                         | `xoxb-… (10 文字以上)`                                        |
| `stripe-key`        | Stripe の秘密鍵。                                                          | `sk_live_… (16 文字以上)`                                     |
| `google-api-key`    | Google の API キー。                                                       | `AIza… (39 文字)`                                             |
| `jwt`               | JSON Web Token。                                                           | `eyJ… . eyJ… . …`                                             |
| `url-credentials`   | URL の中のパスワード。                                                     | `https://svc:…@db.example.test`                               |
| `azure-account-key` | Azure Storage や Service Bus の接続文字列のキー。                          | `AccountKey=…`                                                |
| `azure-sas`         | Azure の共有アクセス署名（SAS）。                                          | `…&sig=…`                                                     |
| `auth-header`       | Authorization ヘッダーの値と、Basic や Bearer の資格情報。                 | `Authorization: Bearer …`                                     |
| `login-pair`        | login のあとに書いたユーザーとパスワードの組。                             | `login admin/… (数字か記号を含む)`                            |
| `user-pass-at`      | ホストの前に書いたユーザーとパスワード。                                   | `svc:…@db.example.test`                                       |
| `high-entropy`      | 24 文字以上のランダムに見える文字列。                                      | `大文字・小文字・数字が 2 つ以上ずつ混ざった 24 文字以上の列` |
| `worded-value`      | ログインの語（password・login・user・key など）の 2 語以内にある値。       | `login: svc / … 、ユーザー svc、パスワード …`                 |
| `value-before-word` | パスワードだと書かれた、その前の値。                                       | `… is the root passphrase`                                    |
| `ssh-with`          | ssh コマンドに添えて書いた値。                                             | `ssh svc@bastion with …`                                      |
| `colon-pair`        | コロンでつないだユーザーとパスワード（単独で書いたもの）。                 | `svc:… (大文字・小文字・数字が混ざる)`                        |
| `base64-40`         | / か + を含む 40 文字前後の base64（AWS のシークレットアクセスキーの形）。 | `40 文字前後の base64 の列`                                   |
| `named-secret-pair` | 秘密らしい名前と値の組（環境変数の一覧など）。                             | `name: DB_PASSWORD, value: "…"`                               |
| `env-secret`        | 秘密らしい名前の環境変数の NAME=value。                                    | `DB_PASSWORD=…`                                               |
| `assigned-secret`   | 秘密らしい名前に引用符で与えた値。                                         | `api_key = "…"`                                               |
| `secret-like-text`  | password や token などの語と、そのあとの値。                               | `the password is …`                                           |

宣言がなく、名前にも特徴がなく、行にも上の語を含まず、上のどの形でもない値は対象外です。記録も引用もされます。

## 送る前に確かめる（承認資料）

```sh
atlas summarize --dry-run --report approval.md            # 送るファイルと行の範囲、送信先、日時
atlas ask "質問" --dry-run --report ask.md                 # 1 つの質問で送る範囲
atlas summarize --dry-run --report approval.md --lang ja  # 日本語の資料
```

どちらもモデルには何も送りません。資料には、作成日時、プロバイダと送信先（ホスト名まで）、送ってよいソース、ファイルごとの
行の範囲、送らないソースの件数、止め方が載ります。実際に送ったプロンプトと返答は、`summarize` の場合
`.atlas/summarize-log/` に記録されます。

`ask --dry-run --report` と `summarize --dry-run --report` の資料には「除いた行」の表もあります。値を伏せている行（sensitive などの宣言。ADR 0099）、
secret らしい語を含む行、モデルへの指示らしい文（「ignore all previous instructions」など）を含む行のため送らなかった根拠と、
`agentExtraction` のないソースの根拠を、ファイルと行（行のない根拠は「ファイル全体」）と理由で挙げます。`--json` では `leftOut` です。
行の本文は載せません（ADR 0109）。dry-run は何も送らないので、`ATLAS_OFFLINE=1` の環境でも作れます。

## 監査に残す

```sh
atlas export --format audit-pack --out audit-2026-11-30   # 1 つのディレクトリにまとめる（--confirmed-only も渡せる）
cd audit-2026-11-30 && shasum -a 256 -c SHA256SUMS
atlas diff old/snapshot.json audit-2026-11-30/snapshot.json   # 2 つの snapshot の差
```

監査パックには `explorer.html`、`wiki/`、`structure.drawio`、`snapshot.json`、`doctor.json`（`doctor --json` の出力）、
`send-log.json`（直近の `summarize` の送信ログのパス・サイズ・SHA-256。ログ自体はプロンプトを含むので写しません）と、
それらの `SHA256SUMS` が入ります。書き出したファイルは、`doctor.json` と `SHA256SUMS` を書く前に秘密らしい文がないか同じ判定で読み直し、見つかればパックを空に戻して、ファイルと場所を出して止まります（`--force` を付けたときだけ、そのまま書き出し、`doctor.json` の `packSecrets` に「要対応」と場所を残します）。`doctor.json` の `packSecrets` に、調べたファイルと規則を残します。snapshot（バージョン 2）は、本文を含めずに、全レコードの ID・種類・状態・根拠の ID と、
全根拠の場所と照合結果（`fetched` / `stale` / `inaccessible`）を持ちます。`atlas diff` は、追加・削除・状態が変わった
レコードと、状態が変わった根拠を、ID と `ファイル:行` つきで出します（ADR 0109）。

## 止め方

| 止めたいもの                       | 方法                                                                                                                                                      |
| ---------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| すべての接続とモデルへの送信       | 環境変数 `ATLAS_OFFLINE=1`。どのコマンドも `--allow-network` を拒否し（`serve --refresh` が裏で走らせる index も同じ）、fake 以外のプロバイダを作りません |
| あるソースの本文をモデルに送ること | `.atlas/config.json` でそのソースの `agentExtraction` を外す                                                                                              |
| エージェントへの本文の引用         | `.atlas/config.json` でそのソースの `agentAccess` を外す                                                                                                  |
| 個々の実行での送信                 | `--allow-network` を付けない                                                                                                                              |

状態は `atlas doctor` の `offline` と `model` の行で確かめられます（ADR 0071、0108）。`model` の行は、今の環境で
`ask`・`serve`・`summarize` のプロンプトがどこへ行くか（なし／このマシンのプログラム／このマシンの外のアドレス）と、
`--allow-network` が要るかを 1 行で言います。`--json` では `sendsTo` に同じことがコマンドごとにあります。
各行の次の行は、その行が保証すること・しないことです（たとえば `index-secrets` はメッセージに挙げた形と「secret らしい語＋値」による
検出で、`.atlas/` のインデックス・実行の記憶・explorer・説明だけを調べます。ほかの形の秘密情報がないことや、`atlas export` で書き出したファイルの中身は保証しません。後者は `--scan` で調べます）。

## 配布物の確認

```sh
CGO_ENABLED=0 go build -trimpath -o dist/atlas ./cmd/atlas
node scripts/release-evidence.ts --out dist/evidence dist/atlas
```

`dist/evidence/` に、Go モジュールの SBOM（`sbom-go.cdx.json`、CycloneDX 1.5）、pnpm パッケージの SBOM
（`sbom-pnpm.cdx.json`。開発時にだけ使うものは `scope: excluded`）、各ファイルの SHA-256（`SHA256SUMS`）を
書きます。Go モジュールは標準ライブラリ以外に依存しません（ADR 0010）。署名と公開はしません。

### 署名がない配布物の確かめ方

署名がないので、バイナリと同じ経路で届いた `SHA256SUMS` は、バイナリと一緒に差し替えられているかもしれません。
`SHA256SUMS` だけは別の経路で受け取ります（作った人から直接、チャットや対面で、など。バイナリを送った経路とは
別のもの）。そのうえで次を実行します。

```sh
shasum -a 256 -c SHA256SUMS --ignore-missing         # 受け取ったファイルが SHA256SUMS の行と一致するか
./atlas doctor --verify-build SHA256SUMS             # いま動いているプログラムが SHA256SUMS の行にあるか（build の行）
./atlas doctor --verify-build SHA256SUMS --snapshot snapshot.json   # snapshot の tool.build も行にあるか（snapshot-build の行）
```

`build` と `snapshot-build` は、一致すれば `ok`、しなければ `failed`（終了コード 1）です。確かめるのは SHA-256 が
ファイルの行にあることだけで、`SHA256SUMS` 自体が正しいことは、受け取った経路でしか保証できません（ADR 0108）。

## 残るリスク

security.md の「Residual risks」を参照してください。特に、秘密情報の検出はパターンによるもので、
名前や形式に特徴のない文字列は検出できません。共有する前に、書き出したファイルを人が確かめてください。
