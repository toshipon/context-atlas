# Nagare Infrastructure

## 概要

Nagare の Azure 基盤を Terraform で管理するリポジトリです。架空のサービスのための合成データで、実在の
システムを表すものではありません。

## 前提条件

- Terraform 1.9 以上
- Azure CLI でサブスクリプションにログインしていること

## ディレクトリ構造

```text
modules/         共通モジュール
  network/         仮想ネットワーク、サブネット、NSG
  container_apps/  Container Apps の環境とアプリ
  database/        PostgreSQL フレキシブルサーバー
  monitoring/      Log Analytics と診断設定
env/             環境ごとのルートモジュール
  dev/
  prod/
docs/            手順書
```

## モジュール設計方針

### 設計原則

- 環境依存の値を持たない: 値は `env/<環境>/terraform.tfvars` に置く。
- 1 モジュール 1 責務とする。
- データベースはプライベートエンドポイント経由でのみ接続させる。

## ドキュメント

- セットアップ手順: `docs/setup.md`
- 設計書: `nagare-docs` リポジトリ

## セットアップ

手順は `docs/setup.md` を参照。
