# Context Atlas

Local-first platform for understanding complex projects: what exists, how it depends on what, why
it was decided, and what the evidence is. Infrastructure as code is the first domain: Terraform,
with an AWS and an Azure vocabulary, and AWS CloudFormation, with the same AWS vocabulary. The
core is domain-independent.

**Status:** work in progress. Phases 0 (foundation), 1 (core), 2 (adapters, index
pipeline, CLI), 3 (explorer, Context Bridge), 4 (learning), 5 (incremental updates) and the
agent integration of phase 6 (a local MCP server, integrations, and providers of a model: a
program of this machine such as `claude -p`, or the Messages API) exist. The GitHub adapter was
run against one repository, reading only; the Jira, Confluence and Google Drive adapters were
tested against local stand-ins only, never against the services. A model is called only by
`atlas summarize`, `atlas ask` and `atlas serve` (ADR 0027, 0048). Nothing is published.

The index, search and the command line are written in Go and build into one binary with no
dependency outside the standard library (ADR 0010). The explorer is written in TypeScript,
because it runs in a browser; `docs/explorer-contract.md` says what it needs from the other side.

## What exists

- `core`: record schemas with claim status and provenance rules, a domain type registry, a typed
  graph with integrity checks, bounded retrieval, bounded on-demand evidence fetch.
- Source adapters for a directory tree and for a Git working tree, and for a repository on
  GitHub (issues, pull requests, comments, the commits of a pull request) and a project in Jira
  Cloud (issues, links, comments), a space of Confluence Cloud (pages in their tree, labels,
  attachments by name, comments) and a folder of Google Drive (Docs, Sheets and Slides exported
  as text, text files). All are read-only. The last four read over the network, and only in a
  command that is given `--allow-network`.
- An index pipeline that checks everything an extractor returns and redacts detected secrets
  before anything is written.
- Domain adapters: decision records and requirements from Markdown, Terraform, CloudFormation, the structure of
  a code base (directories, files, packages, imports) with a replaceable import extractor per
  language, and the items of a tracker. What a tracker refused to give is recorded as a gap, not
  left out.
- Terraform is followed across directories (ADR 0015): resources, data sources, module calls,
  variables, local values and outputs; a call into its module, an argument to the variable it
  sets, an output to what reads it; what switches a resource on; `moved`, `removed` and
  `import`; and the comment next to a setting, kept as what someone wrote, never as a fact. An
  AWS and an Azure vocabulary say what a reference means beyond a dependency. The variable files
  of the environments (`*.tfvars`, `*.tfvars.json`) are read unless a source's entry in
  `.atlas/config.json` says `"tfvars": false`, and a value is stated only when its variable is
  declared and not sensitive.
- CloudFormation templates in YAML and JSON, with the serverless transform (ADR 0017):
  parameters, mappings, conditions, resources and each of their values (`DeletionPolicy` and
  `UpdateReplacePolicy` among them), outputs and exports; a stack in a stack followed into its
  template; an import joined to the export it names; what a condition decides; the comment next
  to a setting, as an inference. Nothing in a template is evaluated: `!Ref` and `!Sub` are
  names. The parameter files of the environments (a list of `ParameterKey`, `Parameters`,
  `samconfig.toml`) are read only for a source that says `"cloudformationParameters": true`,
  and a value is stated only when its template is known and the parameter is not `NoEcho`.
- One AWS vocabulary for both: 17 types and 8 relationships, such as a security group attached
  to a database, a rule that applies to a group and lets a peer in, a policy attached to a role,
  the settings of a bucket, a function and the role it runs as, an alarm and what it watches.
- Updates: `atlas index` works through the documents that changed and writes the index a full
  rebuild would write, to the byte. `atlas status --changes` says what changed in the sources
  since the index was built and which records rest on it.
- Search, inspection, bounded context for a question, and impact, over the index.
- The `atlas` command line.
- A wiki of the project, where the explorer opens (ADR 0039): numbered pages that read top to
  bottom (overview, how it is built, the main flows, the features, data and integrations,
  environments and operations, the terms), the system drawn by its parts (users, edge, gateway,
  apps, messaging, data, systems outside) from a flowchart the documents draw or from the records,
  a sequence or the steps of each flow, prose that `atlas summarize` writes with the number of the
  lines each sentence cites, and the same as Markdown with `atlas export --format wiki`.
