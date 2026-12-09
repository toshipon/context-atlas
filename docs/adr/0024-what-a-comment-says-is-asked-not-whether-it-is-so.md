---
id: adr-0024
date: 2026-11-28
---

# ADR 0024: Learning asks what a comment says, never whether it is so

- Status: proposed. It is implemented; the owner has not reviewed it. It makes an exception to
  a rule of ADR 0012, which the owner asked for: "generate rationale questions from comment
  claims and decisions where evidence allows (still never treat inference as confirmed fact —
  phrase as 'the comment says…')".
- Changed by: ADR 0086 (which templates there are, what they are asked from, the order and the gate a question passes).
- Date: 2026-11-28
- Builds on: ADR 0012 (learning), ADR 0015 (comments of Terraform), ADR 0017 (comments of
  CloudFormation), ADR 0019 (questions in Japanese).

## Context

On the index of a real Terraform project, Learning wrote no question at the level of
rationale. The reasons in such a project are in comments ("監査要件により本番のログは 1 年間保持
する (WI #4310)。"), which the extractors record as claims of status `inference`: someone wrote
them, and no source confirms them. ADR 0012 lets no question rest on an inference, so a
project whose reasons are in comments had none to learn. The owner also found the sentences of
the questions hard to read.

## Decisions

### 1. A question about what a comment says

A claim is the report of a comment when an extractor wrote it, its status is `inference`, and
it reads "A comment on <name> says: <text>" (the words of `internal/terraform` and
`internal/cloudformation`). A comment whose text is withheld ("is not repeated here") is not
one. Such a claim is asked about, as the template `comment-says` at the level `rationale`,
when its one subject is a usable entity and every piece of its evidence can be read now.

The question shows the entity and asks which text the comment next to it says. The options are
the text of this comment and the texts of comments next to other entities; no text that a
comment next to this entity says is offered as wrong. The explanation says that the source
holds this comment where the evidence points, that a comment is what someone wrote, that the
index records it as an inference and not as a confirmed fact, and that it may be out of date.

What is checked is the text of the comment, which the evidence holds: the question rests on the
comment alone (`recordIds`), its fingerprint changes with the text behind the evidence, and it
is withdrawn when the evidence can no longer be read, as every question is. Nothing in it says
that what the comment says is right. The counts of what is not asked say "not asked about as a
fact", and the comment is still counted there.

`internal/learning/questions_test.go` holds the rule: a question about a comment rests on that
comment alone, its options are texts without the words that name what they are on, a withheld
comment and one whose source cannot be read are not asked about, and every other question rests
on confirmed records as before.

### 2. The sentences of the questions, shorter

The prompts and explanations of every template were written again to ask one thing in plain
words ("Which entity is this statement about?", "Which entity does this relationship lead
to?") and to end with "The record and its evidence are listed below." Every sentence is whole,
never put together from parts, so that each has its Japanese sentence (`internal/learning/
japanese.go` and `packages/explorer/src/i18n/sentences.ts`, held to each other).

## What it comes to

| Project                      | Questions, before and after | At the level of rationale in the explorer file  |
| ---------------------------- | --------------------------- | ----------------------------------------------- |
| Azure fixture                | 929, 945                    | 2, 18 (16 about comments)                       |
| Large synthetic project      | 8,313 after                 | 75 of the 300 the file holds, 69 about comments |
| AWS, research, code fixtures | unchanged (no comments)     | 14, 5 and 1, as before                          |

## Open to revisit

- The words that mark a report of a comment are those of two extractors. A third that reports
  comments in other words writes no such question until it uses them; a field of the claim that
  says it reports a text would be sturdier, and would be a change of the index format.
- A wrong option is a comment next to another entity, which may read like a reason for this one
  too. Comments of one directory, or of one type of entity, would make better wrong answers.
