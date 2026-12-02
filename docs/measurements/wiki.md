# The wiki of the big-picture fixture

What ADR 0039 measured, on `examples/synthetic-big-picture-project`, against
`ground-truth/wiki.json`, which was written by hand from the files before the code that is measured
ran on them.

## The drawing of the system

`internal/integration/wiki_fixture_test.go` indexes the fixture and reads the drawing from the
explorer's data document (`wiki.architecture`); a box is held when its label is drawn in the layer
the truth says, an arrow when it goes between the boxes the truth names, with the words the truth
gives when it gives some.

| Form                                                        | Source     | Boxes    | Arrows   | Boxes the truth does not hold | Arrows the truth does not hold |
| ----------------------------------------------------------- | ---------- | -------- | -------- | ----------------------------- | ------------------------------ |
| As the fixture is (`03_設計/図/システム構成図.mmd`)         | `document` | 18 of 18 | 15 of 15 | none                          | none                           |
| Without that file: the components and the sequence diagrams | `records`  | 19 of 19 | 18 of 18 | none                          | none                           |

Both forms have 15 boxes outside the supporting parts; every box and every arrow cites evidence.

Why the records give 19 boxes: four apps of `container_apps` (`api`, `web`, `admin`, `notifier`)
and the job of `spot_fx_feed` (`import`) are a box each; `front_door` is the edge,
`api_management` the gateway, `service_bus` the messaging, `postgresql`, `redis` and the storage of
`spot_fx_feed` the data; `identity`, `key_vault`, `monitoring` and `network` support the rest; the
sequence diagram of the premium plan adds `個人投資家` and `アプリ` (before the first part of the system
it reaches: users), `Container Apps の billing` (it names `container_apps`, which is several apps)
and `Zカード` (after it: a system outside). The resource group and the environment of the container
apps play no role and are not drawn. Why 18 arrows: ten where a resource uses what another module's
output names (the origins of Front Door, the backend of API Management, the settings of `api`,
`notifier` and the job; the job's account of prices in its own module) and eight messages of the
sequence; none to or from the supporting parts.

## The pages

| What                                                    | Measured                                                                                                                                    |
| ------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| Kinds of page, in order                                 | 7 of 7                                                                                                                                      |
| Flows with a page (the flows of the service)            | 8 of 8, none else; one a sequence                                                                                                           |
| Features with a page (of users, then of operators)      | 15 of 16, and 損益計算; 口座開設フロー has none (map)                                                                                       |
| Pages asked of `atlas summarize --provider fake`        | 28 (4 `wiki-page`, 24 `wiki-section`), written 25                                                                                           |
| Sentences proposed, kept                                | 196, 119                                                                                                                                    |
| Dropped                                                 | 77: 75 planted by the fake (25 quote a term the lines do not hold, 25 cite an excerpt not shown, 25 say what a document is), 2 about upkeep |
| Kept citations that hold when read again from the files | 119 of 119                                                                                                                                  |
| A second run                                            | asks for nothing                                                                                                                            |
| After a change to the sequence of the charge            | 2 pages stale (its flow, its feature), 2 asked again                                                                                        |
| `atlas export --format wiki`                            | 32 files, 10 Mermaid diagrams (1 sequence), 119 footnotes                                                                                   |

Three flows are headings only (申込の手順, 連携の手順, 手順 of Yペイ): the fake finds no line of prose
to write their pages from, which is why 25 of 28 are written. Each of those pages still has its
diagram and its steps. The dropped rate is the one the fake was built to have; it says nothing of a
real model.

## What a reader sees

`tests/e2e/wiki.e2e.ts`, in Chromium at 1360 × 900, in Japanese, after `summarize` with the fake:

| Check                                                                         | Measured                                        |
| ----------------------------------------------------------------------------- | ----------------------------------------------- |
| Where the explorer opens                                                      | the overview of the wiki                        |
| Pages of the contents, at the top                                             | 7                                               |
| The first screen of the overview (792 characters): what, who, features, built | 4 of 4 questions answered                       |
| The page of the charge                                                        | a sequence of 7 participants, 8 messages, drawn |
| Pages with three paragraphs or a diagram                                      | 31 of 31                                        |
| Diagrams drawn, of those on the pages                                         | 10 of 10                                        |
| Cards of a record on a page of the wiki                                       | 0                                               |
| Layers of the drawing (documents; records)                                    | all eight; all eight                            |
| Boxes of the main layers named for a kind of resource (records)               | 0                                               |
| Requests to the network; errors of the page                                   | 0; 0                                            |

The questions are those of `ground-truth/overview-rubric.json`, graded on the text drawn on the
first screen, without scrolling. Pictures in `docs/screenshots/wiki/` (overview, architecture,
architecture worked out from the records, the flow of the charge, the feature ポートフォリオ登録).

## After ADR 0040

The fixture's drawing of the system now holds 28 boxes (25 outside the supporting parts: eight
containers of storage, two push services, a group of three for analytics), and its sequence of the
charge is named for its file. Measured the same ways:

