# Decision records as rules: how many can be written, and how many checked

The owner asked whether decisions could be held in a form that a machine checks, as a
specification checked by automated reasoning is, with the prose of a decision record kept as the
explanation and the grounds of the rule. Today the record is the source of truth (ADR 0186), a
claim holds a sentence (`Statement`), and a disagreement is found by the words of a setting and a
number with its unit (ADR 0057). No rule exists that a machine evaluates.

The hypothesis: most decision records and requirements can be written as rules, and many of those
rules can be compared with what code and configuration say, mechanically. This page says what was
measured. Nothing in the index or the command line changed for the measurement; ADR 0191 is the
proposal that followed, accepted on 2026-12-19 and built. The last section before the limits says
what its linker makes of the same rules.

## The form of a rule

| Field       | What it holds                                                                   | Example                                           |
| ----------- | ------------------------------------------------------------------------------- | ------------------------------------------------- |
| `subject`   | What the rule is about: a resource, a setting, a package, a command             | `aws_db_instance.orders`                          |
| `attribute` | Which property of it                                                            | `backup_retention_period`                         |
| `op`        | `=`, `!=`, `<`, `<=`, `>`, `>=`, `in`, `not-in`, `contains`, `must`, `must-not` | `=`                                               |
| `value`     | A number, a boolean, a word, a list; none for `must` and `must-not`             | `35`                                              |
| `unit`      | When the value has one                                                          | `days`                                            |
| `when`      | The condition the rule holds under                                              | `{"environment": "prod"}`                         |
| `scope`     | Where it applies, when that is not the whole subject                            | (in `when` in this set)                           |
| grounds     | The lines of the record it was read from (`quote`, `lines`)                     | `0002-production-backup-retention.md`, line 25    |
| standing    | Of the record: accepted, proposed, replaced, a proposal not adopted, pending    | `accepted`                                        |
| replacement | What replaced or changed the record, and where that is written                  | `{"doc": "adr-0010", "recorded": "front-matter"}` |

How it meets the index: the `subject` is an entity (a resource, a configuration, a file, a
package, a directory). The value to compare with is a claim about that entity, most often the
claim of its value (`backup_retention_days is 35 in infra/env/prod.tfvars.`, or `MaxExcerptLines
is 40 in internal/agent/explain.go.` of the extractor of constants), or a set of relationships
(`code:imports`, `depends_on`, `supersedes`). The record a rule is read from is the entity
`decision:<id>`. Nothing new is needed in the index to compare; what is new is the rule.

## Method

- **Which documents.** 23 decision records of this repository, chosen across ages (0002 to 0190),
  standings and kinds: storage, schema, layout, security, output, behaviour, interface, learning,
  process. 13 documents of the fixtures: the decision records and requirements of the AWS,
  variable-files, CloudFormation, AWS Terraform and Japanese fixtures. Four more documents are
  read only to look for conflicts and are not counted (ADR 0000, 0021, 0028, issue ORD-57).
- **What a unit is.** One numbered decision or subsection of the Decision section; for a document
  of requirements, one requirement. The context, the alternatives and the consequences are not
  units: they are the explanation and the grounds, which is what the owner's idea keeps prose for.
  Each unit was written as rules where it could be, or left with the reason it could not.
- **(a) / (b) / (c).** (a) every unit was written as rules; (b) some units were left; (c) none
  was written.
- **(i) / (ii) / (iii)**, of each rule:
  - (i): the index this repository's `atlas` builds today holds the value to compare with. Every
    such rule has a `probe`, and `rules.py check` compares it.
  - (ii): the value is not extracted now. Split by what would give it: `ii-value`, a value in a
    file that no extractor states (a string constant of Go, a constant of TypeScript, an import of
    the standard library, a field of `package.json`); `ii-behaviour`, only running the program
    shows it (a test); `ii-runtime`, only the running system or a hosting service shows it (an
    availability, the visibility of the repository).
  - (iii): no machine can tell (whether something is of real work, whether words are plain).
- **Who wrote them.** One reader, by hand, without a model. No second reader classified them.

Everything is in `docs/measurements/rules.json`; `docs/measurements/rules.py` counts, checks and
compares it, with the standard library only.

