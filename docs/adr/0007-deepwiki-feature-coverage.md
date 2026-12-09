---
id: adr-0007
date: 2026-11-27
---

# ADR 0007: What to take from DeepWiki

- Status: accepted
- Date: 2026-11-27

## Context

Devin's DeepWiki turns a repository into a wiki with diagrams, source links and a question box.
The owner cannot use it on work projects and private repositories: its documentation offers
private repositories only through the hosted service (S3, S4), so the code has to leave the
machine. Context Atlas is local-first and must work on private repositories.

The first version of this ADR proposed covering as much of DeepWiki as possible. The owner's
answer (2026-11-27) narrowed that: **not all of it is wanted. Take only what serves the purposes
of this project.** This version selects features by that test.

### The purposes

From the mission in the owner's specification:

- **P1 Understanding.** A person can build a correct picture of a complex project.
- **P2 Decision traceability.** A person can find why something is the way it is, and see when
  the reason is not recorded.
- **P3 Safe change.** A person or an agent can judge what a change touches before making it.

A feature enters the MVP only if it serves one of these and nothing already planned does the same
job.

### Sources

Public pages on `docs.devin.ai`, read on 2026-11-27. Only public pages of that site were fetched
(the five below, the documentation index, and a tutorial page that adds nothing to them). Nothing
about this repository was sent anywhere.

| Ref | Page                                                   |
| --- | ------------------------------------------------------ |
| S1  | `work-with-devin/deepwiki` (DeepWiki repository wikis) |
| S2  | `work-with-devin/ask-devin` (Ask Devin)                |
| S3  | `work-with-devin/deepwiki-mcp` (DeepWiki MCP)          |
| S4  | `work-with-devin/devin-mcp` (Devin MCP)                |
| S5  | `onboard-devin/index-repo` (Index a Repository)        |

The pages describe what the product offers, not how it works inside. Where this ADR says
"not documented", the pages read do not say; it is not a claim about the product. The product
itself was not used.

## DeepWiki's features

| #   | Feature                    | What the documentation says                                                                                                                                                              | Ref    |
| --- | -------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------ |
| F1  | Automatic wiki             | Repositories are indexed automatically and get a wiki with "architecture diagrams, links to sources, and summaries of your codebase".                                                    | S1     |
| F2  | Architecture diagrams      | Part of every generated wiki. How they are produced is not documented.                                                                                                                   | S1     |
| F3  | Source links               | Wiki content links to the source code it describes.                                                                                                                                      | S1     |
| F4  | Page hierarchy             | Pages have a title, a purpose and an optional parent.                                                                                                                                    | S1     |
| F5  | Automatic page planning    | Without a config file, pages come from "cluster-based planning".                                                                                                                         | S1     |
| F6  | Steering                   | `.devin/wiki.json` with `repo_notes` and `pages` (and `page_notes`). With the file present, exactly the listed pages are generated. Limits: 30 pages, 100 notes, 10,000 characters each. | S1     |
| F7  | Effort levels              | Low, medium and high generation effort, with cost rising by level.                                                                                                                       | S1     |
| F8  | Questions about code       | Ask Devin answers questions in natural language, "well-cited" and "grounded in your codebase", using the wiki.                                                                           | S1, S2 |
| F9  | Code search                | "Advanced code search" powers the answers. Not documented further.                                                                                                                       | S2     |
| F10 | Planning and handoff       | Scope a task in conversation, get a "context-rich prompt", and start an agent session from it.                                                                                           | S2     |
| F11 | Indexing and branches      | Indexes the default branch; more branches can be added; an "Indexing…" state is shown.                                                                                                   | S5     |
| F12 | Regeneration               | A wiki is regenerated on request (`generate_wiki`, or after committing the config file). Automatic refresh is not documented.                                                            | S1, S4 |
| F13 | MCP server                 | `read_wiki_structure`, `read_wiki_contents`, `ask_wiki_question`. Private repositories also get `list_wiki_repos` and `generate_wiki`.                                                   | S3, S4 |
| F14 | Questions across repos     | One question may span up to 10 repositories.                                                                                                                                             | S4     |
| F15 | Public repository service  | A free hosted site for public GitHub repositories; anyone can submit a URL.                                                                                                              | S1     |
| F16 | Private repository support | Through a Devin account and an API key. The service is hosted.                                                                                                                           | S3, S4 |

## Selection

### Taken into the MVP

None of these needs a model, and none sends anything off the machine.