| What                                                        | Measured                                                                                                               |
| ----------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| The drawing as drawn (`architectureDetail`)                 | boxes 28 of 28, arrows 23 of 23, nothing else                                                                          |
| The drawing a reader is shown (`architecture`)              | boxes 18 of 18, arrows 18 of 18, nothing else; 15 main boxes                                                           |
| The drawing from the records                                | as before: 19 of 19, 18 of 18; 15 main boxes                                                                           |
| Names of the flows with a page                              | 8 of 8 as `flowTitles` has them; none names its file                                                                   |
| Features with a page (after `summarize`, with the verdicts) | 16 of 16 of the truth; the map's 16 in its order (browser)                                                             |
| Pages asked of `atlas summarize`, written                   | 29 (one more once the candidates are judged), 26                                                                       |
| Sentences proposed, kept; citations valid                   | 200, 120; 120 of 120                                                                                                   |
| A second run                                                | asks for nothing                                                                                                       |
| A provider that fails on one page, twice                    | a gap `provider_error` / `failed`, two lines of the log with what it said; the next run asks for it alone and fills it |
| The first screen of the overview                            | the name and what the service is; 4 of 4 questions (796 characters)                                                    |
| English sentences on the 31 pages in Japanese               | 0                                                                                                                      |
| Boxes shown outside the supporting parts                    | 15 (documents), 15 (records)                                                                                           |
| `atlas export --format wiki`                                | 32 files, 10 Mermaid diagrams, 115 footnotes                                                                           |

29 pages are asked because the first round plans the pages of the features the rules give (損益計算
among them, which the fake then judges a mechanism and the map does not show); 31 pages are shown.
Pictures in `docs/screenshots/wiki/` are of this state.

## After ADR 0041

The fixture draws its users and its systems outside in one group (Internet), a note of a list under
the label of its CDN, and three arrows without words.

| What                                                    | Measured                                                         |
| ------------------------------------------------------- | ---------------------------------------------------------------- |
| The drawing as drawn, and as a reader is shown it       | 28 of 28 and 23 of 23; 18 of 18 and 18 of 18; 15 main boxes      |
| Users; systems outside (separate boxes)                 | 個人投資家, 運営者; カード決済, プッシュ通知（2）, 分析基盤（3） |
| Arrows shown with words                                 | 18 of 18                                                         |
| Pages of features, by who uses them                     | 12 of users, then 4 of operators under their heading             |
| システムの構成 on the overview                          | 8 paragraphs, two sentences or more each; no empty parentheses   |
| Pages of flows graded (diagram drawn, every step cited) | 8 of 8                                                           |
| Pages of features graded (filed under, ≥3 paragraphs)   | 16 of 16                                                         |
| The first screen of the overview                        | 4 of 4 questions (785 characters)                                |

## After ADR 0042

The fixture's drawing names its groups only by English words, writes its arrows in English and
draws User API among the clients, as the owner's project does.

| What                                            | Measured                                                                                                                    |
| ----------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| The drawing as drawn                            | 29 of 29 boxes, 23 of 23 arrows                                                                                             |
| The drawing a reader is shown                   | 18 of 18 boxes, 18 of 18 arrows; 15 main boxes; every arrow with words                                                      |
| Boxes of several, by kind                       | ストレージ（8）, 決済・カードの外部サービス（2）, プッシュ通知（2）, 分析基盤（3）                                          |
| Users                                           | 個人投資家のアプリ, 運営画面 (User API among the apps)                                                                      |
| What each layer says, overview and architecture | written by the fake, a section a layer; no word of the 9 arrows of two words or more, no name with a count in Latin letters |
| Pages asked of `atlas summarize`, written       | 30, 27; 211 sentences proposed, 131 kept; 131 of 131 citations valid                                                        |
| `atlas export --format wiki`                    | 32 files, 10 Mermaid diagrams, 126 footnotes                                                                                |
| The first screen of the overview                | 4 of 4 questions (765 characters)                                                                                           |

