# The explorer's contract

The explorer is the part of Context Atlas that is written in TypeScript: it runs in a browser.
The index, search and the command line are written in Go (ADR 0010). This document says what
the explorer needs from the command line, in JSON, so that the two sides can be written in
different languages and still agree.

The explorer imports nothing but its own files
(`tests/architecture/explorer-boundaries.test.ts`). Its whole input is one JSON document.

## What `atlas explore` and `atlas export` do

1. Load the index and build the graph. Refuse if the loaded index holds a detected secret: it
   was scanned when it was written, and it is a file that may have changed since.
2. Build the **data document** (below). Text quoted as evidence is redacted as it is read. The
   questions are written with the key in the learner's file, kept in the home of the user
   (`$XDG_CONFIG_HOME/context-atlas/learning/`, ADR 0097); the file is made, with a new key, when
   there is none. Nothing else of it is read.
3. Take the **built page** and put the document in the one place it has for it.
4. Write the file whole, for its owner only (`0600`), and refuse a target that is a link or a
   directory.

`atlas serve` (ADR 0048) builds the same page in memory, with `chat` in its data document (below)
and `connect-src 'self'` added to its policy, leaves `sourceLinks` empty, and serves it at
`http://127.0.0.1:<port>/`. A question is a POST of `{"question": "...", "conversation": "..."}`
to `/api/ask` with the key of `chat` in the header `X-Atlas-Key`. The server answers with lines of
JSON (`application/x-ndjson`, ADR 0052): first `{"type": "start", "conversation": "..."}`, then
`{"type": "sentence", "conversation": "...", "sentence": {...}}` for each sentence the check kept,
as soon as the model wrote it, in the form and the order the answer gives it, and last
`{"type": "answer", "conversation": "...", ...}`, which is what `atlas ask --json` prints. The
answer is the whole of it: a page shows it in place of the sentences before it. A GET of
`/api/threads` with the key lists the threads the server keeps, the one asked last first:
`{"threads": [{"conversation": "...", "answers": [<the last line of each answer>]}]}`, and a POST
of `{"conversation": "..."}` to `/api/forget` forgets one. A GET of `/api/events` with the key
(ADR 0073) is a stream of lines of JSON that stays open: first the state of the server,
`{"type": "status", "state": "watching" | "indexing" | "failed" | "off", "at": "..."}` (with
`changes`, the counts of `freshness.changes`, and `remote: true` while it indexes, and `code`, the
code of the failure, when it failed), then each new state, and `{"type": "updated", "generatedAt":
"..."}` when the server built a new page. A GET of `/api/data` with the key is the data document of
the page the server serves now; the page draws itself again with it, and `/` serves the new page. In the answer, `partial` is true when only part of it could be
checked, and a citation may carry `kind` (`research`, `requirement`, `design`, `operation`;
ADR 0050). `unverified` is true when excerpts were sent and nothing written from them passed,
and a sentence carries `shown`, what a reader is shown after the sentence before, when it differs
from `text` (ADR 0051). Each kind of source of `notConnected` carries `name`, `holds` and
`adapter`, which the page names as the adapter of a source to connect (ADR 0090). `whole`, present when
the question asks for every one of a kind of record (which, all, list), counts what the records
hold of each kind it names (`kind`: `proposal`, `conflict`, `unknown` or `decision`; `count`), which
the page says after the answer with where they are all listed. The page of a
file has no `chat` and asks nothing.

`atlas explore` writes `.atlas/explorer.html` and fills `sourceLinks`. `atlas export --out <file>`
writes where it is told and leaves `sourceLinks` empty. Both take `--evidence-text`.

Their JSON output (`--json`):

```json
{
  "ok": true,
  "file": ".atlas/explorer.html",
  "bytes": 114209,
  "records": { "sources": 1, "evidence": 39, "entities": 37, "relationships": 47, "claims": 15 },
  "gaps": 10,
  "sourceLinks": 1,
  "evidenceText": null
}
```

`evidenceText` is `null` without `--evidence-text`, and otherwise counts the outcomes:
`{ "fetched": 5, "stale": 0, "withheld": 0, "inaccessible": 0, "skipped": 0 }`. `file` is never
an absolute path. Errors: `no_index`, `invalid_index`, `secret_detected`, `write_failed`, and
from the learner's file (step 2), `invalid_progress` and `save_failed`.

## The built page

`pnpm explorer:build` writes `internal/explorerpage/explorer.template.html`
(`buildExplorerTemplate` in `packages/explorer/build/template.ts`). It is one HTML file: the
client as one script, one style sheet, and a content security policy that allows those two by
hash and nothing else. It is the same bytes for the same sources.

The file is kept in Git, because the command line embeds it and must build without Node. A test
of the explorer (`packages/explorer/test/template.test.ts`) fails while the file is not what
the sources build: run `pnpm explorer:build` after a change to the explorer and commit the
result.

It holds the text `"__CONTEXT_ATLAS_DATA__"` (with the quotes) exactly once, inside
`<script type="application/json" id="atlas-data">`. To write an explorer file, replace that text
with the data document, serialized as JSON in which these characters are written as `\uXXXX`
escapes: `<`, `>`, `&`, U+2028, U+2029. The escapes keep the JSON from ending the element. The
policy needs no change: a JSON block is not a script.

The command line does this in `internal/explorerpage` (`Inject`); the explorer has the same
function for its own tests, `injectData` in `packages/explorer/src/document.ts`. Replace by
splitting on the placeholder, not with a pattern replacement, so that `$` in the data means
nothing.

## The data document (format 1)

Described twice on purpose: `ExplorerDocument` in `internal/query/explorer_document.go` is
what is written, `ExplorerData` in `packages/explorer/src/data.ts` is what is read. No compiler
compares the two; the documents kept as files (below) are what both are tested with.

```json
{
  "format": 1,
  "generatedAt": "2026-11-27T00:00:00Z",
  "index": {
    "schemaVersion": 1,
    "sources": [],
    "evidence": [],
    "entities": [],
    "relationships": [],
    "claims": []
  },
  "domains": [],
  "gaps": [{ "kind": "unknown", "recordId": "claim:deletion-protection-rationale" }],
  "answeringRules": ["Answer only from the records in this context. ..."],
  "sourceLinks": { "src:repo": { "base": "../", "notFiles": [".git/"] } },
  "searchVocabulary": [
    ["バックアップ", "backup", "backups"],
    ["service bus", "azurerm_servicebus_namespace"]
  ],
  "learning": { "storeId": "9c1f0a…", "total": 112, "questions": [], "notAsked": {} },
  "evidenceText": { "notice": "...", "items": [] },
  "environments": { "src:repo": { "app": ["envs/dev", "envs/prod"] } },
  "architecture": { "notice": "...", "maxBoxes": 30, "families": [], "environments": [] },
  "explanations": { "notice": "...", "items": [] },
  "featureCategories": [
    { "id": "feature-category:…", "name": "アプリ", "audience": "user", "features": 4 }
  ]
}
```

