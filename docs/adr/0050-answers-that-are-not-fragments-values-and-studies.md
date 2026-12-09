---
id: adr-0050
date: 2026-11-28
---

# ADR 0050: Answers that are not fragments, the lines that set a value, and studies told apart

- Status: proposed. The owner tried `atlas ask` and `atlas serve` (ADR 0048) on a real project and
  asked for these three changes.
- Date: 2026-11-28
- Builds on: ADR 0015 (variable files), ADR 0027 and 0029 (the check), ADR 0048 (asking a
  question).

## Context

Of five questions on a real project, three were answered right, with the right sources. Two showed
three weaknesses:

1. **Fragments.** Asked what a role cannot do, the model listed it in sentences, and the check
   dropped the three that held the list. Two sentences that began "…も、…のため不可を推奨" were
   left: the supplement without what it supplements.
2. **Values not gathered.** Asked the CPU and the memory of a service in production, the answer
   cited the declarations of the variables and a comment, and said the values were not in the
   excerpts. They were in the files of each environment. Retrieval took the evidence of the
   entities of the walk; a value is three steps away from its declaration (the argument of a
   call, the variable of the environment, the line of its variable file), and the line that sets
   it is the evidence of a claim, not of an entity.
3. **A study read as the specification.** The answer of 1 rested on what a document in a folder
   of preliminary studies recommended, and said it as what the system does.

## Decisions

### 1. An answer that lost a sentence is written again once, and otherwise says it is partial

Every sentence is asked to make sense on its own: no "also", "too" or も, nothing that refers back
to another sentence. When the check drops a sentence, the model is shown each dropped sentence and
why (its quote is not in the lines it cites, a term is not, it cites an excerpt it was not given,
…) and asked to write the whole answer again, once. The answer that keeps more sentences is shown
(the second on a tie with fewer dropped). When a sentence is still dropped, the answer says that
only part of it could be checked (`partial`, on the command line and in the panel). An answer of
which nothing passes stays "no record answers this".

A second request costs a second prompt; it is asked only when a sentence was dropped. The fake
of `--provider fake` plants sentences the check drops, so its every answer is written again and is
partial; the tests count two requests a question.

### 2. The lines that set a value come first

For every setting (an entity of the type `configuration`) the walk reaches, retrieval follows what
it refers to and depends on (`references`, `depends_on`), at most four steps, through settings
only, and takes the evidence of the confirmed claims of each: `cpu is 0.5.`, `ledger_api_cpu is 2
in env/prod/terraform.tfvars.`, `var.memory defaults to 1.` These are the lines of a value, a
default, a local, a variable file. At most 12 such lines are sent, before the other excerpts and
besides their 12. A value in a variable file is there only for a source that says `"tfvars":
true` (ADR 0015); retrieval reads nothing an index did not.

### 3. What a document is: a study, a requirement, a design, operations

`agent.DocumentKind` reads what a document is from its folders, its name and the headings of the
excerpt, by a table of words, the first that matches winning: `research` (事前調査, 調査, 検討,
research, investigation, survey, spike, PoC), `requirement` (要件, 要求, 仕様, requirements,
spec), `operation` (運用, 手順, 保守, runbook, operations) and `design` (設計, アーキテクチャ,
design, architecture, ADR, decision). A study inside a folder of designs is a study. A document
nothing names has no kind.

- The model is given the kind of each excerpt, told that a study was made before a decision and
  that what it recommends may not have been decided, to prefer a requirement or a design, and to
  say "the study recommends" of what rests on a study.
- Retrieval puts the evidence of a study after the rest.
- Each citation of an answer carries its kind: `[research]` on the command line (`[事前調査]` in
  Japanese), a chip in the panel whose title says what a study is.

The kind is a reading of names, like the features of ADR 0029; it is shown as such and decides
nothing but an order.

## What was measured

No model was called; the tests use fakes that answer in turns.

| What                                                                               | Result                                                                                     |
| ---------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| A list whose body is dropped, written again with the body correct                  | the second answer, 3 sentences, not partial                                                |
| An answer that loses a sentence twice                                              | the better one, `partial`                                                                  |
| An answer every sentence of which passes                                           | asked once                                                                                 |
| "本番の vCPU と GiB はいくつ？" on an invented project (before: declarations only) | both lines of the variable file of prod and both arguments of dev, before the declarations |
| A requirement and a study of the same heading                                      | the requirement first, each citation with its kind                                         |

## Open to revisit

1. **A rewrite can still drop.** The second answer is checked as the first; a model that cannot
   quote its lines loses the same sentences, and the answer says it is partial.
2. **The table of kinds reads names.** A study in a folder named for its subject has no kind; a
   folder named "仕様検討" is a study by the first match. A configuration could add words, as
   `featureRules` does, when a project needs it.
3. **Values reach only what the index reads.** A value set outside the source, or in a variable
   file of a source that does not read them, is not found; the answer then says the excerpts do
   not hold it.
