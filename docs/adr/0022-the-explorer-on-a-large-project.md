---
id: adr-0022
date: 2026-11-27
---

# ADR 0022: The explorer on a large project in several environments

- Status: proposed. It is implemented; the owner has not reviewed it. "Open to revisit" lists
  what most needs a ruling. Decision 2 (which places are environments) and how decision 3 marks
  a row are replaced by ADR 0025.
- Date: 2026-11-27
- Builds on: ADR 0009 (the explorer), ADR 0015 (Terraform across directories), ADR 0019
  (Japanese).

## Context

The owner opened the explorer on a real Terraform project for Azure: about 540 resources in
several environments, an explorer file of 39 MB. It was hard to use:

1. The Overview had no way in. Its structure section alone was about 670,000 characters and
   began at a local value of one environment, because every resource is a root of the tree of
   containment (nothing says a resource is part of a file or a directory).
2. Entities of the same name in each environment (`var.enable_overseer`, `module.monitoring`)
   were listed with nothing to tell them apart.
3. There was no way to set the environments side by side.

The owner is to take a test of understanding with the explorer, so the measure is a person
finding an answer quickly and correctly. No work project may be read here, so the work is
measured on a synthetic project of the same size (`internal/largeproject`: Azure in four
environments, AWS in three, 509 managed resources; at scale 12 an explorer of about 40 MB).

No core principle changes. The index format and the data document (`docs/explorer-contract.md`)
do not change: everything below is worked out in the browser from what the document holds.

## Decisions

### 1. Where an entity is: the directory of its evidence

An entity's place is the directory of the document its first evidence points into, with the
source when the index has more than one (`packages/explorer/src/places.ts`). It is read from the
evidence, which every confirmed record has, and not from the form of an ID. The place is shown
beside an entity wherever a line shows it, is a fact on its page, and is added to a link when
another entity has the same name.

### 2. Environments are worked out, without naming a tool

A place is an environment when it holds configuration (a resource, a component or a
configuration, by core type), when no component of another place depends on something in it,
and when another place in the same directory declares something at the same address (the ID with
the path of the place taken out). Places that a component of an environment depends on, directly
or through another, are shared: the modules. Environments in one directory are a family
(`azure/env`: dev, dr, prod, stg); one environment is only ever set against another of its
family.

This names no tool: it holds for Terraform root modules and the modules they call, for a stack
of CloudFormation per directory and the templates it nests, and for any layout of one directory
per environment. A project of one root, or of directories that share nothing, has places and no
environments, and the Overview says so. The rule was checked against the three fixtures the
explorer is tested with (none has environments) and the Azure fixture (two, three shared
modules).

### 3. The comparison of one entity is a list of records, not a value

`compareOf` (`packages/explorer/src/compare.ts`) sets an entity, and each configuration that is
part of it, beside the same entity in every environment of its family; an entity of a shared
place is followed into each environment that uses it. A cell lists the records that say what
sets the entity in one environment: what it refers to and depends on, followed through
configuration for at most four steps and never into another environment (the line of a variable
file, the argument of a module call, the default of a variable), each with its own status and
evidence. Nothing works out which of them wins: that would be a rule of a tool, stated by no
record. A row is marked "differs" when the confirmed statements of its cells read differently
once the path and name of the environment are taken out; comments and other inferences are
shown and not compared.

The page of a family lists the settings its environments declare on their own (what nothing
contains and nothing else of the family leads to: a variable, not the line that sets it), each
once, those that differ first.

### 4. The Overview is a way in, and stays the same size

The Overview is a list of short sections, each with its count and a way to the rest: the
sources and how the records stand, the project (when one is recorded), environments, the
shared parts, key decisions, recent changes, known gaps, the start of the structure, the
diagram and the types. A section lists at most eight items; the rest are on a page of their
own. Recent changes are the issues of a tracker read as a source; the index records nothing
over time, and the section says so rather than guess.

Long lists go to pages: the structure by place, the decision log, the gaps of one kind, a page at
a time. A part of a page that would hold hundreds of entities (a place in the structure, the
entities of one type in one place) is closed and drawn only when it is opened
(`lazyDetails`, `lazyView`): a page of a large project holds what is in view.

### 5. Search shows a declaration once

Search ranks as before. The page of a search asks for 100 hits and shows the same declaration in
several environments as one result, at the place of its best hit, with the others named and a
way to compare them. Without this, four environments of one variable took the first four places.

### 6. Budgets, measured in a browser

`tests/e2e/large.e2e.ts` writes the synthetic project at scale 12 (an explorer of about 40 MB), opens
each kind of page from disk in a fresh tab and holds it to these budgets: shown within 1.5 s,
a heap below 160 MB, fewer than 5,000 elements and 20,000 characters of text, and a closed part
drawn within 0.5 s of being opened. What was measured before and after is in
`docs/measurements/large-project.md`.

## Consequences

- The Overview of the AWS fixture lists what it listed before, as the fixture is small; the
  decision log and the full gaps of a large project are a step away.
- The page of an entity has a section "In other environments" when it can be compared.
- Every word is in the catalogue of ADR 0019, in English and Japanese.

## Open to revisit

- The rule for environments is a heuristic. A layout of one root with a variable file per
  environment (`env/dev.tfvars`, `env/prod.tfvars`) is not recognized as environments; its
  variables can still be compared by hand on their pages. A rule for it would read variable
  files, which is a fact of Terraform: it would belong in the index (a record of the linker), not
  in the explorer.
- "Differs" compares text. Two statements that say the same value in different words would be
  marked as different.
