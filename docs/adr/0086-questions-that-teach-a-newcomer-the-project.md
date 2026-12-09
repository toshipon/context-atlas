---
id: adr-0086
date: 2026-11-29
---

# ADR 0086: Questions that teach a newcomer the project, with an objective and a gate

- Status: proposed. The owner asked for it after reading a question of a real project in the
  explorer ("この問題なに、意味がわからなすぎるし、なんでこれを問うの？…問題がなんのために作られて、
  どういう価値が問題を解いたときに得られるのかを考え直してほしい"), and has not reviewed this record.
  It changes ADR 0012 (which templates there are, true or false), ADR 0024 (what a comment is asked
  for), ADR 0064 (the order) and ADR 0066 (the wrong answers of a proposal or a disagreement). The
  rule that no reason is asked about as a fact when no source states it is kept. No core principle
  of `docs/architecture.md` changes.
- Changed by: ADR 0090 (the map first, the order, short options, no name that gives an answer away);
  ADR 0153 (educational ranking of importance and topic diversity).
- Date: 2026-11-29
- Changes: ADR 0012, ADR 0024, ADR 0064, ADR 0066.

## Context

The owner met this question on the explorer of a real project (said here without its names):
level "rationale", multiple choice, difficulty 3 of 5. "What does the comment next to this in the
source say?" It showed one alert of the monitoring, a setting nobody new needs first. Of its four
options three were the separator lines of other files ("---------- Resource Group (…) ----------")
and one, the right one, a long comment that said why the alert counts days in JST: in UTC the run
at the start of a month falls outside the window and the alert fires when nothing is wrong.

What was wrong with it:

1. It asked for the words of a comment, not for what they mean.
2. The wrong answers were separator lines: nothing to think about, and the length gave it away.
3. Its subject was a leaf, not something a newcomer needs.
4. Nothing said what it was for. The right comment held a reason worth knowing; the question
   should have been "why does the alert count days in JST?".

The five people of the interviews of 2026-11-29 said the same of every fixture: the quiz asks for
identifiers. On the AWS fixture, the first twenty questions of `atlas quiz` (at da0f0bb) were six
of reasons, one of a proposal and thirteen of what a change reaches, whose options were files,
directories and documents; on the Azure fixture, eleven of the first twenty asked what a comment
says, one of the options of four of them a prompt injection; on the code fixture ten of the first
twenty asked what a file is `part_of`.

## Decisions

### 1. What a question is for

A question checks that someone who has just come to the project, or taken it over, can explain
its specification, its structure and the reasons of its decisions, and it finds what they have
not understood yet. Every question says, above its prompt, what a learner who can answer it can
do (`objective`, "学習目標"), and after the answer why that matters (`matters`, "なぜ大事か").
A template whose objective cannot be said is not written. Both are the generator's words, one
pair per template, in English and Japanese (`internal/learning/japanese.go`, the explorer's
catalogue).

### 2. What is asked, and what is no longer

| template           | level         | asks                                                                                                                       | rests on                                                                |
| ------------------ | ------------- | -------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| `decision-context` | rationale     | Why was this decided? (shown: what the record decided, and the setting it is about when a confirmed decision ties them)    | the context and the decision of the record, and that tie, all confirmed |
| `decision-why`     | rationale     | Why is this as it is? (a confirmed decision that says why in its own words, "because …", where no record states a context) | that decision                                                           |
| `comment-reason`   | rationale     | Why is this as it is, as the people who wrote it say in a comment next to it? (ADR 0024 standing)                          | the comment, an inference, asked as what it says                        |
| `conflict-subject` | rationale     | What do these sources disagree about? (ADR 0066)                                                                           | the conflict claim and its edge                                         |
| `proposal-change`  | impact        | If this proposal went through, what would change? (ADR 0066)                                                               | the proposal claim and its edge                                         |
| `change-reaches`   | impact        | If you change this, what else is reached?                                                                                  | the chain of confirmed relationships                                    |
| `connection`       | relationships | What does this part send to, run in, depend on or use?                                                                     | a confirmed relationship that is not containment or a citation          |

No longer written: `describe` and `claim-subject` (which entity a text belongs to),
`claim-true-false` and `edge-true-false` (whether a statement is recorded about an entity),
`edge-target` (where any edge leads, `part_of` included), `decision-statement` (which statement a
decision record makes: the title gives it away), `decision-reason` (which record gives the reason:
its options were the titles of records) and `comment-says` (which words a comment says).
True or false is not written any more: each of them asked whether a record exists, not what it
means. `KindTrueFalse` stays a kind a learner's file may name.

### 3. What a question is written from

From what a newcomer needs, not from any record: decisions and the reasons they give, settings a
decision is about, comments that give a reason, proposals and disagreements, and the parts of the
system and how they connect. A question is about something **important**
(`importance`, `internal/learning/gate.go`): a decision, a requirement, a risk, a constraint, a
setting a decision or a comment gives a reason for, or a part that confirmed relationships other
than containment and citation tie to others. A directory, a file of documentation, the project
itself, and a setting nothing says anything about are not asked about.

A question of what a change reaches asks for a part of the kind of the one that changes (a
resource of a resource, a module of a module, a file of a file): a module reached by a resource it
is made of says only where the resource is. It is asked for a part that others depend on in turn
before one nothing depends on, and one part is the answer of two such questions at most. Two
parts of one name, as a module in two environments, are one question.

### 4. The options

A wrong answer is of the kind of the right one: a reason among reasons (the contexts of other
decisions, the descriptions of requirements, risks and constraints, the reasons other comments
give), a part of the type of the right one among parts. A wrong answer is still wrong by the
records (ADR 0012, section 3): nothing tied by a record of any standing to what is asked, or to
what a decision is about, is offered. Two options never read the same, and a question whose right answer is the option named most like
what is shown (it alone shares a rare word of its name, or shares two more than any other option)
is not asked: its name gives it away. A text is not offered when it is a separator or a heading (a
run of four of `-`, `=`, `#`, `*`, `~`, `_` or `/`), when it is shorter than twelve characters, or
when it is far longer or shorter than the right answer (outside half to twice its length). A
comment is a reason when it says why, by a word of reasons in English or Japanese ("because", "so
that", "to avoid", "ため", "ので", "防ぐ", "だけ", …; `reasonWords` in `gate.go`): a separator, a
heading, a name or an instruction to an assistant is none.

### 5. The gate

`admissible` checks each question before it is kept: it has an objective and a reason it matters,
its subject is important, it has two wrong answers at least, every option of text passes
section 4, the entities offered are of one type, and the right answer is neither the only longest
nor the only shortest by more than the band of section 4. A question that fails is not written.
Each rule has a test that fails without it (`internal/learning/gate_test.go`).

### 6. The order

New questions are asked by tier as in ADR 0064 (reasons, then impact and the rest of rationale,
then relationships), and within a template the most important first: `importance` is part of a
question in the data document, and `packages/explorer/src/learning.ts` orders by it as
`internal/learning/progress.go` does. The set to start with is the first ten.

### 7. After the answer

The explorer says why it matters, the lines the answer rests on, and links to the Deep Dive of
what was asked about and to the pages of the wiki that rest on the same records.

### 8. Explanations a model wrote: considered, not done

A sentence of `atlas summarize` that passed `agent.VerifySentences` cites lines, and a question
could be written from it ("the architecture page says the API sits behind API Management; why?").
It is not done here: an explanation is generated text, which is never evidence (ADR 0034), and a
question resting on it would teach what a model said as if a source said it. A later ADR may ask
about the lines such a sentence cites, with its standing said as ADR 0024 does for a comment.

### 9. Environments: not yet

"Where do dev and prod differ, and why?" needs what the environments view works out
(`internal/query`, ADR 0025, ADR 0060), which `internal/learning` does not get. A comment that
says why one environment differs ("本番だけ…", "開発環境では…") is asked by `comment-reason`
meanwhile.

## Measured

`docs/measurements/learning-0086.md` lists the first twenty questions `atlas quiz` asks on the
indexes `atlas init` and `atlas index` build from the AWS, Azure, code and big-picture fixtures and
from this repository, each with its objective and what answering it lets a learner do, graded by
hand: 63 of 73 are worth asking (AWS 4 of 4, Azure 18 of 20, code 8 of 9, big-picture 17 of 20,
this repository 16 of 20). The ones graded weak are a data source or a test file as the answer, an
answer given a third time, and one reached through containment.

On the ground truth the M6 test reads, the AWS fixture gives one question (what ORD-57 would
change), the research fixture none and the code fixture eleven
(`internal/integration/learning_test.go`): a question needs two wrong answers of the kind of the
right one, and those indexes have few of a kind. The rationale of ADR 0003 is asked on the index
built from the files.

## Consequences

- `docs/explorer-contract.md` says `matters` and `importance`.
- `internal/integration/learning_test.go` counts what each fixture is asked again.
- AGENTS.md and ADR 0012's table of templates point here.
