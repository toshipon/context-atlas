# The explorer's design

How the explorer looks, and why. The explorer is the page `atlas explore` and `atlas export`
write (`packages/explorer`); what it reads is in `docs/explorer-contract.md`, and what it may
state is in ADR 0009. This document is about the surface: type, colour, marks, space, motion and
the layout of each screen. The style sheet is `packages/explorer/client/style.css`.

## What it should feel like

An atlas: a reference a reader trusts because every mark on it means one thing, and because it
says where it stops. Calm, dense, and legible at a glance. The reader moves from the whole sheet
(the project) to a place (a component, a resource) to a point (one configuration property), and
at every step sees how well each statement is established.

## Principles

1. **The record is the unit.** A page is made of statements. A statement is a status mark, the
   words of the record and where its evidence is, always in that order, always on one row when
   the width allows. Lists of statements read like a gazetteer: one column of marks, one of
   words, one of locators.
2. **Status is read before content.** The mark comes first on the row. It is told apart by its
   shape, then by its word, and only then by its colour.
3. **Evidence is one glance away.** A locator is set in the monospaced face at the end of its
   row, like a coordinate. A statement without evidence says so in the same place.
4. **Calm and dense.** Hairlines instead of boxes, one accent colour, no shadow deeper than a
   line. Space comes from a scale of 4 px. Nothing moves unless the reader caused it.
5. **Disclosure in steps.** The Overview shows two levels of containment, an entity shows one
   step around it and the bounded walk, and what a limit cut is named with a way to it. The
   trail above an entity says where on the sheet the reader is.
6. **No ornament that could pass for a claim.** No illustration, no generated text, no number
   that is not a count of records. The only decoration is the grid behind a diagram.
7. **One file.** System fonts, drawings in the page's own markup, one style sheet, the content
   security policy of ADR 0009 unchanged. Nothing is loaded.

## Typography

No font is embedded or fetched. Two stacks:

| Role | Stack                                                                                                       |
| ---- | ----------------------------------------------------------------------------------------------------------- |
| Text | `system-ui, -apple-system, 'Segoe UI', Roboto, 'Hiragino Sans', 'Yu Gothic UI', 'Noto Sans JP', sans-serif` |
| Data | `ui-monospace, SFMono-Regular, 'SF Mono', Menlo, Consolas, 'Liberation Mono', monospace`                    |

The monospaced face is for what is copied exactly: IDs, configuration paths, locators, the
prompt. Names of entities are in the text face, because many are prose. An identifier quoted in
backticks inside a sentence (a model's or a source's) is a chip in the text face at 0.9em on the
sunken colour, as high as the line (`withCode`, ADR 0054).

A page in Japanese (`lang="ja"` on the root) puts the faces that hold Japanese first, so that a
system whose own face has no kana does not mix two:
`system-ui, -apple-system, 'Hiragino Sans', 'Hiragino Kaku Gothic ProN', 'Noto Sans JP', 'Noto Sans CJK JP', 'Yu Gothic UI', 'Yu Gothic', Meiryo, sans-serif`.
Latin letters come from the system face and kana from the first Japanese face present; the
drawings are measured for that mix (ADR 0054).
Text is set at a line height of 1.75 and headings at 1.45, because Japanese is read with more
space between lines. Lines break strictly (no line starts with a closing bracket or a small
kana), a heading breaks between phrases where the browser can tell them
(`word-break: auto-phrase`), and a button, a chip or a mark does not break inside its word. The
spacing of capitals means nothing to kana and is mostly taken back.

Sizes are in `rem`, so the reader's own font size scales the page.

| Token      | Size      | Used for                            |
| ---------- | --------- | ----------------------------------- |
| `--text-1` | 0.75rem   | status marks, labels in capitals    |
| `--text-2` | 0.8125rem | locators, types, notes, the diagram |
| `--text-3` | 0.9375rem | text (line height 1.55)             |
| `--text-4` | 1.0625rem | headings inside a section           |
| `--text-5` | 1.75rem   | the name of the page                |

A section heading is a label, not a headline: small capitals with a number from the order of
the sections on the page, on a hairline. The name of the page is the one large line.

## Colour

Paper, ink, one accent and five colours for how a record stands. The light scheme is a printed
sheet, the dark one a chart read at night. The page follows the system's scheme
(`prefers-color-scheme`). There is no switch: a switch needs a place to keep its state, and a
file opened from disk has none that is reliably its own.

