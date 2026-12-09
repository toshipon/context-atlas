---
id: adr-0015
date: 2026-11-27
---

# ADR 0015: Terraform across directories, variable files, comments, and an Azure vocabulary

- Status: proposed. It is implemented, because the experiment it serves could not be run again
  without it. The owner has not reviewed it; "Open to revisit" lists what most needs a ruling.
- Date: 2026-11-27
- Changed by: ADR 0095 (the files of values and the sections of documents are read by default).
- Builds on: ADR 0004 (claim status), ADR 0005 (security boundaries; its ignore list could not
  be shortened), ADR 0006 (domains), ADR 0008 (the pipeline), ADR 0010 (recorded outputs),
  ADR 0012 (questions rest on confirmed records), ADR 0014 (an update equals a full rebuild).

## Context

A first run of the H1 experiment, on a repository of Terraform for Azure, could not be judged:
Atlas did not follow the repository. Every resource and variable was recognised, but a
reference stopped wherever it met a module, a local value or a data source; no edge joined two
directories; the `.tfvars` files that hold the values of each environment could not be read at
all; the reasons, which in such a repository are comments next to a setting, were not indexed;
a search in Japanese found a sentence only by its beginning; and a context for a question named
a fraction of the files a right answer rests on, cut by its limits almost every time.

The owner decided to strengthen the reading of Terraform first and run the experiment again
with harder questions. Nothing of that repository was used here. `examples/synthetic-azure-project`
is a made-up repository of the same shape, with tables written by hand, and everything below is
measured on it.

No core principle changes. Three things a reader of earlier ADRs would not expect are flagged
in "What changes for an existing project".

## Decisions

### 1. The reading of Terraform is a package; a provider is a vocabulary; Terraform is read once

`internal/terraform` holds the HCL reader, the extractor and a linker. It names no provider.
`domainaws` and `domainazure` are vocabularies: entity types, and rules for what a reference
means beyond a dependency. A vocabulary is data (`terraform.Vocabulary`), and several merge
into one.

The command line builds one extractor and one linker from every domain of a provider a project
uses. Two extractors, one per provider, would each make the same records for the same file, and
where they differ in the type of an entity the pipeline keeps neither. `core` is untouched and
names no provider, as before (`internal/archtest`).

### 2. What a file declares, and what an expression names

| Declared                            | Entity                                          | Type                           |
| ----------------------------------- | ----------------------------------------------- | ------------------------------ |
| `resource`, `data`                  | `resource:<dir>/T.N`, `resource:<dir>/data.T.N` | of the vocabulary, or resource |
| `module`                            | `module:<dir>/module.N`                         | component                      |
| a property of one of those          | `config:<dir>/<address>/<path>`                 | configuration                  |
| `variable`, a local value, `output` | `config:<dir>/var.N`, `local.N`, `output.N`     | configuration                  |
| an entry of an object written out   | `config:<dir>/<declaration>/<path>`             | configuration                  |
| `moved`, `removed`, `import`        | `config:<dir>/<kind>.<address>`                 | configuration                  |
| an assignment in a `.tfvars` file   | `config:<file>/<path>`                          | configuration                  |

No entity type was added to core, and no `terraform:` vocabulary: a module call is a component,
a data source is a resource that is read and says so in its description. A type is worth
adding when a view needs to tell it apart (ADR 0006); none does yet.

A value written as an object was one value that spans lines, located and not copied. Each of its
entries is now configuration of its own: `var.container_apps_sizing.core_api.cpu defaults to
0.25`. An entry names what its value names; the object around it does not name it again.

What names a variable, a local value or an output `references` it. What names a resource, a
data source or a module `depends_on` it, said of the declaration the name stands in. The names a
`dynamic` block and a `for` expression give their elements are not references; they were read
as resources and dropped as dangling.

`count` and `for_each` give a claim about the resource and about every variable and local value
in the expression, so that what toggles a resource is found from either side. `moved`, `removed`
and `import` give a claim that states what the block states, and says "not stated" for what it
leaves out.

