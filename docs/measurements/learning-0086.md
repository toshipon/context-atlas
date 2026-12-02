# 学習：最初の 20 問と、その価値（ADR 0086）

`atlas init` と `atlas index` で各プロジェクトのファイルから索引を作り、`atlas quiz --limit 20` が最初に出す問題を、`atlas quiz answer --json` で正解と解説ごと書き出した。採点は作者（実装者）が手で行った。基準は「新しく来た人・引き継いだ人がこの問題に答えられると、仕様・構成・決定の理由を自分の言葉で説明できるようになるか」「選択肢がもっともらしく、名前や長さで答えが分からないか」の 2 つで、どちらかを満たさないものを「弱い」とした。

| プロジェクト                                                                 | 出題できる問題 | 書き出した問題 | 価値あり | 割合 |
| ---------------------------------------------------------------------------- | -------------: | -------------: | -------: | ---: |
| AWS（`examples/synthetic-aws-project`）                                      |              4 |              4 |        4 | 100% |
| Azure（`examples/synthetic-azure-project`）                                  |             31 |             20 |       18 |  90% |
| コード（`examples/synthetic-code-project`）                                  |              9 |              9 |        8 |  89% |
| big-picture（`examples/synthetic-big-picture-project`）                      |             50 |             20 |       17 |  85% |
| context-atlas 自身（このリポジトリを `atlas init --ignore-fixtures` で索引） |            356 |             20 |       16 |  80% |
| 合計                                                                         |                |             73 |       63 |  86% |

変更前（`511b595`）は、AWS の最初の 20 問のうち 13 問がファイル・ディレクトリ・文書を選択肢にした「変更の影響」、Azure は 11 問が「コメントの文面当て」（うち 4 問の選択肢にプロンプトインジェクションの文）、コード は 10 問が `part_of` の行き先当てだった。

AWS とコードは問題が 20 問に満たない。AWS はリソースが 3 つ・リスクが 1 つで、正解と同じ種類の誤答を 2 つそろえられる問いが 4 問しかない。誤答が足りない問いは出さない（ADR 0086 の門）。

## 画面

回答前（学習目標を問いの上に出す）と回答後（なぜ大事か、もっと読む：Deep Dive とウィキのページ、答えの根拠）。

![big-picture：決定の理由（回答前）](learning-0086/bigpicture-decision-question.png)

![big-picture：決定の理由（回答後）](learning-0086/bigpicture-decision-answered.png)

![Azure：コメントが書いている理由（回答後）](learning-0086/azure-comment-answered.png)

![big-picture：変更の影響（回答後）](learning-0086/bigpicture-impact-answered.png)

![AWS：食い違い（回答後）](learning-0086/aws-conflict-answered.png)

## AWS（`examples/synthetic-aws-project`）

出題できる問題 4 問のうち、最初に出る 4 問。価値あり 4 / 4。

### 1. `conflict-subject`（rationale）— 価値あり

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

### 2. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0003: Database backup retention
- 決定：Set the backup retention period to 14 days.
- 対象：backup_retention_period
- 選択肢：
  - a) The orders database must survive the loss of one availability zone without manual intervention.
  - b) REQ-002 requires the orders database to survive the loss of one availability zone.
  - c) **（正解）** REQ-001 requires at least 14 days of automated backups. Until now the database kept 7 days.

### 3. `proposal-change`（impact）— 価値あり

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

### 4. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0005: Multi-AZ database
- 決定：Run the orders database as a Multi-AZ deployment.
- 選択肢：
  - a) REQ-001 requires at least 14 days of automated backups. Until now the database kept 7 days.
  - b) Orders are lost until a backup is restored to a new instance
  - c) **（正解）** REQ-002 requires the orders database to survive the loss of one availability zone.
  - d) Automated database backups must be retained for at least 14 days, so that data can be restored after an error that goes unnoticed for up to two weeks.

## Azure（`examples/synthetic-azure-project`）

出題できる問題 31 問のうち、最初に出る 20 問。価値あり 18 / 20。

### 1. `comment-reason`（rationale）— 価値あり

- 学習目標：あるものがなぜそう設定されているかを、書いた人が隣のコメントに残した理由で説明できる。
- これを知ると何ができるか：コメントにしか残っていない理由は、知らずに元へ戻してしまいやすい。理由を知っていれば、うっかり変えずに済む。
- 問い：これはなぜこうなっているのですか？ソースで隣にあるコメントが理由を書いています。どれですか？
- コメントが付いているもの：azurerm_network_security_group.app
- 場所：modules/network/main.tf
- 選択肢：
  - a) **（正解）** WI #4127: 社内プロキシ経由の HTTPS だけを許可する。全開放は監査で指摘されたため廃止。
  - b) WI #4127: 本番は社内プロキシの出口アドレスだけを許可する。
  - c) WI #4250: 旧ログ用ストレージは監査の保管期限が切れるまで残す。Terraform の管理からだけ外す。
  - d) リソースグループ名は命名規約 (WI #4099) に従う。

### 2. `comment-reason`（rationale）— 価値あり

- 学習目標：あるものがなぜそう設定されているかを、書いた人が隣のコメントに残した理由で説明できる。
- これを知ると何ができるか：コメントにしか残っていない理由は、知らずに元へ戻してしまいやすい。理由を知っていれば、うっかり変えずに済む。
- 問い：これはなぜこうなっているのですか？ソースで隣にあるコメントが理由を書いています。どれですか？
- コメントが付いているもの：azurerm_role_assignment.vault_reader
- 場所：modules/app/main.tf
- 選択肢：
  - a) リソースグループ名は命名規約 (WI #4099) に従う。
  - b) WI #4127: 社内プロキシ経由の HTTPS だけを許可する。全開放は監査で指摘されたため廃止。
  - c) 開発環境では監査ログを集めない。費用を抑えるため (WI #4311)。
  - d) **（正解）** Key Vault のシークレットを読むための権限。書き込み権限は付けない (WI #4188)。

### 3. `comment-reason`（rationale）— 価値あり

- 学習目標：あるものがなぜそう設定されているかを、書いた人が隣のコメントに残した理由で説明できる。
- これを知ると何ができるか：コメントにしか残っていない理由は、知らずに元へ戻してしまいやすい。理由を知っていれば、うっかり変えずに済む。
- 問い：これはなぜこうなっているのですか？ソースで隣にあるコメントが理由を書いています。どれですか？
- コメントが付いているもの：azurerm_role_assignment.deployer
- 場所：env/prod/main.tf
- 選択肢：
  - a) リソースグループ名は命名規約 (WI #4099) に従う。
  - b) 開発環境では監査ログを集めない。費用を抑えるため (WI #4311)。
  - c) **（正解）** 本番だけ: デプロイ用サービスプリンシパルにリソースグループの共同作成者を付与する。
  - d) WI #4127: 社内プロキシ経由の HTTPS だけを許可する。全開放は監査で指摘されたため廃止。

