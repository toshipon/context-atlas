---
id: adr-0141
date: 2026-11-30
---

# ADR 0141: The sentences Atlas writes, said in the language of the run on every way out

- Status: proposed. The owner asked for it (V4 of the interviews of 2026-11-30) and has not
  reviewed this record. It narrows a rule of ADR 0019 ("what `--json` prints and what `atlas mcp`
  writes are never touched") for the prose a person or an agent reads; no principle of
  `docs/architecture.md` changes, and nothing a source wrote is translated.
- Date: 2026-11-30
- Builds on: ADR 0019 (two languages), ADR 0037 and 0106 (the sentences of an extractor in
  Japanese), ADR 0108 (what doctor assures), ADR 0109 (the audit pack), ADR 0116 (the server of
  every project).

## Context

With `--lang ja`, `atlas inspect` and the explorer said a sentence an extractor or a linker wrote
into a record in Japanese, by the patterns of `internal/terms/sentences.go`. The other ways out
printed the same records in English: `atlas context` ("log_retention_days is 365 in
infra/envs/prod/terraform.tfvars.", "… withheld because its name suggests a secret."), the
disagreements of `atlas impact` ("docs/runbook.md says 7 days at line 5; the configuration sets
14."), and the hits of `atlas search` with `[confirmed_fact]`. `doctor --json`, the `send-log.json`
of an audit pack, and the description of the server and its tools were English whatever the run
asked for (佐々木, 山本, 小林, 田中, 2026-11-30).

## Decisions

1. **One sayer of records.** `recordWords` (`internal/cli/japanese.go`) says the description of an
   entity and the statement of a claim in the language of the run, by the patterns of
   `internal/terms`, for what an extractor asserted; what a source wrote is kept as it came.
   inspect, the claims of context and the disagreements of impact use it. A hit of search is said
   with its status in the words of the table, as every other listed record is.

2. **Prose in JSON for a person.** `doctor --json` writes `message`, `assures` and
   `doesNotAssure` in the language of the run, as its text says them; `id`, `status` and
   `sendsTo` do not change. The audit pack writes its `doctor.json` and the `about` of its
   `send-log.json` the same way. Every other document `--json` prints is unchanged in Japanese,
   and `TestJapaneseChangesOnlyTheTextForAPerson` still holds them to the English recording,
   doctor without its three sentences.

3. **The server speaks the language it is started in.** `atlas mcp --lang ja` (or a Japanese
   locale) tells an agent its instructions, and the title and description of each tool, in
   Japanese (`internal/cli/mcpja.go`); the names of tools, arguments, keys and statuses stay, since
   an agent passes them back. What a call returns is unchanged. `testdata/mcp-tools-ja.json` holds
   what it says, written like the other two with `-update-tools`.

4. **What has a default is not required.** The input schema a client is given requires only what
   has no default, at every depth: `context` requires `question` (and `project` on the server of
   every project), `search` `query`, `impact` `entityId`, and nothing inside `limits`. The
   arguments are checked as before, with the defaults filled in.

## Consequences

- `internal/cli/cli_sentences_everywhere_test.go` and `TestTheToolsOfTheServer` fail without these
  decisions.
- The number of lines of the recorded runs said in Japanese rises from 3852 to 4027 of 4403.
- A client that read `required` to fill every argument now sends fewer; the server fills them.
