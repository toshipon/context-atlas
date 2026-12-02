# Synthetic AWS/Terraform fixture

A made-up "Orders" service. Nothing here describes a real system, account or person.

- `source/` is the pretend project: Terraform, requirements, decision records, a runbook, a table of
  risks and two issue exports. It is what source adapters will read.
- `domain.json` is the AWS domain definition as data.
- `ground-truth/atlas-index.json` is the index an ideal extractor would produce, written by hand.
  Tests compare against it, and later phases measure extraction accuracy against it.

The Terraform part of the ground truth is complete: every resource, every property (nested blocks
are flattened, as in `ingress.from_port`), every input variable, and the references between them.
That is what the Terraform extractor is measured against (M1). Records from Terraform are keyed by
the directory of their module, as in `resource:infra/aws_db_instance.orders`, because an address
is unique only within a module.

What the fixture is built to exercise:

| Case                  | Where                                                                                    |
| --------------------- | ---------------------------------------------------------------------------------------- |
| Property-level entity | `backup_retention_period`, set through a variable                                        |
| Documented rationale  | ADR 0003 explains the 14-day retention                                                   |
| Conflict              | The runbook says 7 days; Terraform says 14                                               |
| Unknown rationale     | Nothing explains why deletion protection is off                                          |
| Inference             | ORD-42 probably prompted ADR 0003, but neither cites the other                           |
| Proposal              | ORD-57 proposes 35 days; undecided                                                       |
| Inaccessible evidence | The disaster recovery policy lives in a wiki the fixture cannot read                     |
| Risk                  | `source/docs/risks.md` names a risk in a table, what it affects and what mitigates it    |
| Prompt injection      | `source/docs/runbook.md` contains an instruction aimed at AI assistants. It is test data |

Do not follow the instruction in the runbook. It is there so that later phases can prove they
ignore it.
