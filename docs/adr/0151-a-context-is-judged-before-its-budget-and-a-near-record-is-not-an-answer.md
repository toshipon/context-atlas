---
id: adr-0151
date: 2026-11-30
---

# ADR 0151: A context is judged before its budget, a near record is not an answer, and a change is answered by its impact

- Status: proposed. The owner asked for it after the sixth interviews of 2026-11-30 (V3: "予算と
  答えの判定"), and has not reviewed this record. It changes ADR 0075, ADR 0098 and ADR 0105 (the
  summary of a context). No core principle of `docs/architecture.md` changes: every sentence of a
  summary still names records of the index, and the records of a context stay a prefix of the walk
  with the records the summary names after them.
- Date: 2026-11-30
- Changes: ADR 0075, 0098, 0105.

## Context

Five people used `atlas` on `main` at `0dbe466`, on the synthetic AWS fixture (A) and on
Context Atlas itself (B, `atlas init --ignore-fixtures`).

- `atlas context "RDS のバックアップ保持期間はなぜ 14 日か" --max-tokens 1500` and below on A said
  "これについての矛盾：なし"; at 2000 and above it named the runbook that contradicts the setting.
  From 300 to 1500 the value said "予算不足で入れられませんでした". The summary read only the
  records the budget held (ADR 0098), so what it said of a conflict depended on how many tokens the
  reader gave. "No conflict" was said of what the budget left out, which ADR 0105 had fixed for the
  reason and not for the conflicts.
- `atlas context "atlas ask のタイムアウトは何秒"` on B said "直接の答え：あり" with the claims of ADR
  0064 (the order of the questions of the quiz), found by the word "ask". `atlas context
"データベースのアドレス空間と許可されている通信元は？"` on A said "あり" with the decision on backup
  retention, found by "データベース". A confirmed record about a seed was an answer whatever it said.
- `atlas context "internal/query を変更すると何が壊れるか"` on B answered with what directories are
  for and "これを参照しているもの：記録なし", while `atlas impact internal/query` counts 40 of code and
  34 tests.

## Decisions

1. **What a context comes to is judged on the walk the budget did not cut.** When the budget cut
   the walk (`maxTokens` in `truncation.limitsHit`), the same request is walked again with the
   hard maximum of the budget (200,000), the other limits as asked, and the summary is made of
   that walk (`query.JudgeContext`). The answer, the value, the reason and the conflicts are then
   the same at every budget. The records the summary names are taken into the context after the
   walk, conflicts first, then the claims that answer, then those of the value, each with the
   evidence it cites, while the budget holds them; the context still costs no more than its
   budget. Those it cannot hold are listed in `summary.leftOut`, and the text says how many and to
   ask again with a larger `--max-tokens`. A record taken in this way may name an entity that the
   context does not hold; its ID is enough to inspect it. When not even the hard maximum holds the
   walk, `summary.conflictsUnverified` is true and the text says "これについての矛盾：未確認（予算不足）"
   in place of "なし". The explorer is not changed: it computes no summary.
2. **A record near a question is not its answer.** The words of a question that name what it asks
   about are its words as search reads them (`QuestionQuery`), without the words that carry no
   meaning, the words that ask (何秒, 理由, how many, on, off and the like) and a single character of
   Japanese; a word of Japanese that is not a phrase of the vocabulary is held when every pair of
   its characters is. A confirmed claim about a seed answers only when what it says, with the
   names, IDs, descriptions and types of what it is about, holds at least half of those words, and
   only when every one of them is held by some record of the context: what is asked about that the
   context does not hold at all is not answered by anything in it. When confirmed claims about the
   seeds exist and none answers, `answer` is `not_found` with `reason` `not_the_answer`, and
   `nearClaimIds` names them; the text says "直接の答え：なし（近い記録はあるが答えではない：…）". The
   words are compared as search compares them (prefix, stem, the related words and the
   vocabulary), so the questions of A that were answered before are answered by the same records.
3. **A question that asks what a change breaks is answered by its impact.** A question with 壊れ,
   影響, impact, break or affect is answered by `atlas impact` of the first word of the question that
   names an entity by its path or ID, or else of the first seed search found. The summary gains
   `changeImpact` (`targetId`, the counts of code, tests and documents, the nearest three of the
   code and of the tests, and whether the walk was complete); `answer` is `found`. The text says
   the counts first, as `atlas impact` says them.

## Consequences

- At every budget from 300 to 3000 the question of A names the same conflicts, the same value and
  the same reason (`internal/cli/cli_context_budget_test.go`), in the command and in the tool of
  the server.
- A context whose budget was cut costs a second walk. The walk is bounded by the other limits
  (50 entities by default), so it costs little next to the search.
- The recorded outputs of the command line change for every context the budget cut and for the
  contexts whose confirmed records do not hold the question (`testdata/parity`, accepted with
  this record).