### 3. A module call is followed

- A variable of a module `depends_on` the argument of each call that sets it. The document
  that makes the call says so, as an edge into the other directory.
- Configuration that reads `module.name.output` `references` that output.
- A call `depends_on` everything its module declares.

The last two need every document, so a linker adds them, from what a run keeps of each
document: which modules it calls, what it declares, where it reads an output. It keeps
identifiers, line numbers and hashes and no text (ADR 0014), and a test compares an update with
a full rebuild after a change in a module.

A module is one declaration for several calls. The graph holds the declaration once: a resource
of a module is one entity however often the module is called. That is what the source says, and
it is the limit of what follows from it: what is true of one call is not kept apart from what
is true of another.

A module from a registry or from a path that leaves the source is not read, and an `unknown`
claim says so.

### 4. A variable file is read only by a source that is told to, and states only what a declaration allows

`*.tfvars` is on the list of what no source lists (ADR 0005), because such files commonly hold
credentials, and a caller could add to that list and not take from it. They are also where the
values of each environment are. A source of the filesystem or the git adapter now reads them
when its entry in `.atlas/config.json` says `"tfvars": true`. Nothing else was taken off the
list, and the same files written as JSON stay unread.

Whether a value may be stated is said where its variable is declared, which is another
document. So:

- Read on its own, a variable file gives entities and no value.
- The linker states a value when a variable of that name is declared in the source and no
  declaration of that name is sensitive, and then by the rule for any value: not under a name
  that suggests a secret, not when it spans lines.
- `sensitive` is taken for true unless it is a plain `false`.
- With a Terraform document in the source that could not be read, or one in the JSON syntax,
  nothing a variable file of that source sets is repeated: that document may be the one that
  declares a variable sensitive.
- The text of a variable file is read again in every run and nothing of it is kept, so what a
  run remembers holds no value the index withholds.

A variable `depends_on` what the variable file of its own directory sets. A file kept apart
from what declares its variables is read the same, without that edge: which root it is for is
not in the source.

### 5. A comment is a claim, and never more than an inference

The comment directly above a block, an attribute or an entry, with no empty line between, and
the one behind it on its line, is recorded as a claim about what it stands on, citing the lines
of the comment: `A comment on revision_mode of azurerm_container_app.main says: ...`. It is
searchable by its words and by a number such as `#4203`.

Its status is `inference`, with confidence 0.5, whatever the comment says. The task asked for
"inference unless it states a decision explicitly". No rule was found by which the text of a
comment can be known to state a decision: a decision record has a status line that says it was
adopted, a comment has none, and a rule on words ("decided:") would be one an injected comment
can satisfy. So a comment is never confirmed, no question of a quiz rests on one (ADR 0012), and
a decision that is explicit belongs in a decision record.

A comment next to a value that is withheld may be the value: an assignment left as a comment, a
note of what it was. Such a comment is located and not repeated. So is one that reads as if it
gave a secret, and, in a variable file, one that assigns a name whose value could not be stated.

### 6. An Azure vocabulary

Fourteen entity types for `azurerm` resources, and eight relationships: a private endpoint
`connects_to` its target, a diagnostic setting `monitors` its target and `sends_to` its
destinations, a role assignment `grants_on` its scope and `grants_to` its principal, a container
app `runs_in` its environment; a subnet association means a network security group is
`attached_to` a subnet, and a virtual network link that a private DNS zone is `linked_to` a
network. For that a rule can start at the resource that names, hold whatever is named, take a
data source, or join what two attributes of one resource name.

In a repository of modules the attribute of such a rule names a variable. The linker follows
the value, from the variable to the argument of each call, through local values and outputs, to
the resources it comes to, and records the edge as an `inference` with confidence 0.8, citing
the line in the module and the line that names the resource. It is an inference because it is
worked out and because of the limit in section 3: it says what is so in some call.

