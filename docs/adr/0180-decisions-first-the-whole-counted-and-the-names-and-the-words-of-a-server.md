---
id: adr-0180
date: 2026-12-03
---

# ADR 0180: Decisions first, the whole counted, a decision said in the reader's language, and the names and the words of a server

- Status: proposed. The owner asked for it (W3 of the interviews of 2026-12-03, 田中, 小林, 中村)
  and has not reviewed this record. Decision 7 changes ADR 0083 (the file of projects held names
  and directories only), decision 1 changes decision 3 of ADR 0142, and decision 3 changes what
  ADR 0112 counts as one item. No principle of `docs/architecture.md` changes: what a model
  writes stays an inference kept apart from the index, and nothing is sent unless a run names it.
- Date: 2026-12-03
- Builds on: ADR 0019, 0083, 0096, 0112, 0116, 0120, 0141, 0142, 0144.

## Context

On the AWS fixture (A) `atlas impact infra/main.tf` counted ADR 0003 among "1 more decision
record" and said an open ticket first; on this repository (B) the first three lines were a
proposal, a decision and a proposal. Asked "オーナーがまだ確認していない決定はどれですか？", ask named
four ADRs and did not say that 192 proposals were recorded. On `#/gaps` a card of 192 proposals
stood above cards titled "矛盾 0 件 + 未決の提案 2 件", each saying one proposed ADR twice. What a
decision decides was English, and the decision of a setting was "原文（英語）「…」の決定：原文（英語）「…」".
With `--lang ja` the words an MCP server says around its data, and error.message, were English. The
bar said the registered name and the map of the wiki the README's; a project registered without a
name was shown by its ID. `serve --projects` needed `--allow-network` at every start.

## Decisions

1. **Confirmed decisions first.** The text of an impact names the confirmed decisions first, the
   most named first, then the proposals, then the open tickets. Without `--full` it names at most
   three of each: a record that names the target or a part of it, and a confirmed decision that a
   relationship other than a mention leads from to the target (ADR 0003 mitigates a risk of the
   file); a decision that only mentions what holds the target is counted, as before.
2. **The whole, after an answer that names some.** A question that asks for every one of a kind
   (which, all, list; どれ, すべて, 一覧) and names proposals, disagreements, unknowns or decisions is
   told how many the records hold of each and that `#/gaps` and `#/decisions` list them (`whole` in
   the answer, said by the panel too). `atlas status` counts the confirmed decisions and the
   proposals as the explorer does.
3. **A proposal once.** A claim of the same status (`conflict`, `proposal`) whose one subject is an
   entity of that status is the entity's item (`claimIds`): a proposed decision record and the
   claim of what it would decide are one proposal. A card of what shares its decisions names only
   the kinds it holds and says it is that many of the items counted above.
4. **What a decision decides, in the reader's language.** `atlas summarize --kind decision-line`
   asks for one sentence of what each decision record decides or proposes, from the lines of its
   decision, checked like the roles and the titles of ADR 0120 and asked only when named. Where a
   decision record or the decision of a setting is shown, that sentence comes first, marked as
   generated, the source folded under it; without one, the title is a name and only what was
   decided is marked as the original.
5. **The server's own words in Japanese.** With `--lang ja` what an MCP result says around its data
   (its first line, the notice of the data, what to read, the rules) and error.message are said in
   Japanese; `list_projects` says what each count of `cards` is, in both languages. The data is
   what `--json` prints. The cut walk of an impact says 「ほか N 件」.
6. **One name.** A server of several gives each project the name its documents give it
   (`described`); a link and the bar say the registered name, else that name, else the ID. The
   card of the map is headed by the name of the bar, with the README's under it when it differs.
7. **Questions allowed by project.** `atlas projects add <id> --allow-network` writes
   `"allowNetwork": true` in the line of the project in `projects.json`, the file of the person who
   runs atlas, never a project's; `serve --projects` allows that project what `--allow-network`
   allows. Without it nothing changes, and `ATLAS_OFFLINE=1` still refuses every model.

## Consequences

- `internal/cli` (`cli_impact_order_test.go`, `cli_ask_whole_test.go`, `mcp_japanese_test.go`,
  `TestAProjectRegisteredWithTheNetworkIsAskedWithoutTheOption`,
  `TestAProjectRegisteredWithoutANameIsShownByTheNameOfItsDocuments`,
  `TestWhatADecisionDecidesIsSummarizedOnlyWhenAsked`), `internal/query/audit_test.go` and
  `packages/explorer/test/` (`projects`, `audit`, `chat`, `decisionline`, `sentences`) fail without
  these decisions.
- The recorded outputs change in the help (`projects add`), the line of decisions of `status`
  (28 invocations) and the size and hash of the explorer.
