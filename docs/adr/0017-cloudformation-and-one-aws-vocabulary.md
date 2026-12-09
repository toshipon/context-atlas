---
id: adr-0017
date: 2026-11-27
---

# ADR 0017: CloudFormation templates, and one AWS vocabulary for them and for Terraform

- Status: proposed. It is implemented; the owner has not reviewed it. "Open to revisit" lists
  what most needs a ruling.
- Date: 2026-11-27
- Builds on: ADR 0004 (claim status), ADR 0005 (security boundaries), ADR 0006 (domains),
  ADR 0010 (recorded outputs), ADR 0014 (an update equals a full rebuild), ADR 0015 (Terraform
  across directories; variable files; comments; a provider is a vocabulary).

## Context

The owner asked for AWS CloudFormation to be read as well as Terraform now is: templates in YAML
and JSON, with the serverless transform; what joins one template to another (a stack in a stack,
an export and its import); the values of each environment, from parameter files, behind the same
opt-in as variable files; the comments next to a setting; and what deletion and replacement do.
The AWS vocabulary for Terraform had three types and one relationship; the owner asked for it
to be brought to the level of the Azure one, so that a resource is of one type and stands in
the same relationships whichever of the two it is written in.

Before this, a template was a file and nothing else: on `examples/synthetic-cloudformation-project`
no record of what a template holds was made (0 of 190 entities).

No core principle changes. `internal/core` is untouched. What a reader of earlier ADRs would
not expect is in "What changes for an existing project".

## Decisions

### 1. The reading of CloudFormation is a package; AWS hands it a vocabulary

`internal/cloudformation` holds a structural reader for YAML and JSON, an extractor and a
linker. It names no service: like `internal/terraform`, it is handed a `Vocabulary` (entity
types by resource type, rules for what a property means beyond a dependency, rules for a
resource that joins two others). `domainaws` gives both readings their vocabulary
(`Vocabulary()` for Terraform, `Templates()` for templates), and the command line wires the
second where the `aws` domain is used. `internal/archtest` holds the package to what the other
pure packages may import: no file, network, process or clock.

### 2. A structural reader that evaluates nothing

No YAML library was added (ADR 0010: no dependency outside the standard library). The reader
gives mappings, sequences and scalars with the lines they span, the tags they bear and the
comments that stand with them. JSON is read by the same reader, as the flow syntax of YAML.

- A tag (`!Ref`, `!GetAtt`, `!Sub`, `!If`, `!ImportValue`, `!FindInMap`, `!Join`, `!Select`,
  any other) is kept as a name and constructs nothing. The long form (`Fn::Sub`, `Ref`) is read
  the same.
- An anchor is dropped and an alias is kept as the text it was written as, so no input makes
  the reader build more than it was given. Scalars are text.
- A document nested deeper than 64 levels is refused as a whole and reported. On anything else
  the reader skips ahead and returns what it found; it never fails.

A document is a template when `Resources` is a mapping and it has `AWSTemplateFormatVersion`,
`Transform`, or a resource whose `Type` holds `::`. Anything else gives no record.

### 3. What a template declares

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

A value of a resource is each property down to the values, and what the resource says of its
deletion, its replacement, its condition and its dependencies: `DeletionPolicy`,
`UpdateReplacePolicy`, `Condition`, `DependsOn`. Each is configuration with a claim of its
value (`DeletionPolicy of OrdersDb is Retain.`), part of the resource, so `atlas impact` on a
resource lists them at depth 1. An item of a list of mappings is told by its position, counted
from one.

What names a parameter, a mapping or a condition `references` it; what names a resource
`depends_on` it, also with `DependsOn`. What a condition decides is a claim about the resource
or the value and the condition: `OrdersReplica exists only if the condition IsProd holds.` A
name nothing declares is an edge to nothing, dropped and reported; with a transform it may be
something the transform makes, and an `unknown` claim says so.

The serverless transform (`AWS::Serverless-2016-10-31`) is read as written: its resources are
resources of their own types (`AWS::Serverless::Function` is `aws:lambda_function`), and
`Globals` is configuration. What the transform would make is not made up.

### 4. What joins one template to another

A linker does what no single template can, from what the reading of each kept
(`LinkInput.Facts`, ADR 0014):

