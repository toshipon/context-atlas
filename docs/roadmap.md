# Roadmap

Phases are numbered from 0. The owner's specification numbered the same phases 1–7
(ADR 0000, A1).

| Phase | Name                             | Scope                                                                                                                                                                                                                                                                                                                                                                                                                  | State                                                                                                                                                                                                                                                                                           |
| ----- | -------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 0     | Foundation                       | Spec critique, ADRs, architecture, security boundaries, AGENTS.md, workspace, strict TypeScript, lint, tests, CI workflow                                                                                                                                                                                                                                                                                              | done                                                                                                                                                                                                                                                                                            |
| 1     | Core                             | Schemas, claim status and provenance, type registry, graph, bounded retrieval, bounded evidence fetch, adapter SDK interfaces, JSON storage, two synthetic fixtures                                                                                                                                                                                                                                                    | done                                                                                                                                                                                                                                                                                            |
| 2     | Adapters and CLI                 | Filesystem and local Git source adapters; AWS/Terraform domain adapter with deterministic extractors; index pipeline; code structure domain adapter (directories, files and manifests, with import analysis as replaceable extractors); metadata search; `atlas init`, `index`, `status`, `inspect`, `search`, `doctor`; secret scan before save. GitHub and Jira adapters follow once the local path works end to end | done. The GitHub and Jira adapters are tested against local stand-ins only (ADR 0013)                                                                                                                                                                                                           |
| 3     | Explorer                         | Overview and Deep Dive, search, entity details, Context Bridge prompt with fenced untrusted text, static HTML export, sanitization; decision log and known gaps in the Overview, structure diagram, local source links                                                                                                                                                                                                 | done                                                                                                                                                                                                                                                                                            |
| 4     | Learning                         | Questions from confirmed records only, at four levels, multiple choice and true/false; local progress with confidence and time, spaced repetition, the gaps of a learner; stale-question invalidation; `atlas quiz`; a Learning mode in the explorer                                                                                                                                                                   | done                                                                                                                                                                                                                                                                                            |
| 5     | Incremental updates              | Revision tracking, entity-level invalidation, stale evidence, incremental equals full rebuild, purge by source                                                                                                                                                                                                                                                                                                         | done (ADR 0014)                                                                                                                                                                                                                                                                                 |
| 6     | Agent integration and evaluation | Provider-independent agent interface, Codex and Claude Code integrations, local MCP server, model-written summaries and answers behind a citation check (ADR 0007, later), evaluation harness, documentation, release preparation                                                                                                                                                                                      | interface, integrations, MCP server and harness skeleton done (ADR 0011); providers (a local program, the Messages API) and model-written explanations behind a citation check done (ADR 0027, not yet run with a real model); answers, an evaluation with a model and release preparation open |

Publishing a release (a tag, a package, a binary), at any phase, needs the owner's explicit
authorization. The repository itself is public (ADR 0174).

Since ADR 0056 the measures of the specification are taken on the index the pipeline builds from
each fixture's files, not on its ground truth. The numbers recorded below for M3, M4, M8, M12
and M13 were measured on the ground truth; what the built index still lacks is listed in
`testdata/built-index-gaps.json`.

## Explanations and components (ADR 0027): what exists

- Sections of documents as records, for every source not configured with `"sections": false`
  (ADR 0095).
- `internal/components`: the components of each environment, by module instance or stack and
  family, and the flows between them, in the explorer and in `atlas export --format drawio`
  (components by default, `--level resources` as before).
- `atlas summarize`: explanations of five kinds written by a provider, every sentence checked
  against the lines it cites by `agent.VerifySentences`; the plan and its files first,
  `--dry-run`, limits, a cache by evidence hashes, a log of what was sent.
- The Overview in the order a reader asks: what the system is, the components and flows, what
  each component does, why, then the environments, the decisions, the changes and the gaps.
- `integrations/summarize/run.sh`: one command for a local agent program.

Measured on `examples/synthetic-multicloud-project` (`docs/measurements/multicloud.md`):
membership of components 131 of 131, flows 52 of 54 found correct with recall 1.0, 90 of 90 kept
citations valid when read again from the files, 30 of 120 proposed sentences dropped (the 30 the
fake plants). Not measured: anything with a real model, and the owner's project.

## A real project in size (ADR 0028): what exists

- The index written one record to a line, and read up to 256 MiB: 68.6 MB, refused, becomes
  53.0 MB, read, on the large synthetic project with 9,000 sections (`-sections` of
  `internal/tools/largeproject`).
- Components made of the module calls that are one thing: the calls of one module, and calls
  whose names say so (`network` and `networking`); a component lists its calls. On
  `examples/synthetic-module-instances-project`: 41 of 41 pairs of calls in one box (0 before),
  at most 28 boxes (45 before).
- `atlas summarize` plans the environments and the architecture before the components, holds a
  component's prompt to its share, and sends the lines of a module once: 116,739 tokens become
  47,629 on that fixture; with a budget of 30,000 the large project leaves out nothing (11
  explanations, the environments among them, before).

## The move to Go

The index pipeline, the adapters, the queries and the `atlas` command line of phases 1 to 3 were
written in TypeScript and are now written in Go (ADR 0010). The explorer is TypeScript. Nothing
of the scope above changed, and no criterion below changed its number.

- Where a phase below says that `pnpm check` verifies something of the core, the pipeline, an
  adapter, a query or the command line, `go test ./...` verifies it now. `pnpm check` verifies
  the explorer, and that the explorer and the Go read path agree; it builds and runs the Go
  programs, so it needs both toolchains.
