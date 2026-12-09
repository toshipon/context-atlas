---
id: adr-0013
date: 2026-11-27
---

# ADR 0013: Tracker sources: GitHub and Jira

- Status: proposed. It is implemented, because the adapters could not be built without these
  decisions. The owner has not reviewed it; "Open to revisit" lists what most needs a ruling.
- Date: 2026-11-27
- Builds on: ADR 0005 (boundaries), ADR 0006 (domains), ADR 0008 (the pipeline; its section 1
  named `source-github` and `source-jira` as packages that did not exist yet).

## Context

Phase 2 left two source adapters open: GitHub and Jira. They differ from the two that exist in
three ways. They read over the network, so the gate of ADR 0005 is used for the first time by
code of this repository. They need a credential. And what they list are not files: an issue has
no path and no text until something gives it both.

No core principle changes. `internal/core` changes in two places (section 8).

## Decisions

### 1. Packages

| Package                      | Contents                                                           | May import                       |
| ---------------------------- | ------------------------------------------------------------------ | -------------------------------- |
| `sourcehttp`                 | The one way a remote source asks: a bounded GET that expects JSON  | `core`                           |
| `sourcegithub`, `sourcejira` | The two adapters                                                   | `core`, `sourcehttp`, `workitem` |
| `workitem`                   | The text in which a tracker source hands over an item (pure)       | `core`                           |
| `domaintracker`              | Records from those texts: an extractor and a linker (pure)         | `core`, `pipeline`, `workitem`   |
| `fakeapi`                    | Stand-ins for the two APIs over made-up data. Tests and tools only | nothing of this module           |

`internal/archtest` holds these rules, and one more: only `sourcehttp` imports a package that
opens a connection, and the only request it builds is a GET. A source built on it cannot write.
That is the read-only rule (AGENTS.md, rule 4) for remote sources, held by structure.

### 2. An item is a document

An adapter lists items with a path, a media type and a revision, and returns text for each, like
any source. What the text is, is decided here:

| Item                     | Path                                                             | Text                                     |
| ------------------------ | ---------------------------------------------------------------- | ---------------------------------------- |
| Issue (GitHub)           | `issues/42.md`                                                   | A header, an empty line, the body        |
| Pull request             | `pulls/7.md`                                                     | The same                                 |
| Comment                  | `issues/42/comments/1001.md`, `pulls/7/...`                      | The body                                 |
| Review comment           | `pulls/7/reviews/2002.md`                                        | The body                                 |
| Commit of a pull request | `pulls/7/commits/<sha>.md`                                       | The message                              |
| Issue (Jira)             | `issues/ORD-42.txt`                                              | A header, an empty line, the description |
| Comment (Jira)           | `issues/ORD-42/comments/10001.txt`                               | The body                                 |
| A part that was not read | `pulls/7/unread-commits.md`, `issues/ORD-42/unread-comments.txt` | A header that says which part and why    |

The header is the `workitem` format: `Key`, `Kind`, `Title`, `State`, `Type`, `Labels` and one
`Link` line for each link the tracker keeps. A field is one line whatever the tracker holds, and
the header ends at the first empty line. So nothing in a title, a label or a body can add a
field, and the body cannot be taken for the header; `workitem.Parse` refuses a text whose header
holds anything unexpected. Jira gives a description as a tree of nodes; `sourcejira` writes out
what a reader sees of it as plain lines, so that a line can be cited.

Only what was written is read. Neither adapter reads an author, an assignee, a reporter or an
address, and the tests give every fake item a person and check that none reaches a document.

A revision is the time the tracker says the item was last updated, or the ID of the commit.

### 3. What becomes a record

`domaintracker` records what the tracker holds as structure, and nothing an item says.

- An issue is an entity of the core type `issue`; a pull request is a `tracker:change`. Both are
  `confirmed_fact`: that the item exists is what its document shows. The ID is `issue:ORD-42` or
  `change:acme/orders/7`.
- The state, the type and the labels the tracker records are one claim each, citing their line.
- A link the tracker keeps (`Link: blocks ORD-57`), and a number that names a sibling (`#3` in
  an item of `acme/orders`), become a `references` edge that cites the line. It is always
  `references`: that one item "blocks" another is the tracker's wording, kept as the summary of
  the evidence, and not turned into `depends_on`.
- The comments of an item are one claim, "ORD-42 has 3 comments.", which cites them; so are the
  commits of a pull request. Comments and commits are evidence, not entities. One that names
  another item, or anything the reference linker knows, is recorded as a claim about what it
  names, as a commit message of a repository is.
- The reference linker reads these documents like any other. A decision record that names
  `ORD-42` references the issue, and an issue that names `aws_db_instance.orders` references the
  resource. That is what ties the sources together.

