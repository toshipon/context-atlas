---
id: adr-0026
date: 2026-11-28
---

# ADR 0026: What a project is for and can do, in workspaces, Japanese READMEs and infrastructure

- Status: proposed. It is implemented. The owner has not reviewed it; "Open to revisit" lists
  what most needs a ruling.
- Date: 2026-11-28
- Builds on: ADR 0004 (status and provenance), ADR 0014 (an update writes what a full rebuild
  writes), ADR 0019 (Japanese), ADR 0021 (the project, capabilities, the Overview that opens
  with them).

## Context

ADR 0021 made a project of the README at the root of a source and capabilities of its sections,
and the Overview of this repository now says what it is for, can do and is made of. On the
owner's real work project the same parts said nothing. Three causes, reproduced with a synthetic
fixture of the same shape (`examples/synthetic-workspace-project`):

1. The indexed directory is a workspace: an infrastructure repository and a documentation
   repository side by side, and no README at the top. A project was only made of a README at the
   root of a source, so none was made.
2. The READMEs are Japanese. The infrastructure README has nothing under its title; what it is
   for is under `## 概要`, its rules under `### 設計原則` inside `## モジュール設計方針`. The docs
   README has a title and `## ドキュメント執筆ルール`. Only `機能`, `できること` and `特徴` were
   understood, matched at the start of a heading.
3. An infrastructure repository lists no features and shows no commands. What it can do is in
   what it declares, which the index already holds.

No core principle changes. `internal/core` does not change. No new entity or relationship type.

## Decisions

### 1. The names of sections, in one table

`domaindocs` recognises what a section of a README says by one table (`sectionNames` in
`internal/domaindocs/project.go`), a row per kind with the English and the Japanese words:

| Kind         | English (the words a heading starts with)                                 | Japanese (words a heading holds)               |
| ------------ | ------------------------------------------------------------------------- | ---------------------------------------------- |
| purpose      | Overview, About (this repository), Purpose, Introduction, What is this    | 概要, 目的, はじめに, このリポジトリについて … |
| capabilities | Features, Key features, Capabilities, What it does / provides, …          | 機能, できること, 特徴, 提供するもの, 構成     |
| usage        | Use, Usage, Commands, CLI, Getting started, Quick start                   | 使い方, コマンド, 利用方法                     |
| principles   | (Design / Guiding / Coding / Writing) principles, conventions, guidelines | 原則, 方針, ルール, 規約, ガイドライン         |

A Japanese heading is matched on the words it holds, because Japanese puts the head of a
compound last (`主な機能`, `モジュール設計方針`, `ドキュメント執筆ルール`); when it holds words of
two kinds, the one that ends last wins (`機能概要` is about purpose, `機能の設計方針` about
principles). A number in front (`1. `, `2.1 `, `第2章 `) is not part of the name. English
headings keep the rule of ADR 0021, so no README of the recorded fixtures reads differently.
"Architecture" and "Layout" are not words for capabilities: the AWS and the research fixtures
list parts under them, which are not what a project can do. A row is all it takes to add a name.

A section of another kind inside a section is not part of it: the items of `### 設計原則` under
`## 機能` are principles, not capabilities. An item under a section and under the one around it
of the same kind is read once.

### 2. What a project is for

The first paragraph under the title describes the project, as before. When there is none, the
first paragraph of the first purpose section does, and the project cites the title line and that
paragraph. When neither exists, the description is what it was (a sentence that says the README
has a title and nothing under it), and a claim with status `unknown` about the project says that
what it is for is not recorded, and where it was looked for. Nothing is made up for it.

### 3. Principles are decisions, as inferences

Each item of a principles section is a `decision` entity, an `inference` with confidence 0.7,
citing its line, named as a capability is named; with it a claim with status `unknown` says
that whether it was decided, by whom and why is not recorded (rule 5 of `AGENTS.md`). A README
states a rule the project follows; it does not record a decision. A principle is never asked
about in Learning (ADR 0012): it is an inference.

The ID of a capability or a principle whose name holds letters of another script than ASCII is
the name as a record key (`pipeline.RecordKey`): the few ASCII letters of `1 モジュール 1 責務`
would make `1-1`. Names in ASCII keep the IDs of ADR 0021.

### 4. The projects of a workspace

