---
id: adr-0034
date: 2026-11-28
---

# ADR 0034: What a reader is shown is checked when it is shown; restrictions are rules; a feature before its documents

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes.
- Date: 2026-11-28
- Builds on: ADR 0033 (no upkeep in the summary), ADR 0032 (a model confirms the map), ADR 0029
  (explanations of features), ADR 0027 (explanations and their check).

## Context

After ADR 0033 the coordinator rebuilt the explorer on the owner's project: 17 of the 18 features
of the map were right. Three things remained.

1. The first sentence of the summary still said how the documents repository makes its Word
   files with pandoc. It was a sentence of an earlier run, reused from the file of explanations:
   the check of ADR 0033 ran only when a sentence was written.
2. A rule that refuses a new application from someone whose membership ended over an unpaid
   balance was judged a feature of users.
3. Some explanations of features said what their documents are ("this document defines the
   requirements of ...") rather than who can do what with the feature.

The owner's names were not copied: the big-picture fixture gains 延滞解約者の再加入防止, a rule
whose overview says only that a new application is not accepted.

## Decisions

1. **Checked when shown.** `agent.ForReaders` is an explanation as a reader is shown it: for the
   summary of the project, without a sentence about upkeep (ADR 0033), counted as dropped; for a
   feature, the sentences that only say what a document is (この文書, 本文書, この文書群, this
   document...) after those about the feature. It is applied when a sentence is written, when the
   data document of the explorer is written, when the Markdown of the feature map is written and
   when a run reuses an explanation. The file of explanations is not changed by being read.
2. **A restriction the service imposes on its users is a rule.** The judgment says so, with an
   example, and says that a limit a user sets for themselves or someone in their care is a
   feature. `judgeVersion` is 4: judgments are asked again, nothing else.
3. **A feature, not its documents.** The question of a feature asks who can do what with it and
   from where, and never to write that a document defines or describes something. A key of a
   feature's explanation holds `featureVersion` 2: explanations of features are asked again,
   nothing else.

## Measured

On the big-picture fixture, by the rules 38 of 40 kinds right (the new rule is one by its name);
with the fake, which follows the new instruction, every judged record agrees with the truth. The
check when shown is tested through `atlas export` on a file of explanations with a planted sentence
about pandoc (`TestACachedSentenceAboutUpkeepIsNotShown`, which fails without it). No real model
was asked: whether the new wording moves a model is for `pnpm overview:check` on a real project.

## Open to revisit

1. `documentSentence` and `upkeepText` are lists of words.
2. A sentence about a document is put last, not dropped: when every sentence is about the
   documents, the card still opens with one.
