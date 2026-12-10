---
id: adr-0187
status: proposed
date: 2026-12-10
tags: [decision-records, retrieval]
relates: [adr-0186, adr-0007, adr-0102]
---

# ADR 0187: Decisions by date and by tag, and a replaced decision never given as the rule

- Status: proposed. The owner asked for the decisions and their background to be pulled up
  quickly, by tag and in the order they were made, and for every related record to be
  retrievable; the owner has not reviewed this record. It changes what `atlas context --json`,
  `atlas impact --json` and a prompt of `atlas ask` hold when a decision another supersedes is
  among their records, and nothing when none is. No principle of `docs/architecture.md` changes.
- Date: 2026-12-10

## Context

ADR 0186 gave a decision record a date, tags and the records it supersedes. Nothing read them
back: search ranked a replaced decision like any other, a context showed it with the status
`confirmed_decision` and nothing beside it, an impact listed it among what was decided, and a
model asked a question could answer with it as the rule.

## Decision

1. **One place reads what the front matter gave**: `internal/query/decisions.go` reads the date
   and the tags back from the claims `claim:<id>/date` and `claim:<id>/tags`, and what replaced a
   decision from its `supersedes` edges, with the decision that is the rule now at the end of
   the chain (none when the chain forks or turns in a circle).
   `packages/explorer/src/decisions.ts` reads them by the same rules.
2. **`atlas decisions [--tag <tag>]... [--since <YYYY-MM-DD>]`** lists the decisions newest first,
   those without a date last, each with its tags and what replaced it; `--json` and the tool
   `decisions` of `atlas mcp` return the same document. A new command rather than an option of
   search: a timeline has no query and no ranking.
3. **`atlas search --tag <tag>`** (and `tags` of the tool `search`) keeps only the entities whose
   front matter gives every tag. It filters before ranking, as `--type` does, so the ranking of
   the explorer's search is not touched.
4. **A replaced decision is never given as the rule now.**
   - A context that holds one lists it under `replaced` (`supersededBy`, `current`), and its
     answering rules end with `query.ReplacedRule`. A context without one is written as before.
   - An impact lists it under `bearing.replaced`, not among `bearing.decisions`, and its text
     says "Replaced … the rule now is …".
   - The facts of a prompt of `atlas ask` mark it with `replacedBy` and `current`, and the prompt
     then holds `agent.ReplacedRule`.
   - The decision log of the explorer lists the decisions newest first, filters them by tag
     (`#/decisions/tag/<tag>`) and says of a replaced one which decision is the rule now, with a
     link. The context the explorer works out holds `replaced` and the rule as the Go read path
     does.
5. Every new line of text is said in Japanese with `--lang ja`, on the page in Japanese and by
   the server started with `--lang ja`.

## Consequences

- The recorded outputs change only where the help lists the new command and the option, and in
  the size and the hash of the explorer page.
- Local semantic search, which finds an English record from a Japanese question, is ADR 0188.
