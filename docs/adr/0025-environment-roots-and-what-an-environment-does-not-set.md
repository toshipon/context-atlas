---
id: adr-0025
date: 2026-11-28
---

# ADR 0025: Environment roots, and what an environment does not set

- Status: proposed. It is implemented; the owner has not reviewed it. "Open to revisit" lists
  what most needs a ruling.
- Date: 2026-11-28
- Replaces: decision 2 of ADR 0022 (which places are environments) and how its decision 3 marks a
  row. Builds on ADR 0015 (Terraform across directories) and ADR 0019 (Japanese).

## Context

The owner opened the explorer of ADR 0022 on a real Terraform project for Azure in several
environments. Three things could lead a person to a wrong answer:

1. For an environment that does not set a variable (it passes nothing to the module, its
   variable file has no line for it), the comparison showed only "var.x defaults to false". That
   reads like a value set there.
2. The twelve directories under `modules/` were taken for environments. Nothing called them in
   the index: an environment can call a module of its own repository by a pinned reference
   (`git::…//modules/x?ref=…`), which is not a directory of the source, and a module may be called
   by nothing yet. Directories that nothing calls and that declare the same names (`var.location`,
   `var.tags`) were all that ADR 0022 asked for.
3. A directory of CDN configuration beside the environments was one of them. It declared
   `var.location` like they did, so it joined their family, and every row of the family read
   "differs": the CDN declared almost none of them, and a setting missing in one column was a
   difference.

No work project may be read here. `examples/synthetic-multi-environment-project` has the same
shapes: three environments under `infra/envs` that call modules (two of them by a pinned
reference), a CDN root beside them, a root for the state storage, a module nothing calls, and
variables passed in some environments only. `ground-truth/environments.json` says by hand which
directory is what and what sets five settings in each environment.

No core principle changes. The index does not change. The data document gains one optional
field (`environments`, below).

## Decisions

### 1. An environment is a root, alike with another beside it

A place (the directory of an entity's evidence) is an environment when all of these hold:

1. it holds configuration of its own (a resource, a component or a configuration, by core type),
   and is not the root of its source;
2. no component of another place depends on something in it: it is not called;
3. no segment of its path is a directory of modules (`modules`, `module`);
4. it shows a sign of a root: it declares a component (a call, read or not), values are
   supplied to its declarations from a document of their own (a configuration depends on a
   configuration of the same place written in another document, as a variable depends on the
   line of a variable file), it is named like a stage (`dev`, `stg`, `prod`, `dr` and the like),
   or it is in a directory such as `env`, `envs`, `environments` or `live`;
5. it is alike with another such place in the same directory: at least half of the declarations
   of the larger of the two (its records that nothing contains, by their address in the place)
   are declared by both.

Places alike directly or through another are a family. A root beside a family that is alike
with none of it is listed in the Overview as applied on its own, so that a reader knows why it
is not compared. The names and the share are data (`environmentRule` in
`packages/explorer/src/places.ts`). The rule names no tool: a component, a configuration and a
document are core types and locators; the names are how directories of a project are called.

Backends are not a sign: the index does not record the `terraform` block, and recording it
would change what every Terraform fixture holds. A file of values is visible as such without
naming it.

### 2. A configuration can name the families

A source of `.atlas/config.json` can say `"environments": { "<family>": ["<dir>", …] }`, with
directories relative to the root of the source. The command line checks it (each family has a
name and 2 to 100 directories, each a path with no `.`, `..` or slash at either end, none named
twice) and writes it into the data document as `environments`, by source. The explorer then
sets exactly those directories side by side, names each environment by what tells its path from
the others (`live/dev/app` and `live/prod/app` are dev and prod), and works out no environment of
that source. `{}` says the source has none. A named directory that holds nothing is left out, and
so is a family left with one environment.

The configuration is the reader's word, like `tfvars`; it is not a record and has no evidence.
It decides only which directories are compared.

### 3. A cell says what the records of its environment come to

A setting that something supplies in some environment of the family (the walk of ADR 0022 crosses
a `depends_on` to a configuration: a variable that a variable file or an argument sets, what
refers to such a variable) has a state in each cell:

- **set**: a record of this environment supplies it, and the walk ends there (the line of a
  variable file, an argument that is a value). Its claims are shown first.
- **default**: nothing of this environment supplies it. The cell says "Not set in this
  environment. Its declaration says:" with the declaration the walk ended at (in this
  environment before a shared one), and its claims with their evidence: where the default is.
- **unset**: the same, and the declaration states nothing.
- **unknown**: nothing supplies it, and a record on the way has the status `unknown` (a module
  not read from a directory of the source).
- **absent**: the environment does not declare it.

A declaration of the environment that nothing of it refers to is said so ("Nothing in this
environment refers to it"). Every record the walk found is still listed below.

No rule of precedence is applied. "Default" does not say that the default wins: it says that no
record of this environment supplies a value, and what the declaration says. Where nothing was
read (a variable file the configuration does not read, a module from outside the source), a
value set there is not seen, and the page says so.

### 4. A setting an environment lacks is not a difference

A row has the environments that do not declare it (`absentIn`), and "differs" compares the cells
of those that do. A cell with a state reads as its state and the claims that show it, with the
name of its environment taken out; two cells that leave the same default read the same. The page
of a family lists the settings declared in every environment, those that differ first, and apart
from them the settings declared in only some, each with a chip that names where it is.

## Measured

`docs/measurements/multi-environment.md`, before (the explorer of 994b248) and after, on the same
data document of the fixture: 7 directories taken for environments, 3 of them right (precision
0.43), against 3 of 3 (1.00); recall 1.00 both. On the pages of the families, 7 rows marked
"differs", 3 of them falsely (the same in every environment, or declared by the CDN root alone),
against 4 marked and 0 falsely; one setting listed apart as declared in only some environments.
The 15 cells of the five settings of the ground truth have the state it names (none had a state
before). The families of the large synthetic project and of the Azure fixture are the same as
before; in the Azure fixture 9 rows that differed only by being declared in one environment are
listed apart, and the 6 others still differ.

## Consequences

- The Overview states the rule, and names a root beside a family that
  is not compared.
- The data document has one more optional field; `docs/explorer-contract.md` says so.
- Every word is in the catalogue of ADR 0019, in English and Japanese.

## Open to revisit

- The share of 0.5 is a guess fitted to the fixtures. Two environments that grew apart (one holds
  twice what the other does) are not a family; the configuration can name them.
- The names of stages and of the directories that hold environments are a list. A project that
  calls its environments `blue` and `green` in a directory `slots` gets them only through a call
  or a file of values, or the configuration.
- A layout of one root with a variable file per environment (`env/dev.tfvars`,
  `env/prod.tfvars`) is still not environments (ADR 0022).
- "Default" follows the walk of ADR 0022, four steps deep. A value set further away is not seen.
