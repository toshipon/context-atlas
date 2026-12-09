---
id: adr-0042
date: 2026-11-28
---

# ADR 0042: Parts named by what they are, only what people use is a user, each layer written by a model

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  replaces how ADR 0040 names a box that stands for several and how ADR 0041 tells a user, and it
  makes what the wiki says of each layer a page a model writes.
- Date: 2026-11-28
- Builds on: ADR 0041 (users apart, arrows that say), ADR 0040 (what a reader is shown), ADR 0039.

## Context

After ADR 0041 the coordinator rebuilt the owner's wiki and システムの構成 went back:

- 利用者の要求は Akamai CDN/WAF を通ってアプリに届きます。外部の external（9）、external（21）ともつながります。
- 利用者：API Services（2）があります。external（21）、クライアント から Load Balance / Admin、Request SAS URL を受けます。
- 外部システム：external（21）があります。… から Origin Route / Origin Fetch If Not Cached、SQL Query / Cache を受けます。

1. A box that stood for a whole layer was named by the group of the drawing, which the document
   named only by an identifier (`subgraph external`): external（21）.
2. A service of the server (API Services) was a user: its group or its words said user.
3. The sentences of a layer strung the words of the arrows together, in English.

It had passed on the fixture, whose drawing named its groups in Japanese, wrote its arrows in
Japanese and drew no service among the clients. The fixture now draws the shape that broke: groups
named only by an English word (clients, edge, apps, data, external…), arrows in English (Origin
Route / Origin Fetch If Not Cached, Load Balance / Admin, SQL Query / Cache…), and User API drawn
among the clients. `ground-truth/wiki.json` says by hand what each box is.

## Decisions

1. **A box of several is named by what they are.** In the stores, the systems outside and
   messaging, boxes of one kind are one box named by the kind, in the words of the page (ストレージ,
   決済・カードの外部サービス, プッシュ通知, 分析基盤, データベース, キャッシュ, キュー), by a table of
   words of their labels (`kinds` in `internal/wiki/architecture.go`). A group a document names
   inside a layer keeps that name; a name the boxes share or one under their labels may still name
   them, in those layers only. A layer is grouped whole only under the name of its role. Boxes no
   name and no kind says are not grouped; the apps are never grouped by a name under their labels
   (Container Apps). A group of the drawing named only by an identifier (lower case, no space) has
   no title: the page names its layer.
2. **Only what people use is a user.** A box is a user when its words say a person, a screen, an app
   on a phone or a browser and its label says no service of the server (API, Service, Server,
   Backend, Batch, Function, Gateway, Queue, Database, Worker, Job). A box with such a label drawn
   among the users is an app.
3. **Each layer is written by a model.** `atlas summarize` asks one more page of the wiki,
   `wiki-section` `layers`: the layers of the drawing with their parts (a part of several by its
   kind) and what each receives from and sends to, and the excerpts of the architecture; one section
   for each layer, two or three sentences in the language asked, in its own words, never the words
   of the arrows strung together. Every sentence passes the check every explanation passes. The
   overview and the page of the architecture show it under each layer. When no model wrote it, the
   fixed form names each layer's parts, where from and where to, and no word of an arrow. The fake
   writes it from the lines of its excerpts that name a part of each layer.
4. **What a reader sees of a box.** A name too long for a box is drawn on two lines; the small
   drawing of the overview names no word of an arrow, even in its titles.
5. **The rubric** checks that what the overview and the page of the architecture say of the layers
   holds no name of a group with a count in Latin letters (external（21）) and none of the words of
   the arrows of the drawing (those of two words or more), that no box among the users is named
   for a service of the server, and that a box of several is named by its kind. Without a model,
   a unit test checks the same of the fixed form.

## Measured

On the big-picture fixture, summarized with the fake, in a browser (`docs/measurements/wiki.md`):

| Check                                                               | ADR 0041 on this fixture             | This ADR                                           |
| ------------------------------------------------------------------- | ------------------------------------ | -------------------------------------------------- |
| Boxes a reader is shown, of the truth                               | 11 of 18 (external, Container Apps…) | 18 of 18; 18 of 18 arrows; 15 main boxes           |
| A box named by an identifier with a count                           | external（…）                        | 0                                                  |
| Services of the server among the users                              | User API                             | 0 (users: 個人投資家のアプリ, 運営画面)            |
| Words of the arrows in what the layers say (overview, architecture) | strung together (fixed form)         | 0 of 9 labels of two words or more                 |
| What each layer says                                                | a fixed form                         | written by the model (the fake), a section a layer |

The drawing as drawn holds 29 of 29 boxes and 23 of 23 arrows; the first screen of the overview
answers 4 of 4 questions (765 characters).

## Open to revisit

1. **Kinds and services of the server are lists of words.** A part named for a product alone
   (Akamai, a name of the service) is of no kind and is not grouped; a client named for a server
   word (Admin API Console) is taken for an app.
2. **The fake's layers are lines of the documents** that name a part of a layer; a model is asked
   for two or three sentences of its own. Whether a model follows it is for a run on the owner's
   project.
3. **The words of an arrow find no free place in a crowded drawing.** Where every place along the
   line is taken, they are drawn at its middle, over what lies there (on the fixture, over the
   box of Service Bus).