### 4. `comment-reason`（rationale）— 価値あり

- 学習目標：あるものがなぜそう設定されているかを、書いた人が隣のコメントに残した理由で説明できる。
- これを知ると何ができるか：コメントにしか残っていない理由は、知らずに元へ戻してしまいやすい。理由を知っていれば、うっかり変えずに済む。
- 問い：これはなぜこうなっているのですか？ソースで隣にあるコメントが理由を書いています。どれですか？
- コメントが付いているもの：data.azurerm_key_vault.shared
- 場所：env/prod/data.tf
- 選択肢：
  - a) WI #4250: 旧ログ用ストレージは監査の保管期限が切れるまで残す。Terraform の管理からだけ外す。
  - b) **（正解）** 共有 Key Vault は基盤チームの別リポジトリで管理している。ここでは参照だけする。
  - c) ストレージアカウント名にはハイフンを使えない。
  - d) WI #4203: 夜間バッチの二重起動を防ぐため Single のままにする。Multiple への変更は禁止。

### 5. `comment-reason`（rationale）— 価値あり

- 学習目標：あるものがなぜそう設定されているかを、書いた人が隣のコメントに残した理由で説明できる。
- これを知ると何ができるか：コメントにしか残っていない理由は、知らずに元へ戻してしまいやすい。理由を知っていれば、うっかり変えずに済む。
- 問い：これはなぜこうなっているのですか？ソースで隣にあるコメントが理由を書いています。どれですか？
- コメントが付いているもの：local.resource_group_name
- 場所：env/prod/locals.tf
- 選択肢：
  - a) 本番だけ: デプロイ用サービスプリンシパルにリソースグループの共同作成者を付与する。
  - b) ストレージアカウント名にはハイフンを使えない。
  - c) 共有 Key Vault は基盤チームの別リポジトリで管理している。ここでは参照だけする。
  - d) **（正解）** リソースグループ名は命名規約 (WI #4099) に従う。

### 6. `comment-reason`（rationale）— 価値あり

- 学習目標：あるものがなぜそう設定されているかを、書いた人が隣のコメントに残した理由で説明できる。
- これを知ると何ができるか：コメントにしか残っていない理由は、知らずに元へ戻してしまいやすい。理由を知っていれば、うっかり変えずに済む。
- 問い：これはなぜこうなっているのですか？ソースで隣にあるコメントが理由を書いています。どれですか？
- コメントが付いているもの：revision_mode
- 場所：modules/app/main.tf
- 選択肢：
  - a) WI #4127: 本番は社内プロキシの出口アドレスだけを許可する。
  - b) **（正解）** WI #4203: 夜間バッチの二重起動を防ぐため Single のままにする。Multiple への変更は禁止。
  - c) 本番だけ: デプロイ用サービスプリンシパルにリソースグループの共同作成者を付与する。
  - d) WI #4250: 旧ログ用ストレージは監査の保管期限が切れるまで残す。Terraform の管理からだけ外す。

### 7. `comment-reason`（rationale）— 価値あり

- 学習目標：あるものがなぜそう設定されているかを、書いた人が隣のコメントに残した理由で説明できる。
- これを知ると何ができるか：コメントにしか残っていない理由は、知らずに元へ戻してしまいやすい。理由を知っていれば、うっかり変えずに済む。
- 問い：これはなぜこうなっているのですか？ソースで隣にあるコメントが理由を書いています。どれですか？
- コメントが付いているもの：enable_vault_diagnostics
- 場所：env/dev/main.tf
- 選択肢：
  - a) **（正解）** 開発環境では監査ログを集めない。費用を抑えるため (WI #4311)。
  - b) リソースグループ名は命名規約 (WI #4099) に従う。
  - c) Key Vault のシークレットを読むための権限。書き込み権限は付けない (WI #4188)。
  - d) WI #4127: 社内プロキシ経由の HTTPS だけを許可する。全開放は監査で指摘されたため廃止。

### 8. `comment-reason`（rationale）— 価値あり

- 学習目標：あるものがなぜそう設定されているかを、書いた人が隣のコメントに残した理由で説明できる。
- これを知ると何ができるか：コメントにしか残っていない理由は、知らずに元へ戻してしまいやすい。理由を知っていれば、うっかり変えずに済む。
- 問い：これはなぜこうなっているのですか？ソースで隣にあるコメントが理由を書いています。どれですか？
- コメントが付いているもの：allowed_source_ranges
- 場所：env/prod/main.tf
- 選択肢：
  - a) **（正解）** WI #4127: 本番は社内プロキシの出口アドレスだけを許可する。
  - b) WI #4203: 夜間バッチの二重起動を防ぐため Single のままにする。Multiple への変更は禁止。
  - c) リソースグループ名は命名規約 (WI #4099) に従う。
  - d) WI #4250: 旧ログ用ストレージは監査の保管期限が切れるまで残す。Terraform の管理からだけ外す。

### 9. `comment-reason`（rationale）— 価値あり

- 学習目標：あるものがなぜそう設定されているかを、書いた人が隣のコメントに残した理由で説明できる。
- これを知ると何ができるか：コメントにしか残っていない理由は、知らずに元へ戻してしまいやすい。理由を知っていれば、うっかり変えずに済む。
- 問い：これはなぜこうなっているのですか？ソースで隣にあるコメントが理由を書いています。どれですか？
- コメントが付いているもの：removed azurerm_storage_account.legacy_logs
- 場所：env/prod/main.tf
- 選択肢：
  - a) Key Vault のシークレットを読むための権限。書き込み権限は付けない (WI #4188)。
  - b) 本番だけ: デプロイ用サービスプリンシパルにリソースグループの共同作成者を付与する。
  - c) **（正解）** WI #4250: 旧ログ用ストレージは監査の保管期限が切れるまで残す。Terraform の管理からだけ外す。
  - d) 共有 Key Vault は基盤チームの別リポジトリで管理している。ここでは参照だけする。

