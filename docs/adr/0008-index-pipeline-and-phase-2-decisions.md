---
id: adr-0008
date: 2026-11-27
---

# ADR 0008: The index pipeline and the decisions of phase 2

- Status: proposed. It is implemented, because phase 2 could not proceed without these
  decisions. The owner has not reviewed it; "Open to revisit" lists what most needs a ruling.
  ADR 0010 supersedes section 1 (the package layout) and section 7 (how the CLI runs); the
  pipeline and every other decision here are carried over to Go unchanged.
- Date: 2026-11-27

## Context

Phase 2 builds the local path end to end: sources, extraction, an index on disk and a CLI. The
roadmap names eleven units of work and leaves their design open. This ADR records what was
decided while building them, including where the result differs from an earlier ADR.

No core principle changes. `packages/core` changes in one place (section 8).

## Decisions

### 1. Packages

ADR 0002 adds a package when its first consumer exists. Phase 2 adds seven.

| Package             | Contents                                                                        | Why it is separate                                       |
| ------------------- | ------------------------------------------------------------------------------- | -------------------------------------------------------- |
| `source-filesystem` | Filesystem source adapter, ignore rules                                         | Uses the Node filesystem                                 |
| `source-git`        | Git working tree adapter                                                        | Runs `git`; builds on `source-filesystem`                |
| `pipeline`          | Index pipeline, record helpers, secret scan, reference linker, Markdown reader  | The write path. Touches a source only through an adapter |
| `query`             | Search, inspection, grounded context, impact                                    | The read path. The explorer will run it in a browser     |
| `domain-docs`       | Decision records and requirements from Markdown                                 | One domain adapter per package                           |
| `domain-aws`        | HCL reader, Terraform extractor, AWS vocabulary                                 | One domain adapter per package                           |
| `domain-code`       | Code structure layer; manifest readers and import extractors under `languages/` | One domain adapter per package                           |
| `cli`               | `atlas` commands, configuration, wiring                                         | The only package that knows every other                  |

This differs from the list in ADR 0002. `pipeline`, `query`, `domain-docs` and `domain-code` were
not in it; `source-github` and `source-jira` are and do not exist yet. `pipeline`, `query` and the
domain packages are held to the lint rule that keeps `core` free of Node and network imports.

### 2. The pipeline

`runIndexPipeline` in `pipeline`, not in `core`: it needs a clock value and adapters, and `core`
stays pure. Its stages:

1. **Discover.** List each source, within `maxItems`. A source whose adapter reaches the network
   is skipped unless the caller allows it.
2. **Extract.** A document is read once, and only if an extractor applies to it.
3. **Validate.** Everything an extractor returns is checked before it is used: the schema, the
   registered types, and that each evidence record points at the document the extractor was
   given and hashes to the lines it cites. An extractor's word is not taken for a hash.
4. **Merge.** Identical records are one record. Two evidence records with the same locator,
   revision and hash are one pointer, whatever note each carries. Two different records under one
   ID are both dropped, with everything that refers to them: neither can be trusted to be the
   one a reference means.
5. **Link.** Linkers run in order over everything accepted so far.
6. **Redact** detected secrets (section 4), then **prune** what no longer resolves.
7. **Check.** The result must build into a graph and must hold no detected secret.

A **linker** is a pass over the whole project, for what one document cannot know: which other
documents and entities exist. It adds records and cannot change or remove one. Core's `Extractor`
stays per document. Directories, packages, imports and references are linkers.

The pipeline, not the extractor, stamps `createdAt`, `updatedAt` and `capturedAt`. A record that
did not change since the previous index keeps its timestamps, so indexing an unchanged project
rewrites the same bytes.

The report says what was skipped and dropped by code and by ID. It never repeats text from a
source or from an error, and it redacts IDs and paths, because a record is often reported
exactly because it was rejected.

`atlas index` rebuilds the whole index. Records that no extractor produced are not carried over.
Nothing in phase 2 can create such records, so nothing is lost today; phase 5 must decide what
happens to them.

### 3. IDs

IDs come from natural keys, as ADR 0000 (A7) says. In detail:

- A key that is already valid ID text is kept. Anything else is sanitized and given a
  fingerprint of the original. A key never contains `#`, which introduces a line range.
- A relationship ID states the length of its first entity ID, so two different edges cannot
  produce one ID however their entity IDs are spelled.
- Terraform records carry the directory of their module, as in
  `resource:infra/aws_db_instance.orders`. An address is unique only within a module, and a
  repository usually has several, often with the same addresses per environment.
- Decision records are numbered within one set of records, and a repository can hold several.
  A set at the top of the source keeps the short form (`decision:adr-0003` for
  `docs/adr/0003-...`); any other is named by where it is
  (`decision:services/api/adr-0003`). Indexing this repository showed why: its own records and
  those of its fixtures share numbers, and all of them were dropped as collisions.
