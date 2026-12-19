# Context Atlas in Codex

Two pieces. Either works without the other.

## The MCP server

Add the entry of [`config.toml`](config.toml) to `~/.codex/config.toml`, or, for one trusted
project, to `.codex/config.toml` in it:

```toml
[mcp_servers.context-atlas]
command = "atlas"
args = ["mcp"]
```

The same from a terminal:

```sh
codex mcp add context-atlas -- atlas mcp
```

`atlas` must be on the path; give the path of the binary otherwise. The server serves the
project in the directory it is started in. Codex's documentation does not say which directory
that is when the entry has no `cwd`, so in `~/.codex/config.toml` name the project: either
`cwd = "/path/to/project"` in the entry, or `args = ["mcp", "--dir", "/path/to/project"]`.

`atlas mcp --print-config --client codex --dir /path/to/project` prints such an entry for one
project, under a name of its own (`context-atlas-<directory>`, or `--name`), so that the entries
of several projects can stand in `~/.codex/config.toml` side by side.

The tools are `search`, `decisions`, `rules`, `inspect`, `context`, `impact`, `quiz_material` and `features`. All eight
declare that they only read.

For several projects, one server can serve every project registered with `atlas projects add`
(ADR 0116). `atlas mcp --print-config --projects --client codex` prints its entry,
`args = ["mcp", "--projects"]`. Every tool of that server takes `project`, the ID of one
registered project, and must be given it; `list_projects` names the projects, and every result
says which project it was read from. `--per-project` prints an entry per project instead.

## The section for AGENTS.md

Copy [`AGENTS.snippet.md`](AGENTS.snippet.md) into the `AGENTS.md` of your project. It tells an
agent when to ask Context Atlas, in which order, and how to read what comes back. It works with
the MCP server and, without it, with the command line.

## What was checked

`go test ./internal/cli` reads these files: every command, option and tool they name exists.
The server was exercised with the MCP Inspector's command line. A session of Codex itself is not
part of any test here.
