---
id: adr-0033
date: 2026-11-28
---

# ADR 0033: Central features back on the map, no upkeep in the summary, a feature for a judged mechanism

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  asks a model about more records than ADR 0032 did (decision 1), adds a check of generated
  sentences of the summary of the project (decision 2) and a field to the data document of the
  explorer (decision 3).
- Date: 2026-11-28
- Builds on: ADR 0032 (a model confirms the map, parents on strong evidence), ADR 0031 (what the
  documents of a feature are), ADR 0030 (the summary of the project and upkeep), ADR 0027
  (explanations and their check).

## Context

The coordinator rebuilt the explorer on the owner's project after ADR 0032. The twelve features of
users on the map were real features, but three problems remained:

1. **Central features were missing.** A parent applying for the card and limiting where it can be
   used are the heart of the service; a word of the name (フロー, 制限) made them a mechanism and a
   rule, and a mechanism or a rule was never asked again.
2. **The first sentence of the summary** still said how the documents repository makes its Word
   files (pandoc). The planner leaves out sections about upkeep, but the opening of a README said
   it, and nothing checked the sentences.
3. **Mechanisms a model judged had no feature**: the parent of ADR 0032 is looked for when the
   index is written, before any model has spoken.

As before, the owner's names were not copied: the big-picture fixture gains 口座開設フロー (a
mechanism by its name, with no heading of users) and 取引銘柄の制限設定 (a word of a rule, with a
heading 設定項目), features an investor operates, and its README says in its opening that its Word
files are made with pandoc.

## Decisions

1. **Every mechanism and rule a word of the name decided is judged** (`domainfeatures.Judged`),
   with the overview, users and lists of its documents, like a candidate of the map. What a user
   does with it is said in the text, which the rules never read; the model reads it. One judged a
   feature is a card of the map, with the mark of an inference. The headings that say a user
   reaches a feature add 設定, 設定項目, 申込の流れ, 申し込みの流れ and 利用の流れ.
2. **The summary of the project says nothing of upkeep.** In its excerpts a line that says how a
   repository is built and kept (pandoc, docx, Markdown から, ビルド, make with a target, and the
   like: `upkeepText` in `internal/agent/roles.go`) is shown empty, keeping the numbers of the
   lines; a sentence that says it, or quotes it, is dropped (`about_upkeep`), whatever it cites.
   Other explanations are unchanged.
3. **A judged mechanism gets a feature.** The judgment may name, in `partOf`, the feature a
   mechanism works for, from the features it is given; the name is kept only when a kept sentence
   cites a line that holds it, so the model's word is checked against the text like any sentence.
   When the explorer is written, a record a model judged to be a mechanism, for which the index
   records no feature, is put under one by the strong evidence of ADR 0032 (a shared stem, a heading
   that says it is for the feature, the feature listing it), or else by the model's checked word.
   This is `featureParents` in the data document: worked out from the explanations, never in the
   index.
4. **The rubric names the central features** (`centralFeatures`, by hand: those that handle what
   the service is about); the browser check fails when one is not a card among the features of
   users.

## Measured

On the big-picture fixture (39 sets; 12 features of users):

| Measure                                        | 397c237                           | Now (rules) | Now (fake's verdicts) |
| ---------------------------------------------- | --------------------------------- | ----------- | --------------------- |
| Kinds right                                    | 36 of 39                          | 37 of 39    | 39 of 39              |
| Cards among features of users, right           | 10 of 11 (rules); 10 of 10 (fake) | 11 of 12    | 12 of 12              |
| Central features missing (browser, fake)       | 2                                 | –           | 0                     |
| Parents shown, right                           | 1 of 2 truth                      | 1, 1        | 2, 2                  |
| Terms of upkeep in the excerpts of the summary | pandoc                            | none        | none                  |

The fake answers by words of the overview and names the feature its overview names first; it is
written for the fixture, so its agreement measures the path, not a model.

## What other work has to know

- `agent.Explanation.PartOf`; the stored explanation and the data document's item may have
  `partOf`; `DroppedUpkeep`; `judgeVersion` is 3.
- `domainfeatures.ParentOfJudged`, `HasParent`, `JudgedParent`; the data document's
  `featureParents` (`docs/explorer-contract.md`).
- `agent.FeatureTypes.Undecided` now selects every record that is judged, not only features.

## Open to revisit

1. **More requests.** Every mechanism and rule a word decided is a request now; the budget of
   `atlas summarize` (ADR 0028) bounds them.
2. **The rules alone** still miss a central feature named for a mechanism with no heading of users;
   only a model puts it back.
3. **`upkeepText` is a list of words.** A sentence about upkeep in other words passes; a sentence
   about a feature that builds something for its users (a report built nightly) may be dropped.
4. **A judged rule is not attached** to anything; only mechanisms are.
