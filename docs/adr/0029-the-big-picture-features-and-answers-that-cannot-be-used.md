---
id: adr-0029
date: 2026-11-28
---

# ADR 0029: The big picture first: what a summary rests on, features as records, and answers that cannot be used

- Status: proposed. Implemented; the owner has not reviewed it. Two parts change rules earlier
  ADRs set and are flagged for the owner below: the check of a generated sentence (decision 4,
  ADR 0027) and a domain of features (decision 5).
- Date: 2026-11-28
- Builds on: ADR 0026 (purpose and capabilities of workspaces), ADR 0027 (sections, components,
  explanations), ADR 0028 (the plan of summarize), ADR 0014 (an update writes what a full
  rebuild writes), ADR 0011 (what may be sent).

## Context

The owner ran `atlas summarize` on the work project (Terraform for Azure and a repository of
Japanese documents in numbered folders): 44 requests through `claude -p`, 8 of them failed with
`invalid_response`, 360 of 418 sentences kept. Then they looked at the explorer.

1. **The summary of the project** said how the API authenticates, which status codes it returns
   and what `User-Agent` it wants, not what the service is. Its 24 excerpts were sections of one
   API requirements document and the title of the docs README.
2. **The explanation of the architecture** told the batch flow of one feature (a exchange-rate
   import), not clients → edge (CDN, WAF) → gateway → container apps → messaging → database and
   cache, with identity and monitoring.
3. **8 answers could not be used**, and nothing said why.
4. **Nothing showed** which explanations failed or were left out.

Then, on the rebuilt explorer, the owner said it still did not say what the service is: "what it
does" listed `make all` and `make render` of the docs repository, and the summary paraphrased API
details. The owner asked for a map of features built into Context Atlas itself: features as
records, with their documents, sub-features, entry points, components and what is not known; in
the Overview after the summary; exported as Markdown a team keeps; fresh when sources change;
from the command line and the MCP server. No work project may be read here: every part was
reproduced and measured on a synthetic fixture of the same shape
(`examples/synthetic-big-picture-project`, `docs/measurements/big-picture.md`).

## Decisions

### 1. The explanations of the whole are planned by what a part of a document is for

The planner of ADR 0028 took, for the project, the sections whose headings matched a list of
words, in the order of their IDs; the IDs of Japanese paths keep their ASCII letters, so a file
named `API要件...` came first and filled the prompt. Now (`internal/agent/roles.go`):

- **A role of a document** is read from its path, never its text: a README at the top of a
  repository, an overview (its name or title says 概要, 目的, overview), requirements (要件,
  requirements), a design (設計, 構成, design, architecture), a design of the whole system (its
  name also says システム, 全体, 基盤, インフラ, 構成, ネットワーク, 認証, 監視, system, network...),
  a decision record (`adr/`).
- **A role of a part** is read from its heading: overview, scope and users, lists of features and
  use cases, flows, the structure of the whole, the edge and how parts reach one another.
- **The summary of the project** is given, in turn: the READMEs at the top; an overview document
  whole; the overview sections of documents about the whole (READMEs, overviews, requirements);
  the lists of features and use cases; the scope and the users; the flows; the title of every
  other document by its heading only; and the parts of overviews and designs of the whole while
  there is room. It is given twice the excerpts of another kind (48): what a system is lies in
  many short parts of many documents. The features the index records (decision 5) and the
  components of the largest environment are given as facts.
- **The architecture** is given the structure and the edge from the design documents of the whole
  system, then the declaration of every component of the largest environment in the order of the
  families (edge first, monitoring last), then the ends of the largest flows, the flows of the
  design documents, the other parts of the designs of the whole, and what the decision records
  decided.
- **Spread.** Within a step, one part from each file in turn, the files ranked by their role; at
  most a quarter of the prompt from one file for the project, a sixth for the architecture. A
  piece whose lines hold those of pieces taken before takes their place.
- The prompts of the two say to stay at the big picture; the project is asked in three to five
  sentences. `ExplanationPromptVersion` is 4.

| On the fixture of the owner's shape   | Before   | After           |
| ------------------------------------- | -------- | --------------- |
| Facts of the project's rubric held    | 4 of 14  | 14 of 14        |
| Excerpts of the project from one file | 15 of 24 | at most 6 of 48 |
| Facts of the architecture's rubric    | 13 of 14 | 14 of 14        |

### 2. An answer is taken out of what surrounds it, asked for once more, and said why