## After ADR 0043

The fixture's drawing puts services outside (Apple Pay, Google Play, Firebase Cloud Messaging,
Apple Push Notification) and two containers of storage among its clients, and a line of its design
gives the hosts of the CDN's origins and an address.

| What                                | Measured                                                                               |
| ----------------------------------- | -------------------------------------------------------------------------------------- |
| The drawing as drawn                | 34 of 34 boxes, 28 of 28 arrows                                                        |
| The drawing a reader is shown       | 18 of 18 boxes, 20 of 20 arrows; 15 main boxes; every arrow with words                 |
| Users                               | 個人投資家のアプリ, 運営画面; none of the 7 parts of `notUsers`                        |
| Systems outside                     | 決済・カードの外部サービス（3）, Google Play, プッシュ通知（4）, 分析基盤（3）         |
| The route sentence names outside    | 決済・カードの外部サービス、アプリストア、プッシュ通知や分析基盤; no name with a count |
| Hosts and addresses on the overview | 0 of 3 of `overviewDetails`; the page of the architecture holds them                   |
| Pages asked of `atlas summarize`    | 30, 27 written; 212 sentences proposed, 132 kept; 132 of 132 citations valid           |
| `atlas export --format wiki`        | 32 files, 10 Mermaid diagrams, 127 footnotes                                           |
| The first screen of the overview    | 4 of 4 questions (751 characters)                                                      |

One sentence more than after ADR 0042: the line of the hosts, which the layers say on the page of
the architecture. The page of the data is written from what the documents say of the data before
the lines of the drawing; with the six parts more the drawing holds, those lines would otherwise
have filled its excerpts (it would have kept 1 sentence of 5).

## After ADR 0044

The fixture's drawing has the shape of the owner's: a group Internet of the clients and five
services outside, each with its role under a line break; a CDN in no group, with arrows to two
containers; a group Virtual Network with nested groups (Application Gateway Subnet, Container Apps
Environment with API Services and Background Services, Data Layer with a migration job and a nested
Storage Account of ten cylinders, Notification Layer, Security/Management); the analytics outside.