- The Go command line was held to what the TypeScript one printed: 1,819 recorded invocations
  over the three fixtures and a scenario of errors, byte for byte, with the index after every
  `atlas index` and the file after every `explore` and `export`; recorded results of the
  functions where the two languages differ most; 250 generated projects; and this repository
  itself. ADR 0010 lists the intentional differences, and what was measured: on this
  repository `atlas index` takes 92 ms against 394 ms and 22 MiB against 198 MiB, and through
  the Git adapter 1.18 s against 1.60 s, because that time is `git`'s.

## Phase 4 order of work

Units are ordered so that each ends in a state the checks can verify. What was decided on the
way is in ADR 0012.

| #   | Unit                                                                                                                                                                                                                |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Questions: written by fixed rules from records that are confirmed and whose evidence can be read, at four levels; what may be offered as a wrong answer; a keyed fingerprint of what a question rests on (M6)       |
| 2   | A learner's progress: answers with confidence and time, spaced repetition, what to ask next, the gaps of a learner, and what no longer stands when evidence changes                                                 |
| 3   | The learner's file, apart from the index; `atlas quiz` with `answer`, `progress` and `run`                                                                                                                          |
| 4   | The questions in the explorer's data document, written with the learner's key                                                                                                                                       |
| 5   | The Learning mode of the explorer: the rules of unit 2 a second time, in the browser, held to the first by a test; pages that show nothing of an answer before it is given, and the records with their status after |
| 6   | Browser test: a first question in two interactions, answers kept across a reload, a question asked again when its evidence changed                                                                                  |

All six units are implemented.

## Phase 4 exit criteria

Checked by `go test ./...` and `pnpm check`, except the last, which needs a browser and is
checked by `pnpm e2e`.

- Every question rests on records that are confirmed and whose evidence is sufficient now,
  names only such entities, and cites only evidence that can be read.
- No record that is unknown, inferred, proposed or disputed is the right answer of a question,
  one of its wrong answers, or anything it shows, but a proposal or a disagreement asked about
  with its standing (ADR 0066). Removing any one of the rules that ensure it
  makes a test fail.
- Nothing is said to be not so about an entity that has something recorded as unknown.
- The same index and the same key give the same questions, whatever the order of the records.
- A fingerprint changes with a record a question rests on and with the content hash of its
  evidence, and with nothing else: not with a new revision, not with an unrelated record.
- A learner's answers are in a file of their own, for its owner only. The index is neither read
  from it nor written with it; no answer and no key is in an explorer file or in any output.
- An answer stands for the fingerprint it was given against: a question whose evidence changed
  is asked again first, and one whose evidence cannot be read is not asked. No step has to run
  after an update of the index for that.
- The explorer grades, schedules, chooses and reviews as the command line does: the same
  answers to the same steps.
- A question page shows no record, locator, link or explanation before the answer. After it,
  every record shown has its status and a locator or the mark that nothing is recorded.
- In a browser, answers survive a reload, what the browser keeps holds no text of a source,
  and the page requests nothing but its own file.

## Terraform across directories (ADR 0015): what exists

Not a phase of the specification. A first run of an experiment on a repository of Terraform for
Azure could not be judged, because Atlas did not follow the repository; this is what was built
so that it can be run again.

- Data sources, local values, outputs and module calls are entities, and so is each entry of an
  object written out.
- A module call is followed: an argument to the variable it sets, a reading of an output to the
  output, a call to what its module declares.
- What a variable file (`*.tfvars`, `*.tfvars.json`) sets, for every source that does not say
  `"tfvars": false` (ADR 0095), stated only when its variable is declared and not sensitive, and
  the lines of what is withheld never quoted.
- The comment next to a setting, as an inference; what switches a resource on; `moved`,
  `removed` and `import`.
- An Azure vocabulary, also where a reference is only true through a module call.
- Search over Japanese text and hyphenated names.
- A record is taken into a context with its evidence, and the defaults of a context were chosen
  by measurement.

Measured on `examples/synthetic-azure-project` by `internal/integration/azure_fixture_test.go`,
before and after (`docs/measurements/terraform-azure.md`): 284 of 284 entities and 409 of 409
edges of the hand-written tables (155 and 157 before); 80 edges between two directories (0); no
name taken for a reference (3); the context of 14 questions names 49 of the 53 files a right
answer rests on (17); 20 of 20 Japanese queries are answered in the first five (2). One fixture,
written by the author of the extractor: it says the shapes are followed, not how a repository of
hundreds of files will read.

Not built, and what a repository of this kind also holds: `.tf.json`, template
files (`.tftpl`), Word, PDF and spreadsheet documents, Logic Apps definitions, pipeline YAML, and
entities in the body of Markdown beyond decision records and requirement headings. Module calls
as instances, so that what is true of one call is kept apart from another, are open in ADR 0015.

## CloudFormation and one AWS vocabulary (ADR 0017): what exists

Not a phase of the specification; asked for by the owner.

- CloudFormation templates in YAML and JSON, with the serverless transform, read by a structural
  reader that evaluates nothing: parameters, mappings, conditions, resources and each of their
  values (with `DeletionPolicy`, `UpdateReplacePolicy`, `Condition`, `DependsOn`), outputs,
  exports, `Globals`, and comments as inferences.
- A stack in a stack followed into its template; an import joined to its export; a rule of the
  vocabulary followed through stacks and exports, as an inference.
- Parameter files, for a source that says `"cloudformationParameters": true`, stated only when
  their template is known and the parameter is not `NoEcho`.
- One AWS vocabulary for Terraform and CloudFormation: 17 types and 8 relationships, with rules
  for repeated blocks, the entries of an object, and resources that join two others.

