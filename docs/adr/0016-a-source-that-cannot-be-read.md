---
id: adr-0016
date: 2026-11-27
---

# ADR 0016: A run does not write an index that lost what it could not read

- Status: sections 2 and 3 are the owner's decision of 2026-11-27, section 9 the owner's
  decision of 2026-11-27 that followed it. What this record adds to the words of those decisions
  is listed under "For the owner to rule on".
- Date: 2026-11-27
- Builds on: ADR 0005 (boundaries), ADR 0008 (the pipeline), ADR 0013 (tracker sources; its
  section 11 is the same rule for a refused credential), ADR 0014 (the incremental index).

## Context

ADR 0013, section 11, made a refused credential the end of a run. Every other way in which a
source cannot be read was left as it was, and listed as open: the source was marked
`inaccessible`, the run ended with 0, and the index that was there was written over without
the records of that source. Reproduced before this change, for every kind of source:

| What happened                                                                | Before: exit, and what was written                   |
| ---------------------------------------------------------------------------- | ---------------------------------------------------- |
| GitHub or Jira fails, answers with what is no list, or says to wait too long | 0; an index without the records of the source        |
| The root of a directory source is gone, or may not be read                   | 0; an index without the records of the source        |
| The root of a Git source is no longer something `git` can list               | 0; an index without the records of the source        |
| A file that was indexed may no longer be read (a full rebuild)               | 0; an index without the records of the file          |
| A directory that was indexed may no longer be read                           | 0; an index without its records, nothing in a report |
| A list of comments that was read before is refused                           | 0; a gap, and the comments read before are gone      |

An index is what answers are given from. One that silently lost a part is worse than one that
is a day old.

## Decisions

### 1. Two ways of not being able to read

A source that cannot be read **to the end** and a **document** that cannot be read are told
apart, by every source in the same way:

| Source     | The source cannot be read to the end                                                                                                                                 | A document, or a part, cannot be read                                               |
| ---------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------- |
| filesystem | The root is not there or may not be read; a directory fails to be read for another reason than permission                                                            | A file that may not be read; a directory beneath the root that may not be read      |
| git        | `git` cannot name the commit or list the files (not a working tree, an index it cannot read)                                                                         | A file or a commit message that cannot be read                                      |
| github     | The list of items fails; a list of comments fails for another reason than not being permitted; the server says to stop for now or does not answer, whatever is asked | A list of comments that is not permitted; the commits of one pull request that fail |
| jira       | The search fails or is not there; the server says to stop for now or does not answer, whatever is asked                                                              | The comments of one issue that fail for another reason                              |

The limit this program sets itself on the requests of one run (2,000) is not a failure of the
source: what it cuts off is a part that was not read, item by item (ADR 0013, section 4).

A credential that is refused is ADR 0013, section 11, and unchanged.

### 2. A source that cannot be read to the end ends the run

`pipeline.Run` ends with the failure `source_unavailable` and gives no index. It returns its
report, in which each such source says why (`SourceReport.Failed`: `rate_limited`, `timeout`,
`not_found`, `permission_denied` or `adapter_error`), and it leaves `Input.Memory` as it was. A
source that fails when it is listed ends the run before a document of any source is asked for.

`atlas index`, as an update and with `--full`, ends with 1 and writes nothing: the index and
the state of ADR 0014 are the bytes they were, and a first run leaves no index. It is not made
again in full, as an update is that fails for another reason: asking again does not change the
answer. The message names the source and the reason code, says what that means for this kind of
source and what to do, and repeats nothing a service or the system said, no address and no
path of the machine:

```
error: src:jira could not be read to the end (rate_limited): the service said to wait longer
than one run waits. Run the command again later. Nothing was written: the index and what was
remembered are as they were.
```

With `--json` the failure has the code `source_unavailable`.

### 3. A document that cannot be read is a gap, and what was made of it stays

The run goes on and ends with 0. The document is counted in the report under its reason, as
before. What is new is what the index holds of it afterwards: **what the last run made of it**,
with the evidence of that document marked `inaccessible`.

- _Which reasons._ `permission_denied`, `rate_limited`, `timeout` and `adapter_error`. Not
  `not_found`: a document that is listed and then not there is gone, as one that is no longer
  listed is. Not `too_large` and `binary`: that is what the document is.
- _What "what the last run made of it" is._ The run is given what the last run remembered
  (`pipeline.Input.LastKnown`; for an update that is its memory, for a full rebuild it is the
  state it would otherwise not read). A document that cannot be read is taken through the path
  of a document that did not change (ADR 0014, section 2): what the extractors returned, what
  each linker kept, and the hashes of the lines that were cited. So the index is the one of the
  run before in everything that rests on that document, including what linkers work out across
  documents, and differs in one field: the `availability` of the evidence that points into it.
  That evidence keeps the time and the revision it was captured at.
