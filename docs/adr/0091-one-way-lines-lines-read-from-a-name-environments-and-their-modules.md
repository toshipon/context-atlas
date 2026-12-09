---
id: adr-0091
date: 2026-11-30
---

# ADR 0091: One way lines, a line read from the name of a variable, the environments and their modules

- Status: proposed. The owner asked for each item (Y3 of the interviews of 2026-11-30) and has not
  reviewed this record. Decision 1 changes decision 1 of ADR 0079 (both heads where relationships
  go both ways). No core principle of `docs/architecture.md` changes: every line drawn rests on a
  record, a line read from a name is an inference and is drawn and said as one, and no value or
  reason is stated that a record does not hold.
- Date: 2026-11-30
- Builds on: ADR 0025 (environments), ADR 0027 (components), ADR 0039 (the wiki), ADR 0045 (C4
  drawings), ADR 0060 (the reasons of a setting), ADR 0077 (a drawing by resource), ADR 0079 (the
  lines of a drawing are the relationships recorded), ADR 0084 (what an environment is).

## Context

On 2026-11-30 five personas used the explorer and the command line on the synthetic AWS fixture
(A, `examples/synthetic-aws-project`), the synthetic multi-environment fixture (M,
`examples/synthetic-multi-environment-project`) and this repository, on the indexes `atlas init`
and `atlas index` build from their files (`main` at `cb20b35`). "Which environment uses which
module" is the first question of the first day after a hand-over, and no drawing answered it.

1. The drawing of M's Overview is five boxes (the firewall, the app, two of monitoring, the
   network) and one line. Which of `dev`, `stg` and `prod` calls which module is nowhere drawn,
   though every call is a record.
2. The drawing of A says `b2 <-->|"依存 / 割り当て"| b3` in Mermaid, and the draw.io file holds two
   edges, `v3 -> v5` and `v5 -> v3`, for one pair: the instance depends on its security group,
   and the group is attached to the instance. A reader read it as two things going each way.
3. `aws_ecs_service.api` stands alone in A's drawing. `main.tf` lets the API reach the database
   (`ingress { security_groups = [var.api_security_group_id] }`), and nothing in the drawing says
   so: the variable is set by nobody, so the vocabulary's rule (`aws:allows`) had nothing to
   follow.
4. Page 6 of M's wiki, "環境と運用", as `atlas export --format wiki` writes it, is a heading and
   the links to related pages.
5. The comparison of M's environments has three columns, dev, prod and stg. Why `infra/envs/edge`
   and `bootstrap` are not among them is not said.
6. The lines of draw.io say the types of the records (`depends_on ×1`, `aws:attached_to`), not
   what they are in the words of the page.

## Decisions

1. **A line goes one way.** The relationships between two boxes of a drawing by resource, either
   way, are one arrow from what depends on or refers to the other to what it names, its words the
   dependencies first (「依存 / 割り当て」). It has both heads only when each depends on the other.
   With no dependency between the two, it goes the way of the first relationship. In draw.io the
   relationships of one status between two vertices, either way, are one edge drawn the same way,
   with the words of each and the IDs of all.
2. **A line of inferences is drawn as one.** An arrow of a drawing by resource whose relationships
   are all inferences is dashed (Mermaid `-.->`, the explorer's dashed line, draw.io's line of an
   inference), and the sentence of the page that says what the lines join says it is an
   inference and that no source says so.
3. **A rule may be read from the name of a variable nothing sets.** Where a rule of a vocabulary
   applies to an attribute that names a variable (`ingress.security_groups` of a security group,
   `aws:allows`), and following the value through the calls reaches no resource, the words of the
   name of the variable are read: without the words of the type the rule names
   (`aws`, `security`, `group`) and those of an identifier (`id`, `ids`, `arn`, `arns`, `name`,
   `names`, `sg`, `sgs`), what is left (`api`) is the name of what the value is for. When exactly
   one resource of the directory has that name, the linker records the rule's relationship to it
   (`aws_security_group.db` `aws:allows` `aws_ecs_service.api`) as an inference of confidence 0.5,
   citing the line of the attribute. None is recorded for no resource of that name, or for two.
   It is a guess at a name, and is never confirmed by it.
