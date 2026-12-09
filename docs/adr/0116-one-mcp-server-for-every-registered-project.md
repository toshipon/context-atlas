---
id: adr-0116
date: 2026-11-30
---

# ADR 0116: One MCP server for every registered project, each call naming one

- Status: proposed. The owner decided it on 2026-11-30 and has not reviewed this record. It
  changes decision 7 of ADR 0083 (one server per project, no tool takes a project), which this
  record names for the owner. No core principle of `docs/architecture.md` changes: every index
  stays in its own `.atlas/`, nothing is sent anywhere, no tool writes, and nothing searches two
  projects at once (ADR 0083, decision 8, stands).
- Date: 2026-11-30
- Changes: ADR 0083, decision 7.

## Context

ADR 0083 bound an MCP server to one project when it starts: `atlas mcp --project <id>`. No tool
took a project; `search` given `project` answered `invalid_arguments`, and `atlas mcp --projects`
was refused. Its reason was that a tool that could be pointed at any project would let an agent
answer from the wrong one without the person seeing it.

A person who looks after several clients (小林, the freelancer of the interviews, twice in a row)
said what that costs: five clients are five processes and five entries in the configuration of
every MCP client, written again whenever a project is registered. The owner decided on
2026-11-30 that one server serves every registered project.

## Decisions

1. **`atlas mcp --projects` serves every registered project** (`atlas projects`, ADR 0083). It
   takes no `--project` and no `--dir`: both are refused, since a server of every project is
   bound to none. `atlas mcp`, `atlas mcp --dir <path>` and `atlas mcp --project <id>` serve one
   project as before, with the same tools and the same arguments: what they tell an agent
   (`internal/cli/testdata/mcp-tools.json`) is unchanged.
2. **Every tool of that server takes `project`, and must be given it.** `search`, `inspect`,
   `context`, `impact`, `quiz_material` and `features` take `project`, the ID of one registered
   project, before their own arguments; their JSON Schema lists it first among what is required.
   A call without it, or with something other than text, fails with `project_required`; a call
   with an ID that is not registered fails with `unknown_project`. Both failures list the
   registered projects by ID and name (`projects` in the data, and the IDs in the message), and
   neither reads any project. The file of projects is read again for every call: a project
   registered after the server started is served, and a project forgotten is refused at once.
   What the server says about its tools is kept in `internal/cli/testdata/mcp-tools-projects.json`.
3. **`list_projects` names them.** It takes no argument and returns, for every registered project
   in the order it was registered, its `id`, the `name` it is shown by (its title, or its ID),
   when its index was last written (`indexedAt`), how many entities, relationships, claims and
   evidence items it holds (`records`), and the counts of its cards (`cards`, ADR 0077). A project
   whose index cannot be read is listed with `error` and the others are still listed. It never
   says the directory of a project: that is a path of this machine.
4. **Every result names its project.** The first line says it in this program's words
   (`Context Atlas, search, project "Orders 社" (orders): …`, the name written as a JSON string
   so that no name can end the line or the block), and the data begins with
   `"project": {"id": …, "name": …}`, in a failure too. The rest of the data is what the server of
   that one project returns for the same call. The instructions of the server tell the agent to
   call `list_projects` first, to say which project an answer comes from, and not to carry what
   one project says over to another.
5. **A call reads one project, by that project's configuration.** It opens the project it names
   as the server of one project opens its own, for every call: its configuration, its index, its
   sources outside the project refused, its index scanned for a detected secret. What may be
   quoted (`agentAccess`), which words of a text a search may read (ADR 0102), and what is
   withheld (ADR 0099) are decided by that project's configuration and index and by no other.
   Nothing returns records of two projects in one result; `list_projects` returns counts only.
6. **`atlas mcp --print-config --projects` prints the one server** (`context-atlas`, started with
   `atlas mcp --projects`; `--name` names it otherwise). `--per-project` prints the entries of
   ADR 0083 instead, one per project (`context-atlas-<id>`, started with `--project <id>`), and
   takes no `--name`. `--per-project` is refused without `--print-config --projects`.

## Consequences

- The concern of ADR 0083 stands and moves: with one server, which project an answer came from
  is no longer said by the name of the server in the client, but by the project in every result.
  An agent can still name the wrong project; it cannot get an answer that does not say which
  project it read. `docs/security.md` says what is left.
- A person who wants the client itself to keep projects apart, or to give only some projects to
  an agent, keeps an entry per project (`--per-project`, or `--project <id>`). A server of every
  project serves every registered project: there is no list of some.
- The help lists `atlas mcp [--projects] [--print-config … [--projects [--per-project]]]`: the
  recorded help of four invocations (`testdata/parity/cli/errors.json`) was written again.

## Measured

Driven over standard input and output with the binary built from this branch, in a home of its
own (`XDG_CONFIG_HOME`), with copies of the AWS fixture (registered as `orders`, shown as
`Orders 社`), of the Japanese fixture (`kintai`, `勤怠`) and of this repository
(`context-atlas`), each indexed by `atlas init` and `atlas index`.

| What was sent                                          | What came back                                                                                                                  |
| ------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------- |
| `initialize`                                           | the instructions of the server of every project                                                                                 |
| `tools/list`                                           | `list_projects`, then the six tools, each requiring `project` first                                                             |
| `list_projects`                                        | three projects: orders 73 entities, kintai 83, context-atlas 7,651; each with `indexedAt` and its cards; no directory           |
| `search` `{"query":"orders"}`                          | `isError`, `project_required`, "Registered: orders, kintai, context-atlas." and the three by ID and name                        |
| `search` `{"project":"acme",…}`                        | `isError`, `unknown_project`, the same list                                                                                     |
| `search` `{"project":"orders","query":"orders queue"}` | `project "Orders 社" (orders)`; 26 matched, `component:orders-service-synthetic/orders-api` first                               |
| `search` `{"project":"kintai","query":"orders queue"}` | `project "勤怠" (kintai)`; 12 matched, `resource:infra/aws_db_instance.orders` first: the records of the Japanese fixture alone |
| `context` `{"project":"orders",…,"evidenceText":true}` | `project "Orders 社" (orders)`; the context of the AWS fixture, its text withheld (`atlas init` gives no source `agentAccess`)  |
