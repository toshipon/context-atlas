---
id: adr-0045
date: 2026-11-28
---

# ADR 0045: The system drawn as C4, a context and its containers

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  replaces the drawing of ADR 0039–0044 on the overview and on the page of the architecture with
  the two first levels of the C4 model; how a part's layer is decided (ADR 0044) is kept.
- Date: 2026-11-28
- Builds on: ADR 0044, ADR 0043, ADR 0040, ADR 0039.

## Context

After ADR 0044 every part of the owner's drawing was in its layer, and the drawing was still
unreadable. The owner: 「構成図が線が迷路みたいでやばい。C4 の考え方を取り入れたらいいのでは」. What the
coordinator saw on the owner's project, reproduced in the big-picture fixture with made-up names:

1. The layers were drawn in the order the document's groups came: users, the CDN, the systems
   outside, analytics, DevOps, then the gateway, the apps, messaging, data, monitoring. Every arrow of
   a request crossed the systems outside on its way down.
2. A box of several of the data said under its label the names of the groups it was drawn in (a
   group named for an API outside, Data Layer, a storage account with the name of its resource),
   not the parts; a cache in the group named for the API read as that API.
3. The overview's small drawing left out monitoring and security but kept analytics and DevOps.
4. One drawing tried to say both who uses the system and what it connects to, and how a request
   goes through it, with every arrow the document drew: lines ran across rows, over boxes and over
   each other.

The C4 model draws a system at levels, each answering one question with few boxes: a context (who
uses the system and what it connects to) and the containers inside it (how a request goes
through).

## Decisions

1. **The overview draws the system context (C4 level 1).** One box for the system, across the
   width. Above it, those who use it (the users of the drawing); below it, the systems outside,
   one box for each part the document draws (by kind when more than eight). One line for each of
   them, to or from the system, with the words of the first arrow the document draws between it
   and a part of the system, cut to two words, or what such an arrow carries. A system outside that
   only those who use the system reach (an app store a client pays through) is drawn beside the one
   who reaches it, joined by its own line: no line is drawn that the document does not draw, and a
   line to the system it does not draw is not invented. The lines are vertical or between
   neighbours, so none crosses another.
2. **The page of the architecture draws the containers (C4 level 2).** Inside a frame for the
   boundary of the system, the way of a request from the top: the way in (CDN), the gateway, the
   apps, messaging, the stores of data, each a row. Above the frame those who use the system,
   below it the systems outside (those only users reach beside them, as above). One line for each
   pair of boxes the drawing joins, either way, with an arrowhead at each end it goes to, and the
   words of its first arrow cut to two words. The rows are always in this order, never in the order
   of the document's groups.
3. **What runs the system is apart.** Support (monitoring, secrets, identity) and the layers that
   say no role (analytics, DevOps) are the parts of operations: they are not on the way of a request
   and are not drawn in either drawing. The page of the architecture lists them under 運用, by their
   layer, the parts by name. The overview says where they are. The budget of boxes (15) counts the
   boxes of the way of a request and outside only.
4. **A box of several says what it holds.** Under its label, a box that stands for several names
   the parts of the drawing it stands for (three, then …), never a group they are drawn in. The data
   and the systems outside are grouped by kind (ストレージ, データベース, キャッシュ…), never by the name
   of a group of the document; a group a document names may still group the apps, the way in and
   messaging. A container registry is not a container of storage.
5. **The drawing as the document draws it** stays one click away, whole, operations included.
6. **No maze, checked.** A test draws both drawings of every fixture and counts where lines
   cross and how many lines meet a box: the context has no crossing and at most twelve boxes; the
   containers stay under the limits `packages/explorer/test/maze.test.ts` names. The browser test
   measures the same on the page.

## Measured

The big-picture fixture's drawing now has the shape of the owner's, with made-up names: analytics
and DevOps groups between the CDN and the network, nine parts of monitoring and security, a cache
and a table in a group named for an API outside. `packages/explorer/test/maze.test.ts` on the data
documents of five fixtures, before and after (lines that meet at a box do not cross there):

| Drawing                             | Before                                                    | After                                                                                          |
| ----------------------------------- | --------------------------------------------------------- | ---------------------------------------------------------------------------------------------- |
| Overview, big picture               | the containers: 15 boxes, 11 crossings, 10 lines at most  | the context: 8 boxes, 0 crossings                                                              |
| Architecture, big picture           | 24 boxes, 11 crossings, 10 lines at a box, support drawn  | 15 boxes, 3 crossings, 6 lines at a box, operations apart                                      |
| The four fixtures of records alone  | 0 crossings                                               | 0 crossings; no context (nobody uses them, nothing outside), the overview draws the containers |
| Layers of the big picture, in order | users, external, Analytics, DevOps, edge, gateway…        | users, edge, gateway, apps, messaging, data, external                                          |
| The box of the data                 | データ (14): Container Registry, PostgreSQL, Yペイ API, … | PostgreSQL, Redis, ストレージ (11): yp-requests, app-assets コンテナ, …                        |

The limits of the test: a context has no crossing and twelve boxes at most; containers four crossings
and seven lines at a box at most. The browser test measures the context as drawn the same way (7
lines, 0 crossings).

To keep the containers so, the explorer stands the boxes of each row in the columns (one more than
the longest row) and the order that cost least, a crossing 10, a line through a box 15, the length of
the lines a little, from the order of what they connect to above and from eight shuffles, the same
every time; the lines are straight.

## What is not decided here

The level 3 (the components inside a container) is not drawn: the documents rarely draw it, and
the pages of the features and the flows say it in words.