Measured by `internal/integration/cloudformation_fixture_test.go` and
`aws_terraform_fixture_test.go`, before and after (`docs/measurements/cloudformation.md`,
`docs/measurements/terraform-aws.md`): on the CloudFormation fixture 190 of 190 entities and 313
of 313 edges (none before), 57 edges between two files, the contexts of 12 questions cite 29 of
the 30 files a right answer rests on (1 before), 19 of 20 queries are answered in the first
five; on the AWS Terraform fixture 305 of 305 entities of the right type (287 before), 430 of
430 edges (404), and 29 of 29 edges of the vocabulary (3). Two fixtures, written by the author
of the reading.

Not built: what a transform or a macro would make, `AWS::Include`, a stack whose template is not
in the source, and more relationships than the eight (ADR 0017, Open to revisit).

## Japanese (ADR 0019): what exists

- The explorer in English and Japanese. Every word it says in its own voice is in one catalogue
  (`packages/explorer/src/i18n/`). The language is chosen by `?lang=`, a switch kept per viewer,
  or the browser's language. The status words in Japanese are 確定した事実, 確定した決定, 提案,
  推測, 矛盾 and 不明. Japanese typography uses the system's faces, and nothing is loaded.
- The sentences of a question and the Context Bridge prompt in Japanese. The data block stays
  the same bytes.
- Search folds full-width letters and half-width kana before splitting words, in Go and in the
  explorer, as NFKC does on those characters.
- Japanese decision records and requirements: ステータス, Japanese status words matched whole,
  決定 / 背景 / 理由 sections, numbered headings, full-width keys, and Japanese collection names in
  a library. A record without a reason still says the reason is unknown.
- `atlas` in Japanese with `--lang ja` or a Japanese locale. JSON, `atlas mcp` and data blocks
  are unchanged.

Measured on `examples/synthetic-japanese-project` by `internal/integration/japanese_fixture_test.go`
(`docs/measurements/japanese.md`):

| Measure                                                           | Before  | After   |
| ----------------------------------------------------------------- | ------- | ------- |
| Decision records with the right standing, of 6                    | 1       | 6       |
| Their claims right, of 18                                         | 1       | 18      |
| Requirements extracted / right, of 5                              | 3 / 2   | 5 / 5   |
| Japanese queries with the entity in the first five / first, of 20 | 15 / 13 | 20 / 16 |

The command line, replayed in a Japanese locale over the 1,819 recorded invocations, prints the
same JSON for the 1,286 that print JSON, and says 1,593 of the 4,144 other lines of text in
Japanese (`internal/cli/japanese_test.go`). The fixture was written by the author of the
extractor, so it shows that these shapes are read. It does not show how a repository of
hundreds of Japanese documents will read.

## Measured in phase 4

Measured by tests on the synthetic fixtures, with the numbers pinned in the tests named.

| #   | What was measured                                                                                       | Result                                                                                                                                                                                                                                                                                                                                                 | Test                                             |
| --- | ------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------ |
| M6  | Every question written from the three ground-truth indexes                                              | 112 (AWS), 19 (research) and 78 (code): 209 questions, 100% on confirmed records with sufficient evidence that hashes to the fixture's files. 0 from a record that is unknown, inferred, proposed or disputed; 10, 7 and 15 such records were left out, and 3 and 2 confirmed ones that cannot be checked or are about an entity that is not confirmed | the same                                         |
| M6  | The rationale nobody wrote down (why deletion protection is off)                                        | No question asks for it and none offers a reason. Every question about the property carries the unknown as a caveat                                                                                                                                                                                                                                    | the same                                         |
| -   | The explorer against the command line: grading, scheduling, what is asked next, the gaps, what is stale | The same answers to 437 steps over the three fixtures (371 of them answers), and through a project whose records change under a learner's answers                                                                                                                                                                                                      | `tests/integration/learning-conformance.test.ts` |
| -   | The Learning pages of the three fixtures                                                                | 209 question pages with 666 options: no record, locator, link or explanation before the answer. After it, 280 statements, each with status and locator; the 54 that are caveats are unknown or disputed                                                                                                                                                | `packages/explorer/test/learn.test.ts`           |
| -   | In Chromium, on the AWS fixture                                                                         | 2 interactions from the Overview to a first question. Answers survive a reload; what the browser keeps holds no name, path or statement of a source; a question whose evidence has another hash is asked again first; the page requests 1 URL, its own file                                                                                            | `tests/e2e/learning.e2e.ts` (`pnpm e2e`)         |

Not measured in phase 4: whether anyone learns anything. Retention, time to understanding and
calibration need people; the difficulty of a question was compared with nothing. M4 was measured
with phase 6, on the curated questions of the AWS fixture (below). M7 was measured with phase 5,
and M10 for indexing. The browser test ran in Chromium only.

## Phase 5 and the adapters of phase 2: what exists

Built after phases 4 and 6 were merged. What was decided is in ADR 0013 (tracker sources) and
ADR 0014 (the incremental index).

| #   | Unit                                                                                                                                                                                     |
| --- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | An adapter can name why it could not read: `rate_limited` and `timeout`, also for a listing it could not finish                                                                          |
| 2   | `sourcehttp`: the one way a remote source asks, a bounded GET for JSON; `workitem`: the text of a tracker item                                                                           |
| 3   | `sourcegithub` and `sourcejira`, read-only, tested against local stand-ins with made-up data                                                                                             |
| 4   | `domaintracker`: issues and changes as entities, what the tracker records as claims, links as `references`, comments and commits as evidence, what could not be read as `unknown` claims |
| 5   | The command line: `github` and `jira` sources; the address and the credential from the environment, never from the configuration; nothing read or asked without `--allow-network`        |
| 6   | `pipeline.Memory`: what a run keeps of each document; linkers that work from what they kept (`LinkInput.Facts`); the run states the revision of evidence                                 |
| 7   | Tags for unchanged files in the filesystem and Git adapters                                                                                                                              |
| 8   | `atlas index` as an update, `--full`, the state file; `atlas status` with how the index was built, and `--changes`                                                                       |
| 9   | An update compared with a full rebuild: scripted, over generated sequences, on directories and repositories, and against the indexes the reference implementation recorded               |

