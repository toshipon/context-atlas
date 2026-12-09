---
id: adr-0037
date: 2026-11-28
---

# ADR 0037: The main flows, the decisions about the service, the terms, and the records folded

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  adds a domain (`guide`) for the sources that ask for sections, changes the order of the
  Overview with features that ADR 0030 set, and raises the character budget of the large
  project's Overview that ADR 0022 set (decision 7).
- Date: 2026-11-28
- Builds on: ADR 0030 (the Overview says how it is built before the map), ADR 0029 (the big
  picture), ADR 0027 (sections, why), ADR 0024 (what a comment says), ADR 0019 (Japanese), ADR
  0022 (the explorer on a large project).

## Context

After ADR 0036 the owner looked at the explorer of their project and said it was better, not
enough. Reviewed as a whole page, what a newcomer still lacked, in the order it mattered:

1. **How it works.** The architecture named its components and drew them, but nothing said how
   a request or money moves: a charge from the card to the provider, back by a webhook, through a
   job to the database and a notification; a scheduled job; an import of prices.
2. **Real decisions.** なぜ showed the documents repository's rules of writing (1 文で 1 つのこと
   だけ言う, 200 字を超える段落がない) as the decisions of the service.
3. **The words of the service.** The documents have a list of terms; the page used the words and
   never said what they mean.