- **A stack in a stack** (`AWS::CloudFormation::Stack`) whose `TemplateURL` is a path of the
  source depends on its template and on every resource that template declares; a parameter of
  that template depends on the value the stack gives it; what reads an output of the stack
  (`!GetAtt Network.Outputs.PrivateSubnetA`) references that output. A `TemplateURL` that is
  not a path of the source (a bucket) is recorded as not read, by an `unknown` claim.
- **An import** references the output that exports under its name. Where the name is written
  out on both sides, that is read. Where a part of it is put together when the stack is made
  (`!Sub "${Env}-hanabi-receipts"`), it is worked out from the parts that are written, and
  recorded as an inference. Where no output, or several, may bear it, it is `unknown`.
- **A rule of the vocabulary** is followed through parameters, what a stack is given, outputs
  and exports, and recorded as an inference no surer than the least sure step.

### 5. Parameter files are read only by a source that is told to, and state only what a declaration allows

As for variable files (ADR 0015, section 4), and for the same reason: a parameter file is where
the values of each environment are and where a credential is most likely to be written down.

- A source reads them only when its entry in `.atlas/config.json` says
  `"cloudformationParameters": true`. Three forms are read: a list of `ParameterKey` and
  `ParameterValue`, `Parameters` with a value under each name, and `parameter_overrides` in
  `samconfig.toml` (a small reader of TOML tables, in the same package).
- They are read only by the linker, because whether a value may be stated is said by the
  template that declares the parameter, which is another document. Their text is read again in
  every run and nothing of it is kept between runs.
- A value is stated only when the template the file is for is known, declares the parameter,
  and does not say `NoEcho` (anything but a plain `false` counts as `NoEcho`); and never under
  a name that suggests a secret. Which template a file is for is read where `samconfig.toml`
  names it, worked out (an inference) where exactly one template that is deployed on its own
  declares everything the file sets, and recorded as `unknown` otherwise; then no value of the
  file is repeated.
- A `NoEcho` default, a value under a secret-like name, and a value a stack gives to a `NoEcho`
  parameter are located and never repeated. `parameter_overrides` that cannot be split in one
  way only (a backslash, white space that is not a space, an open or inner quote) are not read,
  and an entity says so.

### 6. A comment is an inference

The rule of ADR 0015, section 5, unchanged: a comment in YAML that stands with an entry is a
claim about what it stands with, with status `inference` and confidence 0.5, whatever it says.
Work items in it (`WI-2044`) are found by search like any text. A comment next to a value that
is withheld is located and not repeated. JSON has no comments.

### 7. One AWS vocabulary, at the level of the Azure one

Seventeen entity types and eight relationships (`domainaws`, `examples/*/domain.json`, version
0.2.0), each given by a rule of both readings:

| Relationship        | What it says                                                                 |
| ------------------- | ---------------------------------------------------------------------------- |
| `aws:attached_to`   | a security group, a policy, a route table or a target to what it is bound to |
| `aws:applies_to`    | a rule, a policy, a permission or a setting of a bucket to what it governs   |
| `aws:allows`        | a rule or a permission to what it lets in: a peer group, what may invoke     |
| `aws:runs_in`       | a database to its group of subnets                                           |
| `aws:configured_by` | a database to its parameter group                                            |
| `aws:runs_as`       | a function to its role                                                       |
| `aws:monitors`      | an alarm to what its dimensions name                                         |
| `aws:sends_to`      | an alarm to where it sends its changes of state                              |

The Terraform resources the owner named are covered: `aws_security_group_rule`, the
`aws_vpc_security_group_{ingress,egress}_rule` pair and `ingress`/`egress` blocks;
`aws_iam_role_policy_attachment`, `aws_lb_target_group_attachment` and
`aws_route_table_association` as joins; `aws_db_instance` to its subnet group and parameter
group; `aws_lambda_permission`; `aws_cloudwatch_metric_alarm`; and thirteen `aws_s3_bucket_*`
settings, each applying to its bucket. Templates have the same rules for their types, with
`AWS::EC2::SubnetRouteTableAssociation` as a join and `ManagedPolicyArns`/`Roles` attaching a
policy from either side.

Two changes to the reading of Terraform were needed, and change no rule of either vocabulary:

- A rule names an attribute by its path **without the position of a repeated block**
  (`ingress.2.security_groups` is `ingress.security_groups`), and `name.*` is **every entry of
  an object** (`dimensions.*`).
- A **join rule**: a resource that exists to join two others relates them, when it names
  exactly one on each side (`aws_iam_role_policy_attachment.receipt_writer_vpc` names a managed
  policy by its ARN, and joins nothing). It stays a resource of its own with its dependencies.

