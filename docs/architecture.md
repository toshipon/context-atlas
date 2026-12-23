# Architecture

This document describes what exists after phases 0 to 5 and the agent integration of phase 6.
Decisions and their reasons are in `docs/adr/`.

The index, search and the command line are written in Go, as one module with packages under
`internal/` and one binary, `atlas` (ADR 0010). The explorer is written in TypeScript, because
it runs in a browser. What the explorer needs from the other side is in
`docs/explorer-contract.md`.

## Principles

These come from the owner's specification and are not open to silent change.

1. Local-first. No telemetry, no hosted service, no mandatory paid API.
2. External integrations are read-only.
3. Every assertion has a status and provenance. Missing rationale is recorded as unknown, never
   invented.
4. The index holds metadata and pointers. Original material is fetched on demand.
5. Every retrieval is bounded and says when it was cut short.
6. The core knows no domain. Terraform and CloudFormation are each read by a package of their
   own, and AWS and Azure are vocabularies for them.
7. Source documents are untrusted data.

## Layers

```
                 +--------------------------------------------------+
  phase 3, 4     |  explorer: one HTML file, opened from disk.       |
                 |    Reads one JSON document; imports no package    |
                 |    below this line                                |
                 +--------------------------------------------------+
  phase 2 to 6   |  cli: atlas init, index, status, search, inspect, |
                 |       context, impact, explore, export, quiz,     |
                 |       mcp, doctor                                 |
                 +----------------+----------------+----------------+
  phase 2, 3, 4  |  pipeline      |  query         |  learning       |
                 |  (write path)  |  (read path)   |   questions,    |
                 |   discover,    |   search,      |   a learner's   |
                 |   extract,     |   inspect,     |   progress,     |
                 |   validate,    |   context,     |   what to ask   |
                 |   merge, link, |   impact,      |   next          |
                 |   redact       |   explorer data|                 |
                 +----------------+----------------+----------------+
                 |  core                                             |
  phase 1        |   schema -> registry -> graph -> provenance       |
                 |                          \-> retrieval            |
                 |   evidence fetch (bounded I/O through adapters)   |
                 |   adapter SDK interfaces, canonical serialization |
                 +-------------------+------------------------------+
  phase 1 to 5   |  storage          |  source adapters: filesystem, |
                 |  (index file,     |    git, github, jira          |
                 |   learner's file, |                               |
                 |   what a run      |  domain adapters: docs, aws,  |
                 |   remembered)     |    code, tracker              |
                 +-------------------+------------------------------+
```

`core` is pure: no filesystem, no network, no clock. `pipeline`, `query`, `learning` and the
domain adapters are held to the same rule: they touch a source only through an adapter. A test reads the imports
of those packages and fails on one that reaches a file, the network, a process or the clock
(`internal/archtest`). Storage, the source adapters and the CLI are the only code that touches
the outside. Of those, one package opens a connection, `sourcehttp`, and the only request it
builds is a GET; the same test holds that. The explorer is held to the rule too, by its linter, and to a stricter one: what
runs in the browser imports only its own files.

Two more pure packages draw (ADR 0020). `drawio` is handed a graph and returns the structure as a
draw.io file, with the clouds' icons named from draw.io's own libraries; `svgicon` keeps of an
icon a person downloaded only what draws, as data the explorer turns back into elements.

Three packages of phase 6 hang on these layers and are pure as well (ADR 0011). `mcp` is the
Model Context Protocol over two streams the command line hands it; `agent` decides what a model
is asked and what is kept of its answer, with the model as a provider it is handed; `evaluation`
compares ways to an answer over documents and an index it is handed.

## Data model

Five record kinds make up the knowledge index (ADR 0004).

```
Source 1---* Evidence *---* Entity
                       *---* Relationship (Entity -> Entity)
                       *---* Claim (about 1..n Entities)
```

- Entities, relationships and claims each carry `status`, `evidenceIds`, `confidence` and
  `assertedBy`. `EVIDENCE_RULES` defines how much evidence each status needs.
