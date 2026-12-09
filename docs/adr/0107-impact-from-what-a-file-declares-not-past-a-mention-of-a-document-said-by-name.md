---
id: adr-0107
date: 2026-11-30
---

# ADR 0107: Impact from what a file declares, not past a mention of a document, said by name

- Status: proposed. The owner asked for the change on 2026-11-30 (the fifth interview) and has not
  reviewed this record. No principle of `docs/architecture.md` changes: an impact still says what
  makes it incomplete (ADR 0007), and identifiers stay in what `--json` prints.
- Date: 2026-11-30
- Changes: ADR 0063 (where the walk of an impact starts and how far it goes), ADR 0084 (how the
  text to paste names what it lists).

## Context

The fifth interview used the command line on the AWS fixture (A), the multi-environment fixture
(M) and this repository (B), at main a050975. Reproduced with the same commands:

- `atlas impact infra/modules/network` on M listed four files and the README, and none of the
  calls of the module in dev, stg and prod. A call depends on the resources its module declares,
  but a directory is linked to its files only, and the walk started from the directory.
- `atlas impact infra/envs/prod/variables.tf` on M listed its directory and the README. The
  variables the file declares are linked to it by the line they cite, not by an edge.
- `atlas impact internal/wiki/architecture.go` on B said 7 of code, 2 tests and 132 documents,
  and was cut by maxTokens: the walk went from a decision to every document that mentions it, and
  from those to the documents that mention them. The code was a few lines under eight decisions
  of a paragraph each.
- Every line of the text named an identifier (`file:docs/runbook.md`, `issue:ORD-42`,
  `claim:file:infra/main.tf/imports-not-analysed`), and what was not analysed was said in English
  in a Japanese run, once a file.

## Decisions

1. **What a file or a directory declares is where its walk starts.** For a target that is a file
   (`code:file`) or a directory (`code:directory`, `code:package`), every entity of a core type
   other than `project` whose first evidence lies in it is a seed, said at distance 1 as
   `declared_in` (a `via` with no `relationshipId`). A setting whose resource or component is
   also declared there is reached from that, and is not a seed of its own. A walk takes 50 seeds at
   most (`core.RetrievalRequest`); the rest are listed first in the frontier, with the limit
   `maxSeeds`.
2. **A mention of a document is not followed.** The walk follows the edges that end at what it
   took in, as before, but not a `references` edge that ends at a document (by its core type, or
   its path when it has none) other than a seed. A document that depends on the target is listed;
   what only mentions that document is not. Any other edge from a document is followed: a decision
   that mitigates a risk about a resource still bears on the resource. `core.RetrievalRequest`
   takes a `Follows` function for this; nil walks as before, so no other walk changes.
3. **Code and tests are said whole, documents by their count.** The text lists every dependent of
   code and every test; of the documents, the count and the first three, and of the decisions that
   bear on the change, the first three. `--full` lists all of them. `--json` holds all of them, as
   before.
4. **The text names what it lists, never by identifier.** A file or a directory by its path, a
   ticket by its number and title, what a file declares by its name and that file
   (`module.network (infra/envs/prod/main.tf)`), anything else by its name. A gap is said by what
   its claim says; the imports a domain did not analyse are counted in one line; a disagreement
   said above is counted, not said again. A sentence an extractor writes in its own voice is said
   in Japanese by a table of the command line (`recordSentences`), in the words of the explorer's
   pattern where it has one, and a test holds each to the Go code that writes it. The commands a
   line tells a reader to run keep the identifier, which they take.

## Consequences

- The recorded outputs of the reference change for impact and nothing else (`-accept`: 7 files,
  the impact steps of the AWS, code and research fixtures).
- The index has one record of a resource of a module for all its calls. A walk from a file of
  variables reaches the settings of those resources that the values feed, and stops there: a
  setting is part of its resource, and the walk does not go from a setting to the resource, so it
  does not reach the calls of other environments. A setting is said on the line of its resource
  (`azurerm_virtual_network.main (…): 2 settings (address_space, location)`), which names the
  resource. Following a setting to its resource was tried and dropped: on B it reached the whole
  Terraform of a fixture (122 of code from one Go file) and the calls of other environments.
