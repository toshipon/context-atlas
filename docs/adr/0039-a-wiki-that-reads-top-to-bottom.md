---
id: adr-0039
date: 2026-11-28
---

# ADR 0039: A wiki that reads top to bottom, and the system drawn by its parts

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  makes the wiki where the explorer opens (the Overview moves to `#/overview`), adds two kinds of
  explanation and a domain of the guide's records, raises the default number of requests of
  `atlas summarize` from 60 to 100, and replaces the drawing of the Overview's "roughly how it is
  built" (ADR 0030).
- Date: 2026-11-28
- Builds on: ADR 0037 and 0038 (the flows, the terms), ADR 0034 (what a reader is shown is checked
  when it is shown), ADR 0029 (features, explanations planned by what a part is for), ADR 0027
  (explanations and their check, components), ADR 0020 (icons a person downloads), ADR 0009 (the
  explorer has no framework and no graph library).

## Context

The owner looked at the explorer of their project after ADR 0038 and said the biggest gap is that
it is not something you can read: "I want it like DeepWiki". The Overview is a page of record
cards and lists. They then added that the drawing of the architecture means nothing: a box for
each family of Azure resources (edge, containers, messaging, storage, identity, other, compute,
database, secrets, monitoring, network, management, cost) with tangled arrows, not the system.

As before, the owner's project was not read here. The big-picture fixture, which is of the owner's
shape with made-up names, gains a flowchart of its system (`03_設計/図/システム構成図.mmd`: users,
the edge, the gateway, four apps, a queue, three stores, three systems outside, the supporting
parts aside); the same fixture without that file is the shape of a project whose documents draw
no system. `ground-truth/wiki.json` says by hand what each drawing holds and what pages a wiki of
the fixture plans.

## Decisions

### 1. A flowchart a document draws is recorded as it is drawn

The guide domain (ADR 0037) reads a Mermaid `flowchart` or `graph`, in a `.mmd` file or a fence:
`guide:diagram` (the drawing), `guide:diagram_group` (a subgraph, `part_of` the drawing or the
group around it), `guide:diagram_node` (a box: its label, and what it says under a line break as
its description, `part_of` its group) and `guide:diagram_link` (an arrow: its words, or `→`;
`guide:from` and `guide:to` the boxes). All confirmed, each on its line; nothing is worked out of
it. A drawing keeps at most 80 boxes and 160 arrows however many a line joins with `&`.

### 2. The wiki is planned from the records