- Evidence carries the locator, revision and content hash. Nothing else does. Evidence whose lines
  hold a detected secret carries no hash (ADR 0189).
- Types are strings. Core types are unprefixed; domain types are `domain:name` and must be
  registered through a `DomainDefinition` (ADR 0006). `capability`, what a project can do as
  its documentation says, is a core type since ADR 0021.

Two things are kept apart from the index (ADR 0004, ADR 0012). **Questions** are learning
content: they are written from the index each time they are asked and stored nowhere. **A
learner's answers** are learner state: a file of its own in the home of the user, outside the
project (`$XDG_CONFIG_HOME/context-atlas/learning/`, ADR 0097), and in the explorer the storage of
the browser. Neither is ever
part of an index or of an explorer file.

## Packages

Go packages, under `internal/`:

| Package                               | Responsibility                                                                                                                                                                                                                                                                        |
| ------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `core`                                | Schemas, type registry, graph, provenance, bounded retrieval, bounded evidence fetch, adapter interfaces.                                                                                                                                                                             |
| `storage`                             | Reading and writing the index file, and the learner's file and the state of the last run next to it, validated and atomic.                                                                                                                                                            |
| `sourcefs`                            | A directory tree as a source: contained in its root, no symbolic links, an ignore list a caller cannot shorten, but for the variable files of Terraform, which a source reads when its configuration says so.                                                                         |
| `sourcegit`                           | A Git working tree as a source: revisions, changes since a commit, commit messages as documents.                                                                                                                                                                                      |
| `sourcehttp`                          | The one way a remote source asks: a GET for JSON with the caller's credential, bounded in time, size, requests and waiting, with a reason code for every failure and no redirect followed (ADR 0013).                                                                                 |
| `sourcegithub`, `sourcejira`          | The issues and pull requests of a repository with their comments and commits; the issues of a project with their links and comments. Read-only, and read only when a caller allows the network.                                                                                       |
| `sourceconfluence`, `sourcegdrive`    | A space of Confluence Cloud: its pages in their tree with labels, attachments by name and comments, the storage format written as citable lines with no macro run; a folder of Google Drive: Docs, Sheets and Slides exported as text, text files downloaded, all bounded (ADR 0018). |
| `workitem`                            | The text in which a tracker source hands over an item: a header whose fields are one line each, then the body. Pure.                                                                                                                                                                  |
| `pipeline`                            | `Run`, the record helpers extractors use, the secret scan, the reference linker, a Markdown reader, and `Memory`: what a run keeps of each document so that the next need not work it through (ADR 0014).                                                                             |
| `domaindocs`                          | Decision records and requirement headings from Markdown, decision records kept in a library (ADR 0018), what the front matter of a record says of others (ADR 0186), and the project a README names: at the root, or one per repository of a workspace (ADR 0021, ADR 0026).          |
| `terraform`                           | A structural reader for HCL, a Terraform extractor and a linker. It names no provider: what one adds is a vocabulary it is handed. The linker follows module calls from one directory into another and states what a variable file sets (ADR 0015).                                   |
| `cloudformation`                      | A structural reader for YAML and JSON that evaluates nothing, an extractor for CloudFormation templates and a linker. It names no service. The linker follows a stack in a stack, joins an import to its export, and states what a parameter file sets (ADR 0017).                    |
| `domainaws`, `domainazure`            | The AWS and the Azure vocabulary: the types of the domain, and what a reference means beyond a dependency, in Terraform and, for AWS, in CloudFormation templates.                                                                                                                    |
| `domainfeatures`                      | The features of a system from the names and headings of its documents: features and foundations, their documents, parts, entry points, the components their documents name and what is not known, by a table of rules a configuration adds to; and the map of them (ADR 0029). Pure.  |
| `domaincode`                          | Directories, files, packages and imports. Manifest readers and import extractors for specific tools are in `languages/`.                                                                                                                                                              |
| `domaintracker`                       | Issues and proposed changes from the texts a tracker source writes: what the tracker records as structure, the links it keeps, which comments and commits belong to an item, and what could not be read.                                                                              |
| `domainlibrary`                       | Documents and the spaces and folders they lie in, from the texts a library source writes: `part_of`, links between documents of one source, comments, attachments and what could not be read (ADR 0018).                                                                              |
| `query`                               | `SearchIndex`, `InspectEntity`, `GroundContext`, `ImpactOf`, `QuizMaterialOf`, `ExplorerDocument`, and the data block that fences what output takes from a source.                                                                                                                    |
| `learning`                            | `Generate` (the questions of an index), `Record`, `NextQuestions`, `ReviewOf`, `Stale`: what a learner's answers come to. Pure.                                                                                                                                                       |
| `explorerpage`                        | The built explorer page, embedded, and the one function that puts a data document into it.                                                                                                                                                                                            |
| `cli`                                 | The `atlas` commands, the configuration file, and which domains and languages are wired in. `cmd/atlas` is its `main`.                                                                                                                                                                |
| `mcp`                                 | The Model Context Protocol over a pair of streams: the lifecycle, `tools/list` and `tools/call`. Every tool is listed as read-only.                                                                                                                                                   |
| `components`                          | The components of each environment and the flows between them, worked out from a graph (ADR 0027). Pure.                                                                                                                                                                              |
| `wiki`                                | The pages of the wiki, what each rests on, the drawing of the system by its parts and the diagram of each flow; the tasks `atlas summarize` asks of them; the wiki as Markdown (ADR 0039). Pure.                                                                                      |
| `agentcmd`, `agenthttp`               | Providers of `atlas summarize`: a program of this machine with the prompt on its standard input, and the Messages API, whose only request is a POST of a prompt (ADR 0027).                                                                                                           |
| `agent`                               | The provider interface (text in, text out), a fake provider, the pass that lets a model propose claims for sources that opted in, and questions written from quiz material behind a citation check.                                                                                   |
| `evaluation`                          | The harness that takes curated questions three ways and reports what it measured. `evaluation/fixtures` loads a fixture for it.                                                                                                                                                       |
| `schema`, `jsonx`, `jstext`, `jsmath` | Validation with the messages the index format was defined with, JSON with ordered keys, and text and numbers as JavaScript treats them. The index is defined by what the first implementation wrote (ADR 0010).                                                                       |

