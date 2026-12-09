---
id: adr-0018
date: 2026-11-27
---

# ADR 0018: Library sources: Confluence and Google Drive

- Status: proposed. It is implemented, because the adapters could not be built without these
  decisions. The owner has not reviewed it; "Open to revisit" lists what most needs a ruling.
- Date: 2026-11-27
- Builds on: ADR 0005 (boundaries), ADR 0013 (remote sources, `sourcehttp`, `workitem`), ADR
  0014 (an update writes what a full rebuild writes), ADR 0016 (a source that cannot be read).

## Context

The owner asked for two more remote sources: a space of Confluence Cloud and folders of Google
Drive. Both hold documents that are kept outside a tree of files: pages and files, the spaces
and folders they lie in, comments, labels and attachments. Decision records are often written
there rather than in a repository.

They are read the way the tracker sources of ADR 0013 are: read-only, over `sourcehttp`, only
on the caller's word (`--allow-network`), with the address and the credential from the
environment and never from the configuration. This ADR records what is new. No core principle
changes, and `internal/core` does not change.

## Decisions

### 1. Packages

| Package            | Contents                                                                   | May import                              |
| ------------------ | -------------------------------------------------------------------------- | --------------------------------------- |
| `sourceconfluence` | A space of Confluence Cloud (REST v2); the storage format written as lines | `core`, `sourcehttp`, `workitem`        |
| `sourcegdrive`     | A folder of Google Drive, or the top of a shared drive (REST v3)           | `core`, `sourcehttp`, `workitem`        |
| `domainlibrary`    | Records from documents and collections: an extractor and a linker (pure)   | `jsonx`, `core`, `pipeline`, `workitem` |
| `fakeapi`          | Stand-ins for both APIs over made-up data (`confluence.go`, `drive.go`)    | nothing of this module                  |

Shared code changed in three places, each small:

- `sourcehttp` returns an answer as text (`GetText`), bounded and cut at the bound with a flag
  that says so, for a download or an export of a drive. It takes a function that reads a refusal
  as a rate limit from its body alone (`Options.Throttled`): Drive answers 403 both for "too
  often" (`userRateLimitExceeded`) and for "not permitted".
- `workitem` has two more kinds, `document` and `collection`, with their media types
  (`text/x-source-document`, `text/x-source-collection`), and three more fields: `In` and
  `Container` (the key and the title of what a document lies in) and one `Attachment` line for
  each attachment. Two reason codes for a gap are added: `too_large` and `unsupported`.
- `domaindocs` reads a document of a library as a decision record (section 5). Reading a file is
  unchanged; the recorded outputs of `testdata/parity/` hold that.

### 2. What is a document

| Source     | Item                              | Path                                                                | Media type                 |
| ---------- | --------------------------------- | ------------------------------------------------------------------- | -------------------------- |
| Confluence | The space                         | `space.md`                                                          | `text/x-source-collection` |
|            | A page                            | `pages/111.md`                                                      | `text/x-source-document`   |
|            | A comment, a comment on a passage | `pages/111/comments/9001.md`, `pages/111/inline-comments/9002.md`   | `text/x-work-item-comment` |
|            | A part that was not read          | `pages/111/unread-labels.md` and so on                              | `text/x-work-item-gap`     |
| Drive      | A folder                          | `folders/<ID>.txt`                                                  | `text/x-source-collection` |
|            | A file                            | `files/<ID>.md`, `.csv`, `.txt`                                     | `text/x-source-document`   |
|            | A part that was not read          | `files/<ID>/unread-content.txt`, `folders/<ID>/unread-contents.txt` | `text/x-work-item-gap`     |

A path is made of IDs, never of titles or names: a page that is renamed or moved, and a file
that is renamed or moved, keeps its path, and so its evidence. The key of a page is
`<space>/<id>` (`ENG/111`); the key of a file or a folder is its ID.

The header of a page says what it lies in (`In: ENG/110`, `Container: Decisions`), its title,
its labels and its attachments; the body is what a reader sees, with the title as its first
heading. The header of a file says what folder it lies in, its name and its kind. Only what was
written is read: no author, owner, editor or person a file is shared with. The fields asked of
Drive name nobody (`id,name,mimeType,modifiedTime,version,size,md5Checksum,parents,trashed,
capabilities/canDownload`). Of an attachment only its name, type and size are kept; it is never
downloaded.

### 3. What is read, and how much

**Confluence.** The body comes in the storage format and is written out as lines: a heading as
a heading, a paragraph, a list item or a row of a table as a line. Nothing of the markup is
passed on and no macro is run. A macro is read for the text it holds (a status, a Jira key) or
named where it stands; what it would show when rendered (another page, a query, a script) is not
worked out. A link to another page becomes `[text](doc:ENG/120)`, or `[text](doc:ENG?title=...)`
when the storage format names the page by its title. One body is read up to 512 KiB, 200,000
nodes and 60 levels; the rest is a gap (`too_large`). A page lists its comments and the comments
on its passages; the replies to a comment are not read, and a page that has comments says so
with a gap (`unsupported`). A page whose parent is not a page (a folder, a whiteboard, a
database) lies in the space, and a gap says that its place is not known. Drafts, archived pages
and pages of another space are not read.