```sh
go build -trimpath -o atlas ./cmd/atlas
W=$(mktemp -d)
git clone -q . "$W/repo" && ./atlas init --ignore-fixtures --dir "$W/repo" && ./atlas index --dir "$W/repo"
git clone -q . "$W/repo-full" && ./atlas init --dir "$W/repo-full" && ./atlas index --dir "$W/repo-full"
for f in aws:synthetic-aws-project japanese:synthetic-japanese-project \
  variable-files:synthetic-variable-files-project cloudformation:synthetic-cloudformation-project \
  aws-terraform:synthetic-aws-terraform-project; do
  cp -R "examples/${f#*:}/source" "$W/${f%%:*}"
  ./atlas init --dir "$W/${f%%:*}" && ./atlas index --dir "$W/${f%%:*}"
done
python3 docs/measurements/rules.py locate          # every quote is on the lines it names
python3 docs/measurements/rules.py count
python3 docs/measurements/rules.py check repo="$W/repo" repo-full="$W/repo-full" aws="$W/aws" \
  japanese="$W/japanese" variable-files="$W/variable-files" \
  cloudformation="$W/cloudformation" aws-terraform="$W/aws-terraform"
python3 docs/measurements/rules.py conflicts
# last, for it writes front matter into the copies: the same rules checked by `atlas rules`
python3 docs/measurements/rules.py linker ./atlas repo="$W/repo" repo-full="$W/repo-full" \
  aws="$W/aws" japanese="$W/japanese" variable-files="$W/variable-files" \
  cloudformation="$W/cloudformation" aws-terraform="$W/aws-terraform"
```

The numbers below were taken at `ae8e698`.

## How much can be written as rules

| documents       | n   | (a) all   | (b) part | (c) none |
| --------------- | --- | --------- | -------- | -------- |
| this repository | 23  | 18 (78%)  | 5 (22%)  | 0 (0%)   |
| fixtures        | 13  | 13 (100%) | 0 (0%)   | 0 (0%)   |
| all             | 36  | 31 (86%)  | 5 (14%)  | 0 (0%)   |

The five units left, one in each of the (b) documents:

| document | left                                                                 | why                                                  |
| -------- | -------------------------------------------------------------------- | ---------------------------------------------------- |
| ADR 0002 | "Everything else ... is created when its first real consumer exists" | policy: when to add a package, not what one holds    |
| ADR 0005 | the table of deferred controls                                       | plan: which phase owns a control                     |
| ADR 0006 | "A domain entity type may name the core type it specializes."        | permission: nothing can break it                     |
| ADR 0010 | the order of preference for a parser, if one is ever wanted          | policy: an order to choose in, for a choice not made |
| ADR 0024 | "to ask one thing in plain words"                                    | judgment of a reader                                 |

No document is (c), and that comes partly from the method: the reasons, the trade-offs and the
rejected options live in the context and the alternatives, which were not units. ADR 0003 of the
AWS fixture is (a) with one rule, and its "35 days ... Rejected for now because of storage cost.
Revisit if audit requirements change" is exactly the prose the owner's idea keeps as the
explanation.

Examples of (a): ADR 0004 (14 rules, 11 of them checked against the index); ADR 0001 of the
CloudFormation fixture (4 rules, all checked, all pass); ADR 0048 (21 rules, 8 checked).

## How much can be checked

| rules of        | n   | (i) index | (ii) not extracted | of (ii): value | behaviour | runtime | (iii) no machine |
| --------------- | --- | --------- | ------------------ | -------------- | --------- | ------- | ---------------- |
| this repository | 200 | 50 (25%)  | 144 (72%)          | 29             | 112       | 3       | 6 (3%)           |
| fixtures        | 27  | 23 (85%)  | 4 (15%)            | 0              | 1         | 3       | 0 (0%)           |
| all             | 227 | 73 (32%)  | 148 (65%)          | 29             | 113       | 6       | 6 (3%)           |

By the kind of document, the rules of infrastructure are all (i) (20 of 20), those of layout and
schema mostly (28 of 47), and those of output, behaviour, interface, learning and security mostly
`ii-behaviour` (94 of 134).

The form of the value says the same from another side: of the 200 rules of this repository, 41
(20%) hold a value that is a sentence ("as soon as it is whole and passes the check"), 68 (34%)
say only `must` or `must-not` of an attribute named in words, and 91 (46%) hold a number, a
boolean, a word or a set. Of the 27 rules of the fixtures, 26 hold a number, a boolean, a word or
a set. A rule in this form whose value is a sentence is a name for a behaviour, and what checks it
is a test.

Examples:

- (i): `0048.2`, an excerpt is at most 40 lines (ADR 0048, line 36), against `MaxExcerptLines is
40 in internal/agent/explain.go.`; `vf-0002.1`, the production database keeps backups 35 days
  (`when: environment = prod`), against `backup_retention_days is 35 in infra/env/prod.tfvars.`;
  `0004.7`, a record of the status `conflict` cites at least 2 pieces of evidence, against every
  such record of the AWS fixture's index.
- `ii-value`: `0071.5`, the default address of the OpenAI provider (a string constant of Go; the
  extractor of constants states numbers only: 348 constants, none with a quoted value); `0052.1`,
  the panel is at least 288px wide (`CHAT_WIDTH_MIN` of TypeScript; no constant of TypeScript is
  extracted); `0005.14`, every `package.json` is `"private": true` (the manifest reader keeps
  names and dependencies).