- The explorer: one HTML file, opened from disk, that loads nothing from the network. An
  Overview with the structure, a structure diagram, the decision log and the known gaps; a page
  for every entity with its Deep Dive; search; and the Context Bridge, which turns a question
  about an entity into a prompt to copy. Every statement shows its status and where its evidence
  is. What a model wrote is shown only where `atlas summarize` was run, marked on every
  sentence as a generated inference with the lines it cites.
- Components (ADR 0027): the Overview opens with what the system is, then a diagram of the
  components of an environment and the flows between them (the resources of each module call or
  stack, by family; at most 30 boxes), what each component does, and why things are as they
  are: the decisions and comments that give a reason, and the settings that differ between
  environments with no reason recorded. `atlas export --format drawio` draws the same.
- Explanations (ADR 0027): `atlas summarize` has a model write what the project is, what each
  component does, how data moves, how the environments differ and where to look, citing
  excerpts of the sources that opt in. A check that uses no model keeps a sentence only where
  what it quotes is in the lines it cites. Providers: a program such as `claude -p`, the
  Messages API with a key from the environment, or a fake. The files are listed before anything
  is sent; `--dry-run` sends nothing.
- Features (ADR 0029): with `"features": true` on a source (which `atlas init` writes; ADR 0095), the features its documents name are
  recorded from the names and headings of the documents: each with its category, the documents
  that specify and design it, its parts, where a user reaches it (screens, endpoints, menus,
  commands), the components its documents name and what is not known, all as inferences. The
  Overview says what the system is, roughly how it is built, then what it does: a map of the
  features a user reaches, with how they work inside, rules across features, procedures and
  technical documents folded apart (ADR 0030, 0031; `featureRules` orders the categories and
  says what a document is before the table). What the rules cannot decide, a model is asked.
  `atlas features`, the `features` tool of `atlas mcp` and `atlas export --format feature-map`
  (Markdown a team keeps) read the same.
- Japanese (ADR 0019): the explorer speaks English and Japanese, by the browser's language or
  a switch in its bar (`?lang=ja` in the address works too). `atlas` speaks Japanese with
  `--lang ja` or a Japanese locale, and JSON stays English. Decision records and requirements
  written in Japanese are read, and search folds full-width letters and half-width kana.
- Learning: questions about a project at four levels (what a thing is, how things are
  connected, why something was decided, what a change reaches), written by fixed rules from
  records that are confirmed and whose evidence can be read. What is unknown or inferred is never a
  right answer and never a wrong one; a proposal or a disagreement is asked about only with its
  standing (what it would change, what the sources disagree about), never as a fact. A learner's answers are kept apart
  from the index, with spaced repetition, a list of what the learner does not know yet, and
  questions that are asked again when their evidence changes. On the command line (`atlas quiz`)
  and as a mode of the explorer.
- `atlas mcp`: a local Model Context Protocol server over standard input and output. It serves
  search, inspect, context, impact and the records a quiz question may rest on. It opens no port
  and has no tool that writes. `integrations/` holds what Claude Code and Codex need to use it.
- A provider interface for a model that may propose claims for sources that opt in. What it
  proposes is recorded as an inference and never as evidence.
- An evaluation harness that takes curated questions three ways: reading the project, an agent
  without an index, and Context Atlas. It has run without a model only.
- Six synthetic fixtures under `examples/`: an AWS/Terraform project, a research study, a code
  base in three languages, an Azure/Terraform repository of environments that call shared
  modules, an AWS/Terraform repository of modules that uses the whole AWS vocabulary, and a
  CloudFormation project of stacks in a stack, exports and a serverless template.

## Use

Requires Go 1.26 to build. The binary needs nothing at run time; a Git source needs `git` 2.31
or later on the path. Nothing is installed globally and nothing is downloaded: the module has no
dependency.

