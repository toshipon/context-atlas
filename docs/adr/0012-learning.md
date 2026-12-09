---
id: adr-0012
date: 2026-11-27
---

# ADR 0012: Learning: questions from confirmed records, and a learner's progress

- Status: proposed. It is implemented, because phase 4 could not proceed without these
  decisions. The owner has not reviewed it; "Open to revisit" lists what most needs a ruling.
- Changed by: ADR 0086 (which templates there are, what they are asked from, the order and the gate a question passes).
- Date: 2026-11-27

## Context

Phase 4 is Learning: questions about a project at four levels, a learner's progress kept apart
from the index, spaced repetition, the gaps of a learner, and questions that stop being asked or
are asked again when their evidence changes. The specification's one hard rule is that
undocumented rationale is never quizzed as fact.

ADR 0000 (A3, C4) and ADR 0004 already decided the frame: questions are learning content and a
learner's answers are learner state, neither is part of the knowledge index, and the MVP is
multiple choice and true/false written from `confirmed_*` records.

No core principle changes. `internal/core` does not change. The index format does not change.
What changes outside this phase's own packages is listed in section 11.

## Decisions

### 1. Questions are written by rules, each time, and stored nowhere

`learning.Generate(index, graph, key)` writes every question an index gives. No model is called:
a question is a fixed sentence of this repository around text of a record. The same index and
the same key give the same questions, in the same order.

Nothing stores the questions. A stored question could go out of date against the index it was
written from; a question that is written again whenever it is asked cannot. So of the three
stores of ADR 0000 there are two files: the index, and the learner's file (section 7).

### 2. What a question may rest on

A record is **usable** when its status is `confirmed_fact` or `confirmed_decision` and enough of
its evidence can be read now (`ProvenanceOf`: `sufficient`). An edge is usable when both its ends
are usable entities too, and a claim when all its subjects are. A question rests only on usable
records, cites only evidence that is `available`, and names only usable entities, as what it is
about and as every option. Everything else is counted (`notAsked`) and left alone.

| Level         | Template             | Kind            | Written from                                                     | Asks                                                 |
| ------------- | -------------------- | --------------- | ---------------------------------------------------------------- | ---------------------------------------------------- |
| recognition   | `describe`           | multiple choice | an entity whose description does not name it                     | which entity is described this way                   |
| recognition   | `claim-subject`      | multiple choice | a `confirmed_fact` claim                                         | which entity the statement is recorded about         |
| recognition   | `claim-true-false`   | true/false      | a `confirmed_fact` claim                                         | whether the statement is recorded about the entity   |
| relationships | `edge-target`        | multiple choice | an edge                                                          | which entity the edge of this type leads to          |
| relationships | `edge-true-false`    | true/false      | an edge                                                          | whether the edge leads to the entity shown           |
| rationale     | `decision-statement` | multiple choice | a `confirmed_decision` claim                                     | which statement is the decision recorded             |
| rationale     | the three above      | both            | a `confirmed_decision` claim, or an edge of a type that says why | the same, at this level                              |
| impact        | `impact-dependent`   | multiple choice | an entity with a chain of usable edges leading to it             | which entity depends on it, directly or through more |

The edge types that say why are `decided_by`, `justified_by`, `satisfies` and `constrained_by`:
core vocabulary, no domain's. Impact follows edges as `atlas impact` does: what has an edge
that points at an entity depends on it. Where something is two steps away, that is what is
asked for.

An ordinary record is asked about one way, multiple choice or true/false, which the record's
ID decides. A recorded rationale is asked about both ways. Asking everything both ways doubled
the questions of the AWS fixture to 164 and asked each fact twice.

### 3. A wrong answer is wrong by the records, or it is not offered

The index is not the world. That it holds no edge from A to Z does not make "A depends on Z"
false; it may be that nobody looked. So:

- Every question asks what **the index holds, with evidence**, in those words. It does not ask
  what is so.
- An entity is offered as a wrong answer only when no record of **any** status says otherwise:
  not when an edge of the type leads to it in any standing, not when a record that is not
  usable ties it to the entity asked about, and for impact not when any chain of edges of any
  standing leads from it.