<!-- tokens:start -->

| Token              | Light     | Dark      | Role                                       |
| ------------------ | --------- | --------- | ------------------------------------------ |
| `--paper`          | `#f6f4ee` | `#0f141a` | the page                                   |
| `--surface`        | `#fffefa` | `#161d26` | the bar, cards, fields                     |
| `--sunken`         | `#eeebe2` | `#0a0e13` | wells: quoted text, the prompt, a diagram  |
| `--ink`            | `#18212b` | `#e6e9ec` | text                                       |
| `--ink-muted`      | `#4a5563` | `#a7b0bb` | secondary text                             |
| `--ink-faint`      | `#5f6975` | `#8590a0` | labels, numbers of sections                |
| `--line`           | `#dedacd` | `#27303b` | hairlines                                  |
| `--line-strong`    | `#8a8778` | `#66727f` | the edge of a field or a button            |
| `--grid`           | `#e6e2d7` | `#131a22` | the grid behind a diagram                  |
| `--accent`         | `#1a4f8b` | `#8cbcf4` | links, the main action, the focus ring     |
| `--accent-ink`     | `#ffffff` | `#0b1520` | text on the accent                         |
| `--accent-soft`    | `#e2eaf4` | `#1a2b40` | what the pointer is over, what is selected |
| `--confirmed`      | `#038871` | `#22b5b0` | mark of a confirmed fact or decision       |
| `--confirmed-soft` | `#e0f1ec` | `#10302f` | its ground                                 |
| `--proposed`       | `#5b46c2` | `#8f80f5` | mark of a proposal                         |
| `--proposed-soft`  | `#ebe8f8` | `#232046` | its ground                                 |
| `--inferred`       | `#b37903` | `#d49838` | mark of an inference                       |
| `--inferred-soft`  | `#f6ecd2` | `#33280f` | its ground                                 |
| `--disputed`       | `#b3202a` | `#e0457a` | mark of a conflict                         |
| `--disputed-soft`  | `#f8e2e2` | `#3a1622` | its ground                                 |
| `--unknown`        | `#5f6873` | `#8a94a0` | mark of an unknown                         |
| `--unknown-soft`   | `#e9e9e4` | `#222932` | its ground                                 |
| `--chrome`         | `#15273f` | `#1a2940` | the bar: the title block of the sheet      |
| `--chrome-ink`     | `#f6f4ee` | `#e6e9ec` | text on the bar                            |
| `--chrome-muted`   | `#b8c3d1` | `#b3bdca` | secondary text on the bar                  |
| `--chrome-line`    | `#34496a` | `#31476a` | rules and the current mode on the bar      |
| `--generated`      | `#fbf5e4` | `#1c1a13` | the band under what a model wrote          |
| `--contour`        | `#e2dccb` | `#1a222c` | contour lines behind the legend            |

<!-- tokens:end -->

`packages/explorer/test/design.test.ts` holds this table to the style sheet, and the style sheet
to WCAG 2.2 AA: text colours at 4.5:1 or more on every ground they are used on, marks, edges of
controls and the focus ring at 3:1 or more.

Text is never set in a status colour. Words are ink; the mark beside them carries the colour.
The four chromatic status colours were chosen by search in OKLCH for the widest separation under
simulated protanopia and deuteranopia that still gives 3:1 on every ground: the closest pair is
9.7 apart in the light scheme and 8.6 in the dark one (OKLab ΔE × 100; 8 is the usual target),
and 18.8 and 20.9 with full colour vision.

## Status

The six statuses of a claim are the vocabulary of the whole page. Each has a shape, a word, a
line and a colour, and the first three are enough without the fourth.

| Status               | Shape                         | Line   | Colour      |
| -------------------- | ----------------------------- | ------ | ----------- |
| `confirmed_fact`     | filled disc                   | solid  | `confirmed` |
| `confirmed_decision` | filled diamond                | solid  | `confirmed` |
| `proposal`           | open ring                     | dotted | `proposed`  |
| `inference`          | half-filled disc              | dashed | `inferred`  |
| `conflict`           | two triangles, point to point | dashed | `disputed`  |
| `unknown`            | question mark                 | dotted | `unknown`   |

- **Shape** is drawn in the page's markup (`views/icons.ts`), 12 px, and hidden from a screen
  reader, which reads the word.