- _What a reader sees._ A record that rests on such evidence has `insufficient` evidence in
  retrieval, `atlas status` counts `inaccessible_evidence`, and a question that rests on it is
  withdrawn (ADR 0012). `atlas index` says how many documents were kept
  (`update.kept`; "1 document could not be read and is kept as it was; its evidence is marked
  inaccessible").
- _For how long._ Until a run reads the document again, or its source lists it no longer. What
  is remembered of it carries no tag, so every run asks for it again; read again with the same
  text, nothing is worked through again.

A full rebuild still trusts nothing it can check. What it cannot check it does not drop.

### 4. A place that could not be listed

A document that is left out of a listing is taken for one that is gone. So an adapter that
could not list a part of its source says so instead of leaving it out:
`core.SourceItem.Unlisted`, set to the reason code, on an item that is not a document and whose
path is the place.

- The filesystem adapter yields one for a directory beneath the root that it may not read. It
  used to skip such a directory without a word.
- The tracker adapters yield one next to each document that says a part could not be read
  (ADR 0013, section 4): `issues/1/comments`, `pulls/3/commits`, `issues/ORD-42/comments`.

The pipeline takes the documents the last run knew beneath such a place as documents of this
run that cannot be read (section 3), without asking for them, and counts the place once under
its reason. So an item whose comments are refused keeps the comments that were read before,
marked, next to the claim that says they could not be read this time.

### 5. When nothing can be kept

What the last run remembered can be used only when it was written by this build, with this
configuration, next to the index that is there (ADR 0014, section 4). Otherwise there is
nothing to keep a document from. Then:

- A document the index holds no evidence of is a gap, as it always was: nothing is lost.
- A document the index **does** hold evidence of would be lost. The run ends with
  `source_unavailable`, names the documents (`SourceReport.Lost`) and writes nothing:

```
error: src:repo: docs/b.notes could not be read (permission_denied). The index holds records
of what is named, and nothing was remembered that they could be kept from, so an index built
now would lose them. Make it readable and run the command again; to build an index without
it, remove .atlas/atlas-index.json first.
```

### 6. What changed in the adapters

- `sourcefs`: the place of section 4; the root that is not there or may not be read is named
  (`not_found`, `permission_denied`) without the error of the system, which holds a path; a
  file or a directory that goes away while the tree is walked is not there, and no longer fails
  the listing.
- `sourcegithub`, `sourcejira`: a server that says to stop for now, or does not answer, while
  the commits of a pull request or the comments of an issue are asked for ends the listing with
  that reason. It used to make a gap of that item and of every item after it. The places of
  section 4.
- `sourcegit`: nothing. It already ended its listing with an error.

### 7. An update and a full rebuild

ADR 0014 holds an update to what a full rebuild writes. Both are given what the last run
remembered for the documents they cannot read, so they keep the same. One difference remains,
and is stated here instead of hidden: **an update does not ask for a document its source says
did not change**, so it does not find out that such a document can no longer be read. It keeps
the records, as always, and does not mark the evidence. A full rebuild, or the first update
after the document changed, asks and marks. The index says what the run that wrote it found.

### 8. Recorded output

`testdata/parity/cli/errors.json`: 11 of 514 steps. `atlas index` of a project whose root is
not there now ends with 1 and writes no index, where the reference ended with 0; the nine steps
after it (`doctor`, `status`, `search`, and the next `index`) see a project without an index.
Listed in ADR 0010, section 7.

### 9. A source that is not asked, because the network was not allowed

A source whose adapter reaches the network (GitHub, Jira, Confluence and Google Drive; the rule is
on every adapter that says `Network: true`, so also on those that come later) is not asked unless
the caller allows the network (ADR 0005, `--allow-network`). That is the caller's word, not a
failure, and stays what it was: nothing is asked, nothing is read from the environment, and the run
ends with 0. What changed is what the index holds of such a source afterwards. It used to lose every
record of it, as an index of a source that lists nothing would. Now:

- _What is kept._ The source is taken as a place that could not be listed (section 4) that is
  the whole source: every document the last run knew of it is a document of this run that is not
  asked, and what the last run made of it stays (section 3), with what linkers work out across
  documents and sources. It is counted once, under `network_not_authorized`, as before.
- _How it is marked._ Its evidence is `stale`, not `inaccessible`: nothing says the source cannot
  be read, only that this run did not check it. It keeps the time and the revision it was
  captured at. A record that rests on it has `insufficient` evidence in retrieval, as for any
  evidence that is not `available`, and a question that rests on it is withdrawn (ADR 0012).
- _What a reader sees._ `atlas index` says how many documents were not asked
  (`update.notAsked`; "6 documents of src:github, src:jira were not asked (no --allow-network)
  and are kept as they were; their evidence is marked stale"). `atlas status` counts
  `stale_evidence` among the gaps, as it always did, and names the sources and how much of their
  evidence was not checked (`notChecked`; "Not checked in the last run: src:github (8 evidence),
  src:jira (5 evidence). The network was not allowed; atlas index --allow-network checks
  them."). Both are said only when there is something to say.
- _For how long._ Until a run is allowed the network: the source is asked, what did not change
  is not worked through again, and its evidence is `available` with the time it was checked.
- _When nothing can be kept_ (section 5): what the last run remembered cannot be used, and the
  index holds records of the source. The run does not drop them without a word: it ends with
  `source_unavailable`, writes nothing, and says what to do:

```
error: src:github, src:jira were not asked (no --allow-network). The index holds records of
them, and nothing was remembered that they could be kept from, so an index built now would lose
them. Run atlas index --allow-network; to build an index without them, remove
.atlas/atlas-index.json first. Nothing was written: the index and what was remembered are as
they were.
```

A source the index holds nothing of is not asked, and that is no reason to end: the first run of
a project without `--allow-network` ends with 0, as before.

This changes one sentence of ADR 0014 (section 6): an index written by `atlas index` holds stale
evidence when a source was not asked, and only then.

## What was verified, and what was not

- **Before the change**, on `main` at `8007a2f`, 8 of the 10 tests of
  `internal/cli/cli_source_failure_test.go` failed (the two that passed hold what did not
  change: a document that is gone is not kept, and an update does not ask for a document that
  did not change). In 25 cases a run that had to end with an error ended with 0 and wrote the
  index over: 19 with a remote source, 4 with a directory, 2 with a Git working tree.
- **Sources that fail** (section 2): ten failures of the two stand-ins (a server error, an
  answer that is no list, a wait that is too long, an address nothing is at; for the list of
  items, a list of comments, the commits of a pull request, the comments of an issue), a
  directory root that is gone or may not be read, and a Git index `git` cannot read; as an
  update and with `--full`. Each ends with 1, with the index and the state the same bytes.
- **Documents that are kept** (sections 3 and 4): a file and a directory that may no longer be
  read, as an update and as a full rebuild; the comments of GitHub conversations, the commits
  of a pull request and the comments of a Jira issue. In `internal/pipeline/unread_test.go` the
  index of such a run is compared with the index of the run before, as text: they differ in
  the `availability` of the evidence of that document and in nothing else.
- **A source that is not asked** (section 9). Before the change, on `main` at `5d135f4` with
  only the reason code and the counter they name added, the tests of
  `internal/pipeline/offline_test.go` and `internal/cli/cli_offline_test.go` failed (5 of 5): a
  run without the network ended with 0 and wrote an index without a record of the source, and
  one that could not keep them did the same. After it, as an update and with `--full`: no
  request is made and no variable is read; the index is the one before but for the
  `availability` of the evidence of GitHub and Jira, compared as text; allowed the network
  again, it is the one before but for the time that evidence was captured. The same tests of
  the command line run for Confluence and Google Drive (ADR 0018) since they were merged, and
  pass without a change to either adapter; with the rule taken out of the pipeline, all 8 runs
  of them fail, as the 8 of GitHub and Jira do.
- **Not verified against GitHub or Jira.** Every failure is one a local stand-in answered.
- **Not verified on Windows**, where permissions are not what the tests take away, and not as
  a user no permission holds back: those tests are skipped for root.

## For the owner to rule on

1. **Section 5 ends a run for one document.** The decision says a document that cannot be read
   is a gap. Where nothing was remembered, the choice was between losing its records without a
   word and ending the run; this takes the second. The way out is in the message.
2. **A wait that is too long ends the run also in the middle** (section 6): the commits of the
   first pull request read, the second answered with "wait an hour". Before, the rest were
   gaps and the run ended with 0. The decision names a rate limit as a failure of the whole
   source; a repository that can never be listed within its quota is now never indexed.
3. **An update does not notice a document that did not change and cannot be read** (section 7).
4. **A source that is not allowed the network, and of which nothing can be kept, ends the run**
   (section 9). The decision keeps 0 as the exit code of a run without the network. Where what
   was remembered cannot be used (another build, another configuration, a state file that is
   gone), the choice was between dropping the records of the source with 0 and ending the run;
   this takes the second, as section 5 does. The way out is in the message.
5. **A source that lists nothing is believed.** A service that answers a search with an empty
   list where it should refuse (Jira's answers were never seen), or a root that is an empty
   directory, empties its part of the index with 0.
6. **A listing cut off by `maxItems`** drops what is beyond the limit, and says so in the
   report (`limitsHit`), as before.
7. **What is kept has no end of its own.** A document that can never be read again stays in
   the index, marked, until its source no longer lists it.
