---
id: adr-0073
date: 2026-11-29
---

# ADR 0073: An explorer that stays up to date

- Status: proposed. The owner asked for a way to keep the explorer up to date; this ADR is how it
  was built. Three parts are flagged for the owner: the two requests the server now answers
  besides the three of ADR 0052 (decision 2), what an index run of the server asks of a remote
  source (decision 3), and that the server writes the index (decision 2).
- Date: 2026-11-29
- Builds on: ADR 0014 (an update writes what a full rebuild writes), ADR 0016 (a source that is
  not asked), ADR 0034 (explanations that still stand), ADR 0048 and 0052 (`atlas serve`).

## Context

A project moves on: its documents, its code and its tickets change, and the explorer (the wiki,
the drawings, the Deep Dive, the explanations and the questions) is as old as the last
`atlas index` and `atlas explore`. The owner's words: not one page that holds everything, but a
way to keep what the explorer shows up to date, without a person running `atlas index` each time.

Two things were already there. `atlas status --changes` lists the documents that changed since
the index was written, from what the last run remembered (ADR 0014), and an explanation whose
evidence changed is marked `stale` with the command that writes it again (ADR 0034). Neither
reached a reader who has the explorer open.

## Decisions

### 1. The page says how fresh it is

The data document gets `freshness` (`docs/explorer-contract.md`):

- `indexedAt`: when the index was written, from the state the run kept next to it; absent when
  there is no state.
- `sources`: for each source, whether it is read over the network, the revision most of its
  evidence was read at (for a Git working tree, the commit of `HEAD`; `dirty` when a file
  differed from it), and `capturedAt`, the latest time any of its evidence was read. For a remote
  source that is when it was last fetched.
- `changes`: what `atlas status --changes` counts (changed, added, removed, not asked), worked
  out when the page is written, without the network; absent when it cannot be told.

The revision is worked out from the evidence, not asked of the source again: the page says what
the index was built from, and asking the source would say what it is now. The most frequent
revision is the one of the files; a commit that is itself a document has its own and is
outnumbered.

Under the bar the page says when the index was written and at which revision each source was read,
and that a remote source is as it was fetched then. When documents changed since, it says how many
in a band, with what brings it up to date: the server does it by itself (decision 2); a page that
is a file names `atlas index` and `atlas explore`. The file of `atlas export` holds the same, so a
file that is passed on says how old it is.

### 2. `atlas serve` brings itself up to date (flagged)

The server looks at its local sources (a directory, a Git working tree) every two seconds
(`--watch <duration>`, `--watch 0` to not look). Looking is listing: the path, the size, the tag
and the revision of each document, hashed into one fingerprint, with nothing read. When the
fingerprint changed and stayed the same for one more look, the changes are worked out as
`atlas status --changes` does; when a document did change, the server runs `atlas index` (an
update, ADR 0014) and builds the page again. A save that only touched the time of a file changes
the fingerprint and no document, and runs nothing. Changes that come one after the other are
taken together: nothing runs while the fingerprint still moves.

Amended after the fourth interviews (2026-11-30): at each look the server also sees whether the
index file is another than the one its page was built from (its size and the time it was
written, nothing read). An index written by `atlas index` run by hand is then read again and the
page built again, as after a run of its own: before, the documents that run indexed were no
longer changes, so the server ran nothing and served the old index until it was started again.

Polling was chosen over notifications of the file system. A notification needs a dependency
outside the standard library (ADR 0010) or code of each system, and a Git working tree changes in
`.git/` as much as in its files; listing is what a run does anyway and costs, on the large
synthetic project, what one `atlas status` costs.

The page learns of it through two requests, both with the key of the run, from its own origin and
host, as the three of ADR 0052 are:

- `GET /api/events`: lines of JSON that do not end while the page is open. First the state of the
  server, then each change of it: `{"type":"status","state":"watching"|"indexing"|"failed"|"off",
"changes"?: {...}, "code"?: "...", "at": "..."}`, and `{"type":"updated","generatedAt":"..."}`
  when a new page was built.
- `GET /api/data`: the data document of the page the server serves now.

On `updated` the page asks for the data document and draws itself again with it, on the page it
shows, in its language; the panel of questions and its threads stay as they were. While the server
indexes, the band says so; when the run failed, it says that the page is as it was and why, in
the words of the failure code. When the stream ends, the band says that the page no longer hears
of changes, and the page tries again after a while.

The request is a `fetch` of the one place the page asks from (`client/chat.ts`), not an
`EventSource`: an `EventSource` cannot send the key in a header, and a key in the address would be
written to the history of the browser.

The server now writes the index and the state next to it, as `atlas index` does, which it did
not before. That is the second flagged part: it runs what the person would run by hand, in the
directory they started it in, and nothing else.

### 3. A remote source is fetched again only when asked (flagged)

A run of the server asks no remote source (GitHub, Jira, Confluence, Drive) unless `--refresh
<duration>` is given, and `--refresh` is refused without `--allow-network`. With both, the server
runs `atlas index --allow-network` every so often (one minute at the least). A run started by a
local change does not ask a remote source: what the last run made of it stays, its evidence
`stale` (ADR 0016), and the page says the source is as fetched at `capturedAt`. A save of a file
does not make a request of a service.

If the explorer gets a mode in which nothing is asked of the network, the server asks no remote
source in it, `--refresh` or not.

### 4. Explanations are not written again by themselves

An explanation whose evidence changed is marked as before (ADR 0034), with `atlas summarize`
named; the server calls no model on a change of a source. A button to write explanations again
from the page, and an `--auto-summarize`, are left out: `summarize` asks a model many times for a
project, sends what its sources allowed (ADR 0029) and takes minutes, and the one asker of the
server answers one question at a time (ADR 0048). Both need a way to show and keep what was sent,
which is a decision of its own.

### 5. Without the server

`atlas hooks install` writes two hooks of Git, `post-merge` and `post-checkout`, into the
repository of the project, which run `atlas index` and `atlas explore` in the background when
`atlas` is on the path, so that `.atlas/explorer.html` follows the branch. It writes a hook only
where there is none or where the one there is its own (it begins with a line it recognises), and
says which it left alone. `docs/keeping-up-to-date.md` gives an example of a scheduled run in CI.

## Consequences

- A page served by `atlas serve` is as new as its local sources, a few seconds after a save,
  without being opened again.
- The page of a file says how old it is and what changed since, as far as the machine that wrote
  it could tell.
- The server answers five requests; `internal/archtest` still holds that it makes none.
- The recorded outputs of the command line change for the page (its size and hash) and for the
  help, which names `hooks`.
