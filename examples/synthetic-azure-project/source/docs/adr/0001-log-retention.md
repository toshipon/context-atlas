# ADR 0001: ログの保持期間

- Status: accepted
- Date: 2026-09-14

## Context

監査では、本番環境の操作ログを 1 年間さかのぼれることが求められる (WI #4310)。
開発環境には同じ要件がなく、長く保持すると費用だけが増える。

## Decision

ログの保持期間は環境ごとに決める。本番は 365 日、それ以外は既定の 30 日とする。
値は各環境の `terraform.tfvars` にある `log_retention_days` で指定する。

## Consequences

Log Analytics ワークスペースの費用は本番で増える。旧ログ用ストレージの扱いは WI #4250 で別に決める。
