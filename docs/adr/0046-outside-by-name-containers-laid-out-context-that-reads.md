---
id: adr-0046
date: 2026-11-28
---

# ADR 0046: A store of a system outside is outside, containers laid out to cross less, a context that reads

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It keeps
  the two drawings of ADR 0045 and changes where a part of the data may go, how the containers are
  laid out and how the context wraps.
- Date: 2026-11-28
- Builds on: ADR 0045, ADR 0044.

## Context

After ADR 0045 the coordinator checked the owner's wiki. The context had no maze and the layers of
the containers were in their order. Three things remained. The fixture now reproduces each of them,
with made-up names:

1. **A card company's store of card data was the system's data.** The owner's drawing puts, inside
   its Data Layer, a group named for a card company's API holding a box 「(the company) API（クレカ・
   個人情報保存）」. It was drawn among the data, inside the boundary, and the overview listed it
   among what the apps use. The fixture now has the same shape: a group Zカード API holding
   「Zカード API（クレカ・個人情報保存）」 and a cache of the company's tokens.
2. **The containers crossed about ten times.** On the owner's drawing the coordinator counted
   about ten crossings. Two long lines ran from the clients to storage, lines ran between the API,
   notifications and background work, and between the data and the systems outside. The fixture now
   adds those lines and two more services outside. Measured before this change: 11 crossings, and
   8 lines at one box.
3. **The context was too wide to read.** Its eight systems outside stood in one row, so the
   drawing was shrunk to the column and the names did not read at 100%. The fixture's context was
   1,022 px wide; a figure of the wiki has about 704 px.

## Decisions

1. **A store of a system outside is outside.** Some stores are drawn among the data but in a group
   named for a system outside, or named for one themselves. Such a store is placed with the systems
   outside. A system outside is known by the first word of a name among the systems outside
   (Zカード of Zカード 決済 API), unless that word names no one (API, App, Cloud…). A cache is the
   system's wherever it is drawn. What a part is now comes before whose it is, so a cache of a card
   company's tokens is a cache.
2. **The containers are laid out to cross less, as drawn.**
   - Each row stands in columns: two more than its boxes, seven at most.
   - The arrangement is searched for one where lines cross least and pass through boxes least
     (simulated annealing from a fixed seed, so the same drawing always comes out the same).
   - The search weighs exactly the lines that are drawn. These are straight lines whose ends on
     one side of a box are ordered by where their other ends stand.
   - Lines are bundled (線のまとめ方). The lines one box sends to boxes of one other row share a
     trunk that forks short of that row. The lines boxes of one row send to one box join short of
     their row. A line crossing a trunk crosses it once.
3. **The context wraps.** Below the system, four systems outside to a row. The next row stands
   under the gaps of the one above, so its lines pass between boxes. The context is then no wider
   than a figure, and its names read at 100%.
4. **What is checked.**
   - `packages/explorer/test/maze.test.ts` counts crossings as distinct points and lines at a box as
     distinct points where they meet it. These are what a reader sees once lines share a trunk.
   - It also counts lines that pass through a box.
   - Limits: the containers cross 4 times at most, meet a box at 7 points at most, and pass through
     1 box at most; the context does not cross and is 704 px wide at most.
   - The browser test checks that the context is drawn at its size at 1,360 px.
   - The rubric gains `notInside`: the card company's store, which must be outside the boundary and
     must not be among what the apps use.

## Measured

On the big-picture fixture (`docs/measurements/wiki.md`):

| What                                      | Before                                       | After                                                           |
| ----------------------------------------- | -------------------------------------------- | --------------------------------------------------------------- |
| The card company's store                  | inside, among the data (データ merged whole) | outside, with Zカード 決済 API: 決済・カードの外部サービス（2） |
| The cache of the card company's tokens    | —                                            | inside, キャッシュ（2）                                         |
| The containers: crossings, lines at a box | 11, 8                                        | 4, 5 points; 1 line through a box                               |
| The context: width, crossings             | 1,022 px, 0                                  | 704 px (drawn at its size), 0; 8 systems outside in two rows    |
| Laying out the containers                 | —                                            | about 0.6 s on the fixture, the same every time                 |

## Open to revisit

1. **A system outside is known by the first word of its name.** A vendor whose first word is
   generic, or a store whose group names the vendor otherwise, stays inside.
2. **Some crossings cannot be avoided.** Two apps each use both PostgreSQL and storage, and two
   clients each reach both the CDN and storage. However their rows are ordered, such lines cross.
   The limit of the test is what the layout reaches on the fixture, not zero.
3. **A context of more than seven systems outside below the system** has a third row, whose lines
   pass through the first; it is drawn by kind past eight (ADR 0045).