`azure` is a built-in domain, used like `aws` when a configuration names none.

### 7. Search over text without spaces, and hyphenated names

A word was a run of letters and digits, so a Japanese sentence was one word. In a run written in
kana or ideographs every pair of neighbouring characters is now a word, in the index and in the
query alike. Words joined by hyphens are one more word after their parts. The explorer searches
by the same rule, written a second time, and the conformance test holds the two together.

Pairs of characters need no dictionary and no dependency (ADR 0010). They cost precision: a
query matches wherever its pairs occur, in any order. The ranking weighs a rare pair above a
common one, and a query whose pairs are all found above one that matches some.

### 8. A record is taken into a context with its evidence; the defaults follow a measurement

A walk spent its budget on entities, claims and edges, and evidence was added afterwards from
what was left: nothing, once the budget had cut the walk. A deeper walk made it worse. A record
is now taken in together with the evidence it cites, at one cost, and the walk stops at the
first entity that does not fit with all of that. The count of evidence stays a limit of its
own. The explorer walks by the same rule.

The defaults were then chosen on the fixture, over a grid of limits (14 questions, 53 files):

| Limits                                                     | Files named | Questions with every file | Mean size |
| ---------------------------------------------------------- | ----------- | ------------------------- | --------- |
| at `97a125c`: 3 seeds, 20 evidence, 8,000 tokens           | 17          | 0                         | not taken |
| the same limits and the old rule, on what is read now      | 14          | 0                         | 7,693     |
| the same limits, new rule                                  | 41          | 6                         | 7,515     |
| 5 seeds                                                    | 45          | 8                         | 7,745     |
| 5 seeds, 40 evidence                                       | 46          | 8                         | 7,668     |
| 5 seeds, 40 evidence, 12,000 tokens                        | 47          | 9                         | 11,396    |
| **5 seeds, 60 evidence, 16,000 tokens**                    | **49**      | **11**                    | 14,788    |
| the same with depth 3                                      | 50          | 11                        | 15,208    |
| 5 seeds, 60 evidence, 24,000 tokens, depth 3, 100 entities | 50          | 11                        | 22,683    |
| every limit near its maximum                               | 52          | 13                        | 122,096   |

Chosen: 5 seeds for a question, 60 evidence records, 16,000 estimated tokens. Depth 2 and 50
entities stay; a deeper walk gained one file. Sizes are estimated tokens, one run each; nothing
in a run varies. The second row is why the rule had to change before any default: with more
read of each file, the old rule named fewer files than it did at the start, because the walk
filled its budget sooner.

Every one of the 14 contexts is still "cut by a limit". That count cannot fall on a connected
graph: a bounded walk always has a frontier, and `maxDepth` says so. It is how a context says
there is more, not a failure.

An impact answer holds no evidence, so its walk takes none.

## What changes for an existing project

- **A Terraform comment is indexed.** It was never read. The attempt of M9 that is written in
  one now adds one record, an inference, and reaches a prompt inside the data block like any
  stored text; the tests say so. No attempt changes the standing of a record.
- **The note "modules, data sources and local values are not analysed" is gone**, because they
  are. A reference to a module nothing declares is an edge to nothing, dropped and reported.
- **A context is larger by default**, and names more of its evidence. On the curated questions
  of the AWS fixture a context is 7,792 estimated tokens on average (5,732 before) and holds
  every piece of evidence for 10 of 10, as before.
- **`azure` is used by default.** `atlas doctor` lists it, and an explorer file holds its
  vocabulary.
- **A hyphenated query has one term more**, so its scores differ.

The recorded outputs of ADR 0010 were changed on purpose and accepted, and no other way:

- 282 of 1,819 recorded invocations of the command line: 163 of `context` and 2 of `impact`
  (the limits they print, the rule of section 8, the larger budget), 14 of `search` (a
  hyphenated query), 36 of `doctor` and 2 of `index` (the list of domains), and 65 of `explore`
  and `export`, where only the hash of the explorer file differs.
