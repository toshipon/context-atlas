---
id: adr-0161
date: 2026-11-30
---

# ADR 0161: Ask searches each part of a question, and sends the lines a decision cites

- Status: proposed. The owner asked for it after the sixth interviews of 2026-11-30 (V3: "ask が
  自然な質問で当たらない"), and has not reviewed this record. It changes ADR 0085 (ask searches as
  search does). No core principle of `docs/architecture.md` changes. It is written on ADR 0152,
  whose vocabulary it extends.
- Date: 2026-11-30
- Changes: ADR 0085.

## Context

On Context Atlas itself (`atlas init --ignore-fixtures`, every source with `agentExtraction`),
`atlas ask --dry-run "差分インデックスを採用した理由と、リリース前に確認すべきことは"` on `main` at
`0dbe466` would have sent ADR 0038, `tests/release/evidence.test.ts`, `scripts/release-evidence.ts`
and ADR 0087, each by its first 40 lines. ADR 0014 (the incremental index) was not among them:
"差分" and "インデックス" answered no word of its records, and the question was searched as one,
so its second part took every place.

When ADR 0014 was found, it was not sent either. Its records cite the whole file, and ask sends a
text only when nothing in it suggests a secret (ADR 0099, amended); line 117 of the ADR says
"credential". The lines its claims cite (the context, lines 9–22) say nothing of the kind.

## Decisions

1. **A question is searched by each of its parts.** `query.QuestionParts` cuts it where a comma, a
   semicolon, a question mark or a full stop of either language ends a part; each part is searched
   as a question is (ADR 0085), and the hits of the parts are taken in turn, the first of each,
   then the second of each, up to the five seeds of a question.
2. **A record drawn from a document already taken is passed over.** The file of a decision after
   the decision says nothing more of it, and would take a place of the other part.
3. **What the records about a seed state is sent by the lines they cite, before the whole text.**
   The evidence of the decisions and proposals about an entity, then of its facts, that cites two
   lines or more comes before the evidence of the entity itself: the context of a decision rather
   than the first 40 lines of its document. A single line (the status of a decision) is left to
   the whole text. What is sent, and the check of what it holds, are unchanged.
4. **Two groups of the vocabulary**: 差分 with incremental and diff, インデックス with index.

5. **A line that suggests a secret is left out, not the whole text.** The owner decided it
   ("secret らしい語を含む行を伏せる"). ask read a text whole and sent none of it when one word
   anywhere suggested a secret: ADR 0014 for "credential" on line 117, `internal/cli/ask.go` for
   the word `secretLike` it names. Each line of a text is now judged by itself, by the word
   (`secretLike`, ADR 0099 amended) and by `pipeline.ReadsAsSecret` (ADR 0099, decision 6), and a
   line either finds is made empty, in its place, so the lines keep their numbers. The rest is
   sent. A dry run names each line it left out, with the reason
   ("除いた行：… 117-118 行（secret らしい語を含む）"). A text that reads as an instruction to a
   model is still left out whole (ADR 0109, decision 6).
6. **The code that implements what a question names is a seed, shown from the line that answers.**
   The entities with an `implements` edge to a thing the question names whole (two at most for
   each) follow it among the seeds: `internal/cli/ask.go` after the command `atlas ask`. A whole
   text of code (not of prose: `.md`, `.txt` and the like are cited by their sections and records)
   is shown from three lines before its first line that holds a word of the question, or a word
   the vocabulary answers it by, other than the names it is about and the words of its path:
   `defaultAskTimeout = 120` for タイムアウト. Such a text comes first after the values.

## Consequences

- The first question above sends the decision (lines 24–63) and the context (lines 9–22) of ADR
  0014 first, and `tests/release/evidence.test.ts` among the rest; the lines of the ADR that
  suggest a secret are named as left out.
- `atlas ask "atlas ask のタイムアウトは何秒ですか"` sends lines 23–62 of `internal/cli/ask.go`
  first, which hold `defaultAskTimeout = 120`.
- `internal/cli/cli_ask_parts_test.go` holds the parts and the lines of a decision to a project of
  three files, one of which holds "credential" below its decision, and the line of a constant
  and the line left out to a file of code that holds an invented key.
