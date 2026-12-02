# ADR 0004: 表記の揺れは make lint で確かめる

- Status: Accepted
- Date: 2026-05-21

## Context

同じ言葉が文書ごとに違う書き方になっていた。

## Decision

表記の揺れは textlint で確かめ、`make lint` が通らない文書は取り込まない。

## Consequences

用語一覧にない書き方は lint で止まる。