```sh
go build -o atlas ./cmd/atlas               # one file, about 11 MB
./atlas init --dir /path/to/project         # writes .atlas/config.json there
./atlas init --ignore-fixtures --dir /path/to/project  # and leaves out examples/, testdata/ and the like
./atlas index --dir /path/to/project        # builds .atlas/atlas-index.json; later runs update it
./atlas index --full --dir /path/to/project # works every document through again
./atlas status --dir /path/to/project       # what the index holds and how it was built
./atlas status --changes --dir /path/to/project  # what changed in the sources since
./atlas status --verify --dir /path/to/project   # reads every cited line again
./atlas search "backup retention" --dir /path/to/project
./atlas search "retention" --tag storage --dir /path/to/project   # only records tagged storage
./atlas decisions --dir /path/to/project    # decisions newest first, their tags, what replaced each
./atlas decisions --tag storage --since 2026-01-01 --dir /path/to/project
./atlas rules --dir /path/to/project        # the rules of the decisions, held to the configuration; --check exits 1 on a conflict
./atlas inspect <entity-id or path> --dir /path/to/project
./atlas context "why is retention 14 days" --dir /path/to/project
./atlas impact <entity-id or path> --dir /path/to/project
./atlas explore --dir /path/to/project      # writes .atlas/explorer.html; open it in a browser
./atlas sync --allow-network --dir /path/to/project   # what changed at the remote sources, indexed, and the page; for a schedule (docs/keeping-up-to-date.md)
./atlas export --out atlas.html --dir /path/to/project   # one file to share
./atlas export --format drawio --out structure.drawio --dir /path/to/project   # the components, for draw.io
./atlas export --format drawio --level resources --out resources.drawio --dir /path/to/project
./atlas features --dir /path/to/project   # the features the documents name
./atlas export --format feature-map --out docs/features --dir /path/to/project   # as Markdown to keep
./atlas export --format wiki --out docs/wiki --lang ja --dir /path/to/project   # the wiki as Markdown, with Mermaid
./atlas summarize --provider command --dry-run --dir /path/to/project   # what would be sent
./atlas summarize --provider command --command "claude -p" --allow-network --lang ja --dir /path/to/project
./atlas ask "who sends the invoices?" --allow-network --dir /path/to/project   # an answer, every sentence cited
./atlas serve --allow-network --dir /path/to/project   # the explorer on 127.0.0.1 with a panel to ask questions, in threads
ATLAS_MODEL=sonnet ./atlas serve --allow-network --dir /path/to/project   # the same, with another model of claude -p
./atlas quiz --dir /path/to/project         # questions to answer now; no answers shown
./atlas quiz answer <question-id> <option> --dir /path/to/project
./atlas quiz run --dir /path/to/project     # a session at the terminal
./atlas quiz progress --dir /path/to/project
./atlas doctor --dir /path/to/project
./atlas mcp --dir /path/to/project          # for an agent: a server on standard input and output
```

`go run ./cmd/atlas <command>` runs it from source without building a file first.

`atlas export --format drawio` writes the resources and components of the index as an
uncompressed draw.io file, inside their networks, templates and directories, with each AWS, Azure
or Google Cloud resource named by its icon in draw.io's own libraries; the file holds no picture.
`--seed <id>`, `--depth` and `--max-entities` draw a part of it. No icon set is in this
repository: their terms do not clearly allow it (ADR 0020). To see icons in the explorer, point
`atlas explore --icons <dir>` at icons you downloaded yourself, with an `icons.json` that maps a
type to a file (`{"aws_db_instance": "Arch_Amazon-RDS_48.svg"}`); they go into the page on your
machine only, and `atlas export` takes none.

Every command prints text for people, or one JSON document with `--json`. Output holds metadata
and locators, not the text of your sources; see `docs/security.md` for what `--evidence-text`
and `agentAccess` change. The index summarizes the sources it was built from: `.atlas/` ignores
itself in Git, and it should not be shared without a look at what it holds.

`atlas index` keeps what it made of each document in `.atlas/atlas-state.jsonl`, so that the
next run reads and works through only what changed. A file counts as unchanged by its size and
the time it was written, as it does for `make`; `--full` trusts nothing. The state holds records
and hashes, not your documents, and is as private as the index.

The variable files of Terraform (`*.tfvars`, `*.tfvars.json`) are where the values of each
environment are, and where a credential is most likely to be written down. A local source reads
them, and `atlas init` writes that it does, unless its entry in `.atlas/config.json` says not to
(ADR 0095):

```json
{
  "id": "src:project",
  "adapter": "git",
  "root": ".",
  "description": "Project files",
  "tfvars": false
}
```