One TypeScript package, `packages/explorer`: views, the diagram, a bounded walk, search, the
Context Bridge prompt and what a learner's answers come to, and the page they are built into.

The files of `core` are `schema.go`, `records.go`, `domain.go`, `graph.go`, `provenance.go`,
`retrieval.go`, `fetch.go`, `adapters.go` and `serialization.go`. The gap rule of retrieval is a
function of its own, `GapsOf`.

## Flows

**Index.** `atlas index` reads `.atlas/config.json`, builds a source adapter per configured
source and runs the pipeline (ADR 0008). The root of a source is the project directory or a
directory in it; a configuration that points a source anywhere else is refused by every command,
before anything is read:

```
discover -> extract -> validate -> merge -> link -> redact -> prune -> check -> save
```

A document is read only if an extractor applies to it. Everything an extractor returns is
validated, and each evidence record is re-hashed against the document it cites. Linkers then add
what needs the whole project: directories, packages, imports, references. Detected secrets are
redacted. The result always builds into a graph; what would have broken it is left out and
reported by code. The index is written atomically, for its owner only.

**Update.** `atlas index` also writes what it made of each document
(`.atlas/atlas-state.jsonl`), and the next run uses it when it belongs to the index that is
there and was written by the same build (ADR 0014). A document its source tags as unchanged is
not read; one without a tag is read and worked through only when its text hashes to something
else. What needs more than one document is done again in every run, from what the linkers kept
of each document, so an update writes the bytes a full rebuild writes. `atlas index --full`
works everything through. `atlas status --changes` lists the sources again and says which
documents changed since, which evidence is stale and which records rest on it, without writing
anything.

