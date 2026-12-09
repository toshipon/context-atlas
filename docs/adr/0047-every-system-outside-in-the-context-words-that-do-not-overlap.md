---
id: adr-0047
date: 2026-11-28
---

# ADR 0047: Every system outside in the context, words that do not overlap, no layer merged whole

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It keeps
  the drawings of ADR 0045 and 0046 and changes when the context groups the systems outside, where
  they stand, where the words of a line go, and how a drawing of many parts is grouped.
- Date: 2026-11-28
- Builds on: ADR 0046, ADR 0045, ADR 0042, ADR 0040.

## Context

After ADR 0046 the coordinator checked the owner's wiki. Two things remained.

1. **The context grouped the systems outside into one box.** On the owner's project the card
   company's store had joined the systems outside, which made ten of them. Past eight, the context
   took the drawing a reader is shown, and that drawing had merged the whole layer: one box,
   外部システム (10), and one line. A context exists to show each system outside.
2. **The words of lines overlapped.** Above the data row of the containers, 「Backup」「Upload
   Image」「Cache」「SQL Query」 lay over one another. Where no free place was found for the words,
   the drawing put them at the middle of the line anyway.

The fixture now has ten systems outside, as the owner's has, by drawing two more services outside
reached from the API (Sentry, ZipLookup). Before this change it drew 1 box 外部システム and 3 lines in
the context; in the containers it drew 外部システム (10), and 3 lines had words over others.

## Decisions

1. **The context shows each system outside, up to 16.** Past 16 it shows them by kind. Up to four
   stand in a row below the system. More stand in a column on each side of the system, joined to it
   by lines across. Those lines cannot cross, and the drawing stays no wider than a figure (692 px on
   the fixture). Every line has its words, over the line, in the middle of the gap.
2. **No layer is merged whole.** A box of 外部システム (10) or データ (14) says nothing of what it
   holds. A drawing past 15 boxes groups by the groups a document names and by kind, and then shows
   what remains; the fixture's containers show 17. On the explorer's first page, the small drawing
   of the system leaves the systems outside to the context of the wiki.
3. **The words of a line go only where nothing else is.** They are tried at points along the
   line's own stretch, and just beside it. They never lie over other words or over a box; where
   there is no such place they are left to the line's title and to the list of connections. The
   rows of the containers stand farther apart (64 px between rows, 48 before), so on the fixture
   every line has a place for its words.
4. **Checked.** `packages/explorer/test/maze.test.ts` counts words over words or over a box, and
   lines without words. The context and the containers have neither; the context has each system
   outside up to 16. The limit of crossings of the containers is 6. The fixture's drawing now has two
   more lines from the busiest box; a search four times as long reaches 4, but takes 2.3 s to draw.

## Measured

On the big-picture fixture (`docs/measurements/wiki.md`):

| What                            | Before                      | After                                                                                    |
| ------------------------------- | --------------------------- | ---------------------------------------------------------------------------------------- |
| The context                     | 1 box 外部システム, 3 lines | 10 systems outside one by one, 12 lines, 0 crossings                                     |
| The containers' systems outside | 外部システム (10)           | アプリストア（2）, 決済・カードの外部サービス（2）, プッシュ通知（4）, Sentry, ZipLookup |
| Words over words or over a box  | 3 lines' words              | 0, in both drawings; every line with its words                                           |

## Open to revisit

1. **Past sixteen systems outside** the context groups them by kind; past eight beside the system,
   a column grows tall.
2. **The search of the containers** reaches 6 crossings in about 0.6 s on the fixture, and 4 in 2.3
   s. A faster search, or one that runs once and is kept, would draw fewer.