## What changes for an existing project

- **YAML and JSON templates give records.** A file that is a template by section 2 now gives a
  component and its declarations. JSON and YAML that is not a template gives what it gave
  before.
- **AWS resources have more types.** An `aws_subnet` was `resource` and is `aws:subnet`; 14
  types are new. A view or a query that picked AWS resources by the type `resource` picks fewer.
- **`"cloudformationParameters"`** is a new key of a source; a configuration with it was
  refused before. Without it nothing changes.
- **An explorer file holds the larger vocabulary**, so its size and hash differ.
- **The wording of core principle 6** in `docs/architecture.md` names CloudFormation next to
  Terraform. The principle is unchanged: the core knows no domain, and each reading is a
  package that is handed a vocabulary.

The recorded outputs of ADR 0010 were changed on purpose and accepted, and no other way: 54 of
1,819 recorded invocations of the command line, all of `explore` and `export`, where the size
and the hash of the explorer file differ because it holds the vocabulary. No recorded index,
search, context or impact changed, and none of the 250 generated projects. The golden data
document of the AWS fixture changed in its vocabulary only.

## Measured

Two fixtures, written for this, with tables written by hand before the first measurement and
not edited after it. `internal/integration/cloudformation_fixture_test.go` and
`aws_terraform_fixture_test.go` fail when a number moves; `docs/measurements/cloudformation.md`
and `docs/measurements/terraform-aws.md` have the tables and how to read them. Before is
`origin/main` at `8007a2f`.

| Measure                                                    | CloudFormation, before → after | Terraform on AWS, before → after |
| ---------------------------------------------------------- | ------------------------------ | -------------------------------- |
| Entities correct, of the tables                            | 0 → 190 of 190                 | 287 → 305 of 305                 |
| Edges correct, of the tables                               | 0 → 313 of 313                 | 404 → 430 of 430                 |
| Edges of the vocabulary found                              | —                              | 3 → 29 of 29                     |
| Edges worked out, recorded as inferences                   | 0 → 17 of 17                   | 3 → 7 of 7 (through modules)     |
| Edges between two files / directories                      | 0 → 57                         | 70 → 74                          |
| References to nothing                                      | 0 → 0                          | 0 → 0                            |
| Comments, values, conditions or switches a claim states    | 0 → 8, 17, 6 of 8, 17, 6       | 13, 14, 3 → the same             |
| Values that must be withheld, found in the index           | 0 → 0                          | 0 → 0                            |
| Files a right answer rests on, cited by lines in a context | 1 → 29 of 30 (12 questions)    | 29 → 30 of 35 (13 questions)     |
| Questions whose context cites every such file              | 0 → 11 of 12                   | 7 → 8 of 13                      |
| Queries with the entity in the first five / first, of 20   | 0 / 0 → 19 / 13                | 19 / 13 → the same               |

The CloudFormation fixture is indexed without its parameter files before, since the option did
not exist. Precision and recall of 1 say that the reading does what the tables say, on fixtures
written by the author of the reading; they do not predict a repository of hundreds of
templates.

## Limits

- **Not an implementation of CloudFormation.** Nothing is evaluated: a condition is a name, a
  `!Sub` is text with names in it, and `!If` is kept as written. What a transform or a macro would
  make, `AWS::Include`, `Fn::Transform` and modules of the registry are not read.
- **A stack in a stack is followed only from a path of the source.** One read from a bucket is
  `unknown`.
- **An export whose name is put together** is matched by the parts that are written, which
  can match more than one; then nothing is joined and it is `unknown`.
- **One template, several stacks.** As with module calls (ADR 0015), an edge through a stack
  says what is so in some stack made from the template.
- **A parameter file's template is often not known.** Where it is not, no value of it is
  stated: a safe gap, not a guess.
- **The rules of the vocabulary are those listed.** A resource type that is not in the
  vocabulary is a `resource` and its references are dependencies only.
- **The same hash of a withheld line** is in the index as for Terraform (ADR 0015, Limits).

## Open to revisit

1. Whether `"cloudformationParameters"` should be merged with `"tfvars"` into one option for
   "files that set the values of an environment".
2. Whether the vocabulary should carry more relationships (an ECS service to its task
   definition, a function to its event sources, an API to its integrations). Each needs a
   consumer: a view, a question or an impact that asks for it.
3. Whether a stack made from a template should become an instance in the graph, as for module
   calls (ADR 0015, Open to revisit 4).