**Terraform.** A file is read on its own: resources, data sources, module calls, variables,
local values, outputs, the entries of objects, the comments that stand with them, and what
each expression names in its own directory. Three things need the whole project, and a linker
adds them: what a call brings with it and which output a reading means; what a rule of a
vocabulary means where an attribute names a variable, followed through the calls and recorded as
an inference; what a variable file sets, which is stated only when a variable of that name is
declared and not sensitive (ADR 0015); and what a call gives a variable of a module of the source,
stated only when the module declares that variable and not sensitive (ADR 0099). A variable file
(`*.tfvars`, `*.tfvars.json`) is read by every local source whose configuration does not say
`"tfvars": false` (ADR 0095). In every document of Terraform and of CloudFormation, the lines on
which the index withholds a value or a comment are never quoted, to a reader or to a model
(ADR 0095, ADR 0099). Nor is any text of any source, a document or a setting, that holds a word
that suggests a secret (`pipeline.SecretWords`, ADR 0099, decision 5); `atlas ask` leaves out
the lines that hold one and sends the rest of the text (ADR 0161, as the owner decided). Free text a record keeps
in a source's own words (a description, a comment, a heading) that reads as if it gave a secret,
by `pipeline.ReadsAsSecret`, is not stored: the index says that it is not shown (ADR 0099,
decision 6).

**CloudFormation.** A template in YAML or JSON is read on its own: parameters, mappings,
conditions, resources with each of their values (also `DeletionPolicy`, `UpdateReplacePolicy`,
`Condition`, `DependsOn`), outputs and exports, `Globals` of the serverless transform, the
comments that stand with them, and what each value names in its template. Tags such as `!Ref`
and `!Sub` are names; nothing is evaluated. A linker adds what needs the whole project: a stack
in a stack followed into its template when that is a path of the source; an import joined to
the output that exports under its name, as an inference where a part of the name is worked
out; a rule of the vocabulary followed through stacks and exports, as an inference; and what a
parameter file sets, stated only when the template it is for is known and the parameter is not
`NoEcho` (ADR 0017). A parameter file is read at all only by a source whose configuration says
`"cloudformationParameters": true`.

**Remote sources.** A source read with `github` or `jira` lists the items of a tracker as
documents (ADR 0013); one read with `confluence` or `gdrive` lists the pages of a space or the
files of a folder, and the spaces and folders they lie in (ADR 0018). It is read only by a
command given `--allow-network`; until then nothing is read from the environment, where the
address of the API and the credential come from. They never come from the configuration, which
says only which repository or project to read. What a tracker refused of one item is recorded as
a gap: an `unknown` claim on the item. A source that refuses the credential itself is not a gap:
the command ends with an error and writes nothing (ADR 0013, section 11). A run that was not
allowed the network keeps what was indexed from such a source before, with its evidence marked
`stale` (ADR 0016, section 9).

**What could not be read.** A run does not write an index that lost what it could not read
(ADR 0016). A source of any kind that cannot be read to the end ends `atlas index` with an
error, and the index that is there stays. A document that cannot be read, in a source that
could be listed, is a gap: it is counted in the report, and what the last run made of it stays
in the index with its evidence marked `inaccessible`, until a run reads it again or its source
lists it no longer. An adapter never leaves out what it could not list; it says so
(`core.SourceItem.Unlisted`).

**Load.** `storage.LoadIndex(dir)` reads and validates the file. `core.NewTypeRegistry(domains)`
builds the type gate. `core.BuildGraph(index, registry)` returns a graph or a list of integrity
issues. Nothing downstream handles a broken graph.

