---
id: adr-0051
date: 2026-11-28
---

# ADR 0051: A value that passes the check, an answer of which nothing passed, and prose

- Status: proposed. The owner ran the five questions again with `claude -p` after ADR 0050 and
  asked for these changes. **A change to the check** (decision 1) applies to every explanation
  too (ADR 0027, 0029); it is flagged for the owner.
- Date: 2026-11-28
- Builds on: ADR 0027 and 0029 (the check), ADR 0048 and 0050 (asking a question).

## Context

1. **A question of values went back to "no record".** Asked the CPU and the memory of a service in
   production, the model wrote six sentences and the check dropped all six. The values are in the
   default of an object variable of the production root, dozens of lines after its type
   (`cpu    = 0.5`, `memory = "1Gi"`). Retrieval sends those lines: the index states each member of
   a default as a claim (`var.apps.ledger_api.cpu defaults to 0.5.`) on its own line, and ADR 0050
   follows them. An invented project of that shape reproduces the rest: Terraform is aligned with
   runs of spaces, a model quotes `cpu = 0.5`, and the quote is not, character for character, in
   the line. The answer then said that no record answers the question, which was not so: records
   were found and sent, and nothing written from them passed.
2. **Every sentence repeated its subject.** ADR 0050 asks each sentence to stand on its own, so
   that dropping one leaves no fragment. Read one after another, five sentences began with the same
   subject.

## Decisions

### 1. The check compares quotes and terms without their spaces, and a sentence is anchored by its numbers

- A quote, and a term in backticks, is looked for in the cited lines with every space taken out of
  both (after width folding and lower-casing, as before). `cpu = 0.5` is in `cpu    = 0.5`.
- A sentence whose quote is still not in its lines is not dropped for that alone when it writes a
  number, or an identifier that carries a mark of code (`_ . / :`, a letter beside a digit),
  outside its backticks: every such number and identifier must then be in the lines it cites, as
  the check always required. The quote is not kept with the citation. "本番の CPU は 0.5 です。"
  citing `cpu    = 0.5` passes; "本番の CPU は 2 です。" does not; a sentence with nothing but a
  wrong quote to vouch for it is dropped as before (`quote_not_in_cited_lines`). A word in capitals
  alone (`API`) does not anchor a sentence.

This loosens the check for explanations too. What it lets through is a sentence whose every
number and identifier is in the lines it cites; the lexical check was never more than that (ADR
0027, open point 1), and a citation is still a link to the lines.

### 2. Nothing passed is not "no record"

When excerpts were sent and no sentence written from them passed, even after the answer was
written again (ADR 0050), the answer is `unverified`: "no sentence of the answer could be checked:
N sentences were dropped". "No record answers this" stays for a question nothing matched or
nothing readable answered, when no model is asked. Neither shows a sentence that did not pass.

### 3. A reader is shown prose, the subject said once

Each sentence is still written whole and checked whole, and the conversation keeps it whole. A
reader is shown the sentences of an answer as one paragraph, and a subject a sentence repeats from
the sentence before is said once (`agent.ShownSentences`): a Japanese topic before は (and its
comma) is left out, an English subject before its verb becomes "It" or "They". Nothing else of a
sentence changes. The answer carries both: `text`, as checked, and `shown`, when it differs. The
command line and the panel show `shown`; the marks `[n]` follow each sentence as before.

## What was measured

No model was called.

| What                                                                                            | Before                                                | After                           |
| ----------------------------------------------------------------------------------------------- | ----------------------------------------------------- | ------------------------------- |
| "本番の ledger api の CPU とメモリは？", an object default aligned, a model quoting `cpu = 0.5` | the CPU sentence dropped (`quote_not_in_cited_lines`) | both sentences shown            |
| An answer of which nothing passed, excerpts sent                                                | "No record answers this question."                    | `unverified`, the count dropped |
| Five sentences of two subjects                                                                  | each subject five and two times                       | each said once                  |

## Open to revisit

1. **Folding reads a subject by its form.** A Japanese topic is what comes before the first は; a
   sentence that has none, or a different one, is shown as written. English is folded only for a
   subject that begins with "The", "This", "That", "These" or "Those".
2. **The anchor is lexical.** A sentence can write the right number and draw the wrong conclusion;
   it is an inference, with its lines a click away.
