---
id: adr-0014
date: 2026-11-27
---

# ADR 0014: The incremental index

- Status: proposed. It is implemented, because phase 5 could not be built without these
  decisions. The owner has not reviewed it; "Open to revisit" lists what most needs a ruling.
- Date: 2026-11-27
- Builds on: ADR 0003 (the canonical index), ADR 0008 (the pipeline; its section 2 left open
  what phase 5 does with a run that does not start from nothing), ADR 0013 (remote sources).

## Context

`atlas index` built the whole index from nothing in every run: every document was read, every
extractor run on it, every result checked. Phase 5 asks for revisions and hashes, invalidation
at the level of records, updates that know what depends on what, stale evidence, a status, and
that an update gives the index a full rebuild gives.

The last of these decides the design. An index that is patched in place must get every
dependency right or be wrong silently: a record made from one document depends on that document,
but an edge the reference linker makes depends on every name in the project. This ADR does not
patch.

No core principle changes. The index format does not change: `schemaVersion` is 1, and an index
is the same bytes whether an update or a full rebuild wrote it.

## Decisions

### 1. The index is still built whole; what is not repeated is the work on a document

A run has two kinds of work. Work on one document: reading it, running extractors on it, checking
what they return, and whatever a linker works out of its text. And work across documents:
merging, linking, redaction, pruning, the final checks.

A run remembers the first kind (`pipeline.Memory`) and repeats the second in full. For a document
that did not change, what the extractors made of it is taken from what was remembered, restamped
with the time of this run and the revision the document is at now. Everything that needs more
than one document is computed again from all of it.

So there is no dependency graph to keep right. A record that rested on something that is gone is
pruned by the same pass that prunes it in a full rebuild. An edge that appears because another
document now names an entity appears because the linker ran over everything. That is what
"entity-level invalidation" and "dependency-aware" come to here: the records of a changed
document are made again, and every record that depends on more than its own document is made
again in every run, from what is kept of each document.

The equality with a full rebuild then rests on three statements, each of which is small:

1. A document is taken for unchanged only when it is (section 2).
2. An extractor returns the same for the same path, media type and text, and a linker works the
   same out of the same text. `core.Extractor` now says so. The revision is not among the
   inputs: the run states it, as it states the time (section 5).
3. A linker is given what it kept in the form it would be stored in, also in the run that
   computed it, so there is one code path for a full rebuild and an update.

### 2. What counts as unchanged

A document is taken for unchanged in one of two ways.

- **Its adapter says so.** `core.SourceItem.ContentTag`: two items of one locator with the same
  tag, when it is not empty, have the same text. A document with the tag, the size and the media
  type it had is not read.
- **It was read and hashes to what it did.** A document without a tag is read, and what was made
  of it is used again when its SHA-256 is the one remembered. Reading is not saved; extracting,
  checking and scanning are.

| Adapter                              | Tag                                                                                                                                  |
| ------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------ |
| `filesystem`                         | The size and the time the file was last written, unless that is under 3 seconds ago                                                  |
| `git`, a file                        | The same. Its revision is the commit of HEAD and moves with every commit; its tag stays                                              |
| `git`, a commit                      | The ID of the commit, which says what the message is                                                                                 |
| `github`, a commit of a pull request | The ID of the commit. An update lists the commits of a merged pull request from what was kept, without asking (ADR 0013, section 10) |
| `github`, `jira`, anything else      | None. What they list was already read by the listing (ADR 0013)                                                                      |

A file written within the last seconds has no tag, because a file system may note the time no
finer than to two seconds: a file written twice within that, to the same size, would keep its
tag.

**What a tag cannot tell.** A file written again to the same size and then given its old time
keeps its tag, as it would for `make` or for Git. An update does not see that change.
`atlas status --verify` does, because it reads every line that is cited, and `atlas index --full`
puts it right. When a run happens to read a document it took for unchanged (a linker that keeps
nothing reads it, or a line is cited that was not cited before) and the text is another, the run
ends with `stale_memory`, and the command line makes it again in full.