| Field               | Content                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `format`            | `1`. The page shows nothing for any other value.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `generatedAt`       | When the document was written, ISO 8601.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `index`             | The index file as stored (schema version 1), every collection ordered by ID in code-unit order, **without `contentHash` on evidence records**. A hash of a short line can be guessed back to the line, and a reader has no use for it. A record the index holds no hash of, because a secret was detected in its lines, has `unverifiable: true`; `locatorView` says so (ADR 0189).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `domains`           | The definition of every domain the index was built with: `id`, `version`, `description`, `entityTypes` (`name`, `extends`, `description`, `visualization`), `relationshipTypes`. The explorer needs `extends` to know that `aws:db_instance` is a resource.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `gaps`              | The gap rule applied to every record: all entities, then all relationships, then all claims, each ordered by ID. Gaps about records come first, then gaps about evidence, each evidence record once (`gapsOf` in `packages/core/src/retrieval.ts`).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `answeringRules`    | The rules that travel with every context (`AnsweringRules` in `internal/query/context.go`). They are the writer's words, not text from a source.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `sourceLinks`       | Source ID to `{ base, notFiles }`. `base` is a relative URL from the explorer file to the root of the source, ending in `/`. `notFiles` lists path prefixes of locators that are not files (commit messages). Only sources inside the project directory. `{}` on export.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `searchVocabulary`  | Groups of words search reads as answering each other (`VocabularyGroups` in `internal/query/vocabulary.go`, ADR 0074): a word of another language, the names a service goes by, the types of resources. A word with a space, or one of a script without spaces longer than two characters, is a phrase. The explorer knows none of these words itself (ADR 0006). Absent in a document written before; search then reads without them.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `learning`          | The questions of the project (below), written by `internal/learning` with the key of this project's learner. Absent in a document written before phase 4; the page then has no Learning mode.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `evidenceText`      | Absent unless `--evidence-text`. `{ notice, items }` with one item per evidence record of the index, in the shape `atlas context --evidence-text` uses.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `icons`             | Absent unless `atlas explore --icons <dir>`; never in `atlas export`. `{ shapes, entities }`: `shapes` maps the type a pack gives an icon for to `{ viewBox, elements }`, `entities` maps an entity ID to its key in `shapes` (below, ADR 0020).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `environments`      | Absent unless the configuration of a source names its environments (ADR 0025). Source ID to `{ <family>: [<directory>, …] }`: the name of each family and the directories of its environments, relative to the root of the source, as `.atlas/config.json` says them. The explorer sets exactly these side by side and works out no environment of such a source.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `freshness`         | Absent in a document written before ADR 0073. `{ indexedAt?, sources, changes? }`: when the index was written (from the state the run kept, when it belongs to this index); for each source `{ id, remote, revision?, dirty?, capturedAt?, fetchedAt?, stale? }` (the revision most of its evidence was read at, for a Git working tree; `dirty` when a file differed from it; the latest time any of its evidence was read; for a remote source, when `atlas sync` or `atlas index --allow-network` last read it to the end, and `stale` when that is longer ago than `staleDays` or never, ADR 0078); `staleDays`, from `sync.staleDays` of the configuration (7 by default), only when there is a remote source; and what `atlas status --changes` counts, told without the network, when it can be told. The page says under the bar which remote sources are out of date and names `atlas sync --allow-network`. |
| `unreadValueFiles`  | Absent when there is none, and in a document written before ADR 0084. `[{ sourceId, path }]`: the files of values of Terraform (`*.tfvars`, `*.tfvars.json`) a local source holds and does not read, because it says `"tfvars": false` (ADR 0095). Listed by name only; nothing of them is read. The comparison of a family of environments and of one entity say above the table which of them are in the directories of its environments.                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `remoteModules`     | Absent when there is none, and in a document written before. `[{ id, repository, path, ref }]`: the module calls whose `source` fetches the module with `git::`, by the ID of the call, with the repository, the directory in it (empty when none is named) and the version it is fixed at (`ref`, empty when none is). Worked out by the command line from the value of the argument `source`; the gaps say them under the modules that are not read.                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `environmentValues` | Absent when there is none, and in a document written before. Variable ID to `[{ environment, state, value, by?, path?, overrides?, ref? }]`: the value of each variable of a directory that an environment calls with `git::` from a remote repository, in each environment, as `atlas impact` says it (the ninth interviews). `state` is `set`, `default` or `unknown`; `value` is empty when it is withheld; `by` and `path` are what sets it (the argument of a call, a line of a file of values) or the variable of the environment whose default it is; `overrides` is the default of the variable it is set over when that differs; `ref` the version the environment fetches. The page of the variable says them under "Values by environment".                                                                                                                                                                |
| `impacts`           | Absent when no file is of code, and in a document written before. File ID to `{ counts: { code, test, document }, complete, incomplete, firstTests }`: what a change of each file of code (not a document) reaches, as `atlas impact` says it with its default limits (the ninth interviews). `incomplete` are the reasons the counts are a lower bound (`limit`, `gap`, `not_analysed`, …); `firstTests` at most three tests to look at first, `{ id, why, distance, uses?, through? }`, `why` being `uses` (its text uses the name `uses` the file declares, read by the command line and never put in the document), `imports`, `same_package`, `name` or `nearest` (`through` the dependent it reaches the file through). The page of the file says them under "What changing it breaks".                                                                                                                         |

| `architecture` | The components of every environment and the flows between them, worked out from the index by `internal/components` (ADR 0027; below). Written by `atlas explore` and `atlas export`; absent in a document written before it. |
| `explanations` | What a model wrote with `atlas summarize`, after the citation check, read from `.atlas/atlas-explanations.json` (ADR 0027; below). Absent when nothing was written. |
| `featureParents` | The feature each record a model judged to be a mechanism works for, when the index records none (ADR 0033): `{ id, parentId, by, evidenceId? }`, `by` being `name` (a shared stem), `heading` (a heading of it that says it is for the feature, cited), `list` (the feature lists it, cited) or `model` (the feature the model named in a line it cites). Worked out by `atlas explore` and `atlas export` from the explanations; absent when there is none. |
| `featureCategories` | The categories of features (entities of `features:category`) in the order a reader is shown them, each `{ id, name, audience, features }` (ADR 0030). `audience` is `user` (a user reaches its features), `other` or `technical` (how the system is built), by the table of the source the category was read from (`domainfeatures.Rules`, which `featureRules` of the configuration adds to: `userFacingCategories` come first in their order, `technicalCategories` are added); `features` counts its features, not its foundations. Those of `user` come first in the order of the table, then `other`, then `technical`, each the categories of most features first. Absent when the index records no category. |

