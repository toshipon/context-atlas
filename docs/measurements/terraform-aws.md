# Terraform on AWS: what the fixture measures

`examples/synthetic-aws-terraform-project` is a made-up shop in Terraform: `env/prod` calls three
modules (`network`, `data`, `app`) that hold what the AWS vocabulary gives a meaning to (rules of
security groups declared on their own, resources that join two others, the settings of a bucket,
a function and who may invoke it, alarms and where they send), with a variable file, comments
with work items and one decision record. `internal/integration/aws_terraform_fixture_test.go`
measures it with the code that measures the Azure fixture. The numbers below are what that test
measured; it fails when one of them moves.

```sh
go test ./internal/integration -run TestAWSTerraformFixture -v
```

## Before and after

Before: `origin/main` at `8007a2f`, where the AWS vocabulary had three types and one
relationship. After: ADR 0017 built. Both with `"tfvars": true`, which `origin/main` had.

| Measure                                                    | Before          | After                             |
| ---------------------------------------------------------- | --------------- | --------------------------------- |
| Entities: in the tables / extracted / correct              | 305 / 305 / 287 | 305 / 305 / 305                   |
| Entities correct when the type is left out                 | 305             | 305                               |
| Edges: in the tables / extracted / correct                 | 430 / 404 / 404 | 430 / 430 / 430                   |
| Edges of the AWS vocabulary found, of 29                   | 3               | 29                                |
| Of them, only true through a module call, of 7             | 3               | 7                                 |
| Edges between two directories                              | 70              | 74                                |
| References dropped because nothing declares what they name | 0               | 0                                 |
| Comments, values, switches a claim states, of 13, 14, 3    | 13, 14, 3       | 13, 14, 3                         |
| Values that must be withheld, found in the index           | 0               | 0                                 |
| Files a right answer rests on that a context cites, of 35  | 29              | 30 (28 before ADR 0191)           |
| Questions whose context cites every such file, of 13       | 7               | 8 (6 before ADR 0191)             |
| Queries with the entity in the first five / first, of 20   | 19 / 13         | 20 / 13 (19 / 13 before ADR 0023) |

The 18 entities of the wrong type before were of the 14 types that are new; the 26 edges
missing were all of the vocabulary. The three found before were a security group attached to a
database (two, through `module.data`) and to a container service (one, through `module.app`),
the one relationship the vocabulary had.

## How to read these numbers

- **The tables were written before the first measurement** and matched it without a change.
  They have the author of the vocabulary; precision and recall of 1 say that the rules do what
  was written down.
- **What the vocabulary changes is the graph, not yet the answers.** A context and a search
  find almost what they found before: a context walks every edge alike, breadth first
  (`internal/core/retrieval.go`), search ranks by the text of entities and claims
  (`internal/query/search.go`), and the dependencies of the fixture already join what the
  vocabulary names. What the edges add is their meaning, which `atlas inspect` and
  `atlas impact` print (`aws:attached_to`, `[inference]` where it was worked out through a
  call).
- **The three files not cited** are the variable file for q11, `modules/data/main.tf` for q04
  and `env/prod/variables.tf` for q10. Every context was cut by its limits; why these files and
  not others was not measured. Five were not cited after ADR 0075 halved the budget of a
  context (28 files, 6 questions); ADR 0191 gave ADR 0001 of the fixture rules, and the
  settings they hold now `decided_by` the record, so the contexts of q03 and q12 reach the
  variable file of production through them.
- **Search:** of the seven queries not answered first, six are second or third, behind
  entities that hold the same words (`orders database` finds the decision record about it and
  its file first). For `CPUUtilization alarm` the first five are values of the alarm
  (`metric_name`, `alarm_actions`, `alarm_name`) and of the other alarm, not the alarm itself.
