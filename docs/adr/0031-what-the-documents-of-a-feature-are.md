---
id: adr-0031
date: 2026-11-28
---

# ADR 0031: What the documents of a feature are, and a map of only the features a user reaches

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  changes the rule of ADR 0029 that made a document a feature unless it was a foundation
  (decision 1), the folding of categories of ADR 0030 (decision 4), and lets `atlas summarize`
  ask a model what the documents of a feature are (decision 3).
- Date: 2026-11-28
- Builds on: ADR 0029 (features as records, the map), ADR 0030 (the Overview, the order of
  categories), ADR 0027 (explanations and their check), ADR 0012 (what a question rests on).

## Context

The owner found a document about passing the app store's review among the features of their project. A document
named `<category>要件_<name>` was a feature unless a word of a foundation was in its category or
its name. Looking at the whole list, the same error had other shapes: a document of how to pass
a store review; the nightly batch behind a feature taken for a feature of its own; technical
documents (the backend, the mobile app's technology, the admin screen's front end, a tenant
layout, an API's authorisation flow) side by side with real features in the same category; a
rule across features (permissions by role) next to the features it governs. ADR 0030 had folded
whole categories by their names, which hid the real features of a category called コア機能 with
the technical documents in it.

The owner's names were not copied: the big-picture fixture gains documents of the same shapes
with made-up names (a store review, technical documents and real features in コア機能,
technical documents of 認証 next to its login, a rule of permissions by role, 模擬売買 whose
prices 為替取込 imports), and `ground-truth/features.json` says by hand what each set of
documents is.

## Decisions

### 1. What the documents of a feature are is read from its name and its headings

`domainfeatures.Rules` gains `Kinds`, rows of a kind and the words of a name that say it, and
`UserHeadings`. The first row whose word the feature's name holds decides:

| Row                  | Words (some)                                                      | Gives way to a user |
| -------------------- | ----------------------------------------------------------------- | ------------------- |
| technical            | 技術, 構成, API, フロントエンド, バックエンド, 基盤, スペック, OS | no                  |
| procedure            | 審査, 計画, テスト, 選定, リリース, 申請, 移行, 運用, 調査        | no                  |
| rule across features | 権限, ロール, 用語, 共通仕様, 規約, ポリシー, ガイドライン        | no                  |
| mechanism (inside)   | バッチ, 取込, ジョブ, 同期, batch, job, import, sync, webhook     | no                  |
| mechanism            | 連携, フロー, integration, flow, pipeline                         | yes                 |
| procedure            | 対応, 障害, support                                               | yes                 |

A row that gives way decides only when no user is seen to reach the feature: an entry point
recorded (a screen, an endpoint, a menu, a command) or a heading of its users, use cases, user
stories, operations or screens. 問い合わせ対応 has menus and stays a feature; 障害対応 has
none and is a procedure. After the rows, a foundation of ADR 0029 (by its category or its name)
is technical; then a feature a user is seen to reach is a feature; and when nothing says either
way the kind is **undecided**. A word in ASCII is matched as a word of the name.

The records: a feature (`features:feature`), a mechanism (`features:mechanism`), a rule
(`features:rule`), a procedure (`features:procedure`), a technical document (still
`features:foundation`). Each that is not a feature has a claim of why (an inference citing its
title: "its name holds 「審査」"); an undecided one is recorded as a feature with a claim of
`unknown` whose ID begins `claim:features/kind/`. Nothing of what a document says is read: names
and headings, as before.

`featureRules` adds `userFacingNames`, `technicalNames`, `procedureNames`, `ruleNames` and
`mechanismNames`, rows put **before** the table, so that a configuration overrides it, and
`userHeadings`.

### 2. A mechanism is part of the feature it works for

A mechanism is made `part_of` a feature (an inference, 0.6): the feature whose name its name
begins or ends with; else the feature its headings name most (為替取込's requirements have a
heading 模擬売買への反映); else the feature whose headings name it, or its name without the
words of a mechanism, most. With none, a claim says it is not recorded and the Overview lists it
under "how features work inside".

### 3. A model is asked only what the rules cannot decide

For an undecided feature, the explanation task of ADR 0029 asks first what its documents are
(`kind`: feature, mechanism, rule, procedure or technical) and then, in one to three sentences
that cite the excerpts of its overview, users and lists, what decides it. The kind is kept as
the explanation's `verdict` only when it was asked and a reason passed the check of ADR 0029; it
is stored in the file of explanations, never in the index, and shown as an inference. The run
lists what it sends and asks before it does, as before. The key of such an explanation holds
that it was a judgment.

### 4. The Overview shows only the features a user reaches

The map is the features a user reaches, by category in the order of ADR 0030; a category is no
longer folded by its name. What is not a feature is folded under its own heading by kind. A
mechanism whose feature is found is a part on that feature's card. An undecided feature is a
card with the mark of unknown; one a model judged to be something else is listed under that kind
with what the model wrote.

### 5. Measured

On the big-picture fixture (28 sets of documents, 12 of them features a user reaches):

| Measure                                 | 43fb8ca        | Now           |
| --------------------------------------- | -------------- | ------------- |
| Kinds right                             | 17 of 28       | 27 of 28      |
| Features shown, of them features        | 22, 12 (0.55)  | 13, 12 (0.92) |
| With the fake's verdict                 | –              | 12, 12 (1.0)  |
| A mechanism's feature                   | –              | 1 of 2        |
| Cards not features, in a browser (fake) | 10 of 22, FAIL | 0 of 12, pass |

The one miss is 損益計算: nothing in its name or headings says what it is, so it is undecided;
the truth says it is how 評価額表示 works inside. The rules and the fixture have one author.

## What other work has to know

- `domainfeatures.TypeOfKind`, `Undecided(graph, id)`; `MapFeature.Kind()` and `PartOf`; the
  JSON of `atlas features` says `kind` (feature, mechanism, rule, procedure, foundation) and
  `partOf`. `Foundation()` is true of every kind that is not a feature.
- `agent.ExplanationTask.Judge`, `Explanation.Verdict`, `agent.VerdictKinds`; the answer
  schema takes an optional `kind`; the stored explanation and the data document an optional
  `verdict` (`docs/explorer-contract.md`). `FeatureTypes.Undecided` says which features to judge.
- The explorer's words for the foundations and the technical categories gave way to words of
  the kinds.

## Open to revisit

1. **The words are guesses of how a team names documents**, written by the author of the
   fixture. A project whose names say nothing gets more undecided features, which only a model
   or `featureRules` decides.
2. **A heading 画面 in a technical document** does not make it a feature (technical words do not
   give way), but its headings under 画面 are still recorded as entry points of it.
3. **The parent of an undecided feature is not looked for**, even when a model says it is a
   mechanism; it is listed under "how features work inside" without one.
4. **`atlas features` and the Markdown export** list every kind, with features first, but say
   the kinds only in their JSON and text, not in headings of their own.