### 10. `comment-reason`（rationale）— 価値あり

- 学習目標：あるものがなぜそう設定されているかを、書いた人が隣のコメントに残した理由で説明できる。
- これを知ると何ができるか：コメントにしか残っていない理由は、知らずに元へ戻してしまいやすい。理由を知っていれば、うっかり変えずに済む。
- 問い：これはなぜこうなっているのですか？ソースで隣にあるコメントが理由を書いています。どれですか？
- コメントが付いているもの：local.storage_prefix
- 場所：modules/monitoring/main.tf
- 選択肢：
  - a) **（正解）** ストレージアカウント名にはハイフンを使えない。
  - b) 本番だけ: デプロイ用サービスプリンシパルにリソースグループの共同作成者を付与する。
  - c) 共有 Key Vault は基盤チームの別リポジトリで管理している。ここでは参照だけする。
  - d) 開発環境では監査ログを集めない。費用を抑えるため (WI #4311)。

### 11. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：azurerm_user_assigned_identity.app
- 選択肢：
  - a) **（正解）** azurerm_role_assignment.vault_reader
  - b) azurerm_subnet_network_security_group_association.app
  - c) azurerm_private_dns_zone_virtual_network_link.vault
  - d) azurerm_subnet.main

### 12. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：azurerm_subnet.main
- 選択肢：
  - a) **（正解）** azurerm_network_security_group.app
  - b) azurerm_storage_account.logs
  - c) azurerm_private_dns_zone.vault
  - d) azurerm_private_dns_zone_virtual_network_link.vault

### 13. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：azurerm_resource_group.main
- 選択肢：
  - a) **（正解）** azurerm_role_assignment.deployer
  - b) data.azurerm_key_vault.shared
  - c) data.azurerm_client_config.current
  - d) data.azurerm_key_vault_secret.alert_webhook

### 14. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：azurerm_storage_account.logs
- 選択肢：
  - a) azurerm_resource_group.main
  - b) azurerm_role_assignment.deployer
  - c) **（正解）** azurerm_monitor_diagnostic_setting.vault
  - d) data.azurerm_client_config.current

### 15. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：azurerm_log_analytics_workspace.main
- 選択肢：
  - a) azurerm_subnet.main
  - b) azurerm_subnet_network_security_group_association.app
  - c) azurerm_virtual_network.main
  - d) **（正解）** azurerm_monitor_diagnostic_setting.vault

### 16. `change-reaches`（impact）— 弱い：データソース（実行中のクライアントの設定）が答えで、新しく来た人が最初に知る必要は薄い

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：data.azurerm_client_config.current
- 場所：env/prod/data.tf
- 選択肢：
  - a) data.azurerm_key_vault.shared
  - b) data.azurerm_key_vault_secret.alert_webhook
  - c) azurerm_container_app.main
  - d) **（正解）** azurerm_role_assignment.deployer

### 17. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：module.app
- 関係の種類：depends_on
- 選択肢：
  - a) azurerm_storage_account.logs
  - b) **（正解）** azurerm_resource_group.main
  - c) azurerm_private_dns_zone.vault
  - d) azurerm_network_security_group.app

### 18. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：azurerm_role_assignment.vault_reader
- 関係の種類：depends_on
- 選択肢：
  - a) azurerm_network_security_group.app
  - b) azurerm_private_dns_zone_virtual_network_link.vault
  - c) azurerm_private_dns_zone.vault
  - d) **（正解）** azurerm_user_assigned_identity.app

### 19. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：azurerm_role_assignment.deployer
- 関係の種類：depends_on
- 選択肢：
  - a) azurerm_storage_account.logs
  - b) azurerm_monitor_diagnostic_setting.vault
  - c) **（正解）** azurerm_resource_group.main
  - d) azurerm_monitor_action_group.ops

### 20. `connection`（relationships）— 弱い：答えがリソースグループで、17・19 と同じ。3 回目は当てやすい

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：module.monitoring
- 関係の種類：depends_on
- 選択肢：
  - a) data.azurerm_key_vault.shared
  - b) azurerm_container_app.main
  - c) **（正解）** azurerm_resource_group.main
  - d) data.azurerm_key_vault_secret.alert_webhook

## コード（`examples/synthetic-code-project`）

出題できる問題 9 問のうち、最初に出る 9 問。価値あり 8 / 9。

### 1. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：packages/shared/src/index.ts
- 選択肢：
  - a) packages/web/src/view.ts
  - b) **（正解）** packages/web/src/main.ts
  - c) packages/web/src/types.ts
  - d) packages/shared/src/validate.ts

### 2. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：services/worker/worker/util.py
- 選択肢：
  - a) **（正解）** services/worker/worker/jobs.py
  - b) packages/web/src/main.ts
  - c) packages/shared/src/index.ts
  - d) packages/shared/src/validate.ts

### 3. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：services/worker/worker/jobs.py
- 選択肢：
  - a) packages/shared/src/index.ts
  - b) packages/shared/src/validate.ts
  - c) packages/web/src/main.ts
  - d) **（正解）** services/worker/worker/main.py

### 4. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：packages/shared/src/validate.ts
- 選択肢：
  - a) **（正解）** packages/web/src/main.ts
  - b) packages/web/src/types.ts
  - c) services/worker/worker/jobs.py
  - d) packages/web/src/view.ts

### 5. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：packages/web/src/main.ts
- 関係の種類：code:imports
- 選択肢：
  - a) services/worker/worker/util.py
  - b) **（正解）** packages/shared/src/index.ts
  - c) services/worker/worker/jobs.py
  - d) services/worker/worker/main.py

### 6. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：services/worker/worker/main.py
- 関係の種類：code:imports
- 選択肢：
  - a) packages/web/src/main.ts
  - b) **（正解）** services/worker/worker/jobs.py
  - c) packages/shared/src/index.ts
  - d) packages/shared/src/validate.ts

### 7. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：services/worker/worker/jobs.py
- 関係の種類：code:imports
- 選択肢：
  - a) **（正解）** services/worker/worker/util.py
  - b) packages/shared/src/validate.ts
  - c) packages/shared/src/index.ts
  - d) packages/web/src/main.ts