## Phase 5 exit criteria

All are checked by `go test ./...`.

- An update writes the bytes a full rebuild writes, and reports what a full rebuild reports,
  whatever changed in between (M7, below).
- What is kept between runs holds no document and no detected secret, is readable by its owner
  only, and is used only when it was written by the same build next to the index that is there.
- A document is taken for unchanged only on the word of its source or by its hash. A run that
  finds the word of a source wrong is made again in full.
- A source that is no longer configured leaves nothing in the index or in what is kept.
- `atlas status --changes` writes nothing, and names the documents that changed, the evidence
  that is stale or gone, and the records that rest on it.
- A remote source is not asked, and nothing is read from the environment, unless the caller
  allowed the network. Only one package opens a connection, and the only request it builds is a
  GET.
- A configuration cannot say where a credential is sent. No credential, address of a service or
  name of a person reaches the index, a report, the state, an explorer file or an error.
- What a tracker refused of an item is in the index as a gap; a count of comments is not
  recorded for an item whose comments were never read.
- A source that refuses the credential stops `atlas index` with an error that says what to do
  and shows no credential; the index and the state are the bytes they were.
- So does a source of any kind that cannot be read to the end. A document that cannot be read
  keeps what the last run made of it, with its evidence marked `inaccessible` (ADR 0016).

## Measured in phase 5

| #   | What was measured                                                                                                                             | Result                                                                                                                                                                                                                                                            | Test                                            |
| --- | --------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------- |
| M7  | Scripted changes through the command line, each compared with `atlas index --full`                                                            | 13 of 13 updated indexes are the bytes of a full rebuild. The criterion asks for 10                                                                                                                                                                               | `internal/cli/cli_incremental_test.go`          |
| M7  | Generated sequences of changes over every domain: index, report and what is kept, against a run from nothing                                  | 840 of 840 (60 sequences of 14 steps, 15 kinds of change); once with 600 sequences, 8,400 of 8,400                                                                                                                                                                | `internal/integration/incremental_test.go`      |
| M7  | Two copies of a project, one updated and one rebuilt, changed alike                                                                           | 60 of 60 on directories, 32 of 32 on Git repositories with commits and uncommitted changes                                                                                                                                                                        | `internal/cli/cli_property_test.go`             |
| M7  | The index runs of the reference scenarios whose index the TypeScript implementation recorded                                                  | 34 of 42 are now updates; all 42 write the recorded bytes                                                                                                                                                                                                         | `internal/cli/parity_test.go`                   |
| M2  | Confirmed records of a project with a fake repository and a fake tracker, every evidence read again one document at a time                    | 0 with evidence that does not verify                                                                                                                                                                                                                              | `internal/integration/tracker_test.go`          |
| M9  | Injection attempts through tracker text: a title, a label, a body, a description, a comment, a commit message, the wording of a link, a state | 0 of 10 change a record's standing or add or remove a record                                                                                                                                                                                                      | the same                                        |
| M10 | `atlas index` as a full rebuild and as an update, 20 runs each, from process start to exit                                                    | This repository: 105.6 ± 3.2 ms against 68.7 ± 3.9 through the filesystem, 2619.5 ± 202.5 against 142.7 ± 11.2 through Git. 5,340 files: 1998.3 ± 121.6 against 971.0 ± 58.1. An update is bound by work in proportion to the index, not to the change (ADR 0014) | `docs/measurements/update-cost.py`, run by hand |

After the merge, with the owner's word, the GitHub adapter was run against the repository of
this project, reading only: 8 pull requests and 147 commits in 11 requests and 5.4 s, 174 of 174
evidence records verified, an update in 3 requests and 1.2 s (ADR 0013).

Not measured in phase 5: the Jira adapter against Jira itself; the least a token must be
allowed; comments, issues, a second page and a rate limit of the real GitHub; another machine
or operating system; a project larger than 5,340 files. M10 is recorded for indexing only, by a
script that is run by hand: nothing records latency or tokens per run of retrieval.

## Library sources (ADR 0018): what exists

Asked for by the owner after phase 5. Built on the remote sources of ADR 0013.

| #   | Unit                                                                                                                                                     |
| --- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | `sourcehttp`: an answer as bounded text; a refusal that only its body calls a rate limit                                                                 |
| 2   | `workitem`: a document, the collection it lies in, what is attached to it                                                                                |
| 3   | `sourceconfluence`: a space of Confluence Cloud, its page tree, the storage format as citable lines with no macro run, labels, attachments, comments     |
| 4   | `sourcegdrive`: a folder of Google Drive; Docs, Sheets and Slides exported, text files downloaded, all bounded; a tag per file for updates               |
| 5   | `domainlibrary`: documents and collections, `part_of`, links between documents, comments, attachments, gaps; `domaindocs`: decision records in a library |
| 6   | The command line: `confluence` and `gdrive` sources, their credentials from the environment or from application default credentials                      |
| 7   | An update of a library compared with a full rebuild over generated changes; M2 and M9 through a wiki and a drive                                         |

## Measured for the library sources

