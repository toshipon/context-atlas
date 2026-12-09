---
id: adr-0102
date: 2026-11-30
---

# ADR 0102: Search reads the words of the texts behind the evidence, kept as hashes

- Status: proposed. The owner asked for it after merging ADR 0098, whose record left two things
  open, and decided what an agent may find by the words (decision 2); the rest is not reviewed.
  It flags for the owner one reading of a core principle:
  what the index keeps holds no text of a document beyond what a record quotes (AGENTS.md). The
  words of the texts are kept as hashes next to the index, never in it, and no text can be read
  back from them. It changes ADR 0074 (what search reads) and ADR 0098 (the panel of `atlas
serve`).
- Date: 2026-11-30. Amended on 2026-12-03: the tool `impact` of the server reads no file of a
  source that lacks `agentAccess` either (see the end of Consequences).
- Changes: ADR 0074, 0098.

## Context

Search reads what the records say: IDs, names, configuration paths, descriptions and the
statements of claims. On the synthetic AWS fixture `atlas search 障害` found nothing, though
ADR 0005 says "Failover is automatic.", and `atlas search リリース` did not find the risks, which
are "reviewed at each release". Neither line is a record. ADR 0098 added the words to the
vocabulary; what was missing was the text.

The answers of `atlas serve` carried `offSubject` and `suggestions.writeIn` (ADR 0098), and the
panel of questions did not draw them.

## Decisions

### 1. The words of the texts, as hashes, by content hash

When `atlas index` has written an index, it reads the text each piece of evidence points to, in
documents of prose (Markdown, `.txt`, `.rst`, `.adoc`), and keeps the words search would read in
it (`query.tokenize`), each as the first 48 bits of its SHA-256, in `.atlas/atlas-words.json`,
by the content hash of the text. Detected secrets are redacted before the words are read.
Files of code and of configuration are left out: what they set is stated by a record or withheld
(ADR 0015, 0017, 0095), and a value kept as the hash of a word could be guessed back. A source
that needs the network is not asked again, and a text that changed since it was indexed is not
read. A text is known by its hash, so an update keeps the words of every text the last run read
and reads only the new ones: it writes what a full rebuild writes
(`TestAnUpdateWritesTheWordsAFullRebuildWrites`). A project with no text of prose keeps no file.

### 2. What search asks of them

The text is a seventh field of a search, `text`, weighed 1 (a claim 1.5, a description 2), and
it is asked only:

- for a term written as a word: a word of letters, a phrase of the vocabulary, or a whole stretch
  of a script written without spaces. The pairs of characters a longer Japanese stretch is cut
  into are found in the text of nearly every document;
- for the words of a term that no record says (the term, the words that answer it in the
  vocabulary, its stems). 障害 is asked of the text as failover, and リリース as release, not as
  deployment, which a record says.

A term found in the text alone counts as half an answer when a hit is weighed for answering
every term, and as rare as the entities its text and its records are found in. Without the
file, search is what it was. The command line, `atlas ask` and the seeds of `atlas context` read
the whole file. The explorer does not: its search stands on its data document, which holds no
text (ADR 0006).

A tool of `atlas mcp` (`search`, `context`) reads only the words of the texts of sources that
let an agent read their text (`agentAccess`, ADR 0007). Finding a record by a word of a text
tells whoever asked that the text holds the word, which is a part of the text; an agent is not
given that of a text it may not read. A person at the command line is. The owner decided so
after this record was first proposed (it had both read every word, and flagged the question).

This is the one place a tool returns something else than its command prints with `--json`: for a
source without `agentAccess`, a search or a context of the command can find what the tool does
not, by the text alone. For every other source, and for everything else, they are the same.
`TestEveryToolReturnsWhatItsCommandPrints` compares them with no words of the texts, and
`TestAToolReadsOnlyTheWordsOfTextsAnAgentMayRead` holds the exception: without `agentAccess`
the tool does not find ADR 0005 of the AWS fixture by failover and the command does; with it,
both do, and the tool is what the command prints.

### 3. The panel says what ask says

When an answer is not shown because nothing it cites names what the question names, the panel
of `atlas serve` says which names, and for a question of why it says where the reason would be
written, in the words of the Deep Dive, in place of the general advice.

## Measured

On the index `atlas index` builds from each fixture (`TestTheWordsOfTheTextsKeepTheCuratedQueries`):
the curated queries of the AWS, research, code, Japanese, Azure, AWS Terraform and CloudFormation
fixtures find their entity in the top five and first as often with the words as without
(AWS 19 / 17, Japanese 19 / 16, Azure 20 / 17, AWS Terraform 20 / 13, CloudFormation 19 / 14,
code 15 / 13), and every measure of the fixtures holds as it was.

Size and time, one run each, `CGO_ENABLED=0 -trimpath` builds of `main` (`67beab2`) and of this
change, on this machine while other work ran:

| project                                     | index   | words file    | `index --full` | `index`, nothing changed |
| ------------------------------------------- | ------- | ------------- | -------------- | ------------------------ |
| AWS fixture                                 | 111 KB  | 12 KB         | 0.05 s, 0.05 s | 0.38 s, 0.26 s           |
| large synthetic project (`largeproject`, 1) | 5.6 MB  | 22 KB         | 0.34 s, 0.34 s | 0.59 s, 0.60 s           |
| this repository                             | 21.0 MB | 3.4 MB (16 %) | 6.92 s, 9.51 s | 2.28 s, 2.08 s           |

The time of a full rebuild of this repository grows by 2.6 s: 4,361 distinct texts of prose
(344,871 hashed words) are read again, each through its adapter. An update reads only the texts that are
new. `atlas search` of four queries, five times each (median, ms): AWS 17 and 17, the large
project 118 and 117, this repository 435 and 452. With the same build and the words file taken
away, this repository's median is 425 against 429: the file costs about 4 ms. What limits a
search is reading the index of 21 MB, not the words.

## Consequences

- `atlas search 障害` on the AWS fixture finds ADR 0005 first, by failover in the text of its
  consequences, and `リリース` finds `docs/risks.md`.
- A search can now find a document by a word its records do not say. The word it was found by is
  the query's (`why.word`), as no word of the text is known.
- The recorded outputs of the command line change where a search, a context or an answer finds
  what a text says; they are recorded again.
- Amended on 2026-12-03. The impact of a constant names the lines of its file that name it (ADR
  0182), which it finds by reading the file again; the tool `impact` of the server read that file
  whatever its source, so it read the words of a source that lacks `agentAccess`. It now reads the
  file only of a source that gives it, through the same reader the tests of a context are read by
  (`readableText`): otherwise it names no line (`usedAt` is absent) and still says that the uses of
  the constant are not analysed (`usage_not_analysed`). The command line reads the file as before.
  The other tools were looked at: `search` reads the words of `agentAccess` sources only
  (`wordsForAgents`), `context` quotes and matches tests of those sources only, and `inspect`,
  `quiz_material` and `features` read the index alone. `TestTheImpactOfTheServerReadsNoFileWithoutAgentAccess`
  holds it.
