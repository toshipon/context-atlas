# mirai-infra

## 概要

ミライ資産ノートの Azure 基盤を Terraform で管理するリポジトリ。
環境ごとのルートモジュールを `env/` に、共通のモジュールを `modules/` に置く。

## ディレクトリ

| パス | 内容 |
| --- | --- |
| `env/dev` | 開発環境 |
| `env/prod` | 本番環境 |
| `modules/front_door` | Front Door と WAF ポリシー |
| `modules/api_management` | API Management |
| `modules/container_apps` | Container Apps 環境と各アプリ |
| `modules/service_bus` | Service Bus の名前空間とキュー |
| `modules/postgresql` | PostgreSQL Flexible Server |
| `modules/redis` | Azure Cache for Redis |
| `modules/spot_fx_feed` | 為替取込ジョブとその保存先 |

## 使い方

`env/dev` で `terraform plan` を実行し、差分を確認してから `terraform apply` する。
