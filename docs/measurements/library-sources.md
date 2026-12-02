# Library sources: what an update asks, against a full rebuild

What `atlas index --allow-network` asks of a Confluence space and of a Google Drive folder, as a
full rebuild and as an update, and whether the update writes what the rebuild writes (ADR 0018,
section 8). Measured against the local stand-ins of `internal/fakeapi` over made-up data; no real
service was asked.

```sh
go test ./internal/cli -run 'TestAnUpdateOfALibraryIsWhatAFullRebuildWrites|TestUpdatesOfALibraryOverGeneratedChanges' -v -count=1
```

## The small project (`TestAnUpdateOfALibraryIsWhatAFullRebuildWrites`)

A space of 4 pages and a drive folder with 1 folder in it and 3 files.

| Run                     | Requests of the wiki | Requests of the drive |
| ----------------------- | -------------------: | --------------------: |
| Full                    |                   18 |                     5 |
| Update, nothing changed |                   18 |                     3 |

The wiki: 1 for the space, 1 for the list of pages with their bodies, 4 for each page (labels,
attachments, comments, comments on passages). The drive: 1 for the folder, 1 list for each of the
two folders, and 1 export each for the document and the sheet; the PDF is not asked for. An update
with nothing changed lists the two folders again and asks for no file.

## Generated changes (`TestUpdatesOfALibraryOverGeneratedChanges`)

A space of 64 pages (some with a comment and a label, each linking another by its title) and a
drive of 130 entries (7 folders; 120 generated files of six kinds, of which five are read), then
24 changes drawn with a fixed seed: a page edited, moved or deleted, a comment added, a file
edited, renamed, moved or deleted, a folder renamed. After each change an update runs, then a full
rebuild, and the two are compared: the index and what was remembered, byte for byte.

Three runs, all equal:

| What                             | Wiki | Drive |
| -------------------------------- | ---: | ----: |
| Requests of the first full run   |  259 |   110 |
| Requests of the 24 updates       | 6032 |   281 |
| Requests of the 24 full rebuilds | 6032 |  2638 |

Every one of the 24 updates wrote the index and the memory the full rebuild wrote.

**Why these numbers.** A full run of the drive is 1 request for the folder, 7 lists (one for each
folder; 1,000 entries fit in one page), and 102 exports or downloads (100 of the generated files
are of a kind that is read, plus the decision record and the sheet of the fixture): 110. An update
with nothing changed is the 8 of the listing. The 24 updates made 281, that is 8 each plus 89 for
the files that changed or whose folder was renamed: a rename of a folder changes the header of
every file in it, so every one of those is asked for again (about 24 files). The drive updates
asked for 10.7% of what the rebuilds asked for; what is left is the listing, which cannot be
skipped, since it is how a move, a deletion or a rename is seen.

The wiki is asked for everything in every run, 259 requests: 1 for the space, 2 lists of pages (50
to a list) and 4 × 64. The version of a page does not change with its labels, attachments or
comments, so nothing the API gives says those did not change (ADR 0018, Open to revisit 3). The
pipeline still does not extract again what hashes as it did.

**What the time does not say.** In process, against stand-ins on this machine, the 24 updates
took about 1.1 s and the 24 rebuilds about 1.3 s (three runs: 1.20/1.42, 1.05/1.25, 1.12/1.34 s).
Without the latency of a network, that is the cost of reading, linking and writing the index,
which an update shares with a rebuild. Against a real service, where each request waits on the
network, the requests are expected to be most of the cost; how much faster an update of a drive
is then was not measured.