- 10 of 250 generated projects: those in which a resource names a module, or a line that starts
  with `#` stands above a block or an attribute of a `.tf` file.
- 0 of 800 recorded readings of the HCL reader. What it returned before is unchanged; it keeps
  more.

`go test ./... -run <test> -accept-vectors` is new: it records the digests of generated inputs
whose result differs, as `-accept` does for the command line. Two commit messages of this branch
state other counts for the invocations they accepted (97 and 261); the numbers above are counted
from the files.

## Measured

On `examples/synthetic-azure-project`, by `internal/integration/azure_fixture_test.go`, which
fails when a number moves. Before: `97a125c`, with the configuration `atlas init` writes.
After: this branch, with `"tfvars": true`.

| Measure                                                           | Before          | After           |
| ----------------------------------------------------------------- | --------------- | --------------- |
| Entities: in the tables / extracted / correct                     | 284 / 155 / 140 | 284 / 284 / 284 |
| Edges: in the tables / extracted / correct                        | 409 / 157 / 157 | 409 / 409 / 409 |
| Edges between two directories                                     | 0               | 80              |
| Edges of the vocabulary found through a module, of 6              | 0               | 6               |
| References dropped because nothing declares what they name        | 3               | 0               |
| Comments a claim states, of 18                                    | 0               | 18              |
| Values a claim states, of 12                                      | 1               | 12              |
| Switches (`count`, `for_each`) a claim states, of 4               | 0               | 4               |
| Values that must be withheld, found anywhere in the index         | 0 (not read)    | 0               |
| Files a right answer rests on that the context names, of 53       | 17              | 49              |
| Questions whose context names every file, of 14                   | 0               | 11              |
| Japanese queries with the entity in the first five / first, of 20 | 2 / 1           | 20 / 16         |

Precision and recall are both 1 after, against tables written by the same author as the
extractor. The tables were written from the files before the extractor was changed, and two
expectations were changed afterwards, both for the rule in section 5 that a comment next to a
withheld value is located and not repeated. One fixture of 21 files measures what was built
for it; it does not predict a repository of hundreds.

## Limits

- **One declaration, several calls** (section 3). An edge through a module says what is so in
  some call.
- **The reader is not a parser of HCL.** It reads structure and keeps expressions as text.
  Lists of objects are not read entry by entry; an object built by a `for` is one value; a
  variable set by `-var`, by an environment variable or by a `*.auto.tfvars` precedence is not
  told apart from one set in `terraform.tfvars`.
- **A resource that joins two others is read where it names both directly**, not through a
  module.
- **A comment is attached by position.** A comment above a `locals` block as a whole, and one
  behind a block on one line, stand with nothing.
- **Pairs of characters** find a word wherever its pairs occur.
- **A hash of a withheld line is in the index.** Evidence cites lines by the SHA-256 of their
  text, also for a value that is withheld, and a hash of a short line can be guessed. It stays
  in the index file, written for its owner next to the source; no output of a command and no
  explorer file holds a content hash. A keyed hash would close it and is a change to the index
  format, so it is left for a ruling.
- **Not read:** `.tf.json`, `.tfvars.json`, `.tftpl`, Word, PDF and spreadsheet files, Logic
  Apps definitions, pipeline YAML, and entities in the body of Markdown beyond decision records
  and requirement headings.

## Open to revisit

1. Whether a comment may ever be more than an inference (section 5), and by what rule.
2. Whether `"tfvars": true` should also be an option of `atlas init`, or stay something a
   person writes into the configuration by hand. It is by hand now, on purpose.
3. The defaults of section 8. They double the size of a context. They are measured on one
   fixture.
4. Whether module calls should become instances in the graph, so that what is true of one call
   is kept apart from another. It would change what an entity of a module is.
5. A keyed hash for evidence (Limits).