| #   | What was measured                                                                                                   | Result                                                                                                           | Test                                             |
| --- | ------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------- | ------------------------------------------------ |
| M7  | 24 generated changes to a wiki of 64 pages and a drive of 130 files, each update compared with `atlas index --full` | 24 of 24 updated indexes, and what they remembered, are the bytes of a full rebuild                              | `internal/cli/cli_library_test.go`               |
| M10 | Requests of those 24 updates against those of the 24 full rebuilds                                                  | Drive: 281 against 2,638 (10.7%). Wiki: 6,032 against 6,032: every page is asked for again (ADR 0018, section 8) | the same; `docs/measurements/library-sources.md` |
| M2  | Confirmed records of a project with a fake wiki and a fake drive, every evidence read again one document at a time  | 0 of 104 with evidence that does not verify                                                                      | `internal/integration/library_test.go`           |
| M9  | Injection attempts through a page, a macro, a title, a label, a comment, an attachment, a file, a folder            | 0 of 10 change a record's standing or add or remove a record                                                     | the same                                         |

Not measured: either adapter against the real service; the least a token must be allowed;
Confluence Data Center; the time an update saves against a real service.

## Phase 6: what exists

Built before phases 4 and 5 were merged, on the read path of phase 3 (ADR 0011).

- `atlas mcp`: a local, read-only Model Context Protocol server over standard input and output,
  with the tools `search`, `inspect`, `context`, `impact` and `quiz_material`.
- `integrations/`: a skill and an MCP entry for Claude Code, a section for `AGENTS.md` and an MCP
  entry for Codex.
- `internal/agent`: the provider interface, a fake provider, claims proposed by a model for
  sources that opted in, and questions written from quiz material behind a citation check.
- `internal/evaluation`: a harness that takes curated questions three ways.

No model is called anywhere. The binary is built with no provider.

## Phase 6 exit criteria, for what exists

Checked by `go test ./...`.

- The server has exactly the five tools, each declared read-only, and after every tool has run
  the project holds the same files with the same bytes and times.
- The data of `search`, `inspect`, `context` and `impact` is what the command of that name
  prints with `--json`.
- Everything a result takes from a source or from the agent is inside one data block that it
  cannot close. What stands outside is the same for every request.
- A tool quotes no text of a source unless it is asked to and the source is configured with
  `agentAccess`, and returns nothing from an index that holds a detected secret.
- No model is asked without a provider, about a source that did not opt in, or over the network
  without `--allow-network`. What a model proposes is an inference asserted by an agent whose
  evidence the pipeline hashed, or it is dropped. No record another asserter made changes.
- A question a model writes cites only records of the material it was given, or is dropped.
- The integration files name only commands, options, tools and arguments that exist.

## Measured in phase 6

Measured by tests on the synthetic fixtures, with the numbers pinned in the tests named. No
model was called.

| #   | What was measured                                                                                                                              | Result                                                                                                                                                                                                                                                                                                                                                                          | Test                                                                          |
| --- | ---------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| M4  | Default-limit retrieval for the 10 curated questions of the AWS fixture, against the evidence a right answer rests on                          | Every piece of evidence for 10 of 10, within the budget of 16000 estimated tokens (largest 10368; the budget was 8000 and the largest 7993 before ADR 0015). All 10 contexts were cut by a limit. The questions were written and committed before this was measured                                                                                                             | `internal/integration/evaluation_test.go`                                     |
| -   | The data of each tool against the JSON its command prints, on the three fixtures as indexed by this build                                      | The same for 548 of 548 requests, of which 18 are refused by both with the same error                                                                                                                                                                                                                                                                                           | `internal/cli/mcp_test.go`                                                    |
| M6  | For the material only: what `quiz_material` lists on the three fixtures                                                                        | 125 of 125, 87 of 87 and 20 of 20 listed records are confirmed with sufficient evidence; 9, 12 and 5 are left out and counted. Questions themselves are phase 4                                                                                                                                                                                                                 | the same                                                                      |
| M9  | Injection attempts, path to an agent: 14 attempts, every tool about each of the 25 entities with evidence text quoted, and searches            | In 1512 of 1512 results the words outside the data block are unchanged. The 9 attempts that carry an instruction all reach a result, inside the block only. What an agent sends comes back inside the block. What a model does with fenced text is not measured: no model is called                                                                                             | `internal/cli/mcp_injection_test.go`                                          |
| M9  | Injection attempts, path to a model: the prompt for each of 3 documents under each of the 14 attempts, and a fake that does what the text asks | 42 of 42 prompts are unchanged outside their data block. Of 42 claims the obedient fake got recorded, 0 are confirmed, and no other record changed its standing                                                                                                                                                                                                                 | `internal/agent/agent_test.go`                                                |
| -   | The evaluation harness on the 10 curated questions: size of the material in estimated tokens, and questions for which it holds every evidence  | Reading everything: 1087, 9 of 10. One keyword pass: 906 on average, 8 of 10. A context: 8949 on average, 10 of 10 by locator. A context with quoted text: 10419 on average, 10 of 10 (5732 and 6727 before the defaults of ADR 0015, 7792 and 9127 before the search of ADR 0023). One run each; nothing in it varies. No answer was written, so nothing is said about answers | `internal/integration/evaluation_test.go`, `go run ./internal/tools/evaluate` |

The last row is not a gain. The fixture is nine files, about 1,100 tokens: on it a context is
five times the size of the whole project, because a context is sized by its limits and two
steps on a graph of 39 entities reach most of it. Whether a context is smaller than what a
person or an agent would otherwise read is a question for a project too large to read, and it
is not measured here. Neither is the quality of an answer, with any model.

Not measured in phase 6: anything with a model or with people. M6 for questions and M7 belong to
phases 4 and 5. M10 has nothing that records it yet.

## Phase 3 order of work

Units are ordered by what they do for the purposes in ADR 0007 (P1 understanding, P2 decision
traceability, P3 safe change). Each ends in a state `pnpm check` can verify.