4. **The environments and the modules they call are a drawing.** When the architecture holds two
   environments or more that call modules, the Overview and page 6 of the wiki draw them: the
   environments in a row, the modules they call in the row under it, and a line from each
   environment to each module it calls, resting on the record of the call (`module.app` of
   `infra/envs/dev`). A module called by a Git address is a box by that address. Nothing else is
   drawn: no line says what a module does.
5. **Page 6 holds the environments and how they differ.** Page 6 of the wiki, written by the
   command line and drawn by the explorer from the same plan, lists the environments, the table
   of the settings whose values differ between them (each cell the confirmed records that set it,
   or the default its declaration says) with whether a record says why, and a link to the
   comparison. With `--confirmed-only` the index read holds confirmed records only, so the table
   does too. When a source does not read its files of values (`"tfvars": false`), the files in
   the directories of a family are named above its table, as on the comparison (ADR 0084). The plan is worked out in `internal/wiki` by the rules of the explorer's comparison
   (`packages/explorer/src/places.ts`, `compare.ts`), and
   `tests/integration/environments-conformance.test.ts` fails until both agree on every fixture.
6. **What is not an environment says why.** Under the comparison, and on page 6, the roots of the
   architecture that are not environments are listed with the rule that left them out: a root
   beside a family of environments that shares too little with them is applied on its own
   (`infra/envs/edge`); a root that shows no sign of an environment (no call of a module, no file
   of values, no name of a stage, not in a directory of environments) is set up on its own
   (`bootstrap`). The reason is the rule, never what the directory is for.
7. **The lines of draw.io say their types in words**: in Japanese (the language of the command
   line or `--lang ja`), the words of `internal/terms` (「依存 ×1」, 「依存 / 割り当て」); in English
   the types as they are written, as ADR 0096 decided. A line that joins several types says each
   once; the types stay in `atlasType` and `types`.

## Measured

On copies of the fixtures indexed by `atlas init` and `atlas index` (the configuration `init`
writes), with the binary of `main` at `cb20b35` and of this change, `--lang ja`:

| What was observed                                    | Before                                                | After                                                                                             |
| ---------------------------------------------------- | ----------------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| A, `export --format wiki`, Mermaid of the Overview   | `b2 <-->\|"依存 / 割り当て"\| b3`                     | `b2 -->\|"依存 / 割り当て"\| b3`, `b3 -.->\|"許可"\| b1`                                          |
| A, `export --format drawio`, edges between resources | `v5 -> v3` `aws:attached_to`, `v3 -> v5` `depends_on` | `v3 -> v5` 「依存 / 割り当て」, `v5 -> v4` 「許可」 (dashed, an inference)                        |
| M, the Overview                                      | 5 boxes, 1 line                                       | and the environments and their modules: 3 + 6 boxes, 16 lines, a table of the same calls          |
| M, page 6 of `export --format wiki`                  | 6 lines: the heading and two links                    | 74 lines: environments, the drawing and its table, the table of values, what is not one           |
| M, `#/environments`                                  | the comparison                                        | and 「環境として扱わなかったもの」: `bootstrap` (no sign), `infra/envs/edge` (applied on its own) |
| M, `export --format drawio --level components`       | `depends_on ×1`                                       | 「依存 ×1」                                                                                       |

With the files of values read (the default since ADR 0095) the table of M holds `var.address_space`, `var.app_replicas`,
`var.enable_overseer` and `var.log_retention_days`; the last two have a reason recorded (a comment
next to the value, an inference), which `--confirmed-only` leaves out.

In draw.io, joining the relationships of a pair makes 52, 38 and 32 edges of the AWS Terraform,
Azure and CloudFormation fixtures where there were 71, 43 and 44 (`docs/measurements/drawio.md`).

## Left

- A rule read from a name reads the words of one variable; a value built from several, or a local
  value, is not read.
- The drawing of the environments is not drawn with more than 15 modules (the module-instances
  fixture calls 44); the lines of an environment fork at one point, so the table under the drawing
  says the calls exactly.
- The table of page 6 is of the families of directories; a family made of the files of values of
  one root (ADR 0060) is compared on its page only.
