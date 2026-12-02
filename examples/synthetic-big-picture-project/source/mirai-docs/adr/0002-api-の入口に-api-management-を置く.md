# ADR 0002: API の入口に API Management を置く

- Status: Accepted
- Date: 2026-05-02

## Context

API の流量制御とバージョンの切り替えをアプリの外で行いたい。

## Decision

Front Door と Container Apps の間に API Management を置く。

## Consequences

レート制限を API Management のポリシーで設定できる。月額の費用が増える。