- IDs do not carry the source. Two sources that produce the same key collide; the collision is
  reported and both records are dropped. One filesystem or Git source per index is the supported
  shape for now.

### 4. Secrets

The pipeline never lets a detected secret reach the index. A secret in a text field is replaced
with a marker. A secret in an identifier or a path cannot be rewritten, so the record is dropped.
A last scan runs before the file is written. Detection is by pattern: known token formats,
private key blocks, credentials in URLs, and values assigned to a secret-sounding name.

Two layers come before it. The filesystem adapter never lists or reads files that commonly hold
credentials, and a caller cannot remove those patterns. The Terraform extractor does not copy a
value that spans lines, or whose name or text mentions a secret-like word, into a claim; it
states where the value is.

Redaction was chosen over refusing to save. One secret-shaped string in a test fixture would
otherwise make a repository impossible to index.

### 5. Import extractors

ADR 0007 says an import extractor "uses the `Extractor` interface that already exists" and
"returns import edges". The implementation differs:

```ts
interface ImportExtractor {
  extractorId: string;
  appliesTo(path: string): boolean;
  findImports(content): ImportStatement[]; // specifier and line
  resolve(statement, fromPath, project): ImportResolution; // file, external or unresolved
}
```

Resolving an import needs the list of files and packages of the project, which a per-document
extractor does not have. The layer turns what an extractor returns into edges and evidence, so
every language yields the same records and the gap claims are in one place. Adding or removing a
language is still adding or removing one object, and nothing in `core` or in the layer changes.

Of the parsing approaches ADR 0007 lists, line patterns were chosen for both extractors: no
dependency, and enough for static imports. Comments and strings are blanked first. What is
outside the project is not recorded. What should be inside and is not found, including path
aliases, becomes an `unknown` claim on the importing file.

### 6. What backs a directory

A directory is backed by the first file under it, and a package by a line of its manifest. That
proves they exist and gives every statement a locator. It does not make them the author of that
text, so the reference linker is told which types are located by a document without being what
the document says (`typesWithoutText`).

### 7. The CLI

- It runs from the TypeScript sources through Node's type stripping. ADR 0001 expected an emitted
  build with the CLI. None is needed while nothing is distributed, so none was added.
- Every command prints text for people or one JSON document with `--json`. Output names files
  relative to the project.
- Output an agent reads is a transmission (ADR 0007, X2). It holds metadata and locators. The
  text behind them is quoted only with `--evidence-text`, only for sources configured with
  `agentAccess`, and marked as untrusted.
- Configuration lives in `.atlas/config.json`, next to the index, in a directory that ignores
  itself. It is the one place a local path is written.

### 8. The change to core

`retrieveContext` takes `direction`: `incoming` follows only edges that end at an entity,
`outgoing` only edges that start at it, and `both`, the default, is what it did before. The
roadmap planned this. Nothing else in `packages/core` changed.

### 9. The ground truth

- The AWS ground truth held three of the twenty properties in the fixture's Terraform. It now
  holds every resource, property and variable, and the references between them, written from a
  hand-made table, so that precision can be measured and not only recall.
- Its Terraform IDs moved to the module-directory form (section 3).
- A third fixture, a synthetic code base in three languages, was added, as ADR 0007 requires.
- Each fixture has `search-queries.json`: twenty queries written before the search was.

### 10. The Git adapter

It reads the working tree, not the committed tree, because that is what a reader opens. A file's
revision is the commit of HEAD, with `+dirty` when the file differs from it. Commit messages are
listed as documents so that a message can be cited; only the message is read, never the author.

A repository's own configuration can make Git run programs (a file system monitor, a filter
driver, a signature checker). A repository handed over as an archive carries that configuration,
so it is treated as input. The adapter forces those settings to harmless values, empties every
filter driver before it compares a file with the index, and refuses the repository if it cannot
read which drivers exist.

## Consequences

- An index of a real project is larger than the hand-written fixtures suggested: every property
  and every file is an entity with its own evidence.
- A file under a Git filter, such as one stored with LFS, may be reported as changed when it is
  not.
- The Markdown and HCL readers are written here and are not full parsers. Each says so in its
  file. A dependency would be more exact and is one more thing to audit.

## Open to revisit

1. **Retrieval defaults.** With one evidence record per property, the default `maxEvidence` of 20
   is reached quickly: the deep-dive test now uses exactly 20. The owner may want a higher
   default before M4 is measured.
2. **Redact or refuse** (section 4).
3. **IDs without the source** (section 3). Adding it later changes every ID.
4. **A decision record with no status** becomes an `inference`, not a confirmed decision. Many
   real records state no status.
5. **Impact follows incoming edges only.** A property's own resource is therefore not listed as
   affected by a change to the property.
6. **`agentAccess` is per source and off by default**, as ADR 0007 proposed.
