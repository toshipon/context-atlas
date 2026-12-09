---
id: adr-0009
date: 2026-11-27
---

# ADR 0009: The explorer, the Context Bridge and the decisions of phase 3

- Status: proposed. It is implemented, because phase 3 could not proceed without these
  decisions. The owner has not reviewed it; "Open to revisit" lists what most needs a ruling.
- Date: 2026-11-27

## Context

Phase 3 builds the explorer: an Overview and a Deep Dive rendered from records, a structure
diagram, search, the Context Bridge prompt and a static HTML export. The roadmap lists nine units
and leaves their design open.

While the work was under way the owner decided that the index, search and the command line move
to Go, and that the explorer stays in TypeScript because it runs in a browser. That decision
shapes most of what follows.

No core principle changes. The index format does not change. `packages/core` changes in one
place (section 9).

## Decisions

### 1. The explorer is a file, not a server

ADR 0000 (B5) preferred a static page opened from disk over a local server. That is what was
built. `atlas explore` writes one HTML file; a browser opens it with `file://`. There is no
process to keep running, no port, and nothing for another site to send a request to.

The cost: a file cannot ask the command line for anything after it is written. Whatever a reader
may want has to be in the file or computed in the browser from what is in it.

### 2. The explorer stands on its own

The explorer reads one JSON document and imports nothing from `core`, `pipeline` or `query` at
run time. An architecture test enforces it. `docs/explorer-contract.md` describes the document
and is the specification for whatever writes it next.

Three things must be computed in the browser, because a reader chooses them after the file is
written: a bounded context around an entity, a search, and a prompt for a question. Each is a
pure function in `packages/explorer/src`:

| Function            | Returns                            | Held to                           |
| ------------------- | ---------------------------------- | --------------------------------- |
| `contextFor`        | what `atlas context --json` prints | `groundedContext`, 510 contexts   |
| `searchEntities`    | what `atlas search --json` reports | `searchIndex`, 60 curated queries |
| `buildBridgePrompt` | the prompt text for such a context | stored input and output files     |

`contextFor` and `searchEntities` are second implementations of a walk and a ranking that
`core` and `query` already have. That is duplication, accepted knowingly: the first
implementations are about to be rewritten in another language, and the browser needs its own in
any case. The conformance tests are what keeps two implementations one behaviour. They compare
with the TypeScript read path today; the stored documents let them compare with any other
tomorrow.

What needs the rules of the index is not repeated in the browser. Which records are gaps, and
the answering rules, are worked out by the writer and put into the document.

### 3. No framework, no graph library

ADR 0001 deferred React, Vite, Cytoscape.js and Playwright to this phase. Only Playwright was
installed.

- **Views** are functions from the data to a tree of elements and text (`vnode.ts`).
  The client turns a tree into nodes with `createElement` and `createTextNode`. A framework would
  do the same with more code to audit, and the tree gives the tests something to read without a
  browser.
- **The diagram** is laid out by this repository: columns by distance from the seeds, in the
  order of the walk, drawn as SVG. Cytoscape.js would add pan, zoom and better layouts, and its
  own size to every exported file (not measured here). A view that is bounded at 40 entities
  does not need them yet.
- **The bundle** is made by `rolldown`, which the test runner already installs, so no package
  was added to the lock file for it. The built page is 64 kB.

### 4. What a page may state

Everything a page says about the project goes through one view (`statementView`): the record's
ID, its status in words, and where its evidence is, or the mark that none is recorded. An inline
link to an entity carries the entity's status. Nothing else on a page is about the project: the
rest is headings, counts and the explorer's own explanations of what a status or a gap means.

No text is written by a model, and none is generated from templates that state facts. The
Overview is plainer than a wiki for it (ADR 0007 said it would be).

### 5. Untrusted text on a page

Text from a source becomes a text node or the value of an attribute on a fixed list, and nothing
else. Element and attribute names come from fixed lists; `script`, `style`, `img`, `iframe` and
every `on…` attribute are not on them. A link may lead to a page of the explorer or to a
relative file; a scheme, a host or a leading slash is refused.

The page's content security policy is `default-src 'none'` with the one script and the one style
sheet allowed by hash. So even a flaw in the rules above could not load a script, an image or a
style, or open a connection. The browser test checks that a connection and an injected script
are refused.

### 6. What a file holds

- **Metadata and locators only**, by default, for `explore` and `export` alike (ADR 0000, B4).
- **No content hash.** A hash of a short line can be guessed back to the line. The explorer has
  no use for it.
- **Evidence text only on request** (`--evidence-text`), only for a source configured with
  `agentAccess`, at most 2000 texts of at most 4000 characters, with detected secrets redacted.
  The same switch as the command line's, because a prompt built on the page carries what the
  page holds, and a prompt is a transmission (ADR 0007, X2).
