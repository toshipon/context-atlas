---
id: adr-0087
date: 2026-11-29
---

# ADR 0087: The explorer sets the sentences of an answer apart, and says its labels in Japanese

- Status: proposed. It is implemented; the owner has not reviewed it. No core principle of
  `docs/architecture.md` changes: the explorer still names no source system and no domain of its
  own (ADR 0006).
- Date: 2026-11-29
- Builds on: ADR 0019 (Japanese), ADR 0037 (sentences an extractor writes), ADR 0051 (prose),
  ADR 0054 (code in a sentence), ADR 0076 (what to try), ADR 0085 (the same for the command line).

## Context

On 2026-11-29 five personas used the explorer and the panel of `atlas serve` on `main`
(`845d6dd`):

- An answer in Japanese ran its sentences together: "…。 [1]提案中…".
- The sources not connected were listed with nothing to say where to connect them, and an answer
  that found nothing near said only that nothing matched.
- `#/gaps` and the audit said `contradicts`, `part_of` and the other types of relationship in
  English on a Japanese page, and "module.dns は not read from…": the sentence a linker writes
  about a module call it does not read had no Japanese.
- A page of the wiki showed `**set**` as it is written.

## Decisions

1. **Sentences apart.** In the panel, after the marks of a sentence's citations, the next sentence
   begins after a space, in either language, as the command line does (ADR 0085).
2. **Where to connect.** The page reads `adapter` of each kind of `notConnected` (the command
   line has sent it since ADR 0076) and says how to connect it: a source with
   `"adapter": "<adapter>"` in `.atlas/config.json`. The adapter is the server's word; the page
   names no system. When nothing is near, it says where to write what would answer it, in the
   words of ADR 0085.
3. **The types of relationship in the words of the page.** `words.relationship` says a core type
   of relationship (`CoreRelationshipTypes`) in Japanese with the type after it
   (矛盾（contradicts）), wherever a page draws one: a record, a gap, a connection. A type a domain
   adds is shown as it is. English shows the type.
4. **Two more sentences of a linker.** `JAPANESE_PATTERNS` gains the sentence Terraform writes
   of a module call it does not read and the one CloudFormation writes of a nested stack whose
   template it does not read (`module-not-read`, `stack-not-read`), each held to the Go code that
   writes it by `tests/integration/japanese-sentences.test.ts`.
5. **Strong text.** What a sentence marks with a pair of double asterisks is drawn strong, as
   Markdown draws it (`withCode`); a mark without its pair, and what is inside backticks, stay as
   written.

## Left

- The labels of `impact` that X1 changes are said by X1; this adds only the words of the types.