Whether an issue is a proposal or a decision is not read from it. An open issue that says "we
should keep 35 days" is a confirmed issue, not a proposal about retention.

### 4. What could not be read is a gap

- **A link to an item that is not in the index** (another project, or one the credential cannot
  see) becomes an `unknown` claim on the item that links: it is known to exist, and nothing else.
- **A part of one item that the source refused** (the commits of one pull request, the comments
  of one issue) is listed as a document of its own that says which part and why. The linker makes
  an `unknown` claim of it: "The comments of ORD-42 could not be read when this was indexed
  (permission_denied)." No count of comments is recorded for an item whose comments were never
  read. What a run before read of that part stays in the index, with its evidence marked
  `inaccessible` (ADR 0016, sections 3 and 4).
- **Comments a credential may not read.** A credential can be allowed a repository and not all
  of it. When GitHub refuses the list of comments, or of review comments, as not permitted or as
  not there, that is a gap of every item the list would hold comments of ("The review comments
  of acme/orders#7 could not be read ..."), the rest is read, and the source stays `available`.
  A list of comments is read whole before any of it is listed, so a count of comments is never
  one of half a list.
- **A listing that cannot be finished** for any other reason (the server said to stop for now,
  did not answer, or failed) returns the reason, and the run ends without an index (ADR 0016,
  section 2; until then the pipeline kept what was listed and marked the source
  `inaccessible`). That holds wherever the server stops answering: also while the commits of a
  pull request or the comments of an issue are asked for. After a server said to stop for now,
  the adapter asks it nothing more.
- **What this program's own limit on requests cuts off** is a gap of each item that was not
  asked about, unasked.
- **A credential that is refused is not a gap.** It ends the run (section 11).

For this an adapter can name `rate_limited`, `timeout` and `credential_refused` besides
`not_found` and `permission_denied`, for a document and, through `core.SourceError`, for a
listing. The text of an error is still never passed on.

`sourcehttp` waits when a server asks it to (`Retry-After`, or a quota that is used up with the
time it is given back), at most one minute in total for one command, and gives up with
`rate_limited` when the wait is longer. It bounds one request in time (20 s), one answer in size
(8 MiB) and one command in requests (2,000).

### 5. The network is used only on the caller's word

Both adapters say `Network: true`. The pipeline skips such a source unless the caller allowed the
network (`atlas index --allow-network`), and `FetchEvidence` refuses it (`status --verify
--allow-network`). That is ADR 0005, unchanged.

What is new is that nothing is prepared either. A remote source is built when it is first read:
a command without `--allow-network` reads no variable of the environment and starts no program.
A command with it says, before it reads anything, which source lacks what
(`source_not_configured`), by the names of the variables and never by their values.
`atlas doctor` does not ask a remote source; it says which variables are missing.

### 6. The configuration says what, never where

`.atlas/config.json` is a file of the project, and a project can come from someone else (ADR
0010, section 8). For a remote source it holds what to read and nothing else:

```json
{ "id": "src:github", "adapter": "github", "repository": "acme/orders", "description": "..." }
{ "id": "src:jira", "adapter": "jira", "project": "ORD", "description": "..." }
```

Where the API is and the credential for it come from the environment of whoever runs the command:

| Variable                                                 | For                                                     |
| -------------------------------------------------------- | ------------------------------------------------------- |
| `ATLAS_GITHUB_TOKEN`, `GITHUB_TOKEN`, `GH_TOKEN`         | The token, in this order. Then `gh auth token` is asked |
| `ATLAS_GITHUB_API_URL`                                   | Another API than `https://api.github.com`               |
| `ATLAS_JIRA_URL`, `ATLAS_JIRA_EMAIL`, `ATLAS_JIRA_TOKEN` | The site, the account and its API token                 |

So a configuration cannot send a credential anywhere, and cannot name a variable to send. An
address must be `https`, or `http` on this machine (which is what the tests use); it may hold no
user, query or fragment. A redirect is not followed: it is an address the server chose. The
address of a next page is made by the adapter and never taken from an answer. A Jira project is
given by its key, not by a query, and the key is checked before it is put into one.

A credential is held in memory for one command. It is in no artifact: not in the index, a
report, the state of ADR 0014, an explorer file or an error.

### 7. The tracker domain is used when there is a tracker

A configuration that names no domains uses `docs`, `aws` and `code`, and `tracker` when one of
its sources is read with `github` or `jira`. So a project without a tracker gets the vocabulary
and the explorer file it got before. A configuration can name `tracker` itself.

### 8. What changed outside the new packages

- `core`: the reasons `rate_limited`, `timeout` and `credential_refused`; `SourceError` and
  `ReasonOf`, so that a listing can name its reason. (ADR 0014 adds `SourceItem.ContentTag`.)
- `pipeline`: a listing that fails is counted under the reason its adapter named; the failure
  `credential_refused` (section 11).
- `domaindocs`: the two extractors no longer read an item that has a media type. A source gives
  one only to what is not a file of its tree, and an issue is not a requirements document
  whatever its path ends in.
- `cli`: the adapters `github` and `jira` with `repository` and `project` in a source; the
  surroundings of the command line gain the environment and a way to run one program; `doctor`.
- Recorded output (`testdata/parity/cli`): eight invocations of the error scenario print a
  longer list of adapters or of domains. Nothing else printed changed, and no index did.

### 9. The binary

`net/http` and TLS are linked for the first time. Built with `CGO_ENABLED=0 go build -trimpath`
for macOS on arm64, the binary is 11,384,914 bytes, against 5,578,146 for `main` at `4fa4cd7`.
`atlas --help` takes 4.8 ± 0.4 ms from process start to exit, against 3.4 ± 0.3 (38 runs each,
alternating). The module still has no dependency outside the standard library.

### 10. What an update is told

The command line tells the GitHub adapter what the last run kept of its documents: path, size
and hash (`sourcegithub.Options.Remembered`). The adapter uses it for one thing. The commits of
a pull request that is merged do not change. When the last run listed them, and the document of
the pull request hashes to what it did then, the pull request was merged then too, because its
document states its state: its commits are listed from what was kept, tagged with the commit ID
(ADR 0014, section 2), and nothing is asked. Whoever reads one gets it with the one request that
brings every commit of that pull request. `atlas status --changes` saves the same requests; a
full rebuild is told nothing and asks for everything.

A document that is read outside a listing (checking evidence, or a text an update needs after
all) is asked for once and kept for the life of the adapter, in both adapters, and such requests
are made one at a time, as GitHub asks of its clients.

### 11. A credential that is refused stops the run

Decided by the owner on 2026-11-27. The run against GitHub (below) had shown a token that is
not accepted reported as a source that could not be read. Reproduced against the stand-ins,
that is: the source is marked `inaccessible`, its records leave the index, the index that was
there is written over, and the command ends with 0. A token that expires must not empty an
index.

**What counts as refused.** The reason `credential_refused`, which is not `permission_denied`:

| What happened                                                                      | Reason                      |
| ---------------------------------------------------------------------------------- | --------------------------- |
| There is no credential, or the server does not accept it (401), whatever was asked | `credential_refused`        |
| The list of the items is not permitted (403): GitHub's issues, Jira's search       | `credential_refused`        |
| GitHub answers "not found" (404) for the list of the items                         | `credential_refused`        |
| A part is not permitted or not there (403, 404): a list of comments, commits       | a gap (section 4)           |
| Jira answers "not found" for the search: the address is not that of a site         | `not_found`                 |
| A rate limit, no answer, a server that fails                                       | ends the run too (ADR 0016) |

`sourcehttp` tells 401 from 403. An adapter says which 403 is the whole source: the one for the
first thing it asks, without which nothing of the source can be read. The 404 of GitHub is in
the list because that is what GitHub answers for a private repository the credential may not
see; it is also what it answers for a repository that is not there, and the message says so.
This row goes beyond the words of the decision ("401/403") and is for the owner to confirm.

**What a run does.** `pipeline.Run` ends with the failure `credential_refused` and gives no
index. It returns its report, which counts `credential_refused` once under each source that
refused, and it leaves `Input.Memory` as it was. A source that refuses when it is listed ends
the run before any document of any source is asked for.

**What the command line does.** `atlas index`, as an update and with `--full`, ends with 1. It
writes nothing: the index and the state of ADR 0014 are the bytes they were, and a first run
leaves no index. It does not make the run again in full, as it does for an
update that fails otherwise: asking again does not change the answer. The message names the
source, says what a refusal means and what to do, by the names of the variables and never by
what they hold, and repeats nothing the server said (one line, broken here):

```
error: src:github refused the credential: the token is not valid (any more), or it may not
read this repository (the host answers the same for a repository that is not there: check
`repository` of the source). Give a token that may, in ATLAS_GITHUB_TOKEN, GITHUB_TOKEN or
GH_TOKEN, or sign in again with the command line of the host (gh auth login). Nothing was
written: the index and what was remembered are as they were.
```

With `--json` the failure has the code `credential_refused`. `atlas status --changes
--allow-network` ends the same way, since it cannot tell what changed. `atlas status --verify
--allow-network` writes nothing in any case: it counts the evidence of that source as
`inaccessible`, as before. A credential that is missing was already found before anything is
asked (`source_not_configured`, section 5), and that too leaves the index as it was.

**What is the same as before.** A part a credential may not read is a gap of its items, the run
goes on and ends with 0 (section 4). A source that is not allowed the network is skipped (what
was indexed of it stays since ADR 0016, section 9).

## What was verified, and what was not

- **A refused credential** (section 11), against the local stand-ins. For seven refusals (a
  token that is not accepted, a list of items that is not permitted or "not found", a token
  that stops being accepted in the middle of a run; on both services), as an update and with
  `--full`: before the change `atlas index` ended with 0 and wrote an index without the
  records of the source, in 14 of 14 cases; now it ends with 1, and the index and the state
  are the same bytes in 14 of 14. Three partial refusals still end with 0 and a gap.

- Both adapters are tested against local servers (`fakeapi`) over made-up data: paging, a rate
  limit with a short and with a long wait, a server that does not answer, a refused credential, a
  repository that cannot be seen, a part that is refused, and reading one document without a
  listing. No test reaches a real service.
- End to end (`internal/integration/tracker_test.go`): a project of files with a fake repository
  and a fake tracker. Without the caller's word no request is made and no credential is read.
  With it, 0 of the confirmed records have evidence that does not verify when every document is
  read again one at a time (M2 for remote sources). Ten injection attempts through tracker text
  change no record's standing and add or remove no record (M9).
- **Against GitHub itself, reading only, on the repository of this project** (2026-11-27, with
  the owner's word; the token of `gh auth token`, given through the environment). The first
  index listed 8 pull requests, 0 issues, 0 comments, 0 review comments and 147 commits, which
  are the counts the API gives for each pull request, in 11 requests and 5.4 s. Read again one
  document at a time, 174 of 174 evidence records hash to what the index says, and 0 of 31
  confirmed records are unverified. The index is the same bytes from an update and from a full
  rebuild. The token is in none of the files written, and no login or address of a person is.
  What this run did not exercise: comments and issues (the repository has none), more than one
  page of a list, and a rate limit.
- **What that run found, fixed since.** Checking the evidence asked once for every evidence
  record and listed the commits of a pull request once for every commit: 174 requests and 26 s.
  A document read outside a listing is now asked for once (16 requests, 7 s). An update asked
  as often as a full rebuild (11 requests); it now takes the commits of a merged pull request
  from what the last run kept (3 requests, 1.2 s; section 10). And a refused list of comments
  marked the whole source as unreadable (section 4).
- **Not verified against Jira.** The shapes of its answers are taken from the published OpenAPI
  document (`/rest/api/3/search/jql`, `/issue/{key}/comment`, the link schemas). A field that
  differs in practice would show as a missing title or state, not as a wrong record.
- **The least a token must be allowed was not tested.** The run used a token with the classic
  scope `repo`, which GitHub names as the scope it accepts for the list of issues and of their comments (`X-Accepted-OAuth-Scopes: repo`); for a private repository there is no narrower classic scope. A
  fine-grained token limited to this repository with read access to issues and to pull requests
  should be enough, and was not tried: making one needs the owner. A refusal was seen only as a
  made-up token (401; then reported as `permission_denied` with the source `inaccessible`, now
  the end of the run, section 11) and as refusals answered by a local stand-in. For Jira the documented scope is `read:jira-work` with
  permission to browse the project.

## Open to revisit

1. **An update still lists everything else.** The items and both lists of comments are asked
   for in every run, and so are the commits of a pull request that is open. Conditional requests
   would save answers that did not change; they need the adapter to keep more between runs than
   it is told now (section 10).
2. **A remote source that is not allowed in a run left the index**, until ADR 0016, section 9.
   `atlas index` without `--allow-network` still skips it and ends with 0, but what was indexed
   from it before stays, with its evidence marked `stale`, and the report and the status say
   so.
3. **A remote source that fails for another reason** left the index too, until ADR 0016: such
   a run now ends, and a part that cannot be read keeps what was read of it before. What is
   left of this point: Jira's answers were never seen (below). If it answers a search by an
   account that may not see the project with an empty list, the run goes on and the project
   leaves the index (with 400 it now ends, as for any failure). In the other direction, "gone"
   (410) is read as "not found": should GitHub answer so for the list of items of a repository
   whose issues are turned off, that repository is reported as a refused credential. Neither
   was seen.
4. **Text of a remote source is not quoted.** `context --evidence-text` and the explorer have no
   way to allow the network, so evidence of a remote source is listed and not quoted.
5. **`references` for every link**, and one claim for all comments of an item (section 3).
6. **IDs do not carry the source** (ADR 0008, section 3). Two trackers with the same keys
   collide. A GitHub item carries its repository in its key; a Jira issue does not carry its
   site.
7. **A number names a sibling only within one source.** `#42` in a file of the repository is
   not linked to the issue: outside a tracker, a number is not a name.
8. **The API version of GitHub is pinned** to `2022-11-28`.