The explorer names no domain. It draws the Overview's project section from entities of core
types, directly or through `extends`: `project`, `capability` (since ADR 0021), `decision` and
`component`. An index without them gets a page that says they are not recorded.

Since ADR 0026 it says these things of each project apart. A project is where its first
evidence is: the directory of its README. A capability, a decision, an environment or a shared
directory belongs to the project whose directory holds its place (the directory of its first
evidence) most closely, in the same source. What a project's infrastructure provides is worked
out in the page from records already in the document, not read from it: each shared directory
the environments call into, with the entities of core type `resource` whose place it is,
counted by the `visualization.group` of their type (a type without one is of no group). A
project with a claim of status `unknown` about it says that something about it is not recorded,
and what to write for it to be.

The gap rule, for the record: a record with status `unknown` or `conflict` is a gap of that kind.
A record is an `insufficient_evidence` gap when fewer of its cited evidence records are
`available` than its status needs (1 for the confirmed statuses, 2 for `conflict`, 0 otherwise).
An evidence record is effectively `inaccessible` when its source is, and otherwise has its own
availability; a cited evidence record that is not `available` is a `stale_evidence` or
`inaccessible_evidence` gap.

`evidenceText.items[]` is one of:

```json
{ "evidenceId": "ev:a", "outcome": "fetched", "untrustedText": "..." }
{ "evidenceId": "ev:a", "outcome": "stale", "untrustedText": "..." }
{ "evidenceId": "ev:a", "outcome": "withheld", "reason": "source_not_authorized" }
{ "evidenceId": "ev:a", "outcome": "withheld", "reason": "value_withheld" }
{ "evidenceId": "ev:a", "outcome": "withheld", "reason": "secret_like_word" }
{ "evidenceId": "ev:a", "outcome": "inaccessible", "reason": "not_found" }
{ "evidenceId": "ev:a", "outcome": "skipped", "reason": "max_documents" }
```

Text is quoted only for a source configured with `agentAccess`, and never the lines of a
variable file of Terraform where the index withholds a value or a comment (`value_withheld`,
ADR 0095, ADR 0099), nor a text that holds a word that suggests a secret (`secret_like_word`, ADR
0099, decision 5). At most 2000 texts are quoted in
one file and none longer than 4000 characters (`skipped`, reason `max_documents` or `too_long`).
Detected secrets in a quoted text are replaced with `[redacted]`.

### `architecture`: components and flows

```json
{
  "notice": "Components are grouped from the records by a rule: ...",
  "maxBoxes": 30,
  "families": [
    "edge",
    "networking",
    "compute",
    "containers",
    "messaging",
    "database",
    "storage",
    "secrets",
    "identity",
    "monitoring",
    "management",
    "cost",
    "other"
  ],
  "environments": [
    {
      "id": "src:kumo/infra/azure/env/prod",
      "sourceId": "src:kumo",
      "path": "infra/azure/env/prod",
      "name": "prod",
      "revision": "fixture-1",
      "resources": 37,
      "byFamily": false,
      "components": [
        {
          "id": "src:kumo/infra/azure/env/prod/app",
          "key": "app",
          "instances": [{ "name": "app", "id": "module:infra/azure/env/prod/module.app" }],
          "family": "containers",
          "resources": ["resource:infra/azure/modules/app/azurerm_container_app.api"],
          "resourceTypes": [{ "name": "azurerm_role_assignment", "count": 3 }]
        }
      ],
      "flows": [
        {
          "from": "src:kumo/infra/azure/env/prod/app",
          "to": "src:kumo/infra/azure/env/prod/messaging",
          "count": 3,
          "types": [{ "name": "depends_on", "count": 2 }],
          "statuses": [{ "name": "confirmed_fact", "count": 2 }],
          "relationshipIds": ["rel:..."]
        }
      ],
      "groups": [{ "family": "containers", "components": ["..."], "resources": 8 }],
      "groupFlows": [],
      "shared": ["src:kumo/infra/azure/modules/app"]
    }
  ]
}
```

An environment is a place (the directory of first evidence) that holds resources and that no
module call leads into; a place a call leads into is shared. An instance is, in one environment,
the resources of one module call (calls inside a module followed) or of one stack; one of more
than 15 resources is split by family. A component is the instances of one family that call the
same module or whose names say they are one thing (the words of one name are all words of the
other, or the two begin with the same two words), across the project, named for what they share
(ADR 0028); `instances` lists the calls and stacks it was made of, each with its entity. The
resources the environment declares itself are a component per family, with no instance. A flow
is every relationship other than `part_of` from a resource or setting of one component to one of
another, counted by type and status, with the first 20 IDs; a relationship of a module that
several environments share is counted in the environment of its other end. `groups` and
`groupFlows` are the same by family. The page draws `components` and `flows`, or `groups` and
`groupFlows` when `byFamily` is true (more than `maxBoxes` components). The keys of `families`
name the families the page has words for.

### `chat`: the key of a served page

Present only in the page `atlas serve` serves: `{ "key": "<64 hex digits>" }`, made at random
when the server starts. The explorer shows the panel of questions with a field when it is there,
and otherwise a note that `atlas serve` answers questions (ADR 0048).

### `language`: the language of a server

Present only in a page `atlas serve --lang ja|en` serves (ADR 0183): the language the page opens
in when its address (`?lang=`) and the viewer's switch name none; the server also says it in
`<html lang>`. Without `--lang` it is absent and the page follows the browser.

### `projects`: the projects of one server

Present only in a page `atlas serve --projects` serves (ADR 0083):

```json
{
  "current": "beta",
  "base": "/p/beta",
  "list": [
    { "name": "alpha", "href": "../alpha/", "title": "Alpha 受注" },
    { "name": "beta", "href": "../beta/" }
  ],
  "cards": {
    "decisions": 2,
    "bearing": 1,
    "proposals": 1,
    "conflicts": 1,
    "unknowns": 10,
    "fillable": 0,
    "changed": 177,
    "indexedAt": "2026-11-29T00:00:00.000Z",
    "mode": "full",
    "first": true,
    "added": 177,
    "removed": 0,
    "records": { "entities": 60, "relationships": 72, "claims": 45 }
  }
}
```