- **Word**: the status in full, in every mark. Its meaning is the mark's title.
- **Line** is the edge of the mark, the edge of a box in a diagram and the line of an edge in a
  diagram. Only what a source confirms is solid (`LINE_BY_STATUS`).
- **Colour** follows how a record stands, not its status: fact and decision are both confirmed
  and share one colour. The five colours are the five groups a page sorts claims into.

A name that links to an entity has no line under it when the entity is confirmed, and an
underline in the line and the colour of its status when it is not (dashed for an inference or a
conflict, dotted for a proposal or an unknown). Nothing is set in italic: Japanese has none
(ADR 0053). A gap (unknown, disputed, not checkable, stale, inaccessible) is a card with a band on its
left in the colour and line of its kind.

## The sheet

Since ADR 0054 the page is drawn as a sheet of a survey. The bar is its title block in the ink of
the map (`--chrome`) under a double rule, with faint contour lines around the mark of the atlas and
a line under the name that says what the product is. The name of a page stands over a double
rule; a section of the Overview, an entity, search or Learning has its number in a box on a rule of
the ink; a heading of the wiki has a square of the accent. The overview of the wiki opens with the
legend of the map (`.atlas-legend`): the project in one line, counts of what the wiki holds, and
the key to the marks and to the band of generated text. A citation is a small round tag.

## Generated text

Whatever a model wrote lies on a pale band (`--generated`) with one frame, the dashed left edge of
an inference (`--generated-edge`), and a section of the wiki a model wrote opens with the tag
"inference · written by a model". The band and the frame are used by the generated summary and explanations, every part of a wiki page that a
model wrote (`[data-generated='true']`, the edge in the margin beside the column) and an answer of
the panel of questions. The frame says what the mark of an inference says, so a page that carries
no badge on each sentence still tells the records from the prose (ADR 0053).

## Space, shape and marks

- Space: `--space-1` to `--space-7` are 4, 8, 12, 16, 24, 32 and 48 px (in `rem`).
- Measure: prose of the wiki at most `68ch`, and `38em` in Japanese (about 37 characters);
  headings and figures take the column.
- Corners: 4 px on marks and fields, 8 px on cards. No shadow.
- Width: the text column is at most 72rem; beside it, from 64rem up, the list of sections.
- Targets: a button or a field is at least 28 px high (WCAG 2.5.8 asks for 24); a link in a
  line of text is the line.
- Icons: drawn in the markup (`views/icons.ts`), 16 px on a 24 px grid, 1.75 px line, round
  joins, the colour of the text beside them. There are six: the mark of the atlas (a globe in
  graticule with the needle of a compass), a north arrow (in the legend), search, copy, a note
  and the arrow of a trail. None stands without a word beside it.

## Motion

Colour and edge of a control change over 120 ms, and a jump to a section scrolls. Both are
declared only under `prefers-reduced-motion: no-preference`, so a reader who asked for less
gets none. Nothing else moves: no entrance, no loading state, nothing that loops.

## Layout

Every page has the same frame: the bar, the list of sections beside the text (above it when
narrow), the text, and the foot with the key to the marks.

- **The bar**: the mark and name of the atlas, the modes (below), the projects of the index as
  links, and search. From 48rem up it is one row and stays at the top. Below that, search takes
  a row of its own and the bar scrolls away with the page.
- **The list of sections** names every section of the page in order. A press scrolls to the
  section and moves the keyboard to its heading. From 64rem up it stays beside the text; below
  that it is one row above the text that scrolls sideways, and below 48rem that row stays at
  the top in place of the bar. A page with one section has no list.
- **The foot**: what the page is (records, no model, no network), when it was written, and the
  key: the six marks with what each means.

### Overview

A way in, the same size however large the project is (ADR 0022). The name of the page, and
nothing else before what the project is. Then short sections in the order a reader new to the
project needs, each with its count and at most eight items, and a link to the rest: project,
environments (a table per family, with a way to compare their settings), components and modules
(the shared directories, most used first), key decisions, recent changes, known gaps (the first
of each kind), the start of the structure, the structure diagram, then **about the index**: the
sources and how the index stands (after, when the last run of `atlas summarize` could not
explain everything, one line that says how many explanations its limits left for the next run,
with the list folded: ADR 0036), the number of records of each status, each with its mark and
its share as a bar, and the counts of sources, evidence and gaps (ADR 0030); last, entities by
type.

