---
id: adr-0084
date: 2026-11-29
---

# ADR 0084: Unread files of values, what an environment is, an impact to paste, and one row per disagreement

- Status: proposed. The owner asked for each item (X1 of the interviews of 2026-11-29) and has not reviewed this record. No core principle of `docs/architecture.md` changes: nothing below states a record, a status or a reason. It says what was not read, counts records once, and words what the index already holds.
- Date: 2026-11-29
- Changed by: ADR 0095 (the files of values and the sections of documents are read by default).
- Builds on: ADR 0015, ADR 0025, ADR 0027, ADR 0063, ADR 0077.

## Context

On 2026-11-29 five personas used the explorer and the command line again (the third round, on
`main` at `845d6dd`), on the indexes `atlas init` and `atlas index` build from the synthetic
multi-environment fixture (`examples/synthetic-multi-environment-project`) and the AWS fixture.
What they saw:

1. The variable files of the multi-environment fixture (`infra/envs/*/terraform.tfvars`; prod
   sets `app_replicas = 4` and `enable_overseer = true`) are not read unless a source says
   `"tfvars": true` (ADR 0015), and nothing said so. The comparison of the environments said
   "0 differences", and every cell of `replicas` said it defaults to 1. A persona: "had I believed
   it and explained it to the customer, it would have been a disaster."
2. Page 6 of the wiki said "the infrastructure declares 8 environments" and listed `bootstrap`,
   `infra/envs/edge` and `infra/modules/dns`, `keyvault` and `storage`, while the page of the
   structure files the modules as shared. Two of the modules are called by a Git address that
   names the same repository, and one is called by nothing; `internal/components` took every
   place with resources that no local call reaches for an environment.
   `#/architecture/infra%2Fenvs%2Fprod` said there was nothing to draw: the page takes the ID of
   an environment (`src:project/infra/envs/prod`), not its path.
3. `#/environments` opened the wiki. The comparison of a family is at
   `#/environments/<family>`, which nothing on the page of the environments links to in one
   click. A project with no environment still listed "Environments and operations" in the
   contents and in "How to read this wiki", and the page was not there.
4. `atlas impact` of the RDS instance listed nine settings of the instance and seven of its
   security group one per line, the relationship names and statuses in English (`part_of`,
   `contradicts`, `confirmed_fact`), and the disagreement twice: once as the claim that says it,
   once as the `contradicts` relationship. What the change bears on (ADR 0003 decided 14 days, an
   open ticket asks for 35) was not said. On the repository of Context Atlas itself the code was
   buried among 153 documents.
5. `#/gaps` listed the same disagreement and the same proposal twice, as a relationship and as
   the claim that says it, and counted each twice. The card "0 unknowns a document could fill (of
   10)" could not be understood: who fills what, and how, was not said, and none was shown.
6. The cards on the Overview were counts only. "Changed by the last run: 177" on a first index
   was every record.

## Decisions

1. **Unread files of values are said, always.** When a local source (`filesystem`, `git`) does
   not say `"tfvars": true` and its tree holds files of values of Terraform (`*.tfvars`, which
   that option would read), the command line says "N files of values are not read (set
   "tfvars": true on the source to read them)" at the end of what `atlas index` prints, as the
   first check of `atlas doctor` (a warning), and the data document lists them
   (`unreadValueFiles`: the source and the path of each; no line of them). The comparison of a
   family of environments, and the comparison of one entity, say first, above the table, which
   of those files are in the directories of that family, and that a cell that says "not set"
   may be set there.
   They are still **not read by default**. ADR 0015 decided that a file of values is where a
   credential is most likely to be written down, and that holds; reading them by default would
   send their lines to whoever is given `agentAccess` and to a model a source opted into, which
   the owner of a project never chose. What changes is that their absence is never silent.
   Listing them needs no reading: the adapter is asked for the names of the files only.
2. **An environment is what the explorer calls one.** A place under a directory of modules
   (a part of its path is `modules` or `module`, the rule of the explorer, `environmentRule`) is
   never a root of the architecture (`internal/components`), whether a call reaches it or not: a
   module called by a Git address that names the same repository is still a module. Page 6 of
   the wiki lists the environments the explorer recognizes (by family, each a link to its
   components), then the roots applied on their own (`bootstrap`, a CDN in front of all of them)
   apart, by name, as "applied on their own, not an environment". The page of the architecture
   takes the path of an environment as well as its ID; when neither names one it lists those
   there are instead of "nothing to draw".
3. **One click to the comparison.** `#/environments` is a page: with one family it is the
   comparison of that family; with several, a list of links, one per family, with its
   environments. A project the explorer finds no environment in has no "Environments and
   operations" in the contents of the wiki nor in "How to read this wiki": both are written from
   the pages that are there.