- **Nothing is said to be not so about an entity that has something recorded as `unknown`.** It
  is not offered as a wrong answer, it is not the entity of a false statement, and no multiple
  choice question is asked about its connections. This is the rule of ADR 0007 ("not analysed"
  is never shown as "nothing found") applied to answers.
- A statement is offered as wrong for an entity only when the index holds no claim with those
  words about it, in any standing.

So what is unknown, inferred, proposed or disputed is never the right answer and never a wrong
one. Tests remove each of these rules in turn and fail (`internal/learning`).

### 4. Rationale

A rationale question exists only where a source records the reason: a `confirmed_decision`
claim, or a confirmed edge of one of the four types. Where the reason is recorded as `unknown`,
nothing asks for it. Every question carries, as `caveats`, the records that say something is
unknown or disputed about its entities; they are shown after the answer, as what they are.
"The index does not say why" is not asked as a question either: M6 allows no question from an
`unknown` record.

### 5. Free text, scenarios and exercises are not written

Free text with a rubric has to be graded, and grading prose needs a model: a transmission
(ADR 0000, B1). Scenarios and architecture exercises need text that no record holds. They are
left to phase 6, behind the citation check that model-written text gets there. Multiple choice
and true/false are graded by comparing an ID.

### 6. Choosing without chance

Nothing is random. Which wrong answers are offered, the order of the options, and which of its
two statements a true/false question makes are decided by SHA-256 of the question's own key. A
question's ID is `q:<template>:<16 hex digits>` of the ID of the record it is written from, so
it stays the same for as long as the record does. `difficulty` (1 to 5) comes from the level,
from whether the wrong answers are of the right one's type, and from the distance for impact.
It is not calibrated against learners.

### 7. A learner's progress, and the file it is kept in

An answer is recorded with the option chosen, whether it was right, how sure the learner said
they were (`low`, `medium`, `high`), how long it took when that was measured, and the
fingerprint of the question as it was answered. At most 50 answers per question are kept.

**Spaced repetition** is a card box: a right answer moves a question one box up (of five) and
it is due again after 1, 3, 7, 14 or 30 days; a wrong answer moves it back and makes it due at
once; a right answer given with low confidence is not moved up. The roadmap listed scheduling
as post-MVP; the task for this phase asked for it, and it is 20 lines.

**Gaps** of a learner are listed by entity and level, the worst first: `misconception` (wrong,
with high confidence), `missed`, `changed`, `shaky` (right, with low confidence), `unseen`.
They are gaps of the learner. What the index does not know is not among them and is reported
separately, as a count of what was not asked.

The command line keeps this in `.atlas/atlas-learning.json` (in the home of the user since ADR 0097, decision 7, amended), next to the index and apart from
it: written whole, for its owner only, validated when read, and never replaced when it does not
load. It holds a random key and the answers, and nothing of the index. It is not read by
`atlas index`, not written into an explorer file, and `.atlas/` is not committed.

### 8. Invalidation is a comparison, not a step

Each question carries a **fingerprint**: a digest of what the question says of its records, of
the status of those records, and of the content hash of every piece of evidence it cites. A
learner's answers stand for the fingerprint they were given against. Where a learner stands
with a question is not stored; it follows from the answers and from the questions of the index
as it is now:

| State       | When                                                                                           | Effect                                 |
| ----------- | ---------------------------------------------------------------------------------------------- | -------------------------------------- |
| `changed`   | The bank holds the question with another fingerprint: a record or the text behind its evidence | Asked again first, and starts over     |
| `withdrawn` | The bank does not hold the question: a record is no longer confirmed, or evidence is not read  | Not asked; counted; returns if it does |
| others      | The fingerprint is the same                                                                    | `missed`, `learning` or `mastered`     |

- **A changed content hash invalidates. A new revision alone does not.** The Git adapter gives
  every file the commit of `HEAD` as its revision, so a rule on revisions would invalidate every
  answer at every commit. When the text behind the locator is the same, what was learned is
  still so. `sourceRevisions` on a question says which revision its evidence was captured at.
- **Evidence that is `stale` or `inaccessible` withdraws** the questions of a record that no
  longer has enough, and changes those of a record that still does.
