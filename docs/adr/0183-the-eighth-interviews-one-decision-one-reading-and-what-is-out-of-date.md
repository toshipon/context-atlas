---
id: adr-0183
date: 2026-12-03
---

# ADR 0183: The eighth interviews: a decision said once, one reading of a setting, and what may be out of date

- Status: proposed. The owner asked for it (A3 of the eighth interviews, 2026-12-03: 小林, 田中,
  佐々木, 中村, 山本) and has not reviewed this record. Decision 5 changes how ADR 0011 answers a
  call it cannot run, decision 1 changes decision 4 of ADR 0180 where no summary is written,
  decision 7 changes decision 6 of ADR 0180 for the link of a project, and decision 8 changes what
  ADR 0077 says bears on a decision record. No principle of `docs/architecture.md` changes: what a
  comment says stays an inference, nothing is evaluated, and nothing is sent unless a run names it.
- Date: 2026-12-03
- Builds on: ADR 0011, 0019, 0060, 0077, 0083, 0096, 0112, 0172, 0176, 0180.

## Context

On a Japanese page a decision record was said three times, twice as 原文（英語）「…」, and the
decision of a setting as 「… の決定：原文（英語）「…」」; #/gaps of this repository quoted English in 77
rows, each of 99 proposals listed with the same five decisions (the decisions whose records name
every proposal). A reason that may be out of date was said by context, inspect and the wiki, not by
#/gaps, status or diff, and a comment that says to keep a flag on next to a value that is false was
said nowhere. Page 6 of the wiki said dev had no `log_retention_days` where the module's default 30
applies, and the page of `enable_overseer` in prod said dev did not declare it. The Markdown of the
wiki said "the sources changed" on 19 pages, naming none, also where no cited line changed. A comment
next to a value was shown as 原文（英語）「A comment on … says: …」; with `--lang ja` a call of `atlas mcp`
without a required argument stopped with -32603; a usage of impact and the notice of the map of
features were English. The explorer named the family of a box `containers` where the wiki said
コンテナ, and only it marked a contradicted box. `serve --lang ja` opened its pages in English, and two
projects registered without `--name` had the same link.

## Decisions

1. **A decision once, the reader's language first.** Where a decision record or the decision of a
   setting is shown and no line of `summarize --kind decision-line` is in the language of the page,
   its heading and its recorded state are said first (「ADR 0003: …（承認済み（accepted）の決定）」) and
   an English source is folded under them, open on an English page. The title of a decision record
   is a name and is not marked as the original. The page of a decision record does not repeat its
   decision as its own claim or as the claim of the setting it decides.
2. **What may be out of date, listed.** #/gaps has a section of the reasons that may be out of date
   (ADR 0176) and of the comments next to a flag that read as the other of its value
   (`query.CommentsAtOdds`, `audit.atOdds`, said "要確認": it is read from the words of a comment, an
   inference). `atlas status` counts both when there is one. A snapshot keeps a keyed hash of the
   lines of the comment next to a value (`commentHash`), and `atlas diff` marks the change of a
   value whose comment is what it was (`staleReason`). Setting a value back to what its comment was
   written next to is no new reason out of date.
3. **One reading of a setting.** An environment that calls a module without an argument has the
   default of the module's declaration (`fromModule`), on page 6 of the wiki and on the explorer,
   by the same rule in `internal/wiki` and `packages/explorer/src/compare.ts`, held to each other by
   `tests/integration/environments-conformance.test.ts`; the ground truth of the multi-environment
   fixture says it by hand.
4. **Which sources changed, where.** An explanation names as changed only the files of lines it
   cites (`agent.ChangedSources`); a page of the wiki, in the explorer and in its Markdown, says that
   its sources changed only when one did, and names it. The README of the wiki says how that differs
   from what `atlas status --changes` counts.
5. **The words of a refusal.** A call of `atlas mcp` whose arguments the tool refuses, or that names
   an entity the index does not hold, is an error of the parameters (-32602): its message is the
   server's own words in the language of the run, the same whatever was sent, and what was sent and
   what was wrong with it are in `error.data`, so nothing an agent sent stands outside the data.
   A comment next to a value is said by a pattern of both tables (`comment-says`), its words the
   source's.
6. **The drawings agree.** Whether a record or a part of it is contradicted is decided once
   (`core.Graph.Contradicted`), kept on a box of the wiki (`contradicted`) and marked by the
   explorer, the Mermaid of the wiki and draw.io (both levels). The family under a box is said in
   the words of the page.
7. **A server's language, a project's link.** `serve --lang` is the language its pages open in
   (`language` in the data document and `<html lang>`), after the address and the viewer's switch.
   A link to a project says the name it was registered under, else its ID; the name its documents
   give is the link's title.
8. **What bears on a proposal.** A decision record is borne on by the decisions it names, not by a
   record that names it; a decision every disagreement or proposal of a section shares is said once
   at its head. The page of a file does not say a description that only names the file.

## Consequences

- Tests that fail without these decisions: `packages/explorer/test/` (`decisionline`, `audit`,
  `multienv`, `wiki`, `resources`, `projects`, `i18n`, `filepage`, `sentences`),
  `internal/cli` (`TestARefusedCallIsToldInJapanese`, `TestStatusAndDiffSayAReasonMayBeOutOfDate`,
  `TestTheWikiNamesTheSourcesThatChangedOnlyOnThePagesThatCiteThem`,
  `TestThePagesOfAServerOpenInTheLanguageItWasStartedWith`), `internal/query`
  (`TestACommentAtOddsWithItsValueIsToBeChecked`, `TestAProposedDecisionIsBorneOnOnlyByTheDecisionsItNames`),
  `internal/mcp`, `internal/wiki`, `internal/drawio` and `internal/integration`.
- The recorded outputs change only in the size and the hash of the explorer.
- What a comment reads as is matched by a few words of English and Japanese (on, enabled, オン,
  有効 and their opposites); a comment that says both, or neither, is not listed.