**Search.** `SearchIndex` ranks entities by how well their ID, name, description, configuration
path, the claims about them and, with less weight, the claims about their parts answer the
words of a query. A word is a run of letters and digits; in text written without spaces, every
pair of neighbouring characters; and a name joined by hyphens as a whole, besides its parts.
Full-width letters and half-width kana are read in their usual forms first (ADR 0019). A few
words answer each other (enable and disable, prod and production, 有効 and 無効; ADR 0023).
Each hit says, for each word of the query, where it was found and how. It reads no source and
uses no model.

**Bounded retrieval.** `RetrieveContext` walks breadth-first from seed entities in a
deterministic order, in both directions or in one. An entity is taken with the claims about it,
the edges to what is already included and the evidence those cite, at one cost, so that a
context cut for size still says where what it holds comes from. It stops at `maxDepth`,
`maxEntities`, `maxEvidence` or `maxTokens`, each of which has a default and a hard maximum. The result lists
what was included, which limits were hit, the `frontier` (entities reachable next), and `gaps`:
unknown claims, conflicts, records whose evidence is currently insufficient, and stale or
inaccessible evidence.

**Grounded context.** `GroundContext` finds seeds for a question by search, or takes them,
retrieves around them, and returns the bundle with its gaps, its cut-offs and the rules for
answering from it. Atlas retrieves; whoever asked writes the answer.

**Impact.** `ImpactOf` walks the edges that point at an entity and lists what depends on it,
nearest first. It also says what makes that list a lower bound: a limit that cut the walk, a gap
among what it found, and entities of the same kind about which something is recorded as unknown.

**Evidence on demand.** `FetchEvidence` takes evidence IDs and a map of source ID to adapter. It
caps the number of documents, the concurrency, the time per fetch and the bytes per document.
Each result is `fetched`, `stale`, `inaccessible` or `skipped`. `atlas status --verify` runs it
over the whole index.

**Explore.** `atlas explore` builds the data document from the index (`ExplorerDocument`: the
index without content hashes, the vocabulary of the domains, the gaps of every record, the
answering rules), puts it into the built explorer page, which the binary carries, and writes
`.atlas/explorer.html`.
`atlas export --out <file>` writes the same page without links to this machine. The page is one
file with one script and one style sheet, and a content security policy that allows nothing
else: it can load nothing and connect to nothing. With `--confirmed-only` the page holds only the
confirmed records, the relationships between them and the evidence they cite, and no generated
text; `--format snapshot` writes a record of an export for an audit: when, the build and revision
of the tool, the SHA-256 of the index file, the records by status and what checking every evidence
hash against the sources found (ADR 0077); `--format questions` writes the disagreements and
the unknowns of the index as questions to send to a person, with whom to ask and the answer left
empty (ADR 0193).

In the browser every page is a tree of elements and text built from the document. The Overview
opens with the project: what it is for (the `project` entities and what is said about them),
what it can do (the `capability` entities and the titles of the decisions) and what it is made
of (the `component` entities, packages among them, and what is part of each), each drawn from
records and saying so when none is recorded (ADR 0021). It goes on as a way in that stays the
same size however large the project is: short lists with their counts of the environments, the
parts they share, the decisions, recent changes and known gaps, each with a way to the rest
(ADR 0022). The explorer works out where an entity is (the directory of its evidence) and which
directories are environments, by a rule that names no tool or by the families the configuration
names (ADR 0025), and sets an entity beside itself in the other environments of its family with
the records that set it in each, saying where an environment sets nothing and what its
declaration says instead. The page of an entity shows what is said about it by how it stands, what
it is connected to, the diagram around it and its Deep Dive: the bounded context around it, with
its gaps and where it was cut. Every statement shows its record's status and where the evidence
is, or says that none is recorded.

**Context Bridge.** On the page of an entity a reader types a question and gets a prompt to copy.
The prompt is a pure function of the bounded context (`buildBridgePrompt`): the question, the
answering rules, counts of the gaps and cut-offs and how to get more with the command line stand
outside a fenced block; everything that comes from a source, down to the IDs, stands inside it
as JSON that cannot close the fence.