**Drive.** A folder is read with the folders in it, 20 deep. Documents of the editors are
exported: a document as Markdown (pictures are left out, and a link to another file of the drive
becomes `doc:<ID>`), a sheet as CSV (the first sheet only: that is what the API exports), slides
as plain text. Files of plain text, Markdown and CSV are downloaded. At most 4 MiB is asked for,
512 KiB kept, cut at the end of a line, with a `too_large` gap. Anything else (a PDF, an image, an
office file, a shortcut, a file the account may see and not download, text that is not UTF-8) is
listed with its header and a gap that says why, and its content is not asked for. There is no
pure-Go reader of PDF in this module, and a dependency would need an ADR of its own. A shortcut
is not followed: where it leads may be outside the folder.

### 4. What becomes a record

`domainlibrary` records what a library holds as structure, and nothing a document says:

- A document is an entity of type `library:document`, a collection one of `library:collection`,
  both `confirmed_fact`, named by the key and described by the title: `document:ENG/111`,
  `collection:fld-decisions1`. The type, the labels and the attachments are a claim each, citing
  their lines.
- What backs a document is its body, and its key line when it has none: not its header. The
  reference linker reads what backs an entity, and a header names what the document lies in and
  what it is called; read as text, every page would reference its parent beside `part_of`, and
  its decision would reference the page. What the header says is recorded by the claims and
  edges that cite its lines. So `status --verify` of an old index does not see a page that was
  only renamed; an update or a rebuild records the new title.
- What a document lies in is `part_of`, citing the `In` line. What it lies in that is not in the
  index is an `unknown` claim.
- A `doc:` link of a body, by key or by title, to another document of the same source is a
  `references` edge citing the line. Keys are read within one source.
- The comments of a page are one claim, "ENG/111 has 3 comments.", citing them; one that names
  something the reference linker knows is a claim about it, as for a tracker.
- A part a source could not read is an `unknown` claim.

The reference linker reads these documents like any other. A page whose macro names `ORD-42`
references the issue of a Jira source of the same project; a note of the repository that names
`ENG/111` references the page.

### 5. A decision record kept in a library

A document of a library is read as a decision record when its library files it among decision
records (what it lies in is called Decisions, ADR, ADRs, Decision records or Architecture
decisions), labels it so, or its title numbers it (`ADR 7: ...`). Never because of what its body
says: the body is untrusted, and a sentence cannot make a page a decision. A document titled
README, Index or Template is not one. Its status, decision and context are read from the body as
for a file, with the lines of the whole document; a header line is never read as a status, and
the record is backed by the body. A document without a body (a file that was not read) holds no
record. Its
ID is made of the library's key (`decision:ENG/111`, `decision:<file ID>`), so it is one of the
library's and cannot be taken for a record of a repository.

### 6. Where the credential comes from

```json
{ "id": "src:wiki", "adapter": "confluence", "space": "ENG", "description": "..." }
{ "id": "src:drive", "adapter": "gdrive", "folder": "<folder or shared drive ID>", "description": "..." }
```

