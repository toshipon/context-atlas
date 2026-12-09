---
id: adr-0171
date: 2026-11-30
---

# ADR 0171: Whether a reason is recorded is decided in one place

- Status: proposed. The owner asked for it after the sixth interviews of 2026-11-30 (the first
  item, "理由と変化の判定の食い違い") and has not reviewed this record. It changes ADR 0105
  (the reason of a question that asks why) and ADR 0081 (the reason on the page of a setting). No
  core principle of `docs/architecture.md` changes: a reason is a record with its own status and
  evidence, an inference is said to be one, and nothing is said that a record does not say.
- Date: 2026-11-30
- Builds on: ADR 0024 (what a comment says), ADR 0060 (the reasons of a difference), ADR 0075,
  ADR 0105.

## Context

Five people used `atlas` on `main` at `0dbe466`, on a copy of the multi-environment fixture (M).

- `atlas context "prod の enable_overseer はなぜ true なのですか"` said 「理由：なし（理由の記録なし）」.
  The line before the value in `infra/envs/prod/terraform.tfvars` is the comment "Audit
  requirement (WI #9001, invented): production keeps Overseer on.", recorded as an inference
  (`claim:…/enable_overseer/comment`), and the comparison of environments of the explorer and page
  6 of the wiki showed that record as the reason of the row (「理由を記した記録：推測」, 「あり（推測 1）」).
  `stg` and `log_retention_days` ("Staging keeps logs as long as dev does.") were the same.
- 「これを信じて顧客に『理由は不明です』と伝えたら恥をかく」 (佐々木).

The surfaces decided it four ways. The wiki and the comparison of the explorer read the records of
a row by a rule of their own (ADR 0060, `internal/wiki/environments.go` and
`packages/explorer/src/compare.ts`, held together by a test). A context counted only a confirmed
decision about a seed (ADR 0075, 0105). The page of a setting of the explorer counted only a
confirmed decision too (ADR 0081). `atlas inspect` listed the comment among the claims and said
nothing of a reason.

## Decisions

1. **One rule.** `core.ReasonsOf(lookup, related, setters)` is the rule of ADR 0060, moved out of
   the wiki unchanged: the records that say why some settings are as they are (an edge
   `decided_by`, `justified_by`, `satisfies` or `constrained_by` from them, an edge `affects` or
   `contradicts` to them, a `references` from a decision, a requirement, an issue, a risk or a
   constraint, a claim about them that names something else) and, on a line that sets a value
   only, the comment next to it. `core.ReasonsOfSetting(lookup, id)` is that rule for one setting:
   of it and of the settings its value comes through (`references`, `depends_on`, between
   configurations), the ends of that chain a configuration depends on being the lines that set it
   (`core.SettingChain`). Every record is kept with its status.
2. **Every surface says it by that rule.** The wiki calls `core.ReasonsOf` for a row. A context
   that asks why calls `core.ReasonsOfSetting` for the configuration seeds search found best (the
   seeds its value is read from, ADR 0105), over the records of the walk the budget did not cut,
   as the value and the conflicts are judged (ADR 0151): what a summary says is what those records
   say (ADR 0098), the records of the reasons are taken into the context while the budget holds
   them, and those it cannot hold are named in `leftOut`. The tool `context` of `atlas mcp`
   returns the same summary. `atlas inspect` of a configuration calls it. The explorer works it out in the browser
   by the same rule (`reasonsOfSetting` of `compare.ts`) on the page of a configuration.
3. **What is said.** A confirmed decision is said as before ("Reason: yes (…)", 「理由：あり（…）」).
   Otherwise every record of the reasons is a line with its status and its line: "Reason
   (inference): <what it says> (source infra/envs/prod/terraform.tfvars:5)",
   「理由（推測）：Audit requirement (WI #9001, invented): production keeps Overseer on.（出典
   infra/envs/prod/terraform.tfvars:5）」. A comment is said in its own words, never translated; an
   edge is said by the record it comes from. The summary of a context says `answer: "inferred"`
   and lists `reasons` (`entity`, `status`, `records`, as the plan of the wiki lists them); inspect
   lists `reasons` for a configuration. "None" (`no_rationale_recorded`, 「理由：なし（理由の記録なし）」)
   is said only when the rule finds nothing at all.
4. **Where to write one.** When the rule finds nothing and a line sets the value, a context and
   inspect say what page 6 of the wiki says: "Write a comment on the line before the value
   (infra/envs/prod/terraform.tfvars:7), for example # Reason: …: the next atlas index shows it as
   a reason, an inference.", 「値の行（infra/envs/prod/terraform.tfvars:7）の直前にコメントを書くと（例：#
   理由: …）、次の atlas index で理由（推測）として出ます。」
5. **Held by tests.** `internal/integration/reasons_conformance_test.go` writes what the rule says
   of every configuration of every data document the explorer is tested with
   (`packages/explorer/test/golden/reasons.json`, `-update`), and
   `packages/explorer/test/reasons.test.ts` holds the explorer to it.
   `internal/cli/cli_reasons_test.go` holds the invariant: every reason the wiki gives a row of M
   and of the Azure fixture is said by inspect of the setting it is about and by a context that
   asks why of it, and neither says that no reason is recorded.

## Consequences

- The recorded outputs change where inspect shows a configuration (a reason line, `reasons`),
  where a context asks why (`summary.reasons`), and where the explorer page is written (its size
  and hash). They are recorded again with `-accept`: 133 steps.
- A comment on a line that sets a value is now said as a reason by every surface. A comment on a
  declaration is not: it says what the variable is, as in ADR 0060.
- The page of a resource keeps what ADR 0081 says of it; the rule of a setting is for
  configurations.
