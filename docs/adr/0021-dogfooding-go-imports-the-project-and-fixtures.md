---
id: adr-0021
date: 2026-11-27
---

# ADR 0021: Indexing a repository like this one: Go imports, the project, fixtures

- Status: proposed. It is implemented. The owner has not reviewed it; "Open to revisit" lists
  what most needs a ruling.
- Date: 2026-11-27
- Builds on: ADR 0004 (status and provenance), ADR 0006 (domains), ADR 0007 (the code structure
  domain, one import extractor per language), ADR 0010 (Go; the recorded outputs), ADR 0014 (an
  update writes what a full rebuild writes).

## Context

The owner indexed this repository with `atlas init` and `atlas index` and opened the explorer.
Three things made the result poor:

1. About four in five entities came from `examples/` and `testdata/`: synthetic fixtures. The
   explorer read like the made-up "Orders service" of a fixture, not like Context Atlas.
2. Nothing produced a `project` entity for an ordinary repository, so the Overview had no
   answer to "what is this project".
3. The repository is written in Go, and only ECMAScript and Python had an import extractor.
   Every Go file had an `unknown` claim saying its imports were not analysed.

No core principle changes. `internal/core` does not change.

## Decisions

### 1. Go imports

`languages.GoModule` reads `go.mod`: the module path, the line that states it, and the modules
it requires. `languages.GoImports` finds the imports of a `.go` file with the standard
library's parser, `go/parser`, in `ImportsOnly` mode: the package clause and the imports are
parsed, nothing after them. A file whose package clause or imports do not parse is not read: the
extractor fails, and the layer keeps the file's `unknown` claim, as it does for any extractor that
fails. `go/parser` is pure Go; nothing needs cgo, and the module still has no dependency.
`languages` is a pure package: `go/parser` is given the text and reads no file.

A package of Go is the files of one directory, so a Go import does not lead to a file. The code
structure layer gets one more kind of resolution, `ResolvedDirectory`: an import that leads to a
directory of the project becomes a `code:imports` edge from the file to the directory's entity
(`dir:<path>`), with the statement's line as evidence. The layer still names no language; the
description of `code:imports` now says "another file, or the package in a directory".

An import resolves through the go.mod whose module path is the longest prefix of it, so a
module inside a module is its own. `ProjectPackage` says which reader read its manifest
(`Reader`), so that a module path is not matched against the name of an npm package. An import
that no go.mod of the project holds is the standard library or a dependency and is no edge. One
that a go.mod holds and whose directory has no indexed file is unresolved, and stays a gap.

Not read: `replace` directives, `go.work`, `vendor/`, and build constraints. Every file is read
whatever it is built for, so a file built only for one system imports what it imports.

A file of an external test package (`package x_test`) imports the directory it is in. The edge
is kept: it is what the file says.

Measured on a synthetic fixture with a table written by hand (`examples/synthetic-go-project`,
`internal/integration/go_fixture_test.go`, `docs/measurements/go-imports.md`).

### 2. The project

`domaindocs.ProjectExtractor` reads the README at the root of a source (`README.md`,
`README.markdown` or `README`, in any case). Its first title of level 1 is the project's name,
and the first paragraph of prose under it, before the next heading, is its description: lines
of HTML, images and badges, tables, fences, lists and quotations are not prose. The entity is
`project:<the title's letters and digits>`, a `confirmed_fact` that cites the lines from the
title to the end of the paragraph: the README states both. A README without a title names no
project, and none is made. The text is cleaned and bounded as every description is
(`pipeline.SafeText`); it is data, and a prompt carries it inside its data block.

A manifest says what its package is when it has a description (`package.json`'s
`description`): the package's description is then the manifest's words, and it cites their
line too.

The code structure linker relates the packages whose manifest is at the root of a source to the
project recorded at the root of the same source: `part_of`, an `inference` with confidence 0.9
that cites the manifest's name line and the README. Neither file says that the two are one
project; where they are says so. When no project is recorded there, the first manifest at the
root in path order names the project, as an `inference` with confidence 0.8 that cites the
manifest: a manifest does not say that it is the project.

Repository metadata beyond the files is not read: the Git adapter reads no configuration, and
the address of a remote names an owner and would be copied into the index.

The ground truth of the fixtures is not changed. The code fixture is the one the explorer's
tests use for an index that records no project; its test lists the two records of this
decision separately. The AWS fixture's ground truth has its project under a key its author
chose (`project:orders`), which the title does not give: the measurement reports one more
extracted entity than it matches.

### 3. What the project can do, and the Overview that opens with it

The owner looked at the explorer of this repository and could not tell what the product is for
and what it can do. The Overview now opens, right after the counts of records, with three
parts of the project section, each drawn from records of the index and saying "not recorded"
when there are none:

1. **What it is for**: the `project` entities and the claims about them.
2. **What it can do**: the `capability` entities, then the titles of the decisions, with a jump
   to the decision log.
3. **What it is made of**: the entities of core type `component` (a `code:package` extends it),
   each with what is part of it and what is part of that, bounded.