- `ii-behaviour`: `0187.4`, a replaced decision is never given as the rule now; `0048.4`, a
  question nothing matches asks no model; `0189.1`, evidence of lines with a detected secret has
  no hash (the index cannot tell which lines held one).
- `ii-runtime`: `0174.1`, the repository is public; `ja-NFR-001.1`, a monthly availability of
  99.9%; `0172.2`, `.atlas/snapshot-key` has the mode 0600.
- (iii): `0174.2`, nothing of real work is in the repository; `0034.2`, a restriction the service
  imposes on its users is judged a rule; `0005.1`, text from a source is never taken as an
  instruction.

## What the check found

`rules.py check` compares the 73 rules of (i) of the counted documents with the indexes: 63 pass,
8 fail, 2 have no subject.

| rule        | standing of the record | what the index holds                                      | why                                                                |
| ----------- | ---------------------- | --------------------------------------------------------- | ------------------------------------------------------------------ |
| `0003.3`    | accepted               | one record to a line                                      | ADR 0028 changed it; ADR 0003 says so in its status line           |
| `0003.7`    | accepted               | `MaxIndexBytes is 256 * 1024 * 1024`, not 64 MiB          | the same                                                           |
| `0010.9`    | accepted               | one record to a line, not a two-space indent              | ADR 0028 changed it; neither record says it changes ADR 0010       |
| `0006.1`    | accepted               | the core entity type `capability`                         | ADR 0021 added it; it says "Builds on: ADR 0006" and nothing more  |
| `0010.4`    | accepted               | `internal/query` imports jstext, jsonx, jsmath and schema | `internal/archtest` allows them; the table of ADR 0010 says `core` |
| `0010.5`    | accepted               | `internal/storage` imports jstext and learning            | `internal/archtest` allows them; the table says `core`, `os`       |
| `0002.1`    | replaced               | the packages of today                                     | expected: ADR 0010 replaced it                                     |
| `ja-0006.1` | pending                | 90 days, not 365                                          | expected: the record is not adopted (承認待ち)                     |
| `0002.2`    | replaced               | no `packages/core` any more                               | the subject is gone                                                |
| `ja-0004.1` | a proposal (提案中)    | no ElastiCache                                            | nothing is built yet                                               |

Six rules of accepted records fail, and each is a sentence of a record that no longer holds. Four
of them a later record changed in prose; for the two of ADR 0010's table, no record says anything:
`internal/archtest` is the rule that is enforced, and the record drifted from it. No accepted
decision of a fixture fails.

## Rules against rules

`rules.py conflicts` compares every two rules of the same subject, attribute and condition, the
four extra documents included, and lists those that cannot both hold:

| subject / attribute                    | the two rules                                                              | what the records say of it                                    |
| -------------------------------------- | -------------------------------------------------------------------------- | ------------------------------------------------------------- |
| repository / npm packages              | ADR 0002 against ADR 0010                                                  | ADR 0002 is replaced by ADR 0010 in its front matter: settled |
| index file / layout                    | ADR 0003 against ADR 0028                                                  | changed, said in the status line of ADR 0003 only             |
| index file / largest size a load reads | ADR 0003 (64 MiB) against 0028 (256)                                       | changed, said in the status line of ADR 0003 only             |
| index file / layout                    | ADR 0028 against ADR 0010                                                  | nothing says which holds                                      |
| core entity types                      | ADR 0006 against ADR 0021                                                  | "Builds on: ADR 0006", in prose                               |
| paths `atlas serve` answers            | ADR 0048 ("Nothing else") against ADR 0052 (`/api/threads`, `/api/forget`) | "Builds on: ADR 0048", in prose                               |
| repository / visibility                | ADR 0000, D1 against ADR 0174                                              | a line under the table of ADR 0000 and the status of ADR 0174 |
| backup retention (AWS)                 | ADR 0003 (14 days) against ORD-57 (35)                                     | ORD-57 is a proposal that is open: not a conflict             |
| ALB access logs / retention (Japanese) | ADR-0005 (90 days) against ADR-0006 (365)                                  | ADR-0005 says ADR-0006 replaced it, and ADR-0006 is pending   |

Of nine pairs, one is settled by a field a machine reads (the `superseded_by` of ADR 0186), one is
a proposal, and seven are left to prose or to nothing. ADR 0186 records only that a whole record
replaced another; "decision 1 replaces a line of ADR 0003" has no form. Six more rules are said
twice by two records the same way (`0004.9` and `0005.10`, `0048.11` and `0052.6`...); those
agree.

## What the index does today, for the same rules