What such a file sets is indexed, and a value is stated only when a variable of that name is
declared and not marked `sensitive`, and its name does not suggest a secret; the lines of what is
withheld are never quoted. Mark what must stay out as `sensitive`; see ADR 0015 and
`docs/security.md` for what is and is not caught.

The parameter files of CloudFormation are the same kind of file, and the same holds for them
with `"cloudformationParameters": true`. A value is then stated only when the template the file
is for is known and declares the parameter without `NoEcho`; mark what must stay out as
`NoEcho` (ADR 0017).

The explorer sets the environments of a project side by side. It works out which directories
are environments by a rule that names no tool (ADR 0025): a root that nothing calls, outside any
directory named `modules`, with a sign of a root (it calls a module, has a file of values of its
own, is named like a stage, or is in a directory such as `envs`), and alike with another root
beside it. Where the rule does not read a project right, the entry of the source names the
families, each with the directories of its environments relative to the source's root:

```json
{
  "id": "src:project",
  "adapter": "git",
  "description": "Project files",
  "environments": { "app": ["live/dev/app", "live/prod/app"], "edge": ["cdn/stg", "cdn/prod"] }
}
```

The explorer then sets exactly these side by side and works out no other environment of that
source; `"environments": {}` says it has none.

A source can be a repository on GitHub or a project in Jira Cloud. The configuration names what
to read; where the service is and the credential for it come from your environment, never from
the configuration:

```json
{ "id": "src:github", "adapter": "github", "repository": "acme/orders", "description": "Issues and pull requests" }
{ "id": "src:jira", "adapter": "jira", "project": "ORD", "description": "The ORD project" }
```

```sh
export ATLAS_GITHUB_TOKEN=...   # or GITHUB_TOKEN, GH_TOKEN, or a signed-in `gh`
export ATLAS_JIRA_URL=https://example.atlassian.net ATLAS_JIRA_EMAIL=... ATLAS_JIRA_TOKEN=...
./atlas index --allow-network --dir /path/to/project
```

A space of Confluence Cloud and a folder (or a shared drive) of Google Drive are read the same
way (ADR 0018). Give the folder by its ID, the end of its address:

```json
{ "id": "src:wiki", "adapter": "confluence", "space": "ENG", "description": "The ENG space" }
{ "id": "src:drive", "adapter": "gdrive", "folder": "1AbCdEfGhIjKlMnOp", "description": "Platform docs" }
```

```sh
export ATLAS_CONFLUENCE_URL=https://example.atlassian.net ATLAS_CONFLUENCE_EMAIL=... ATLAS_CONFLUENCE_TOKEN=...
export ATLAS_GDRIVE_TOKEN=...   # or GOOGLE_OAUTH_ACCESS_TOKEN, or application default credentials:
# gcloud auth application-default login --scopes=https://www.googleapis.com/auth/drive.readonly,https://www.googleapis.com/auth/cloud-platform
```

A decision record in Markdown may start with front matter (ADR 0186). The file stays the source
of truth; the index only reads it:

```markdown
---
id: adr-0042
status: accepted
date: 2026-03-04
tags: [storage, backups]
supersedes: [adr-0003] # or, in ADR 0003: superseded_by: [adr-0042]; either side is enough
relates: [adr-0007]
---

# ADR 0042: Keep backups for 14 days
```

Every key is optional, and a record without front matter is read by its status line and its
sections as before. A list may also be written as lines of `- item`, and a number alone (`0003`)
takes the prefix of the record's own ID. A value that cannot be read is ignored, and a record
named that is not indexed is a gap (an `unknown` claim), not an error.
`scripts/adr-front-matter.py` writes what can be derived mechanically into the records of this
repository.

`atlas decisions` (and the tool `decisions` of `atlas mcp`) lists the decisions newest first, with
their tags and what replaced each; `--tag` and `--since` narrow it, and `atlas search --tag` does
the same for a search. A decision another supersedes is never given as the rule now: a context
lists it under `replaced` with the decision that is, an impact says it apart from what was
decided, `ask` tells the model, and the decision log of the explorer says it with a link
(ADR 0187).

A record may also say what it decides of a value as rules, under `rules:` in its front matter
(ADR 0191), each with the words of its Decision section it rests on:

```yaml
rules:
  - id: prod-backups
    quote: Set the backup retention period of the production database to 35 days.
    subject: aws_db_instance.ledger
    attribute: backup_retention_period
    op: '='
    value: 35
    unit: days
    when: { environment: prod }
```