4. **Raw records.** Lower on the page every setting of every call of a module (主な構成), the
   commands of a README, and sentences the command line writes in English ("Module call declared
   in …", "source of module.X", "What the project is for is not recorded…") overwhelmed it.

As before, the owner's project was not read here: each was reproduced on the synthetic
big-picture fixture, which gains a list of terms (`01_全体/用語一覧.md`), a sequence diagram of
the premium plan's charge (`03_設計/図/プレミアムプラン課金シーケンス.mmd`), the flow of alerts of
operations (a numbered list), a 処理の流れ of the price alerts, two decision records of how its
documents are written (ADR 0003, 0004) and two of the service (0005, 0006), and a 選定理由 and a
方針 section. `ground-truth/guide.json` says by hand what they hold.

## Decisions

### 1. What documents say step by step, the terms they define and the decisions of sections are records

A domain `guide` (`internal/domaindocs/guide.go`) reads the Markdown and Mermaid files of the
sources that ask for sections (as the sections domain, so that no other index changes):

- **A flow** (`guide:flow`) is a section below the title whose heading names a flow (流れ, フロー,
  シーケンス, 手順, ステップ; flow, workflow, sequence, steps, as words) and whose steps are its
  subsections or the items of a numbered list, or a Mermaid sequence diagram, in a `.mmd` file or
  in a fence. Each step (`guide:step`, `part_of` its flow) cites its lines: a subsection with its
  first sentence, an item, a message with who sends it to whom. A flow has two steps at least.
  Both are confirmed: the document lists them. What the flow means for the system is not said.
- **A term** (`guide:term`) is a row of a table, or a `term: definition` item, of a document
  whose name or title says it holds terms (用語, glossary, terminology). Its description is the
  definition, on its line; confirmed.
- **A decision of a section** (`guide:decision`, extends `decision`) is a section headed 選定理由,
  採用理由, 方針, 設計方針, 決定事項 (or rationale) in a document that is no decision record. It is
  an inference: a heading says it holds a decision, no status says it stands. Its paragraph is
  its claim.

Nothing is worked out between documents, and nothing is read but what the lines say.

### 2. 主な処理の流れ, right after roughly how it is built

The Overview with features shows, after the brief architecture, the flows of three steps or more,
those naming most components first, at most six. A flow is its name (after the feature whose
document holds it, when one does), its file, and the chain of its steps, each with its number,
which opens the line it is written on. Under it, with the mark of an inference, the components
it passes: the keys of the components of the architecture that its steps name (width folded,
lower case, no space, `_` or `-`; a name a longer one holds is not taken). A term a step uses is
linked to its definition. The rest is a link with its count.

From the components alone the page draws no flow: the order of a request is not in the records
of the infrastructure, and a path drawn from them would be a guess the documents do not make.

### 3. なぜ shows the decisions about the service, each with its reason

The decisions are ordered: those a record confirms, then inferences (what a section says), then
proposals, six at most. Each is one entry: what was decided and, on the next line, its reason (the
context of a record; for a section, its paragraph after the first sentence; the mark of unknown
when a record has none). A decision whose name or decision holds a word of how documents are
written and kept (書き方, 文体, 表記, 段落, 文書, ドキュメント, markdown, pandoc, lint, style guide,
writing, docs…, `isUpkeepDecision`) is the repository's upkeep: it is listed under what the
repositories hold (リポジトリの中身と使い方, as 文書の書き方と保ち方の決めごと), and なぜ says in one
line how many there are, a jump to them.

### 4. 用語

The terms the generated summary, what the READMEs say, the names of the features and the steps of
the main flows use most, at most eight, each with its definition and its line, and a link to all.
With none used, the first eight.

### 5. The records are folded

The Overview with features is: the summary, what the READMEs say, roughly how it is built, the
flows, the features, why, the environments, the terms, where to look, what could not be explained,
about the index; then **記録の一覧**, a closed `details` that holds the components in full, what
a model wrote of each, the repositories and their READMEs, the shared directories, every
decision, what changed, the gaps, the structure, the diagram and the kinds of records. A jump into
one of them opens it. Without features the order is as before, with the flows after the
architecture and the terms before where to look.

### 6. What the command line writes in its own voice is said in Japanese

A sentence an extractor or a linker writes into a record where a source gives nothing (27, in
`JAPANESE_PATTERNS`: a call of a module, a variable, a setting and its value, a resource, a
directory, why a document was taken for what it is, what is not recorded of a feature, the
context and status of a decision record, a project with no purpose) is shown in Japanese on a
Japanese page. A pattern is matched whole and only in a record an extractor asserted, of the
kind it names (the core type of the entity, or of what a claim is about, or the prefix of the
claim): a requirement, a decision or a project says what its document says and is never
translated. The explorer names no source system: `tests/integration/japanese-sentences.test.ts`
holds each pattern, by its ID, to the Go code that writes it. A card of a feature not yet
confirmed by a model says so in a few words, with the sentence on hovering, since every card of a
run without a model says it.

### 7. The rubric checks it, and the large Overview grows by the reasons

`checkLayout` checks four more things: at least three flows with every step cited (the rubric's
`flowsAtLeast`); no decision of `writingRules` among those of why; no line of four or more Latin
words outside code and citations on a Japanese page; no line of configuration or call of a module
drawn without opening anything. The large project's Overview, which has no flows and no terms,
grows by the reasons of up to six decisions, from 19,802 characters to 20,228; the budget is
21,000.

## Measured

On the big-picture fixture with the decision records, the flows and the terms above, summarized
with the fake, in a browser, the binary of 6e9d504 (`main`) and this branch:

| Check                                       | main                    | this branch     |
| ------------------------------------------- | ----------------------- | --------------- |
| Flows shown, every step cited               | 0                       | 4 of 4          |
| Rules of writing among the decisions of why | 2 of 5 (ADR 0003, 0004) | 0 of 6          |
| Lines in English on the Japanese page       | 22                      | 0               |
| Lines of configuration and calls drawn      | 61                      | 0               |
| Characters of the page; height              | 27,556; 20,413 px       | 8,263; 8,909 px |
| Questions answered in the first 2,500 chars | 4 of 4                  | 4 of 4          |

The index holds 9 of 9 flows of the truth with their steps in order, 10 of 10 terms and 8 of 8
decisions (`internal/integration/guide_fixture_test.go`). Without a model, the same four checks
pass and 4 of 4 questions are answered.

## Open to revisit

1. **The words of upkeep are a list.** A decision about the service that says 文書 (契約の文書を
   送る) is taken for upkeep; one about writing that says none of the words stays in なぜ.
2. **A flow is where a heading or a diagram says one.** A flow written as prose (システム構成の
   全体構成) is not one, and a 手順 of deployment is a flow like any other; the Overview shows the
   longest and most connected first.
3. **The components a flow passes are names matched.** A component a step calls otherwise
   (Application Insights for `monitoring`) is not named.
4. **The Japanese of the command line is held to the Go code by a piece of it.** A sentence
   changed on the Go side and not in the explorer fails the test only when the piece changes.
