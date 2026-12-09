---
id: adr-0054
date: 2026-11-29
---

# ADR 0054: The sheet of a survey

- Status: proposed. The owner looked at the result of ADR 0053 on a real project and found it
  hardly changed; this ADR is the second step, a change a reader sees at a glance. Two parts are
  flagged for the owner: identifiers quoted in backticks are now shown as code wherever a sentence
  is shown (decision 4, the question ADR 0053 left open), and the bar has a ring of focus in its own
  ink rather than the accent (decision 7).
- Date: 2026-11-29
- Builds on: ADR 0053 (one frame for generated text), ADR 0039 (the wiki), ADR 0019 (two
  languages), ADR 0009 (one file, nothing loaded).

## Context

ADR 0053 fixed what was wrong and kept the look: the same white bar, the same headings, the
same plain cards. Held to the words of the product (a local-first map of a complex project, every
statement with its status and evidence, generated text apart from the records), a newcomer
opening the explorer still saw a generic document viewer. Nothing said "atlas" but the name; the
overview of the wiki began with its title and a closed box, not with what the project is or how
to read the marks; the band of generated text was a dashed line in the margin; a citation was a
bracketed number; an identifier in a sentence was set in the monospaced face, louder than the
words around it.

Pictures of every screen (`tests/e2e/tour.ts`) were taken on the main branch before anything was
changed, on this repository itself (a code project with no drawings) and on the synthetic
big-picture fixture (a service with its context and its containers drawn).

## Decisions

### 1. The bar is the title block of a sheet

The bar is set in the ink of the map (`--chrome`, a deep navy in the light scheme, a lighter one
in the dark), its words in `--chrome-ink`, under a double rule like the neatline of a printed
sheet. Faint contour lines (`--chrome-line`) ring the mark of the atlas at its left. The mark is
drawn again as a globe in graticule (outline, meridian, equator, two parallels) with the needle
of a compass through it, and the name of the product carries a line under it that says what it is
("A sourced map of the project" / 「出典つきのプロジェクトの地図」). The current mode is a tab
underlined in the bar's ink. Beside the page, the panel of questions opens with a title block of
the same colour and height.

### 2. The overview of the wiki opens with a legend

Above the title of the overview is the legend of the map (`.atlas-legend`): a north arrow and
"the map of this project" with the project's name; what the service is in one line (the first
sentence of the generated summary, with the shape of an inference, or else what the project's
own document says, never what the command line wrote in its own voice); how much the wiki holds,
each a count of what its records hold (features, main flows, parts, systems outside, files cited;
a count of nothing is left out); and the key: the six marks of a status and the band of generated
text. Its marks are drawn as in the foot of every other page, without the badge of a record, so
the wiki still shows no card of a record (ADR 0039). Contour lines (`--contour`) lie faintly in
its corner.

Seen on a real project, the legend asked for three changes, made after the first version:

- **Parts by their names alone.** A part is named as the drawing names it, without what its box
  says under the name or how many it stands for; a box named by its kind whose parts are all one
  product is named by that product (a cache of two Redis is "Redis"). Two of each layer, eight at
  most, then "read more" and the link to the page of the architecture, where the rest is.
- **The counts agree with the text.** Features count those of users, as the text of the overview
  does ("users reach 15 features"), with those of operators beside the label ("features (5 for
  operators)" / 「機能（運営 5）」).
- **One row of equal cards.** The counts are as many equal columns as there are counts, so none
  falls to a row of its own; below 40rem they are three to a row. `tests/e2e/wiki.e2e.ts` measures
  both, in both schemes, and that nothing scrolls sideways.

### 3. Generated text: a band with a tag

What a model wrote lies on a pale band (`--generated`) with the dashed edge of an inference, and a
section a model wrote opens with a tag: the shape of an inference and "inference · written by a
model" / 「推測・モデルが書いた文」. The band is the same in the wiki, under the generated summary
of the Overview and under an answer of the panel. The dashed edge alone (ADR 0053) was the weakest
mark on the page.

### 4. Type

The faces stay those of the system, nothing embedded or fetched. On a page in Japanese the Latin
letters come from the system face and kana and kanji from Hiragino Sans, Noto Sans JP or Yu
Gothic, in that order: putting a Japanese face first was tried and set Latin words wider, which
broke the drawings, whose boxes are measured for the system face. The name of a page is 2rem and
bold over a double rule; a heading of the wiki has a square of the accent; a section of the other
pages has its number in a box, like a square of a grid, on a rule of the ink.

An identifier quoted in backticks in a sentence, whether a model or a source wrote it, is a chip
in the face of the text at 0.9em on the sunken colour, its height that of the line
(`withCode` in `views/common.ts`, one function where there were two). A backquote without its
pair stays as written. Locators, IDs and paths stay monospaced: they are copied exactly.

### 5. Parts in one language

A citation is a small round tag in the accent on its soft colour, in the wiki and in the panel.
Cards (search, decisions, the roots) have an inner edge of the strong line on their left. The
list of contents and the threads of the panel mark the current item with a bar of the accent on
its left. The labels of the contents and of the sections stand on a rule of the ink.

### 6. Drawings

The boxes of the drawings of the wiki are edged in the muted ink; the box of the system in its
context is on the soft accent with a heavier edge; the boundary of the system is a heavier dashed
line. They stand on the paper with the grid of a sheet (ADR 0053).

### 7. Colour and accessibility

Six tokens are added, in both schemes, in the table of `docs/design.md`, and the test of the
tokens holds the new pairs to 4.5:1: the bar's ink and its muted ink on the bar, the bar's ink on
its rule, and ink, muted ink and the accent on the band of generated text. On the bar the ring of
the focus is in the bar's ink, because the accent of the light scheme does not show on navy;
`tests/e2e/visual.e2e.ts` asks for that colour there and for the accent elsewhere. Nothing new
moves. Below 40rem the line under the name is not shown.

## Consequences

- The explorer page changes: its size and hash in the recorded outputs of the command line are
  written again.
- `tests/e2e/tour.ts` takes `TOUR_PROJECT`, `TOUR_QUESTION` and `TOUR_SEARCH`, so that a project
  already indexed, such as this repository, is pictured as the fixture is.
- Before and after pictures are in `docs/screenshots/design-0054/`.

## Not done

- The fake model writes sentences of the form "X についてここに記述がある"; the pictures show them
  as they are, since they are what the fixture holds.
- The structure diagram of the Overview keeps its own look; only its frame and grid are shared.