| What                                                                                                                                                                                                | From     | Purpose it serves                                                                                            | Builds on                            |
| --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------- | ------------------------------------------------------------------------------------------------------------ | ------------------------------------ |
| **Overview pages as records.** The explorer's Overview and Deep Dive, already in the specification, are the wiki. Every statement shown is a record with its status and evidence link.              | F1, F4   | P1: a reading path through the project in which nothing shown is invented.                                   | graph, provenance, retrieval         |
| **Decision log and known gaps** as sections of the Overview.                                                                                                                                        | F1       | P2: every recorded decision in one place, and every missing reason listed, not hidden.                       | `entitiesOfCoreType`, retrieval gaps |
| **Structure diagram** in the explorer, drawn from typed edges. Inferred edges are drawn differently from confirmed ones.                                                                            | F2       | P1: what depends on what. P3: what a change can reach.                                                       | graph, retrieval limits              |
| **Source links.** A locator (path, lines, revision) becomes a local file link.                                                                                                                      | F3       | P2: one step from a claim to the text behind it. P3: read the source before changing it.                     | evidence records                     |
| **Metadata search** over names, descriptions, claim statements and configuration paths.                                                                                                             | F9       | P1: the way in. Without it a reader must already know an entity's ID.                                        | index                                |
| **Grounded context for a question.** Search finds seeds, retrieval builds the bundle, and the result is the bundle, its gaps and the answering rules, as CLI JSON and as the Context Bridge prompt. | F8, F10  | P2 and P3: "why is this so" and "what does this touch", answered from evidence, with what is unknown stated. | search, retrieval, evidence fetch    |
| **Code structure domain.** Directories, files and package manifests, plus import edges from replaceable extractors (next section).                                                                  | (needed) | P1: the shape of a code base. P3: which modules a change reaches.                                            | domain adapter SDK                   |
| **Indexing and updating** by explicit command, with stale evidence detected.                                                                                                                        | F11, F12 | P3: reasoning from stale data is not safe.                                                                   | index pipeline, evidence hashes      |

Two of these (the diagram and the Context Bridge) were already in the specification. DeepWiki's
contribution is to sharpen their acceptance criteria.

### Later

Each of these serves a purpose. Each is deferred because something in the MVP already does the
job, or because it needs a model.

| What                                                             | From     | Purpose it would serve             | Why later                                                                                                                          |
| ---------------------------------------------------------------- | -------- | ---------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| Local MCP server                                                 | F13      | P3: agents pull context themselves | The CLI's JSON output gives agents the same content. MCP is a second transport over it. Phase 6.                                   |
| Text search over source files                                    | F9       | P3: find uses before a change      | A reader already has `grep` and an editor. The graph's job is the structured answer.                                               |
| Symbol-level code graph (definitions, references, calls)         | F9       | P3: precise impact                 | The largest gain for P3, and the largest cost. After file-level imports have proved useful.                                        |
| Markdown and diagram text export                                 | F1, F2   | P1: read outside the explorer      | The explorer and static HTML export cover reading. Add when an agent or a review process needs the text.                           |
| Narrative summaries written by a model                           | F1       | P1: easier first read              | Needs a model, and works against P2 unless every statement is checked against a record. Opt-in, labelled, behind a citation check. |
| Answers generated by Atlas                                       | F8       | P1, P2                             | Needs a model. In the MVP the caller's own agent writes the answer.                                                                |
| Behaviour diagrams (sequence, data flow)                         | F2       | P1                                 | Needs symbol-level extraction or a model.                                                                                          |
| Semantic search                                                  | F9       | P1                                 | Needs an embedding model. Optional, local, never required.                                                                         |
| Several branches indexed side by side; questions across projects | F11, F14 | P1                                 | One index already holds several sources. More when a real project needs it.                                                        |

### Not taken

| What                                              | From | Why it serves none of the purposes here                                                                                                                                      |
| ------------------------------------------------- | ---- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Steering file (`repo_notes`, `pages`)             | F6   | It exists to direct a model that would otherwise miss parts of a large repository. Pages rendered from the graph miss nothing the index holds, so there is nothing to steer. |
| Cluster-based page planning                       | F5   | The same reason. The page structure is the graph's own hierarchy (`part_of`).                                                                                                |
| Effort levels                                     | F7   | A budget for model generation. Retrieval limits already bound everything the MVP does.                                                                                       |
| A separate, stored wiki                           | F1   | Pages are rendered from the index when they are viewed. A stored copy would be a second thing to keep in step with the index.                                                |
| Starting agent sessions                           | F10  | Atlas hands over a prompt. Running the agent is the agent's job.                                                                                                             |
| Hosted service for public repositories            | F15  | Atlas hosts nothing. Any local clone can be indexed.                                                                                                                         |
| Devin platform tools (sessions, playbooks, scans) | S4   | Not about understanding a project.                                                                                                                                           |