`agent.ParseAnswer` reads the first JSON object of an answer that has the shape the schema asks
for: alone, in a fence of Markdown, after a preamble, after another object. Nothing is repaired,
cut or filled in, and an answer that fails the schema is never taken. Why one could not be used
is a category: `empty`, `too_long`, `not_json`, `schema`. `agent.Explain` asks once more after an
answer that could not be used, with the category and a stricter instruction, and never after the
provider itself failed. Every prompt sent is a line of the log of the run, with why its answer
could not be used, so that what left the machine can still be checked. The command provider no
longer takes the fence off itself.

### 3. What could not be explained is kept and shown

The file of explanations gains `gaps`: each explanation a run planned and did not write, left out
(`max_tokens`, `max_requests`, `max_files`, `nothing_readable`) or failed (`provider_error`,
`invalid_response` with its category). A run writes the gaps of its language and keeps the
others. The explorer lists those of its language under the generated summary. A file written
before is read as before; one written now is not read by an earlier version, which asks again
for everything (it treats a file that fails its schema as none).

### 4. A sentence may say in its own words what its citations quote (flagged)

ADR 0027 kept a sentence only when it quoted, in backticks, a term its cited lines hold. That
held a model to repeating words of one excerpt: a sentence that says what several documents say
together could not pass, and summaries became paraphrases of details. Now every citation carries
a `quote`, copied from the lines it cites, and `agent.VerifySentences`:

- finds each quote in the lines of its own citation, or drops the sentence
  (`quote_not_in_cited_lines`);
- keeps a sentence without a term in backticks only when every citation quoted its lines;
- still finds every identifier and every number of the sentence in its cited lines, still drops
  a citation of an excerpt it was not given or of lines outside it, and still drops a sentence
  with neither a quote nor a backticked term.

The quotes are kept with the citations and shown in their titles in the explorer. **Flagged for
the owner**: the check is no weaker against a made-up identifier or number, and every citation
is now anchored, but a sentence's own words are checked by nothing but its quotes. A model can
cite the right lines and say something they do not (open point 1 of ADR 0027 holds more than
before). An explanation is still an inference, labelled, never evidence.

### 5. Features are records of a domain of their own (flagged)

A source that says `"features": true` (which records its sections too) has its features recorded
by `internal/domainfeatures`, a domain like `sections`: core knows nothing of it.

| Record                  | What it is                                                                                |
| ----------------------- | ----------------------------------------------------------------------------------------- |
| `features:category`     | a category, as the names of documents give it (`アプリ`, `決済`)                          |
| `features:feature`      | a feature a user reaches                                                                  |
| `features:foundation`   | a foundation of the system: non-functional, infrastructure, operations, what is common    |
| `features:sub_feature`  | a part listed under the feature's list of features or use cases                           |
| `features:entry`        | where a user reaches it: a screen, an API endpoint, a menu or a command (its description) |
| `part_of`               | a feature to its category, a sub-feature to its feature                                   |
| `features:specified_in` | a feature to the title section of a requirements document                                 |
| `features:designed_in`  | a feature to the title section of a design document                                       |
| `features:reached_by`   | a feature to an entry point                                                               |
| `features:uses`         | a feature to a call of a module its documents name                                        |

- **From names and headings.** A document named `<category><要件|設計>_<name><要件定義書|設計書>`
  (a number in front is not part of it) is about the feature `<name>`; the nearest folder that
  says 要件 or 設計 decides whether it specifies or designs it. A design named for a longer name
  with no requirements of its own joins the feature its name begins with (`為替取込バッチ` is
  designed for `為替取込`). The category is the first that does not cut across features (`API`,
  `UIUX` do), requirements first. A feature whose category or name holds a word of a foundation
  is a foundation. The parts under a heading of features or use cases are its sub-features; the
  parts under a heading of screens, endpoints, menus or commands, and every heading of an HTTP
  method and a path, are its entry points.
- **The table is data** (`domainfeatures.Rules`); `featureRules` in the configuration of a source
  adds rows to it (words that end a category or a name, folders, categories that cut across,
  foundations, headings of lists, of open questions). It never replaces the table.
- **Components by the names on a line.** The linker asks the run for what it works out of each
  document of a feature (`LinkInput.Facts`): for each line that holds a word in ASCII, its number,
  the hash of the line and the hashes of the names it holds (one to three words run together, as
  names are compared). A call of a module whose name, compared so, has one of those hashes is a
  component the feature uses, and the relationship cites that line. No text is kept.
- **What is not known** is a claim: `unknown` when no design document or no entry point is
  recorded for a feature; an inference citing a heading of open questions (未決事項, 課題, open
  questions).
