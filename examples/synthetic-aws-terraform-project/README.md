# Synthetic AWS/Terraform fixture

A made-up shop, "Kumo". Nothing here describes a real system, account or person. The addresses
are from ranges reserved for documentation and private networks, the mail host ends in
`.invalid`, the image ID is all zeros, and the work item numbers are invented.

- `source/` is the pretend repository: `env/prod` calls the three modules under `modules/`
  (`network`, `data`, `app`), with a `terraform.tfvars`, and one decision record. Some
  comments are in Japanese.
- `domain.json` is the AWS domain definition as data, the same as the CloudFormation fixture's.
- `ground-truth/terraform.json` holds tables of what the Terraform files hold, written by hand.
- `ground-truth/questions.json` holds questions whose answer rests on more than one file, with
  those files.
- `ground-truth/search-queries.json` holds queries with the entity each should find.

The tables, the questions and the queries were written before the fixture was measured for the
first time. They are not edited to make a number come out.

## How the tables are read

The tables follow the rules of the Azure fixture (`examples/synthetic-azure-project/README.md`),
and the same test reads them (`internal/integration/aws_terraform_fixture_test.go`). Everything
nested is `part_of` the declaration it is nested in; every other edge is listed in
`relationships`:

- a property, a local value or an output `references` the variable, the local value or the
  output of a module that its expression names;
- a resource, a data source, a module call or an output `depends_on` the resource, the data
  source or the module call that its expression names;
- a variable of a module `depends_on` the argument of each call that sets it, and a variable
  `depends_on` the assignment in the `.tfvars` file of its directory;
- a module call `depends_on` every resource and data source its module declares;
- the edges of the AWS vocabulary, where one resource names the other directly.

`relationshipsThroughModules` lists the edges of the vocabulary that are only true through a
call, which must be recorded as inferences: the security group of the database is attached to
it because `env/prod` hands `module.network.db_security_group_id` to `module.data`.

## What the fixture is built to exercise

| Case                                            | Where                                                                                             |
| ----------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| A rule of a security group declared on its own  | `aws_security_group_rule`, `aws_vpc_security_group_{ingress,egress}_rule`                         |
| A peer group let in by an `ingress` block       | `aws_security_group.app` and `.db`                                                                |
| A resource that joins two others                | `aws_route_table_association`, `aws_iam_role_policy_attachment`, `aws_lb_target_group_attachment` |
| A join that names only one side                 | `aws_iam_role_policy_attachment.receipt_writer_vpc`: a managed policy by its ARN                  |
| Where a database runs and what configures it    | `aws_db_instance.orders`: `db_subnet_group_name`, `parameter_group_name`                          |
| The settings of a bucket, each a resource       | `aws_s3_bucket_{versioning,server_side_encryption_configuration,public_access_block,policy}`      |
| A function, its role, who may invoke it         | `aws_lambda_function.receipt_writer`, `aws_lambda_permission`                                     |
| An alarm, what it watches and where it sends    | `aws_cloudwatch_metric_alarm.*`: `dimensions`, `alarm_actions`, `ok_actions`                      |
| An edge of the vocabulary through a module call | the groups handed to `module.data` and `module.app`; the topic handed to `module.app`             |
| A block written twice                           | the two `parameter` blocks of `aws_db_parameter_group.orders`                                     |
| A resource switched by a variable               | `count = var.enable_replica ? 1 : 0`; `for_each = var.private_subnets`                            |
| The reason in a comment, with a work item       | `KUMO-198` above `backup_retention_period` and in `terraform.tfvars`                              |
| Values that must be withheld                    | `db_password` and `ops_email` are declared sensitive                                              |

The value of `db_password` is not a credential; it is there so that tests can prove a value
under such a name is not repeated.