### 8. `connection`（relationships）— 弱い：view.ts が types.ts を読むのは自明に近い

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：packages/web/src/view.ts
- 関係の種類：code:imports
- 選択肢：
  - a) **（正解）** packages/web/src/types.ts
  - b) services/worker/worker/jobs.py
  - c) services/worker/worker/main.py
  - d) services/worker/worker/util.py

### 9. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：packages/shared/src/index.ts
- 関係の種類：code:imports
- 選択肢：
  - a) services/worker/worker/jobs.py
  - b) **（正解）** packages/shared/src/validate.ts
  - c) packages/web/src/view.ts
  - d) packages/web/src/types.ts

## big-picture（`examples/synthetic-big-picture-project`）

出題できる問題 50 問のうち、最初に出る 20 問。価値あり 17 / 20。

### 1. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0002: API の入口に API Management を置く
- 決定：Front Door と Container Apps の間に API Management を置く。
- 選択肢：
  - a) 要件定義書の一文が長く、読む人によって受け取り方が違っていた。
  - b) アプリは四つ、ジョブは一つで、運用担当者は二人しかいない。
  - c) 同じ言葉が文書ごとに違う書き方になっていた。
  - d) **（正解）** API の流量制御とバージョンの切り替えをアプリの外で行いたい。

### 2. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0003: 文書は 1 文で 1 つのことだけ言う
- 決定：1 文で 1 つのことだけ言う。200 字を超える段落を書かない。
- 選択肢：
  - a) 配信事業者は終値のファイルを毎朝 1 回だけ配る。
  - b) アプリは四つ、ジョブは一つで、運用担当者は二人しかいない。
  - c) **（正解）** 要件定義書の一文が長く、読む人によって受け取り方が違っていた。
  - d) API の流量制御とバージョンの切り替えをアプリの外で行いたい。

### 3. `decision-context`（rationale）— 価値あり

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

### 4. `decision-context`（rationale）— 価値あり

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

### 5. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0001: コンテナ基盤に Container Apps を使う
- 決定：Kubernetes を自前で運用せず、Container Apps を使う。
- 選択肢：
  - a) **（正解）** アプリは四つ、ジョブは一つで、運用担当者は二人しかいない。
  - b) 要件定義書の一文が長く、読む人によって受け取り方が違っていた。
  - c) 同じ言葉が文書ごとに違う書き方になっていた。
  - d) ミライ資産ノートは証券会社ではなく、注文を取り次ぐことができない。

### 6. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0004: 表記の揺れは make lint で確かめる
- 決定：表記の揺れは textlint で確かめ、`make lint` が通らない文書は取り込まない。
- 選択肢：
  - a) **（正解）** 同じ言葉が文書ごとに違う書き方になっていた。
  - b) 配信事業者は終値のファイルを毎朝 1 回だけ配る。
  - c) ミライ資産ノートは証券会社ではなく、注文を取り次ぐことができない。
  - d) アプリは四つ、ジョブは一つで、運用担当者は二人しかいない。

### 7. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：module.container_apps
- 選択肢：
  - a) module.network
  - b) module.postgresql
  - c) module.redis
  - d) **（正解）** module.api_management

### 8. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：module.network
- 選択肢：
  - a) **（正解）** module.identity
  - b) module.api_management
  - c) module.container_apps
  - d) module.service_bus

### 9. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：azurerm_storage_account.prices
- 選択肢：
  - a) azurerm_subnet.endpoints
  - b) azurerm_virtual_network.main
  - c) azurerm_postgresql_flexible_server.main
  - d) **（正解）** azurerm_container_app_job.import

### 10. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：module.api_management
- 選択肢：
  - a) module.network
  - b) **（正解）** module.front_door
  - c) module.postgresql
  - d) module.monitoring

### 11. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：module.identity
- 選択肢：
  - a) module.network
  - b) module.key_vault
  - c) **（正解）** module.api_management
  - d) module.monitoring

### 12. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：module.key_vault
- 選択肢：
  - a) module.spot_fx_feed
  - b) module.monitoring
  - c) module.service_bus
  - d) **（正解）** module.front_door

### 13. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：azurerm_user_assigned_identity.apps
- 選択肢：
  - a) azurerm_cdn_frontdoor_profile.main
  - b) azurerm_cdn_frontdoor_origin_group.web
  - c) azurerm_cdn_frontdoor_security_policy.main
  - d) **（正解）** azurerm_role_assignment.servicebus_sender

### 14. `change-reaches`（impact）— 弱い：VNet を変えるとサブネットに及ぶ、は包含からほぼ自明

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：azurerm_virtual_network.main
- 選択肢：
  - a) azurerm_servicebus_queue.prices
  - b) azurerm_container_app_job.import
  - c) **（正解）** azurerm_subnet.data
  - d) azurerm_servicebus_queue.alerts

### 15. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：module.redis
- 選択肢：
  - a) **（正解）** module.spot_fx_feed
  - b) module.service_bus
  - c) module.postgresql
  - d) module.api_management

### 16. `change-reaches`（impact）— 弱い：Front Door のポリシーどうしで、名前の近さから推測しやすい

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：azurerm_cdn_frontdoor_firewall_policy.main
- 選択肢：
  - a) azurerm_role_assignment.key_vault_secrets
  - b) azurerm_cdn_frontdoor_profile.main
  - c) azurerm_cdn_frontdoor_origin_group.web
  - d) **（正解）** azurerm_cdn_frontdoor_security_policy.main

### 17. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：azurerm_log_analytics_workspace.main
- 選択肢：
  - a) **（正解）** azurerm_application_insights.main
  - b) azurerm_postgresql_flexible_server.main
  - c) azurerm_postgresql_flexible_server_database.mirai
  - d) azurerm_virtual_network.main

### 18. `change-reaches`（impact）— 弱い：データソース（実行中のクライアントの設定）が起点で、新しく来た人に要らない

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：data.azurerm_client_config.current
- 場所：mirai-infra/modules/key_vault/main.tf
- 選択肢：
  - a) azurerm_api_management_api.mirai
  - b) **（正解）** azurerm_private_endpoint.key_vault
  - c) azurerm_api_management.main
  - d) azurerm_resource_group.main

### 19. `connection`（relationships）— 価値あり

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

### 20. `connection`（relationships）— 価値あり

- 学習目標：システムの部品が、ほかの部品とどうつながっているかをたどれる。
- これを知ると何ができるか：この部品が止まったときや変えるときに、次にどの部品を見ればよいかが分かる。
- 問い：この部品は、この関係でどれとつながっていますか？
- 部品：module.spot_fx_feed
- 関係の種類：depends_on
- 選択肢：
  - a) **（正解）** module.container_apps
  - b) module.postgresql
  - c) module.network
  - d) module.redis