## The code structure domain

DeepWiki is about code, and the two fixtures so far describe infrastructure and a research study.
To serve P1 and P3 on a code base the MVP gains a domain adapter for code structure. It names no
language.

**A language-independent layer comes first.** It needs no parser:

- directories and files, connected by `part_of`;
- packages, declared by a manifest file, and the dependencies a manifest declares between
  packages in the same project. Each manifest format has its own small reader, registered like
  any other extractor.

**Import analysis is a replaceable extractor per language.** It uses the `Extractor` interface
that already exists (ADR 0006): it says which files it applies to and returns import edges, each
with the import statement as evidence. Adding or removing a language is adding or removing an
extractor. Nothing in core or in the language-independent layer changes.

How an extractor parses is its own business. Candidates, to be chosen at implementation time:

| Approach                        | For                                                    | Against                                                      |
| ------------------------------- | ------------------------------------------------------ | ------------------------------------------------------------ |
| tree-sitter grammars (as WASM)  | One mechanism for many languages; no native build step | A grammar per language to ship; import _resolution_ is extra |
| A language's own parser         | Exact for that language, including resolution rules    | One dependency and one implementation per language           |
| Line patterns for import syntax | Almost free; no dependency                             | Misses dynamic and unusual forms; lower recall               |
| An external indexer (LSP, SCIP) | Precise, symbol-level                                  | Needs the project's toolchain installed; heavier to run      |

**Not analysed is not the same as no dependencies.** When no extractor covers a file's language,
the index records that its imports were not analysed, and retrieval reports it as a gap. A reader
judging a change must never be shown "nothing depends on this" when the truth is "nobody looked"
(P3).

What a module is _for_ is not in its syntax. A description comes from a doc comment or a README
(a confirmed fact, with that text as evidence) or, later, from a model (an inference). Where
neither exists the page says so.

## Where the selected features meet the principles

| #   | Collision                                                                                                                                                                 | Resolution                                                                                                                                                                                                  |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| X1  | **Answering questions needs a model, against "no mandatory paid API" and "authorization for external transmission".**                                                     | Atlas retrieves and hands over grounded context. The model is the user's own agent. Atlas does not call a model in the MVP.                                                                                 |
| X2  | **Output read by an agent may leave the machine**, whether it arrives as CLI JSON or as a pasted prompt. Local storage does not make that local.                          | Output holds metadata and locators by default. Evidence text is included only on explicit request and only for sources the owner has authorized for agent access. Text from sources is fenced as untrusted. |
| X3  | **Agent-asserted records cannot be confirmed (ADR 0004).** For code, "what does this do" can often come only from a model, so those statements can be at most inferences. | Accepted for now. Pages show structure that was extracted deterministically as fact and mark the rest for what it is. ADR 0004 records the rule as provisional.                                             |
| X4  | **Automatic indexing against no background service.**                                                                                                                     | Indexing and updating are explicit commands.                                                                                                                                                                |

Two rules are kept for the day model-written text arrives, so that it cannot be added without
them: a statement that cites no record is dropped by a deterministic check, and **generated text
is never evidence**. Otherwise a model's summary could be cited by a later claim and come back as
a confirmed fact.

## Decision

1. Context Atlas takes from DeepWiki what serves understanding, decision traceability and safe
   change, and nothing else.
2. The MVP gains: overview pages rendered from records with a decision log and known gaps,
   sharper criteria for the structure diagram, source links, metadata search, grounded context for
   a question, and a code structure domain that names no language.
3. A local MCP server, text search, symbol-level graphs, exports and everything that needs a
   model are later.
4. A steering file, page planning, effort levels, a stored wiki, session control and hosting are
   not taken.
5. The MVP acceptance criteria M11–M14 in `docs/roadmap.md` replace the M11–M16 of the first
   version of this ADR.

## Consequences

- The MVP grows by two thin layers over the phase 1 core, a search module and one more domain
  adapter, and by sections in an explorer that was already planned. The record model does not
  change.
- There is no wiki subsystem, no wiki store and no page invalidation to build.
- Pages will be plainer than DeepWiki's prose. That is the cost of not inventing text.
- A third fixture is needed: a small synthetic code project with files in more than one language.
- Agents reach Atlas through the CLI until phase 6.

## Open to revisit

These were decided so that work can proceed. The owner has not ruled on them one by one.

1. A local MCP server is deferred to phase 6. If agents turn out to need it sooner, it is a
   transport over functions that will already exist.
2. The default for output an agent may read: metadata and locators, with evidence text only on
   request for authorized sources. The stricter alternative is nothing until a source is
   authorized.
