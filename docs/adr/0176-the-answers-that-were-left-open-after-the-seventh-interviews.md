---
id: adr-0176
date: 2026-12-03
---

# ADR 0176: The answers that were left open after the seventh interviews

- Status: proposed. The owner asked for it after the seventh interviews of 2026-12-03 (W2: 中村,
  小林, 佐々木) and has not reviewed this record. No core principle of `docs/architecture.md`
  changes: every sentence added here is what a record says, with its status, and nothing is said
  that a record does not say.
- Date: 2026-12-03
- Builds on: ADR 0021 (Go), ADR 0151 (a context is judged before its budget), ADR 0171 (the one
  rule of a reason), ADR 0172 (a value that changed), ADR 0173 (impact names its environments).

## Context

Three people used `atlas` on `main` at `e5f73ef` (the same tree as `77db036`) on a copy of the AWS fixture (A), on
context-atlas itself with its fixtures left out (B) and on a copy of the multi-environment
fixture (M).

## Decisions

1. **The constants of the code are records.** `atlas context "ask のタイムアウトは何秒"` on B could
   not say 120: `const defaultAskTimeout = 120` was nowhere in the index. A file of the code now
   gives, for each constant it declares at its top level whose value is a number or a truth
   value, an entity `code:constant` (`const:<path>/<name>`, part of its file) and a confirmed fact
   cited at its line: "defaultAskTimeout is 120 in internal/cli/ask.go." The description of the
   entity holds the words of a name written in camel case ("default ask timeout"), so that search
   finds it by those words; the vocabulary already answers タイムアウト by timeout. A string is
   left out: it is a word of the code more often than a value, and may be a secret. The domain of
   the code reads the constants through a reader it is handed (`domaincode.ConstantReader`); Go is
   the one there is (`languages.GoConstants`), and the type `code:constant` is in the vocabulary
   only when a reader is. `ground-truth/constants.json` of the Go fixture holds by hand what its
   constants are.

2. **A change starts from what the question names, or the reader is asked where to start.**
   `atlas context "ask のタイムアウトを変えると何が壊れるか"` on B took a section of
   `docs/measurements/learning-0086.md` (VNet and subnets) for what is changed, the seed search
   found best, and said 「コード 0 件・テスト 0 件・文書 0 件に影響します」: 「安全だと思ってしまう」 (中村).
   A question that asks what a change breaks (ADR 0151) now starts from an entity a word of it
   names (a path, an ID), as before; else from the first entity search found whose name, ID and
   description hold every word that names what is changed (the words that ask what a change
   does, such as 変える, 壊れる, change, impact, are not among them), a value (a constant, a
   setting) before anything else and a test last (`query.changeStart`). A constant starts from
   the file that declares it: the question above starts from `internal/cli/ask.go`. A section of
   a document is never a start, and neither is anything drawn from a note of measurements, of
   evaluations or of what was learned (a folder named `measurements`, `evaluations`,
   `benchmarks`, `notes`, 測定, 計測 or 評価). When nothing is certain, no count is said:
   "Direct answer: name where to start (…)", 「直接の答え：起点を指定してください（…）」, and
   `summary.reason` is `start_not_found`. "0 affected" is said only of a start that is certain.
   What a note says is never the direct answer of any other question either.
3. **A question that asks how long or how many is answered by the value.** Such a question (何秒,
   何日, 何件, how long, how many, …), unless it also asks why (ADR 0105), is answered first by the
   confirmed facts of the constants and the settings search finds by the words that name what is
   asked and that hold every one of them; what answered before about the same settings (a
   decision of the value) follows. A document that quotes the question holds its words and says
   no value. On B, "ask のタイムアウトは何秒" is answered by `defaultAskTimeout is 120 in
internal/cli/ask.go.`; on A, "how long are database backups kept" by the default of
   `var.backup_retention_days` (14), where it was the decision and the risk before.
4. **The constants of a file are not what depends on it.** An impact of a file lists no constant
   of it, and its walk does not go to a constant: they are its lines, and the constants of a
   package would fill the walk (`maxEntities`) before what depends on it.