A source whose root holds no project (no README at the root that has a title) is read as a
workspace: the README at the top of each directory (`<dir>/README.md`, `README.markdown` or
`README`, in any case) names a project, read exactly as the README at the root is (sections,
capabilities, principles, the unknown purpose). The project is an `inference` with confidence
0.8: where the README is says that the directory is a project of its own, not what it says. A
README deeper down is a document of its project. Two repositories with one title are told apart
by the directory.

This is `domaindocs.WorkspaceLinker`, wired with the documentation domain, before the code
structure. It is a linker because whether the root names a project is known only of the whole
source. It asks the run for what it reads of each README (`LinkInput.Facts`), keeps the hashes
of the lines it cites and cites them with `RecordBuilder.EvidenceAt`, so a README that did not
change is not read again and an update writes what a full rebuild writes (ADR 0014; the test of
the workspace runs twice with a memory and compares).

The code structure linker relates a package whose manifest is at the top of a repository to the
project recorded in that directory, as it does at the root (`part_of`, an inference with
confidence 0.9). A repository with a manifest and no README names no project: the manifest names
one only at the root, as before.

The configuration does not name a project's README. The rule above needed no setting on the
fixture or on the shape the owner described; a setting is added when a project needs one.

### 5. What the Overview says, for each project

The explorer gives each project a scope (`packages/explorer/src/projects.ts`): a record belongs
to the project whose directory (that of its first evidence) holds the record's place most
closely, in the same source. The project section lists every project, and says how many there
are when there are several. For each it lists what its documents say it can do, then:

- **What its infrastructure provides**: each directory the project's environments call into
  (the shared places of ADR 0022), with the resources it declares counted by the
  `visualization.group` of their type, and the names of those of no group. The Overview says
  that this is worked out from the records, not stated by a document, and each directory is a
  link to its record and its evidence. Nothing is said about a purpose.
- **Its environments**, by the directory they are in, with the way to compare them.
- **What was decided for it**: the principles of its README and its decision records.

What is not recorded is a notice in the voice of the page that says what to write, and where:
under the purpose of a project with an unknown claim about it, and where no document lists what
a project can do. The words are in both catalogues (ADR 0019).

Groups are the vocabulary's words (`Network`, `Compute`, `Data`, `Security`, `Monitoring`,
`Management`) and are shown as they are written there.

## Measured

`internal/integration/workspace_fixture_test.go` against tables written by hand, and
`docs/measurements/workspace.md`:

| Measure                                                   | origin/main (994b248) | After   |
| --------------------------------------------------------- | --------------------- | ------- |
| Projects of the workspace, of 2                           | 0                     | 2       |
| Projects with name, purpose, lines and standing right     | 0                     | 2       |
| A purpose not recorded, said to be unknown, of 1          | 0                     | 1       |
| Principles as inferred decisions, right, of 6             | 0                     | 6       |
| Resources of the modules extracted and of the right group | 13 / 13               | 13 / 13 |
| Records confirmed that the tables leave unconfirmed       | 0                     | 0       |

The Overview of the fixture's explorer is measured in `packages/explorer/test/workspace.test.ts`
and in a browser (`tests/e2e/workspace.e2e.ts`, English and Japanese).

## Recorded outputs

15 of the generated inputs (`testdata/parity/vectors/domains.json`) have a README with a title
alone; they now carry the unknown claim of section 2, and their digests were recorded again.
With the claim left out the digests of the reference hold, so nothing else moved. The index of
this repository at the reference commit did not change (`internal/cli/self_test.go`). The
explorer page was built again, so the sizes and hashes of the explorer files of the recorded
scenarios changed, and nothing else in them.

## Open to revisit

- Whether `atlas init` should say that it found a workspace, and list its repositories.
- Whether a repository with a manifest and no README should name a project in a workspace.
- Whether `.atlas/config.json` should be able to name the README of a project, for a workspace
  that has a README at its top as well.
- Whether the Azure vocabulary should hold the types of a managed database
  (`azurerm_postgresql_flexible_server`): today they are of no group. Adding a type obliges the
  Azure fixture to use it (`TestAzureFixtureDeclaresTheVocabulary`).
- Whether a principle should be related to its project by an edge, like a capability (ADR 0021).