- **There is nothing to call after an update of the index.** This is the interface for
  incremental update (phase 5): write `contentHash` and `availability` of evidence truthfully,
  and progress is invalidated the next time it is read, by `atlas quiz` or by a page. An update
  that wants to say what it is about to touch has `learning.Citing(progress, evidenceIDs)`
  (answered questions that rested on some evidence) and `learning.Stale(bank, progress)`.
- **The fingerprint is keyed.** It covers content hashes, and an explorer file holds no content
  hash because a hash of a short line can be guessed back to the line (ADR 0009). With the key
  mixed in, a fingerprint says nothing about the hashes to whoever does not have the key, and
  the key is in the learner's file only. The cost: `atlas explore` and `atlas export` read that
  file, and make it when there is none.
- The wrong answers offered are not part of the fingerprint. They change when unrelated
  records come and go; the question a learner answered is still the same question.

### 9. The command line

`atlas quiz` lists what to ask now, without answers. `atlas quiz answer <id> <option>` grades
one answer and prints the records it rests on with their status, where their evidence is, and
the caveats. `atlas quiz progress` is the review. `atlas quiz run` is a session at a terminal.
All but `run` print JSON. Output holds metadata and locators, no content hash and no path of the
machine, as every other command's does.

### 10. The explorer

- **The questions are in the data document**, written by the command line (`learning`, format
  still 1; a page written before ignores it, and a page given a document without it says that
  it has no questions). ADR 0009 put what needs the rules of the index on the writer's side;
  sections 2 and 3 are such rules. A file holds at most 300 questions and says how many there
  are in all.
- **What an answer comes to is worked out in the browser**, because a reader answers after the
  file is written: grading, the boxes, what to ask next, the gaps and what is stale are a second
  implementation of `internal/learning` in `packages/explorer/src/learning.ts`. That is the
  duplication ADR 0009 accepted for the walk and the ranking, kept one behaviour the same way:
  a test takes a learner through the same steps on both sides.
- **A question page is not a page of statements.** ADR 0009 (section 4) says everything a page
  says about the project is a record shown with its status. A question shows text of records
  without status, and a false statement on purpose. The page says so, shows no record, locator
  or link before the answer, and after it shows what the answer rests on through the same view
  as every other statement.
- **Progress in the browser is kept in the page's storage**, under a name derived from the key,
  and in memory when the browser refuses. It is not in the file and is sent nowhere; the page's
  policy allows no connection. A page opened from a file shares that storage with other pages
  opened from files, so what is written there holds no name or path of a source (IDs of
  questions are digests; the evidence IDs are left out), and what is read from there is
  validated and refused whole when it does not fit.
- The two places progress is kept, the learner's file and a browser, are not synchronized.
- **Learning is the second mode of the bar** (`Learn`), and its screens are built from the parts
  of `docs/design.md`. Right and wrong are said in words: they are not statuses of a record, and
  none of the five colours of a status is used for them.

### 11. Changes outside `internal/learning`

| Where                                           | Change                                                                                                                                           |
| ----------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| `internal/cli`: `IO`                            | `NewKey`: a key for a new learner's file, random by default; nil is allowed. `quiz run` reads its answers from `Stdin`, which `atlas mcp` added. |
| `internal/cli`: commands                        | `quiz` is added. `explore` and `export` read the learner's key and can now fail with `invalid_progress` and `save_failed`.                       |
| `internal/query`: `ExplorerDocumentOptions`     | `Learning`: a JSON value that the document carries as `learning`. `query` does not import `learning`.                                            |
| `internal/storage`                              | `LoadLearning`, `SaveLearning`; the write of a file in one step is a function shared with `SaveIndex`.                                           |
| `internal/tools/readpath`                       | Answers steps of learning, for the explorer's tests.                                                                                             |
| `internal/archtest`                             | `learning` is a pure package (`jstext`, `jsonx`, `schema`, `core`); `storage` may import it.                                                     |
| The data document (`docs/explorer-contract.md`) | The optional field `learning`.                                                                                                                   |
| `packages/explorer/src/vnode.ts`                | The attributes `checked` and `required` are allowed, for the options of a question.                                                              |
| `testdata/parity/cli`                           | The help text (4 invocations), and every explorer file with the byte count printed for it (ADR 0010, section 7).                                 |