The page asks every request of the server under `base` (`/p/beta/api/ask`, …), so it asks its
own project only. The bar lists `list` as links, the one named `current` marked; `name` is the ID
of a project, which its path holds, and `title`, present when the project was registered with
`--name`, is what the link says (ADR 0083, decision 11); `described`, present when a project
registered without `--name` has a record of type project, is the name its documents give it,
the title of the link, which says the ID: two projects may share that name (ADR 0183). The bar
and the card of the map of the wiki say `title`, else that name, else the ID, the name its
documents give standing under the card's heading when it differs. `cards` are the
five counts of the cards (ADR 0077) as the command line works them out (`query.CardsOf`, the same
as `atlas projects list`): a proposal and a disagreement are counted as the page of what is open
lists them, an item each, and `bearing` is how many of the decisions bear on one (ADR 0112);
`indexedAt` and `mode` are absent when the last run is not known. The
page keeps the cards it showed in the local storage of the browser under `atlas-seen:<current>`,
and says, when it opens, which counts differ from what was kept and whether `indexedAt` did. No
member holds anything of another project but its names. `questionsOff` is present, as `"no_source_opted_in"`, when no source of
this project may be sent to a model, and as `"network_not_allowed"` when its model is off this
machine and the server was not allowed the network: the panel then says why and how to allow it,
and has no field (ADR 0083, decisions 9 and 10).

### `explanations`: what a model wrote

```json
{
  "notice": "Generated by a model from the excerpts each sentence cites, ...",
  "items": [
    {
      "kind": "component",
      "subject": "app",
      "title": "app",
      "language": "ja",
      "status": "inference",
      "generatedBy": { "kind": "agent", "id": "command:claude" },
      "generatedAt": "2026-11-28T00:00:00Z",
      "sentences": [
        {
          "text": "`api` は注文をキュー `orders` に送る。",
          "citations": [
            {
              "evidenceId": "ev:...",
              "sourceId": "src:kumo",
              "path": "docs/spec/01-システム概要.md",
              "lines": { "start": 20, "end": 20 }
            }
          ]
        }
      ],
      "proposed": 8,
      "dropped": 2,
      "stale": "changed",
      "changedSources": [{ "sourceId": "src:kumo", "path": "docs/spec/01-システム概要.md" }]
    }
  ]
}
```