The project section says what each project is for, what it can do and what it is made of. An
index of several projects (a workspace of repositories side by side, ADR 0026) says it of each
under a heading of its own: the project's name, at the size of body text, not in the capitals
of a label. What its infrastructure provides is a list of the directories its environments call
into, each with a chip of the type per group of what it declares, and is introduced as worked
out from records, not stated. What is not recorded is a notice that says what to write, and
where, for it to be.

When the index records features (ADR 0029), the order changes: what the system is (the
generated summary and what the READMEs say), then **roughly how it is built**, then **what it
does**, a map of features, then how it is built in full, and only then the repositories (ADR
0030). Roughly how it is built is a list of at most five lines, from where a request enters to
what supports the rest (`.architecture-brief__lines`), each a label in bold and the keys of the
components in code, and the drawing of the components small (`.diagram-thumbnail`: the same
drawing, at the width of the column and at most 15.5rem high), with a link to the whole.

The map is a card for each feature the users of the service reach (`.feature-card`), grouped
by category under a heading, laid out in as many columns as fit, the categories in the order the
command line gives (ADR 0030). The features of operators follow under a heading of their own
(`.feature-operators`), as cards (ADR 0032). Every card has a line under its name that says
whether a model confirmed what it is (the mark of an inference), has not yet been asked, or the
rules could not decide it (the mark of unknown). What is not a feature a user reaches is folded under a heading of its own
(`.feature-technical`, a `details`), by its kind (ADR 0031): how features work inside (only
those no feature is recorded for), rules across features, procedures, technical and
non-functional documents, each a list of names with their categories. A mechanism whose feature
is found is a part of that feature's card, with a chip. A feature the rules could not decide
has a line with the mark of unknown under its name; one a model judged has the mark of an
inference, and if the model judged it to be something else it is listed under that kind with
what the model wrote. A card is compact: the feature's name,
the first sentence of its generated description when there is one (with its mark and its
citations), and one line in the muted ink of what it has, naming only the kinds it has some of
(screens, endpoints, menus, commands, parts, the components named). Folded under "details":
its categories, its generated description or a notice that there is none, then four rows, each a
label in the muted ink above its value: where a user reaches it (each entry with a chip of its
kind), its parts, its documents (a chip for requirements or design, the section, its locator)
and the components its documents name, with the mark of an inference. A row with nothing in it
says "not recorded". What is not known about a feature is a fifth row of its claims. A card has
the dashed left edge of an inference, the same as generated text. The project section is then
titled for the repositories, and what the READMEs list is "what the repository holds and how to
use it".

Since ADR 0037 the Overview with features goes on, after roughly how it is built, with **the main
flows** (`.flow`; since ADR 0038 the flows of the service only, those of the features a user
reaches first, the procedures of operations folded under `.flow-operations`, a long step shown to
its first clause and opened whole, eight steps and the rest folded under `.flow-steps__more`, a
flow worked out from the components marked as an inference): a box with the solid left edge of a confirmed record, its name after its
feature, its file, and its steps as a chain of boxes (`.flow-step__box`) joined by arrows in the
faint ink, each opening with its number, which is the link to its line; under it, with the mark of
an inference, the components it passes, in code. Then the features, **why** (each decision with
its reason on a line of its own in the muted ink), the environments, **the terms**
(`.glossary`: a term in bold above its definition and its line, in as many columns as fit), where
to look and about the index. The records themselves (the components in full, the repositories,
every decision, the gaps, the structure, the kinds) are folded under **the records**
(`details.records`), a heading at the size of a section title below a rule. A term a flow uses is
a link with a dotted underline (`.term-link`) whose title is its definition.

Where things stand (ADR 0077): the Overview, and the first page of the wiki under its title,
open with five counts side by side (`.status-cards`), laid out as the counts of the legend (one row
of equal cards, three to a row when narrow; ADR 0077), each a card that is a link: the decisions
recorded, the proposals not decided, the disagreements, the records the last run made or changed
(with when it was, small and muted below) and the unknowns a document could fill (with how many
unknowns there are). A card is a count of records, not a record, so the wiki may show it. The
page of what is open (`#/gaps`) lists each conflict, proposal and unknown as a record, then its
decisions, its open tickets and its lines on rows of their own (`.audit-row`), each led by a
label; a row with nothing says so in the muted ink.

