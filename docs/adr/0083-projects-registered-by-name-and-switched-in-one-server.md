---
id: adr-0083
date: 2026-11-29
---

# ADR 0083: Projects registered by name, and switched in one server

- Status: proposed. The owner asked for it (X5 of the interviews of 2026-11-29) and has not
  reviewed this record. No core principle of `docs/architecture.md` changes: the index of each
  project stays in its own `.atlas/`, nothing is sent anywhere, and no record is made or changed.
- Date: 2026-11-29
- Builds on: ADR 0048, ADR 0052, ADR 0070, ADR 0073, ADR 0077.

## Context

On 2026-11-29 five personas used `atlas` on `main` at `845d6dd`. Two of them look after several
projects: a tech lead with four, a freelancer with five clients. Both named the same thing as
their largest complaint, in two interviews in a row:

- `atlas status --dir ~/work/a`, `atlas search … --dir ~/work/b`: every command needs the
  directory written out again. Nothing lists the projects, or says which one changed.
- `atlas serve --port 7878 --dir a`, `atlas serve --port 7879 --dir b`: a server and a port per
  project, and a tab per port. Nothing in the explorer says another project exists.
- The configuration of an MCP client has an entry per project, written from
  `atlas mcp --print-config --dir …` one at a time.

The feeling of the stage "keep using it" in their journey fell from 0.4 to 0.0.

## Decisions

1. **A list of names and directories, in the home of the user.** The projects a person registers
   are kept in `projects.json` in `$XDG_CONFIG_HOME/context-atlas/`, or in
   `~/.config/context-atlas/` when `XDG_CONFIG_HOME` is not set (the same place on every system,
   so that it can be found). The directory is made for its owner only (0700), the file is written
   in one step for its owner only (0600). It holds, for each project, its name and the absolute
   path of its directory, and nothing else: no index, no count, no token, no text of a source.
   What a project holds stays in its own `.atlas/`. The file is read like any other input from
   outside: it is checked against a schema, and a file that does not pass is refused with why,
   never repaired or rewritten.
2. **A name is a short word** (its ID, since decision 11): 1 to 64 lower-case letters, digits, `-` and `_`, starting with a
   letter or a digit, so that it can stand in a path of the server, the name of an MCP server and
   a command line without quoting. Two projects do not share a name or a directory.
3. **`atlas projects add <name> [--dir <path>]`, `list`, `remove <name>`.** `add` registers the
   directory given (or the current one), which must hold `.atlas/config.json` (`atlas init` was
   run there). `remove` forgets the name, and leaves the project as it is. `list` reads each
   project on its own and says, of each: its directory, when its index was last written and
   whether that run was full or an update, how many disagreements, proposals and fillable unknowns
   it holds, and how many records the last run made or changed: the counts of the cards of
   ADR 0077, worked out by the same rules. A project whose directory or index cannot be read is
   listed with why, and the others are still listed.
4. **`--project <name>` for every command**, in place of `--dir`. It names the directory
   registered under that name; both together are refused, and a name that is not registered is
   refused with the names that are.
5. **One server, a project at a time.** `atlas serve --projects` serves every registered project
   on one port. Each is read, indexed again when it changes and answered on its own, as if each
   had a server of its own: its page, its data, its threads of questions, the events of its
   watcher. A project is at `/p/<name>/`, and `/` goes to the first. The requests of a page go
   under its project (`/p/<name>/api/ask`, …), so a question is asked only of the project whose
   page asked it, and search runs only in the data of the page. The server keeps one key for the
   run. The bar of the explorer lists the registered projects by name, the one shown marked: a
   page of one project holds the names of the others and nothing else of them.
6. **What changed since it was last looked at.** When a project's page is opened, it says how its
   five counts (ADR 0077) differ from when this browser last showed that project: more or fewer
   decisions, proposals, disagreements, records of the last run, fillable unknowns, and whether
   the index was written again. What was last shown is kept in the browser (local storage of the
   origin of the server, by project name): it is a convenience of one reader, and is not kept
   anywhere else. A page that cannot keep it, or has nothing kept, says it is the first look.
7. **MCP: one server per project, bound when it starts.** `atlas mcp --project <name>` serves
   that project and no other; no tool takes a project as an argument. A tool that could be pointed
   at any project would let an agent answer from the wrong one without the person seeing it; an
   entry per project names, in the client, which project an answer came from.
   `atlas mcp --print-config --projects` prints the entries of every registered project in one
   document (`context-atlas-<name>`, started with `--project <name>`), and
   `atlas mcp --print-config --project <name>` the entry of one.
   _Changed by ADR 0116 (2026-11-30): `atlas mcp --projects` serves every registered project
   from one server, every tool takes `project` and must be given it, and every result names its
   project; `--print-config --projects` prints that server, and `--per-project` the entries
   above. The server of one project is as this decision says._