The settings linker of ADR 0057 ties a decision to the setting it is about by words and a number
with a unit. Of the 20 rules of infrastructure of the fixtures, it ties 3 (the two decisions of
the AWS fixture, and ADR 0002 of the variable-files fixture), and the last of these as a conflict
with the default of 7 days: it does not read that the decision is about production, where the file
of values sets 35. ADR 0060 left that question to the owner; the rule with its condition
(`vf-0002.1`) passes. The decisions of the Japanese, CloudFormation and AWS Terraform fixtures (17
rules: a boolean, a word such as `Retain`, a value per environment) are tied to nothing.

The other side: which setting "automated database backups" is was decided by the reader who wrote
the rule. The rules are right because a person named the subject.

## What this says

- **That decisions can be written as rules holds.** 31 of 36 documents were written whole, and
  the units left are a plan, two policies, a permission and a judgment: 5 of 136 units.
  The prose that remains is what explains a rule and why it was chosen.
- **That many can be checked mechanically holds for configuration and limits, not for this
  repository as a whole.** Of the rules of the fixtures, 85% are checked against today's index,
  and every one of those that an adopted decision or a requirement states passes. Of this repository's, 25% are, and 56%
  describe what the program does, which only a test shows. 29 rules (15%) need a value of a file
  that no extractor states: 20 of them would be checked with four small extractions (string
  constants of Go, constants of TypeScript and CSS, imports of the standard library, the
  `private` of a manifest), and the other 9 need types and functions of Go, workflow files, JSON
  files of data, or the addresses of commits.
- **Rules find records that went stale.** Six sentences of accepted records here no longer hold,
  and seven pairs of rules disagree with nothing a machine can read to say which holds. A
  partial replacement has no form today.
- **A rule cannot be matched to its prose by text alone.** Of the 73 rules that can be compared,
  48 (66%) have their value in the record written as the rule writes it; the rest say a boolean
  in words ("deletion protection is on"), a number in words or with a separator ("seven",
  "1,000"), or a word the reader chose. A rule and its line are held together by review.
- **What it costs is the naming of the subject.** Every rule of (i) needed a person to say which
  entity it is about. The checking itself is a comparison.

So a layer of rules is worth adding where the value lies in configuration and code, and as a
check of the records against each other; it is not worth extending to behaviour, which tests
already hold. ADR 0191 is the smallest such layer.

## The same rules, checked by the linker of ADR 0191

`rules.py linker` writes the rules of (i) whose probe is a value of the index (a setting, a constant,
a set of imports or of edges) into the front matter of their records in the copies, indexes them
again and reads `atlas rules --json`. Taken at `db517bd`, after the checks above, which it agrees
with (absent 2, fail 8, pass 63):

| what became of the rule | rules | what `rules.py check` said                     |
| ----------------------- | ----: | ---------------------------------------------- |
| holds                   |    31 | pass                                           |
| does not hold           |     3 | fail: `0003.7`, `0010.4`, `0010.5`             |
| a proposal differs      |     1 | fail: `ja-0006.1`, a record not adopted        |
| replaced                |     2 | `ja-0005.2` pass, `0002.2` absent: superseded  |
| not read                |     3 | pass: requirements documents, not read (below) |

36 of the 40 agree with the check. The four that do not differ on purpose: three are of
requirements documents, which ADR 0191 does not read rules from, and `ja-0005.2` is of a record
another supersedes, which is `replaced` and not held to the index. The other 33 rules of (i) have probes that are not a
value of the index (the layout of the index file, sets of entities, the fields of a record) and are
not written.

Of the 8 rules that fail, the linker finds the 4 that are values: `0003.7`, `0010.4` and `0010.5`
do not hold, and `ja-0006.1` is a proposal that asks for another value. `0003.3`, `0010.9` (the
layout of the file), `0006.1` (the entity types) and `0002.1` (a set of entities, of a replaced
record) are not values it compares. So of the six stale sentences of accepted records, the linker
finds three. `0003.7` is a conflict here because `rules.json` does not say that a rule of ADR 0028
replaces it; in the front matter of this repository, `adr-0028/index-size` says
`replaces: adr-0003/index-size`, and `atlas rules` shows that rule of ADR 0003 as `replaced`.

## Limits

- One reader wrote and classified every rule; nobody checked the classification. Another reader
  would cut units and write rules differently; the split between `ii-value` and `ii-behaviour`
  depends most on that.
- The unit is a numbered decision. A finer unit (every sentence) would make more rules and more
  `ii-behaviour`; a coarser one would make fewer (b).
- 23 of the 126 records of this repository, chosen by hand to vary, not at random. The long records
  (0014, 0016, 0099) were left out for their length; they are mostly behaviour.
- The fixtures were written to be indexed: their decisions are short and name their values.
  Records of a real project would be harder to write as rules than these and perhaps easier than
  this repository's.
- `0005.9` and `0005.6` check the index with this script's own reading of "control character"
  and "absolute path", not with the schema of `internal/core`.
- The rules about an index file's layout read the file this build writes; they say nothing of an
  index written by another version.