- **Status.** Everything is an inference: a name says what a document is about, not that the
  system does it (0.8 for a feature, its documents and parts, 0.9 for an entry point, 0.6 for a
  component named). Learning never asks about them (ADR 0012).
- **Fresh.** They are records like any: an update records them again from what changed and writes
  what a full rebuild writes (a test edits headings, deletes and renames documents and adds a
  line that names a component). A generated description of a feature is stale when what it cites
  changed (ADR 0027).
- **What may be sent.** A feature is named to a model (in the facts of the project, or as a task
  of its own) only when every piece of its evidence is of a source that opted in to
  `agentExtraction`. The facts of ADR 0027 (names of projects, capabilities and components) are
  still given from every source: open point 4.

**Flagged for the owner**: a domain that reads the names of documents for what they are about is
new; it reads names and headings, which are metadata, and nothing of what a document says.

### 6. The map: the Overview, the command line, the server, Markdown

- **The Overview**, when the index records features: the generated summary, what the READMEs at
  the top say the project is for (records, with their sources), the map of features (a card for
  each, by category, the categories of most features first: its name and categories, one line of
  its entry points, parts and the components named, its generated description, and folded, the
  rows of entry points, parts, documents, components and what is not known, each saying "not
  recorded" when empty), the foundations, then the architecture, and only then the repositories,
  where what the READMEs list is "what the repository holds and how to use it". An index without
  features shows the Overview as before.
- **`atlas features [<name>]`** prints the map, and the `features` tool of `atlas mcp` returns
  what the command prints with `--json` (a test compares them).
- **`atlas export --format feature-map --out <dir>`** writes `README.md` (an index) and a Markdown
  file for each feature, with its generated description marked as generated. What a person writes
  outside the generated block of a file is kept when it is written again; nothing is written
  through a link.
- **A kind of explanation, `feature`**, one for each feature, from the overview, purpose, users
  and lists of its documents: what it lets a user do and who uses it, in one to three sentences.

### 7. The Overview is graded in a browser

`ground-truth/overview-rubric.json` asks four questions a newcomer has three minutes for: what the
service is, who uses it, five main features, roughly how it is built. `tests/e2e/overview.ts`
reads the Overview as a browser draws it, as far as 2,500 characters, and writes a picture of the
first screen and the whole page. With no generated text, the fixture went from 3 of 4 (no feature
named) to 4 of 4. `pnpm overview:check <explorer.html> [rubric]` does the same for any explorer
file; for a project without a rubric, a person grades the picture.
`integrations/summarize/check-big-picture.sh` runs the fixture through a real program, after
asking, and scores the kept sentences against the rubric (`internal/tools/bigpicture`).

## What other work has to know

- `agent.Explain` returns an `Outcome` (why, the category, every attempt) in place of the reason
  and the prompt. `agent.Ask` takes the JSON out of what surrounds it for every caller (claims,
  questions, the evaluation harness): an answer in a fence is now read.
- `agent.ExplanationsFile` takes the gaps; `agent.ExplanationsForExplorer` takes them too; the
  data document's `explanations` has `gaps`, and a citation may have `quote`
  (`docs/explorer-contract.md`).
- `PlanOptions` has `Features` (the types of the records of features) and `Sources` (the sources
  that opted in). `AskOrder` has `feature` before `component`.
- The help lists `features`, and `export` names `feature-map`: four recorded outputs of `--help`
  changed by that line and their padding; the explorer page and its recorded size and hashes were
  written again. The module-instances fixture's plan went from 47,629 to 50,606 estimated tokens
  (the architecture shows a call of every component; the rule of quotes adds about 46 tokens to a
  prompt).

## Open to revisit

1. **The rules of names are the shape described.** They read `<分類>要件_<機能名>要件定義書` and
   English names of the same form. A project that names its documents otherwise records no
   feature until `featureRules` says how, and a feature named in no file name (only in a heading
   of a list) is not one. Entry points come from documents only: routes, screens and commands
   in code are not read yet.
2. **The fixture and the rules have one author.** 1.0 on the fixture says the rules read what they
   were written for.
3. **The grade of the Overview is lexical.** It says a reader can find the words in the first
   2,500 characters, not that they understand them; the real check is a person looking at the
   picture.
4. **Facts of other sources.** The facts of a prompt still name projects, capabilities and
   components of sources that did not opt in, as ADR 0027 did; only features are filtered.
5. **No real model was asked** here; the 8 failures of the owner's run are not reproduced, only the
   kinds of answer that could cause them.
