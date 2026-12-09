---
id: adr-0038
date: 2026-11-28
---

# ADR 0038: The flows of the service before the procedures of operations

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  changes how ADR 0037 (decision 2) chooses the main flows, and cleans the text of a step in the
  index.
- Date: 2026-11-28
- Builds on: ADR 0037 (the main flows), ADR 0031 and 0032 (what the documents of a feature are,
  the map), ADR 0030 (the map's order).

## Context

The coordinator rebuilt the explorer of the owner's project after ADR 0037 and graded it before
showing it: 主な処理の流れ failed. The seven flows it showed first were procedures of operations
(the response to each kind of incident, the flow for each kind of alert, setting up a private
endpoint, backup and restore, the run of a load test of 35 steps, restoring data); 218 more were
folded. Not one was how the service works, which is what a newcomer asks (a parent charges the
card, the provider, a webhook, a job, the database, a notification; a scheduled allowance; the
approval of a card payment; an import of prices). Steps showed the marks of Markdown (`**…**`) and
`<br/>`, and long sentences whole.

ADR 0037 ranked flows by the components their steps name and by how many steps they have: a
procedure of operations names every component and has the most steps.

As before, the owner's project was not read here. The big-picture fixture gains documents of
operations in the same shape (`04_運用/`: a response to incidents of nine steps naming every
component, a flow for each kind of alert, a load test of 35 steps, backup and restore; the
setting up of a private endpoint in the infrastructure), a 登録の流れ of the portfolio with
`**…**`, `<br/>` and long sentences, and a `<br/>` in the sequence diagram of the charge.
`ground-truth/guide.json` says by hand, for each of its 16 flows, whether it is of the service or
of operations and the feature it is of.

## Decisions

1. **A step is its words.** The guide domain takes the tags of HTML (a `<br/>` is a space), the
   targets of links and images, and the marks of emphasis and strikethrough out of the name and
   the description of a flow, a step and a term. What is quoted in backticks stays.
2. **A flow is of the service or of operations.** It is of operations when its feature is a
   procedure (ADR 0031) or its name holds a word of operations (障害, アラート, 監視, 設定手順,
   バックアップ, リストア, テスト, デプロイ, 配備, 負荷, 運用, 保守…; backup, deploy, incident,
   alert, test, runbook… as words). Otherwise a flow of a feature of the map (of users or of
   operators) is of the service; one of no such feature is of operations when the title or the
   file of its document holds such a word. The feature of a flow is the one whose requirements or
   design hold it, the feature a mechanism is part of (ADR 0032), or, for a diagram of its own,
   the feature whose name its name or its file bears.
3. **The flows of the service, in the order of the map.** 主な処理の流れ shows flows of the service
   only: those of features a user reaches, then of operators, then of no feature; by feature in
   the order the map shows them; within a feature its sequences first, then its flows (流れ, フロー),
   those of its requirements and design first. One of each feature before a second, six at most.
   Not by the number of steps or of components. The procedures of operations are listed under
   **運用の手順**, a closed `details` in the same section, each with its file and its count of steps.
4. **A step is short.** A step longer than 28 characters shows its first clause (cut where a
   clause ends from the tenth character, at most at the fortieth, else at the 28th) and the whole
   when opened; a flow shows eight steps, the rest folded under ほか N 手順. The arrow between two
   steps is drawn by the style sheet, not written.
5. **Too few flows: worked out, as an inference.** When the documents give fewer than three flows
   of the service, a feature of users that has none gets one worked out from what its documents
   name (`features:uses`): the feature, then the components, from where a request enters to what
   stores, each step citing the line that names it, the whole marked as an inference.
6. **The rubric checks it**: the first three flows shown are flows of the service of features a
   user reaches (`userFlows` of the rubric, by hand), none of the procedures of operations
   (`operationsFlows`) is among them, and no step shows `**`, `__` or `<br`.

## Measured

On the big-picture fixture, with the binary of af4970e (`main`) and this branch, `pnpm
overview:check`:

| Check                                                 | af4970e                                        | this branch                                 |
| ----------------------------------------------------- | ---------------------------------------------- | ------------------------------------------- |
| First three flows shown                               | incidents, the load test, the private endpoint | 模擬売買, 価格アラート, ギフト券 (no model) |
| Procedures of operations among the flows shown        | 3 of 6                                         | 0 of 6 (8 folded)                           |
| Steps showing `**` or `<br/>`                         | 5                                              | 0                                           |
| Questions answered in the first 2,500 chars, no model | 3 of 4                                         | 4 of 4                                      |

The index holds 16 of 16 flows of the truth with their steps in order, the marks taken out
(`internal/integration/guide_fixture_test.go`).

## Open to revisit

1. **The words of operations are a list**, like those of upkeep (ADR 0037). A flow of a feature of
   users named for a test (テスト送信の流れ) is taken for operations.
2. **A flow worked out from the components is a list of what a feature's documents name**, in the
   order of the columns of the drawing, not the order of a request: it says where to look, not how
   it moves.
3. **Six flows push the map down**: on the fixture without a model, five features are read in the
   first 2,500 characters, the fifth (評価額表示) ending 18 characters before the end; with the fake's
   summary four.
