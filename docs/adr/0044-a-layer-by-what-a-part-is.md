---
id: adr-0044
date: 2026-11-28
---

# ADR 0044: A part's layer by what it is, not by the group it is drawn in

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  replaces how ADR 0041, 0042 and 0043 put the parts of a drawing in its layers, and it adds a type
  of record to the guide domain.
- Date: 2026-11-28
- Builds on: ADR 0043, ADR 0042, ADR 0041, ADR 0039.

## Context

After ADR 0043 the owner's drawing still went wrong, though the fixture passed. The owner's drawing
is one flowchart:

- a top group Internet holds the clients (iOS, Android, Web) and five services outside (two app
  stores' in-app purchases, a payment API, two push services), each labelled with its role under a
  line break (「<name><br/>アプリ内課金」, 「<name><br/>Androidプッシュ通知」);
- a top group Virtual Network（…リージョン） holds nested groups: Application Gateway Subnet;
  Container Apps Environment with API Services and Background Services inside; Data Layer with a
  migration job and, inside, Storage Account (…) of containers drawn as cylinders, two of them for
  the CDN; Notification Layer; Security/Management;
- the CDN has arrows to two of those containers, their origin.

What went wrong: the five services were users; two containers were a second layer of users; the
section of who uses the service listed them; Migration Job was data; Logic Apps and the notification
service were in a second layer of systems outside.

Why: a layer was the top group. A top group that names no role (Internet, but also Virtual Network)
was split into users and systems outside by the words of each box, and the words of a role
(アプリ内課金 says アプリ, Androidプッシュ通知 says android) made a service outside a user. Every
part of the network was then a user or outside. The nested groups were not read for a role, the
shape of a box was not kept, and 外部の分析基盤 was support because 基盤 was tried before 外部.

## Decisions

1. **A part's layer is what it is.** In order: its own words and its shape (a job, a batch or a
   migration is an app; a box drawn as a cylinder, storage, a database or a cache is data; a queue is
   messaging); then the innermost group around it that says a role (Data Layer, Storage Account, API
   Services, Notification Layer, Application Gateway Subnet, Security/Management); then, in a group
   that is the system itself (a virtual network, a subnet, a region, a resource group) or in no
   group, the words of a way in (a CDN, a gateway); the rest of a group of the system is an app,
   never a user nor a system outside. A part of a group that says it is outside the system, or that
   it supports the rest, stays there. Only what nothing places, in a group that says neither
   (Internet), is split between users and systems outside, as before. No arrow decides a layer.
2. **The words of a role do not make a user.** A box is a user when its label says a person or a
   client and it is no store, push service, analytics, store of data or queue, or when what it says
   under the label says one and nothing says what else it is. A cylinder is never a user. A service
   outside named with a server word (a payment API) stays outside; only a part of no kind is an app
   by such a word.
3. **One layer a role.** The boxes of a role are drawn in one layer, the first the drawing has.
4. **A cylinder is kept.** The guide domain records a box drawn `[( … )]` as `guide:diagram_store`,
   otherwise as `guide:diagram_node`.
5. **Words.** In-app purchases (アプリ内課金, in-app purchase) are of an app store, tried before
   payment; 外部 is tried before the words of support; support learns security, apps learn
   notification (通知).
6. **A model is told what a group's box stands for.** A box named by the group it stands for is
   given to a model as 「API Services (User API, api)」, so that what a layer does can be said of
   the parts a document names; a box of one kind stays 「storage (10)」.
7. **The rubric** (`ground-truth/overview-rubric.json`): `notUsers` is the five services, the two
   containers and User API (none in a box of users, nor in 使う人); `notOutside` (Logic Apps,
   Notification Hubs, Service Bus) are never systems outside; `notData` (Migration Job) is never
   data; each role is one layer. The browser checks a line of English as four Latin words in a row,
   so that a list of names a source gives, by commas, is not one.

## Measured

On the big-picture fixture, whose drawing now has the owner's shape with made-up names
(`docs/measurements/wiki.md`): before the change, 15 of 34 boxes as drawn were in their layer and 5
of 18 as shown; after it, 34 of 34 and 29 of 29 arrows as drawn, 18 of 18 and 19 of 19 as shown,
15 main boxes. Users: 個人投資家のアプリ, 運営画面.

## Open to revisit

1. **A group of the system is known by words** (network, subnet, region). A drawing that names its
   network otherwise has it split like Internet, though no part is then a user unless it says so.
2. **A notification service inside the system** (Notification Hubs) is an app; it could be its own
   kind of part.
