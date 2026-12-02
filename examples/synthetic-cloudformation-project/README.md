# Synthetic CloudFormation fixture

A made-up shop, "Hanabi". Nothing here describes a real system, account or person. The
addresses are from ranges reserved for documentation and private networks, the mail hosts end
in `.invalid`, the account in the one ARN is all zeros, and the work item numbers are invented.

- `source/` is the pretend repository: `stacks/root.yaml` makes one stack an environment out of
  three templates (`network.yaml`, `data.yaml`, and `app.json`, which is written in JSON);
  `functions/template.yaml` has the serverless transform, is deployed on its own and imports
  what the other stacks export; `params/` holds a parameter file an environment and
  `functions/samconfig.toml` the same for the functions; one decision record.
- `domain.json` is the AWS domain definition as data.
- `ground-truth/cloudformation.json` holds tables of what the files hold, written by hand.
- `ground-truth/questions.json` holds questions whose answer rests on more than one file, with
  those files.
- `ground-truth/search-queries.json` holds queries with the entity each should find.

The tables, the questions and the queries were written before the fixture was measured for the
first time. They are not edited to make a number come out.

## How the tables are read

The ground truth is tables, and a test turns them into the keys of the records they stand for
(`internal/integration/cloudformation_fixture_test.go`). The rules are few:

| What a file holds                       | Entity                                         | Type                           |
| --------------------------------------- | ---------------------------------------------- | ------------------------------ |
| a template                              | `stack:<file>`                                 | component                      |
| a parameter, a condition, an output `N` | `config:<file>/Parameters.N`, and so on        | configuration                  |
| a mapping `N`, and each value in it     | `config:<file>/Mappings.N`, `.../N/<path>`     | configuration                  |
| a value under `Globals`                 | `config:<file>/Globals.<path>`                 | configuration                  |
| a resource with the logical ID `N`      | `resource:<file>/N`                            | of the vocabulary, or resource |
| a value of a resource                   | `config:<file>/N/<path>`                       | configuration                  |
| what an output is exported as           | `config:<file>/Outputs.N/Export.Name`          | configuration                  |
| a parameter a parameter file sets       | `config:<file>/<name>`                         | configuration                  |
| an override in `samconfig.toml`         | `config:<file>/<environment>.<command>/<name>` | configuration                  |

A value of a resource is anything the resource holds besides its type: each property down to
the values (`Properties.VpcConfig.SubnetIds`), and what it says about its deletion, its
replacement, its condition and what it depends on (`DeletionPolicy`, `Condition`, `DependsOn`).
A call of a function (`!Ref`, `Fn::Sub`) is one value, and so is a list that holds no mapping.
An item of a list of mappings is told apart by its position, counted from one
(`Properties.PolicyDocument.Statement.1.Effect`).

Everything nested is `part_of` what it is nested in, and a parameter, a mapping, a condition,
an output and a resource are `part_of` their template; the test adds those edges from the
tables. Every other edge is listed in `relationships`, one per line:

- a value `references` the parameter, the mapping or the condition it names, and the output of
  a stack it reads (`!GetAtt Network.Outputs.PrivateSubnetA`);
- a resource or an output `depends_on` the resource it names, also with `DependsOn`;
- a stack in a stack `depends_on` the template it is made from and on every resource that
  declares, and a parameter of that template `depends_on` the value the stack is given;
- a value that imports an export whose name is written out on both sides `references` the
  output, and its template `depends_on` the template of that output;
- a parameter `depends_on` what `samconfig.toml` sets it to, where the file names its template;
- the edges of the AWS vocabulary, where one resource names the other directly.

`relationshipsWorkedOut` lists the edges that are not read but worked out, which must be
recorded as inferences: an import whose name is put together when the stack is made
(`!Sub "${Stage}-hanabi-app-sg"`), an edge of the vocabulary that is only true through a stack
or an export, and a parameter that depends on a parameter file, which does not say which
template it is for.

`gates` lists what exists or is set by a condition, `unknown` what must be recorded as not
known, and `neverRepeated` text that no record and no file a run writes may hold.

## What the fixture is built to exercise

| Case                                              | Where                                                                  |
| ------------------------------------------------- | ---------------------------------------------------------------------- |
| A stack in a stack, from a path beside it         | `Network`, `Data` and `App` in `stacks/root.yaml`                      |
| A stack in a stack whose template is elsewhere    | `Reports`, read from a bucket: recorded as not read                    |
| An output of one stack given to another           | `SubnetA: !GetAtt Network.Outputs.PrivateSubnetA`                      |
| A template in JSON, with functions in long form   | `stacks/app.json`                                                      |
| An export and an import written out               | `prod-hanabi-db-secret-arn`                                            |
| An export and an import put together              | `!Sub "${Env}-hanabi-receipts"` and `!Sub "${Stage}-hanabi-receipts"`  |
| An import nothing exports                         | `hanabi-tax-table`: recorded as not known                              |
| A condition on a resource, a value and an output  | `OrdersReplica`, `MultiAZ`, `Outputs.DbSecretArn`                      |
| `DeletionPolicy` and `UpdateReplacePolicy`        | `OrdersDb`, `OrdersReplica`, `Receipts`                                |
| A parameter that is never shown                   | `DbPassword`, `ReceiptSigningKey`; their values in the parameter files |
| A value given to a stack that is not a pointer    | `BackupRetentionDays: !If [IsProd, 35, 7]`, `ServiceLabel: orders-api` |
| A value under a name that suggests a secret       | `Outputs.DbSecretArn`; its export name is stated, its value is not     |
| The serverless transform, and `Globals`           | `functions/template.yaml`                                              |
| A parameter file an environment, in two forms     | `params/*.json`, `functions/samconfig.toml`                            |
| Comments, with numbers of work items              | above `OrdersDb`, `DbFromApp`, `BackupRetentionDays`, `Timeout`        |
| A comment that addresses an assistant             | above `WriteReceipt`: kept as the text of one inference                |
| Every type and relationship of the AWS vocabulary | across the five templates                                              |
