---
id: adr-0144
date: 2026-11-30
---

# ADR 0144: The name of the project once, options marked alike, and the details of the page

- Status: proposed. The owner asked for it (V4 of the interviews of 2026-11-30) and has not
  reviewed this record. What the explorer draws changes, and the explorer page and the recorded
  outputs with it. No principle of `docs/architecture.md` changes, and the data document is the
  same.
- Date: 2026-11-30
- Builds on: ADR 0019 (two languages), ADR 0083 (a server of several projects), ADR 0084
  (environments), ADR 0096 and 0097 (a quote marked as English), ADR 0081 and 0106 (what a file
  is for), ADR 0039 (the wiki).

## Context

The interviews of 2026-11-30 found, in the explorer: the bar said "Context Atlas", a project cut
short ("Orders service (synt…") and the name of the served project ("Alpha 基盤") side by side
(田中, twice); of the four options of a question on this repository, c alone was not marked
"原文（英語）", which gave the answer away (田中, twice); on `#/environments` the column of the names
of settings broke a letter a line, STG was cut and a paragraph of 400 characters stood above the
table (田中); `/p/<id>/` without `?lang=ja` opened in English after the project was read in
Japanese (山本); the head of a file said what its package is for as though it were the file's own,
and the list below said it again (中村); the lines of the related sources of a wiki page were not
in order (中村).

## Decisions

1. **The name of the project, once and whole.** The bar names the project in large type: the name
   it was registered under on a server of several, else the project the documents describe (a
   record, with its status), else the product. "Context Atlas" stands under it. The name wraps;
   nothing in the bar is cut with "…". The switch of projects stays.
2. **Options marked alike.** When one option of a question (not one of true or false) is a
   sentence of a source, every option in English that is not an entity is marked as the original,
   on the page and in `atlas quiz` alike (`marksAlike`, in both).
3. **Environments to read across.** The table of a family is laid out fixed: the column of the
   setting takes 28% of it and at least 12rem, the cells of the environments share the rest at
   8rem or more, and every cell and heading wraps anywhere, so that three environments fit in a
   window 1024 pixels wide. How to read the cells is folded under "セルの読み方", in paragraphs of
   three sentences.
4. **A language a browser keeps, by project.** This changes ADR 0019, where the address was
   "not kept". A language asked for with `?lang=` is kept as a
   choice of the switch is, under one name for every explorer file and, on a server of several
   projects, under a name of the project, which is read first.
5. **Whose description it is.** A file said by its directory's README or package comment is said
   as 「package <dir> の説明です：…」 or 「<dir> の README の説明です：…」, by the command line and
   the page alike (`file-in-directory`). The list of what is said of an entity leaves out what its
   head says, and the context around a file leaves out what its directory is for when the head
   says it.
6. **The related sources in order.** The lines of each file are listed by where they start, each
   range once, and no empty one.

## Consequences

- `packages/explorer/test/projects.test.ts`, `learn.test.ts`, `multienv.test.ts`,
  `language.test.ts`, `filepage.test.ts`, `wiki.test.ts` and `internal/cli/cli_quiz_marks_test.go`
  fail without these decisions.
- Not done here: a footnote of the wiki quotes what a model copied, and the page holds no text of
  the lines past it, so taking the quote to the end of its sentence needs the lines in the data
  document, which a record of its own should decide.