## Measured

On the synthetic fixtures, with the numbers pinned in the tests named.

| #   | What was measured                                                                             | Result                                                                                                                                                                                                                                                                             | Test                                             |
| --- | --------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------ |
| M6  | Every question of the three ground-truth indexes                                              | 112, 19 and 78 questions. All 209 rest on confirmed records with sufficient evidence, name only such entities, and cite only evidence that hashes to the fixture's files. 0 from a record that is unknown, inferred, proposed or disputed: 10, 7 and 15 such records were left out | `internal/integration/learning_test.go`          |
| -   | The explorer against the command line: grading, scheduling, what is next, the gaps, staleness | The same answers to 437 steps over the three fixtures (371 answers), and through a project whose records change under a learner's answers                                                                                                                                          | `tests/integration/learning-conformance.test.ts` |
| -   | Learning pages of the three fixtures: 209 questions                                           | Before the answer: 666 options, and no record, locator, link or explanation. After it: 280 statements, each with status and locator; the 54 that are caveats are `unknown` or `conflict`                                                                                           | `packages/explorer/test/learn.test.ts`           |
| -   | In Chromium, on the AWS fixture                                                               | 2 interactions from the Overview to a first question; answers survive a reload; a changed hash is asked again first; the page requests 1 URL, its own file                                                                                                                         | `tests/e2e/learning.e2e.ts` (`pnpm e2e`)         |

M4 is not measured here. The agent integration was merged first and measures it with its own
curated questions of the AWS fixture (`internal/integration/evaluation_test.go`, ADR 0011). This
phase had written ten of its own and measured 24 of 24 wanted evidence records with them; the
second set and its test were dropped when the branches met, so that one criterion has one set of
questions.

Not measured: whether anyone learns. Time to understanding, retention and calibration need
people (roadmap, "Not MVP gates"). The difficulty of a question was compared with nothing.

## Consequences

- Questions are plain. They ask which entity, which statement, which edge. They do not ask a
  learner to explain, and no rule here could grade it.
- A project whose descriptions name their entities, or that has few entities of a type, gets few
  questions: one that finds fewer than two wrong answers is not written.
- Questions say "the index holds". A learner learns what is recorded, with the caveats, not
  what is true beyond the records.
- An entity with something recorded as unknown is asked about less. In the code fixture that is
  every file without an import extractor.
- `atlas explore` and `atlas export` write `.atlas/atlas-learning.json` when there is none.
- Removing the learner's file starts a new key: every fingerprint changes, and what a browser
  kept is then `changed`.
- Two implementations of the progress rules exist. A change to one must be made in the other,
  and the conformance test fails until it is.
- An explorer file grows: the one of the AWS ground truth from 141,876 to 305,295 bytes, of
  which 138,902 are its 112 questions and 24,505 are the page.

## Open to revisit

1. **The reduced scope** (ADR 0000, C4): multiple choice and true/false only. The owner has not
   ruled on it; this phase built it, with spaced repetition added.
2. **A new revision does not invalidate** (section 8). An owner who wants every answer checked
   again after every commit can have it by putting the revision into the fingerprint: one line.
3. **Nothing negative about an entity with an unknown** (section 3). It is the careful reading,
   and it costs questions.
4. **One way per ordinary record** (section 2), and both ways for a rationale.
5. **No synchronization** between the learner's file and a browser (section 10). An import of
   what a page kept would be a new command and a new input to validate.
6. **Progress in the storage of the page** (section 10): shared among pages opened from files
   in the same browser. The alternative is to keep nothing beyond the open page.
7. **300 questions in a file** (section 10), and the intervals of the box (section 7).
8. **Two rules for what a question may rest on.** `quiz_material` of `atlas mcp` (ADR 0011)
   lists records that are confirmed with sufficient evidence. Section 2 asks more: both ends of
   an edge and every subject of a claim must be such entities too. ADR 0011 says the rule of this
   phase should become the one rule; that is a change to what a tool returns and was not made
   here.
9. **The key** makes `explore` and `export` depend on the learner's file (section 8). Without
   it a fingerprint could not cover content hashes, and a page could not tell that evidence
   changed.
