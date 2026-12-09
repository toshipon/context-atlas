---
id: adr-0060
date: 2026-11-29
---

# ADR 0060: Environments of variable files, the reasons for a difference, and how to get a comparison

- Status: proposed. Implemented; the owner asked for it ("環境ごとの値の差を表にする", W5 of the
  interviews of 2026-11-29) and has not reviewed this record. No core principle of
  `docs/architecture.md` changes: a reason is a record with its own status and evidence, and none
  is stated that a record does not state.
- Date: 2026-11-29
- Builds on: ADR 0015, ADR 0022, ADR 0025, ADR 0057. Closes the third item of "Open to revisit" of
  ADR 0025 (one root with a variable file per environment).

## Context

In the interviews of 2026-11-29 a person who takes over infrastructure said that setting the
variable files of dev, stg and prod side by side is the largest manual step of a handover. On the
explorer of the AWS fixture, `#/environments/infra` says only "There is no family of
environments of this name" and stops: the project has one root and nothing to compare, and the
page says neither that nor what would give a comparison.

Three things were missing:

1. A project that applies one root with a variable file per environment
   (`terraform apply -var-file=env/prod.tfvars`) has no environments: ADR 0025 compares
   directories, and the linker ties a variable only to the variable file of its own directory, so
   `infra/env/prod.tfvars` sets nothing that is known.
2. Where a value differs between environments, the page shows the values and not what says why.
   The records that do say it are in the index (ADR 0057: `decided_by`, `satisfies`, `affects`,
   the comment of a variable file), on the setting that reads the variable.
3. When nothing can be compared, the page gives no way forward.

## Decisions

1. **A variable file in a directory with no Terraform file sets the variables of the directory
   above.** The linker ties a variable to an assignment of its name in a variable file of its own
   directory (as before), and also in a variable file of a directory directly under it that holds
   no Terraform configuration of the source (`infra/env/dev.tfvars` sets `infra/var.*`). One step
   only; a file further away or beside a root of its own sets nothing that is known. Whether a
   value is withheld is decided as before (ADR 0015).
2. **A root with two or more files of values of its own is a family of environments**, one
   environment a file, named by the file up to its first dot (`env/prod.tfvars` is `prod`). The
   explorer names no tool (`tests/architecture`): a file of values is a document whose
   configuration a declaration of another document of the root depends on, lying in the root or
   in a directory directly under it. It is the file of an environment when its name is a stage or
   it lies in a directory of environments, by the lists of `environmentRule` (ADR 0025); any other
   such file (`terraform.tfvars`, which Terraform reads in every run) is not an environment, and
   what it sets is shown in every cell. The family is named by the directory of the files
   (`infra/env`); its page lists every declaration of the root that a file of the family sets, in
   the cell of an environment `set` (with the line of the file) or `default`/`unset` (with the
   declaration), with the rules of ADR 0025 for "differs". A directory family of ADR 0025 is
   unchanged; a root that is an environment of one is not a family of files.
3. **A row that differs says what records give a reason.** The reasons of a row are the records
   tied to it, of every status, each shown with its status: an edge `decided_by`, `justified_by`,
   `satisfies` or `constrained_by` from the entities of the row or from the settings that refer to
   them, an edge `affects`, `contradicts` or `references` to them from a decision, a requirement,
   an issue or a document, a claim with one of them and another entity as subjects, and the
   comment next to an assignment that sets the value. A proposal stays a proposal and a comment an
   inference. A row that differs and has none says "No record says why the values differ"; nothing
   is written in its place.
4. **When there is nothing to compare, the page says how to get a comparison.** `#/environments`
   lists every family; a name that is not one lists them too, and says what the explorer takes for
   environments: a directory per environment in a directory such as `env/`, `envs/` or
   `environments/`, or a variable file per environment next to one root (`env/dev.tfvars`), the
   files read only when the source says `"tfvars": true`, or the families named in
   `.atlas/config.json` (`"environments"`, ADR 0025).

## Measured

`examples/synthetic-variable-files-project` (new): one root `infra/` applied with
`infra/env/{dev,stg,prod}.tfvars`, an ADR that decides the backup retention of production and an
open issue that proposes another. `ground-truth/environments.json` says by hand which variable
sets what in each environment; `packages/explorer/test/variablefiles.test.ts` holds the page to
it. Before: no family, every page of environments empty. After: one family of three
environments, the cells of the ground truth, and the row of the backup retention with the ADR
(`decided_by`, inference), the issue (`affects`, proposal) and the comment of `prod.tfvars`.
The multi-environment fixture keeps its family and cells (ADR 0025); its rows that differ show
the comment of `prod/terraform.tfvars` as the one record of a reason.

## Consequences

- The data document is unchanged; the explorer works the families out of the records.
- Every word is in the catalogue of ADR 0019, in English and Japanese.

## Open to revisit

- Values chosen by `terraform.workspace` (a map indexed by it) are not read per workspace: the
  extractor records the expression as one value, and the explorer, which names no tool, cannot
  say on its page that a project chooses by workspace. Reading them needs a rule of the Terraform
  extractor for each form of expression and is left for a record of its own; until then a file of
  values per workspace gives the comparison.
- The settings linker of ADR 0057 compares a decided number with the default of the variable, not
  with what a variable file sets: on the new fixture it writes a conflict between the ADR (35 days,
  for production) and the default (7). The comparison shows both, with the value of production
  next to it. Whether a decision about one environment should be compared with that environment's
  value is for the owner.