5. **A context says what answers and what disagrees in sentences.** On A, `atlas context
"バックアップの保持期間は何日" --max-tokens 1500` (2000, 3000) said only that reading the sources
   whole costs less and listed the documents; the value, the decision and the conflict were
   IDs (「1000 の方が情報が多い」, 小林), and the conflict was
   「これについての矛盾：claim:…/conflict/file:docs/runbook.md/7, rel:20/…」. The direct answer, the
   value and the reason of a question that asks why, and each conflict are now a line each, what
   the record says (an extractor's sentence by its pattern in Japanese, ADR 0106; a source's own
   words as they are) with the lines it rests on: 「直接の答え：あり」 then
   「 - docs/runbook.md の 5 行目は 7 days としていますが、設定は 14 です。（出典 docs/runbook.md:5, …）」
   under 「これについての矛盾（1 件）：」. This is said whatever the budget, when reading the
   sources whole costs less too. An edge that disputes what a conflicting claim is about is the
   same disagreement, said once by the claim (ADR 0084); an edge said alone is "<one> and <other>
   disagree (<type>)". A sentence is cut at 240 characters. The IDs stay in `--json`
   (`summary.answerClaimIds`, `summary.conflicts`).

6. **An impact says which tests to look at first.** On B, `atlas impact internal/cli/ask.go`
   counted 87 tests, every test of `internal/cli` reached as part of the same package (中村).
   `query.FirstTests` names at most ten to look at first: those whose file name holds a word of the
   name of the target (`cli_ask_values_test.go` for `ask.go`), then those whose tests hold one
   (`TestAsk…`, from what the file is recorded to declare) or that an edge other than being part
   of the same package leads from straight to the target, nearest first. The text lists them
   under "Look at first (n):", 「まず見るテスト（n）：」, then counts the others of the package of the
   target, 「同じ package のテスト」, and those elsewhere, by directory unless `--full`; `--json` and
   the tool `impact` have `firstTests`, and a context that asks what a change breaks names them
   first. Where none is, the tests are listed as before.
7. **The impact of a file or a variable names its environments.** On M, `atlas impact
config:infra/modules/monitoring/var.log_retention_days` and `atlas impact
infra/envs/prod/variables.tf` said no environment (佐々木). The target, and a setting that
   depends on it, now reach the environment they are in, without being callers: 「影響する環境：prod」.
   A change of which nothing is in an environment reaches the environments whose calls lead into
   the modules it lies in: the variable of the module `monitoring` reaches the environments that
   call `monitoring`, as an impact of the module does. The rule of ADR 0173 is otherwise the same.

8. **A reason whose value changed while it did not may be out of date.** On M, after
   `log_retention_days` of stg went from 30 to 60, the comment "Staging keeps logs as long as dev
   does." was still said as the reason (an inference), and no conflict was said, while dev keeps 30. `atlas index` now keeps in the state of the run the reasons that may be out of date
   (`query.StaleReasons`): a comment next to a value that this run changed while the comment did
   not, with the value it was written next to and the value now. One found by an earlier run is
   carried on while its comment is the same and the value is not what it was again; a value that
   is withheld is never said (ADR 0172). Every surface that says the reason says it beside it:
   a context and inspect, 「理由（推測）：Staging keeps logs as long as dev does.（出典
   infra/envs/stg/terraform.tfvars:5）（理由が古い可能性：値が 30 → 60 に変わった）」, "(may be out of
   date: the value changed 30 → 60)"; `--json` and the tool `context` in `summary.staleReasons`
   (`claimId`, `setting`, `from`, `to`); the explorer on the page of the setting, in the
   comparison of environments and on page 6 of the wiki, from `audit.lastRun.staleReasons` of
   its data document; and the Markdown of the wiki in the column of the reason. Whether a reason
   is one is still the one rule of ADR 0171; this says only that its value moved after it.

## Consequences

- An index of a project of Go holds an entity and a claim more for each such constant.
- The vocabulary of the code domain the command line writes has the type `code:constant`: the
  data documents of the explorer and the recorded outputs where the page is written change, and
  are written again with `-update` and `-accept`.
- The state of a run has `staleReasons` when some reason may be out of date, and the data
  document `audit.lastRun.staleReasons` (`docs/explorer-contract.md`). The explorer page changes,
  and the recorded outputs where it is written are written again with `-accept`.
- The recorded outputs of `context "how long are database backups kept"` change (decision 3), and
  every recorded text of a context that has a direct answer or a conflict (decision 5).
