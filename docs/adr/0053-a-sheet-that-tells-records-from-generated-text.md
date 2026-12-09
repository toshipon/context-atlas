---
id: adr-0053
date: 2026-11-29
---

# ADR 0053: A sheet that tells records from generated text

- Status: proposed. The owner asked for the design of the explorer to follow what the product is;
  this ADR is what was looked at, what was decided and what was left. Nothing in it changes a
  principle of `docs/architecture.md` or of `docs/design.md`; it adds to the second.
- Date: 2026-11-29
- Builds on: ADR 0009 (what the explorer may state), ADR 0019 (two languages), ADR 0027 and 0034
  (generated text), ADR 0039 (the wiki), ADR 0048 and 0052 (the panel of questions).

## Context

The owner asked to make the design "fit the concept of the app". The concept, in the words the
repository already uses: Context Atlas is a local-first platform for understanding complex
projects (README); every assertion has a status and evidence (AGENTS.md); generated text is never
evidence and is shown apart from the records (ADR 0027, 0034); the explorer is "an atlas: a
reference a reader trusts because every mark on it means one thing, and because it says where it
stops" (`docs/design.md`). It is read like a wiki (ADR 0039), drawn as a system in its context and
its containers (ADR 0045), and asked questions (ADR 0048).

Every screen was pictured before anything was changed: the wiki (its overview, the drawing of the
system in its context, the page of the architecture and its containers, a flow), the Overview, an
entity, search, Learning and the panel of questions with an answer, in English and Japanese, in
both schemes, at 1440 and 390 px: 80 pictures of the synthetic big-picture fixture, by
`tests/e2e/tour.ts`. What they showed, held to the concept:

1. **Generated prose looked like the records.** On a page of the wiki the sections a model wrote
   (the service, layer by layer, a feature's summary) and the sections the records give (the list
   of features, who uses it, the drawing) were set alike. The only sign was a closed note at the
   top. An answer in the panel had the badge of an inference at its top and nothing around its
   sentences, while the generated summary of the Overview already had the dashed edge of an
   inference. Three ways of saying the same thing, one of them nearly silent.
2. **A slant for "not confirmed".** A link to an entity that is not confirmed was set in italic,
   and "no evidence" too. Japanese has no italic: the browser slants the glyphs, which reads as a
   fault, and the name of the project in the bar (an inference) was the most visible case. The
   line of a status (solid, dashed, dotted) was already the page's vocabulary for this.
3. **The number of a section broke from its words.** In the list of sections a title on two lines
   carried its number with it ("0" over "5" beside "Context Bridge (質問用のプロンプト)").
4. **A card of search squeezed its words.** The locator took the third column of the row, up to
   26rem, so a description of twelve characters broke over two lines while half the card was empty.
5. **Prose too wide.** The column of the wiki (46rem at 1.0625rem) holds about 42 Japanese
   characters a line and about 95 Latin ones, above what reads well (around 35 to 40, and 60 to 75).
6. **Drawings on a blank card.** The structure diagram stands on a faint grid, as a sheet of a
   survey does; the drawings of the wiki stood on the plain surface. In the dark scheme the grid
   token is darker than the surface and would not show there at all.
7. **The keyboard in a drawing of the wiki.** A box of the drawing is a link and takes the focus,
   but the ring of the focus around an SVG link is drawn around its bounding box, through the
   lines; the box itself did not change.
8. **Sources of an answer.** A source's chip fell under its number, so the list did not read as a
   list of numbered locators.

What was looked at and found sound, and kept: the tokens (paper, ink, one accent and five colours
of how a record stands, chosen in OKLCH for separation under colour blindness and held to WCAG AA
by `packages/explorer/test/design.test.ts`); the two stacks of system fonts with the Japanese
faces first on a page in Japanese, strict line breaking and phrase breaking of headings; the scale
of space of 4 px; the six shapes of a status; motion only under `prefers-reduced-motion:
no-preference`. A switch of the scheme was not added: `docs/design.md` says why there is none.

## Decisions

### 1. Colour

No token changes. The sheet stays a printed survey in the light scheme (paper `#f6f4ee`, ink
`#18212b`, a chart blue `#1a4f8b` as the one accent) and a chart read at night in the dark one. A
status keeps one colour everywhere it is drawn: a mark, the edge of a box, a line of a diagram, and
now the underline of a link (decision 3) and the edge of generated text (decision 2). Words are
never set in a status colour.

