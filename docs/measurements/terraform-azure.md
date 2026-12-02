# Terraform on Azure: what the fixture measures

`examples/synthetic-azure-project` stands in for a repository Atlas could not follow: two
environments that call shared modules, values per environment in `.tfvars` files, and the
reasons written as comments. `internal/integration/azure_fixture_test.go` indexes it with the
command line and compares what comes out with tables written by hand. The numbers below are
what that test measured; it fails when one of them moves.

```sh
go test ./internal/integration -run TestAzureFixture -v
```

## Before and after

Before: measured at `97a125c`, with the configuration `atlas init` writes. After: with ADR 0015
built, and `"tfvars": true` in the configuration of the source.

| Measure                                                           | Before          | After                                                                             |
| ----------------------------------------------------------------- | --------------- | --------------------------------------------------------------------------------- |
| Entities: in the tables / extracted / correct                     | 284 / 155 / 140 | 284 / 284 / 284                                                                   |
| Entities correct when the type is left out                        | 155             | 284                                                                               |
| Edges: in the tables / extracted / correct                        | 409 / 157 / 157 | 409 / 409 / 409                                                                   |
| Edges between two directories                                     | 0               | 80                                                                                |
| Edges of the vocabulary found through a module, of 6              | 0               | 6                                                                                 |
| References dropped because nothing declares what they name        | 3               | 0                                                                                 |
| Comments a claim states, of 18                                    | 0               | 18                                                                                |
| Values a claim states, of 12                                      | 1               | 12                                                                                |
| Switches (`count`, `for_each`) a claim states, of 4               | 0               | 4                                                                                 |
| Values that must be withheld, found anywhere in the index         | 0 (not read)    | 0                                                                                 |
| Files a right answer rests on that the context names, of 53       | 17              | 45 (43 before ADR 0098, 45 before ADR 0095; 49 at 16,000 tokens, before ADR 0075) |
| Questions whose context names every file, of 14                   | 0               | 7 (11 before ADR 0075)                                                            |
| Questions whose context was cut by a limit, of 14                 | 13              | 14                                                                                |
| Japanese queries with the entity in the first five / first, of 20 | 2 / 1           | 20 / 17                                                                           |

The three references dropped before were names that are not references: the iterator of a
`dynamic` block (`security_rule.key`, `security_rule.value`) and the variable of a `for`
expression (`receiver_item.name`).

## How to read these numbers

- **The tables and the extractor have one author.** The tables were written from the files
  before the extractor was changed. Two expectations were changed afterwards, for one rule: a
  comment next to a value that is withheld is located and not repeated. Precision and recall
  of 1 say that the extractor does what was written down, on these 21 files.
- **One fixture.** It was built to hold the shapes that were not followed. It does not predict
  a repository of hundreds of files; it says the shapes are followed now.
- **"Cut by a limit" cannot fall.** A bounded walk over a connected graph always has a
  frontier, and says so. It went from 13 to 14 because there is now more to reach.
- **The three questions that are not complete** (`ATLAS_FIXTURE_NOTES=all` lists them) miss four
  files: the decision record that a comment names by a work item (q05), the variable file of
  an environment (q07), the variables of a module and the calls of the other environment (q14).
- **Search:** the three queries not answered first are answered second or third (four, second to
  fourth, before ADR 0074 counted a phrase of the vocabulary once), behind
  entities that hold the same words: the same description on the variable of another directory,
  the same work item on another setting.

## The limits of a context

The defaults of a context were chosen on this fixture. ADR 0015, section 8, has the grid: the
rule by which a record is taken with its evidence, then 5 seeds, 60 evidence records and 16,000
estimated tokens. ADR 0075 halved the budget to 8,000 for the curated questions of the AWS
fixture, which keep their evidence at it; on this fixture it costs four files of 53 and four
complete questions of 14, and `--max-tokens 16000` gives them back.

## How each step moved the numbers

Each row is a commit of the branch, with what the test recorded after it.

| Step                                                  | Entities | Edges | Across directories | Files named | Japanese top 5 |
| ----------------------------------------------------- | -------- | ----- | ------------------ | ----------- | -------------- |
| Before                                                | 155      | 157   | 0                  | 17          | 2              |
| Iterators are not references                          | 155      | 157   | 0                  | 17          | 2              |
| Data sources, local values, outputs, module calls     | 237      | 271   | 0                  | 18          | 2              |
| Entries of objects                                    | 253      | 291   | 0                  | 19          | 2              |
| Module calls are followed                             | 253      | 365   | 74                 | 18          | 2              |
| Comments                                              | 253      | 365   | 74                 | 13          | 6              |
| Switches; `moved`, `removed`, `import`                | 256      | 367   | 74                 | 19          | 8              |
| Variable files                                        | 284      | 395   | 74                 | 17          | 11             |
| The Azure vocabulary                                  | 284      | 403   | 74                 | 14          | 11             |
| Search by pairs of characters and hyphenated names    | 284      | 403   | 74                 | 17          | 20             |
| A record is taken with its evidence; the new defaults | 284      | 403   | 74                 | 49          | 20             |
| The vocabulary through module calls                   | 284      | 409   | 80                 | 49          | 20             |

"Entities" and "edges" are those extracted, all of them in the tables from the third row on.
The files named fell while more was read: more records about each entity filled the budget of a
context sooner, which is what the rule of ADR 0015, section 8, corrects.
