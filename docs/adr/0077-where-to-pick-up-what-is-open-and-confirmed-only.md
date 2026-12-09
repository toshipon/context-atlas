---
id: adr-0077
date: 2026-11-29
---

# ADR 0077: Where to pick up, what is open, resources when parts are few, and confirmed only

- Status: proposed. The owner asked for each item (W1 of the interviews of 2026-11-29) and has not reviewed this record. No core principle of `docs/architecture.md` changes: nothing below states a record, a status or a reason; it counts, lists and draws records the index already holds.
- Date: 2026-11-29
- Builds on: ADR 0012, ADR 0014, ADR 0039, ADR 0045, ADR 0057.

## Context

On 2026-11-29 five personas used the explorer and the command line on the synthetic AWS fixture
(`examples/synthetic-aws-project`), on the index `atlas init` and `atlas index` build from its
files. What they could not do:

- The Overview of the wiki, where the explorer opens, is a paragraph and a drawing of two boxes.
  Someone who comes back to the project after a week cannot see what is decided, what is
  proposed and open, what disagrees, what the last run changed and what is still unknown.
- The drawing of the system on the Overview, on the page of the architecture and in
  `atlas export --format drawio` is `api` and `database`. The three resources the Terraform
  declares (the RDS instance, its security group, the ECS service) are not drawn.
- Nothing lists the disagreements, the proposals and the unknowns together with what bears on
  each: the decision recorded, the ticket still open, the lines. `#/gaps`, which a reader types
  after seeing "Known gaps", opens the Overview.
- `atlas export` writes every record. An auditor wants the confirmed records only, and a record
  of what was exported: whether the evidence still matched, the hash of the index, the version
  of the tool, when.
- The page "Environments and operations" of the wiki holds one link and no file. The trail of
  the Deep Dive of a file starts with `.`, the name of the top directory.

## Decisions

1. **Where to pick up.** The Overview of the wiki (and the Overview of the explorer when there
   is no wiki) opens with five counts, each a link: the decisions recorded (to the list of
   decisions), the proposals not decided, the disagreements, what the last run changed, and the
   unknowns a person could fill. Each count is of records of the index; none is a judgement.
2. **What the last run changed.** The data document says when the last run was and whether it
   was full or an update (`audit.lastRun`, from `.atlas/atlas-state.jsonl`). The records it
   changed are those whose `updatedAt` is that time: a record that did not change keeps the time
   it was made (ADR 0014). On the first run that is every record, and the count says so.
3. **What is open, in one page** (`#/gaps`, and `#/audit/<section>`). The page lists every
   conflict, every proposal and every unknown, each with what bears on it:
   - the decisions recorded about what it is about: a `decision` entity with status
     `confirmed_decision` that is one of its subjects, or connected to one by a relationship;
   - the tickets still open about it: an `issue` among the same, whose recorded state is not one
     of the closed states the settings linker uses (ADR 0057; one table,
     `domaindocs.IssueOpen`);
   - the lines it cites.
     What it is about is the subjects of a claim, the two ends of a relationship, an entity
     itself. The command line works these out (`audit.items` of the data document), as it works
     out the gaps: a page opened from a file cannot apply the rules of the index.
4. **An unknown a person could fill** is an unknown that is not about what the tool did not
   read. The unknowns code structure writes about files whose imports no extractor reads are
   about the tool (`domaincode.AboutCoverage`); a document cannot answer them. They are listed,
   and not counted as fillable.
5. **Resources when the parts are few.** When the drawing worked out from the records has fewer
   than four boxes apart from those that support the others, and the environment it is drawn
   from has at most twelve resources, every resource is its own box, those that support the
   others included, and the drawing says it is drawn by resource (`level: "resources"`). The
   Overview, the page of the architecture and `atlas export --format drawio` follow the same
   rule; `--level components` or `--level resources` still decides for draw.io when given. When
   the parts are many, the drawing stays by part and the page of the architecture offers the
   drawing of each environment by resource.
6. **Confirmed only, and a snapshot.** `atlas export --confirmed-only` writes a page whose
   index holds only the records whose status is `confirmed_fact` or `confirmed_decision`, the
   relationships between two such entities, and the evidence they cite. `atlas export --format
snapshot` writes one JSON document: when it was written, the version of the tool (its
   revision when the binary knows it), the SHA-256 of the index file, the counts of records by
   status, the result of checking every evidence hash against the sources (what
   `atlas status --verify` reports) and, with `--confirmed-only`, the IDs of the records kept.
7. **No page of nothing.** A page of the wiki for environments and operations that cites no
   file is not planned: what it would say is on the page of the architecture. The trail of the
   Deep Dive names the top directory of a source by the words "top folder", not by `.`.

8. **Amended after the demo on this repository (2026-11-29).** The five counts are laid out as the
   counts of the legend: one row of equal cards, three to a row when the page is narrow, never four
   and one. The examples in the field of the chat panel are questions a reader would ask in the
   page's language: what a part, a command or a feature does, and why a decision was made, by its
   title without its number (`ADR 0003: `); a title not in the page's words is quoted
   (「『The incremental index』はなぜ決まったのか」), a title of one or two words in Latin letters is
   not asked about, and a title in the page's words is preferred.

## Measured

On the index built from the AWS fixture's files, on `main` at `da83629` and after the four pull
requests of this record (driven with the binary and Chromium, as `verify-context-atlas` does):

| What was observed                                | Before                                              | After                                                                                                                 |
| ------------------------------------------------ | --------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| `#/gaps`                                         | opens "1 Overview" (the wiki)                       | "What is open": 2 conflicts, 2 proposals, 10 unknowns, each with ADR 0003, ORD-57 and its lines where they bear on it |
| Overview of the wiki, first screen               | a paragraph, a drawing of `api` and `database`      | five counts: 2 decisions, 2 proposals, 2 disagreements, 177 records of the last run (full), 0 of 10 unknowns fillable |
| Drawing of the system (Overview, architecture)   | `api`, `database`                                   | `aws_ecs_service.api`, `aws_db_instance.orders`, `aws_security_group.db`, "drawn by resource"                         |
| `atlas export --format drawio`                   | "3 components in 1 environments, 2 flows"           | "5 resources and components in 2 directories, 4 edges", 3 of 3 with an icon, and how to draw the parts instead        |
| `atlas export --format snapshot`                 | `--format is html, drawio, feature-map or wiki`     | a JSON record: build, revision, index SHA-256, records by status, 65 of 65 evidence verified                          |
| Wiki contents                                    | 7 pages, "6 Environments and operations" of 0 files | 6 pages; Glossary is 6                                                                                                |
| Trail of the Deep Dive of `file:docs/runbook.md` | Overview / `.` / docs                               | Overview / Top folder / docs (概要 / 最上位のフォルダ / docs)                                                         |

The multi-environment and workspace fixtures are drawn by resource too (their data documents are
written again); the ground truth of the AWS fixture has one unknown a document could fill
(`claim:deletion-protection-rationale`).

## Left

- Whether the Overview should also show the learner's progress next to the counts.
- A resource-level drawing for a project of many environments is per environment; a drawing of
  all of them by resource is not made.
