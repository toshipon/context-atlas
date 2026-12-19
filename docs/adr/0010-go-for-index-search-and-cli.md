---
id: adr-0010
date: 2026-11-27
rules:
  - id: core-imports
    quote: '`internal/core` | `packages/core` | the three above; no file, network, clock'
    subject: internal/core
    attribute: imports
    op: in
    value: [internal/jstext, internal/jsonx, internal/schema]
  - id: storage-imports
    quote: '`internal/storage` | `packages/storage-json` | `core`, `os`'
    subject: internal/storage
    attribute: imports
    op: in
    value: [internal/core]
  - id: query-imports
    quote: '`internal/query` | `packages/query` | `core`'
    subject: internal/query
    attribute: imports
    op: in
    value: [internal/core]
---

# ADR 0010: Go for the indexer, the queries and the CLI

- Status: accepted (the owner decided the move on 2026-11-27; the details below are this ADR's)
- Date: 2026-11-27
- Supersedes: ADR 0001 for everything except the explorer; ADR 0002 and section 1 of ADR 0008
  (the package layout); section 7 of ADR 0008 (how the CLI runs).
- Relates to: ADR 0009 (the explorer and the Context Bridge), whose two commands are ported here.

## Context

Phases 0 to 2 were written in TypeScript. The owner decided to move the indexer, the retrieval,
search and impact queries, the source and domain adapters and the `atlas` command line to Go: a
lighter and faster tool that is one file to hand over, with no Node and no pnpm on the machine
that runs it. The browser explorer (phase 3) stays TypeScript.

No core principle changes. Local-first, read-only sources, no telemetry, status and provenance on
every assertion with `EVIDENCE_RULES`, bounded retrieval, the secret scan before saving, source
text as untrusted data, no domain knowledge in core and a code layer that names no language: each
is carried over with the test that enforces it.

## Decisions

### 1. One module, internal packages

One Go module at the root of the repository, `github.com/toshipon/context-atlas`, with no
dependency outside the standard library. Everything is under `internal/`, so nothing is an API
anyone can import, and a package boundary costs a directory and nothing else.

| Go package                                       | Replaces                                      | May import                               |
| ------------------------------------------------ | --------------------------------------------- | ---------------------------------------- |
| `internal/jstext`                                | (the JavaScript string semantics the TS used) | standard library                         |
| `internal/jsonx`                                 | `JSON.parse`, `JSON.stringify`                | `jstext`                                 |
| `internal/schema`                                | Zod                                           | `jstext`, `jsonx`                        |
| `internal/core`                                  | `packages/core`                               | the three above; no file, network, clock |
| `internal/storage`                               | `packages/storage-json`                       | `core`, `os`                             |
| `internal/sourcefs`, `internal/sourcegit`        | `source-filesystem`, `source-git`             | `core`, `os`, `os/exec` (git only)       |
| `internal/pipeline`                              | `packages/pipeline`                           | `core`; a source only through an adapter |
| `internal/query`                                 | `packages/query`                              | `core`                                   |
| `internal/domaindocs`, `domainaws`, `domaincode` | the three domain packages                     | `core`, `pipeline`                       |
| `internal/explorerpage`                          | the explorer page the CLI carried             | `jsonx`; embeds one built file           |
| `internal/cli`, `cmd/atlas`                      | `packages/cli`                                | everything                               |

Four more packages hold no rule of the product: `internal/jsmath` (`Math.log` and `Math.round`
as Node computes them), `internal/memsource` (a source held in memory, for tests),
`internal/paritytest` (reads the recorded vectors) and `internal/tools/readpath` (a program
that only the explorer's tests run, section 4).

The rules in the last column are tests (`internal/archtest`): `core`, `pipeline`, `query` and the
domain packages import no `os`, `net`, `os/exec`, `time` or `syscall`; `core` and the code
structure layer name no domain, source system, language or file format. They replace the ESLint
rule and the architecture tests of the TypeScript workspace.

Three small packages exist only because JavaScript and Go disagree about text, and the index is
defined by what the TypeScript implementation wrote:

- `jstext`: a string's length and order in UTF-16 code units, `trim` and `\s` with JavaScript's
  set of white space, `toLowerCase`, decoding a file as a `TextDecoder` does, and a translation of
  the regular expressions the TypeScript used into RE2 syntax.
- `jsonx`: JSON read into values that keep the order of an object's keys, and written exactly as
  `JSON.stringify` writes it (escapes, numbers, two-space indent).
- `schema`: declarative schemas with Zod's rules for which checks run after which failure, its
  order of issues and its messages, because those messages are what `atlas` prints when a
  configuration, an index or a request is invalid.

### 2. The shared contract

The explorer and the Go implementation agree on two things and share no code.

1. **The index file.** `schema/atlas-index.schema.json` and `schema/domain-definition.schema.json`
   are JSON Schema (2020-12). They were generated from the Zod schemas with `z.toJSONSchema`
   before those were removed. The Go schemas generate the same documents, and a test fails when
   they differ, so the file in the repository is what the Go implementation enforces. They are
   for whoever reads an index with another tool; the explorer does not read the index file.

   JSON Schema cannot state four rules, and the Go implementation enforces them as the Zod
   schemas did: the evidence each status needs and that an agent cannot confirm
   (`EVIDENCE_RULES`); unique evidence and subject IDs; text without control, format, private-use
   or separator characters and not blank; a locator path that is source-relative. They are listed
   in the `description` of the schema files.

   The canonical serialization is unchanged (ADR 0003): collections sorted by ID in UTF-16
   code-unit order, keys sorted, two-space indent, a final newline.

2. **The output of `atlas <command> --json`.** One JSON document, with keys in the order the
   TypeScript CLI wrote them. The golden files (section 3) are its specification by example.

What the explorer reads is defined by phase 3 in `docs/explorer-contract.md`, and is two things
more:

3. **The explorer data document.** `query.ExplorerDocument` writes it. The documents of the three
   fixtures are kept in `packages/explorer/test/golden/`; a Go test holds the Go code to those
   files byte for byte, and the explorer's own tests read them.
4. **The built page.** The explorer is built into one HTML file with one place for the data.
   The command line embeds that file (`internal/explorerpage/explorer.template.html`) and fills
   it. The file is a build product kept in Git, which is the price of a Go module that builds
   without Node: `pnpm explorer:build` writes it, and a test of the explorer fails while it is
   not what the sources build. The owner decided on review to keep it in Git; the alternative
   was a Go build that needs `pnpm explorer:build` to have run first.

### 3. How parity is verified

The TypeScript implementation is the reference: `0bfaffe` for phases 0 to 2, and the phase 3
branch on top of it for `explore`, `export` and the redaction of quoted text. It was made to
record what it does:

- **CLI goldens** (`testdata/parity/cli/`). Seven scenarios: each of the three fixtures indexed
  through the filesystem adapter and through the Git adapter (a repository built with fixed
  authors and dates, so its commit IDs are fixed), and one scenario of wrong usage, broken
  configurations, broken indexes and secrets. A scenario is a script of file changes, Git commands
  and `atlas` invocations with a fixed clock: 1,819 invocations, each with its exit code, standard
  output and standard error, the SHA-256 of the index after every `atlas index`, and the SHA-256
  of the explorer file after each of the 64 `explore` and `export` that write one. The Go test
  replays each script against the Go CLI and compares bytes. Long repetitive output (one `inspect`
  per entity) is stored as a SHA-256 of the output.
- **Function vectors** (`testdata/parity/vectors/`). For the functions where the two languages
  are most likely to disagree (text cleaning, IDs and fingerprints, the secret patterns, the
  Markdown and HCL readers, both import extractors, tokenizing and scoring, the ignore matcher,
  `Math.log`), the TypeScript functions were run over the fixture files, the files of this
  repository and generated variations of them, and inputs and outputs were recorded.
- **Generated projects.** 250 small projects put together from fragments by a seeded generator,
  indexed whole by both: the same index and the same report for each.
- **This repository.** The tree of `0bfaffe` indexed by both implementations gives the same bytes
  through the filesystem adapter (946,448) and through the Git adapter (977,885); the SHA-256 of
  each is pinned in a test.
- **The explorer.** Its tests compared what it works out in the browser (a context for every
  entity of every fixture under six sets of limits, the ranking of every curated query) with the
  TypeScript read path. The same tests now compare it with the Go read path, and passed against
  both before the TypeScript packages were removed.
- **The tests.** The test files of the removed packages and the removed files of
  `tests/integration` were ported to Go, file by file: 39 files with about 490 declared cases.
  The Go tests are 161 functions, counting those of the packages only Go has; a function often
  holds several of the original cases as a table or as a run of assertions. No tool checked
  that each case has its counterpart. The measured numbers of the roadmap (M1, M2, M8, M9,
  M13, M14) are asserted with the same values.

Every vector generator was run once more on the merged tree before it was removed, and wrote
the files that are stored. Intentional differences are listed in section 7.

### 4. What stays TypeScript

The explorer (`packages/explorer`), which runs in a browser, and its tests. It imports no other
package of the repository and reads one JSON document. The TypeScript packages that the Go code
replaces are removed in the same change, so that there is one implementation of every rule.
No TypeScript schema package is kept: the explorer describes the document it reads in its own
types, and is tested with the documents the Go code writes.

The explorer works a context and a search out by itself, so it holds a second implementation of
the walk and of the ranking (ADR 0009). Three test files under `tests/integration` hold it to
the Go one. They run real programs, built once per test run from this repository: `atlas`, and
`internal/tools/readpath`, which answers with the data document, contexts and searches for a
fixture or for a small project it indexes. `pnpm check` therefore needs the Go toolchain.

### 5. Build and distribution

- `go build ./cmd/atlas` gives one statically linked binary (`CGO_ENABLED=0`), 5.1 MB for
  macOS on arm64, with the explorer page inside it. It needs nothing at run time; a Git source
  needs `git` 2.31 or later on the path, as before.
- `go.mod` names the Go version; the toolchain is the only thing to install. There is no
  `go.sum`, because there is no dependency. `staticcheck` is the one tool outside the Go
  distribution; CI runs a fixed version of it and it is not a dependency of the module.
- `-trimpath` keeps the paths of the build machine out of the binary.
- Nothing is released. Publishing binaries, a Homebrew formula or `go install` from a public
  path needs the owner's authorization, like any publication. Cross-compiling
  (`GOOS`/`GOARCH`) is a build flag, with no C toolchain needed, and is not set up in CI yet.

### 6. No cgo, and no tree-sitter

Tree-sitter's runtime and its grammars are C. Using them from Go means cgo: a C toolchain to
build, no simple cross-compilation, a larger attack surface in the process that reads untrusted
files, and one grammar to vendor and audit per language. That gives up most of what the move to
Go is for.

Nothing needs it today. ADR 0008 (section 5) chose line patterns for both import extractors, and
they are ported as they are. An import extractor stays a replaceable unit behind one interface,
so a parser can be added for one language without touching the layer. If symbol-level analysis
is wanted later, the order of preference is: a parser from the standard library where one exists
(`go/parser` for Go sources); a pure-Go parser for the language; tree-sitter grammars compiled to
WebAssembly and run by a pure-Go runtime, which keeps the binary static and the parser sandboxed;
and cgo last. Each is a new dependency and needs its own ADR.

### 7. Intentional differences from the TypeScript implementation

Everything else is the same bytes.

| Where                                                | TypeScript                                                                                  | Go                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | Why                                                                                                                                                                                                                                                                              |
| ---------------------------------------------------- | ------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `atlas doctor`, check `runtime`                      | `Node 24.x`, failed below 24                                                                | `Go 1.x`, always ok                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | There is no runtime to check.                                                                                                                                                                                                                                                    |
| A source whose root is outside the project directory | Read like any other                                                                         | Refused by every command that reads the configuration (`source_outside_project`), before a source is opened. Links are followed before the test, and a root that cannot be resolved counts as outside. `atlas doctor` has a failed check `source-root:<id>` that gives the reason                                                                                                                                                                                                            | The configuration is a file in the project, and a project can come from someone else. It could point `atlas` at any directory its user can read, and with `agentAccess` have the text quoted. Decided by the owner on review.                                                    |
| An index file that cannot be opened (no permission)  | The error is not caught                                                                     | `invalid_index`                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | A command line should say what is wrong.                                                                                                                                                                                                                                         |
| Regular expressions                                  | A backtracking engine                                                                       | RE2: linear time                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | Standard library; a pattern cannot be made slow. Lookarounds and back-references are code.                                                                                                                                                                                       |
| Characters outside the BMP in a pattern              | Counted as two (UTF-16) where a pattern counts length                                       | Counted as one                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | RE2 works on code points. Lengths the schema checks are still UTF-16.                                                                                                                                                                                                            |
| Unicode tables                                       | Those of the Node release                                                                   | Those of the Go release                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | A character assigned between the two versions may be classified differently.                                                                                                                                                                                                     |
| An unpaired surrogate in JSON (`\ud800`)             | Kept                                                                                        | Replaced with U+FFFD                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | A Go string is UTF-8. The schema rejects both in stored text.                                                                                                                                                                                                                    |
| A file whose name is not UTF-8                       | Listed under the name Node gives it, with U+FFFD in place of the bytes                      | Not listed                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | That name is not the name of the file, so it cannot be a locator.                                                                                                                                                                                                                |
| The logarithm in a search score                      | `Math.log` of the machine's Node                                                            | One computation on every machine, equal to Node on arm64 for all 2,236 recorded values                                                                                                                                                                                                                                                                                                                                                                                                       | The vectors were recorded on arm64, where the compiler fuses a multiplication and an addition; the Go code does so explicitly. Node on another architecture was not checked and may differ in the last bit.                                                                      |
| Reading a file of a directory source                 | The real path is resolved and compared with the root, then the file is opened               | Every segment is opened beneath the root without following a link, and the file opened is checked to be the one listed                                                                                                                                                                                                                                                                                                                                                                       | Closes the window between the check and the read. The spelling of a path must be the one the directory holds, also on a file system that ignores case.                                                                                                                           |
| Text cut to a limit next to a detected secret        | The cut could leave the start of a secret, which the patterns then no longer matched        | Cut before the secret; an identifier is redacted before it is cleaned                                                                                                                                                                                                                                                                                                                                                                                                                        | A secret must not survive because it was cut. Found by review of the port; the reference has the gap.                                                                                                                                                                            |
| HCL with strings nested very deep                    | Recursion until the stack of the engine ends; caught, `extractor_error`                     | A limit of 10,000 levels; `extractor_error`                                                                                                                                                                                                                                                                                                                                                                                                                                                  | In Go a stack overflow ends the process and cannot be caught. The depth at which the two give up differs.                                                                                                                                                                        |
| `git` on a repository with a promisor remote         | Git could fetch a missing object, and with it run what the repository's configuration names | No remote is ever contacted: `GIT_NO_LAZY_FETCH`, no allowed protocol, no askpass, no credential helper, no `core.sshCommand`                                                                                                                                                                                                                                                                                                                                                                | A repository handed over as an archive carries its configuration. Found by a test written for the port; the reference has the gap.                                                                                                                                               |
| The cheap test before the secret patterns            | A case-insensitive pattern                                                                  | A scan for the same marks                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | Half of the time of indexing was spent there. A test holds that it never rules out text a pattern matches.                                                                                                                                                                       |
| The look of the explorer page                        | The page of phase 3                                                                         | The page with the design of `docs/design.md`. The size and the SHA-256 of the file after each of the 64 `explore` and `export` were recorded again (100 lines of `testdata/parity/cli`); nothing else in the records changed, and the data document in the file is the same.                                                                                                                                                                                                                 | The owner asked for the design.                                                                                                                                                                                                                                                  |
| What an explorer file holds                          | The index, the vocabulary, the gaps, the answering rules                                    | The questions of the project too, written with the key of the learner's file, and a page with a Learning mode (ADR 0012). The size and the SHA-256 of the file after each of the 64 `explore` and `export` were recorded again; nothing else in the records changed.                                                                                                                                                                                                                         | Phase 4. The explorer asks the questions `atlas quiz` asks.                                                                                                                                                                                                                      |
| The explorer page                                    | Built from its sources at every `explore`                                                   | Embedded, built ahead                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | The command line has no bundler.                                                                                                                                                                                                                                                 |
| Messages for an invalid request                      | Zod's                                                                                       | The same text, for the checks the schemas use                                                                                                                                                                                                                                                                                                                                                                                                                                                | The mini-validator covers what the schemas use, not all of Zod.                                                                                                                                                                                                                  |
| `atlas index` of a source that cannot be listed      | The source is marked `inaccessible`, an index without it is written, exit 0                 | The command ends with `source_unavailable`, exit 1, and writes nothing (ADR 0016). So does one whose credential is refused (ADR 0013, section 11)                                                                                                                                                                                                                                                                                                                                            | An index that silently lost a source was taken for the state of the project. 11 of the 514 recorded steps of the `errors` scenario were recorded again: the two that index a project whose root is not there, and the nine after them, which now see a project without an index. |
| The help text                                        | Ten commands                                                                                | Twelve: `atlas mcp` (ADR 0011) and `atlas quiz` (ADR 0012) were added after the port, and the four recorded help outputs were recorded again each time                                                                                                                                                                                                                                                                                                                                       | A new command is a change of behaviour made on purpose. Nothing else of the recorded output changed.                                                                                                                                                                             |
| What `atlas index` and `atlas status` print          | A report of what was found                                                                  | The same report, and how the documents were worked through: a line and an `update` object from `index`, a line and an `indexing` object from `status` (ADR 0014). `index` takes `--full` and `status` takes `--changes`, so the usage text changed too. 112 invocations print something else than before, the eight of the next row among them, and were recorded again. No recorded index changed: 34 of the 42 index runs whose index is recorded are now updates and write the same bytes | An update must be seen to be one.                                                                                                                                                                                                                                                |
| The adapters and domains a message lists             | `filesystem`, `git`; `docs`, `aws`, `code`                                                  | Also `github`, `jira` and `tracker` (ADR 0013), in the eight invocations that print a list of them                                                                                                                                                                                                                                                                                                                                                                                           | They exist now.                                                                                                                                                                                                                                                                  |
| The revision of an evidence record                   | What the extractor wrote                                                                    | What the document was listed at, stated by the run (ADR 0014). No recorded index changed by it                                                                                                                                                                                                                                                                                                                                                                                               | What an extractor returns must not depend on the revision, so that it can be used again after a commit.                                                                                                                                                                          |
| Concurrency of extraction                            | Interleaved on one thread                                                                   | Goroutines, results taken in item order                                                                                                                                                                                                                                                                                                                                                                                                                                                      | Same result; the order of work is not observable.                                                                                                                                                                                                                                |

### 8. Decided by the owner on review (2026-11-27)

- **A source outside the project directory is refused.** The port first only warned of it in
  `atlas doctor` and left `atlas index` as the reference had it. The owner decided that every
  command refuses such a configuration. The rule is one function in `internal/cli`
  (`sourcesOutside`), applied where the configuration is read; the tests give it an absolute
  path, paths that climb, links to a directory outside, a link to a link, a directory beneath a
  link, a link whose target does not exist yet, and the cases that must still be read (a link
  to a directory inside the project, a project reached through a link). What it does not close
  is in `docs/security.md`.
- **The built explorer page stays in Git** (section 2).

## Consequences

- Two languages in one repository, with a contract between them that is a file, not a type. A
  change to the index format is a change to the Go schema, the JSON Schema file (the test says
  when they disagree) and the explorer.
- The Go code carries a layer whose only purpose is to behave like JavaScript. It is small and
  tested against recorded JavaScript behaviour, and it can go when a format version makes a break
  acceptable (for example, sorting by UTF-8 bytes).
- The reference implementation is gone from the tree after this change. It remains in the
  history: `0bfaffe` on `main`, and in this change the commit before the removal, where
  `tools/parity/` holds the generators and the benchmark script.
- Parity is with what was recorded. A behaviour no golden, vector or ported test covers can
  differ without a test saying so. `internal/schema` has no tests of its own: it is tested
  through the schemas of `core`, the generated JSON Schema and the 448 invocations of the error
  scenario.
- The explorer page is in the repository twice, as sources and as the built file. The test that
  compares them is what keeps them one thing.
- Measured, not assumed: section 9.

## 9. Measurements

Taken on one machine: an Apple M5 with 10 cores, macOS, Node 24.22.1, Go 1.26.5, while other
work kept its load average between 4.5 and 6.5. Each row is 20 runs of each implementation,
alternating, from a process start to its exit; the table gives the mean and the standard
deviation in milliseconds and the peak resident memory in MiB. The TypeScript command line ran
from source, as it always did (`node packages/cli/bin/atlas.js`). The Go binary was built with
`CGO_ENABLED=0 go build -trimpath`. The script was `tools/parity/bench.py`, in the history.

| What                                                                  | TypeScript ms | MiB   | Go ms          | MiB   | Ratio |
| --------------------------------------------------------------------- | ------------- | ----- | -------------- | ----- | ----- |
| `atlas --help`                                                        | 136.5 ± 21.5  | 112.4 | 5.6 ± 0.3      | 7.3   | 24.4  |
| `index`, AWS fixture (9 files)                                        | 166.9 ± 2.8   | 125.6 | 10.8 ± 0.3     | 13.7  | 15.5  |
| `index`, code fixture (18 files)                                      | 162.3 ± 2.9   | 125.3 | 10.6 ± 0.3     | 13.6  | 15.3  |
| `index`, research fixture (5 files)                                   | 146.8 ± 7.7   | 119.7 | 7.3 ± 0.5      | 10.8  | 20.1  |
| `status --verify`, AWS fixture                                        | 140.7 ± 6.1   | 115.1 | 8.2 ± 0.6      | 10.5  | 17.2  |
| `search`, AWS fixture                                                 | 138.4 ± 15.1  | 114.0 | 6.7 ± 0.2      | 8.2   | 20.7  |
| `index`, this repository (176 files)                                  | 394.0 ± 14.9  | 197.7 | 91.5 ± 1.7     | 21.9  | 4.3   |
| `status --verify`, this repository                                    | 179.5 ± 3.9   | 139.5 | 41.4 ± 6.0     | 16.6  | 4.3   |
| `search`, this repository                                             | 141.3 ± 2.7   | 124.8 | 15.0 ± 0.2     | 14.1  | 9.4   |
| `index`, this repository through Git (49 commits)                     | 1597.8 ± 69.6 | 191.5 | 1183.9 ± 137.7 | 22.5  | 1.3   |
| `status --verify`, through Git                                        | 272.0 ± 16.3  | 141.8 | 122.8 ± 1.6    | 16.6  | 2.2   |
| `search`, through Git                                                 | 149.0 ± 9.7   | 124.8 | 15.8 ± 0.2     | 14.4  | 9.4   |
| `index`, this repository 20 times over (3,520 files, a 16.5 MB index) | 3815.9 ± 64.1 | 569.5 | 1595.6 ± 26.5  | 191.7 | 2.4   |
| `status --verify`, 20 times over                                      | 720.7 ± 33.9  | 318.7 | 618.9 ± 11.5   | 100.6 | 1.2   |
| `search`, 20 times over                                               | 278.9 ± 17.9  | 279.7 | 173.7 ± 4.5    | 94.1  | 1.6   |

`status --verify` and `search` on the other two fixtures were measured too and are like those
of the AWS fixture: 135 to 142 ms against 5.9 to 7.7.

What limits each number, from measurement and not from reading the code:

- **Small projects are start-up.** `node -e ''` alone takes 59.9 ± 3.1 ms on this machine; the
  rest of the 136 ms of `--help` is loading the modules and stripping their types. The Go
  process starts in about 5 ms. The fifteen-fold difference on a fixture is this, not indexing.
- **A Git source is `git`.** One `git` process costs 6.5 ± 0.3 ms here, and the adapter starts
  seven to list the tree and three for each commit message: 154 for this repository, about one
  second in both implementations. That is why the ratio is 1.3. Fewer processes (one
  `git cat-file --batch`) would help both the same; it was not done, to keep the port a port.
- **A large directory is system calls.** In a profile of the Go `index` over 3,520 files, 40%
  of the samples are in opening and reading files: each path segment is opened beneath the
  root, which is the price of the containment in section 7. The import patterns and the
  garbage collector take about 12% each.
- **The first Go measurement was slower than TypeScript** on the largest case: 5,813 ± 215 ms
  against 4,017. A profile put 52% of the time in one case-insensitive pattern that ran before
  the secret patterns. It was replaced by a scan (section 7), which gave the numbers above.
  The numbers are kept here because a port is not faster by being a port.
- **`status --verify` and `search` on a 16.5 MB index** are bound by reading and validating the
  index, which both implementations do on every invocation; the ratio falls to 1.2 and 1.6.

The measurements were taken before `explore`, `export` and the test of source roots (section 8)
were added. The binary with them (5,057,618 bytes, against 4,883,906 then) was compared with its
predecessors in 20 alternating runs of `--help` and of every `index` above, and does not differ
beyond the spread: on this repository 93.8 ± 7.9 ms against 93.1 ± 3.5, on the 3,520 files
1718.6 ± 80.6 against 1709.4 ± 69.1. One run of `--help` took 262 ms, the first run of the
newly built file; the others took 3.0 to 9 ms, as before.

Not measured: another machine, another operating system, a cold file cache, a project of a
size beyond 3,520 files, and `explore` (in TypeScript it bundled the page at every run).