| Variable                                                                   | For                                                                                             |
| -------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `ATLAS_CONFLUENCE_URL`, `ATLAS_CONFLUENCE_EMAIL`, `ATLAS_CONFLUENCE_TOKEN` | The site, the account and its API token                                                         |
| `ATLAS_GDRIVE_TOKEN`, `GOOGLE_OAUTH_ACCESS_TOKEN`                          | An OAuth access token, in this order. Then `gcloud auth application-default print-access-token` |
| `ATLAS_GDRIVE_API_URL`                                                     | Another API than `https://www.googleapis.com` (the tests' stand-in)                             |

An Atlassian API token serves Jira and Confluence alike. It is still given to each by its own
variables, and the Jira ones are not read for Confluence, so that a token is never sent to a
site that was named for the other.

A space is given by its key, and a person's own space (`~...`) is refused. A folder is given by
its ID; `root` (all of someone's drive) and an address are refused. An ID is checked to be
letters, digits, `-` and `_` before it is put into a query.

The least a credential needs, as the services document it (not tested against them):

- Drive: the scope `https://www.googleapis.com/auth/drive.readonly`. `drive.metadata.readonly`
  is not enough: it allows neither export nor download. For application default credentials:
  `gcloud auth application-default login --scopes=https://www.googleapis.com/auth/drive.readonly,https://www.googleapis.com/auth/cloud-platform`.
- Confluence: an account that may view the space. With a scoped API token, the read scopes of
  spaces, pages, comments, labels and attachments (`read:space:confluence`,
  `read:page:confluence`, `read:comment:confluence`, `read:label:confluence`,
  `read:attachment:confluence`); such a token is used through `https://api.atlassian.com/ex/confluence/<cloud ID>`
  as `ATLAS_CONFLUENCE_URL`.

### 7. Failures

As in ADR 0013, section 11, a refused credential stops the run, says which variables to check,
and writes nothing. When the folder or the space itself, or the first list of what is in it, is
refused or answered as not there, the credential is taken as refused: both services answer so
for what the account may not see, and a run must not take it for a source that holds nothing.

The rest is ADR 0016, applied to these two sources as to the others:

| Source     | The source cannot be read to the end: the run stops and writes nothing                                                                                                                                           | A part cannot be read: a gap, and what was read of it before is kept                                                                                                                                                                                                                                                                                                                   |
| ---------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| confluence | The list of pages fails, is not whole, or names the same next page twice; the site says to stop for now or does not answer, whatever is asked (the labels, the attachments or the comments of a page included)   | The labels or the attachments of one page that are refused or fail: the page is written without them, with a gap. Its comments, or its comments on passages: a gap, and the place `pages/<id>/comments` (or `inline-comments`) is unlisted, so the comments read before are kept, marked                                                                                               |
| gdrive     | A list of what is in a folder fails or is not whole; the drive says to stop for now (also in its answer only, as `userRateLimitExceeded`) or does not answer, whatever is asked (the content of a file included) | A folder the account may not look into: a gap, and the places `files` and `folders` are unlisted (a path does not say which folder a file lies in, so every file and folder known before and not listed now is kept, marked, until a listing sees all of them again). The content of a file that is refused or fails: the file cannot be read, and what was made of it is kept, marked |

What the program itself bounds (the requests of one run, the depth of folders, the size of one
answer) is a part that was not read, as in ADR 0016: a gap, and the run goes on. A file that the
account may see and not download, and a file of a kind that is not read, are what the file is:
listed with a gap, every run alike.

The tests are `internal/cli/cli_library_failure_test.go` (seven failures, in 12 runs as an
update and as a full rebuild, and three parts read before and refused now), and the tests of the
two adapters. Before the change, 6 of the 12 runs that had to stop did not: they wrote the index
over with gaps. All 3 parts were lost, and with a refused folder or a failed export, the decision
record the file held.

A run that is not allowed the network asks neither source, ends with 0 and keeps what was
indexed from them before, with their evidence marked `stale`: ADR 0016, section 9, which is on
every adapter that reaches the network. `internal/cli/cli_offline_test.go` runs its tests for
these two sources as for the trackers.

### 8. Updates

**Drive.** A file is listed with a tag (core.SourceItem.ContentTag) made of everything its
document is written from that the listing gives: ID, name, kind, `modifiedTime`, `version`,
`size`, `md5Checksum`, whether it may be downloaded, and the key and the title of its folder.
The command line tells the adapter what the last run kept; a file whose tag and size are as they
were is not asked for, and is read only if something asks for its text. What was missing of it
then (`too_large`, `unsupported`) is said again from what was kept, so an update writes the gap a
rebuild writes. Folders are always listed again: that is how a move, a deletion or a rename is
seen.

**Confluence.** Everything is asked for again. The version of a page changes with its body and
title, not with its labels, attachments or comments, so nothing the API gives says that those
did not change. The pipeline still leaves alone what hashes as it did.

Measured with the stand-ins (`docs/measurements/library-sources.md`): over 24 generated changes
to a drive of 130 files, updates made 281 requests and full rebuilds 2,638; every update wrote,
byte for byte, the index and the memory a full rebuild writes.

## Consequences

- A project can hold its decision records in a wiki or a drive, and they are decisions of the
  atlas with evidence, status and the `unknown` claim for a missing context, like those of a
  repository.
- The recorded outputs of the command line change in 8 invocations: the list of adapters and the
  list of domains printed by a failure now include `confluence`, `gdrive` and `library`.
- Neither adapter was run against the real service. The shapes of the answers are those of the
  published API definitions, as the stand-ins serve them.

## Open to revisit

1. **Confluence Data Center.** It speaks REST v1 (`/rest/api/content`) with another body format
   for some macros and a personal access token. A follow-up adapter, or an option of this one,
   would reuse the converter. Not built.
2. **Replies to comments** are not read (one request per comment). They are a gap of every page
   that has comments.
3. **Fewer requests to Confluence on update.** Four requests per page in every run. A search by
   last modification would not see labels or comments; asking the owner whether a stale count of
   comments is acceptable would allow it.
4. **PDF text.** Listed with a gap. A reader would be a dependency (ADR needed) or a bounded
   reader of uncompressed text streams, which reads few real PDFs.
5. **Sheets beyond the first.** The export gives the first sheet only; the others need the
   Sheets API, which is another scope.
6. **Requirements in a library.** Only decision records are read from documents; requirement
   headings could be, with IDs scoped like decisions.