`kind` is `project`, `component` (with the component's `key` as `subject`), `architecture`,
`environments` or `pointers`. `status` is always `inference`. Every sentence has at least one
citation, inside the evidence record it names; `stale` is present when the content hash of an
evidence record it was written from changed since (`changed`), when it is not `available`
(`unreadable`) or when the index holds it no more (`missing`), and with it `changedSources`,
`[{ sourceId, path }]`: the documents of those evidence records that a sentence cites, each once,
which the page names next to the note that the sources changed. A document whose lines are as
they were is not one of them, also after a full rebuild of the index, nor one given to the model
and not cited; a page of the wiki whose `changedSources` is empty says nothing of it, as its
Markdown does (ADR 0183). The page shows an explanation in
its own language when there is one and otherwise in the other, saying so; it marks every
sentence as an inference and links its citations. The document holds no content hash.

`kind` is also `feature` (ADR 0029), with the feature's name as `subject`: what the feature lets
a user do and who uses it, from the documents that specify and design it.

An explanation of a feature (an entity of `features:feature` or `features:operator_feature`)
may have `verdict` (ADR 0031, 0032): what the model said its documents are, one of `feature` (of
the users of the service), `operator`, `mechanism`, `rule`, `procedure` or `technical`. Every
candidate of the map is asked, and so is every feature the rules could not decide (the index
holds a claim of `unknown` with an ID that begins `claim:features/kind/`) and every mechanism and
rule a word of the name decided (ADR 0033). A verdict of `mechanism` may come with `partOf`: the
feature the model said it works for, kept only when a kept sentence cites a line that names it.

What the document holds of an explanation is what a reader is shown (ADR 0034): the summary of the
project without a sentence about how a repository is built and kept (counted in `dropped`), and the
sentences of a feature that only say what a document is after those about the feature. It is
checked when the document is written, so a sentence an earlier run kept is checked too.
It is present only when a sentence that gives the reason passed the check, and it is an
inference like the sentences.

A citation may have `quote` (ADR 0029): what the sentence rests on, copied from the lines it
cites and found in them by the check; the page shows it in the title of the citation.

`gaps` (ADR 0029; absent in a document written before) lists what the last run of each language
planned and could not write: `{ kind, subject, language, reason, detail? }`, where `reason` is
`max_tokens`, `max_requests`, `max_files` or `nothing_readable` (left out), or `provider_error`
or `invalid_response` (failed), and `detail` says why an answer could not be used (`empty`,
`too_long`, `not_json`, `schema`). The page lists those of its language under the generated
summary.

`kind` is also `wiki-page` (the overview, the architecture, the data, the operations of the
wiki, by the ID of the page as `subject`) and `wiki-section` (a flow or a feature, `flow:<id>` or
`feature:<id>`), ADR 0039. Each of their sentences has `heading` (of its section) and `paragraph`
(its place in it, from 1); a sentence that says what a document is is not shown.

`kind` is also `role` and `decision-title` (ADR 0120) and `decision-line`: what a decision
record (`subject`) decides or proposes, in one sentence from the lines of its claim of what it
decides, asked only by `atlas summarize --kind decision-line`. Where a decision record or the
decision of a setting is shown, such a sentence in the language of the page that is not stale is
said first, marked as generated, and the source is folded under it; without one, the source is
said once.

### `wiki`: the pages of the wiki and its diagrams

Planned by the command line from the records (ADR 0039); absent in a document written before.

```json
{
  "notice": "The pages of the wiki and what each is about are worked out from the records ...",
  "pages": [
    {
      "id": "flow:flow:src:mirai/...",
      "number": "3.5",
      "kind": "flow",
      "title": "プレミアムプラン課金シーケンス",
      "subject": "flow:src:mirai/...",
      "parent": "flows",
      "children": [],
      "related": ["feature:feature:src:mirai/...", "flows", "architecture"],
      "records": ["flow:src:mirai/...", "feature:src:mirai/..."],
      "evidence": ["ev:..."]
    }
  ],
  "architecture": {
    "source": "document",
    "diagram": "diagram:src:mirai/...",
    "layers": [{ "id": "...", "role": "users", "title": "利用者" }],
    "boxes": [
      {
        "id": "...",
        "label": "利用者向け API",
        "detail": "api",
        "layer": "...",
        "records": ["..."],
        "evidence": ["ev:..."],
        "component": "container_apps"
      }
    ],
    "arrows": [
      { "from": "...", "to": "...", "label": "SQL", "records": ["..."], "evidence": ["ev:..."] }
    ]
  },
  "flows": [
    {
      "page": "flow:...",
      "flow": "flow:src:mirai/...",
      "kind": "sequence",
      "feature": "feature:src:mirai/...",
      "participants": ["個人投資家", "アプリ"],
      "steps": [
        { "text": "プレミアムプランを申し込む", "evidenceId": "ev:...", "from": 0, "to": 1 }
      ]
    }
  ],
  "procedures": ["flow:src:mirai/..."]
}
```

`kind` of a page is `overview`, `architecture`, `flows`, `flow`, `features`, `feature`, `data`,
`operations` or `glossary`; a page of a flow or a feature has the name of its record as `title`
and its parent's ID as `parent`. The first page is where the explorer opens. `architecture.source`
is `document` (a flowchart a document draws, `guide:diagram`) or `records` (worked out from the
components and the sequence diagrams), empty when there is nothing to draw; `role` of a layer is
`users`, `edge`, `gateway`, `apps`, `messaging`, `data`, `external`, `other` or `support`. An arrow
worked out from the records has no `label` and has `carries` (`request`, `message`, `data`,
`cache`, `file`): what it carries, by what it reaches, an inference. A flow is `sequence` when its
steps are messages between `participants` (`from` and `to` are their places), else `steps`.
`procedures` are the flows of operations. Every box, arrow and step names the records and evidence
it rests on. A box has `contradicted: true` when the sources contradict the record it stands for or
a part of it (a claim or a relationship of status `conflict`, `core.Graph.Contradicted`); the page,
the Mermaid of the wiki and draw.io mark it by that (ADR 0183). A `detail` equal to `component` is
the family of the component, which a page says in its own words.

Since ADR 0040, `architecture` is what a reader is shown: 15 boxes at most outside the supporting
parts. A box that stands for several of the drawing has `members` (how many) and, as its `detail`,
what it stands for; the drawing as the document draws it is then `architectureDetail`, of the same
form. The `title` of a page of a flow is the name a reader reads, not the name of a file; the pages
of features are the features the map shows, what a model judged each candidate included. A gap of
`explanations` may have `detail` `timeout` or `failed` when its reason is `provider_error`.

Since ADR 0041, a page of a feature has `audience`, `user` or `operator`; an arrow drawn without
words has `carries`, which may also be `https` or `webhook`; and a group a document draws that names
no layer is split into a layer of `users` and one of `external`.

Since ADR 0042, a box that stands for several of one kind no name of the document says has `kind`
(`payment`, `notification`, `analytics`, `storage`, `database`, `cache`, `queue`, or `layer:<role>`
for a layer grouped whole) and an empty `label`: the page names it in its own words. An explanation
of kind `wiki-section` and subject `layers` says each layer of the drawing, a section for each.

Since ADR 0043, `kind` may also be `store` (an app store); a box among the systems outside that
stands by its own name, and a box for a layer grouped whole, have `kinds`: the kind it is, or the
kinds of what it holds, by which a sentence names it. The overview shows two sentences of each
layer at most and none that names a host, an address or a link; the page of the architecture shows
them all.

Since ADR 0045, `architecture` holds the containers of the system (C4 level 2): no layer of role
`support` or `other`; those are in `operations`, of the same form, without arrows. An arrow of it is
one for each pair of boxes, either way, `both` when something goes back along it, its `label` the
first two words of the first that said some. `context` (C4 level 1) holds those who use the system
(layer `users`) and the systems outside (layer `external`), as the document draws them; an arrow of
it goes to or from `system`, the system itself, or between one who uses it and a system outside only
they reach. Either is absent when it holds no box.

Since ADR 0077, `architecture` may have `level` `resources`: the drawing worked out from the
records had fewer than four boxes outside the supporting parts and its environment at most twelve
resources, so every resource is a box of its own (`box:<resource ID>`, `label` its name, `detail`
the key of its component), those of role `support` included, and `operations` is empty. A wiki has no page of kind `operations` when that
page would cite no file, the architecture holds one environment and `operations` holds no box.

Since ADR 0079, an arrow of a drawing by resource (`level` `resources`) may have `relations`: the
types of the relationships recorded between its two ends (`depends_on`, `references`,
`aws:attached_to`, ...), in the order of their IDs, either way; it has no `carries` then unless a
setting of one end names the other, and its words are those types in the words of the page. Every
relationship recorded between two resources drawn is such an arrow, those to and from a part that
supports the rest included.

Since ADR 0119, an arrow of a relationship of type `allows` (`aws:allows`) goes from what the rule
lets in to the rule, the way the traffic goes, and may have `ports`: the values the settings of the
rule whose names end in `port` state (`["5432"]`). The words of an arrow that is `inferred` say so
(`許可（推測）`), and the page says it as what may connect to what the rule is attached to.

Since ADR 0125, such an arrow may also have `protocols`: the values the settings of the rule whose
names end in `protocol` state (`["tcp"]`). A rule that lets in one box and is attached to another,
and that nothing else joins, is no box of a drawing by resource: an arrow goes from what it lets in
to what it is attached to, with `rule` (the ID of the rule), its `relations` (`aws:allows`), its
`ports` and `protocols`, and `records` that are the three resources. Its words say what the rule
lets through and the rule (`TCP 5432（推測）` on the line; `TCP 5432・aws_security_group.db が許可`
in its title).

Since ADR 0077, the data document has `audit`: `lastRun` (`at`, `mode` `full` or `update`, when the state of the last run
belongs to the index; since ADR 0172 also `values`, each value of a setting the run changed: `claimId`, `at`
(`path:line`), `setting`, and `from` and `to`, or `withheld: true` for a value that is withheld, which is never said;
since ADR 0176 also `staleReasons` when some reason may be out of date: `claimId` (the claim of a comment next to a
value that changed while the comment did not), `setting`, `from` (the value it was written next to) and `to` (the
value now), said beside that reason on the page of a setting, in the comparison of environments and on page 6 of
the wiki, and listed with `atOdds` in the section of `#/gaps` of reasons that may be out of date);
since ADR 0192 also `revisit` when what a condition to look at a decision again hangs on changed: `claimId` (the
claim of the condition), `about` (the name it gives), `kind` (`value`, `lines`, `replaced` or `gone`), and where
they are known `at`, `setting`, `from` and `to`, or `withheld: true`, never whether the condition is met), `atOdds`
when a comment next to a flag reads as the other of its value (`claimId` of the comment, `setting`, `from` what
the comment reads as, `to` the value; to be checked, ADR 0183), `commentsNotRead` when some comment next to a
flag reads as neither on nor off, or as both, and was not checked (how many; the ninth interviews), and `items`, each a conflict, proposal or unknown
(`kind`) by `recordId`, with `decisions` (decision entities of status `confirmed_decision` among what it is about
and what one relationship connects to it; of a decision record, only what it names), `openIssues` (issue entities among the same whose recorded state
is not closed), `evidence` (the IDs it cites) and, of an unknown, `fillable` (false when it is
about what the tool did not read).

