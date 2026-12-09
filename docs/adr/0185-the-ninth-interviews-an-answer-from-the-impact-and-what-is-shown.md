---
id: adr-0185
date: 2026-12-03
---

# ADR 0185: The ninth interviews: an answer from the impact, and what is shown of it

- Status: proposed. The owner asked for it (C2 of the ninth interviews, 2026-12-03: 小林, 中村,
  佐々木, 田中) and has not reviewed this record. Decision 2 changes decision 4 of ADR 0182 (ask is
  answered first by the impact, not only handed it), decision 4 changes decision 5 of ADR 0182 and
  the rule of ADR 0176 that a test only of the same package is not looked at first, and decision 1
  changes decision 2 of ADR 0182 (what bears through what depends on the target is said, marked). No
  principle of `docs/architecture.md` changes: every line added says what a record or atlas impact
  says, with its way or its reason; the text of a file read to choose a test or a start is never
  said or sent.
- Date: 2026-12-03
- Builds on: ADR 0063, 0099, 0141, 0151, 0176, 0182, 0183.

## Context

Four people used `atlas` on copies of the AWS fixture (A) and on this repository with its fixtures
left out (B).

- On A, the text of `impact aws_security_group.db --full` said the decision of the backups, ORD-57
  and the disagreement of the runbook; its JSON, and so the tool `impact` of the server, said none
  of them in `bearing` (小林). The context of the same start said 「これについての矛盾：なし」 where
  the impact said one (小林).
- On B, the answer of `ask` to what a change breaks told how a decision came about, the counts and
  the tests to look at first standing outside it (中村); "doctor の index-secrets の規則を変えたら何が
  壊れる？" found no start, and "What breaks if I edit ask.go?" none for the question mark after the
  path. The tests to look at first were chosen by the closeness of their names, and
  `wikilayout.ts` had none (中村). The page of a file did not say what a change of it reaches.
- -32601 and -32700 of a server started with `--lang ja`, `incomplete.resolve` of its impact and
  the gaps of an impact, an ID only, were English (小林, 田中); a comment on a setting whose name has
  a space in it was 「A comment on … says:」 on #/gaps and in inspect (佐々木); the wiki wrote
  「（containers）」 (小林); a comment that says a flag is required, next to false, was not to check
  (佐々木).
- In draw.io the security group was not a box, and a contradicted box said only 「⚠ 矛盾する記述
  あり」, its style giving `strokeColor` twice (小林).

## Decisions

1. **What bears through what depends on it, marked.** A decision, an open ticket or proposal, or a
   disagreement that a path of dependencies other than a mention leads to bears on a change after
   what bears on it directly, each said with the dependents between ("Through
   aws_db_instance.orders → backup_retention_period: Open proposal “ORD-57”…"; `bearing.through` by
   record). A test holds the text and the JSON of every impact of three fixtures to the same records.
2. **What a change breaks is answered by the impact first.** The first sentence of the answer of
   `ask` is what atlas impact counts, three tests to look at first with why, and why the counts are
   a lower bound (`changeImpact.incomplete`); it is said where no record answers, and what a model
   wrote follows under "Besides". A path is the path whatever stands around it; a word written as
   code writes a name that names no record starts from the file of code that holds it most often
   (`start: literal`). A line that quotes what a person said and names them is not sent as an
   excerpt (`a_persons_words`).
3. **A context counts the disagreements its impact reaches** that it does not hold itself, the first
   in a sentence, and points to `atlas impact` (`summary.changeImpact.conflicts`).
4. **The tests to look at first are the nearest, each with why**: those whose text uses a name the
   file declares (`GoFile.Names` for Go, unexported names in its package only), those that import
   it, those of its package, those named for it, then at most three nearest by the path of
   dependencies with the dependent between. `firstTests` of the JSON are objects (`why`, `uses`,
   `through`). An impact a limit cut says first what it reaches with the limits at their most
   (`atMost`).
5. **The page of a file says what changing it breaks**: the data document holds `impacts`, for each
   file of code, and the page says them (`docs/explorer-contract.md`).
6. **What was English** is said in Japanese: the messages of the protocol (`mcp.Server.Say`), how to
   resolve each reason and what each gap is (`gaps[].said`, in every impact), a comment on a name
   that says where it is (the pattern `comment-says`, in the command line and the explorer). A
   comment that says a flag is required reads as on, one that says it is not as off, and the
   comments next to a flag read as neither are counted (`commentsNotRead`, status). Every prompt of
   an explanation says that a family and a kind are words of atlas, said in the language written in.
7. **A drawing for a customer**: `export --format drawio --rules-as-boxes` draws a rule as a box; a
   contradicted box says what the sources say in one line, at both levels; a key of a style is given
   once.

## Consequences

- Tests that fail without these decisions: `internal/cli` (`TestWhatBearsOnAChangeThroughWhatDependsOnItIsSaidWithItsWay`,
  `TestTheTextAndTheJSONOfAnImpactSayTheSameBearing`, `TestAContextOfAChangeSaysTheConflictsItsImpactReaches`,
  `TestTheTestsToLookAtFirstAreTheNearestWithTheirReason`, `TestAFileNoTestIsNamedForHasTheNearestTestsToLookAtFirst`,
  `TestAnImpactTheLimitsCutSaysFirstWhatItReachesAtTheirMost`, `TestTheExplorerHoldsWhatAChangeOfEachFileReaches`,
  `TestAskAnswersWhatAChangeBreaksFirstByItsImpact`, `TestWhereAChangeStartsDoesNotDependOnThePhrasing`,
  `TestAPersonsWordsQuotedInARecordAreNotSent`, `TestTheServerSaysInJapaneseAMethodItLacksAndAMessageItCannotRead`,
  `TestTheImpactOfAServerInJapaneseSaysHowToResolveAndEachGap`, `TestACommentOnANameWithASpaceIsSaidInJapanese`,
  `TestStatusCountsTheCommentsNextToAFlagItCouldNotRead`, `TestADrawingForACustomerDrawsTheRulesAndSaysTheContradiction`),
  `internal/query` (`TestACommentThatSaysAFlagIsRequiredIsAtOddsWithFalse`), `internal/agent`,
  `internal/drawio`, `internal/domaincode/languages` and `packages/explorer/test/` (`filepage`, `audit`).
- The recorded outputs of the impacts whose bearing, tests or gaps changed are written again
  (`-accept`), and the explorer and its golden documents with `impacts`.
- `atlas explore` of this repository takes about two seconds more for 679 files of code: an
  impact of each, and each test read once.
- The plan of the module-instances fixture is 2,166 tokens larger (57 in each of 38 prompts).
- Whether a model stops writing 「（containers）」 is not measured: no model was asked.
