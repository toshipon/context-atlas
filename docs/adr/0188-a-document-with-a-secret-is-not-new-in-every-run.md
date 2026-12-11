---
id: adr-0188
date: 2026-12-11
---

# ADR 0188: A document with a secret is not new in every run

- Status: proposed. The owner has not reviewed this record. It changes one sentence of section 4 of
  ADR 0014: a document of which a secret was detected was "not remembered"; now the state says that
  it was there and when it was last written, and nothing more. No principle of
  `docs/architecture.md` changes.
- Date: 2026-12-11
- Builds on: ADR 0014 (the state of the last run), ADR 0073 (the page says what changed), ADR 0078
  (what a remote source lists), ADR 0099 (what is withheld).

## Context

`atlas index` followed at once by `atlas status --changes`, on this repository with nothing touched,
said "0 documents changed, 8 added, 0 removed", after every run, and the explorer said that its
page may be out of date. The 8 were the documents in which the scan for secrets redacts something:
made-up values in fixtures and examples.

Leaving them out of the state was on purpose. The state keeps records as the extractors returned
them, before redaction, and the hash of the whole text; whoever knows the rest of a text can try
values for the secret until one hashes to it. `status --changes` took what the state does not hold
for new.

The tag of a document is no way out. The tag of a file is its size and the time it was last written,
but the trackers and the wiki tag a document by the hash of its text, and a file written within the
last 3 seconds has no tag at all (ADR 0014, section 2), as after a clone.

The same gap lost records. An update lists the commits of a merged pull request from the state,
without asking (ADR 0013, section 10): a commit whose message holds a secret was not among them, and
was gone from the index after the second run.

## Decisions

1. **The state says that the document was there.** For a document of which something that would be
   kept holds a detected secret, it holds the source, the path, the media type, the size and when the
   document was last written (`withheld`). It holds no hash, no tag, no record, no line and nothing a
   linker kept. The document is worked through in every run, as before, and is not counted as
   remembered. One whose text is not read in a later run stays what it was found to be: its tag is not
   kept then either.
2. **When it was last written is said by its source** (`core.SourceItem.Written`): the time of the
   file for `filesystem` and `git`, given also when the file is too fresh for a tag. Where an adapter
   gives none, its revision is that: the ID of a commit, the time a tracker, a wiki or a drive says an
   item was updated. The revision is in the index already, with the evidence. An adapter whose
   revision does not move with the item must give `Written`.
3. **Such a document is unchanged when its size, its media type and that time are the same**, and is
   changed otherwise; its evidence is then read again like that of any changed document.
4. **A document whose path holds a secret is in no file.** Nothing of it is in the index either, for
   evidence names its path, so `status --changes` does not compare it and does not name it.

## Consequences

- A file with a secret that is written again with the same text, as by a checkout there and back, is
  said to have changed until the next run; another file is read and compared by its hash.
- A file with a secret that is written twice to the same size within what the file system can tell
  apart (2 seconds on the coarsest), with a run between, is taken for unchanged by
  `status --changes`. The next run works it through whatever the state says, so the index is not affected.
- The size of a document with a secret is in the state. With the rest of the text it tells how long
  the secret is, and not what it is.
- The context that says reading the sources whole is cheaper (ADR 0085) still counts and names no
  document with a secret.
- `atlas sync` counts a document with a secret that changed among those it took in.
- Not changed here: the index keeps the hash of the lines each evidence record cites, also of a line
  with a secret in it, and `.atlas/atlas-sync.json` keeps the tag of every item a remote source
  listed, which for the trackers and the wiki is the hash of its text. (ADR 0189 changes both.)
- Tests that fail without these decisions: `internal/cli` (`TestADocumentWithASecretIsNotNewWhenNothingChanged`,
  `TestADocumentWithASecretInItsNameIsNotNewAndNotNamed`, `TestADocumentOfATrackerWithASecretIsNotNewWhenNothingChanged`,
  `TestAnUpdateKeepsTheCommitOfAMergedPullRequestWhoseMessageHoldsASecret`,
  `TestASyncDoesNotEndForADocumentWithASecretThatIsGone`,
  `TestASyncThatListsAllDoesNotEndForADocumentWithASecretThatIsGone`,
  `TestACommentWithASecretThatIsGoneStaysWithheld`) and `internal/pipeline`
  (`TestNothingMadeOfADocumentWithADetectedSecretIsRemembered`).
- Two recorded outputs of the command line are written again: the explorer of a project with a secret
  counted one document as added.
