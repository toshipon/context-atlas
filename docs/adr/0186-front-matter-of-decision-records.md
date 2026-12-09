---
id: adr-0186
status: proposed
date: 2026-12-10
tags: [decision-records, front-matter]
relates: [adr-0008, adr-0014, adr-0019]
---

# ADR 0186: The front matter of decision records: an ID, a date, tags and what replaced what

- Status: proposed. The owner asked for decision records to be navigable by ID, date, tag and
  what replaced what, with the Markdown records staying the source of truth; the owner has not
  reviewed this record. No principle of `docs/architecture.md` changes: every record added
  cites the line of the file it was read from, and a record with no front matter is read as
  before.
- Date: 2026-12-10

## Context

A decision record is a Markdown file that is reviewed in a pull request and whose history is in
Git. `decision-records` reads its title, its status line and its sections by fixed patterns. What
it cannot read is what a reader most often wants to know first of a set of records: which record
replaced which, when each was decided, and what each is about. A sentence such as "ADR 0010
supersedes it for everything except the explorer" is prose: the reference linker links the two
records, as `references`, and nothing says that one is no longer the rule. Writing that in prose
in a fixed form would be a second, weaker syntax; the records of many projects already carry a
YAML header for the same purpose.

## Decision

1. **A decision record may start with front matter**: a block of `key: value` lines between two
   lines of `---`, the first of them the first line of the file. Only these keys are read; any
   other is left alone.

   | Key             | Value                                                 | What it makes                                           |
   | --------------- | ----------------------------------------------------- | ------------------------------------------------------- |
   | `id`            | `adr-0042`, `ADR 42`, `spec-7`: a prefix and a number | The ID of the record, in the set of records it lies in  |
   | `status`        | a word the status line would hold                     | The standing of the record and the claim of its status  |
   | `date`          | `YYYY-MM-DD`                                          | The claim `claim:<record>/date`                         |
   | `tags`          | a list of words                                       | The claim `claim:<record>/tags`, lower-cased, once each |
   | `supersedes`    | a list of records, by ID or number                    | An edge `supersedes` from this record to each           |
   | `superseded_by` | a list of records                                     | An edge `supersedes` from each to this record           |
   | `relates`       | a list of records                                     | An edge `references`, where the text did not make one   |

   A list is written in brackets (`[a, b]`) or as lines of `- a`. A number alone (`0010`) takes the
   prefix of the record's own ID. A record named is looked for in the same set of records.

2. **What cannot be read is as if it were not written.** An ID that is not a prefix and a number
   leaves the ID of the file name; a date that is not ISO 8601 makes no claim; a tag of more than
   one word is left out; a block that is never closed is not front matter. Nothing fails.

3. **Either side of a replacement is enough.** `supersedes: [B]` in A and `superseded_by: [A]` in
   B are one edge, A supersedes B, cited by each line written. A record that writes one side
   only is still replaced. The linker `decision-relations` makes the edges once every record is
   known, from one claim the extractor writes per record named
   (`claim:<record>/<key>/<other record>`), so it reads no document and an update writes what a
   full rebuild writes (ADR 0014).

4. **A record named that is not there is a gap.** The linker writes an `unknown` claim
   (`…/unresolved`) that says which record was named and that none of that ID was indexed,
   instead of an edge to nothing.

5. **The text of the record is read as before.** The title, the status line, the decision and
   the context are read below the front matter, and the status of the front matter, when it has
   one, wins over the status line. A record without front matter makes exactly the records it
   made before: none of the fixtures changes.

6. **The records of this repository** get front matter only where it is derived mechanically
   from what they already say (`scripts/adr-front-matter.py`): the ID of the file name, the date of
   the `Date:` line, and `superseded_by` where the status line says the whole record was
   superseded. No tag is written by hand.

## Consequences

- The claims of a date, of tags and of what a record says of another are sentences of the
  extractor's own voice and are said in Japanese by `JAPANESE_PATTERNS` and
  `internal/terms/sentences.go` (ADR 0037, ADR 0106).
- Retrieval by tag and by date, and how a replaced decision is shown, are ADR 0187.