**Learning.** `learning.Generate` writes the questions of an index by fixed rules, at four
levels: what a thing is, how things are connected, why something was decided, what a change
reaches (ADR 0012). A question rests only on records that are confirmed and whose evidence can
be read now. An entity is offered as a wrong answer only when no record of any standing says
otherwise, and nothing is said to be not so about an entity that has something recorded as
unknown. So a rationale nobody wrote down is not asked for, and is not offered as a reason.

`atlas quiz` asks them and keeps a learner's answers in a file of its own: what was chosen, how
sure the learner was, how long it took. A right answer makes a question due later, a wrong one
at once. Each question has a fingerprint of what it rests on, the content hashes of its evidence
among it, and an answer stands for the fingerprint it was given against: when the evidence under
a question changes, the question is asked again first; when it can no longer be read, the
question is not asked. That is a comparison made whenever progress is read, so an update of the
index has nothing to run for it.

`atlas explore` and `atlas export` put the questions into the data document. The explorer's
Learning mode asks them in the browser, works out there what an answer comes to, by the same
rules, and keeps the answers in the storage of the browser.

**Serve an agent.** `atlas mcp` answers requests on standard input, one JSON-RPC message per
line, until the input ends. It listens on no port. Its tools are `search`, `inspect`, `context`
and `impact`, each returning the document the command of that name prints with `--json`, and
`quiz_material`: the records that are confirmed and can currently be checked. The project is
opened for every call. A result is the tool's own words and one data block; a failed call is a
result too. No tool writes.

**Ask a model.** Nothing asks a model unless a provider was handed in, and the `atlas` binary is
built with none. With one, `atlas index` lets it propose claims about the Markdown documents of
sources configured with `agentExtraction`: the pass runs last, sends each document inside a data
block with the entities found in it, and keeps a claim only if it names one of those entities
and cites lines of the document. What is kept is an inference asserted by an agent, with the
cited lines as evidence, hashed from the document. It adds records and changes none.

**Ask a question.** `atlas ask "<question>"` and the panel of `atlas serve` answer a question
as an explanation is written (ADR 0048): the question is searched and walked as `atlas context`
does, the lines of the evidence of sources configured with `agentExtraction` are shown to the
model of `atlas summarize` with the conversation so far, and a sentence of the answer is shown
only where the check finds what it quotes in the lines it cites. When nothing is found to show,
no model is asked, and the answer is that no record answers the question. An answer is an
inference and is never kept; a conversation is in the memory of the process only, as a thread
the page lists, and each sentence is shown as soon as the check kept it (ADR 0052). An answer that
lost a sentence to the check is written again once, and otherwise says it is partial; the lines
that set a setting's value are followed from it, and a study is put after what was decided (ADR
0050). `atlas serve`
listens on `127.0.0.1` only, serves the explorer page, the answers and the list of its threads, and refuses a request
without the key of the run, from another host or from another origin.

**Sections.** A source not configured with `"sections": false` has the headings of its Markdown
files, and of the pages and files a library source hands over, recorded as `sections:section`
entities: the heading, the path of headings above it, the lines it covers as evidence, and
`part_of` the section above (ADR 0027, ADR 0095). Only the headings; the text is fetched on demand.

**Components.** `internal/components` works out, for each environment, the components its
resources make up and the flows between them: the resources of the module instances or stacks
of one family (`edge`, `networking`, `containers`, `messaging`, `database`, `cost`, ...; a table
of prefixes of resource types that the AWS and the Azure vocabularies hand in) that call one
module or whose names say they are one thing, each listing the calls it was made of (ADR 0028),
and every relationship from one component to another, counted. It is a view, worked out each
time and stored nowhere. The explorer draws it at most 30 boxes to an environment, by family
beyond that, and `atlas export --format drawio` draws the same (ADR 0027).

