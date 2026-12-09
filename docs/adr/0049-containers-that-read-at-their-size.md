---
id: adr-0049
date: 2026-11-28
---

# ADR 0049: Containers drawn at their size, lines kept short, words kept clear

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It keeps
  the containers of ADR 0045–0047 and changes their width, where a system outside a client reaches
  stands, how the arrangement is searched, and how far words keep from each other.
- Date: 2026-11-28
- Builds on: ADR 0047, ADR 0046, ADR 0045.

## Context

After ADR 0047 the coordinator checked the owner's wiki. The context was good. The containers were
not:

1. **They were shrunk.** Seven systems outside stood in one row, and the drawing was wider than a
   figure, so at 1,360 px its names and words did not read.
2. **Long diagonal lines crossed the drawing.** They ran from the clients to storage (GET Image,
   Origin Fetch), from the API to the systems outside (two Webhooks), and from the notifications to
   one outside (Android Push).
3. **Words above the data still looked overlapped.** 「SQL Query」「Cache」「Upload Image」 were
   clear by 2 px on the fixture, which reads as touching once the drawing is shrunk.

The fixture now has the owner's lines and words, with made-up names: GET Image and Origin Fetch to
storage, Upload Image, a Backup from PostgreSQL to storage, a second Webhook into the API from an app
store, and Android Push. Measured before this change: 1,280 px wide, 9 crossings, and 2 lines with no
room for their words.

## Decisions

1. **The containers are no wider than a figure.**
   - At most 704 px: six columns of boxes 108 px wide, with no column for the names of the layers.
     Each layer's name is a small caption over its band.
   - A row of more boxes than columns goes on to further lines, and its boxes may move between them.
   - A name of a box is drawn a size smaller on one line before it is broken into two.
2. **A system outside that a client reaches stands beside that client**, though the system reaches
   it too (an app store the client pays through, which tells the API by Webhook). Its line to the
   client is then short, and its line to the system crosses less.
3. **The search weighs length as well as crossings**, each line by how far it goes across. It runs
   from six starts of a short annealing each, rather than two long ones: on this drawing that gives
   a steadier result for the same time (about 1 s on the fixture, the same every time). Lines of a
   trunk fork 36 px short of their row (18 before), leaving room for their words.
4. **Words keep 6 px from other words, from boxes, from the captions and from the name of the
   boundary.** They are tried along their line, beside it, and a little above and below it; a line
   within a row is tried over and under the row. On the fixture every line finds a place.
5. **Checked.**
   - `packages/explorer/test/maze.test.ts` holds the containers to the width a figure has.
   - It counts words within 4 px of other words or of a box as overlapping.
   - It brings the limit of crossings back to 4.
   - The browser test checks that the containers are drawn at their size at 1,360 px, as the
     context is.

## Measured

On the big-picture fixture (`docs/measurements/wiki.md`):

| What                                   | Before       | After                     |
| -------------------------------------- | ------------ | ------------------------- |
| Width of the containers                | 1,280 px     | 704 px, drawn at its size |
| Crossings, lines through a box         | 9, 1         | 4, 1                      |
| Lines with no room for their words     | 2            | 0                         |
| Words within 4 px of words or of boxes | not measured | 0                         |

## Open to revisit

1. **The arrangement still varies with small changes** of the geometry; the limit of the test is
   what it reaches on the fixture.
2. **Boxes 108 px wide** draw some names at 11 px. A drawing of more parts than the fixture's would
   need a second line in more rows.
