---
id: adr-0040
date: 2026-11-28
---

# ADR 0040: What a reader is shown of the wiki, not what was drawn or named

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  changes what the pages of the wiki (ADR 0039) say and draw, which features have a page, how
  `atlas summarize` treats a provider that fails, and the default time a provider is waited for
  (60 to 120 seconds).
- Date: 2026-11-28
- Builds on: ADR 0039 (the wiki), ADR 0035 (the summary names the service first), ADR 0032 and
  0033 (a model confirms the map), ADR 0037 (sentences of the command line in Japanese).

## Context

The coordinator built the wiki of the owner's project after ADR 0039 and graded it before showing
it. The shape was right (contents, numbered pages, sources, citation numbers, diagrams); what the
pages said was not:

1. The overview's "このシステムについて" was what the command line writes of a README with a title
   and nothing under it, in English on a Japanese page ("Project described by …README.md, which has
   a title and no paragraph under it."), and the first line of an infrastructure README; the summary
   of the project a model wrote, which names the service first, was not used.
2. 4 機能 listed what the rules of the map take for features (accessibility, screen sizes,
   resolutions first), features of operators and a mechanism of reconciliation: not what the map
   shows once a model judged the candidates.
3. システムの構成 was one paragraph that named every box of the drawing, more than 30.
4. The drawing of the documents was drawn box for box: about 35 boxes, arrows tangled.
5. Flows were named for their files (アプリ設計_…_決済拒否通知フロー_シーケンス図).
6. Two pages failed with `provider_error`, and nothing said why.

As before, the owner's project was not read here. The big-picture fixture gains the same shapes:
its drawing of the system holds eight containers of storage, two push services and a group of three
for analytics (28 boxes, 25 outside the supporting parts), and its sequence of the charge is a file
named as the owner's are (決済設計_プレミアムプラン課金_申込フロー_シーケンス図.mmd).
`ground-truth/wiki.json` says by hand what the drawing holds, what a reader is shown of it, and
the names a reader is shown of the flows.

## Decisions

1. **The overview opens with what the service is.** Its first section is the summary of the
   project a model wrote (このサービスについて), then the features, the way through the system,
   who uses it, and the page's own prose. Without a summary, the first section of the page's prose;
   without either, what a source says each project is. What the command line writes of a record in
   its own voice where a source said nothing (a sentence a pattern of `JAPANESE_PATTERNS` matches)
   is never shown on the wiki. That README sentence gets a Japanese pattern of its own
   (`project-described-by`) for the other pages of the explorer.
2. **The features are those the map shows.** The plan of the wiki reads where the map puts each
   candidate: what a model judged it (`verdict`, ADR 0032), else what the rules made it; the
   features of users in the order of their categories as the map orders them, then those of
   operators. A run of `atlas summarize` asks, once the candidates are judged, for the pages of the
   features the judgments add, so that the next run asks for nothing that did not change.
3. **The architecture is said layer by layer.** The page asks a model for one section for each
   layer, with what comes into it from where and where it goes, and tells it each layer's parts and
   what each receives from and sends to. The page itself says each layer in two or three sentences
   from the drawing (its parts, at most three named; what comes from where; where it goes), each
   citing the lines it rests on, and the supporting parts in one; the overview says the way through
   in one sentence. No sentence lists every box.
4. **A reader is shown 15 boxes at most outside the supporting parts.** When a drawing has more,
   `internal/wiki` groups what is of one kind in a layer: first a group a document draws inside a
   layer (分析基盤), then boxes that share a name before what tells them apart (コンテナ raw,
   コンテナ archive …; プッシュ通知（APNs）, プッシュ通知（FCM）), then boxes under one name under the
   label, then the largest layer whole; each such box says how many it stands for (コンテナ（8）) and
   what it stands for, small. One arrow goes for each pair of boxes the drawing connects, none within
   a box. The drawing as the document draws it is kept (`architectureDetail`) and drawn a press away.
   The same applies to a drawing worked out from the records.
5. **A flow has the name a reader reads.** A flow named for its file is what its file is about,
   without the kind of the document before it (アプリ設計_, 決済要件 ), フロー, シーケンス図 or 設計書
   after it, with の for an underscore between Japanese words and a space between a Latin word and a
   Japanese one (ATM チャージ; not the Y of Yペイ); a flow whose heading only says it is a flow (処理の
   流れ, 手順, 申込の流れ) is what its document is about, with what the heading adds (価格アラートの処理,
   口座開設の申込) unless the subject says it. A feature's page reads an underscore the same way. The
   Overview's flows use the same names.
6. **A provider that fails is asked once more, and its failure is said.** A failure is a timeout
   or another failure (`detail` of the gap: `timeout`, `failed`); the log keeps what the provider
   said of it, which repeats nothing of the program or the service it asks. A run waits 120 seconds
   for each answer by default (`--timeout`), since a page of the wiki is a long answer. What still
   fails is a gap, and the next run asks for it and for nothing that did not change.

## Measured

On the big-picture fixture, summarized with the fake, in a browser (`docs/measurements/wiki.md`):

| Check                                                                 | ADR 0039              | This ADR                                               |
| --------------------------------------------------------------------- | --------------------- | ------------------------------------------------------ |
| The first section of the overview                                     | the page's prose      | the summary of the project                             |
| Sentences of the command line's own voice on the wiki (a README line) | shown, in English     | 0 (the unit test plants one)                           |
| English sentences on the pages in Japanese                            | not checked           | 0                                                      |
| Features with a page, against the map / the truth                     | 15 of 16 and 損益計算 | the map's 16 in its order; 16 of 16                    |
| Boxes a reader is shown outside the supporting parts (documents)      | 25 of a drawing of 25 | 15 (18 of 18 of the truth, 18 arrows)                  |
| The drawing as drawn, a press away                                    | none                  | 28 of 28 boxes, 23 of 23 arrows                        |
| Flows named for their file                                            | 1 of 8                | 0; 8 of 8 names as the truth has them                  |
| A provider that fails once                                            | a gap, nothing said   | written in the same run                                |
| A provider that fails twice                                           | a gap                 | a gap that says `failed`; the next run fills it, alone |

The first screen of the overview names the service and says what it is, and answers 4 of 4
questions of the rubric (796 characters).

## Open to revisit

1. **What the `provider_error` of the run on the owner's project was is not known.** The two
   failures were not reproduced; this ADR records why the next one fails and asks again. If they
   were timeouts of `claude -p` on a long page, the new default of 120 seconds and the second ask
   should fill them; a run with `--timeout` larger says so in its log.
2. **Grouping reads names.** Boxes are one kind when a document groups them or their labels share
   a name before what tells them apart; boxes of one kind named differently are grouped only by a
   shared name under the label, or with their whole layer.
3. **The prose of a layer is a template.** Without a model, each layer says its parts, where from
   and where to, in the words of the arrows; it does not say why.
4. **The fake's summary of the project is a list of terms.** The overview opens with it in the
   pictures; a model's summary reads as prose (ADR 0035).
