---
id: adr-0193
status: proposed
date: 2026-12-23
tags: [export, conflicts, unknowns]
relates: [adr-0057, adr-0077, adr-0099, adr-0187, adr-0191]
---

# ADR 0193: What does not agree and what is not recorded, as questions to send to a person

- Status: proposed. The owner asked for it and has not reviewed this record. Whether it is worth
  having is decided by a trial with real people, which has not been held (below). No principle of
  `docs/architecture.md` changes: the command states no record, calls no model and writes nothing
  back.
- Date: 2026-12-23
- Builds on: ADR 0057 (conflicts with settings), ADR 0077 (what is open), ADR 0099 (the judgment
  of secrets), ADR 0187 (a replaced decision is not the rule), ADR 0191 (rules).

## Context

Atlas lists what the sources disagree about and what is not recorded, with the lines, and says of
neither side that it is right (ADR 0057, ADR 0077). Only a person can say why the two differ. The
person who can is often not the one who runs atlas, and there is nothing to hand to them: the page
`#/gaps` is a page of the explorer, made to be read, not to be answered.

The idea comes from "ソフトウェアダークファクトリー" (section 4.4): a difference between what is
written and what is so is a reason to ask someone, before it is something to correct.

## Decision

1. **`atlas export --format questions --out <file>` writes one Markdown file**, a question for each
   disagreement and each unknown a document could answer, in English or Japanese (`--lang`). The
   items are those of the audit (ADR 0077); proposals, and what the tool itself did not read, are
   left out.
2. **A question of a disagreement has three parts**: what is written, what the configuration or the
   code holds, each with its lines, and what was not asked yet. Decisions recorded and tickets open
   about it are named, and a decision that was replaced says by what. It asks whether the difference
   is meant, why if it is, and which of the two is to change if it is not. It does not say which is
   right.
3. **One disagreement is asked once.** The words of a decision and a rule of the same decision about
   the same setting are one question, and what else is recorded of both (a rule that holds in one
   environment) is said in it. An unknown of the same name in several places is one question.
4. **Whom to ask, the answer, and who gave it are left empty.** Atlas does not know them, and does
   not read the answers back: an answer goes into the document it belongs to.
5. **The form is fixed.** The words around the records are a table of this build; no model is called.
6. **A sheet that holds text that reads as a secret is not written**, by the judgment the index is
   written with, and there is no option to write it all the same: a sheet is made to be sent. A
   value that is withheld is withheld here. The sheet says at its head that it holds names, values
   and paths, to be read through before it is sent. No lines of a source are quoted beyond what a
   record says.

## Alternatives

- **A button in the explorer.** The page is a file that holds no writer; a command is what a person
  can also run on a schedule. It can come later, from the same rows.
- **Reading the answers back into the index.** An answer in a sheet is not a source; the document it
  is copied into is.
- **Naming a person from the history of the file.** Who wrote a line last is not who decided it.

## Not known yet

- Whether a person who takes over a project uses the sheet rather than the list. It is to be shown
  beside the list in the trial. If two of three say the list is enough, this format is removed.
- Whether the unknowns belong in it. On the synthetic big-picture fixture the sheet is 17 questions
  and all are unknowns about which documents belong to a feature.