Since ADR 0084 the card of what changed counts the records new or changed since the index before,
and on a first index says "First" with the sentence that it is the first index instead of a count.
Under the cards, each disagreement, proposal and unknown a person can fill (the first three of each)
is a line of its own (`.status-lines`): its kind as a link to its section, then the record as a
statement with its status and lines on the Overview, or as a sentence with the marks of its lines in
the wiki, which shows no card of a record. A comparison of environments whose directories hold files
of values no source reads opens with a `.callout` (`data-unread-value-files`) that names them.

### Places and environments

Where an entity is (the directory of its evidence) is a small monospaced label beside its
name, in the style of a locator, and is part of a link when another entity has the same name.
The comparison of environments is a table: a column per environment, a row per setting, and in
each cell first a line that says what the records of that environment come to (set there, not
set there and what the declaration says, not declared there), then the statements that set it,
nearest the source first. A row that differs has a band of the accent on its left and a chip; a
setting declared in only some environments has a chip that names them, and is listed apart on
the page of a family (ADR 0025). In a cell, a statement's mark stands above its
words and its locator below them.

### Long lists

A list longer than a page is a page of 50 with the way to the pages before and after it; the
decision log is 20 to a page. What would hold hundreds of entities is a closed part with its
count, drawn when it is opened.

### An entity (Deep Dive)

A trail from the Overview through what contains the entity. Then the entity: its kind above
its name, its mark, its description, its facts as a list of terms, its evidence. Then what is
said about it, grouped by how it stands, what it is connected to, the diagram around it, the
bounded walk (Deep Dive) with its gaps and where it ends, and the Context Bridge.

### Structure diagram

