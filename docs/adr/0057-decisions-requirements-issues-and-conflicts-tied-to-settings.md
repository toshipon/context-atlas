---
id: adr-0057
date: 2026-11-29
---

# ADR 0057: Decisions, requirements, issues and conflicts tied to the settings they are about

- Status: proposed. Implemented; the owner decided the direction ("決定・要件・矛盾をつなぐ") and has not reviewed this record. No core principle of `docs/architecture.md` changes: every record below has evidence, a status and a confidence, and none states a reason a source does not state.
- Date: 2026-11-29
- Builds on: ADR 0004, ADR 0012, ADR 0014, ADR 0056.

## Context

On the index a reader gets (ADR 0056), the Deep Dive of a setting shows what Terraform says of it
and nothing else: no decision, requirement, issue, disagreement or gap. Core has the relationship
types `decided_by`, `satisfies`, `justified_by`, `constrained_by`, `implements`, `affects` and
`contradicts`, and the status `conflict`, and nothing in the pipeline writes them
(`docs/evaluation/2026-11-29-status.md`, 0.3). The documents of the AWS fixture hold what is
needed to write most of them: an ADR whose Decision says "Set the backup retention period to 14
days", the requirement it names, issues that name the setting and a value, and a runbook that
says backups are kept for 7 days while Terraform sets 14.

## Decisions

1. **A setting is named by its words.** A setting is a configuration entity that is part of
   something else (a property of a resource), with the variables it reads. A text names it when
   its words appear in order: the words of its name or of a variable it reads (split at `_`, `.`
   and `-`, without case, a final `s` dropped), or those words but the last when two or more
   are left (`backup retention` for `backup_retention_period`). A name of one word (`engine`,
   `name`) names nothing: it is a word of too many texts. A text that names two settings
   this way, which are not one setting and the variable it reads, names neither. A text of a
   document that names nothing by those words names a setting that has a unit, and reads a variable
   that has a description, when it holds two of that description's words of four letters or
   more, other than the unit, and a number followed by the unit (the runbook's "Automated backups
   are kept for 7 days" and the variable's "Days to keep automated database backups"). The unit is the last word of the name of the setting or of
   its variable, when that is a unit of time or size (`days`, `hours`, `gb`…). The value of a
   setting is what its extractor stated (`X is 14.`, or the default of the variable it reads).
2. **What a decision record decides** (`internal/domaindocs/settings.go`, the settings linker).
   A setting its Decision section names is `decided_by` the decision (inference, 0.8, the lines
   of the section). When the section also states a number in the setting's unit that is the
   setting's value and the record is accepted, a claim says what was decided about both
   (confirmed_decision, the same lines): the decision record states it, and the value says the
   section is about this setting.
3. **What justifies it.** A decision whose context or decision names a requirement by its key
   (`REQ-001`) is `justified_by` the requirement (inference, 0.8). A setting decided by a
   decision justified by a requirement `satisfies` it (inference, 0.7), citing the lines of the
   decision that name both.
4. **A disagreement is written and not settled.** A document that says how things are (one that
   backs no decision record, requirement or issue) that names a setting with a number in its
   unit other than the setting's value, and a Decision section that does, give a claim with the
   status `conflict` about the setting, citing the document's line and the lines that set the
   value, and a `contradicts` relationship from the document's entity to the setting (status
   `conflict`). Neither side is called right.
5. **Issues.** An issue a repository keeps as a JSON file (an object with a `key` such as
   `ORD-42` and a `summary`) is an entity of type `issue`, described by its summary, with its
   status and type as claims (`internal/domaindocs/issues.go`); a tracker source's issues are
   read by the tracker domain as before. An issue whose summary names a setting `affects` it
   (inference, 0.7). An issue that is not closed and asks for a number in the setting's unit
   other than its value is a proposal: the edge has the status `proposal`, and a claim
   (`proposal`) says what it asks and what is set. An issue that names a setting and the value
   a decision about the setting decided `references` that decision (inference, 0.5): neither
   cites the other, and the confidence says so.
6. **Components and constraints.** A README's section named Architecture, Components or
   Services, whose items start with a name in backticks and a colon, names components of its
   project (`part_of`, confirmed: the README states them). A resource `implements` a component the README names
   (inference, 0.7) when a word of the description of the resource's type (from its domain's
   definition) is in the component's description and a word of the component's name is in the
   resource's address. A requirement whose text names a policy, a regulation or a standard and a
   place in backticks is `constrained_by` a constraint named by that place (inference, 0.7).
7. **What a linker keeps of a document** it reads for decision 4 is, of the lines that hold a
   number, the hashes of their words and the numbers with the hash of the word after each. The
   numbers are kept because the conflict says them; nothing else of the text is kept (AGENTS.md).
   A document is read for this only when some setting has a unit and a value, so that a project
   without one reads no more than before. What a reader of Markdown cannot see (a comment, such
   as the runbook's injection attempt) states nothing.
8. **The comparison with the ground truth finds an entity by its name** when the pipeline gave
   it another ID: the one entity of the same type whose name holds the other's or is held in it
   (`aliases` in `internal/integration/built_index_test.go`). The README's title names the
   project `project:orders-service-synthetic` where the ground truth says `project:orders`; the
   components are under the project's key. A gap is still named by the ground truth's IDs.

## Measured

On the index `atlas init` and `atlas index` build from the AWS fixture's files (ADR 0056), before
this record (the first commit of ADR 0056) and after:

| Measure                                    | Before                                                       | After                                                                                                                                     |
| ------------------------------------------ | ------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------- |
| Records                                    | 47 entities, 50 relationships, 38 claims                     | 52, 67, 45                                                                                                                                |
| Ground truth missing (AWS)                 | 7 entities, 15 relationships, 4 claims                       | 1 entity (the risk), 2 relationships (the risk's, `orders-api depends_on orders-db`), 1 claim (why deletion protection is off, `unknown`) |
| M4: questions at ≥ 90% of their evidence   | 7 of 10, at most 11,508 tokens                               | 9 of 10, at most 14,919 (budget 16,000). q05 rests on a wiki that is not in `source/`                                                     |
| M13 AWS: top 5 / top 1                     | 15 / 11 of 20                                                | 19 / 15 of 20. Two of the four come by decision 8 (the component, the constraint)                                                         |
| M8 AWS: conflict and unknown around a seed | neither                                                      | both                                                                                                                                      |
| M3 and the Deep Dive, in a browser         | no component; no decision, requirement, issue, disputed, gap | 4 interactions or fewer; all five (`tests/e2e/built.e2e.ts`)                                                                              |
| Verify skill, Deep Dive step               | FAIL ("names no decision")                                   | PASS: disputed 1, gaps 6, decision, requirement, issues linked                                                                            |

This repository at the commit of the reference implementation (270 files, a copy of the AWS fixture
among them): 3 entities, 15 relationships and 7 claims more, all of them about that copy; nothing
anywhere else. The recorded outputs of the command line changed in 248 of 550 steps of the two AWS
scripts (`testdata/parity/cli/synthetic-aws-project-*.json`), and in the size and hash of the
explorer page elsewhere.

The research and code fixtures do not change: the research fixture has no extractor of its
domain (ADR 0058 decides what M8 asks of it), and the code fixture's conflict and risk are a
reading of code, not of a setting.

## Not decided here

- Which side of a conflict is right, and what depends on what between components a README
  describes in a sentence ("The API depends on the database"): no rule reads that sentence.
- A risk is not written: the one the AWS ground truth holds is a model's inference, and no rule
  of this record makes it. Agent extraction may propose such records later, under ADR 0027.