### 3. Linkers keep facts, not text

A linker needed the text of every document in every run. It now asks the run for what it works
out of one document (`LinkInput.Facts`), and cites lines by hashes it kept
(`RecordBuilder.EvidenceAt`). The run checks such a hash against the document like any other; for
a document that did not change, a line that was checked before is not checked again.

| Linker         | What it keeps of a document                                                                                                                               |
| -------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Reference      | For each line that could name something: its number, its hash, and hashes of the candidate names. Of a message, also the first line, which a claim quotes |
| Code structure | What the manifest reader and the import extractor found: names, specifiers, line numbers, line hashes                                                     |
| Tracker        | The header of an item, the numbers its text names, line numbers and hashes. Of a comment or commit, also the first line                                   |

Candidate names are kept as 64 bits of their SHA-256, not as text: what is remembered of a
document says which names it holds and no more. A memory holds what the last run used; what no
linker asked for in a run is not kept on.

### 4. The state file

`atlas index` writes `.atlas/atlas-state.jsonl` next to the index, in one step and for its owner
only: one line that says what the rest belongs to, and the memory. It is used by the next run
only when it belongs:

| Why a run works everything through                | When                                                                             |
| ------------------------------------------------- | -------------------------------------------------------------------------------- |
| `a full rebuild was asked for`                    | `atlas index --full`                                                             |
| `nothing was remembered`                          | No state file                                                                    |
| `it was remembered by another build of atlas`     | The SHA-256 of the binary is another: an extractor may read a document otherwise |
| `the index is not the one that was remembered`    | The index file is not the one the state was written with                         |
| `the configuration changed`                       | Other domains, extractors, linkers, or another limit on what is read             |
| `what was remembered cannot be read`              | The file is not whole                                                            |
| `a document changed without its source saying so` | `stale_memory` (section 2)                                                       |
| `the update failed`                               | An update that fails for any reason is made again in full                        |

Two failures are not made again: a source that refused the credential it is read with
(`credential_refused`; ADR 0013, section 11), and a source that could not be read to the end
(`source_unavailable`; ADR 0016). The command ends with an error, and the index and the state
stay the bytes they were.

The state is read by a full rebuild too, for one thing: a document that cannot be read keeps
what the last run made of it (ADR 0016, section 3). There an update and a full rebuild differ
in one field, which ADR 0016, section 7, states: an update does not ask for a document its
source says did not change, so it does not mark the evidence of one that can no longer be
read.

What it holds: the records made of each document as the extractors returned them, hashes, the
facts of section 3, tags and sizes. It holds no document. A document of which a secret was
detected in anything that would be kept is not remembered, and is worked through in every run;
what a linker kept is looked at as the text it is, not as JSON writes it, because a secret between
quotes written as JSON may no longer look like one. (Since ADR 0188 the state holds that such a
document was there and when it was last written, so that `status --changes` can tell.) The state is as sensitive as the index: it
is in the same directory, which ignores itself in Git.

### 5. The run states the revision of evidence

An evidence record carried the revision its extractor wrote. The run now sets it to the revision
the document was listed at, as it sets `capturedAt`. Nothing an extractor of this repository
returns changes by that. It makes true by construction that the revision is not something an
extractor's result depends on, which an update relies on when a commit moves the revision of
every file.

### 6. Stale evidence and the status

- `atlas index` says how it worked: how many documents were listed, read, worked through and
  used as they were before, and whether it was an update or a full rebuild and why.
- `atlas status` says how the index that is there was built, and whether the next run can use
  what was remembered.
- `atlas status --changes` lists the sources again and compares them with what was remembered,
  without working anything through or writing anything: which documents changed, were added or
  are gone; of the evidence that points into them, how much is stale (its lines read otherwise
  now) and how much is gone; and which records rest on it. A remote source is asked only with
  `--allow-network`, and is counted as not asked otherwise.
- `atlas status --verify` reads every evidence record again, as before.