`internal/wiki` (pure) plans, each time, numbered pages: 1 概要 (overview), 2 システム構成, 3 主な処理の
流れ with a page for each flow of the service (ADR 0038's order, eight at most), 4 機能 with a page
for each feature of users and then of operators (twenty at most), 5 データと外部連携, 6 環境と運用 and
7 用語集. Each page names the records it is about, the evidence it rests on, its parts and the pages
related to it. `.atlas/config.json` may say `"wiki": {"pages": [...], "maxFlows": n,
"maxFeatures": n}`. The explorer's data document carries the plan as `wiki`.

### 3. The system is drawn by its parts

The drawing of the system has layers, from those who use it to where data is kept: users, edge,
gateway, apps, messaging, data, systems outside, and the supporting parts in a frame of their own
at the bottom, drawn without arrows. Never a box for each kind of resource.

- **As the documents draw it, first.** The flowchart of the whole (its name, heading or file says
  構成, アーキテクチャ, 全体, architecture, overview or system), the one with the most boxes, is drawn
  box for box and arrow for arrow: the layer of a group is its title (利用者, 入口, ゲートウェイ, アプリ,
  メッセージング, データ, 外部, 支える…), the label of a box first and what it says under the line break
  small, the words of an arrow on it. A box that names a component links to it.
- **Else from the records.** The components of the largest environment (ADR 0027, 0028), each
  resource by its role, a table of prefixes of resource types the vocabularies hand in
  (`domainazure.Roles`, `domainaws.Roles`: edge, gateway, app, job, messaging, database, cache,
  storage, or what supports the rest; an empty role is where the others run and is not drawn): an
  app or a job is a box of its own, named by its resource; the rest of a call of a module is one
  box of its role, named by its key. The participants of the sequence diagrams of the service are
  boxes too: one that names a component is it (or a box of its own when the component is several
  apps), one met before the first part of the system the sequence reaches is a user, one after it
  a system outside. An arrow goes where a resource of one box uses what another holds (through its
  settings, the variables they name, the arguments of the calls that set them and the outputs those
  name; the direction of the use) and where a sequence diagram sends a message, with its words. The
  words of an arrow without words say what it carries by the role of what it reaches (requests,
  messages, reads and writes, cache, files) and are drawn dashed: an inference.
- Every box and every arrow names the records it rests on and their evidence. The Overview's
  "roughly how it is built" draws the same (without the supporting parts); the drawing of every
  component and dependency stays on the page of an environment.

Icons of the clouds are not drawn on these boxes: a box is a role, not a resource. The icons a
person downloads (ADR 0020) stay on the drawings of components.

### 4. Pages are written by `atlas summarize`, under the check every explanation passes

Two kinds: `wiki-page` (the overview, the architecture, the data, the operations) and
`wiki-section` (a flow, a feature), asked after the pointers and before the components. A page is
given first the excerpts the explanation of its subject is given (the project for the overview,
the architecture, the environments for the operations, the feature for a feature), then what the
page rests on, 24 at most. The model is asked for 2 to 4 sections under short headings, paragraphs
of 2 to 4 connected sentences, what a newcomer needs first and then the details, an example from
the excerpts, and never that a document defines or describes something. The answer is
`{"sections":[{"heading","paragraphs":[{"sentences":[...]}]}]}`; each sentence passes
`agent.VerifySentences` as any other and keeps its heading and paragraph. A sentence that says what
a document is, or how a repository is kept, is not shown (`about_documents`, `about_upkeep`, ADR
0034), whenever it is shown. A page names to a model only records all of whose evidence is of a
source that opted in, and a page of a flow or a feature of another source is not asked for. Pages
are cached under the content hashes of their excerpts like every explanation; a page whose
evidence changed is marked stale and asked again by the next run, alone. The fake writes a page
from the lines of prose it is shown, each a sentence that quotes itself, and three the check drops.

The default number of requests of a run is 100 (from 60): a project of the fixture's size plans
68 explanations.

### 5. A mode Wiki, where the explorer opens

The bar has three modes, ウィキ, 探索 and 学習; the explorer opens on the overview of the wiki when the
data document has one (`#/`), and on the Overview otherwise. A page of the wiki is: the contents of
the wiki on the left (numbered, the parts of the current page open), its title, the files it rests
on (closed, each with its lines and the numbers that cite it), one note that its prose is generated
and cited (with who wrote it when, how many sentences were dropped, and whether it is stale), the
prose under its headings with the number of what each sentence cites in superscript (pointing at it
shows the file, the lines and the quote; it opens the file when the page links to files), what the
records give of its subject, and the related pages and the next. Each sentence says it is an
inference when pointed at; no sentence carries a badge. No page shows a card of a record. Without a
model, every page is still what the records give: the overview names the features, the users and
the parts of each layer; a flow its diagram and its steps; a feature what its documents file it
under, where it is reached, the parts its documents name, its flows and its documents.

Diagrams are SVG drawn in the page from the records: the system by its layers, a flow of messages
as a sequence between its participants, a flow of steps as its steps. No Mermaid is bundled and
nothing is loaded (ADR 0009); the boxes of a row are ordered by what they connect to above, and
the words of an arrow go where no other words or box are.

### 6. `atlas export --format wiki`

A folder of Markdown: `README.md` with the contents, a file for each page with the files it rests
on, the prose with a footnote of the lines each sentence cites, the drawing of the system and of
each flow as Mermaid built from the same records, and the related pages. Text of a source or a
model is escaped: no tag, link or image, no new line, no backtick that ends a code span, nothing
that ends a label of Mermaid. No link to this machine.

## Measured

On the big-picture fixture; the drawings and the plan by `internal/integration/wiki_fixture_test.go`,
what a reader sees by `tests/e2e/wiki.e2e.ts` and `packages/explorer/test/wiki.test.ts`
(`docs/measurements/wiki.md` says why each number is what it is):

| Check                                                                     | Measured                                    |
| ------------------------------------------------------------------------- | ------------------------------------------- |
| The drawing of the documents: boxes in their layer, arrows with words     | 18 of 18, 15 of 15, nothing else            |
| The drawing of the records (no drawing): boxes, arrows                    | 19 of 19, 18 of 18, nothing else            |
| Boxes of the main layers (the supporting parts aside)                     | 15 and 15                                   |
| Pages planned: kinds, flows of the service, features of users / operators | 7 of 7, 8 of 8, 15 of 16 and 1 not in truth |
| Pages asked of `summarize`, written (fake)                                | 28, 25                                      |
| Sentences proposed, kept, dropped                                         | 196, 119, 39 % (77, of which 75 planted)    |
| Kept citations whose lines hold their quote, read again from the files    | 119 of 119                                  |
| Pages with ≥3 paragraphs or a diagram; drawn diagrams; cards of a record  | 31 of 31; 10 of 10; 0                       |
| The first screen of the overview answers what, who, features, how built   | 4 of 4 (792 characters)                     |
| Requests to the network                                                   | 0                                           |

## Open to revisit

1. **The drawing worked out from the records is a reading of names.** Users and systems outside
   come only from sequence diagrams, and a participant is a part of the system when its name holds
   a component's key; a project with no sequence diagram has no users and no system outside in its
   drawing. The words of an arrow without words are a guess by what it reaches.
2. **A table of components in a document is not read** (システム構成設計書 2. コンポーネント一覧): only a
   flowchart is taken as the documents' drawing.
3. **The layout is simple.** Rows of four boxes; an arrow that skips a row passes under the boxes
   of the rows between. A drawing of more than about 25 boxes is hard to read.
4. **The check folds the spaces of a quote and not of the lines**, so a model that quotes a line
   aligned with runs of spaces exactly is dropped (`quote_not_in_cited_lines`). Pre-existing; the
   fake does not quote such lines.
5. **The feature map decides which features have a page.** Without a model, 損益計算 (a mechanism of
   評価額表示 in the truth) has a page and 口座開設フロー has none: the rules' reading of the fixture
   (ADR 0032), not the wiki's.
6. **What a real model writes was not measured here.** The fake copies lines; whether a model's
   pages read as prose for a newcomer, and how many of its sentences the check drops, is for a run
   on the owner's project.