### 2. One frame for whatever a model wrote

A custom property, `--generated-edge: 3px dashed var(--inferred)`, is the left edge of generated
text, and every place that shows such text uses it: the generated summary and explanations
(`.explanation`), every part of a page of the wiki that a model wrote (`[data-generated='true']`),
and an answer of the panel (`.chat__answer[data-found='true']`). Dashed is the line of an
inference, and the colour is its colour, so the frame says what the mark says, without a badge on
every sentence (the wiki carries none, ADR 0039).

In the wiki the edge stands in the margin, so the text keeps the column of the page; below 40rem
it is inside the column, as the margin is the edge of the screen. A paragraph that is a link to a
page followed by a sentence a model wrote is framed as a whole: the link is the way to the page,
not a claim. The note at the top of a page keeps its place and its words and starts with the shape
of an inference, so the note and the frames below it are read as one key.

`packages/explorer/test/design.test.ts` holds the three selectors to the property;
`packages/explorer/test/wiki.test.ts` holds every generated sentence of every page of the
big-picture wiki inside something marked as generated.

### 3. No slant: a link is underlined in the line of its status

Nothing is set in italic. A link to an entity that is confirmed is upright with no line under it
until the pointer is over it; one that is not has an underline in the colour and the line of its
status: dashed for an inference and a conflict, dotted for a proposal and an unknown, as the edge
of the entity's box in a diagram. "No evidence" is set in the faint ink. A test fails on `italic`
or `oblique` in the style sheet, and holds the underline of each status to `LINE_BY_STATUS`.

### 4. Type and measure

The faces stay those of the system; nothing is embedded or fetched, so the page is one file that
opens from disk. The monospaced face stays for what is copied exactly (identifiers, paths,
locators). In the wiki, prose (paragraphs, lists, the glossary) is held to `68ch` and, on a page in
Japanese, to `38em`, about 37 characters at the page's spacing; headings and figures keep the full
column. Line heights are unchanged (1.9 in the wiki, 1.75 for Japanese elsewhere).

### 5. Space and the grid of a sheet

A figure of the wiki stands on the paper with the same grid as the structure diagram (1.5rem, the
`--grid` token, scrolling with the drawing); its boxes keep the surface colour and its layers the
sunken one. The paper is the ground because the grid shows on it in both schemes. In the list of
sections the number is a column of its own, so a title that breaks keeps its number on its first
line. In a card of search the locator goes under the words from 64rem up, and the words keep the
width of the card.

### 6. Parts

What changed among the parts of `docs/design.md`:

| Part                        | Now                                                                         |
| --------------------------- | --------------------------------------------------------------------------- |
| the frame of generated text | the dashed edge of an inference, `--generated-edge`, in three places        |
| a link to an entity         | underlined in the line and colour of its status unless confirmed; no italic |
| the sources of an answer    | each hangs from its number; its chip follows its locator                    |
| a box of a wiki drawing     | its edge thickens in the accent with the focus, as under the pointer        |
| a figure of the wiki        | on the paper, with the grid of a sheet                                      |

### 7. Accessibility

Contrast is unchanged in its tokens and still measured on what the browser draws
(`tests/e2e/visual.e2e.ts`). The underline and the frame are marks, in status colours that are 3:1
or more on every ground (the token test). A box of a wiki drawing shows the focus by its own edge,
3 px of the accent, and the ring around the link is not drawn. Nothing new moves.

## Consequences

- The explorer page changes, so its size and hash in the recorded outputs of the command line are
  written again (`go test ./internal/cli -run TestCommandLineEqualsTheReference -accept`).
- `tests/e2e/tour.ts` writes the 80 pictures again. Nine of them, before and after, are kept in
  `docs/screenshots/design-0053/` (lossless WebP), for a person to look at; no test compares them.

## Not done

- Code spans written in a source (`` `spot-fx-feed` ``) are shown with their backquotes in the
  wiki and in descriptions. Setting them as code would read the text of a source as markup; that is
  a decision about what is shown of a source, not about the design, and is left for the owner.
- The generated summary of the Overview repeats the mark of an inference on each of its sentences.
  It is kept: each sentence there is a statement with its own citations, listed as statements
  are.
