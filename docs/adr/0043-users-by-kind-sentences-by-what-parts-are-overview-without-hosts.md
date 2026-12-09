---
id: adr-0043
date: 2026-11-28
---

# ADR 0043: Users by what they are, sentences by what the parts are, the overview without hosts

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  extends ADR 0042's rule of who is a user to every part the documents draw among their clients,
  and it changes how the overview names parts and what it keeps of what a model wrote of the
  layers.
- Date: 2026-11-28
- Builds on: ADR 0042 (parts named by what they are, layers written by a model), ADR 0041, ADR 0040.

## Context

After ADR 0042 the coordinator rebuilt the owner's wiki. The prose of the layers read well, but:

1. The users layer of the drawing held services outside: a payment sheet, an app store, two push
   services. A second users layer held two containers of storage. The document drew all of them in
   its group of clients (Internet). Only the clients people use are users.
2. The first sentence said 「外部の 外部システム（5）、外部システム（21）ともつながります」: the
   names of boxes with how many they stand for, put into a sentence.
3. What the layers said was full of host names and addresses, too fine for an overview.

The fixture passed, because its group of clients held only clients and User API. It now draws the
shape that broke, with made-up names: Apple Pay, Google Play, Firebase Cloud Messaging and Apple
Push Notification, the containers app-assets and $web among the clients, and a line of the design
that gives the hosts of the CDN's origins and the address traffic leaves from (one of the
documentation range, 203.0.113.0/24).

## Decisions

1. **A part's kind decides its layer, whatever group the document draws it in.** Among the users
   (or in a group split into users and systems outside), a box that is not a user goes to the apps
   when its label names a service of the server, to the data when it is storage, a database or a
   cache, to messaging when it is a queue, and otherwise to the systems outside. The table of kinds
   learns payment sheets (Apple Pay, Google Pay), app stores (`store`: App Store, Google Play), push
   services by name (Firebase, Cloud Messaging), and containers of storage (a label that names a
   container and no Container Apps or person). A layer left empty is not drawn.
2. **Parts outside carry their kind.** A box among the systems outside that stands by its own name
   has `kinds`, the kind it is; a box grouped from a whole layer has `kinds`, the kinds of what it
   holds.
3. **A sentence names what the parts are, never how many.** A box of several is named by its kind
   and a layer grouped whole by the kinds it holds, with no count; a part outside is named by its
   kind. The systems outside are listed whole, the last after 「や」: 「決済・カードの外部サービス、
   アプリストア、プッシュ通知や分析基盤ともつながります」. The drawing still names a box of several
   with its count.
4. **The overview keeps roles and flows.** Of what a model wrote of each layer, the overview shows
   two sentences at most and none that names a host, an address or a link; nor does the short
   detail a box is named with in a sentence. The page of the architecture shows every sentence.
5. **The page of the data is written from prose first.** Its excerpts are the sections about data
   before the parts of the stores and the systems outside: the six parts more of the drawing,
   whose evidence is lines of the diagram, had filled them and left the page 1 sentence of 5.
6. **The rubric** (`ground-truth/overview-rubric.json`) gains `notUsers`, the parts the documents
   draw among their clients that people do not use (none is in a box of users, nor among what a box
   of users stands for), and `overviewDetails`, the hosts and the address the documents give (none
   is in the overview's section on how the system is built; the page of the architecture holds
   them). The browser test also checks that no name with a count is in that section and that the
   route sentence names the kinds outside.

## Measured

On the big-picture fixture, summarized with the fake, in a browser (`docs/measurements/wiki.md`):

| Check                                       | ADR 0042 on this fixture                   | This ADR                                                         |
| ------------------------------------------- | ------------------------------------------ | ---------------------------------------------------------------- |
| Users of the drawing                        | services outside and containers among them | 個人投資家のアプリ, 運営画面; none of the 7 `notUsers`           |
| The drawing as drawn, of the truth          | the 6 outside and storage among the users  | 34 of 34 boxes, 28 of 28 arrows                                  |
| The drawing a reader is shown, of the truth | whole layers (kind:layer:data, …:external) | 18 of 18 boxes, 20 of 20 arrows; 15 main boxes                   |
| The systems outside in the route sentence   | 外部システム（n）                          | 決済・カードの外部サービス、アプリストア、プッシュ通知や分析基盤 |
| Hosts and addresses on the overview         | in the sentences of the layers             | 0 of 3 (the page of the architecture holds them)                 |

The first screen of the overview answers 4 of 4 questions (751 characters).

## Open to revisit

1. **Kinds are lists of words.** A service outside named for a product the table does not know
   stays outside but is named by its label in a sentence.
2. **Two sentences a layer is a count, not a judgement** of which sentences say a role. A model is
   asked for two or three; whether the first two say the role is for a run on the owner's project.
