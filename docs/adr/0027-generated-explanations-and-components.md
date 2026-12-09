---
id: adr-0027
date: 2026-11-28
---

# ADR 0027: Generated explanations, with citations, and a diagram of components

- Status: proposed. The owner asked for both parts; this ADR is how they were built, and it
  changes two things earlier ADRs held, which the owner has to confirm (flagged below).
- Date: 2026-11-28
- Changed by: ADR 0095 (the files of values and the sections of documents are read by default).
- Supersedes: the part of ADR 0007 that keeps model-written text out of the pages (X1, decision
  3 for summaries, and "Narrative summaries written by a model" in the table of what is later),
  and the part of ADR 0011, section 4, that says the only provider is a fake.
- Builds on: ADR 0004 (status), ADR 0007 (the two rules kept for model-written text), ADR 0011
  (the provider, `agentExtraction`), ADR 0014 (an update), ADR 0020 (the clouds' icons), ADR 0021
  (what a project is), ADR 0022 (the explorer on a large project).

## Context

The owner opened the explorer on a real project: a Terraform repository for Azure in several
environments, and a repository of Japanese documents. They said the explorer told them nothing
they could use: they could not grasp what the system is from it, and the structure diagram gave
no information.

Three causes:

1. **No text.** The index holds names, locators and statuses, and no text of a document
   (principle 4). An entity page can say what a thing is called and where it is declared, and
   not what it is for.
2. **Documents are not records.** A specification in Markdown becomes an entity only where a
   heading names a decision or a requirement. A document of headings and prose leaves nothing a
   reader can open or an answer can cite.
3. **The diagram is drawn at the level of resources.** The project has more than 13,000
   configuration entities and some hundreds of resources. A diagram of resources is a fan of
   lines; nothing in it says "the app writes to a queue that a worker reads".

The owner decided two things: add explanations that a model writes, each sentence citing what it
rests on, and draw the architecture at the level of components by default.

## Decisions

### 1. Sections of a document are records

A source configured with `"sections": true` has the headings of its documents recorded as
entities of the type `sections:section` (the domain `sections`, used only when a source asks for
it). A section is a Markdown heading of a file of the source, or of a page or file a library
source hands over (ADR 0018). Its evidence is the lines from its heading to the line before the
next heading of the same level or higher, hashed as all evidence is. Its name is the heading;
its description is the path of headings above it (`仕様 › 2. 構成 › 2.1 API`); a section is
`part_of` the section it is under. Japanese and English headings are the same to it.

The text is still not in the index: it is fetched on demand through the source, as for any
evidence. What changes is that a specification now has records a reader can open and navigate,
and an explanation can cite.

A source without the key indexes as before, byte for byte: the recorded outputs of the command
line and the fixtures do not move.

### 2. Components, worked out from the records, and the flows between them

`internal/components` (pure) groups the resources of an index into components, for each
environment, and counts the relationships between them as flows.

- **Environments** are found as the explorer finds them (ADR 0022): a directory that holds
  infrastructure and that nothing calls into. A directory a module call leads into is shared.
- **A component** is, in one environment, the resources of one module instance (calls inside a
  module followed) or of one stack, named for the call, of the family most of them are for; an
  identity, an endpoint, a rule or a secret does not name what an instance is for while
  something else is in it. An instance of more than 15 resources is a component per family,
  named for the call and the family. The resources an environment declares itself are a
  component per family. A first version split every instance by family; on the multi-cloud
  fixture that made `app` three components and `messaging` two, against what a reader calls
  them, so the rule was changed before the truth was measured.
- **A family** is what a resource is for: `edge`, `networking`, `compute`, `containers`,
  `messaging`, `database`, `storage`, `secrets`, `identity`, `monitoring`, `management`. It is
  read from the resource type by a table of prefixes, which is data: the Azure and the AWS
  vocabularies hand it in (`domainazure.Families`, `domainaws.Families`). A type no prefix names
  is `other`.
- **A flow** from one component to another is every relationship from a resource or a setting
  of the first to one of the second, other than `part_of`, counted by type, with the best and
  the worst status among them. A relationship from a module that several environments share is
  counted in the environment of its other end.

The result is a view, not a record: it is computed from the index each time and written into the
explorer's data document (`architecture`) and into the draw.io file, and never into the index.
The grouping is a rule, so the explorer says so ("grouped by rule"), and the drill-down from a
component lists the resources it was made of.

### 3. Explanations a model writes, kept only where they cite what they rest on

`atlas summarize` asks a model for explanations of five kinds, in the language the user chose:

| Kind           | About                                  | What the model is given                                       |
| -------------- | -------------------------------------- | ------------------------------------------------------------- |
| `project`      | what the system is, who uses it, flows | sections of the documents, the project and capability records |
| `component`    | what a component does and depends on   | the declarations of its resources, sections that name it      |
| `architecture` | how requests and data move             | the declarations at both ends of the largest flows, sections  |
| `environments` | how the environments differ            | the module calls and variable files of each environment       |
| `pointers`     | where to look for what                 | the headings of the sections, the components                  |

Every rule ADR 0007 kept for this day holds, and is code:

- **A sentence cites, or it is dropped.** A model answers JSON: sentences, each with the
  excerpts it rests on and, within each, the lines. `agent.Verify` checks every sentence without
  a model: each citation names an excerpt it was given and lines inside it; the sentence quotes
  at least one term in backticks; every quoted term, every identifier and every number of the
  sentence is in the cited lines (letters compared as search compares them, width folded). A
  sentence that fails is dropped and counted by why; it is never shown. An answer that is not
  JSON of the right shape is dropped whole.
- **Generated text is never evidence.** Explanations are kept in a file of their own
  (`.atlas/atlas-explanations.json`), never in the index. No extractor, linker, question or
  retrieval reads that file, and `atlas summarize` changes no byte of the index (a test).
- **Labelled.** An explanation is always `inference`, generated by the provider named in it, and
  the explorer shows it under "Generated summary" with its citations as links to the evidence.
- **Untrusted input.** Excerpts stand in one data block (ADR 0009), with detected secrets
  redacted before they are sent.

### 4. What is sent, and when

- **Off by default.** Nothing is asked unless `atlas summarize` is run with a provider. Only
  excerpts of sources configured with `"agentExtraction": true` are sent (ADR 0011); a source
  that did not opt in is never in a prompt, and the plan says what it left out.
- **The plan first.** `atlas summarize` prints every file it will send, with the lines, before
  it sends anything. `--dry-run` prints the plan and stops.
- **Bounded.** `--max-tokens` (estimated tokens of all prompts of a run), `--max-files`
  (distinct files sent), `--max-requests` and `--concurrency`. What a limit left out is in the
  plan.
- **Kept on this machine.** Every prompt a run sent and what came back are written to a log in
  `.atlas/summarize-log/`, for the owner only, so that what left the machine can be checked
  afterwards.
- **Incremental.** An explanation is cached under a key made of its kind, its subject, the
  language, the version of the prompt and the content hashes of what it was given. A run asks
  again only for what changed; one whose key is unchanged is kept as it is.

### 5. Providers (flagged: ADR 0011 said the only provider is a fake)

The provider interface is unchanged (text in, text out). Three are wired:

- `command`: a program the user has on the machine, such as `claude -p` or `codex exec`, run
  with the prompt on its standard input (`internal/agentcmd`). No shell is used. It is said to
  reach the network, because such a program sends the prompt to a model, so it needs
  `--allow-network`.
- `anthropic`: the Messages API, with the key from `ANTHROPIC_API_KEY` and the address from
  `ATLAS_ANTHROPIC_URL` when set (`internal/agenthttp`). It is the only code besides
  `internal/sourcehttp` that opens a connection, and its only request is a POST of a prompt to
  that address; `internal/archtest` holds both. It needs `--allow-network`.
- `fake`: for tests, deterministic.

The binary still asks no model unless a command names a provider. `atlas index` is unchanged.

**Flagged for the owner.** This changes "the binary is built with none" (architecture, "What is
deliberately absent") and AGENTS.md, "Do not add a provider that calls a service". No test
reaches a service: the command provider is tested with a script that stands in for a model and
the API provider against a local server.

### 6. The overview, in the order a reader asks

Five simulated interviews (an engineer who inherited the infrastructure, a new developer, a
technical lead, a security reviewer in finance, an independent consultant; written by a model,
weak evidence) put "why is it like this" first, and trust in a source that can be checked in
half a minute. The Overview follows that order:

1. the generated summary of the project, or, without one, what the records say and how to get
   one;
2. the diagram of components of an environment and the flows between them;
3. the explanations of the components;
4. **why**: the decisions and the comments that give a reason, with their sources, and the
   settings that differ between environments with no reason recorded, said as "no reason
   recorded";
5. the environments, the decisions, the recent changes and the gaps.

Every sentence the page shows carries one of three marks: a fact (a record, with its source),
an inference (generated or inferred, with its source) or unknown. A generated sentence is always
an inference. An explanation says which index it was written from and when, and it is marked
stale when what it cites changed since or can no longer be read.

The diagram starts with at most 30 boxes: an environment with more components is drawn by
family, and a box opens into its components and then its resources. Every box and every line
leads to the records and the lines of the files it was drawn from, and the diagram says the
revision and the time of the index it was drawn from. Every word of a view is in the
catalogue in both languages (ADR 0019). An explanation is shown in the language of the page when
there is one in it, and otherwise in the other with a note.

### 7. The draw.io file draws components by default

`atlas export --format drawio` draws the components of every environment, with the icon of the
resource type most of a component is made of (the table of ADR 0020), and the flows as edges
labelled with their counts, at the same level as the explorer: at most 30 boxes for an
environment, by family beyond that. `--level resources` draws what it drew before.

## What was measured

On the synthetic fixtures, by tests that pin the numbers (`docs/measurements/multicloud.md`).
No model was called.

| What                                                                                                   | Result                                                                                               |
| ------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------- |
| Components of the multi-cloud fixture against a truth written by hand: pairs of component and resource | 131 of 131 (precision and recall 1.0), in 5 environments                                             |
| Flows between components                                                                               | 54 found, 52 of them in the truth of 52 (precision 0.963, recall 1.0)                                |
| The Azure fixture                                                                                      | `app`, `monitoring`, `network`, and per environment `management`, `secrets` (and `identity` in prod) |
| Explanations with the fake: proposed, kept, dropped                                                    | 120, 90, 30 (the 30 the fake plants); 90 of 90 kept citations hold when read from the files          |
| The index before and after `atlas summarize`                                                           | the same bytes                                                                                       |
| The Overview of the large synthetic project                                                            | 19,786 characters of a budget of 20,000, 3,096 elements, 281 ms (one run)                            |

The two flows the truth does not hold are drawn in the direction of the AWS vocabulary (a
security group is attached to the function), not in the direction of the declaration.

## What other work has to know

- **The index format did not change.** A source without `"sections"` indexes as before; the
  recorded outputs of the command line changed only where the help lists `summarize` and
  `--level`, and where a file of the explorer or of draw.io is written.
- **The data document gains `architecture` and `explanations`** (`docs/explorer-contract.md`).
- **`atlas export --format drawio` draws components by default.** `--level resources`, or a
  `--seed`, `--depth` or `--max-entities`, draws what it drew before.
- **AGENTS.md** says what a provider may be, and that generated text is never evidence.

## Open to revisit

1. **The lexical check is weak.** A quoted term found in the cited lines says the sentence is
   about those lines, not that it says what they say. A model can still cite the right lines and
   draw the wrong conclusion. That is why an explanation is an inference and its citations are
   links.
2. **Families are prefixes of resource types.** A project that names its modules for a business
   (`order`, `billing`) gets components named for those, split by family; one that puts
   everything in one module gets one component per family. Neither reads the names of
   resources.
3. **Explanations live in a file of their own,** not in the index, unlike claims an agent
   proposes (ADR 0011, open point 1). They are a view of the index for a reader, and a separate
   file keeps them away from everything that reads the index as evidence.
4. **Environments of components are places**, as in ADR 0022: a directory that nothing calls
   into. The families a configuration names (ADR 0025) are not used yet; a project that names
   them is drawn by its directories.
5. **Sections are navigated as entities** (their page, `part_of`, search). The explorer has no
   page of a document's table of contents of its own.
6. **The owner has to confirm** the two changes flagged above: model-written text in the pages,
   and providers that reach a service when a command is given one.
