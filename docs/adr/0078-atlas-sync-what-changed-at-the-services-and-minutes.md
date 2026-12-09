---
id: adr-0078
date: 2026-11-29
---

# ADR 0078: `atlas sync`, what changed at the services since, and the minutes of meetings

- Status: proposed. The owner decided the direction: the remote sources (Confluence, the minutes
  kept as documents in Google Drive, GitHub, Jira) are taken in on a schedule, the schedule is the
  user's (cron, cmux, an automation of Orca, CI), and Context Atlas gives one command for it,
  `atlas sync`. Three parts are flagged for the owner: what a source that no longer lists a
  document does to its records (decision 4), that minutes give decision records (decision 6),
  and the second place a token may come from, the keychain of the system (decision 8).
- Date: 2026-11-29
- Builds on: ADR 0013 (tracker sources), ADR 0014 (an update writes what a full rebuild writes),
  ADR 0016 (a source that cannot be read), ADR 0018 (library sources), ADR 0034 (explanations
  that still stand), ADR 0057 (conflicts tied to settings), ADR 0073 (an explorer that stays up
  to date).

## Context

A run of `atlas index --allow-network` lists every remote source whole. A Drive folder costs a
request per folder, a Confluence page four (labels, attachments, comments, comments on passages),
a pull request one for its commits; the text of a document that is tagged as it was is not
downloaded again (ADR 0014), but every list is asked again. For a source of a few thousand pages
that is minutes of requests every time, and the rate limits of the services make it worse. Each
service can say what changed since a time or a mark: the changes of Drive by a page token,
`lastmodified` in CQL, `updated` in JQL, `since` of GitHub.

The minutes of the owner's meetings are documents in Drive. What a meeting decided is the newest
word on a setting and often contradicts an older decision record; nothing read it as a decision.

## Decisions

### 1. One command: `atlas sync`

`atlas sync --allow-network [--full] [--summarize --provider …] [--json]` does in one run what a
person would run by hand, in this order:

1. asks each remote source what changed since its last listing (decision 2) and lists the local
   sources as `atlas index` does;
2. indexes what changed (an update, ADR 0014);
3. with `--summarize` only, asks a model again for the explanations whose evidence changed, and
   for no other (`atlas summarize --stale`, ADR 0034); without it, says how many are stale and
   which command writes them;
4. writes the explorer page (`.atlas/explorer.html`), as `atlas explore` does.

It is refused without `--allow-network` and when `ATLAS_OFFLINE=1` (the machine's word that
nothing leaves it). It takes a lock (`.atlas/sync.lock`, holding the process and the time): a
second run while one holds it ends with the code `sync_running` and touches nothing; a lock whose
process is gone is taken over. A source that cannot be read ends the run as `atlas index` does,
and the index, what was remembered and the page stay as they were (ADR 0016).

It prints a few lines, and with `--json` the same as one object: the documents taken in (added,
changed, gone, by source), the records that changed (added, changed, removed), the conflicts that
are new, the explanations that are stale or were written again, the sources that failed and why,
and whether the page was written. The exit code is 0 when the run did everything, 1 when it
failed, 2 for a wrong command line. There is nothing for "partly": a run that could not read a
source wrote nothing.

`atlas serve --refresh` runs this every so often instead of `atlas index --allow-network`, so a
served page and a scheduled run take in the same way, and the lock keeps the two from running at
once. The server never passes `--summarize` (ADR 0073, decision 4).

`docs/keeping-up-to-date.md` gives the command for cron, cmux, an automation of Orca and CI.

### 2. What changed since: a mark per source, kept in `.atlas`

Every remote adapter can list in two ways. Asked for everything, it lists as before and says where
its listing ended: a **mark** it is given next time. Given a mark and what it listed then, it asks
the service only for what changed since the mark, lists that afresh, and lists the rest as it was
(`core.Listing`): the same items, with the same revisions and tags, without a request. The
pipeline then reads nothing it remembers (ADR 0014), so a run of `sync` in which nothing changed
asks each service a request or two and reads no document.

- **Drive**: the mark is a page token of the changes API (`changes/startPageToken`, asked before
  a listing; `newStartPageToken` after the changes are read), for the shared drive the folder lies
  in when it lies in one. A changed file whose folder is one of the source's is listed again, its
  text asked for only when its tag changed. A file that was removed, trashed, moved out of the
  folder, or that the account may no longer see is gone (decision 4). A change of a folder (one
  renamed, moved, created or removed beneath the source) is listed whole: what a folder is called
  is written into every document in it.
- **Confluence**: the mark is the time the listing began, as the site's clock gave it (the `Date`
  of its first answer). The pages of the space are listed as before, which is a request per 250
  pages with their bodies; the four requests of each page are made only for a page that is new,
  whose version changed, whose parent changed version, or that a search in CQL
  (`lastmodified >= …`, of pages, comments and attachments) names as changed since the mark. A
  page that is not listed any more is gone. CQL is read in the timezone of the account, which a
  token does not say, so the mark is taken a day earlier: the search finds a little more, and
  what it finds that did not change is read and found the same.
- **Jira**: the mark is the time the listing began; the search adds `updated >= …` (a day
  earlier, as for CQL). A changed issue is listed again with its comments.