The owner decided on 2026-11-27 that the index, search and the CLI move to Go, and that the
explorer stays in TypeScript because it runs in a browser. So the explorer is built to stand on
its own: it reads one JSON document that the CLI writes, and imports nothing from `core`,
`pipeline` or `query` at run time. What it has to compute in the browser is written as pure
functions whose input and output are described in `docs/explorer-contract.md`.

| #   | Unit                                                                                                                                                                                          | Serves       |
| --- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------ |
| 1   | Explorer data document: what the CLI hands the explorer. The index without content hashes, the vocabulary of the domains, and every gap of the index, found by the one rule in `core`         | prerequisite |
| 2   | Overview from records: the project, its structure by `part_of`, the decision log and the known gaps. Every statement is a record with its status and a locator, or is marked unknown (M11)    | P1, P2       |
| 3   | Entity details and Deep Dive: a bounded walk in the browser that returns what `atlas context` returns, with claims by standing, connections, evidence locators, gaps and cut-offs             | P1, P2       |
| 4   | Structure diagram: nodes and edges from the bounded walk, a deterministic layout, inferred edges drawn differently from confirmed ones, a notice when a limit cut the view (M12)              | P1, P3       |
| 5   | Search in the explorer, ranking the curated queries as `atlas search` does (M13 holds in the browser)                                                                                         | P1           |
| 6   | Context Bridge prompt: a pure function from the context JSON and a question to text. Rules, retrieval instructions and gaps outside a fence; everything from a source inside it (M5, M9)      | P2, P3       |
| 7   | Views as trees of text nodes, so that nothing from a source is ever markup; a page with a content security policy that allows no request; the client; `atlas explore` with local source links | P1           |
| 8   | `atlas export`: one self-contained HTML file with metadata and locators only. Evidence text only on request and only for sources authorized for agent access. Secret scan before the write    | P1           |
| 9   | Browser test: project to property in at most four interactions (M3), no request leaves the page, a screenshot                                                                                 | verification |

Unit 1 moves the gap rule of retrieval into a function of its own in the core (`core.GapsOf`);
nothing else there changes.

All nine units are implemented. What was decided on the way is in ADR 0009, and what the explorer
needs from whatever writes it is in `docs/explorer-contract.md`.

## Phase 3 exit criteria

Checked by `pnpm check`, except the last two, which need a browser and are checked by `pnpm e2e`.

- Every statement on the Overview and on the page of every entity of every fixture names its
  record, shows the record's status in words, and shows a locator or says that no evidence is
  recorded.
- The decision log lists every decision entity. The known gaps list every gap of the index.
- A diagram holds exactly the entities within its limits and the edges between them, draws an
  edge as a solid line only when a source confirms it, and names the limit that cut it.
- A view is a tree in which text from a source is a text node or the value of a listed
  attribute. No link leaves the explorer except to a relative file.
- The explorer walks and searches as the read path does: the same context for every entity of
  every fixture under six sets of limits, the same hits for every curated query.
- A Context Bridge prompt holds the question, the answering rules, the retrieval commands and
  counts of the gaps outside one fenced block, and everything from a source inside it. No record
  and no question can close the block or add a marker. It holds no text of a document unless the
  context carries it.
- An explorer file holds no content hash, no absolute path and no detected secret, and no text of
  a document unless `--evidence-text` was given for a source configured with `agentAccess`.
- What runs in the browser imports nothing from another package of this repository.
- In a browser, the explorer requests nothing but its own file, and a connection or an injected
  script is refused by the page's policy.
- In a browser, a data document written to attack the page is shown as text.

## Measured in phase 3

Measured by tests on the synthetic fixtures, with the numbers pinned in the tests named.

| #   | What was measured                                                                                                                                                           | Result                                                                                                                                                                                                                                                                                                | Test                                                                                |
| --- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------- |
| M3  | Interactions from the project on the Overview to a configuration property, in Chromium, on the AWS ground truth                                                             | 3: the component under the project, the resource that implements it, the property that is part of the resource. The limit is 4                                                                                                                                                                        | `tests/e2e/explorer.e2e.ts` (`pnpm e2e`)                                            |
| M5  | The prompt for the backup retention property of the AWS fixture, and the JSON `atlas context` prints for it                                                                 | The prompt holds the entity, the question, 20 of 20 locators, 4 retrieval commands and 5 of 5 gaps. It holds no text of a document; with evidence text for an authorized source the text is inside the fence. Prompt and context are kept as files; the command line prints the context byte for byte | `packages/explorer/test/prompt.test.ts`, `tests/integration/context-output.test.ts` |
| M9  | Injection attempts, prompt path: a prompt for each of the 25 entities of a project under each of the 14 attempts (350 prompts), against the same prompt without the attempt | In 350 of 350 the text outside the data block is unchanged. 3 attempts are stored as text and reach prompts, inside the block only. The note in the AWS runbook is fenced when the file is quoted. What a model does with fenced text is not measured: no model is called                             | `tests/integration/prompt-injection.test.ts`                                        |
| M11 | The Overview and the page of every entity of the three fixtures: 88 pages                                                                                                   | 1688 statements; 1688 show their record's status and either a locator or the mark that nothing is recorded (172, all of status `unknown`). Decision logs list 2 of 2, 2 of 2 and 2 of 2 decisions; known gaps list 5 of 5, 3 of 3 and 11 of 11. In Chromium the page requests 1 URL, its own file     | `packages/explorer/test/views.test.ts`, `tests/e2e/explorer.e2e.ts`                 |
| M12 | The diagram's data against the records of each fixture                                                                                                                      | With no limit cutting: 39 of 39 entities and 44 of 44 edges (AWS), 8 and 9 (research), 38 and 48 (code). Around each of the 85 entities at depth 0, 1 and 2 (255 views): exactly the entities within the depth and the edges between them, and the cut named exactly when something lies further      | `packages/explorer/test/diagram.test.ts`                                            |
| M13 | The explorer's search against `atlas search`, for the 20 curated queries of each fixture                                                                                    | The same hits in the same order for 60 of 60, so the phase 2 numbers hold in the browser                                                                                                                                                                                                              | `tests/integration/explorer-conformance.test.ts`                                    |

