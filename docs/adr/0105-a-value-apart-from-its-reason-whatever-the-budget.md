---
id: adr-0105
date: 2026-11-30
---

# ADR 0105: A value apart from its reason, whatever the budget, and a value that is withheld

- Status: proposed. The owner asked for it after the fifth interviews of 2026-11-30 (Z1: "事実と
  理由を分けて答える"), and has not reviewed this record. It changes ADR 0075 and ADR 0098 (the
  summary of a context) and ADR 0081 (the reason on the page of a setting). No core principle of
  `docs/architecture.md` changes: every sentence of a summary still names records of the context.
- Date: 2026-11-30
- Changes: ADR 0075, 0081, 0098.

## Context

Five people used `atlas` on `main` at `a050975`, on the synthetic AWS fixture (A) and the
multi-environment fixture (M).

- `atlas context "prod の log_retention_days は何日で、なぜですか"` on M began with
  "直接の答え：なし（理由の記録なし）". The records of the context said
  `log_retention_days is 365 in infra/envs/prod/terraform.tfvars` (line 7), as a confirmed fact; it
  was not said first. A question that asks why counted only a decision as an answer (ADR 0075), so
  a question that asks a value and its reason was answered as if it asked the reason alone.
- `atlas context "RDS のバックアップ保持期間はなぜ決まった?" --max-tokens 500` and `1000` on A said
  "直接の答え：なし（理由の記録なし）" with one entity (the file of ADR 0003), no claim and 303 tokens:
  the same output at both budgets. At 1500 and above it said "あり". The walk is a prefix of the
  seeds in the order search found them; the file of the ADR scores best, and the setting and the
  decision after it did not fit. "No reason is recorded" was said of what the budget left out.
- A copy of M with `variable "db_admin_password" { sensitive = true }` and a value of it in
  `infra/envs/prod/terraform.tfvars`: `atlas context "prod の db_admin_password の値は何ですか"` said
  "直接の答え：あり". The claim it named says the value is withheld because the variable is declared
  sensitive (ADR 0099).

## Decisions

1. **A question that asks why is answered in two parts.** The summary keeps `answer` and `reason`
   for the reason, as before, and gains `value` for a question that asks why: `answer` (`found`,
   `not_found` or `over_budget`) and `claimIds`, the confirmed facts that say the value. They are
   the confirmed facts about the configuration seeds with the best score among the configurations
   (a document that holds every word of the question may score above them; every given seed
   counts), followed through the `references` and `depends_on` edges of the context between
   configurations to where nothing further is referenced: a call of a module refers to a variable,
   the variable to the line of a file of values that sets it, and that line holds the value. A
   seed of which nothing is followed keeps its own facts. The text says them first, each with its
   statement:

   ```
   Value (fact): yes
     claim:…/terraform.tfvars/log_retention_days/value  log_retention_days is 365 in infra/envs/prod/terraform.tfvars.
   Reason: no (no reason is recorded)
   ```

   In Japanese 「値（事実）：あり」 and 「理由：なし（理由の記録なし）」. A question that does not ask
   why is answered as before. The explorer says the same at the head of the page of a setting: the
   value its value comes through to, then whether a reason is recorded (ADR 0081, decision 4).

2. **A budget never decides the answer.** The walk takes the seeds in this order: decisions and
   what a confirmed decision is about first, the files the records were drawn from (`code:file`)
   last, everything else between, each group in the order search found it. The seeds are listed
   as search found them. A first seed taken alone because the budget does not hold it with its
   edges (ADR 0098) tries its decisions first, then its facts, then its other claims, each in
   their order; the explorer
   walks the same way (`packages/explorer/src/context.ts`). When no record answers and the walk was cut by `maxTokens` with a seed in
   the frontier, the reason is `over_budget`: "Direct answer: not included (the budget did not hold
   it; ask again with a larger --max-tokens)", 「直接の答え：予算不足で入れられませんでした」, never
   "no reason is recorded". A test of the command asks the question of A at every budget from 300
   to 3000 and fails when one says that no reason is recorded, or when a larger budget says less.
   Measured on `main` with this change: 300 and 400 say the budget did not hold it, 500 to 3000
   say "あり" (on `a050975`: 300 to 1300 said "なし（理由の記録なし）", 1400 and above "あり").

3. **A value that is withheld is said to be.** When every claim that answers withholds what its
   lines hold (`terraform.Withholds`, `cloudformation.Withholds`, ADR 0099), `answer` is
   `withheld` and the text says "Direct answer: the value is withheld (declared sensitive)",
   「直接の答え：値は非公開（sensitive と宣言されています）」; NoEcho and a name that suggests a
   secret are said the same way. `query.SummarizeContext` is handed the test, since `internal/query`
   names no reader of a domain; the command and the tool of `atlas mcp` hand it the same one.

## Consequences

- The recorded outputs of `atlas context` change where a seed is a decision, a file or a setting
  a decision is about (the order of the walk), and where a question asks why (the lines of the
  value). They are recorded again with `-accept`.
- The tool `context` of `atlas mcp` returns `summary.value` and the new answers, as the command.
