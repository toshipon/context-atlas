---
id: adr-0019
date: 2026-11-27
---

# ADR 0019: Japanese

- Status: proposed. Sections 1 to 5 are implemented.
  The owner asked for it ("日本語も対応して"); the words chosen are for the owner to rule on.
- Date: 2026-11-27
- Builds on: ADR 0009 (the explorer), ADR 0012 (learning), ADR 0015 (search over text written
  without spaces).

## Context

The owner and the projects Context Atlas is meant for work in Japanese: decision records,
requirements, wiki pages, comments in Terraform and work items are written in it. Search
already reads Japanese (ADR 0015). Everything Context Atlas says in its own voice was English,
and the explorer had no way to say anything else.

No core principle changes. The index format and the data document of the explorer
(`docs/explorer-contract.md`) do not change.

## Decisions

### 1. The explorer speaks English and Japanese

Every word a view says in its own voice is in one catalogue, `packages/explorer/src/i18n/`:
`en.ts` holds the English words, and its type is the shape that `ja.ts` must have, which the
compiler checks. A message that counts or names something is a function, so that each language
orders the sentence its own way. A view takes its words from the lookup it is given
(`lookup.words`, with `lookup.language`); none writes a sentence of its own. What comes from a
source (names, descriptions, statements, IDs, paths, types) is shown as it was written and is
never translated: a translation would be a statement no evidence backs.

The language of a page is chosen in this order: the address (`?lang=ja`, not kept), the
viewer's choice with the switch in the bar (kept in the browser's storage under
`context-atlas:language`, read and written inside `try`), the first of the browser's languages
the explorer speaks, English. The storage is the same for every explorer file: the choice is
the viewer's, not a project's. It holds two letters, and a browser that refuses storage keeps
the choice for as long as the page is open.

The words of the six statuses in Japanese are 確定した事実, 確定した決定, 提案, 推測, 矛盾 and
不明. None is part of another; the two confirmed statuses share their first word, as they share
their colour, and differ in the noun. The shape, the line and the colour of a mark do not
change with the language (`docs/design.md`), so a status is still told without its word.

Every data attribute, link and class is the same in both languages, so what a test, a script
or the style sheet reads does not depend on the language. The one word the style sheet writes
itself (before the evidence of an entity) has a Japanese form under `:lang(ja)`.

Japanese is set with the system's Japanese faces first, a line height of 1.75, strict line
breaking, and headings that break between phrases (`docs/design.md`, Typography). No font is
loaded: the content security policy of ADR 0009 is unchanged.

How it is held:

- `packages/explorer/test/i18n.test.ts` renders every page of every fixture in Japanese, every
  question and the answer to each of the first six, and fails on a Latin word that is neither in
  the data document nor one of a short list of names (Context Atlas, Deep Dive, Context Bridge,
  ID, the names of the limits, English on the switch). It also holds the two catalogues to the
  same shape, the order of the choice of language, and the data attributes to being equal.
- `packages/explorer/test/design.test.ts` holds the six Japanese words of the statuses.
- `tests/e2e/visual.e2e.ts` draws every screen in both languages, both schemes and both widths,
  and at 320 px, and measures contrast and that nothing scrolls sideways; it presses the switch,
  reloads, and opens the page with `?lang=en` and with storage refused.

### 2. What the command line wrote in its own voice is said in Japanese by a table

The data document carries sentences the command line writes in its own voice: the rules for
answering from a context, and the fixed sentences of a question (what it asks, what it asks a
learner to be able to do, why its answer is the answer, the names of what it gives, and the two
options of true or false). They stay English in the document, which does not change. The
explorer says them in Japanese with a table keyed by the English sentence
(`packages/explorer/src/i18n/sentences.ts`), and shows a sentence it does not have as it came.
Only those places are looked up: a name, a description, the statement of a record or an option
of a question of choice is from a source and is never translated, even when it reads like a
sentence of the table.

The command line has the same sentences of questions for itself (`internal/learning/japanese.go`).
`internal/learning/japanese_test.go` reads `questions.go` and fails on a sentence it writes that
has no Japanese; `tests/integration/japanese-sentences.test.ts` holds the explorer's table to the
command line's and to the rules for answering in `internal/query/context.go`.

The Context Bridge prompt is written in the language of the page: its headings, its account of
the data, the rules for answering, the gaps and cut-offs and how to get more. The data block is
the same bytes in both languages, and the question stands as it was typed. Commands, options and
the names of fields stay as they are typed. `packages/explorer/test/golden/` holds the Japanese
prompt of the AWS fixture next to the English one.

### 3. Search reads full-width letters and half-width kana in their usual forms

Japanese text mixes widths: `ＲＤＳ` and `RDS`, `ﾊﾞｯｸｱｯﾌﾟ` and `バックアップ`, a full-width space
between words. Before a text is split into words (ADR 0015), search folds full-width ASCII and
the ideographic space to ASCII and half-width katakana to full width, with a following sound mark
composed into the kana before it (`jstext.FoldWidth`; `foldWidth` in the explorer, which must
rank the same). On those characters the fold is what `normalize('NFKC')` gives; it changes no
other character. Hiragana and katakana are not taken for each other, and `①` stays `①`: NFKC
would make it `1`, which is not what a reader who searches for `1` means.

Only the words of search are folded. The index keeps every text as it was written, and nothing
an extractor records changes.