Boxes in columns by distance from where the diagram starts, on a faint grid. A box has a band
in the colour of its type (the domain's hint), the shape of its status, the name and the type;
its edge is the line of its status, and the starting point has a heavier edge. An edge is drawn
in the colour and the line of its status. Its type is written just above the line where the
line enters a box, at the end where fewer lines meet: lines that leave one box together run
over each other near it, and a label at the middle of a line would be written over the others.
Below: the key to the lines, and what a limit cut. The diagram scrolls inside its frame; its
boxes are links and take the keyboard.

A page written with an icon pack of the reader's own (`atlas explore --icons`, ADR 0020) draws
the icon of an entity's type 20 px square after the band, hidden from a screen reader: it says
the type again, never a status, and no icon is part of the page otherwise. The same structure
for draw.io (`atlas export --format drawio`) uses the lines and colours of the light scheme.

### Search

The field in the bar is the search. The page lists what was searched for and the hits, best
first, as cards: the entity as a statement, where it matched, and the claims that matched.

### The panel of questions

Served by `atlas serve`, a column beside the page on a screen of 80rem or more, below it on a
narrower one, kept as the page changes (ADR 0048). Beside the page, its edge is a separator a
viewer drags, or moves with the arrows, Home and End, from 288px to what leaves the page 640px
(at most 960px); it is tinted with the soft accent under the pointer, while dragged and with the
focus, and the width is kept by the browser (ADR 0052). Its title, a note that an answer is an
inference, the threads, the thread shown, then the field and Ask (primary). The threads are New
thread, then one row each: the first question, cut to the width, the one shown on the soft accent
in bold, "waiting for its answer" muted while it waits, and a small Delete. While an answer is
written, the sentences checked so far are shown with a muted note that the rest is coming.
An answer has the frame of generated text, and opens with the inference badge and the model that
wrote it; each sentence ends in `[n]` marks that lead to the record of the lines; the sources
follow, numbered, as locators, each hanging from its number;
what the check left out is said last, muted, and a partial answer says so after it. A source
carries a chip of what its document is (a study, a requirement, a design, operations; ADR 0050).
The sentences of an answer are one paragraph, a repeated subject said once; an answer of which
nothing could be checked says so, apart from one no record answers (ADR 0051). No new colour. In the page of a file, the panel is
a small note in the bottom corner, closed, which says that `atlas serve` answers questions.

### How fresh the page is

Under the bar, one line in muted text at the size of notes (ADR 0073): when the index was written,
to the minute in UTC, and for each source what it was read at, its ID in the data face (a commit
cut to 12 characters, "with changes not committed" when a file differed) or, for a remote source,
when it was fetched. When documents changed since, a band under that line: the ground and the
dashed left edge of an inference (`--inferred-soft`, `--inferred`), text in ink, saying how many
and what brings the page up to date (the commands, on a page that is a file). While `atlas serve`
indexes, or when its run failed, or when the page hears nothing from it, the same band stands
above the bar, across the page, and is gone when there is nothing to say. No new colour.

### Context Bridge

A panel at the end of an entity's page, set apart as the one place where something leaves the
page. A note says what the prompt will carry. The question, the main action, then the prompt in
a well with its length and the action to copy it.

### Learning mode

The bar has a list of modes: Explore, which is every page above, and Learn (ADR 0012). Learning
mode has the frame every page has: the bar, the list of sections, the text column, the foot. Its
screens are built from the same parts, which is why they are in the style sheet as parts and not
as pages:

| Part                          | In the style sheet or the views    |
| ----------------------------- | ---------------------------------- |
| a card                        | `.card`                            |
| the main and the plain action | `.button--primary`; any `button`   |
| a field with its label        | any `input`, `textarea`, `label`   |
| a note beside the content     | `.callout`                         |
| a share of a whole, as a bar  | `meter()` in `views/common.ts`     |
| a small label                 | `.chip`, `.label`                  |
| a page that opens with a name | `headView()`, then `sectionView()` |
| a record with its status      | `statementView()`, `badge()`       |

A choice among options is a `label` around its radio button; the style sheet lays that out
wherever it occurs. A question about a record shows the record's status with the same mark as
everywhere else. Right and wrong are not statuses of a claim: they are said in words, and do not
use the five status colours.

There are two screens.

- **Learning** opens with what it is and a note on where the answers are kept. Then the four
  levels as a table: how many questions of each are mastered, being learned, missed, changed and
  new, the share mastered as a bar in the accent, and a way to a question of that level. Below
  it the main action, the next question, with why it is next as a chip. Then what the learner
  does not know yet, one row for an entity at a level: what kind of gap in words, the level as a
  chip, the entity, its questions. Then what is not asked, as counts.
- **A question** is a card: the question in the weight of a heading, what is given as a list of
  terms, the options as choices, how sure the learner is, and the main action. Level, kind and
  difficulty are chips above it. Nothing in it has a status mark, because nothing in it is a
  statement yet; a note below says so. Once answered, the action gives way to what the answer
  came to: right or wrong in words, the answer, why, and the records it rests on as statements,
  each with its mark and its locator. What is unknown or disputed about the same entities
  follows, with its own marks. The way on is the main action.

### Wiki

The mode where the explorer opens when the data document has a wiki (ADR 0039). It is read, not
scanned: one column of text of at most 46rem at 1.0625rem with a line height of 1.9 (Japanese at
`line-break: strict`), headings that divide it with a rule below, the contents of the wiki on the
left from 64rem up (above the text below that), the current page marked in the accent. A page has
its title with its number, the files it rests on and the note that its prose is generated in two
closed boxes (the note dashed, in the colour of an inference, opening with its shape), then its
sections; a section or a paragraph a model wrote has the frame of generated text in the margin. The number of what
a sentence cites is superscript in the accent; no sentence carries a badge, and a page shows no
card of a record. A figure is as wide as the column, on the paper with the grid of the structure
diagram, scrolling sideways when it is wider; its caption says what it is drawn from. A box that
has the focus has an edge of 3 px in the accent.

The drawing of the system has a row for each layer, named on the left, its boxes side by side,
four to a line, on a band of the sunken colour; the supporting parts last, in a dashed frame,
without arrows. A box is the label in bold and, small and faint below it, what the label says under
its line break or the name of its resource; boxes of users and of systems outside are on the soft
accent. A drawing by resource (ADR 0077) is drawn the same way, a box for each resource, labelled by its
name with the key of its part below; its supporting resources are drawn on the Overview too, and
its caption says it is drawn by resource. Arrows are the muted ink with a head; an arrow worked out from the records is dashed. Its
words sit on the paper colour where no other words or box are. A sequence has a box for each
participant at the top, a dashed line down from it, and a numbered message for each step. Only the
tokens of the table above are used.

## Language

The explorer speaks English and Japanese (ADR 0019). Every word it says in its own voice is in
one catalogue, `packages/explorer/src/i18n/` (`en.ts`, and `ja.ts` of the same shape); what
comes from a source is shown as it was written, in whatever language it was written. A view
takes its words from the lookup it is given (`lookup.words`) and never writes a sentence of its
own. `test/i18n.test.ts` renders every page of every fixture in Japanese and fails on a Latin
word that is neither from the data document nor a name.

The page is shown in the language that its address asks for (`?lang=ja`, which is not kept),
else the one the viewer chose with the switch, else the first of the browser's languages that
the explorer speaks, else English. The switch is at the end of the bar: two buttons, each
language named in itself, the current one pressed. A choice is kept in the storage of the
browser under `context-atlas:language`, the same for every explorer file, because it is the
viewer's and not a project's. A browser that refuses storage keeps the choice for as long as the
page is open. The language is set on the root and on the page (`lang`), so that a screen reader
reads each in its own voice.

The marks of a status are the same in both languages; only the word changes. In Japanese the
six words are 確定した事実, 確定した決定, 提案, 推測, 矛盾 and 不明: none is part of another,
and the two confirmed statuses share their first word as they share their colour.

## Accessibility

- Contrast as above, in both schemes, tested on the tokens and in the browser on what is drawn.
- Every control is reached and used with the keyboard, in the order of the page. The focus ring
  is 2 px of the accent, 2 px off the control. The first control of a page skips to the text.
- After a change of page the keyboard is at the name of the new page.
- Landmarks: banner, navigation (modes; sections; trail), main, contentinfo. One `h1` per page.
- A diagram is a group with a name; each box is a link named with the entity, its type and its
  status.
- No information is in colour alone, and none in motion.
- Text reflows at 320 px without scrolling sideways. Only a diagram, a table and a long
  identifier scroll, each inside its own frame.

`tests/e2e/visual.e2e.ts` checks these in a browser for every screen, scheme, width and
language.

## HTML-in-Canvas

The [HTML-in-Canvas proposal](https://wicg.github.io/html-in-canvas/) lets a canvas draw its own
child elements (`<canvas content="drawable">`, `drawElementImage`), which stay in the
accessibility tree and take events. It is not used. It was looked at for three things.

1. **Cards as real HTML inside a zoomable diagram.** Elements that can be zoomed and still be
   read by a screen reader do not need a canvas: the diagram is SVG, its boxes are links, and a
   diagram is cut at 40 entities by design (ADR 0009, section 3). A canvas would be a second way
   of drawing the same thing, to be kept equal to the first, for no difference a reader sees.
2. **A map of a whole large index**, drawn as marks by the canvas with HTML only for the few
   boxes in view. This is where the proposal would earn its place, and it is not this page: the
   bound is a principle here, and nothing has been measured on an index that needs more.
3. **A picture of the diagram to copy.** Under the page's policy an SVG cannot be turned into an
   image the usual way (that needs `img-src`), and `drawElementImage` could. But no reader has
   asked for a picture, and a picture can also be drawn with plain canvas calls in every
   browser.

What was checked: the Chromium the browser tests run (159) has the interface without a flag
(`canvas.content === 'drawable'`, `drawElementImage`, `requestPaint`, `updateElementGeometry`);
no other engine is named by the proposal. To revisit when a diagram must hold more than SVG
draws well, or when a picture of a diagram is wanted. Either would be an addition where the
interface exists, with the SVG diagram staying what every browser gets.

## Pictures

`tests/e2e/tour.ts` writes pictures of every screen of the wiki, the Overview, an entity, search,
Learning and the panel of questions with an answer, in both languages, both schemes and two
widths, from the big-picture fixture served with the fake model (`node tests/e2e/tour.ts <out>`).
They are what ADR 0053 was looked at with; nine of them, before and after, are in
`docs/screenshots/design-0053/`.

`docs/screenshots/before/` is the explorer before this design, `docs/screenshots/after/` is the
explorer now: nine screens (Overview, structure diagram, entity, Deep Dive, search, Context
Bridge, and of Learning the page of the mode, a question and an answer) in the light and the dark
scheme, at 1360 px and at 390 px, on the synthetic AWS fixture. The before pictures are of the
six screens there were then. They are for people to look at and are not compared by a test:
text is drawn differently on every machine.

To write them again (needs `cwebp` for the last step, which keeps the same pixels in a fifth of
the size):

```sh
ATLAS_VISUAL_SCREENSHOTS="$PWD/docs/screenshots/after" pnpm e2e
for f in docs/screenshots/after/*.png; do cwebp -quiet -lossless -z 9 "$f" -o "${f%.png}.webp" && rm "$f"; done
```
