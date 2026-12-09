---
id: adr-0065
date: 2026-11-29
---

# ADR 0065: What a package is for, as its comment or its README says

- Status: proposed. The index of a project of code changes (a claim per directory that says
  what it is for, and the description of that directory), and the recorded outputs with it
  (ADR 0010). No core principle of `docs/architecture.md` changes.
- Date: 2026-11-29
- Builds on: ADR 0010, ADR 0014, ADR 0021, ADR 0024, ADR 0055.

## Context

On 2026-11-29 a persona read the explorer of Context Atlas itself. The main parts of the
Overview were a list of names (`internal/wiki`, `internal/query`, …), each described as
"Directory internal/wiki.", and the Deep Dive of a package said that no claim about it is
recorded. Yet almost every package of this repository begins with a comment that says what it
is (`// Package query is the read path over an index: …`), and some directories of other
projects hold a README.

## Decisions

1. **A directory is described by what its README or its package comment says.** The code
   structure keeps, as a fact of a document (`LinkInput.Facts`, ADR 0014), the first sentence
   of:
   - a `README.md` of the directory: its first paragraph after the title (not a heading, a
     list, a table, a fence, a quote, an image or a line of HTML);
   - a Go file of the directory: the comment above its package clause, when it begins with
     `Package <name>` (the convention of Go).

   The first that says something is taken: the README, then `doc.go`, then the other files of
   the directory in the order of their paths. Nothing else is read for it, and no sentence is
   made up from names: a directory that none of them describes keeps "Directory X.". The root
   of a source is left as it is: its README describes the project (ADR 0021).

   The readers are a table handed to the code structure (`domaincode.Options.Describers`;
   `languages.Readme`, `languages.GoPackageComment`), which names no language itself
   (ADR 0007).

2. **What it says is a claim about the directory, quoted, never translated.** The claim
   (`claim:dir:<path>/role`) says "Its README says: …" or "Its package comment says: …", cites
   the lines of the paragraph or the comment, and is a confirmed fact: it is a fact that the
   comment says so, not that the package does it (ADR 0024 asks the same of a comment). The
   description of the directory becomes "Directory X. Its package comment says: …", so the
   Overview and every list show it; the explorer shows its own words in Japanese
   (`JAPANESE_PATTERNS`, ADR 0037) and the quote as it is.
3. **No other language yet.** A docstring of Python or a comment above a module of
   JavaScript is not read; a row of the table of readers can add one later.

## Consequences

- The recorded outputs of the command line, and the digests of the indexes of generated
  projects and of this repository, are written again where a directory holds a README or a Go
  package comment.
- The Deep Dive of a package shows the claim and the lines it rests on, and its description
  says what it is for. The description at the head of the Deep Dive now goes through the
  patterns of ADR 0037 like every other place that shows one; before, "Directory X." stayed in
  English on a Japanese page.
- `internal/domaincode/languages/golang_test.go`, `internal/domaincode` and `internal/cli`
  hold the decisions to tests that fail without them.
