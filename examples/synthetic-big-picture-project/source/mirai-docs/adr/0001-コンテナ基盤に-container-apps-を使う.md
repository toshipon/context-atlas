# ADR 0001: コンテナ基盤に Container Apps を使う

- Status: Accepted
- Date: 2026-04-10

## Context

アプリは四つ、ジョブは一つで、運用担当者は二人しかいない。

## Decision

Kubernetes を自前で運用せず、Container Apps を使う。

## Consequences

ノードの管理が不要になる。細かなネットワーク制御はできない。