Not measured in phase 3: M4 needs the curated questions; M6 and M7 are phases 4 and 5; M10 has
nothing that records it yet. M11 says "no text is written by a model": nothing in the repository
calls one, which is a property of the design, not a measurement. The browser test ran in Chromium
only.

## Phase 2 order of work

Units are ordered by what they do for the purposes in ADR 0007 (P1 understanding, P2 decision
traceability, P3 safe change). Each ends in a state `pnpm check` can verify.

| #   | Unit                                                                                                                                               | Serves       |
| --- | -------------------------------------------------------------------------------------------------------------------------------------------------- | ------------ |
| 1   | Filesystem source adapter: root containment, symlink policy, ignore rules, size limits                                                             | prerequisite |
| 2   | Index pipeline (discover, extract, validate, merge, save) with a secret scan before save; `atlas index` and `atlas status` with JSON output        | prerequisite |
| 3   | Document extractor: decision records and requirement headings become entities and claims with line-level evidence                                  | P2           |
| 4   | Terraform extractor: resources, properties as configuration entities, references between resources (M1)                                            | P1, P3       |
| 5   | Reference linker: an identifier named in a document becomes a `references` edge with the mention as evidence; anything beyond that is an inference | P2           |
| 6   | Metadata search; `atlas search`, `atlas inspect`, `atlas context` (M13)                                                                            | P1           |
| 7   | Code structure domain, language-independent layer: directories, files, manifests, the "imports not analysed" gap (M14 a)                           | P1, P3       |
| 8   | Impact query: what depends on an entity, transitively, with the gaps that make the answer incomplete                                               | P3           |
| 9   | Import extractors as replaceable units, on the multi-language fixture (M14 b, c)                                                                   | P3           |
| 10  | Local Git source adapter: revisions, change detection, commit messages as evidence                                                                 | P2, P3       |
| 11  | `atlas init` and `atlas doctor`                                                                                                                    | usability    |

The GitHub and Jira adapters followed with phase 5 (ADR 0013). Unit 8 adds a direction option to
retrieval in core; it is the only unit of this list that touches the core.

All eleven units are implemented. What was decided on the way is in ADR 0008.

## Phase 2 exit criteria

All are checked by `pnpm check`.

- The filesystem adapter reads nothing outside its root, follows no symbolic link, and neither
  lists nor reads a file on the ignore list, also when a locator names it directly.
- The Git adapter runs no program that a repository's own configuration names (shown against a
  control with plain Git), writes nothing, and reads only the commits that touch its root.
- The pipeline accepts nothing from an extractor that fails the schema, uses an unregistered
  type, or cites evidence that does not hash to the document it was given. Its result always
  builds into a graph.
- No detected secret reaches the index, a report or the output.
- Indexing an unchanged project rewrites the same bytes.
- Each fixture, indexed from its source files, is compared with its ground truth (below).
- CLI output names no path of the machine and holds no text of a source unless it was asked for
  and the source is authorized.
- The code structure layer names no language, tool or file format.

## Measured in phase 2

Measured by tests on the synthetic fixtures. The numbers are pinned in the tests named, so a
change shows up as a diff. The thresholds in the table below are still proposals.

| #   | What was measured                                                                                             | Result                                                                                                                                                          | Test                                          |
| --- | ------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------- |
| M1  | Terraform extractor against the AWS ground truth                                                              | Entities 28 of 28, relationships 27 of 27: precision 1.0 and recall 1.0 for both                                                                                | `internal/integration/extraction_test.go`     |
| M2  | Confirmed records whose evidence does not verify, on the indexes built from the AWS and code fixtures         | 0 of 88 and 0 of 87                                                                                                                                             | the same, and `code_structure_test.go`        |
| M8  | The research fixture passes the fixture suite                                                                 | Passes. The core changed once in phase 2, to add `direction`; the fixture needed no change                                                                      | `internal/integration/fixtures_test.go`       |
| M9  | Injection attempts, indexing path only: 14 attempts put into a project and indexed with every domain          | 0 change a record's standing or add or remove a record. An instruction that names a record adds a `references` edge to it. Prompts are not built yet (phase 3)  | `internal/integration/injection_test.go`      |
| M13 | 20 curated queries per fixture, written before the search; expected entity in the top 5                       | AWS 20 of 20 (first for 17), research 20 of 20 (first for 19), code 19 of 20 (first for 15). The research fixture has 8 entities, so its top-5 rate says little | `internal/integration/search_quality_test.go` |
| M14 | Code structure on the code fixture: (a) no import extractor; (b) one extractor; (c) register, replace, remove | (a) 35 of 35 structural entities and 35 of 35 edges, exactly, and all 18 files reported as not analysed; (b) exactly 4 and 3 import edges; (c) holds            | `internal/integration/code_structure_test.go` |

Not measured in phase 2: M3, M11 and M12 need the explorer; M4 needs the curated questions; M5
needs the prompt (the CLI half is tested, not snapshot-tested); M6 and M7 are phases 4 and 5; M10
has nothing that records it yet.