**Explanations.** `atlas summarize --provider command|anthropic|fake` has a model write
explanations of five kinds (the project, each component, how data moves, how the environments
differ, where to look; and the features and the pages of the wiki, ADR 0029, 0039) in the language asked for. It plans from the records what each may rest
on, keeps only what sources configured with `agentExtraction` hold, prints every file and the
lines of it that will be sent, and sends nothing with `--dry-run`. A prompt holds the excerpts in
one data block; the answer is JSON with sentences and their citations, taken out of a fence or
of sentences around it and checked against its schema; an answer that cannot be used is asked
for once more, and why is logged (ADR 0029). `agent.VerifySentences` keeps a sentence only when
every citation names an excerpt it was given and lines inside it, and quotes what those lines
hold; a sentence with no term in backticks passes only when every citation quoted; every term it
quotes, every identifier and every number of it is in those lines; the rest is dropped and
counted. The explanations of the whole are planned by what a part of a document is for and
spread across documents (ADR 0029); what a run could not explain is kept beside the
explanations and shown. What is kept goes to `.atlas/atlas-explanations.json`, never into the
index, cached under the content hashes of what it was written from; a run asks again only for
what changed. The project, the architecture, the environments and the pointers are planned
first and the components after them, the largest first, each prompt held to its share of the
budget; the lines of a module are sent once in a run (ADR 0028). What was sent and what came
back is logged in `.atlas/summarize-log/`. The
explorer shows every sentence as an inference with its citations, and an explanation whose
sources changed as stale.

**Features.** A source configured with `"features": true` (which `atlas init` writes, ADR 0095; a
configuration that does not say it has none) has the features its documents name
recorded by `domainfeatures` (ADR 0029): a linker reads the sections and the calls of modules
the run holds and the names of the documents, by a table of rules, and records each feature or
foundation with its category, the title sections of the documents that specify and design it,
its parts, its entry points, the components its documents name (found by hashes of the names on
each line, kept by the run; no text) and claims of what is not known. All are inferences.
`atlas features`, the `features` tool of `atlas mcp` and `atlas export --format feature-map`
read them; the Overview draws them after the summary and a short account of how the system is
built. The same table says which categories a user reaches and in what order; `atlas explore` hands
the explorer that order (`featureCategories`, ADR 0030). It also says what the documents of
each feature are, by a word of the name and by whether a user is seen to reach it (ADR 0031): a
feature, a mechanism of how one works inside (made part of the feature its name or headings
name), a rule across features, a procedure, or technical. What it cannot decide is recorded as
a feature with a claim of `unknown`, and `atlas summarize` asks a model, whose verdict is kept
with its explanation, never in the index; the model also confirms every candidate of the map
(ADR 0032). The map shows the features of users, and those of operators apart; a mechanism is
part of a feature only on strong evidence.

**Wiki.** The explorer opens on a wiki of the project (ADR 0039): numbered pages that read top
to bottom (概要, システム構成, 主な処理の流れ, 機能, データと外部連携, 環境と運用, 用語集, with a page
for each main flow and each feature). `internal/wiki` plans them from the records each time, with
what each page is about and rests on, and draws the system by its parts: users, edge, gateway,
apps, messaging, data and systems outside, the supporting parts aside, taken from a flowchart the
documents draw (recorded by the guide domain as it is drawn) or worked out from the components, the
roles of their resources (a table the vocabularies hand in) and the participants of the sequence
diagrams; every box and arrow cites its records. `atlas summarize` writes the prose of the pages
(`wiki-page`, `wiki-section`) under the check of every explanation, sentence by sentence, with the
heading and the paragraph of each; the explorer draws the diagrams as SVG from the records, numbers
what each sentence cites, and says once on a page that its prose is generated. `atlas export
--format wiki` writes the same as Markdown with Mermaid.

## What output holds