After `atlas index`, no evidence in the index is stale: every record was made or confirmed in
that run. Staleness is what happens to an index between two runs, and `--changes` is how it is
seen without a run. The one exception is a source that was not asked because the network was
not allowed: what was made of it before stays, and its evidence is `stale` (ADR 0016, section 9).

### 7. A source that is no longer configured is purged

A run lists the sources of the configuration. What was indexed from a source that is not among
them is in neither the new index nor the new state. That is "purge by source" (ADR 0005): remove
the source from the configuration and run `atlas index`.

### 8. What the learning engine can rely on

A question of phase 4 rests on records and on the evidence under them. Nothing needs to be
called after a run; what a reader of the index can rely on is this:

- The `contentHash` of an evidence record is the hash of the lines as they were in this run. A
  line that reads otherwise has another hash; evidence that nothing cites any more is gone.
- A record that did not change keeps `createdAt` and `updatedAt`; one that changed keeps
  `createdAt` and gets the time of the run as `updatedAt` (ADR 0008). An update and a full
  rebuild agree on this to the byte.
- The `revision` and `capturedAt` of evidence change whenever the document's revision does, for
  a Git source with every commit. They do not say that the text changed; the hash does.
- Before a run, `atlas status --changes --json` names the records that rest on stale or missing
  evidence (`changes.records.ids`).

### 9. What changed in shared code

- `core`: `SourceItem.ContentTag`; `ExtractionResult.JSON` and `ExtractionResultFromJSON`; the
  contract of `Extractor` (section 1).
- `pipeline`: `Input.Memory`, `LinkInput.Facts`, `RecordBuilder.EvidenceAt`,
  `Report.Documents` and `Report.Remembered`, the failure `stale_memory`. `Report.JSON` is
  unchanged, and is the same for an update and a full rebuild.
- `storage`: the state file.
- `sourcefs`, `sourcegit`: tags, and a clock that can be given.
- `domaincode`, `domaintracker`, the reference linker: section 3. Their output is unchanged.
- `cli`: `index --full`, `status --changes`, a line and an `update` object in what `index`
  prints, a line and an `indexing` object in what `status` prints; the surroundings of the
  command line gain the build and the clock a source judges by.
- Recorded output (`testdata/parity/cli`): what `index` and `status` print, and the usage text.
  With the eight invocations of ADR 0013, 112 of the recorded invocations print something else
  than on `main` at `4fa4cd7`. No recorded index and no recorded explorer file changed.
- Not changed: the index format, the explorer and its contract, the JSON of a report.

## Measured

### M7: an update equals a full rebuild

| What                                                                                               | Result                                                    | Test                                       |
| -------------------------------------------------------------------------------------------------- | --------------------------------------------------------- | ------------------------------------------ |
| Scripted changes through the command line, each compared with `index --full`                       | 13 of 13                                                  | `internal/cli/cli_incremental_test.go`     |
| Generated sequences, every domain: index, report and what is remembered against a run from nothing | 840 of 840 (60 sequences of 14 steps, 15 kinds of change) | `internal/integration/incremental_test.go` |
| The same test once with 600 sequences                                                              | 8,400 of 8,400                                            | not kept at that size; it takes 28 s       |
| Two copies of a directory, one updated and one rebuilt, changed alike                              | 60 of 60                                                  | `internal/cli/cli_property_test.go`        |
| The same for Git repositories, with commits and uncommitted changes                                | 32 of 32                                                  | the same                                   |
| Index runs of the reference scenarios whose index the TypeScript implementation recorded           | 34 of 42 are now updates; all 42 write the recorded bytes | `internal/cli/parity_test.go`              |

The generated sequences found two faults while this was built, both fixed: a document read again
with another text of the same size could hand a linker what it had kept of the old text, and a
memory kept facts no run asked for any more. The first is why one kind of change in the test
alters a letter and nothing else.

### M10, for indexing: what an update costs