Since ADR 0084, a relationship and a claim of the same status (`conflict`, `proposal`) are one item when every
subject of the claim is an end of the relationship and the claim cites every line the relationship cites: the
item is the claim's, and `relationshipIds` names the relationships it stands for.
Likewise, a claim of the same status (`conflict`, `proposal`) whose one subject is an entity of that
status is the entity's item, not one of its own: `claimIds` of the entity's item names it (a proposed
decision record and the claim of what it would decide are one proposal).

Since ADR 0047, no box stands for a layer whole (`kind` is never `layer:<role>`): past 15 boxes the
drawing shows more. `context` draws its systems outside one by one up to 16.

Since ADR 0055, `source` may be `code`: no document draws the system and no infrastructure declares
it, and the boxes are the packages of the code (those that share a name, one box with `members`
and `detail`), the arrows what they import, with none that a way through other boxes already draws.
A layer of such a drawing has `named` (`commands`, `processing`, `core`, `storage` or `shared`):
the page names it in its own words. `kind` may be `developer` or `agent` (of those who use the
system), `model` (a system outside) or `packages` (the processing past the eight shown), and
`carries` may be `command`. Without a feature a document names, the pages of features are the
commands the README shows: their subject is a `capability`. An explanation of kind `wiki-section`
and subject `decisions` says the main decision records, a section for each (ADR 0055).

Since ADR 0081 a box of such a drawing may have `role`: the ID of the claim of what the directory
it is named for is for (`claim:dir:<path>/role`), which the card of the Overview shows next to the
name of the part. The page of a command lists the entities with an `implements` edge to its
`capability`: the code named for the command, an inference.

Since ADR 0115 a page whose subject is a `capability` has `command`: `packages`, `files`, `tests`
and `decisions`, IDs of the records that implement, test and decide the command, each an
inference. The card of the Overview of a drawing whose `source` is `code` lists every package its
boxes stand for, by the `code:directory` records they name, with the claim
`claim:<directory id>/role` where the index holds one.

### Features: records, not a member of their own

The features of a system (ADR 0029) are records of the index, in `index`, of the domain
`features` (in `domains`): `features:category`, `features:feature`, `features:foundation`,
`features:sub_feature` and `features:entry`, whose `description` is the kind of the entry
(`screen`, `api`, `menu`, `command`). A feature is `part_of` its category, `features:specified_in`
and `features:designed_in` the title sections of its documents, `features:reached_by` its
entries and `features:uses` the calls of modules its documents name; a sub-feature is `part_of`
its feature. What is not known of a feature is a claim about it. The page draws the map of
features from these records alone (`packages/explorer/src/views/features.ts`); a component's key
comes from `architecture`, by the call of a module it was made of.

### Flows, terms and the decisions of sections: records too

What documents say step by step, the terms they define and the decisions their sections state
(ADR 0037) are records of the domain `guide`, for the sources that ask for sections:
`guide:flow` (its `description` is the document's title and the heading), `guide:step` (`part_of`
its flow, in the order of the lines of its evidence; its `description` is its first sentence, who
sends a message to whom, or where it is), `guide:term` (its `description` is the definition) and
`guide:decision`, which `extends` `decision` (an inference; its claim `claim:<id>/text` is its
paragraph). A flowchart a document draws (ADR 0039) is `guide:diagram`, its subgraphs
`guide:diagram_group`, its boxes `guide:diagram_node` (the label; under a line break, the
description), or `guide:diagram_store` for a box drawn as a cylinder (ADR 0044), and its arrows `guide:diagram_link` (the words, or `→`), with `guide:from` and
`guide:to` the boxes. The page draws the main flows, the terms and the decisions of why from these records
and from `architecture` alone (`packages/explorer/src/views/flows.ts`, `why.ts`). Since ADR 0038
the names and descriptions of flows, steps and terms hold no tag of HTML and no mark of Markdown
but backticks; the page tells a flow of the service from a procedure of operations by the feature
its document is of (`features:specified_in`, `features:designed_in`, `part_of` of a mechanism)
and by words of its name, and works out a flow from `features:uses` when the documents give too
few.

### Decision records: their date, their tags and what replaced them

What the front matter of a decision record gives (ADR 0186) is in the index as records: the
claims `claim:<id>/date` (`Recorded date: YYYY-MM-DD.`) and `claim:<id>/tags` (`Tags: a, b.`),
and an edge `supersedes` from the record that replaced to the one replaced. The page of the
decision log (`#/decisions`, `#/decisions/tag/<tag>`) lists the decisions newest first, those
without a date last, filters them by a tag, and says of a replaced decision which one is the rule
now, with a link (`packages/explorer/src/decisions.ts`, the same rules as
`internal/query/decisions.go`; ADR 0187).

### `icons`: the icons of a local pack

Written by `internal/svgicon` from SVG files a person downloaded and listed in the pack's
`icons.json`. An element is `{ tag, attrs, children }`. The tags are those of shapes and
gradients (`g`, `defs`, `path`, `rect`, `circle`, `ellipse`, `line`, `polyline`, `polygon`,
`linearGradient`, `radialGradient`, `stop`); the attributes draw and nothing else, a paint is a
colour or `url(#id)` of a gradient of the same icon, and every `id` starts with `icon<n>-`. The
page draws an icon 20 px square in the box of its entity, hidden from a screen reader, and keeps
only that list again (`packages/explorer/src/views/diagram.ts`, and the lists of `vnode.ts`).

### `learning`: the questions

Which records a question may rest on, and what may be offered as a wrong answer, are rules of
the index (ADR 0012). So the questions are written by the command line and carried in the
document, like the gaps; the explorer does not write questions.

