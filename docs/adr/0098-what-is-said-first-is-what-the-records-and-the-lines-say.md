---
id: adr-0098
date: 2026-11-30
---

# ADR 0098: What is said first is what the records and the lines say

- Status: proposed. The owner asked for it after the fourth interviews of 2026-11-30 (Y1: "agent
  は冒頭しか読まないため、冒頭が誤ると利用者は全部を確かめ直すことになる"), and has not reviewed this
  record. It changes ADR 0075 (the summary of a context), ADR 0048 and 0085 (what an answer shows
  and what it offers when it has none) and ADR 0074 (the vocabulary). No core principle of
  `docs/architecture.md` changes.
- Date: 2026-11-30
- Changes: ADR 0048, 0074, 0075, 0085.

## Context

Five people used `atlas` on `main` at `cb20b35`, on the synthetic AWS fixture (A), the
multi-environment fixture (M) and this repository (B).

- `atlas context "RDS のバックアップ保持期間はなぜ決まった?" --full --max-tokens 1500` on A began with
  "直接の答え：なし（理由の記録なし）" and "これについての矛盾：なし", and listed below them the
  decision of ADR 0003 (14 days, for REQ-001) and the conflict with the runbook. The seed with the
  best score was the file of ADR 0003, whose text holds every word of the question (12.0); the
  setting, the decision and the requirement drawn from it scored 4.8, under the half of the best
  that ADR 0075 asked of a seed to be what the question is about. They were said to be for
  reference, and what was said first contradicted what was listed. The tool of `atlas mcp` says the
  same, as it prints what the command prints.
- `atlas context "why does the MCP server serve only one project" --max-tokens 1500` on B found
  `decision:adr-0083` and returned no entity: the decision with all its claims and their evidence
  cost more than the budget, and nothing smaller was tried.
- `atlas ask "atlas impact は何を返しますか"` on B answered from a log of measurements that names
  impact only as the name of a template of questions, with citations. "出典は付いているのに、聞いたこ
  との答えになっていない。これが一番怖い".
- `atlas ask "prod の app_replicas が 4 なのはなぜですか"` on M found no answer and offered records
  that did not name `app_replicas`, without saying where a reason would be written.
- `atlas search 障害`, `災害` and `冗長` on A found nothing; the records say "disaster recovery" and
  "Multi-AZ". `atlas ask "atlas projects add の名前に使える文字は？"` on B found no record; ADR 0083
  says it ("1 to 64 lower-case letters").

## Decisions

### 1. The summary of a context is what its records say

`query.SummarizeContext` is the one place that says whether a context answers, and the command,
the tool of `atlas mcp` and `atlas serve` take it from there (the explorer says no direct answer of
its own). Every seed is what was asked: a conflict about a seed is a conflict about it, and no seed
or record next to one is for reference only. The answer is the confirmed records about the seeds
search found best (half of the best score, as before), and when none of those answers, the
confirmed records about the other seeds. A test of the command holds, over the questions of the
fixture and two budgets, that the answer is found exactly when a record of the output answers it,
that every conflict about a seed is said and that no seed is for reference.

With the headings of documents recorded (`"sections": true`), the same question found the file of
ADR 0003 and four of its headings, and none of the records drawn from it. A part of a document that
is already a seed, with no claim of its own and no edge but to what it is part of, says nothing more
of it: it is passed over, and the next hit of search takes its place.

### 2. A small budget still returns the first seed

When the first entity of a walk does not fit with its claims, its edges and their evidence, it is
taken alone with the evidence it cites, then as many of its claims, in their order, as still fit.
Its edges are left out, and it stays in the frontier for the rest. When even the entity and its
evidence do not fit, the context holds nothing and says what that would cost:
`truncation.minimumTokens`, and "A budget of N tokens holds nothing: the first seed with its
evidence needs at least M (--max-tokens M)." Retrieval in the explorer (`context.ts`) does the
same; the conformance test walks every entity of the fixtures with budgets of 1 and 300 too.

### 3. An answer names what was asked

What a question is about is the names of records it holds whole: the name of an entity, or the part
of it after its last `.` (`var.app_replicas` is `app_replicas`), at least three characters, matched
without regard to case and not inside a longer word; a name inside a longer name found in the same
question is left out (`atlas` inside `atlas impact`). A question that holds no such name, as one
written only in Japanese about English records, has no subject and is answered as before.

When a question has subjects, a sentence of an answer is shown only once the answer cites, for
every subject, an excerpt whose lines or path name it (compared as the check compares terms,
without spaces). Sentences checked before that are held, and shown together when it happens; when
it never does, the answer is not shown: it says no record answers the question, `offSubject` names
what it did not cite, and the documents it offers are those of the subjects and of the records
search finds for them.

### 4. What an answer that found nothing offers

When a question has subjects, what it offers to read or to ask is about them, and nothing else.
When it asks why, it says where a reason would be written, as the Deep Dive does: "To write it
down: a decision record (docs/adr), or a comment next to the line that sets it (file:line)." The
folder is the one most decision records are in; the lines are those of the settings among its
subjects, then of what gives them their value. The answer gives both as `suggestions.writeIn`; the panel of `atlas
serve` gets them with the rest of the answer and does not draw them yet.

### 5. The words of operations, in one table

The vocabulary of ADR 0074 (`query.VocabularyGroups`, which the explorer reads from its data
document) gets the words of failures and of redundancy, and the words a question about a name or
its characters uses: 障害 with failure, failover, outage and incident; 災害 with disaster; 障害復旧
and 災害復旧 with disaster recovery; 冗長 with redundancy, redundant and Multi-AZ; 名前 with name;
文字 with character and letter. `atlas search` says for each hit found through the table which word
of the query it was found by ("障害 → failover"), and `atlas ask` says which words of the question
it searched for through it. The measures of search on the Japanese fixture and of the queries of
every fixture hold.

## Consequences

- Recorded outputs of the command line change where a summary or a small budget is printed; they
  are recorded again (`-accept`), and the data documents of the explorer again for the vocabulary.
- An answer whose citations do not name its subject is withheld even when what it says is true of
  the lines it cites. A question that names a record by another name than the index holds has no
  subject and keeps the check of ADR 0048 only.