## context-atlas 自身（このリポジトリを `atlas init --ignore-fixtures` で索引）

出題できる問題 356 問のうち、最初に出る 20 問。価値あり 16 / 20。

### 1. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0002: Package layout
- 決定：Phase 1 has two packages.
- 選択肢：
  - a) AWS/SRE is the first domain, not a core dependency. The core must serve an AWS project and an unrelated project without containing knowledge of either, and domains must be able to add entity types, relationship types, ex…
  - b) **（正解）** The spec lists twelve packages, one app and two integrations, and also says "avoid premature package fragmentation". A package boundary costs a manifest, an export surface and a hop for every reader, so each one should m…
  - c) The owner asked for architecture diagrams that show each cloud resource with its official icon (AWS, Azure, Google Cloud), "draw.io based or any other way". The explorer draws a structure diagram of boxes and lines in it…
  - d) Devin's DeepWiki turns a repository into a wiki with diagrams, source links and a question box. The owner cannot use it on work projects and private repositories: its documentation offers private repositories only throug…

### 2. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0070: Options before the command, no English left in Japanese, and the MCP entry of a project
- 決定：1. **The options of every command may come before it.** When the command is looked for, the value of `--dir` or `--lang` given as the next argument is skipped. `atlas --lang ja doctor`, `atlas --dir <path> status` and `atlas doctor --lang ja` are the same run. The recorded output of the reference (ADR 0010) has no invocation of that form: none of it changes. 2. **English the command line left in a Japanese line is a failure of a test.** Every string literal of `internal/cli` is cut into runs of four words; a line printed with `--lang ja` that holds one of those runs, outside a data block and outside a line that lists a record, is English of the command line (`internal/cli/japanese_scan_test.go`). Code (options, paths, IDs, quoted commands, `atlas <command>`) is not words. The scan runs over the 1,819 recorded invocations replayed in Japanese, and over the commands they do not run (`summarize`, `ask`, `quiz progress`, `status --changes`, `features`, `doctor`) on the Japanese fixture. T…
- 選択肢：
  - a) **（正解）** In the interviews of 2026-11-29 (five personas using the real binary), three things of the command line got in the way.
  - b) The spec proposes TypeScript, Node.js, pnpm, Zod, JSON storage, React/Vite, Cytoscape.js, Vitest, Playwright and GitHub Actions. Phases 0–1 need only the language, the schema library and the development tooling.
  - c) The spec's security section is a list of principles. This ADR turns each into a boundary in the code and states which are enforced in phase 1. `docs/security.md` is the living threat model and tracks the status of each c…
  - d) The spec asks for lightweight JSON records, no mandatory database, incremental updates, and tests that compare incremental results with full rebuilds.

### 3. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0010: Go for the indexer, the queries and the CLI
- 決定：One Go module at the root of the repository, `github.com/toshipon/context-atlas`, with no dependency outside the standard library. Everything is under `internal/`, so nothing is an API anyone can import, and a package boundary costs a directory and nothing else.
- 選択肢：
  - a) ADR 0057 left two records of the AWS ground truth unmade: a risk (in the ground truth, a model's inference from `deletion_protection = false`) and `orders-api depends_on orders-db`, which the README says in a sentence ("…
  - b) M8 asks that a fixture outside AWS pass the same suite with no change under `internal/core`. Until ADR 0056 the suite read each fixture's hand-written ground truth, so M8 said that core can hold the records of another do…
  - c) **（正解）** Phases 0 to 2 were written in TypeScript. The owner decided to move the indexer, the retrieval, search and impact queries, the source and domain adapters and the `atlas` command line to Go: a lighter and faster tool that…
  - d) The owner asked for architecture diagrams that show each cloud resource with its official icon (AWS, Azure, Google Cloud), "draw.io based or any other way". The explorer draws a structure diagram of boxes and lines in it…

### 4. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0020: Architecture diagrams with the clouds' own icons
- 決定：`atlas export --format drawio --out <file>` writes an uncompressed draw.io file (`mxfile`, one page, `mxGraphModel`). draw.io ships shape libraries for the three clouds, and a cell names a shape by its style (`shape=mxgraph.aws4.rds_instance`, `image=img/lib/azure2/security/Key_Vaults.svg`, `shape=mxgraph.gcp2.compute_engine_2`). The file holds those names and no picture: draw.io draws them from what it ships. Nothing of an icon set is copied into this repository or into the file.
- 選択肢：
  - a) The spec lists twelve packages, one app and two integrations, and also says "avoid premature package fragmentation". A package boundary costs a manifest, an export surface and a hop for every reader, so each one should m…
  - b) The spec requires that every claim has provenance and one of six statuses, that missing rationale is never fabricated, and that stale or inaccessible sources are tracked. The spec's entity list also includes Evidence, So…
  - c) Devin's DeepWiki turns a repository into a wiki with diagrams, source links and a question box. The owner cannot use it on work projects and private repositories: its documentation offers private repositories only throug…
  - d) **（正解）** The owner asked for architecture diagrams that show each cloud resource with its official icon (AWS, Azure, Google Cloud), "draw.io based or any other way". The explorer draws a structure diagram of boxes and lines in it…

### 5. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0005: Security boundaries
- 決定：1. **Source content → core.** Everything read through a source adapter is untrusted data. It is typed `UntrustedText`, it is never executed or interpreted as instructions, and it is not persisted. Core hashes it itself and does not trust an adapter-reported hash. 2. **Index file → core.** The index on disk is untrusted until it has passed the schema. Loading validates; there is no unvalidated load. 3. **Core → external agent or network.** Anything that leaves the machine needs explicit authorization. In phase 1 the only such path is a network-backed source adapter, and `fetchEvidence` refuses those unless the caller sets `allowNetwork`. 4. **Core → artifacts (index, exports, prompts).** Artifacts hold metadata and locators, not bodies, and must not hold credentials or local absolute paths.
- 選択肢：
  - a) The spec asks for lightweight JSON records, no mandatory database, incremental updates, and tests that compare incremental results with full rebuilds.
  - b) **（正解）** The spec's security section is a list of principles. This ADR turns each into a boundary in the code and states which are enforced in phase 1. `docs/security.md` is the living threat model and tracks the status of each c…
  - c) The spec lists twelve packages, one app and two integrations, and also says "avoid premature package fragmentation". A package boundary costs a manifest, an export surface and a hop for every reader, so each one should m…
  - d) The spec proposes TypeScript, Node.js, pnpm, Zod, JSON storage, React/Vite, Cytoscape.js, Vitest, Playwright and GitHub Actions. Phases 0–1 need only the language, the schema library and the development tooling.