- **Local source links only from `atlas explore`**, as relative URLs, and only for a source
  inside the project directory. The file never says where anything else on the machine is. An
  export has no links: it is meant to be moved.
- **Secrets.** The index is scanned again when it is loaded, before a file is built from it.
  Text quoted as evidence is redacted as it is read.

Two commands, not one with a switch: the two files differ in where they may go, and the default
of each should be safe for that.

### 7. The Context Bridge prompt

The prompt is a pure function of the context JSON. Its construction is in
`docs/explorer-contract.md`. The decisions behind it:

- **Everything from a source is inside one fenced block, IDs included.** An ID is restricted to a
  small character set, and a path can still spell an instruction.
- **The fence is closed by construction, not by a random marker.** The block is JSON, and the
  characters of the markers are written as escapes in it. A marker cannot occur in the block
  whatever a source says, and the prompt is the same text for the same context, so it can be
  kept as a file and compared.
- **Format characters are escaped too**, so that text cannot hide from the person who reads a
  prompt before sending it.
- **Rules, gaps and retrieval instructions are outside the block**, as the function's own words
  and numbers. The prompt tells an agent how to get more with the command line instead of
  carrying more.
- **The context is the default bounded walk** (depth 2, 50 entities, 20 evidence, 8000 tokens).
  The Deep Dive of an entity shows the same walk, so what a reader sees is what the prompt
  carries.

Fencing decides where injected text ends up. It does not decide what a model does with it. No
model is called in this repository, so that is not measured (phase 6).

### 8. Browser tests are not part of `pnpm check`

`pnpm e2e` runs the explorer in Chromium through Playwright. It needs a browser that
`pnpm install` does not fetch (`pnpm exec playwright install chromium`), so a clean clone can
run `pnpm check` and cannot run `pnpm e2e` without that step. What can be tested without a
browser is: the trees of every page, the diagram's data and the prompt are tested in
`pnpm check`. The CI workflow has a second job for `pnpm e2e`; it has not run (CI is not running).

### 9. Changes outside the explorer

For whoever ports the read path, everything phase 3 changed in `core`, `query` and `cli`:

| Where                                  | Change                                                                                                                                      |
| -------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| `core/src/retrieval.ts`                | `gapsOf(graph, records)` is exported. It is the gap rule that `retrieveContext` had inline. The output of `retrieveContext` is unchanged.   |
| `query/src/explorer-document.ts`       | New: `explorerDocument` writes the data document.                                                                                           |
| `cli`: `atlas explore`, `atlas export` | New commands (`commands/explore.ts`).                                                                                                       |
| `cli`: `atlas context --evidence-text` | **Behaviour change.** A detected secret in a quoted text is now redacted. Before, a line that was redacted in the index was quoted in full. |
| `cli/src/evidence-text.ts`             | Quoting evidence is one function for `context` and for the explorer, in batches of 100.                                                     |
| `cli/src/command.ts`                   | `USAGE` moved here from `main.ts`, which removed an import cycle. No behaviour change.                                                      |
| `source-git`                           | `NOT_A_FILE_PREFIX` (`.git/`) is exported, so that commit messages get no file link.                                                        |

The index format (`schemaVersion: 1`) is unchanged.

### 10. Phase 2 decisions

All decisions of ADR 0008 stand. One of its open points was touched: with the default
`maxEvidence` of 20, the Deep Dive of the backup retention property uses exactly 20 evidence
records and omits none. The default was kept. A project with more evidence per neighbourhood
will see `maxEvidence` among the cut-offs on the page, which is the intended behaviour.

## Consequences

- Two implementations of the walk and of the ranking exist until the Go read path replaces the
  TypeScript one. A change to either must be made in both, and the conformance tests fail until
  it is.
- A page states less than a reader may want: no summary, no explanation in prose. What is not a
  record is not there.
- An exported file is as sensitive as the index it was made from, minus the hashes. Names,
  descriptions and statements are short pieces of source text.
- The whole index is in the file and is drawn by the browser. A project with tens of thousands
  of entities will make a large file and slow pages. Nothing was measured on such a project.
- Line numbers of a locator are shown, and a `file://` link cannot jump to them.

## Open to revisit

1. **No graph library** (section 3). Pan, zoom and a better layout may be worth the size once
   real projects are drawn.
2. **Evidence text in a file is tied to `agentAccess`** (section 6). A separate setting for
   "may be shown to people" would be looser for exports that no agent reads.
3. **`atlas export` writes with mode `0600`.** Safe, and one more step for someone who shares the
   file through a web server.
4. **The answering rules travel in the data document.** A prompt takes them from there and puts
   each on one line. Whoever can rewrite the document can rewrite them; so can whoever can
   rewrite the script next to it.
5. **Local source links only inside the project directory** (section 6).
6. **Duplication of the walk and the ranking** (section 2), until the Go read path exists.
