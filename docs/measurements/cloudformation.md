# CloudFormation: what the fixture measures

`examples/synthetic-cloudformation-project` is a made-up shop of five templates: a stack made of
three (one of them in JSON), a template with the serverless transform that is deployed on its
own and imports what the others export, a parameter file an environment in two forms, comments
with work items, and one decision record. `internal/integration/cloudformation_fixture_test.go`
indexes it with the command line and compares what comes out with tables written by hand. The
numbers below are what that test measured; it fails when one of them moves.

```sh
go test ./internal/integration -run TestCloudFormationFixture -v
ATLAS_FIXTURE_NOTES=all go test ./internal/integration -run TestCloudFormationFixture -v   # every note
```

## Before and after

Before: `origin/main` at `8007a2f`, with the configuration `atlas init` writes (the option for
parameter files did not exist). After: ADR 0017 built, with `"cloudformationParameters": true`
in the configuration of the source.

| Measure                                                                                           | Before      | After                                                                  |
| ------------------------------------------------------------------------------------------------- | ----------- | ---------------------------------------------------------------------- |
| Entities: in the tables / extracted / correct                                                     | 190 / 0 / 0 | 190 / 190 / 190                                                        |
| Edges: in the tables / extracted / correct                                                        | 313 / 0 / 0 | 313 / 313 / 313                                                        |
| Edges worked out (through a stack, an export put together, a file), of 17, recorded as inferences | 0           | 17                                                                     |
| Edges between two files                                                                           | 0           | 57                                                                     |
| References dropped because nothing declares what they name                                        | 0           | 0                                                                      |
| Comments a claim states, of 8                                                                     | 0           | 8                                                                      |
| Values a claim states, of 17                                                                      | 0           | 17                                                                     |
| What a condition decides, stated, of 6                                                            | 0           | 5 (6 before ADR 0099, decision 6)                                      |
| Gaps stated as `unknown`, of 2                                                                    | 0           | 2                                                                      |
| Values that must be withheld, found in the index or in what a run keeps                           | 0           | 0                                                                      |
| Files a right answer rests on that the context names, of 30                                       | 23          | 29 (30 at 16,000 tokens, before ADR 0075)                              |
| The same, counting a file only when a line of it is cited                                         | 1           | 28 (29 before ADR 0075)                                                |
| Questions whose context cites every such file, of 12                                              | 0           | 10 (11 before ADR 0075)                                                |
| Questions whose context was cut by a limit, of 12                                                 | 11          | 12                                                                     |
| Queries with the entity in the first five / first, of 20                                          | 0 / 0       | 19 / 14 (20 / 14 before ADR 0099, decision 6; 19 / 13 before ADR 0023) |

## How to read these numbers

- ADR 0099, decision 6 takes the condition of `Outputs.DbSecretArn` and the name it exports
  (`prod-hanabi-db-secret-arn`) out of the index: the sentences that state them, `Outputs.DbSecretArn
is declared only if …` and `Export.Name of Outputs.DbSecretArn is prod-hanabi-db-secret-arn.`, hold
  the word `Secret` and a value after "is". They give no secret, and are withheld as the owner chose:
  a line that gives none is withheld rather than one that does is shown. So one condition fewer is
  stated, and the query `prod-hanabi-db-secret-arn` no longer finds its entity in the first five.

- **The tables and the reading have one author.** The tables, the twelve questions and the
  twenty queries were written before the first measurement, and none was changed after it.
  Precision and recall of 1 say the reading does what was written down, on these ten files.
- **"Names" a file is not "cites" it.** Every file of a project is an entity of its own that
  cites the file as a whole, so a context can name a file without anything of what it holds.
  Before, 23 of 30 files were named that way and one line of one file was cited. The second
  count is the one to read.
- **The one file not cited** is `params/dev.json` for q12, whose context was cut by its
  depth; why that file and not another was not measured.
- **"Cut by a limit" cannot fall**: a bounded walk over a connected graph always has a frontier,
  and says so.
- **Search:** the seven queries not answered first are answered second to fifth, behind
  entities that hold the same words, except `security group ingress 5432`: its first five are
  values that name a security group, not the rule that lets 5432 in.
- **Without the option**, the same templates give the same records less the ten entities of
  the parameter files, and no value of a parameter file
  (`TestCloudFormationFixtureWithoutItsParameterFiles`).