| What                               | Before the change (ADR 0043's code on this drawing)                   | Measured                                                                         |
| ---------------------------------- | --------------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| The drawing as drawn, of the truth | 15 of 34 boxes                                                        | 34 of 34 boxes, 29 of 29 arrows                                                  |
| The drawing a reader is shown      | 5 of 18 boxes, 9 of 19 arrows                                         | 18 of 18 boxes, 19 of 19 arrows; 15 main boxes                                   |
| Users                              | the clients, the four services of stores and push, the $web container | 個人投資家のアプリ, 運営画面; none of the 8 of `notUsers`, nor in 使う人         |
| Data                               | with Migration Job                                                    | PostgreSQL, Storage Account (stmiraiprod)（10）; Migration Job among the apps    |
| Systems outside                    | Logic Apps, Notification Hubs, the analytics as support               | アプリストア（2）, Zカード 決済 API, プッシュ通知（2）, 分析基盤（3）; one layer |
| Pages asked of `atlas summarize`   |                                                                       | 30, 27 written; 212 sentences proposed, 132 kept; 132 of 132 citations valid     |
| `atlas export --format wiki`       |                                                                       | 32 files, 10 Mermaid diagrams, 127 footnotes                                     |
| The first screen of the overview   |                                                                       | 4 of 4 questions (800 characters)                                                |

A box named by the group it stands for (API Services) is told to a model with what it stands for
(API Services (User API, api)); without it, the fake wrote no sentence of the apps.

## After ADR 0045

The fixture's drawing adds analytics and DevOps groups before the network, nine parts of monitoring
and security, and a cache and a table in a group named for an API outside.

| What                                | Measured                                                                                        |
| ----------------------------------- | ----------------------------------------------------------------------------------------------- |
| The drawing as drawn                | 44 of 44 boxes, 33 of 33 arrows                                                                 |
| The containers and operations shown | 29 of 29 boxes (15 on the way of a request and outside), 17 of 17 arrows; layers in their order |
| The context                         | 7 of 7 boxes (2 users, 5 systems outside), 7 of 7 lines; 0 crossings                            |
| The containers as drawn             | 3 crossings, 6 lines at a box at most, no part of operations; 11 and 10 before                  |
| Operations, listed apart            | Analytics (3), DevOps (2), 支える部分 (9)                                                       |
| What a box of several names         | parts of the drawing only (ストレージ (11): yp-requests, app-assets コンテナ, …)                |
| Pages asked of `atlas summarize`    | 30, 27 written; 212 sentences proposed, 132 kept; 132 of 132 citations valid                    |

## After ADR 0046

The fixture's drawing adds the card company's store of card data and a cache of its tokens in a
group named for its API (Zカード API), two services outside (SendGrid, Twilio), lines from the clients
to storage and from the API to the notifications.

| What                                | Measured                                                                                        |
| ----------------------------------- | ----------------------------------------------------------------------------------------------- |
| The drawing as drawn                | 48 of 48 boxes, 40 of 40 arrows                                                                 |
| The containers and operations shown | 29 of 29 boxes (15 on the way of a request and outside), 21 of 21 arrows                        |
| The context                         | 10 of 10 boxes (2 users, 8 systems outside), 10 of 10 lines; 0 crossings; 704 px, at its size   |
| The containers as drawn             | 4 crossings (11 before), 5 points at a box at most (8 lines before), 1 line through a box       |
| The card company's store            | among the systems outside (決済・カードの外部サービス（2）); its cache inside (キャッシュ（2）) |
| Pages asked of `atlas summarize`    | 30, 27 written; 212 sentences proposed, 132 kept; 132 of 132 citations valid                    |

## After ADR 0047

The fixture's drawing adds two more services outside reached from the API (Sentry, ZipLookup): ten
systems outside, as the owner's has.

| What                                | Measured                                                                                              |
| ----------------------------------- | ----------------------------------------------------------------------------------------------------- |
| The drawing as drawn                | 50 of 50 boxes, 42 of 42 arrows                                                                       |
| The containers and operations shown | 31 of 31 boxes (17 on the way of a request and outside, no layer whole), 23 of 23 arrows              |
| The context                         | 12 of 12 boxes (2 users, 10 systems outside one by one, 5 on each side of the system), 12 of 12 lines |
| The context as drawn                | 0 crossings, every line with its words, none over another or a box; 692 px, at its size               |
| The containers as drawn             | 6 crossings, 0 lines through a box, every line with its words, none over another or a box             |
| Before this change, on this drawing | the context 1 box 外部システム and 3 lines; the containers 外部システム (10), 3 words with no place   |

## After ADR 0049

The fixture's drawing has the owner's lines and words: GET Image and Origin Fetch to storage, Upload
Image, a Backup from PostgreSQL to storage, a second Webhook into the API from an app store, Android
Push.

| What                                | Measured                                                                         |
| ----------------------------------- | -------------------------------------------------------------------------------- |
| The drawing as drawn                | 50 of 50 boxes, 44 of 44 arrows                                                  |
| The containers and operations shown | 31 of 31 boxes, 25 of 25 arrows                                                  |
| The containers as drawn             | 704 px (1,280 before), at its size; 4 crossings (9), 1 line through a box        |
| Their words                         | every line with its words (2 without before); none within 4 px of words or boxes |
| The context                         | 12 boxes, 12 lines, 0 crossings, at its size                                     |

## After ADR 0095

The variable files are read by default. The page of the environments and operations is sent what
each environment sets (`log_retention_days`, two sentences kept), and the two procedures that came
last (テスト実行フロー, 主要障害パターン別の対応手順, six sentences) are no longer in its excerpts:
216 sentences proposed, 133 kept, 133 of 133 citations valid; `atlas export --format wiki` writes
32 files, 10 Mermaid diagrams and 123 footnotes (`internal/integration/wiki_fixture_test.go`).