One machine: an Apple M5 with 10 cores, macOS, Go 1.26.5, while other work kept its load average
between 6 and 7. Each number is 20 runs from process start to exit, in rounds of a full rebuild,
an update with nothing changed, an update after one file changed, and `atlas status`; mean and
standard deviation in milliseconds, peak resident memory in MiB. The binary was built with
`CGO_ENABLED=0 go build -trimpath`. The script is `docs/measurements/update-cost.py`.

| Project                                     | Full rebuild   | MiB   | Update, nothing changed | MiB   | Update, one file changed | `status`     | Ratio |
| ------------------------------------------- | -------------- | ----- | ----------------------- | ----- | ------------------------ | ------------ | ----- |
| This repository, `filesystem` (267 files)   | 105.6 ± 3.2    | 46.6  | 68.7 ± 3.9              | 36.1  | 68.8 ± 1.6               | 22.7 ± 0.6   | 1.5   |
| This repository, `git` (108 commits)        | 2619.5 ± 202.5 | 46.7  | 142.7 ± 11.2            | 37.3  | 145.4 ± 11.2             | 24.7 ± 3.8   | 18.0  |
| This repository 20 times over (5,340 files) | 1998.3 ± 121.6 | 338.7 | 971.0 ± 58.1            | 312.5 | 986.0 ± 88.0             | 196.2 ± 21.8 | 2.0   |

The index of the last project is 18.2 MB and its state 16.6 MB; of the first, 1.16 MB and
0.84 MB. In every measured update the command said what it did: 0 or 1 documents read and worked
through, the rest used as they were.

What limits each number, from a profile of eight updates of the largest project and not from
reading the code:

- **An update costs the same whether one file changed or none** (68.8 against 68.7 ms, 986
  against 971). What is left is not the work on documents.
- **It is work in proportion to the index.** Of the samples in the command: the secret scan over
  every record 21%, checking the index against its schema and writing it 19%, listing the files
  16%, reading and checking the previous index 10%, reading the state 4%; the garbage collector
  and the memory it asks the system for take a quarter of all samples. That is why the ratio on
  a directory is 1.5 to 2, and why it will not be 10 while the index is one file that is
  validated, scanned and written whole.
- **Through Git it is 18, because a full rebuild is `git`.** It starts three processes for each
  commit message; an update reads no message, since the ID of a commit says what its message
  is. What remains is the processes that list the tree.
- **A remote source is listed again by an update**: listing is reading. Against the repository
  of this project on GitHub (8 pull requests, 147 commits) a full rebuild made 11 requests in
  5.4 s and an update 3 in 1.2 s, because the commits of a merged pull request are not asked
  for again (ADR 0013, section 10); before that an update made 11. What an update always saves
  is the work on the answers: 0 documents worked through against 8.

What else the numbers could be measuring was looked at: every run exited with 0 and reported its
counts; the index is written in every run, so nothing is skipped; the standard deviation is
given, and the machine was not quiet. Not measured: another machine or operating system, a cold
file cache, a real remote source, a project larger than 5,340 files.

Memory went up for both kinds of run, because both keep what they remember: 338.7 MiB for a full
rebuild of the largest project. ADR 0010 measured 191.7 MiB for 3,520 files, before there was a
state.

## Open to revisit

1. **Trusting the size and the time of a file** (section 2). The alternative is to read and hash
   every file in every run, which is always right and saves less: reading is 40% of a full
   rebuild of a large directory (ADR 0010). `--full` and `status --verify` are the remedies now.
2. **The state is about as large as the index**, and is read, checked for nothing and written in
   every run.
3. **An update is bound by the index, not by the change** (measured above). Scanning only what is
   new, or an index that is not one file, would change that; both touch what the last gate
   before a write guarantees.
4. **Little is saved on requests to a remote source**: the commits of merged pull requests, and
   nothing else (ADR 0013).
5. **`ChangeDetector`** (what an adapter says changed since a revision) is still unused. A tag
   per document made it unnecessary for what is built here.
6. **A model that proposes claims** (ADR 0011) is asked again in every run about the sources
   that opted in. What it proposed is not remembered: it is not a function of the text.