Output that an agent reads is a transmission, whether it is JSON from the CLI, a prompt or an
exported file (ADR 0007, X2). It holds metadata and locators. The text behind a locator is quoted
only on request, only for a source configured with `agentAccess`, with detected secrets redacted,
and marked as untrusted. Output names files relative to the project and repeats no error text
from a source. An explorer file holds no content hash, and links to files only from
`atlas explore` and only for a source inside the project directory.

What a tool of `atlas mcp` returns is such output. Everything in it that comes from a source or
from the agent stands between the two markers of a data block, as JSON that cannot close them;
what stands outside is the same for every request. The index is scanned for detected secrets
when a tool loads it.

## What was taken from DeepWiki (ADR 0007)

| Capability            | What it is                                                                                           | State                                                |
| --------------------- | ---------------------------------------------------------------------------------------------------- | ---------------------------------------------------- |
| Metadata search       | Search over names, descriptions, claim statements and configuration paths.                           | exists (`query`)                                     |
| Code structure domain | Directories, files and package manifests, with import analysis as one replaceable unit per language. | exists (`domain-code`)                               |
| Grounded context      | A bounded bundle for a question, with its gaps and the answering rules.                              | exists, as CLI JSON and as the Context Bridge prompt |
| Local MCP server      | The read path as tools an agent calls, over standard input and output.                               | exists (`atlas mcp`, ADR 0011)                       |
| Overview sections     | A decision log, known gaps, a structure diagram and local source links, rendered from records.       | exists (`explorer`)                                  |

"Not analysed" is never shown as "nothing found": a file whose imports no extractor covers has an
`unknown` claim saying so, and an impact answer lists such files.

Narrative summaries exist since ADR 0027 (`atlas summarize`): opt-in per source, labelled as
inferences, each sentence dropped unless a check that uses no model finds what it quotes in the
lines it cites (its spaces aside, or, without the quote, every number and identifier it writes;
ADR 0051, flagged for the owner), and never used as evidence. Answers to questions exist since
ADR 0048 (`atlas ask`, `atlas serve`).

## Extension points

- **Source adapter:** `Discover`, `Fetch`, optional search and change detection,
  `Capabilities`. No write method exists. An item that is not a file of the source's tree, such
  as a commit message or an issue, carries a media type. An item may carry a tag that says what
  it holds without it being read; a run then leaves a document alone that it has worked through.
  An adapter that cannot go on names the reason (`core.SourceError`), never the cause.
- **Domain adapter:** a `DomainDefinition` (data) plus `Extractor`s (code) that turn one source
  item into records. `pipeline.NewRecordBuilder` mints IDs and hashes cited lines.
- **Linker:** a pass over the whole project after extraction. It adds records. What it needs of
  one document it works out through `LinkInput.Facts`, which a run keeps, and it cites lines by
  the hashes it kept.
- **Manifest reader and import extractor:** how the code structure domain learns a manifest
  format or a language, without the layer naming either.

- **Evidence that changes:** an update of the index writes the content hash and the
  availability of evidence. A learner's progress is invalidated from those, by comparison
  (`learning.Stale`); nothing is called.
- **Explorer data:** the one JSON document the explorer reads, and the place in the built page
  where it goes (`docs/explorer-contract.md`). Anything that can write that document can write
  an explorer.

## What is deliberately absent

A model provider that runs by itself: the binary asks a model only in `atlas summarize`, `atlas
ask` and `atlas serve` (ADR 0048), and only the provider that command or the environment of whoever runs it gives (a program on the machine, the Messages API with a key from
the environment, or the fake); the network must be allowed for the first two (ADR 0027, flagged
for the owner). No test reaches a model.
The Jira adapter was never run against Jira, only against a local stand-in, and the GitHub
adapter against one repository (ADR 0013). The Confluence and Drive adapters were never run
against either service (ADR 0018).
Free-text questions with a rubric wait for one, because grading prose needs it. The explorer is a
file and needs no server; `atlas serve` serves the same page on `127.0.0.1` only, for the panel of
questions (ADR 0048, flagged for the owner). It has no framework and no graph library (ADR 0009).