### 6. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0058: M8 on the built index, and the research fixture without an extractor
- 決定：1. **M8 is two claims, measured apart.** That core holds another domain's records with no change is measured on the ground truth, as before (`TestFixtureContract`, `TestResearchStudy`). That the pipeline reads a project outside AWS is measured on the built index of the code fixture (`TestFixtureContractOnTheBuiltIndex`), whose domain has extractors: 37 of its 38 entities are built. 2. **No extractor of a research domain is written now.** The research fixture's gaps on the built index stay listed in `testdata/built-index-gaps.json` (`truth`, `M13`). They say what a reader of such a project gets today: its files, its README's project, and nothing of its study. They are not counted as a failure of M8, and not hidden either. 3. **The criterion of M8, from now on:** with no change under `internal/core`, (a) the research and code fixtures' ground truths build and pass the fixture suite (core holds another domain's records), and (b) the code fixture's files, indexed by `atlas init` and `atla…
- 選択肢：
  - a) ADR 0064 left out two questions the people of the interviews of 2026-11-29 asked for: "What changes if ORD-57 goes through, and is it still a proposal?" and "Where do the runbook and the settings disagree?". The index ho…
  - b) The reviewers among the personas of 2026-11-29 approve a tool by a document: what leaves the machine, to where, when, and how it is stopped. `atlas summarize --dry-run` listed the files and lines, but not where they woul…
  - c) **（正解）** M8 asks that a fixture outside AWS pass the same suite with no change under `internal/core`. Until ADR 0056 the suite read each fixture's hand-written ground truth, so M8 said that core can hold the records of another do…
  - d) Two personas of the interviews of 2026-11-29 review what may leave a machine before a tool is allowed in their company. They asked for a way to forbid every connection and every prompt to a model that a command line cann…

### 7. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0007: What to take from DeepWiki
- 決定：1. Context Atlas takes from DeepWiki what serves understanding, decision traceability and safe change, and nothing else. 2. The MVP gains: overview pages rendered from records with a decision log and known gaps, sharper criteria for the structure diagram, source links, metadata search, grounded context for a question, and a code structure domain that names no language. 3. A local MCP server, text search, symbol-level graphs, exports and everything that needs a model are later. 4. A steering file, page planning, effort levels, a stored wiki, session control and hosting are not taken. 5. The MVP acceptance criteria M11–M14 in `docs/roadmap.md` replace the M11–M16 of the first version of this ADR.
- 選択肢：
  - a) The spec's security section is a list of principles. This ADR turns each into a boundary in the code and states which are enforced in phase 1. `docs/security.md` is the living threat model and tracks the status of each c…
  - b) The owner asked for architecture diagrams that show each cloud resource with its official icon (AWS, Azure, Google Cloud), "draw.io based or any other way". The explorer draws a structure diagram of boxes and lines in it…
  - c) Phases 0 to 2 were written in TypeScript. The owner decided to move the indexer, the retrieval, search and impact queries, the source and domain adapters and the `atlas` command line to Go: a lighter and faster tool that…
  - d) **（正解）** Devin's DeepWiki turns a repository into a wiki with diagrams, source links and a question box. The owner cannot use it on work projects and private repositories: its documentation offers private repositories only throug…

### 8. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0059: Risks from what documents call risks, and dependencies a model proposes
- 決定：1. **A risk is what a document calls a risk** (`internal/domaindocs/risks.go`). In Markdown, a section whose heading is Risk, Risks, Known risks, リスク or a heading ending in one of them gives a risk for each item of its lists; a table whose header has a column named Risk or リスク gives a risk for each row, wherever it is. The risk is named by the item or the cell, is a confirmed fact (the document states it) and cites its line. Every other column of the row is a claim about the risk, in the column's words (`Impact: …`). Nothing else makes a risk: no value, setting or sentence is read as one. 2. **What a risk affects and what mitigates it, only where the table says so.** A column named Affects, Affected, Component, Resource, Target, 影響範囲 or 対象 names what the risk `affects`; one named Mitigation, Mitigations, Mitigated by, 対策 or 緩和策 names what `mitigates` it. An entity is named there by its identifier (`aws_db_instance.orders`) or by a numbered key (`ADR 0003`), as the reference linker nam…
- 選択肢：
  - a) Phases 0 to 2 were written in TypeScript. The owner decided to move the indexer, the retrieval, search and impact queries, the source and domain adapters and the `atlas` command line to Go: a lighter and faster tool that…
  - b) ADR 0064 left out two questions the people of the interviews of 2026-11-29 asked for: "What changes if ORD-57 goes through, and is it still a proposal?" and "Where do the runbook and the settings disagree?". The index ho…
  - c) The owner asked for architecture diagrams that show each cloud resource with its official icon (AWS, Azure, Google Cloud), "draw.io based or any other way". The explorer draws a structure diagram of boxes and lines in it…
  - d) **（正解）** ADR 0057 left two records of the AWS ground truth unmade: a risk (in the ground truth, a model's inference from `deletion_protection = false`) and `orders-api depends_on orders-db`, which the README says in a sentence ("…

### 9. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0072: A sheet of what would be sent, and the evidence of a build
- 決定：1. **A dry run says where to and when.** `atlas summarize --dry-run` prints `Sent to:` (the destination of the provider: the scheme and host of its address, or the program of this machine) and `Planned at:`, and its JSON holds `destination` and `plannedAt`. 2. **`atlas ask <question> --dry-run`** works out the excerpts a question would send, by the same retrieval as a real question, and asks nothing; it prints them with the same two lines. A provider that reaches the network needs no `--allow-network` for it, as `summarize --dry-run` needs none. 3. **`--report <file>` writes the sheet**, for either dry run and only for a dry run: Markdown with the command, when it was planned, the provider and its destination, the sources whose text may be sent, every file with its ranges of lines merged, what is not sent because its source did not opt in, and how to stop it. It is in the language of the run. It holds no text of a source and no absolute path of the machine. 4. **`docs/security-summary…
- 選択肢：
  - a) The spec requires that every claim has provenance and one of six statuses, that missing rationale is never fabricated, and that stale or inaccessible sources are tracked. The spec's entity list also includes Evidence, So…
  - b) ADR 0064 left out two questions the people of the interviews of 2026-11-29 asked for: "What changes if ORD-57 goes through, and is it still a proposal?" and "Where do the runbook and the settings disagree?". The index ho…
  - c) The spec lists twelve packages, one app and two integrations, and also says "avoid premature package fragmentation". A package boundary costs a manifest, an export surface and a hop for every reader, so each one should m…
  - d) **（正解）** The reviewers among the personas of 2026-11-29 approve a tool by a document: what leaves the machine, to where, when, and how it is stopped. `atlas summarize --dry-run` listed the files and lines, but not where they woul…

