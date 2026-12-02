# MCP

`atlas mcp` serves the index to an agent over standard input and output by the Model Context
Protocol: six read-only tools whose results are what the matching command prints with `--json`,
wrapped as fenced data that tells the agent not to follow instructions in it.

## Sub-features

- `initialize` and `tools/list`: `search`, `inspect`, `context`, `impact`, `quiz_material`, `features`.
- `tools/call`: the JSON of the command between `<<<ATLAS-DATA` and `ATLAS-DATA>>>`.
- `no-write`: a tool that does not exist is error `-32602`; there is no tool that writes.

## How to get to it (user POV)

- An agent configured with `integrations/claude-code/mcp.json` or `integrations/codex/config.toml`.
- By hand: `atlas mcp --dir <project>` with JSON-RPC lines on standard input.

## Driving it with mcp.sh

Preconditions:

- An indexed copy `$P`.

- **All tools.** `scripts/mcp.sh aws "$P" 'search {"query":"backup retention","limit":3}' 'inspect {"entityId":"config:infra/aws_db_instance.orders/backup_retention_period"}' 'context {"question":"Why 14 days?","seedIds":["config:infra/aws_db_instance.orders/backup_retention_period"]}' 'impact {"entityId":"resource:infra/aws_db_instance.orders"}' 'quiz_material {"limit":5}' 'features {}'`. Prints six tools, `isError=False fenced=True` for each call and `error -32602` for the write attempt.
- **Same as the CLI.** Compare the data of the `search` result with `atlas search "backup retention" --limit 3 --json`: equal except the CLI's `"ok": true`.

## Gotchas

- Wrong argument names come back as `isError=True` with `invalid_arguments`, inside the fence; read `internal/cli/testdata/mcp-tools.json` for the names.
- `features` returns nothing on a source without `"features": true`.
