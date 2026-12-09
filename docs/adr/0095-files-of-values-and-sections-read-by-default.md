---
id: adr-0095
date: 2026-11-30
---

# ADR 0095: Files of values and the sections of documents are read by default

- Status: proposed. The owner decided both defaults on 2026-11-30 and has not reviewed this
  record. It changes a sentence of `docs/architecture.md` (Terraform: "A variable file is read at
  all only by a source whose configuration says `"tfvars": true`"), flagged here for the owner. No
  other principle of that document changes: nothing below states a record, a status or a reason.
- Date: 2026-11-30. Decision 6 added on 2026-11-30 by the owner's decision.
- Changes: ADR 0015, section 4 (a variable file is read only when a source says so); ADR 0084,
  decision 1 ("They are still not read by default"); ADR 0027 (sections only for a source that
  asks); ADR 0062, decision 3 (the measures are kept by keeping sections off).

## Context

The second interviews of 2026-11-30 used the multi-environment fixture again. Its comparison of
the environments said "0 differences" until `"tfvars": true` was set: the values that differ are in
`infra/envs/*/terraform.tfvars`, which a source did not read unless told. ADR 0084 made the absence
said; a reader still took the comparison for what the project sets. The owner decided that the
files of values are read by default.

The questions of learning that teach the map of a project (ADR 0090: `flow-step`, `term-meaning`)
and the features (ADR 0029) rest on the sections of documents, which were recorded only for a
source that said `"sections": true`. The owner decided that they are recorded by default, and
asked that what this costs the measures be said and, where a measure falls, listed with its
reason.

## Decisions

### 1. A source reads its files of values unless it says `"tfvars": false`

`tfvars` defaults to true for `filesystem` and `git`. `atlas init` writes `"tfvars": true` into the
configuration it creates, so that what is read is said where a reader looks. A configuration that
says `"tfvars": false` is kept as it is and reads none. The files of values are `*.tfvars` (which
holds `terraform.tfvars` and `*.auto.tfvars`) and, from now on, `*.tfvars.json`: a JSON object whose
members are read as the assignments of a file in HCL, an object of a member as its entries. A
string of that file is read as it reads, with its escapes undone, before a rule looks at it, so
that `api_token` is a name that suggests a secret like `api_token`. Nothing else leaves the
list of what no source reads (ADR 0005).

What `atlas index`, `atlas doctor` and the explorer said of unread files of values (ADR 0084) is
said only of a source that says `"tfvars": false`, in words that name that setting: "N files of
values are not read (the source says "tfvars": false; remove it, or set it to true, to read
them)."

### 2. What a file of values holds that may be a secret reaches no output

What a file of values sets is stated as ADR 0015 decided: only when a variable of that name is
declared in the source and no declaration of it is sensitive, never under a name that suggests a
secret, a comment next to a withheld value located and not repeated. That held for the index; it
did not hold for the text behind the evidence. With `agentAccess`, `atlas context --evidence-text`
quoted the line `ops_contact = "..."` of a variable declared sensitive, and the comment above it,
and `atlas ask` and `atlas summarize` sent the same lines to a model a source opted into
(`agentExtraction`). Reading the files by default would have sent them for every project that
gave either.

So the lines of a file of values on which the index withholds a value or a comment are never
quoted: an evidence record of such a file whose lines meet the lines of a claim that withholds
(`terraform.Withholds`) is `withheld` with the reason `value_withheld` in every place that quotes
text (the explorer, `context --evidence-text` and the tool of `atlas mcp` that returns it), and is
not sent by `ask` or `summarize`. A line that states a value that may be stated is quoted as
before. `TestASecretInAFileOfValuesReachesNoOutput` writes a variable declared sensitive, a name
that suggests a secret, a value of a variable no file declares, an assignment left in a comment and
a value in a file in JSON, and holds the index, the state, the explorer file, `context`, `inspect`,
`search`, `ask`, `summarize` and what the model was sent to none of them.

### 3. A source records the sections of its documents unless it says `"sections": false`

`sections` defaults to true, and `atlas init` writes `"sections": true`. What a document says step
by step, the terms it defines and the decisions its sections state (ADR 0037) come with them.
Features stayed off by default here; decision 6 turns them on in what `atlas init` writes. A
configuration that says `"sections": false` is kept as it is.

### 4. A section is not a second answer to a key

The table of risks of ADR 0059 names what mitigates a risk by a key (`ADR 0003`), and a key two
entities answer to names neither. With sections recorded, the heading of ADR 0003 answered to it as
the decision did, and the edge `decision:adr-0003 mitigates risk:...` was lost. That was the edge
ADR 0062 measured as lost. A section is the part of a document that says something, not a thing a
table names: the linker of the settings does not take one as an answer to a name or a key.

### 5. What the measures come to, and what is listed

The built indexes of ADR 0056 (`atlas init` and `atlas index` of each fixture), on this branch
before and after the change (`go test ./internal/integration -run
'TestMetadataSearchQuality|TestFixtureContractOnTheBuiltIndex|TestTheWaysToAnAnswerOnTheCuratedQuestions|TestTheBuiltIndexAgainstTheGroundTruth' -v`):

| Measure                                      | Before                               | After                                |
| -------------------------------------------- | ------------------------------------ | ------------------------------------ |
| M4 (AWS): questions with all evidence, of 10 | 9; mean 7170.5 tokens (4227 to 7948) | 9; mean 7291.5 tokens (4875 to 7832) |
| M8: gaps (AWS, code)                         | 0, 1                                 | 0, 1                                 |
| M13 (AWS): top 5 / top 1, of 20              | 20 / 17                              | 19 / 17                              |
| M13 (code): top 5 / top 1, of 20             | 17 / 13                              | 15 / 13                              |
| M13 (research): top 5 / top 1                | 1 / 1                                | 1 / 1                                |
| ground truth: gaps (AWS, research, code)     | 2, 21, 3                             | 2, 21, 3                             |

The three queries that fell out of the top 5 (`how long are database backups kept`, `validate
sku`, `why is validation shared`) fell for one reason: the heading of a decision record and its
`Context`, `Decision` and `Consequences` are hits next to the decision, and take the places of the
setting, the file and the decision. They are listed in `testdata/built-index-gaps.json`. The same
reason moves three measures pinned elsewhere: the contexts of the Azure fixture name 43 files of
53 (45; q04 is cut by depth as well), the Japanese fixture finds 19 of 20 queries in the first five
(20; `ALB のアクセスログの保存先`), and the large project 18 of 21 grouped (19; `why is Overseer only
in production`). By decision 1, the wiki of the big-picture fixture keeps 133 citations (137): the page of the
environments is sent what each environment sets, and two procedures that came last are left out.

ADR 0062 proposed to read sections without writing them into the index ("C"). The owner chose to
have them in the index. What is left to do is a rule of search, and of `search.ts` with it: a
section ranks after the record of the document it is part of, when both answer. It is not made
here; it changes how search ranks every project and needs its own measure.

The size and the time of an index, by `atlas init` and `atlas index` of a copy of each fixture's
`source/` (and of a clone of this repository with `--ignore-fixtures`), with the binary of `main`
and of this branch on the same tree, five runs each, the median:

| Project           | Bytes before | Bytes after | Entities before / after (sections, files of values) | Seconds before / after |
| ----------------- | ------------ | ----------- | --------------------------------------------------- | ---------------------- |
| AWS               | 93,025       | 111,383     | 54 / 73 (19, 0)                                     | 0.06 / 0.04            |
| AWS Terraform     | 584,478      | 616,049     | 316 / 335 (5, 14)                                   | 0.09 / 0.07            |
| Azure             | 537,547      | 602,594     | 289 / 324 (5, 30)                                   | 0.09 / 0.10            |
| multi-environment | 496,335      | 523,122     | 290 / 305 (1, 14)                                   | 0.09 / 0.08            |
| variable-files    | 47,499       | 70,889      | 32 / 49 (6, 10)                                     | 0.04 / 0.04            |
| big-picture       | 1,447,849    | 2,376,551   | 701 / 1,307 (354, 20)                               | 0.17 / 0.19            |
| this repository   | 5,375,924    | 6,875,375   | 928 / 1,976 (1,048, 0)                              | 7.31 / 8.65            |

The fixtures take under a fifth of a second either way; the differences of their times are within
what five runs of one binary differ by, except the big-picture fixture, whose index is 64% larger
(0.17 to 0.18 seconds before, 0.19 to 0.20 after). The times of this repository were taken while
other work ran on the machine (load average about 14): five runs gave 6.64 to 8.46 seconds before
and 6.38 to 9.93 after, and six runs taken in turn gave a median of 9.67 before and 9.37 after. No
difference of time is claimed for it.

### 6. `atlas init` writes `"features": true`

Added on 2026-11-30 by the owner's decision. The configuration `atlas init` writes says
`"features": true`, beside `"tfvars"` and `"sections"`, so that a project indexed for the first time
has the features its documents name, or else the commands its README shows (ADR 0029, 0062), where
a reader looks for them. Unlike decisions 1 and 3, the default of the setting stays false: a
configuration that does not say `"features"` is not changed and reads none, and `atlas status` and
`atlas doctor` still say how to turn them on for it. `atlas init` says instead `Next: run "atlas
index", then "atlas status" and "atlas features".` What features are read from, and what they hold,
is not changed here: the work on features from the commands to the code is done apart.

What it costs the measures: nothing. The built indexes of ADR 0056 of the AWS, code and research
fixtures are the same to the byte with and without features: no document of theirs is named for a
feature and no README shows a command that the code names. By the same four tests of decision 5,
on `main` at a6b88a44 and on this branch:

| Measure                                      | `main` (features off) | This branch (`atlas init` writes them) |
| -------------------------------------------- | --------------------- | -------------------------------------- |
| M4 (AWS): questions with all evidence, of 10 | 9                     | 9                                      |
| M8: gaps (AWS, code)                         | 0, 1                  | 0, 1                                   |
| M13 (AWS): top 5 / top 1, of 20              | 19 / 17               | 19 / 17                                |
| M13 (code): top 5 / top 1, of 20             | 15 / 13               | 15 / 13                                |
| M13 (research): top 5 / top 1                | 1 / 1                 | 1 / 1                                  |
| ground truth: gaps (AWS, research, code)     | 2, 21, 3              | 2, 21, 3                               |

`testdata/built-index-gaps.json` is unchanged. Of the fourteen fixtures, `atlas init` and `atlas
index` of a copy of `source/` write another index for the big-picture fixture only: 2,377,623 bytes
before and 2,549,404 after, 1,307 entities and 1,680 relationships before, 1,402 and 1,865 after (12
features, 13 foundations, 13 categories, 14 sub-features, 28 entry points, 4 mechanisms, 4 rules, 3
procedures and 4 features of operators). Its measures (ADR 0029) were taken with `"features": true`
already and do not move. The tree of this repository at the commit of the reference
(`internal/cli/self_test.go`) gets 8 relationships more, each an inference that
`packages/cli/bin/atlas.js` implements a command its README shows (1,033,760 bytes before, 1,037,414
after). Five runs each of `atlas index --full` gave a median of 0.27 and 0.37 seconds before and
0.39 and 0.41 after for the big-picture fixture, and 0.28 and 0.34 before and 0.24 and 0.33 after for
that tree, in two series taken while other work ran on the machine (load average 14 to 44): no
difference of time is claimed.

The recorded outputs of the command line are written again: 60 of the 1,945 steps (1,819 of them
invocations) differ, all in
the six scenarios that run `atlas init` (18 of doctor, which lists the domain of features; 12 of
status, which no longer says how to turn them on; 12 of explore and 12 of export, whose page holds
the empty map of features, 1,808 bytes; and 6 of index, run after a scenario writes a configuration
without features, which is a change of the configuration and a full rebuild).

## Consequences

- A project indexed again with a configuration that names neither setting reads its files of
  values and records its sections; `atlas index` says nothing more about it than it says of any
  document. The recorded outputs of the command line are written again: 510 of the 1,819 steps
  differ, 26 of them a context of the research fixture that ends with 0 where it ended with 1,
  because it now finds the sections of the documents where it found nothing.
- The structure on the Overview lists what the project is made of without the outline of its
  documents: a top section is contained in nothing, and with them the built AWS fixture had ten
  such roots, more than the eight the Overview draws as trees, so the component under the project
  was no longer shown (M3 in a browser, `tests/e2e/built.e2e.ts`). The page of the structure
  lists them all.
- `docs/architecture.md`, `docs/security.md`, `docs/roadmap.md`, `docs/explorer-contract.md` and the
  measurements say the new defaults.
- Not done, and open: the lines of a Terraform file (`.tf`, not a file of values) that hold the
  default of a variable declared sensitive are quoted to a source given `agentAccess`, as before
  this change: the index withholds the value, the quote does not. This change does not widen it;
  the rule of decision 2 could be extended to it, and it is flagged for the owner.