The author writes a rule and the review reads it beside the words it quotes; nothing derives one,
and no model is asked. `atlas rules` (and the tool `rules`) holds each rule to the value the index
states, of the environment it names: it holds (the setting is `decided_by` the record), it does
not (a `conflict`, and the record `contradicts` the setting), a proposal asks for another value,
or it was not checked and why. Two rules of adopted records that cannot both hold are a conflict
too, unless one `replaces` the other. A rule another `replaces`, or of a record another
supersedes, is shown as `replaced` and is not held to the index, and `--check` does not fail on it.
A rule that cannot be read stops nothing: `atlas rules`
says on which line of which record it is.

A record may also say when it is to be looked at again, under `revisit:` (ADR 0192): the condition in
prose, and the names of what in the index it hangs on (a setting, a resource, a constant, a file,
another record):

```yaml
revisit:
  - when: Backups are kept for less than four weeks
    about: aws_db_instance.ledger.backup_retention_period
```

When what it hangs on changed, `atlas status --changes` and `#/gaps` of the explorer say what
changed, and that the condition **may** have been touched. Whether it is met is for a person to
say. It stays on the list until the lines of the entry are edited (a comment such as
`# looked at 2026-12-23` is enough), the change is undone, or the record is superseded. A name
nothing in the index has is a gap.

A page filed among decision records (under a page called Decisions or ADR), labelled `adr`, or
titled `ADR 7: ...` is read as a decision record, as a file in `docs/adr/` is. Of a drive, Docs,
Sheets (the first sheet), Slides and text files are read; anything else is listed and says that
its content was not read.

Without `--allow-network` such a source is skipped: nothing is asked and nothing is read from the
environment. What was indexed from it before stays, marked as not checked in this run (`stale`), and
`atlas status` names it. When a service refuses the credential (a token that expired, or that may
not read the repository or the project), `atlas index` stops with an error that says what to do and
leaves the index as it was. It stops in the same way when a source of any kind cannot be read to the
end (a service that does not answer, a directory that is gone). A single file or a part of an item
that cannot be read does not stop it: what was indexed of it before stays, marked as not readable
now. Both adapters only read, and read nothing about who wrote what. Give them a token that can only
read. See ADR 0013 for what is recorded and `docs/security.md` for what a configuration you did not
write can and cannot do.

Your answers to questions are kept on this machine outside the project, in
`$XDG_CONFIG_HOME/context-atlas/learning/` (or `~/.config/context-atlas/learning/`), in a directory
of each project: by the ID it is registered under, or by a hash of its directory (`atlas quiz
answer` says where it wrote; a `.atlas/atlas-learning.json` an earlier version left in the project
is moved there once, by the first answer; ADR 0097), and in the explorer in the storage of your browser. Neither is part of the index or of
an exported file, and the two are not synchronized.

For an agent, see [`integrations/`](integrations/README.md). What `atlas mcp` returns goes to
the agent that asked: with a hosted model it has left the machine.

An exported file holds metadata and locators: names, descriptions and statements are short pieces
of your sources, and whoever gets the file gets them. So does whoever gets a prompt copied from
it. Write an export outside the project, or it is indexed as a file of the project next time.

## Develop

Go 1.26 for the index, search and the command line; Node 24 and pnpm 10 for the explorer.

```sh
gofmt -l . && go vet ./... && go test ./...   # the Go code; gofmt must print nothing
pnpm install
pnpm check                                # the explorer, and that it agrees with the Go read path
pnpm exec playwright install chromium     # once, for the browser tests
pnpm e2e
```

`pnpm check` builds and runs the Go programs, so it needs both toolchains. CI also runs
`staticcheck`.

See `AGENTS.md` for the working rules.

## Documentation

- [Architecture](docs/architecture.md)
- [Roadmap, acceptance criteria and what has been measured](docs/roadmap.md)
- [Security](docs/security.md)
- [The explorer's contract](docs/explorer-contract.md)
- [The explorer's design](docs/design.md)
- [Integrations for agents](integrations/README.md)
- [Decision records](docs/adr/), starting with the [spec critique](docs/adr/0000-spec-critique.md)

## License

[MIT](LICENSE). The packages are marked `private`, so npm refuses to publish them, and the Go
packages are all `internal`, so no other module can import them.