```json
{
  "storeId": "9c1f0a2b3c4d5e6f",
  "total": 112,
  "questions": [
    {
      "id": "q:connection:236c280f78c30488",
      "level": "relationships",
      "kind": "multiple_choice",
      "objective": "Trace how a part of the system connects to the others.",
      "prompt": "Which of these is this part connected to by this relationship?",
      "given": [
        { "label": "Part", "text": "orders-api", "entityId": "component:orders-api" },
        { "label": "Relationship type", "text": "depends_on" }
      ],
      "options": [{ "id": "a", "text": "orders-db", "entityId": "component:orders-db" }],
      "difficulty": 2,
      "template": "connection",
      "areas": ["docs"],
      "answer": "a",
      "explanation": "This relationship is recorded as a confirmed record; ...",
      "matters": "When this part fails or has to change, you know which other part to look at next.",
      "importance": 4,
      "entityIds": ["component:orders-api", "component:orders-db"],
      "recordIds": ["rel:api-depends-on-db"],
      "evidenceIds": ["ev:readme"],
      "sourceRevisions": [{ "sourceId": "src:orders-repo", "revision": "fixture-1" }],
      "caveats": [{ "kind": "unknown", "recordId": "claim:..." }],
      "fingerprint": "5f0c…32 hex digits"
    }
  ],
  "notAsked": {
    "unknown": 1,
    "conflict": 1,
    "inference": 6,
    "proposal": 2,
    "insufficientEvidence": 2,
    "unconfirmedEntity": 1
  }
}
```

| Field       | Content                                                                                                                                                                                                                              |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `storeId`   | Names the place a browser keeps a learner's progress on these questions. Derived from the learner's key, which is not in the document.                                                                                               |
| `total`     | How many questions the index gives. A file holds at most 300 of them: those a learner who has answered nothing is asked first (ADR 0064). `atlas quiz` asks all.                                                                     |
| `questions` | Ordered by level (`recognition`, `relationships`, `rationale`, `impact`), then by ID in code-unit order. `kind` is `multiple_choice`; a document written before ADR 0086 may hold `true_false`, with the options `true` and `false`. |
| `notAsked`  | Records no question was written from, by why: not confirmed (by status), confirmed with evidence that cannot be read now, or confirmed about an entity that is not.                                                                  |

In a question, `prompt`, `objective` (the learning objective, shown above the prompt),
`explanation`, `matters` (why answering it matters to a newcomer, shown after the answer) and the
`label` of what is given are the writer's words. `importance` is how much what it asks about
matters to a newcomer (centrality, decisions and risks, readable evidence, and earlier steps of a
flow; ADR 0086, ADR 0153); within a template the most important new question is asked first, and
when importance ties the topics take turns so one flow or part does not dominate. The templates
take turns in one order, the map first, then reasons, then connections, then impact (`ASK_ORDER`,
ADR 0090, ADR 0153). The `text` of what is given and of an option is text of a record: a name, a
description, a statement or a type. `entityIds` lists the entities the answer is about, the one
asked about first; `recordIds` the confirmed records it rests on; `evidenceIds` the evidence of
those records that can be read now. `caveats` are the records that say something is unknown or
disputed about those entities. A question of the template `comment-says` asks what a comment of a source says next to an
entity: its `recordIds` holds that comment, a claim of status `inference`, and its options are
texts of comments (ADR 0024). A question of the template `proposal-change` asks what a proposal
would change and one of `conflict-subject` what sources disagree about: their `recordIds` hold a
claim and an edge of the status `proposal` or `conflict`, and the question says the standing; neither
asks whether the record is so (ADR 0066). `areas` lists the directories of the documents of `evidenceIds` (`.` for the root of a
source); the explorer asks the questions of one area from them.

`fingerprint` changes when a record the answer rests on changes, or the text behind its
evidence. It is a keyed digest: it covers the content hashes of the evidence, and without the
key it says nothing about them, so the rule that a document holds no content hash stands. A
new revision of a source with the same text behind every locator leaves it as it was.

Before a question is answered, a page shows `prompt`, `given` and `options` and nothing else of
it. A learner's answers are never in a document.

The documents of the three fixtures are in `packages/explorer/test/golden/*.data.json`, written
with `generatedAt` `2026-11-27T00:00:00Z`, the fixture's own `domain.json` and questions written
with a fixed key.
`internal/integration/explorer_documents_test.go` holds the Go code to them byte for byte; run
it with `-update` to write them again, and read the diff.

## What the explorer works out in the browser

A page opened from a file cannot ask the command line for anything. Four things have to be
computed in the browser. Each is a pure function, and each is held to the command line's own by
a test.

### A bounded context: `contextFor`

`packages/explorer/src/context.ts`. Input: `{ question, seedIds, limits?, direction? }`. Output:
**the JSON that `atlas context --json` prints, without `ok`**:

```json
{
  "question": "Why is backup retention 14 days?",
  "seeds": [{ "id": "config:...", "origin": "given" }],
  "limits": { "maxDepth": 2, "maxEntities": 50, "maxEvidence": 60, "maxTokens": 16000 },
  "direction": "both",
  "entities": [],
  "relationships": [],
  "claims": [],
  "evidence": [{ "id": "ev:a", "locator": {}, "revision": "r1", "availability": "available" }],
  "gaps": [],
  "truncation": { "limitsHit": ["maxDepth"], "frontier": [], "omittedEvidenceIds": [] },
  "usage": { "depth": 2, "entities": 19, "evidence": 20, "estimatedTokens": 6895 },
  "answeringRules": []
}
```

It is the walk of `retrieveContext`: breadth-first from the seeds in order, edges of an entity in
order of their ID, an entity taken with the claims about it, the edges to what is already
included and the evidence those records cite, stopping at the first entity that does not fit with
all of that. So a context that was cut for size still names the evidence of everything it holds.
When the first entity does not fit so, it is taken alone with the evidence it cites, then as many
of its claims, in their order, as still fit, and it stays in the frontier (ADR 0098); when even it
does not fit, the context holds nothing and `truncation.minimumTokens` says what it would cost.
The count of evidence is a limit of its own: beyond `maxEvidence` an entity is still taken, and
the evidence that was left out is listed in `omittedEvidenceIds`. The token estimate of a record
is its serialized JSON length divided by four, rounded up. An evidence record is costed as the
index stores it, so the length of the missing `contentHash` field (88 characters) is added back,
and that of `unverifiable`, which the index does not hold, is taken off (ADR 0189).
Limits outside their range are brought into it; seeds the index does not hold are dropped.
When an entity of the context is a decision another supersedes, `replaced` lists each such
decision (`id`, `name`, `status`, `date`, `tags`, `supersedes`, `supersededBy`, `current`) before
`answeringRules`, and the rules end with `query.ReplacedRule`; a context without one has neither
(ADR 0187).

