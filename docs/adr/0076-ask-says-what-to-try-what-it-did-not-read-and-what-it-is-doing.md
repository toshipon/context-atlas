---
id: adr-0076
date: 2026-11-29
---

# ADR 0076: Ask says what to try, what it did not read, and what it is doing

- Status: proposed. It is implemented; the owner has not reviewed it. No core principle of
  `docs/architecture.md` changes: nothing more is sent to a model, and nothing it writes becomes
  a record.
- Date: 2026-11-29
- Builds on: ADR 0048 (questions), ADR 0051 (what a reader is shown), ADR 0052 (threads and
  sentences as they are checked), ADR 0074 (search).

## Context

On 2026-11-29 five personas used `atlas ask` and the panel of `atlas serve`:

- An answer that found nothing left the reader with nowhere to go (中村, 佐々木).
- Nothing said that pull requests and Jira had not been read, because no such source was
  connected; a reader took the silence for "there is nothing there" (中村).
- A citation quoted "A repository can": a model copies a few words and stops (田中).
- The panel showed one line while it waited, and the field gave no example of a question.

## Decisions

1. **What to try.** An answer that found nothing (`found` false: nothing matched, nothing passed
   the check, or the model failed) carries `suggestions`: up to three questions about the
   records search finds nearest to the question ("Tell me about …", in the language of the
   answer), and up to three documents those records stand on. When nothing matches the
   question's words, they are the project's own records to start from (its project, decisions
   and requirements, or else anything it names that is not a file or a folder), and `near` is
   false and says so. No model is asked for them.
2. **What was not read.** Every answer carries `notConnected`: each kind of source of which the
   configuration has none (GitHub: pull requests, issues, commits; Jira; Confluence; Google
   Drive), with its name and what it holds, in the language of the answer. The command line says
   one line for each (接続していないため参照していません：Jira（課題）). The explorer names no
   source system (ADR 0006): it shows what the server sends.
3. **A quote to the end of its sentence.** A quote that passed the check is shown as the
   sentence it is in, in the lines it cites (`agent.wholeQuote`), at most 300 characters. A
   heading, a list item and a blank line end a sentence. A quote not found as it is written
   there stays as the model wrote it. Only answers do this; explanations kept by
   `atlas summarize` are unchanged.
4. **What it is doing.** The asker tells each step as it begins: `searching`, `reading` (the lines
   it found), `asking` (the model). The server sends each as a line `{"type":"progress"}` before
   the sentences; the panel shows the step while it waits. The command line prints them on
   standard error, not with `--json`.
5. **Examples in the field.** The field of the panel offers questions about records of the
   project: a decision and a setting when it has them, or else something it names.

## Measured

On a copy of the AWS fixture, with `"agentExtraction": true`, `atlas ask --lang ja
--allow-network` and the default model (`claude -p`):

- "REQ-001 は何を求めているか": the first citation quoted "Automated database backups must be
  retained for at least 14 days" before, and now quotes the sentence to the end of its cited
  lines ("…, so that data can be restored").
- "Kafka のトピックはいくつあるか": before, only "この質問に答える記録は見つかりませんでした。";
  now the records to start from (ADR 0003, ADR 0005, the project), their three documents, and
  the four kinds of source that were not consulted.

The tests use the fakes: `internal/cli/cli_ask_help_test.go`, `internal/agent/quote_test.go`,
the server's progress lines in `cli_serve_test.go`, the panel in
`packages/explorer/test/chat.test.ts`, and `tests/e2e/chat.e2e.ts` in a browser.

## Left

- The questions offered are made from names, not written for the question: they say where to
  look, not what to ask exactly.
- A source that is connected but not opted in to agent extraction is said as before ("Not sent,
  its source did not opt in").
