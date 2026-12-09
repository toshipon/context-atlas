---
id: adr-0152
date: 2026-11-30
---

# ADR 0152: Search ranks the decisions before the notes for a reader, without the generic words of a query

- Status: proposed. The owner asked for it after the sixth interviews of 2026-11-30 (V3: "検索の
  順位"), and has not reviewed this record. It changes ADR 0074 (how search ranks) and ADR 0095
  (the sections of documents in search). No core principle of `docs/architecture.md` changes.
- Date: 2026-11-30
- Changes: ADR 0074, 0095.

## Context

Five people used `atlas` on `main` at `0dbe466`, on Context Atlas itself (`atlas init
--ignore-fixtures`).

- `atlas search "文字列"` put two sections of `docs/measurements/learning-0090.md` and
  `learning-0097.md` first and second (58.4 each); ADR 0019 came third at 7.6, and the decisions
  and `internal/jstext` were not in the first ten. The two sections are lines of a note that say
  文字列 in their headings; the decisions say "string".
- `atlas search "全角と半角の扱い"` was searched by 全角, 角と, と半, 半角, 角の, の扱 and 扱い. The same
  two sections came first by the pairs of の扱い, and ADR 0019 was not shown.
- `atlas search "障害"` put a script, two logs of a run and two tests in the second to the sixth
  places.

## Decisions

1. **The generic words of a query are taken out before it is read.** の扱い, の扱, 扱い, について,
   の方法, の仕組み and とは say nothing of what is asked; a query of nothing else is searched as it
   is. The other pairs of characters that cross a particle stay terms: on the Japanese fixture
   a record that says "ログの保存" whole is found by them, and taking every such pair out put two
   fewer of its twenty queries in the first five (17 against 19) and one fewer first.
2. **For a reader, a part of a document, a test, a script and a log count a tenth.** A hit of a
   section of a document (`sections:section`), or of a file whose path is a test, a script
   (`.sh`, `scripts/`), a log (`.log`) or what a run wrote as evidence (`*-evidence/`), has its
   score multiplied by 0.1 before the hits are ranked and those far below the best are left out.
   The decisions, the settings, the claims and the documents a project is described by come first.
   0.25 was tried first: the two sections above still came first for 文字列 (14.6 against 6.0).
3. **Only what a reader chooses from is ranked so.** `atlas search`, the `search` tool of `atlas
mcp` and the explorer (`packages/explorer/src/search.ts`, held to the Go code by
   `tests/integration/explorer-conformance.test.ts`) set `SearchRequest.ForReader`. The seeds of a
   context are chosen without it: a section is a cheap seed, and with the weight the seeds of the
   curated question q06 of M4 ("Which traffic may reach the orders database?") took a setting in
   place of the section of the runbook, and the budget no longer reached the security group.
4. **Four groups of the vocabulary**: 文字列 and string, 全角 and full-width, 半角 and half-width,
   タイムアウト and timeout.

## Consequences

- On Context Atlas itself, 文字列 finds ADR 0070, ADR 0095, `internal/jsonx` and `internal/jstext`
  first; 全角と半角の扱い finds the capability of ADR 0019 and its section; 障害 finds ADR 0038,
  0085, 0102 and 0070 first.
- The Japanese fixture finds all twenty of its queries in the first five (nineteen before) and
  sixteen first, as before. The large project finds 19 of 21 in the first five when the answers
  are grouped (18 before), and the same 18 and 9 otherwise. M13 closes a gap of the AWS fixture
  and two of the code fixture (`testdata/built-index-gaps.json`). M4 is unchanged.
- The recorded outputs of the command line change for the searches whose order changed, and for
  the explorer page and data documents, which hold the new groups of the vocabulary.
