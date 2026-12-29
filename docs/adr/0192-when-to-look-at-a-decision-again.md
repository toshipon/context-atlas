---
id: adr-0192
status: proposed
date: 2026-12-23
tags: [decision-records, front-matter, staleness]
relates: [adr-0186, adr-0191, adr-0172, adr-0176, adr-0189]
---

# ADR 0192: When to look at a decision again, and what changed under it

- Status: proposed. The owner asked for it and has not reviewed this record. Whether it is worth
  having is decided by a trial with real people, which has not been held (below). No principle of
  `docs/architecture.md` changes: a condition is read from its record as data, and what changed is
  said with what it was and is.
- Date: 2026-12-23
- Builds on: ADR 0186 (front matter), ADR 0191 (rules, and the reader of a list of maps), ADR 0172
  (values that changed), ADR 0176 (reasons that may be out of date), ADR 0189 (no hash of a secret).

## Context

Of the records in `docs/adr/`, 41 have a section on when to open the decision again. It is prose at
the end of a file: when what it speaks of changes, nobody is told.

The idea comes from "ソフトウェアダークファクトリー" (sections 13.5 and 4.4): a decision is kept
with the conditions under which it is to be made again.

## Decision

1. **`revisit:` in the front matter of a decision record** is a list of maps: `when`, a condition in
   prose on one line, and `about`, one name or a list of names of what in the index it hangs on. A
   name is that of an entity, its ID, the path of a file or a directory, another record
   (`adr-0011`), or a setting of a resource (`aws_db_instance.ledger.backup_retention_period`).
   Of a name several have, the one beside the record is meant, as for a rule.
2. **Each entry is a claim** of the record (`…/revisit/<n>`, `confirmed_fact`: the record says so),
   on its lines. An entry that cannot be read, a name that nothing in the index has and a name
   that more than eight have are each an `unknown` claim that says why; the run goes on.
3. **No program judges `when`.** What is said is that the condition _may_ have been touched, and
   what changed. Neither the command line nor the page says that it is met.
4. **What counts as a change** of what `about` names, from one run to the next:
   - a value, of the setting itself, of a setting of the resource or the file, or of a variable
     or a file of values it is set through: what it was and what it is. A value that is withheld,
     or that the index does not state, is said to have changed and not to what;
   - of another decision: its status, that another record supersedes it, or the lines of its
     Decision section;
   - of anything else, when no value under it changed: its lines;
   - that nothing has the name any more.

   Of lines a secret was detected in, nothing is said: they have no hash (ADR 0189).

5. **It is said in two places**: `atlas status --changes` and the page `#/gaps`. Before the next run,
   `status --changes` says of a document that changed only that it did.
6. **It stays until a person looked at it.** What a run found is kept in the state of the run, as the
   reasons that may be out of date are. It leaves the list when the lines of the entry are edited (a
   comment under it, such as `# looked at 2026-12-23`, is enough), when the change is undone, and
   when the record is superseded. Said once only, in the run that made the change, it would be
   missed by whoever did not read that run.

7. **A value kept from an earlier run is judged again.** When it is withheld now, when the index no
   longer states it, or when the rules that say what a secret is are others, neither what it was
   nor what it is stays in the state or is shown (ADR 0099).

## Alternatives

- **Judging the condition with a model.** It would say a decision is out of date on the strength of a
  sentence nobody checked.
- **Reading the "Open to revisit" sections.** They are prose; what they hang on would be guessed.
- **An edge from the record to what it names.** Every impact and context would walk it. The
  reference linker already makes one where the text names something.

## What was measured

By hand, before it was built: every second of the 41 records, and the first item of its section (20).

- All 20 can name something in the index. **Only 5 can name something finer than a whole file** (a
  constant or another decision). The other 15 name a file, where any edit is a change.
- Commits that touched the files named by 10 of those 15, since each record was written: one file 7,
  four files 1 each, five files none.
- Many of the items are open questions, not conditions.

## Not known yet

- Whether anyone is troubled by not knowing that a decision still stands. If nobody in the trial
  is, this is removed.
- Whether a condition on a whole file is worth its noise. If not, `about` could refuse a file.

## Limits

- The state of the run is not in Git: a condition touched in one clone is said there, not in
  another. Without a state, or on the first run, nothing is said.
- A name that means another entity after a run (a constant moved to another file) is not compared.