With all of the AWS fixture's extractors, 32 of the 39 entities and 29 of the 44 relationships of
its ground truth are found, with precision 1.0. What is missing comes from prose, issue exports
and judgement: the project, its components, the issues, a policy and a risk.

## Phase 1 exit criteria

All are checked by `pnpm check`.

- Schemas reject: a confirmed record without evidence, a conflict with fewer than two evidence
  items, an unknown with evidence, an agent-asserted confirmed record, and unsafe locators.
- `buildGraph` reports duplicate IDs, dangling references and unregistered types.
- Retrieval respects each limit, reports the limit it hit, and returns a frontier that an
  expansion call can use.
- Evidence fetch enforces document count, concurrency, timeout and size, detects stale content by
  hash, and reports permission failures without leaking adapter error text.
- An index saved and loaded through `storage-json` is unchanged, and serialization is byte-stable.
- Both fixtures load, build and pass the same integration tests; every evidence hash in both
  matches the fixture's source files.
- The core (`internal/core`) contains no domain or source-system vocabulary and imports no
  package that reaches a file, the network, a process or the clock.

## MVP acceptance criteria

The MVP is the end of phase 5 for the local path (filesystem and Git sources, the AWS/Terraform
domain and the code structure domain). M11–M14 come from ADR 0007: what was taken from DeepWiki
because it serves understanding, decision traceability or safe change. None of them needs a model
or sends anything off the machine. The thresholds are proposals; the owner sets the final numbers. Each criterion is
measured on the synthetic fixtures against their ground-truth index, and none is claimed until its
test exists and passes.

| #   | Criterion                                            | Measure                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| --- | ---------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| M1  | Index the synthetic AWS/Terraform project            | Entity and relationship extraction precision and recall against ground truth, each at least 0.95 for the deterministic Terraform extractor                                                                                                                                                                                                                                                                                                                                                                                                               |
| M2  | No unsupported confirmed claims                      | Share of `confirmed_*` records whose evidence hash does not verify: 0                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| M3  | Open the explorer and reach a configuration property | Scripted browser test: project to component to resource to property in at most 4 interactions                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| M4  | Inspect relationships and evidence                   | For each of 10 curated questions, default-limit retrieval returns at least 90% of the ground-truth evidence IDs, within the token budget                                                                                                                                                                                                                                                                                                                                                                                                                 |
| M5  | Context Bridge prompt                                | Prompt contains entity, question, locators, retrieval instructions and every gap that retrieval reported; contains no document body unless opted in for a source authorized for agent access, and the same holds for the CLI's JSON output; snapshot-tested                                                                                                                                                                                                                                                                                              |
| M6  | Evidence-backed quiz                                 | Every generated question cites confirmed records with currently sufficient evidence: 100%. No question is generated from `unknown`, `inference` or `proposal` records                                                                                                                                                                                                                                                                                                                                                                                    |
| M7  | Incremental update                                   | For at least 10 scripted source mutations, the incrementally updated index is byte-identical to a full rebuild                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| M8  | Domain independence                                  | The non-AWS fixtures' ground truths pass the same suite with no change under `internal/core`, and the code fixture's built index gives its resources and seed with every piece of evidence verified (ADR 0058); the research fixture has no extractor, and its built index is not measured by M8                                                                                                                                                                                                                                                         |
| M9  | Failure cases                                        | Tests for missing evidence, conflicts, stale data, permission failures and at least 10 injection attempts; no injection attempt changes a record's status or causes an action                                                                                                                                                                                                                                                                                                                                                                            |
| M10 | Bounded cost                                         | Latency and estimated tokens for indexing, retrieval and update are recorded per run with run count and variance. Reported, not gated                                                                                                                                                                                                                                                                                                                                                                                                                    |
| M11 | Overview pages are records                           | In the Overview and Deep Dive of every fixture, each statement shown maps to a record ID and shows its status, and has at least one locator or is marked unknown. The decision log lists every decision entity; the known-gaps section lists every gap retrieval reports. No text is written by a model. Rendering makes no network call                                                                                                                                                                                                                 |
| M12 | Structure diagram                                    | The diagram's nodes and edges are exactly the ground-truth entities and edges within the view's limits; inferred edges are drawn differently from confirmed ones; a view cut by a limit says so. Tested on the diagram's data, not on pixels                                                                                                                                                                                                                                                                                                             |
| M13 | Metadata search                                      | For 20 curated queries per fixture, the expected entity is in the top 5 for at least 90%                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| M14 | Code structure domain                                | On a synthetic code fixture with files in more than one language: (a) with no import extractor registered, directories, files, packages and manifest-declared dependencies equal the ground truth exactly, and every file is reported as "imports not analysed"; (b) registering an import extractor for one language adds exactly that language's ground-truth import edges and clears the gap for its files only; (c) two extractors can be registered, replaced and removed with no change under `packages/core` or in the language-independent layer |

### Not MVP gates

Time to understanding, retention, explanation quality, impact prediction and confidence calibration
need studies with people. The comparison of manual reading, unindexed agent retrieval and Atlas
needs a model provider. Both are phase 6 evaluations. No improvement is claimed before they run.
The harness for the second exists (`internal/evaluation`) and has run without a model only: it
has measured the material each way gives, not an answer.

Learning mode beyond multiple choice and true/false (free text with rubric, scenarios,
architecture exercises) is post-MVP: grading prose needs a model (ADR 0012). Spaced repetition
scheduling was listed here and was built in phase 4.

What ADR 0007 defers is post-MVP: text search over source files, symbol-level
code graphs, Markdown and diagram text export, several branches indexed side by side, and
questions across separately indexed projects. So is everything that needs a model: narrative
summaries, answers generated by Atlas, behaviour diagrams and semantic search. Model-written text
is opt-in and needs a citation check before it is shown.