### 10. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0001: Stack and tooling
- 決定：- **Language:** TypeScript 6.0 with `strict`, `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`, `verbatimModuleSyntax` and `erasableSyntaxOnly`. TypeScript 7 is the current release, but `typescript-eslint` 8 declares `typescript >=4.8.4 <6.1.0`, and type-aware lint is worth more to this project than the newer compiler. Decided on 2026-11-27 (ADR 0000, D4). Revisit when the linter supports 7. - **Runtime:** Node.js 24 (`.node-version` is the single source for local and CI). ESM only. - **Package manager:** pnpm 10 workspace, version pinned through `packageManager`. - **Validation:** Zod 4. Schemas are the source of truth; TypeScript types are inferred from them. - **No build step yet.** Packages export their TypeScript sources (`exports` → `./src/index.ts`). Vitest and `tsc --noEmit` consume them directly. `erasableSyntaxOnly` keeps the sources runnable by Node's type stripping. An emitted build is added with the CLI (phase 2), when something first needs to run outside the test…
- 選択肢：
  - a) In the interviews of 2026-11-29 (five personas using the real binary), three things of the command line got in the way.
  - b) The spec lists twelve packages, one app and two integrations, and also says "avoid premature package fragmentation". A package boundary costs a manifest, an export surface and a hop for every reader, so each one should m…
  - c) **（正解）** The spec proposes TypeScript, Node.js, pnpm, Zod, JSON storage, React/Vite, Cytoscape.js, Vitest, Playwright and GitHub Actions. Phases 0–1 need only the language, the schema library and the development tooling.
  - d) ADR 0057 left two records of the AWS ground truth unmade: a risk (in the ground truth, a model's inference from `deletion_protection = false`) and `orders-api depends_on orders-db`, which the README says in a sentence ("…

### 11. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0071: Offline, and the providers of the Chat Completions API
- 決定：1. **`ATLAS_OFFLINE=1` forbids the network and every model.** It is read from the environment of whoever runs the command, as the model and the credentials are (ADR 0048), never from `.atlas/config.json`. While it is `1`: - a command given `--allow-network` ends with the code `offline` before it reads anything, so no remote source is asked and no provider that reaches the network is built. An index run refuses the network again itself, because the refresh of `atlas serve --refresh` (ADR 0073) runs it without passing through the command line; - no provider is built but the fake, which asks nothing: not `--provider command` with `ATLAS_MODEL_LOCAL=1` either, because that is a word atlas cannot check. `summarize`, `ask` and `serve` end with `offline`; `explore` and the rest of the read path work as before. Any other value is not offline. The variable is read only where something could leave the machine (a run given `--allow-network`, building a provider, `doctor`), so a run that sends no…
- 選択肢：
  - a) **（正解）** Two personas of the interviews of 2026-11-29 review what may leave a machine before a tool is allowed in their company. They asked for a way to forbid every connection and every prompt to a model that a command line cann…
  - b) Phases 0 to 2 were written in TypeScript. The owner decided to move the indexer, the retrieval, search and impact queries, the source and domain adapters and the `atlas` command line to Go: a lighter and faster tool that…
  - c) M8 asks that a fixture outside AWS pass the same suite with no change under `internal/core`. Until ADR 0056 the suite read each fixture's hand-written ground truth, so M8 said that core can hold the records of another do…
  - d) The owner asked for architecture diagrams that show each cloud resource with its official icon (AWS, Azure, Google Cloud), "draw.io based or any other way". The explorer draws a structure diagram of boxes and lines in it…

### 12. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0004: Record model, claim status and provenance
- 決定：The knowledge index has five record kinds.
- 選択肢：
  - a) The spec asks for lightweight JSON records, no mandatory database, incremental updates, and tests that compare incremental results with full rebuilds.
  - b) The spec lists twelve packages, one app and two integrations, and also says "avoid premature package fragmentation". A package boundary costs a manifest, an export surface and a hop for every reader, so each one should m…
  - c) **（正解）** The spec requires that every claim has provenance and one of six statuses, that missing rationale is never fabricated, and that stale or inaccessible sources are tracked. The spec's entity list also includes Evidence, So…
  - d) The spec proposes TypeScript, Node.js, pnpm, Zod, JSON storage, React/Vite, Cytoscape.js, Vitest, Playwright and GitHub Actions. Phases 0–1 need only the language, the schema library and the development tooling.

### 13. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0066: A proposal or a disagreement, asked about with its standing
- 決定：1. **A proposal is asked about as what it asks, with its standing.** `proposal-change` is written where a claim of the status `proposal` about two entities and an `affects` edge of that status from the second to the first stand together, every piece of the evidence of both can be read, and both entities are confirmed. It shows the proposer and the statement of the claim (under "Recorded as a proposal"), says "This is still a proposal: it is not decided", and asks which entity would change if it were accepted as it asks. Its wrong answers are confirmed entities that no record of any standing ties to either. 2. **A disagreement is asked about as what it is about, with its standing.** `conflict-subject` is written where a claim of the status `conflict` about one entity and a `contradicts` edge of that status to it stand together, under the same conditions. It shows the source and the statement (under "Recorded as a disagreement"), says that the records say they disagree, and asks what ab…
- 選択肢：
  - a) Devin's DeepWiki turns a repository into a wiki with diagrams, source links and a question box. The owner cannot use it on work projects and private repositories: its documentation offers private repositories only throug…
  - b) Phases 0 to 2 were written in TypeScript. The owner decided to move the indexer, the retrieval, search and impact queries, the source and domain adapters and the `atlas` command line to Go: a lighter and faster tool that…
  - c) The owner asked for architecture diagrams that show each cloud resource with its official icon (AWS, Azure, Google Cloud), "draw.io based or any other way". The explorer draws a structure diagram of boxes and lines in it…
  - d) **（正解）** ADR 0064 left out two questions the people of the interviews of 2026-11-29 asked for: "What changes if ORD-57 goes through, and is it still a proposal?" and "Where do the runbook and the settings disagree?". The index ho…

