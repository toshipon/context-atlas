---
id: adr-0090
date: 2026-11-29
---

# ADR 0090: Learning asks the map first, with short options and no name that gives an answer away

- Status: proposed. The owner asked for it after reading the first twenty questions of ADR 0086
  ("方針の 2（上位の地図から作る）がまだ満たされていません"), and has not reviewed this record. It changes
  ADR 0086 (what is asked, the order, the gate). No core principle of `docs/architecture.md` changes.
- Date: 2026-11-29
- Changes: ADR 0086.
- Changed by: ADR 0153 (educational ranking: topic diversity, `connection` before `change-reaches`,
  richer importance).

## Context

On this repository, fifteen of the first twenty questions of ADR 0086 asked why an ADR decided what
it decided, and their options were long paragraphs of English. None asked what the tool is for,
what its commands do, what a package is for or how a process goes. On the Azure fixture, comments
were asked whose answer shared a word with the name of the resource ("Key Vault" next to
`role_assignment.vault_reader`).

## Decisions

### 1. The map, from records a newcomer reads first

Each of these is what a document of the project says, recorded as a confirmed record:

| template       | level         | asks                                                                    | from                                                                     |
| -------------- | ------------- | ----------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| `command-does` | recognition   | What does this command or feature do? (options: what the others do)     | a `capability` and its description, as the README says                   |
| `part-role`    | recognition   | What is this part for? (options: what other parts say they are for)     | a claim "Its README says: …" or "Its package comment says: …" (ADR 0065) |
| `role-part`    | relationships | Which part does this? (options: other parts that say what they are for) | the same claim; each part is asked one way, which its ID decides         |
| `flow-step`    | relationships | In this flow, which step comes right after this one?                    | a `guide:flow` and its steps, in the order of their lines (ADR 0037)     |
| `term-meaning` | recognition   | What does this word mean in this project? (options: other definitions)  | a `guide:term` and its definition (ADR 0037)                             |

A description that more than one feature has ("A command of atlas, as the README shows it.") tells
nothing apart and is not asked or offered; a feature named by a sentence is not offered next to a
command. Steps that differ only by their numbers ("scenario 6", "scenario 7") are counted, not
understood, and are not asked. A flow and its terms are recorded only for a source that asks for
sections (`"sections": true`); without them a project's map is its commands and its parts.

### 2. The order

New questions take turns by template in one order (`AskOrder`, and `ASK_ORDER` in the explorer):
`command-does`, `part-role`, `flow-step`, `term-meaning`, `role-part`, then `decision-context`,
`decision-why`, `comment-reason`, `conflict-subject`, `proposal-change`, then `connection` and
`change-reaches` (interactions before impact; ADR 0153). One of each, then a second of each: with
three or more templates no one is more than a third of a session, and the map comes first. The
tiers of ADR 0064 are gone; the set to start with is the first ten. Within a template, when
importance ties, topics take turns so a session is not all about one flow or one part (ADR 0153).

### 3. Short options

An option of text, and the decision a question shows, is its first sentence without the marks of
Markdown (a list number, emphasis), cut at a word past 140 characters. The text of a source is not
translated: on a Japanese page an English project's options stay English (AGENTS.md: what a source
says is never translated). An explanation a model wrote is not used for an option: it is generated
text, never evidence (ADR 0034).

### 4. No name that gives an answer away

A question is not asked when the right answer alone holds a rare word of the name shown first,
whether the options are entities or text: among parts, a word at most a fifth of the names of the
answer's kind hold; next to text, a word at most half the names of the shown thing's kind hold. "What
does `atlas index` do?" (the answer says "atlas-index"), "Which package is the server of atlas
serve?" and a comment that alone says "Key Vault" next to `vault_reader` are not asked.

### 5. Structure from what others depend on

`connection` is asked only from a part others depend on: a test or a tool that nothing depends on
is not what a newcomer meets first. `change-reaches` asks only for a part within two steps through
which a change goes on further (one of what depends on it is depended on in turn), two steps away
before one: a part nothing depends on (a test, an entry point) and a part only such parts depend on
(a helper of tests) are not its answer.

A question of `part-role` or `role-part` weighs more the more records lead to the part (the files
that import it, the documents and features that cite it, at most 20 more): the parts most used are
asked first, a helper few use, as one of mathematics, after them.

### 6. Not yet

What the project is for and who uses it is asked when the map has something to compare it with:
the purpose of a part (`role-part`, as "the documents of the service" in a workspace) and the words
for its people (`term-meaning`, "個人投資家", "運用担当者"). A project with one description has no
wrong answer by the records to offer next to it. The containers of C4 (`internal/components`) and
the differences between environments need what `internal/query` works out, which
`internal/learning` does not get; they are left for a later record.

## Measured

`docs/measurements/learning-0090.md` lists the first twenty questions of this repository and of the
big-picture fixture, graded by hand: on this repository 11 of 20 ask about the map (none before)
and 17 of 20 are worth asking; on the big-picture fixture 11 of 20 and 17 of 20. No template is more
than 4 of 20 on either. Questions whose answer alone shares a word with the name shown: 0 on both
(12 on this repository and 2 on the big-picture fixture before).
