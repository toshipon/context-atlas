---
id: adr-0094
date: 2026-11-30
---

# ADR 0094: What changed is said by document, and a path names an entity

- Status: proposed. Asked for by the owner after the fourth interviews (2026-11-30, Y4); not yet
  reviewed. No core principle of `docs/architecture.md` changes.
- Date: 2026-11-30
- Changes: the output of `atlas status --changes`; what `atlas impact` and `atlas inspect` accept.

## Context

In the fourth interviews (main at `cb20b35`), two things of the command line stopped a reader:

- After two documents of the AWS fixture were deleted, `atlas status --changes` said "削除 2 件"
  and, under it, "根拠：変更あり 1 件、消えたもの 7 件". Nothing said which document the seven pieces
  of evidence were in, so the reader could not tell how the two counts matched.
- `atlas impact internal/wiki/architecture.go` failed with "インデックスにエンティティ … はありま
  せん": the entity is `file:internal/wiki/architecture.go`, and nothing says that a path needs
  the prefix of its kind.

## Decisions

1. **Each document listed says its evidence.** A document that changed or is gone is listed with
   how much evidence points into it and how much of that is stale or gone:
   `  removed  src:project docs/runbook.md  (evidence: 3 gone)`,
   `  changed  src:project a.notes  (evidence: 1 of 3 stale)`. A document nothing points into is
   listed as before. The line of the totals says they are the totals of the documents above
   ("Evidence, by the documents above: …"). In JSON, each entry of `changed` and `removed` gets
   `evidence` and `stale`; `added` and the totals are as before. Only the documents listed (at most
   `maxListedIDs`) carry counts, as before only they were listed.
2. **A path or a name stands for an ID when it names one entity.** `atlas impact` and
   `atlas inspect` take, for an ID, what a person would type: the ID itself; else the entity whose
   ID, past the kind before its first colon, or whose name is the path given (a leading `./` and a
   trailing `/` are not part of it); else, for a name without a slash, the entity whose last part of
   either is that name (`architecture.go`, the directory of a package such as `wiki`). The first of
   these steps that finds any entity decides: one is taken, several are refused as
   `ambiguous_entity` with the first ten of their IDs. Nothing found is handed on as it was given,
   so the refusals of before (`unknown_entity`, `invalid_request`) are what they were, and the
   recorded outputs of the command line change only in the help, which says
   `<entity-id or path>`. What is matched is the IDs and names of the index; nothing of a source is
   read, and `internal/query` (pure) does it, so no domain is named.
3. **The tools of `atlas mcp` are not changed.** An agent takes IDs from what search returned; a
   person types paths.

## Consequences

- The Japanese of the command line says the counts beside each document
  ("（根拠 3 件が消えた）", "（根拠 3 件のうち 1 件が変わった）") and the candidates of an ambiguous
  name.
- `TestStatusSaysHowTheIndexWasBuiltAndWhatChangedSince` and
  `TestImpactAndInspectTakeAPathOrANameThatNamesOneEntity` hold both.

## Measured

Driven with the binary before (`cb20b35`) and after this record:

| What was done                                                                            | Before                                                   | After                                                                                                                              |
| ---------------------------------------------------------------------------------------- | -------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| AWS fixture, `docs/runbook.md` and `docs/risks.md` deleted, `status --changes --lang ja` | `削除 src:project docs/runbook.md` and a total of 5 gone | `（根拠 3 件が消えた）` and `（根拠 2 件が消えた）` beside them, then "根拠（上の文書ごとの合計）：変更あり 0 件、消えたもの 5 件" |
| context-atlas, `atlas impact internal/wiki/architecture.go`                              | `No entity "internal/wiki/architecture.go" in the index` | the impact of `file:internal/wiki/architecture.go`                                                                                 |
| context-atlas, `atlas impact main.go`                                                    | `No entity "main.go" in the index`                       | `"main.go" names 9 entities: file:cmd/atlas/main.go, …. Give one of their IDs`                                                     |
