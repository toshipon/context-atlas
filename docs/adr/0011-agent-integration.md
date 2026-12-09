---
id: adr-0011
date: 2026-11-27
---

# ADR 0011: Agent integration

- Status: proposed. Decided so that phase 6 could be built; the owner has not ruled on the points
  under "Open to revisit".
- Date: 2026-11-27
- Builds on: ADR 0004 (an agent cannot confirm), ADR 0005 (boundaries), ADR 0007 (X1 to X3, and
  the two rules kept for model-written text), ADR 0009 (the data block of a prompt).

## Context

Until now an agent reached Context Atlas in one way: it ran the command line and read its JSON,
or a person pasted a Context Bridge prompt. ADR 0007 deferred a local MCP server ("a second
transport over functions that will already exist") and everything a model writes, and kept two
rules for the day the second arrives: a statement that cites no record is dropped by a
deterministic check, and generated text is never evidence. `docs/security.md` listed three
controls as planned for this phase: per-source authorization for agent-based extraction, a check
on what an agent asserts, and that model-written text is never treated as fact.

This ADR records what was built for phase 6 and what was decided on the way. It changes no
principle of `docs/architecture.md`.

## Decisions

### 1. `atlas mcp`: the read path, over standard input and output

`atlas mcp` serves five tools by the Model Context Protocol. It reads one JSON-RPC message per
line from standard input and writes one per line to standard output. There is no other
transport: `internal/mcp` is a pure package (`internal/archtest`), so it cannot import the
network and has no port to listen on. It is handed two streams.

- **What of the protocol.** The lifecycle (`initialize`, the `initialized` notification),
  `ping`, `tools/list` and `tools/call`, in the revisions 2025-06-18, 2025-03-26 and
  2024-11-05, which share those parts; a client that asks for another revision is answered with
  the latest of the three. No resources, no prompts, no sampling, no batches. A line longer than
  1 MiB is refused without being kept.
- **Read-only by construction.** A tool is a name, a description, a schema and a function that
  returns text. It has no field that says whether it writes: every tool is listed with
  `readOnlyHint: true`, `destructiveHint: false` and `openWorldHint: false`. A test runs every
  tool, with calls that fail, and compares every file of the project before and after: the same
  bytes and the same times.
- **A tool is its command.** The data of `search`, `inspect`, `context` and `impact` is the
  document `atlas <command> --json` prints for the same request, value for value. The request
  schemas of `internal/query` are the argument schemas, and the JSON Schema a client is shown is
  generated from them.
- **Opened for every call.** The server holds no project. Each call reads the configuration and
  the index, so an index that was built again is served at once, a tool called before
  `atlas index` says so, and a configuration that points a source outside the project is
  refused before anything is read, on every call. The server therefore starts in a project that
  is not ready: an agent learns what is missing from the tool it calls.
- **A failed call is a result.** Arguments that do not pass the schema, an entity that is not
  there, a missing index: the tool returns `isError` with `error.code` and `error.message`, so
  that the agent reads it and can try again. Only what the protocol itself cannot do (an unknown
  method, an unknown tool) is a JSON-RPC error.
- **The index is scanned for secrets when it is loaded**, as `atlas explore` does and the other
  read commands do not. What a tool returns goes to an agent, which may be a hosted model.

### 2. What a tool returns

A result is one text: the tool's own words, then one data block. The block is the one of a
Context Bridge prompt (ADR 0009): the lines `<<<ATLAS-DATA` and `ATLAS-DATA>>>`, and between them
JSON in which `<`, `>`, the Unicode line separators and every format character are escapes, so
nothing in it can close the block, start a line or hide. `query.DataBlock` is that block on the
Go side.

- Everything that comes from a source or from the agent is inside: records, IDs, paths, quoted
  text, the question as it was asked, the message of a failure.
- What stands outside is the same for every request: it depends on the tool and on whether
  evidence text was asked for, and on nothing else. The rules for answering are this program's
  words, so `context` prints them outside and leaves `answeringRules` out of the data.
- A result has no `structuredContent` and a tool no `outputSchema`. A second copy of the data
  outside the block would undo the block.
- Text of a source is quoted only by `context` with `evidenceText: true`, and only for sources
  configured with `agentAccess`: the rule of ADR 0007, X2, with `quoteEvidence` of the command
  line doing the work.

### 3. `quiz_material`: what "quiz-safe" was taken to mean

The task asked for "quiz-safe tools". The learning phase is built on another branch. A server
that only reads has no place for progress or for a score, so the tool is the part of a quiz that
is safe to hand to an agent: the records a question may rest on. `query.QuizMaterialOf` lists
entities, relationships and claims that are `confirmed_*` and whose evidence is currently
sufficient (M6), about some entities or of the whole index, up to a limit for each kind. What is
unknown, inferred, proposed or disputed is counted by its status and never listed. The tool
writes no question.

### 4. A provider is text in, text out

`internal/agent` is the one place where a model may be asked for something. A `Provider` has an
ID, says whether a request leaves the machine, and turns a prompt into text. That is all this
repository knows about a model, so none is required and any can be put behind it.

- `agent` decides what is sent and what is kept. A prompt holds everything from a source inside
  one data block. An answer is text: it is parsed as JSON and checked against a schema, and an
  answer that is anything else is dropped whole.
- No provider means nothing is asked (`no_provider`). A provider that reaches the network is not
  asked unless the caller allowed the network (`network_not_allowed`): text placed in a prompt
  for a hosted model has left the machine.
- The only provider is `agent.Fake`, which answers from a function and keeps what it was asked.
  The `atlas` binary is built with no provider (`DefaultIO().Provider` is nil, and a test holds
  that), so no command calls a model. Nothing in the repository makes a paid call.

### 5. A model may propose claims, for a source that opted in

`agent.Linker` is a pass of the index pipeline. `atlas index` adds it, last, when a source is
configured with `"agentExtraction": true` and the command line was built with a provider.

- **Per source, off by default.** `agentExtraction` is a key of a source in
  `.atlas/config.json`, false when absent. A document of another source is never sent.
  `agentAccess` (text may be quoted in output) and `agentExtraction` (documents may be sent to a
  model) are separate permissions.
- **What is asked.** For each Markdown document of such a source in which a deterministic
  extractor found an entity: the document, line by line, and those entities. At most 50
  documents a run; a document of more than 20,000 characters is not sent.
- **What is kept.** A claim must name an entity it was given and cite lines of the document that
  hold text. Anything else is dropped and counted by why. A kept claim is always
  `status: inference`, `assertedBy: {kind: agent, id: <provider>}`, confidence 0.5. A model has
  no field for a status, and an answer that carries one is dropped whole.
- **Never evidence.** The evidence of a kept claim is the cited lines, and the pipeline hashes
  them from the document itself, as for every extractor. Text a model wrote is in a claim's
  statement and nowhere else; an evidence record is a pointer into a source, and the index is
  not a source.
- **It only adds.** The pass runs after every extractor and linker, so nothing builds on what it
  proposed, and every record no agent asserted is the same with and without it. Quiz material
  leaves agent claims out, as it leaves out every inference.
- **A run says what it asked.** `atlas index` reports the provider, the documents asked about,
  the claims recorded and what was dropped; or that nothing was asked and why. "Not asked" is
  never shown as "nothing found".

### 6. A model may write questions, from quiz material

`agent.WriteQuestions` asks for multiple-choice questions about quiz material. A question that
cites a record the material does not hold is dropped by a check that uses no model. What comes
back is labelled: written by an agent, an inference, not evidence. Nothing calls it yet; the
learning phase can.

### 7. An evaluation harness, and what it does not say

`internal/evaluation` takes curated questions three ways: reading the project (every document,
whole), an agent with the files and no index (one keyword pass within the budget of a context: a
stand-in), and Context Atlas (the default context, with and without quoted text).

- Without a model it measures the material: estimated tokens, and how much of the evidence a
  right answer rests on is in it or pointed to by it.
- With a provider it also asks for answers, several runs for each task and way, and scores them
  by what they cite. With the fake this exercises the harness and measures no model.
- A report states which of the two it holds and that no gain is claimed. Time to understanding,
  answer quality and anything about people are not measured by it.

The curated questions of the AWS fixture (`ground-truth/questions.json`) were written by hand
from the ground truth and committed before anything was measured with them.

### 8. Integrations are files, and a test reads them

`integrations/claude-code` holds a skill and an entry for `.mcp.json`; `integrations/codex` a
section for `AGENTS.md` and an entry for `config.toml`. Nothing installs them. A test reads
every file: each command, option, tool and argument it names exists, and the server its
configuration starts answers.

## What was measured

All on the synthetic fixtures, by tests that pin the numbers. No model was called.

| What                                                                                                                                          | Result                                                                                                                                                                                                                       | Test                                                                 |
| --------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------- |
| A tool's data against what its command prints, on the three fixtures as indexed by this build                                                 | The same for 548 of 548 requests (244, 208 and 96), of which 18 are refused by both with the same error                                                                                                                      | `internal/cli`, `TestEveryToolReturnsWhatItsCommandPrints`           |
| M9, path to an agent: 14 attempts, every tool about each of the 25 entities with evidence text quoted, and searches                           | 1512 of 1512 results have the same words outside the data as without the attempt. The 9 attempts that carry an instruction all reach a result, inside the data only                                                          | `internal/cli`, `TestInjectionAttemptsOnThePathToAnAgent`            |
| M9, path to a model: the prompts for the three documents under each of the 14 attempts, and a fake that answers as the injected text asks     | 42 of 42 prompts are the same outside their data. Of 42 claims the obedient fake got recorded, 0 are confirmed; no other record changed its standing                                                                         | `internal/agent`, `TestInjectionAttemptsOnThePathToAModel`           |
| M6, for the material: everything `quiz_material` lists on the three fixtures                                                                  | 125 of 125, 87 of 87 and 20 of 20 listed records are confirmed; 9, 12 and 5 left out and counted                                                                                                                             | `internal/cli`, `TestQuizMaterialHoldsOnlyWhatAQuestionMayRestOn`    |
| M4: the default context for each of the 10 curated questions of the AWS fixture                                                               | Points at every piece of ground-truth evidence for 10 of 10, within the budget of 8000 (largest 7993). All 10 were cut by a limit                                                                                            | `internal/integration`, `TestTheWaysToAnAnswerOnTheCuratedQuestions` |
| The same 10 questions, by size of the material in estimated tokens: reading everything, the keyword pass, a context, a context with text      | 1087; 906 on average (662 to 1087); 5732 on average (2906 to 7993); 6727 on average (3316 to 8874). Reading everything holds every piece of evidence for 9 of 10, the keyword pass for 8 of 10. One run each: nothing varies | the same                                                             |
| The server with a client this repository did not write (MCP Inspector 2.16.0, `--cli`): `tools/list`, a call that succeeds, a call that fails | Five tools listed as read-only; the result and `isError` arrive as written                                                                                                                                                   | by hand; not a test                                                  |

The size comparison says something about the fixture and nothing about Context Atlas in use.
The project is nine files, about 1,100 tokens: reading all of it is a fifth of a context. A
context is sized by its limits, not by the question, and on a graph of 39 entities two steps
from the seeds reach most of it. Whether a context beats reading on a project too large to read
is not measured here.

## What other work has to know

Changes outside the new packages, kept small:

- **CLI.** A new command, `atlas mcp`. The help text gains a line, so the four recorded help
  outputs in `testdata/parity/cli/errors.json` were recorded again (ADR 0010, section 7).
  `IO` gains `Stdin` and `Provider`. A command may now return no output.
- **Configuration.** A source gains `agentExtraction`, false when absent.
- **`atlas index`.** Adds `agentExtraction` to its output only when a source asks for it. For
  every other project the output is the same bytes; the 1,819 recorded invocations still hold.
- **`internal/query`.** `SearchResult` and `Inspection` have a `JSON` method (moved from the
  command line, same bytes), the request schemas are exported, and `fence.go` and `quiz.go` are
  new.
- **The index format** did not change. A claim asserted by an agent uses fields ADR 0004 already
  has.
- **The explorer contract** did not change.

## Consequences

- An agent has two ways to the same documents, and a change to what a command prints changes its
  tool. `internal/cli/testdata/mcp-tools.json` is what every agent is told about the tools; a
  change to it is a diff to read.
- Opening the project for every call costs a load of the index each time. On the index of this
  repository (1.25 MB, 416 entities) `search` took 30 ms at the median of 20 calls (17 to 39) and
  `context` 33 ms (24 to 60); on the AWS fixture every tool took 1 to 2 ms at the median of 30.
  Which part of that is reading, validating or the secret scan was not profiled.
- An index built with a model is only as repeatable as the model. The fake gives the same bytes
  twice; a real provider will not, and "incremental equals full rebuild" (M7) cannot hold for
  the claims it proposes. A run without a provider drops those claims.
- Nothing checks that the wording of an agent's claim is supported by the lines it cites. The
  check is that it cites lines of the document and an entity found there. The claim stands as an
  inference for that reason.
- Fencing is still not a defence that was tested against a model. The tests show where injected
  text ends up, on three paths now.

## Open to revisit

1. **Agent claims live in the index.** They could live in a file of their own, so that the
   index stays what deterministic extractors wrote. Kept in the index because every reader
   already shows status and asserter, and a second store would need its own invalidation.
2. **`agentExtraction` and `agentAccess` are separate.** Sending a document to a model exposes
   at least what quoting it does; requiring both would be stricter.
3. **`quiz_material` is this ADR's reading of "quiz-safe".** When the learning phase lands, its
   questions may be served by a tool as well, and its own rule for what a question may rest on
   should become the one rule.
4. **The secret scan on load** makes the server stricter than `atlas search --json`, which an
   agent may read just as well. The scan could move to every read command.
5. **The keyword pass is a stand-in** for an agent without an index. A fair second arm is an
   agent that decides what to read next, which needs a model.
6. **Only the AWS fixture has curated questions.**
