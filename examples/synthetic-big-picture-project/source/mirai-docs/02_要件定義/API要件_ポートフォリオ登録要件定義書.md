# API要件 ポートフォリオ登録 要件定義書

## 1. 概要

ポートフォリオ登録の画面から呼ぶ API を定める。共通の仕様は API要件_共通API要件定義書 による。

## 2. API一覧

### 2.1 GET /v1/portfolios

利用者のポートフォリオの一覧を返す。

### 2.2 POST /v1/portfolios

ポートフォリオを作成する。

### 2.3 POST /v1/portfolios/{id}/holdings

保有銘柄を追加する。数量は 1 以上とする。

### 2.4 DELETE /v1/holdings/{id}

保有銘柄を削除する。
