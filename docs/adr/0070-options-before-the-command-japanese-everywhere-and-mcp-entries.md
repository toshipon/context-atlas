---
id: adr-0070
date: 2026-11-29
---

# ADR 0070: Options before the command, no English left in Japanese, and the MCP entry of a project

- Status: accepted. The owner asked for all three after the interviews of 2026-11-29. No core principle of `docs/architecture.md` changes.
- Date: 2026-11-29
- Builds on: ADR 0010, ADR 0011, ADR 0019.

## Context

In the interviews of 2026-11-29 (five personas using the real binary), three things of the
command line got in the way.

- `atlas --lang ja doctor` failed with `"ja" というコマンドはありません`: the first argument that
  does not start with `-` was taken for the command, so the value of an option given before the
  command was. The parser itself takes an option anywhere.
- With `--lang ja`, lines of the command line's own voice stayed English:
  `Since the index was built: …` of `status --changes`, the whole of `quiz progress`, the error
  `No source may be sent to a model…` of `summarize` and `ask`, the parser's errors, the failures
  of `doctor`, the reason a source could not be read. ADR 0019 says each line by a rule; there was
  no rule for these, and nothing noticed.
- A person who keeps five projects, one per client, wrote the `--dir` of each into the
  configuration of their agent by hand.

## Decisions

1. **The options of every command may come before it.** When the command is looked for, the value
   of `--dir` or `--lang` given as the next argument is skipped. `atlas --lang ja doctor`,
   `atlas --dir <path> status` and `atlas doctor --lang ja` are the same run. The recorded output
   of the reference (ADR 0010) has no invocation of that form: none of it changes.
2. **English the command line left in a Japanese line is a failure of a test.** Every string literal
   of `internal/cli` is cut into runs of four words; a line printed with `--lang ja` that holds one
   of those runs, outside a data block and outside a line that lists a record, is English of the
   command line (`internal/cli/japanese_scan_test.go`). Code (options, paths, IDs, quoted
   commands, `atlas <command>`) is not words. The scan runs over the 1,819 recorded invocations
   replayed in Japanese, and over the commands they do not run (`summarize`, `ask`,
   `quiz progress`, `status --changes`, `features`, `doctor`) on the Japanese fixture. The lines it
   found have rules now; what a source or an extractor wrote is still not translated.
3. **`atlas mcp --print-config` prints the entry of a project.** It writes, to standard output and
   nowhere else, the entry that starts `atlas mcp --dir <the project's absolute directory>`: the
   JSON of `mcpServers` that Claude Code reads (the default, `--client claude-code`) or the TOML
   table of `mcp_servers` that Codex reads (`--client codex`). The server is named
   `context-atlas-<name of the directory>` unless `--name` gives a name of 1-64 letters, digits,
   `-` or `_`, so that the entries of several projects can stand in one configuration. The
   directory must hold `.atlas/config.json`. Nothing is written to a configuration: the person
   pastes the entry where they keep their agent's.

## Consequences

- The help lists `atlas mcp [--print-config …]`: the recorded help of four invocations was
  recorded again (`testdata/parity/cli/errors.json`).
- In Japanese, 1,615 of the 5,144 lines of text of the recorded invocations are said in Japanese
  (1,605 before). The rest are records, IDs, paths and data.
- A new message of the command line needs its rule in `internal/cli/japanese.go` when a run of the
  scan prints it; a message no run prints is not checked, and the scan is only as wide as the runs
  it makes.
