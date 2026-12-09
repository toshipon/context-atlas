---
id: adr-0035
date: 2026-11-28
---

# ADR 0035: The summary names the service first, and keeps what the service is when it drops upkeep

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  refines the check of ADR 0033 and ADR 0034, which dropped a whole sentence.
- Date: 2026-11-28
- Builds on: ADR 0034 (checked when shown), ADR 0033 (no upkeep in the summary), ADR 0029 (the
  summary of the project), ADR 0027 (explanations and their check).

## Context

After ADR 0034 the coordinator rebuilt the explorer on the owner's project and found a
regression. The first sentence of the summary had said what the service is and, in the same
sentence, how the documents repository makes its Word files with pandoc. The check of ADR 0033
dropped the whole sentence, and what the service is went with it. Asked again, the summary kept
10 of 12 sentences, about roles and features; none named the service.

The owner's words were not copied: the big-picture fixture gains an overview (`01_全体/概要.md`)
whose one line says what the service is and how its Word files are made.

## Decisions

1. **The first sentence names the service.** The summary of the project is asked to name the
   service in its first sentence and say what it is and for whom, as the excerpts say it, and
   never to say how a repository is built or kept. `projectVersion` 2: the summary is asked again,
   nothing else.
2. **A line loses only its clauses about upkeep.** In the excerpts of the summary, a line that
   says how a repository is built and kept loses only the clauses (between 、。,;) that say it;
   what the line says of the service stays, and the lines keep their numbers. The planner already
   takes the title and the opening paragraph of each README at the top and every overview
   document whole; on the fixture the line of the overview reaches the model.
3. **A mixed sentence is asked again.** A generated sentence of the summary that says what the
   service is (a word such as サービス, アプリ, システム, service, app) together with upkeep is
   asked again once, with why. A sentence still mixed, or one an earlier run kept, keeps what the
   service is without the clause about upkeep, with only the citations whose quotes are not about
   upkeep; with none left, it is dropped as before. This is the one place where the explorer
   shows less than a sentence a model wrote: what it shows is a part of it, every word of which
   the model wrote and every citation of which the check passed.
4. **The rubric checks the opening.** The browser check reads the first two sentences of the
   generated summary and fails unless one holds the name of the service and one of the words of
   what it is (`service` in the rubric, by hand). With no generated summary it fails.

## Measured

On the big-picture fixture: the excerpts of the summary hold the clause of the overview that says
what the service is (before, the line was blanked whole); 14 of 14 facts held, 48 excerpts from
31 files. In a browser, with the fake's summary: at d3cd925 the opening named no service and the
check fails; now it opens with what the service is and passes. The fake names the service first
because it is asked to; that measures the path, not a model. The module-instances plan grows by
48 tokens (50,654).

## Open to revisit

1. `serviceText` and `upkeepText` are lists of words, and a clause is cut at punctuation.
2. Whether a real model names the service first is not measured here; `pnpm overview:check` on
   the owner's project now fails when it does not.