**`capability` is a new core entity type**: what a project can do, as its documentation says.
It is a core type, not a type of the documentation domain, because the explorer draws its
sections from core types only and must not name a domain (ADR 0006, ADR 0009); a domain that
knows more can extend it. `internal/core/domain.go`, the published JSON Schema and the
recorded schema of the reference (`testdata/parity/schema/domain-definition.zod.json`) list it.

`domaindocs.ProjectExtractor` writes the capabilities of the README that names a project, as
`confirmed_fact`s that cite their lines, at most 50:

- each item of a list in a section about what the project does (a heading of level 2 or below
  such as "Features", "Capabilities", "What it does", "What exists", "機能", "できること"),
  named by its words before a colon when they are few, or else by its first sentence, and
  described by the whole item;
- each command of a section about its use ("Use", "Usage", "Commands", "CLI", "Getting
  started", "使い方"), read from the lines of its code blocks: the program shown on the most
  lines, at least two, is the project's, and each of its commands is one capability, described
  by the first comment written after it (`# ...`) and citing up to five lines that show it. A
  program run through another (`pnpm atlas init`) is the two words.

What the CLI's own code says about its commands is not read: that would be a reader of one
program's source, not of documentation. ADR titles are not copied into capabilities: they are
decisions already, and the Overview lists them as such.

The words of the Overview are in both catalogues of the explorer (ADR 0019, `i18n/en.ts` and
`i18n/ja.ts`).

### 4. Fixtures and test data

`atlas init` looks for directories whose name says they hold fixtures or test data:
`examples`, `example`, `testdata`, `test-data`, `fixtures`, `fixture`, `__fixtures__`,
`__snapshots__` and `golden`, at any depth up to eight, among what a filesystem source would
read (not `DefaultIgnore`, not through a link; a hidden directory is read, so it is looked at).
A directory inside one found is not listed again. A directory that holds a Go file that is not
a test is a package of code whatever its name, since Go compiles every directory but
`testdata`, and is not taken for one: this repository has `internal/evaluation/fixtures`, the
code that loads a fixture. A directory whose path a source would not list, or that holds a
control or formatting character, is not followed, so that what is printed is what is there. It names them, and leaves them in: a name is
a guess, an `examples/` may be the documentation a user reads first, and a guess must never
silently drop a source. `atlas init --ignore-fixtures` writes them, anchored at the root
(`/examples/`), into the `ignore` list of the source it creates, and says so; a line removed
there indexes that directory again. The JSON of `init` says what it found (`fixtures`) and what
it left out (`ignored`).

`atlas doctor` counts the entities whose first evidence lies in such a directory, but for one
in which the index has a Go file that is not a test. When there are
some it says how many of all, and where; when they are more than half, that is a warning with
what to do.

The decision is reversible and local: the configuration is a file of the project, and nothing
about fixtures is written into the index.

## Recorded outputs

The description of `code:imports` is part of the vocabulary every explorer document carries, so
the explorer files of the recorded scenarios grow by the length of the new words; their sizes
and hashes were recorded again (`-accept`). Nothing else of the recorded outputs changed in that
step.

The project adds a record to every recorded scenario whose source has a README with a title,
and one more where a manifest is at the root. The index of this repository at the commit of the
reference implementation (`internal/cli/self_test.go`) holds exactly two records more,
`project:context-atlas` and `package:context-atlas` part of it, and `package:context-atlas` is
described by its manifest's description and cites that line; nothing else in it changed. The
recorded scenarios were recorded again (`-accept`), and the generated inputs
(`-accept-vectors`): only the vocabulary's description of the documentation domain changed in
those.

Measurements that moved: M2 on the AWS fixture 88 to 89 confirmed records and on the code
fixture 87 to 88; the records listed as quiz material one more on each fixture; the README of
the ordinary project of the injection tests is asked about by the agent pass, and an
instruction in it or in the description of its manifest reaches a Context Bridge prompt, inside
its data, as one in a decision record does.

The capabilities change no recorded scenario: no README of the fixtures has a section about
what it does or about its use. The index of this repository at the reference commit has 15 of
them; its hash in `internal/cli/self_test.go` was recorded again. The explorer page was built
again, so the size and the hash of every explorer file of the recorded scenarios changed, and
the schema the command line prints lists `capability`.

The help text names `--ignore-fixtures`, and the JSON of `init` has `fixtures` and `ignored`:
ten recorded invocations were recorded again for it, four of the help and six of `init`.

## Open to revisit

- Whether a capability should be related to its project by an edge, and which: `part_of` would
  put every capability into the structure tree and the diagram.
- Whether the first paragraph of `docs/` overviews (`docs/architecture.md`) should be said
  about the project too.

- Whether `replace` directives that point inside the project should be followed.
- Whether imports should also be drawn between directories, not only from files.
- Whether `atlas init` should leave out what it finds unless told to keep it. It does not: a
  guess from a name must not drop a source silently.