The Go side cannot ask Node, so `tests/integration/width-conformance.test.ts` writes what Node
gives for every character the fold changes, and for each half-width sound mark after every kana,
into `internal/jstext/testdata/width-nfkc.json`; both folds are held to it.

### 4. Decision records and requirements written in Japanese

The extractor of decision records reads a Japanese record as it reads an English one, into the
same three claims (status, decision, context) and with the same rules of standing. Nothing new
is recorded and nothing is upgraded:

- **Where**: a directory named 意思決定, 意思決定記録, 決定記録 or 設計判断 holds decision
  records, as `adr/` does; in a library, a collection or a label of those names (or
  アーキテクチャ決定記録) does, and a title numbered `ＡＤＲ－００７` is read as `ADR-007`.
- **Status**: `ステータス：` or `状態：` in the header, or a section of either name. The
  status is the first word, matched whole: 承認, 承認済み, 採用, 採択, 決定, 確定, 実装済み,
  完了, 廃止, 非推奨, 置き換え and their forms are adopted, as accepted, superseded and
  deprecated are; 提案, 提案中, 草案, ドラフト, 下書き, 検討中, 保留, 却下, 不採用, 取り下げ and
  撤回 are not, as proposed and rejected are not. Any other word, 承認待ち, 未承認, 未決定 and
  議論中 among them, says nothing, and the record stays an inference.
- **Sections**: 決定, 決定事項, 決定内容, 結論 and 意思決定 are the decision, matched whole, so
  決定の結果 is not; 背景, 経緯, コンテキスト, 動機, 課題, 問題, 理由 and 根拠 are the context,
  at the start of a name or at its end (背景と課題, 決定の背景). 結果 and 代替案 are neither, as
  Consequences and Alternatives are neither. A record without a context section gets the same
  `unknown` claim whatever language it is in: a reason is never taken from consequences or
  alternatives.
- **Numbers and widths**: before a section is named, full-width letters, digits and brackets are
  folded, and a number in front is taken off: `2.`, `2)`, `(2)`, `第2章`, `②`, `二、`. A
  translation in brackets after the name is taken off too (`背景（Context）`). This holds for
  English sections as well: `## 2. Decision` was not read before and is now.
- **The header**: a line such as `日付：2026年2月10日` or `決定者：基盤チーム` is metadata, as
  `Date:` is, and is not the description of a record without a decision section.

Requirements: a document whose name says 要件 or 仕様, or whose first title says requirements,
specification, 要件 or 仕様, takes a keyed heading of any prefix (`### AV-002 復旧時間`), as one
named `requirements.md` does. A key may be written in full-width letters and digits
(`ＲＥＱ－００１`), and is recorded in ASCII (`requirement:REQ-001`); the name keeps the heading
as it was written.

A sentence ends at a Japanese full stop, question mark or exclamation mark wherever it stands
(`pipeline.FirstSentence`), so the description of a requirement is its first sentence in
Japanese too. That changes what the Markdown reader returns for 9 of the 700 recorded inputs:
only a text with one of those marks can read differently. Their digests were recorded again
(`-accept-vectors`).

The words of the claims the extractor writes in its own voice ("Recorded status: 承認済み.",
"Context: …") stay English: they are part of a record's statement, which the index format fixes.

### 5. The command line speaks Japanese when it is asked to

`atlas` writes its text in Japanese with `--lang ja`, or when the locale names Japanese: the
first of `LC_ALL`, `LC_MESSAGES` and `LANG` that is set, read once when the program starts
(`IO.Locale`). `--lang en` asks for English whatever the locale says, and any other value of
`--lang` is a usage error. The locale is not read through `IO.Getenv`: a command that was not
allowed the network reads nothing of the environment, as before (ADR 0013).

Japanese is said at the one place where text leaves a command, line by line
(`internal/cli/japanese.go`). A line with one of the fixed shapes of the command line is written
in Japanese; every other line is written as it is. What a rule captures (a path, a count, an
ID, a name, a question as typed) is kept verbatim, so a Japanese line never says more than the
English one. Three things are never touched:

- what `--json` prints and what `atlas mcp` writes: their keys and values stay English, so a
  script or an agent reads the same document in any locale;
- the lines of a data block, whatever they hold;
- the statements of records, the names of entities and the words of the index's vocabulary
  (`confirmed_fact`, `unknown`, `part_of`), which are what `--json` and the explorer name too.

A question of `atlas quiz` is said with the sentences of section 2 (`learning.InJapanese`); what
it gives and its options are from sources and stay as they are.

How it is held: `internal/cli/japanese_test.go` replays every one of the 1,819 recorded
invocations of `testdata/parity/cli` in a Japanese locale. The exit codes, the indexes and the
files written are the same as in English; what 1,286 invocations print as JSON is the same
bytes; text has the same number of lines, and every line of a data block is the same. Of the
4,144 other lines of text, 1,593 are said in Japanese. The test pins both numbers and logs the
shapes it left in English. What is left is mostly records (an ID, a status and a statement),
the names of runtimes and domains in `atlas doctor`, and the messages of schema validation (✖
…), which are not translated.

Adding `--lang` adds a line to the help, and four recorded outputs of `--help` were recorded
again with it.

What is not translated: the statements the extractors write in their own voice, the messages of
schema validation, and the answering rules in what `atlas context` prints as text (they are in
its JSON).

## For the owner to rule on

- The Japanese words, above all of the statuses and of "gap" (ギャップ).
- Whether the explorer should translate the fixed sentences of the extractors (for example
  "Recorded status:"), which are part of a record's statement.