### 14. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0003: JSON storage as a single canonical file
- 決定：- The whole knowledge index is one file, `atlas-index.json`, in a directory the caller chooses (by convention `.atlas/`, which is git-ignored). - Serialization is canonical: collections are sorted by record ID, object keys are sorted, the indent is two spaces and the file ends with a newline. Two indexes with the same records produce the same bytes. This is what makes "incremental equals full rebuild" a byte comparison in phase 5. - The index holds no wall-clock "generated at" field, for the same reason. - Writes validate the index, write a temporary file in the same directory and rename it over the target. A single file makes the rename atomic for the whole index; a multi-file layout would need a manifest to detect a half-written set. - Reads refuse symbolic links and files over 64 MiB, parse the JSON and validate it with the schema. A load never returns an unvalidated index. - There is no storage interface. `storage-json` exports `loadIndex` and `saveIndex`.
- 選択肢：
  - a) **（正解）** The spec asks for lightweight JSON records, no mandatory database, incremental updates, and tests that compare incremental results with full rebuilds.
  - b) The spec requires that every claim has provenance and one of six statuses, that missing rationale is never fabricated, and that stale or inaccessible sources are tracked. The spec's entity list also includes Evidence, So…
  - c) The spec proposes TypeScript, Node.js, pnpm, Zod, JSON storage, React/Vite, Cytoscape.js, Vitest, Playwright and GitHub Actions. Phases 0–1 need only the language, the schema library and the development tooling.
  - d) The spec lists twelve packages, one app and two integrations, and also says "avoid premature package fragmentation". A package boundary costs a manifest, an export surface and a hop for every reader, so each one should m…

### 15. `decision-context`（rationale）— 価値あり

- 学習目標：プロジェクトの決定がなぜそうなったかを、その記録が書いている理由で説明できる。
- これを知ると何ができるか：なぜそう決めたかが分かれば、ある変更がその決定に沿うのか、決め直しが要るのかを判断できる。
- 問い：なぜこう決まったのですか？その記録が書いている理由はどれですか？
- 決定の記録：ADR 0006: Domain extension model
- 決定：- **Core types.** Entity types: `project`, `requirement`, `component`, `resource`, `configuration`, `decision`, `constraint`, `risk`, `issue`. Relationship types: `depends_on`, `implements`, `satisfies`, `constrained_by`, `decided_by`, `justified_by`, `supersedes`, `contradicts`, `affects`, `mitigates`, `references`, and `part_of`. `part_of` is an addition to the spec's list (critique A4; decided, ADR 0000 D2): hierarchy navigation is domain-independent, so the core needs one containment relation it understands. - **Domain types are namespaced.** A domain with ID `x` defines types named `x:<name>`. Unprefixed names are reserved for core. - **A domain definition is data.** `DomainDefinition` (ID, version, entity types, relationship types, visualization hints) is a Zod-validated JSON document. A domain's code, its extractors, is a separate concern behind the `Extractor` interface (implemented from phase 2). - **`extends`.** A domain entity type may name the core type it specializes. Thi…
- 選択肢：
  - a) **（正解）** AWS/SRE is the first domain, not a core dependency. The core must serve an AWS project and an unrelated project without containing knowledge of either, and domains must be able to add entity types, relationship types, ex…
  - b) ADR 0057 left two records of the AWS ground truth unmade: a risk (in the ground truth, a model's inference from `deletion_protection = false`) and `orders-api depends_on orders-db`, which the README says in a sentence ("…
  - c) The spec's security section is a list of principles. This ADR turns each into a boundary in the code and states which are enforced in phase 1. `docs/security.md` is the living threat model and tracks the status of each c…
  - d) Phases 0 to 2 were written in TypeScript. The owner decided to move the indexer, the retrieval, search and impact queries, the source and domain adapters and the `atlas` command line to Go: a lighter and faster tool that…

### 16. `change-reaches`（impact）— 弱い：答えがテストファイル（どのテストを確かめるかは分かるが、構成の理解には薄い）

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：packages/explorer/src/index.ts
- 選択肢：
  - a) internal/agent/agent.go
  - b) internal/agent/answer_test.go
  - c) internal/agent/agent_test.go
  - d) **（正解）** tests/integration/learning-conformance.test.ts

### 17. `change-reaches`（impact）— 弱い：答えが e2e テスト

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：packages/explorer/src/lookup.ts
- 選択肢：
  - a) **（正解）** tests/e2e/learning.e2e.ts
  - b) cmd/atlas/main.go
  - c) internal/agent/agent.go
  - d) internal/agent/agent_test.go

### 18. `change-reaches`（impact）— 弱い：答えが e2e テスト

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：packages/explorer/src/views/page.ts
- 選択肢：
  - a) internal/agent/agent.go
  - b) **（正解）** tests/e2e/visual.e2e.ts
  - c) cmd/atlas/main.go
  - d) internal/agent/agent_test.go

### 19. `change-reaches`（impact）— 弱い：答えがテスト用の補助ファイル

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：packages/explorer/src/data.ts
- 選択肢：
  - a) **（正解）** tests/integration/read-path.ts
  - b) internal/domainazure/azure.go
  - c) internal/domainaws/aws.go
  - d) internal/domainaws/aws_test.go

### 20. `change-reaches`（impact）— 価値あり

- 学習目標：この部品を変える前に、その変更がほかのどこに及ぶかを言える。
- これを知ると何ができるか：変える前に、ほかに何を確かめ、誰に伝えればよいかが分かる。
- 問い：このエンティティを変えると、どれに及びますか？記録された関係を直接またはほかを通じてたどって、このエンティティにつながるものに及びます。
- 変更するエンティティ：packages/explorer/src/views/architecture.ts
- 選択肢：
  - a) packages/explorer/src/vnode.ts
  - b) packages/explorer/src/views/why.ts
  - c) **（正解）** packages/explorer/src/index.ts
  - d) packages/explorer/src/views/wikilayout.ts