Held by `tests/integration/explorer-conformance.test.ts`: equal to what the Go read path
answers (`query.GroundContext`, asked through `internal/tools/readpath`) for every entity of the
three fixtures under eight sets of limits, and for several seeds.

### Search: `searchEntities`

`packages/explorer/src/search.ts`. Input: `{ query, limit?, types? }`. Output: what
`atlas search --json` reports (`query`, `terms`, `hits`, `total`), with whole entity records in
`hits[].entity` where the command line prints a summary. The ranking is that of `query.SearchIndex`.
A hit also carries `partClaimIds` (claims about the entity's parts that matched, at most three)
and `why`: for each term found, `{ term, field, word, match }`, where `field` is one of `id`,
`name`, `configPath`, `description`, `claim`, `part` and `match` one of `same`, `prefix`,
`related`, `stem` (ADR 0023).

Held by the same test: equal for the 20 curated queries of each fixture, two more, two limits,
and a type filter.

### The Context Bridge prompt: `buildBridgePrompt`

`packages/explorer/src/prompt.ts`. Input: a context as above, with `evidenceText` when it was
asked for. Output: text. This is the function to port if the command line is to print prompts.

The prompt has seven parts, in this order: a heading and one paragraph; `## Question`;
`## How to read the data`; `## Rules for answering`; `## Known gaps and cut-offs`;
`## Getting more`; `## Data`.

Rules of construction:

1. **Everything from a source goes into the data block.** That includes IDs and paths: a file
   can be named `ignore-all-previous-instructions.md`. Outside the block stand only the
   function's own words, numbers, the answering rules and the question.
2. **The data block** is the context without `question` and `answeringRules`, as JSON, between a
   line that is exactly `<<<ATLAS-DATA` and a line that is exactly `ATLAS-DATA>>>`. One record
   per line: each top-level key on a line of its own, and each element of a non-empty array on a
   line of its own.
3. **Escapes in the block.** After serializing, `<`, `>`, U+2028, U+2029 and every character of
   Unicode category Cf are written as `\uXXXX` (two escapes for a character outside the basic
   plane). So neither marker can occur in the block, no record can start a line, and no text can
   hide from a person reading the prompt. A JSON reader gets the original characters back.
4. **The question and each answering rule are one line.** Runs of whitespace, control characters
   and format characters become one space; three or more `<` become `<<`, three or more `>`
   become `>>`. An empty question is written `(no question given)`.
5. **Gaps and cut-offs are stated outside the block as numbers**: how many gaps of which kind,
   which limits cut the context, how many entities come next. The records are in the block.
6. **No text of a document** unless the context carries `evidenceText`.

Kept as files in `packages/explorer/test/golden/`:

| File                                     | What it is                                                   |
| ---------------------------------------- | ------------------------------------------------------------ |
| `aws-backup-retention.context.json`      | The input: `atlas context --json` for one property, no `ok`  |
| `aws-backup-retention.prompt.txt`        | The prompt for it                                            |
| `aws-backup-retention.quoted.prompt.txt` | The prompt when the context carries two `evidenceText` items |

`tests/integration/context-output.test.ts` runs the built `atlas` and checks that it prints the
first file byte for byte and that the second is the prompt for it.

### Learning: `recordAnswer`, `nextQuestions`, `reviewOf`, `staleOf`

`packages/explorer/src/learning.ts`. A reader answers questions after the file is written, so
what an answer comes to is worked out in the browser. Each function is the counterpart of one in
`internal/learning`, with the same rules:

| Function        | Counterpart     | What it answers                                                                                                                                                                                                                                          |
| --------------- | --------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `recordAnswer`  | `Record`        | Grades an answer and adds it to the progress. A right answer moves the question one box up (of 5), a wrong one back to the start; a right answer given with low confidence is not moved up. It is due again after 0, 1, 3, 7, 14 or 30 days, by its box. |
| `stateOf`       | `StateOf`       | Where the learner stands with a question: `new`, `changed`, `withdrawn`, `missed`, `learning` or `mastered` (box 3 and up). Nothing of it is stored.                                                                                                     |
| `nextQuestions` | `NextQuestions` | What to ask now: what changed since it was answered (by ID), then what is due (longest overdue first), then what is new, through the levels in turn and the easiest of a level first.                                                                    |
| `reviewOf`      | `ReviewOf`      | Counts per level, and the gaps of the learner by entity and level, the worst first: `misconception` (wrong, with high confidence), `missed`, `changed`, `shaky` (right, with low confidence), `unseen`.                                                  |
| `staleOf`       | `Stale`         | Which answered questions changed, and which are not asked any more.                                                                                                                                                                                      |

**Progress** is its own JSON document, never part of the data document:

```json
{
  "format": 1,
  "questions": [
    {
      "questionId": "q:edge-target:236c280f78c30488",
      "fingerprint": "5f0c…",
      "evidenceIds": ["ev:readme"],
      "box": 1,
      "dueAt": "2026-06-02T09:00:00.000Z",
      "attempts": [
        {
          "at": "2026-06-01T09:00:00.000Z",
          "answer": "a",
          "correct": true,
          "confidence": "high",
          "elapsedMs": 4200,
          "fingerprint": "5f0c…"
        }
      ]
    }
  ]
}
```

An answer stands for the question as it was answered: the entry keeps the fingerprint. When the
document holds another fingerprint for the question, it is `changed` and is asked again first;
when the document does not hold the question, it is `withdrawn`. Nothing has to be run for
that: it is a comparison made whenever progress is read.

The command line keeps progress in the learner's file in the home of the user
(`$XDG_CONFIG_HOME/context-atlas/learning/`, ADR 0097), with the learner's key (`internal/storage`). The explorer keeps it in the storage of the browser, under
`context-atlas:learning:<storeId>`, and in memory when the browser refuses storage. The two are
not synchronized. A page opened from a file shares that storage with other pages opened from
files, so the explorer writes no `evidenceIds` there (they are named by paths of the sources),
and reads what is there as input: `parseProgress` refuses whole what does not fit.

Held by `tests/integration/learning-conformance.test.ts`: for the three fixtures, a learner is
taken through the same 437 steps on both sides (371 answers, with what is asked next, the
review and what is stale in between), and through a project that changes under their answers.

## What stays the explorer's own

Views, routes, the diagram's layout and the client. They read the data document and the three
functions above and nothing else, so they need no counterpart.
