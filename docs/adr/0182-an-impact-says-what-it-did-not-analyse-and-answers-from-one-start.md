---
id: adr-0182
date: 2026-12-03
---

# ADR 0182: An impact says what it did not analyse, and a change is answered from one start

- Status: proposed. The owner asked for it after the eighth interviews of 2026-12-03 (A2: 中村,
  田中, 小林, 佐々木) and has not reviewed this record. No core principle of
  `docs/architecture.md` changes: every line added says what a record says, with its lines, or
  says that something was not analysed; nothing is inferred and stated as a fact.
- Date: 2026-12-03
- Builds on: ADR 0063 (impact), 0084, 0085, 0107, 0151, 0173, 0176, 0180.

## Context

Four people used `atlas` on `main` at `7bdeba9` on a copy of the AWS fixture (A), on
context-atlas itself with its fixtures left out (B) and on copies of the multi-environment
fixture (M).

- On B, `atlas impact const:internal/cli/ask.go/defaultAskTimeout` said 「コード 0 件・テスト 0
  件・文書 0 件。完全です」, while line 94 of `ask.go` uses the constant (中村). A line of a file of
  values that sets a variable no root declares was "complete" with nothing affected (田中).
- On A, the impact of the security group said that the decision of the backups, ORD-57 and the
  disagreement of the runbook bear on the change; `context "セキュリティグループを変えると何が壊れるか"`
  started from `vpc_security_group_ids` and said 0 where the impact said 17 (小林). ORD-57, the open
  proposal of 35 days, was said as an ordinary ticket, and not at all for the variable (田中).
- On B, the context of "ask のタイムアウトを変えると何が壊れるか" listed a section of a note of
  learning among its seeds and about seventy places to go on from; its tests "nearest first" were
  in the order of their names, and of the three tests that set the timeout, one was among them;
  ask answered without what the impact says (中村).
- On M, an impact of a module called with `git::` did not say that stg fetches it at another
  version nor that dev does not use it (田中), and the impact of a variable did not tell the
  environments that set it from those that take its default (佐々木).
- "atlas のコマンドを全部挙げて" named four commands and did not say there are 17; only a question of
  decisions was told the answer may be a part (田中).
- From `--max-tokens 1500`, where reading the sources whole costs less, the context listed no
  relationship, claim or gap (小林).

## Decisions

1. **Not complete while something of the target is not analysed.** `query.Impact.Leave` records
   what of the target itself a caller knows is not analysed, and the impact is then never
   complete. The impact of a constant says the lines of its file that name it ("Used in
   internal/cli/ask.go: line 94", `usedAt` in JSON), says that its uses outside that file are not
   analysed and points to the impact of the file (`usage_not_analysed`). A line of a file of
   values that no variable depends on says, as an unknown, that the variable it sets is not found
   (`variable_not_found`). The text of the file is read again to find the lines; nothing of it is
   said.
2. **What bears on a change is what its dependencies lead to.** The decisions, open tickets and
   disagreements of an impact are those tied by an edge other than a mention to its ground: the
   target, its settings (and those of what a file declares), and what depends on it in the code,
   a setting of another resource excepted (the backups of the database do not depend on the
   security group the database depends on), or that name the target. A decision a setting is
   decided by bears on it though it does not depend on it. An open ticket whose claim proposes a
   value is said as a proposal by that claim, after the decisions: 「未クローズの提案「ORD-57」：ORD-57
   は 35 days を求めていて、閉じていません。設定は 14 です。」. The JSON and the tool `impact` have
   `bearing` (`decisions`, `tickets`, `proposals`, `conflicts`).
3. **One start for one name, said first.** A question that asks what a change breaks starts from
   a resource of the kind its words name before a setting whose name holds them (the security
   group, not `vpc_security_group_ids`), then a value, as ADR 0176 said. The context says first
   where it starts and why, 「起点：aws_security_group.db (infra/main.tf)（質問が名指しした種類のリソー
   ス）」, `summary.changeImpact.start` (`named`, `kind`, `value`, `constant`, `found`), and no other
   seed.
4. **Ask is handed the impact.** A question that asks what a change breaks is answered with what
   `atlas impact` says of its start: the model is given it among the facts, naming only the start,
   the code and the tests all of whose evidence is of a source that opted in (ADR 0029), nothing
   when the start is not, and the reader is shown the start, the counts and the tests to look at first
   under the question; `changeImpact` in JSON. A context names five of the places a cut walk
   would go on from and counts the rest.
5. **The tests that name the change in their text first.** Of the tests of an impact, those whose
   text names the constant the question names, or every word of the question the name of the
   start holds, are looked at first ("Tests that name it in their text"), then those named by the
   closeness of their names, which is said: "chosen by the closeness of their names". The text of
   a test is read to match it and is never said; the server matches it only for a source that gives
   `agentAccess`, as it reads no other word (ADR 0102).
6. **What each environment does.** The impact of a module called with `git::` names the other
   environments that fetch the same repository and path, with their versions, and those that do
   not use it: 「同じ取得元を使う環境：stg（v1.3.0）。dev は使っていません」, `sameSource`. The impact of a
   variable says its value in each environment it reaches, set there or the default taken:
   「環境ごとの値：dev：既定値 30、stg：設定 30、prod：設定 365」, `values`. A value that is withheld is
   not said.
7. **A question that lists is told the whole, answered or not.** Features (the commands of the
   README where no document names one) are a kind such a question may ask for, counted as `atlas
features` counts them. The count is said whether or not something answered; when nothing did,
   the reader is pointed to where every one is listed (`atlas features`, the explorer's
   `#/overview`, `#/gaps`, `#/decisions`), not to write a reason.
8. **A context cheaper to read whole keeps its lists.** Its text says the records as at any other
   budget, then the documents to read instead; the JSON and the tool `context` are as ADR 0085
   decided. A disagreement among the gaps is said by what its claim says, once.

## Consequences

- The recorded outputs of every impact and of every context whose text changed are written again
  (`-accept`); the JSON of an impact has `bearing`, and the explorer page is not changed.
- The command line reads a test or the file of a constant again to match words; nothing of what
  it reads is printed or sent.