- **GitHub**: the mark is the time the listing began; issues and pull requests are asked with
  `since` (which is exact, in UTC), and so are the comments of conversations and of lines. A pull
  request that changed has its commits asked again. A merged pull request's commits do not change.
  Releases are not read: the adapter reads none today, and a release is another kind of record, a
  decision of its own. The commits of the default branch are what the `git` source reads.

What a listing that ended with a mark listed (the path, the revision, the media type, the size and
the tag of each item, and the places it could not list) is kept with the mark in
`.atlas/atlas-sync.json`, never in the index and never in the configuration. Like the state of
ADR 0014, the mark and the listing count only for the index they were written with (its hash); a
run of `atlas index` makes them useless and the next `sync` lists everything. They hold no text
of a document, only what a listing gives.

A document that is listed with its text in hand is now tagged by the hash of that text, in every
remote adapter: a document listed as it was then is read by nothing.

### 3. The whole is listed again once a week

Asking for changes misses what a service does not report as one: a document deleted on GitHub, a
label of a Confluence page, a permission taken away. So `sync` lists a source whole when its last
whole listing is older than `sync.reconcileDays` of the configuration (7 by default), when it has
no mark, and with `--full`. `--full` also works every document through again (`atlas index
--full`).

### 4. A document a source no longer lists is kept, inaccessible (flagged)

A service answers the same for a document that was deleted and for one the account may not see
any more. When a run of `sync` that could read its source finds a document the last run knew and
the source does not list now, the document is kept as the last run made it, its evidence marked
`inaccessible` (as for a document that cannot be read, ADR 0016), and `sync` counts it as gone.
`atlas sync --full` lists without it, and then it is gone from the index. `atlas index` removes it
at once, as before.

### 5. How fresh each source is

The sync state keeps, for each remote source, when it was last read to the end (`fetchedAt`),
written by `sync` and by `atlas index --allow-network`. `atlas status` and `atlas doctor` say it
for each remote source, and say that a source is out of date when it is older than
`sync.staleDays` (7 by default). The explorer's `freshness` gets `fetchedAt` and `stale` for each
remote source, and the band under the bar says which are out of date (`docs/explorer-contract.md`).

### 6. Minutes of meetings (flagged)

A source with `"kind": "minutes"` holds minutes: each document is the record of a meeting
(`internal/domaindocs/minutes.go`, a domain of its own used only for such sources).

- Its date is the first date of its title, else the first of its first ten lines
  (`日時: 2026/11/20`, `Date: 2026-11-20`, `2026年11月20日`), else when it was last changed. For
  the last, a Drive source of minutes writes `Modified:` into the header of each document: an
  extractor reads only the text of an item. A date taken from when it was changed is an inference.
- A section whose heading names what was decided (`決定`, `決定事項`, `決まったこと`, `合意`,
  `Decisions`, `Decided`, `Agreed`), proposed (`提案`, `Proposals`), or left to do (`TODO`, `宿題`,
  `アクション`, `Action items`, `Next steps`) gives one record for each item of its list, or one for
  the section when it has no list. A decided item is a `decision` (confirmed: the minutes say it was
  decided), a proposed one a `decision` with the status `proposal`, and an item left to do an
  `issue`. Each cites its own line, is named with the date and the title of the meeting
  (`2026-11-20 Weekly platform meeting: …`), and has a claim of the date that cites the line that
  says it. The meeting itself is the document a library source already records; no type is added.
- No reason is written that the minutes do not state: a decision gets an `unknown` claim of why,
  unless its own item says why (`because`, `due to`, `ため`, `ので`), and then the claim quotes the
  item. Who was there and who an item is for (`（担当: …）`, `(owner: …)`, `@name`) are not
  recorded. A model proposes nothing unless the source opts in (`agentExtraction`, off by
  default), as for any source.
- A decision of a meeting is a decision as ADR 0057 reads one: when it names a setting and states
  another value than the one it is set to, a claim with the status `conflict` says so, with the
  date in its name. When another decision (a decision record, or the minutes of an earlier
  meeting) decided the same setting with another value, a second claim (`conflict`) cites both.
  Which is right is not decided.

### 7. Nothing else asks the network

`sync` reads only what `atlas index --allow-network` reads. The model is asked only with
`--summarize`, through the provider the command line or the environment names (ADR 0048).

### 8. Credentials: the environment, else the keychain (flagged)

A token is read from the environment, as before; when the variable is not set, from the keychain
of the system under the name of the variable: `security find-generic-password -s <VARIABLE> -w`
on macOS, `secret-tool lookup service <VARIABLE>` elsewhere, each run with fixed arguments and no
shell, by a command that was given `--allow-network`. Nothing of it is written to the index, the
configuration or the sync state. A token should be one that may only read (`docs/security.md`).

## Consequences

- A scheduled `atlas sync` costs a request or two per source when nothing changed, and a few per
  changed document.
- A document a source stops listing stays inaccessible until `atlas sync --full`.
- The documents of the remote adapters are tagged, so `atlas index` reads fewer of them on an
  update; the recorded outputs that count what was read change.
- Not decided: who decides between minutes and a decision record that disagree; a reminder
  outside the command line when a source is out of date.