4. **An impact to paste.** The first sentence of `atlas impact` stays as it is. Under it:
   - a setting (a `configuration` that is `part_of` a resource) is folded into the resource it is
     part of: one line, "aws_db_instance.orders: 9 settings (allocated_storage, ...)";
   - what bears on the change, in sentences with their records: each decision recorded about the
     target or what it reaches (`decision:adr-0003  ADR 0003: Database backup retention`), each
     ticket still open (the rule of ADR 0077), each disagreement by what its claim says;
   - code and tests first, then documents as a count and the first ten, the rest with `--json`;
   - the names of the relationships and of the statuses in the words of the page (Japanese with
     `--lang ja`: `part_of` is 「の一部」, `contradicts` is 「と食い違う」, `confirmed_fact` is
     「確定した事実」).
     `--json`, and so `atlas mcp`, is unchanged but for one thing: a disagreement said by a claim
     and by a relationship between the same records, citing the same lines, is one entry of
     `conflicts` and of `gaps` (the claim, which says what disagrees).
5. **One row per disagreement and per proposal.** A relationship and a claim of the same status
   (`conflict`, `proposal`) are one item of `audit` when every subject of the claim is an end of
   the relationship and the claim cites every line the relationship cites: the claim says what
   disagrees, the relationship says between what. The item is the claim, and names the
   relationship (`relationshipIds`). One function (`query.SaidTwice`) pairs them, for the audit and
   for impact. The unknowns are said in a sentence: "N unknowns. A person can fill M of them by
   writing in a document what is not known (shown first). The other K are about what the tool does
   not read (the imports of files no extractor covers); a document cannot fill them."
6. **What the cards hold.** Under the counts of disagreements and proposals the cards show each
   one's statement, one line each, the first three. "What the last run changed" is a difference
   from the index before: records it made and records it changed, counted apart (a record made
   by this run has `createdAt` equal to the time of the run). On a first index, when every record
   was made by the run, the card says "This is the first index" instead of a count, and the
   section of changes of `#/gaps` lists none. What a run removed is not known to the page (the
   index before it is not kept), and the card does not claim it.

## Measured

With the binary built from this change (`verify-context-atlas`), on copies of the fixtures indexed
by `atlas init` and `atlas index` with the configuration `atlas init` writes (no `"tfvars"`):

| What was observed                                              | Before (`main` at `1e9183a`)                                                  | After                                                                                                                                                                                |
| -------------------------------------------------------------- | ----------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `atlas index` of the multi-environment fixture, last line      | `Wrote .atlas/atlas-index.json`                                               | 「値ファイル 4 件を読んでいません（ソースに "tfvars": true を設定すると読めます）。…」                                                                                               |
| `atlas doctor`, first check                                    | `ok runtime`                                                                  | `warning value-files` with the same sentence                                                                                                                                         |
| `#/environments`                                               | the wiki                                                                      | the comparison of `infra/envs`, opening with the three files of its environments that are not read                                                                                   |
| Page 6 of the wiki                                             | "8 environments", with `bootstrap`, `edge` and three modules                  | "3 environments" (dev, prod, stg), a link to the comparison, then `bootstrap` and `infra/envs/edge` as applied on their own                                                          |
| `#/architecture/infra%2Fenvs%2Fprod`                           | "nothing to draw"                                                             | the components of `infra/envs/prod`                                                                                                                                                  |
| "How to read this wiki" of the AWS fixture                     | names "Environments and operations", which the contents do not hold           | 概要、システム構成、主な処理の流れ、機能、データと外部連携、用語集の順です                                                                                                           |
| `atlas impact resource:infra/aws_db_instance.orders --lang ja` | 18 lines of code one per setting, `via part_of [confirmed_fact]`, 2 conflicts | 4 lines (settings folded into their resource), ADR 0003 (14 days), ORD-57 (35 days) and the disagreement as sentences with their lines, 「経由：の一部（確定した事実）」, 1 conflict |
| `atlas impact file:internal/core/schema.go` on this repository | documents listed in full                                                      | code and tests first; 14 documents, the first 10 listed                                                                                                                              |
| `#/gaps` of the AWS fixture                                    | disagreements 2, proposals 2                                                  | 1 and 1; the unknowns said as who can fill them and how                                                                                                                              |
| Cards of the Overview of the AWS fixture                       | "177 records the last run made or changed"                                    | 「初回」「初回の index です。」, and the disagreement and the proposal a line each under the cards                                                                                   |

The tests added fail on `main` (5 in Go, 15 in the explorer) and pass with this change.

## Left

- Reading the files of values by default, with a check that they hold no credential before any
  of their lines is quoted, is a separate decision for the owner.
- A module called by a Git address of the same repository is not linked to its local directory:
  its calls stay unresolved (an unknown) though the module is in the source.
- What a run removed could be said if the state of the run kept the IDs it removed.