8. **No search across projects.** Nothing searches, asks or lists records of two projects at
   once. Doing so would need a decision of its own, and an explicit option of the person.

9. **Amended after the owner's review (2026-11-30): a project that sends nothing is served
   without questions.** Among several projects, one none of whose sources may be sent to a model
   (`no_source_opted_in`) does not stop `atlas serve --projects` from starting. Its page is served
   and kept up to date as the others are; its panel says that questions are off, why, and how to
   allow them (`"agentExtraction": true` on a source, then start the server again), and has no
   field; a question sent to it anyway is answered with that failure and asks no model. The data
   document of its page says so (`projects.questionsOff`), and the server says it on its line of
   the project when it starts. The other projects are asked as before. Any other failure (a
   project that cannot be read) still stops the server, with the name of the project; `atlas
serve` of one project still refuses to start without a source that may be sent, as before.

10. **Amended after the fourth interviews (2026-11-30): a project whose model may not be asked is
    served without questions too.** Among several projects, one whose provider sends off this
    machine while the server was not allowed the network (`network_not_allowed`; the default
    `claude -p` is such a provider) no longer stops `atlas serve --projects`, which a person then
    saw as an error in English and no page at all. It is served as decision 9 serves a project that
    sends nothing: `projects.questionsOff` says `network_not_allowed`, its panel says that its
    model is off this machine and how to allow it (start the server again with
    `--allow-network`, or name a model of this machine in the environment), a question sent to it
    anyway is answered with that failure, and the server says it on the line of the project. The
    network is still not used without `--allow-network`. `atlas serve` of one project still
    refuses to start, as before. A browser sent from `/` to the first project keeps the query of
    its address (`/?lang=ja` goes to `/p/<name>/?lang=ja`).

11. **Amended after the fourth interviews (2026-11-30): an ID and a name shown.** A person could
    not register a project as `勤怠` or `Orders`. The short word of decision 2 is now the ID of the
    project, which a path, an MCP server and `--project` hold; the project may also have a name it
    is shown by, any text of 1 to 100 characters: `atlas projects add <id> --name <name>`. The file
    of projects keeps it as `title`, only when it is given and is not the ID. A name in capitals
    given as the ID is refused with its ID in lower case offered
    (`atlas projects add orders --name "Orders"`); any other name that is not an ID is refused with
    how to give it beside an ID (`atlas projects add <id> --name "勤怠"`). `atlas projects list`
    says a project by its name and its ID (`勤怠 (kintai)`), and the bar of the explorer says its
    name (`projects.list[].title`) and links to its ID. Nothing else changes: the ID is still the
    only key, and a file written before has no `title` and reads as before.

## Consequences

- A project moved on disk is removed and added again: the file names directories, and nothing
  follows a move.
- A browser keeps what it was last shown for the origin of the server, so a server on another
  port starts with nothing kept.
- The help text of every command names `--project`; the recorded outputs of the command line
  (`testdata/parity/`) are written again for it.

## Measured

Driven with the binary on copies of the AWS fixture (registered as `orders`) and of the Japanese
fixture (`kintai`), with `XDG_CONFIG_HOME` in the run, before (`main` at `1e9183a`) and after this
record; the browser is Chromium driven by Playwright on `atlas serve --projects --provider fake`.

| What was done                               | Before                        | After                                                                                                           |
| ------------------------------------------- | ----------------------------- | --------------------------------------------------------------------------------------------------------------- |
| `atlas projects list`                       | `Unknown command "projects"`  | both projects, each with when it was indexed and its counts (orders: 2 decisions, 2 disagreements, 2 proposals) |
| `atlas status --project kintai` (elsewhere) | `Unknown option '--project'`  | the status of the Japanese fixture; `--project nope` says `Registered: orders, kintai.`                         |
| `atlas serve --projects`                    | `Unknown option '--projects'` | one port, `/` goes to `/p/orders/`; the bar lists `orders` and `kintai`, the one shown marked                   |
| A question asked in the page of `kintai`    | (a server per project)        | the page sends `POST /p/kintai/api/ask` and nothing to `orders`                                                 |
| Back to `orders` after its runbook changed  | nothing says what changed     | "Its index was written again. disagreements: 2 → 0"; the first look says it is the first, an unchanged one so   |
| `atlas mcp --print-config --projects`       | `Unknown option '--projects'` | `context-atlas-orders` and `context-atlas-kintai`, each `atlas mcp --project <name>`                            |
| `projects.json`                             | (none)                        | names and directories only; the file 0600, its directory 0700                                                   |
