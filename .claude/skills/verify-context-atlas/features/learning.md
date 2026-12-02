# Learning

Questions about the project written by fixed rules from confirmed records with readable
evidence, at four levels (recognition, relationships, rationale, impact), multiple choice and
true/false; answers kept in a file of the learner's own, with spaced repetition, the gaps of the
learner, and a question asked again when the evidence it rests on changed.

## Sub-features

- `quiz-list`: `atlas quiz` lists questions without answers.
- `quiz-answer`: `atlas quiz answer <id> <option>` grades and shows the records and evidence.
- `quiz-progress`: mastered / learning / missed / changed / new per level, and what is not asked as fact.
- `quiz-stale`: after a change to its evidence a question is `changed` and asked first.
- `learn-mode`: the same in the explorer (`nav[aria-label="Modes"] [data-mode="learn"]`).

## How to get to it (user POV)

- `atlas quiz`, `atlas quiz answer`, `atlas quiz progress`, `atlas quiz run` (interactive).
- The Learning mode of the explorer.

## Driving it with scripts/

Preconditions:

- A fresh AWS copy (`journey-aws.sh` makes one).

- **CLI.** `journey-aws.sh` answers the question about `config:infra/var.backup_retention_days`, changes the variable, updates, and writes `aws-quiz-after.json`; the transcript shows `questions whose evidence changed since they were answered: {'changed': ['q:...'], ...}` and that question first with reason `changed`.
- **Browser.** `explorer.mjs file` step "Learning": 0 records shown before the answer; after it, every record has a status and a locator.

## Gotchas

- `quiz answer` takes the option ID (`a`-`d`, `true`/`false`), not a number.
- `atlas quiz run` is interactive; drive it in a PTY or not at all.
- Free text with a rubric, scenarios and architecture exercises do not exist (ADR 0012).
