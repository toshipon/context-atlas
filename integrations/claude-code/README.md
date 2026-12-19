# Context Atlas in Claude Code

Two pieces. Either works without the other.

## The MCP server

Copy [`mcp.json`](mcp.json) to the root of your project as `.mcp.json`, or add its one entry to
the `.mcp.json` you have:

```json
{
  "mcpServers": {
    "context-atlas": {
      "command": "atlas",
      "args": ["mcp"]
    }
  }
}
```

`atlas` must be on the path; give the path of the binary otherwise. Claude Code starts the
server in the project directory. For another directory, add `"--dir", "/path/to/project"` to
`args`.

For a project that is not the directory Claude Code starts in, or for several projects in one
configuration, `atlas mcp --print-config` prints the entry. It names the project by its absolute
directory and the server after the directory (`--name` gives another name):

```sh
atlas mcp --print-config --dir /path/to/project
```

For several projects, one server serves every project registered with `atlas projects add`
(ADR 0116):

```sh
atlas mcp --print-config --projects
```

prints the entry of `atlas mcp --projects`. Every tool of that server takes `project`, the ID of
one registered project, and must be given it; `mcp__context-atlas__list_projects` names the
projects, and every result says which project it was read from. `--per-project` prints an entry
per project instead (`atlas mcp --project <id>`), for a client that should tell them apart.

The same from a terminal, for this project only:

```sh
claude mcp add --scope project context-atlas -- atlas mcp
```

The tools appear as `mcp__context-atlas__search`, `mcp__context-atlas__inspect`,
`mcp__context-atlas__context`, `mcp__context-atlas__impact`,
`mcp__context-atlas__quiz_material`, `mcp__context-atlas__features`, `mcp__context-atlas__decisions` and `mcp__context-atlas__rules`. All eight declare that
they only read.

## The skill

Copy the directory [`skills/context-atlas/`](skills/context-atlas/SKILL.md) to
`.claude/skills/context-atlas/` in your project, or to `~/.claude/skills/context-atlas/` for
every project. It tells Claude when to ask Context Atlas, in which order, and how to read what
comes back. It works with the MCP server and, without it, with the command line.

## What was checked

`go test ./internal/cli` reads these files: every command, option and tool they name exists.
The server was exercised with the MCP Inspector's command line. A session of Claude Code itself
is not part of any test here.
