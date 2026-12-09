---
id: adr-0097
date: 2026-11-30
---

# ADR 0097: Learning asks why from what a project decides, proposes and disputes

- Status: proposed. Asked for after the fourth interview of 2026-11-30 (Y5); the owner has not
  reviewed this record. It changes ADR 0086 and ADR 0090 (what is asked, the reasons offered as
  wrong) and makes one more exception to ADR 0012 in the way ADR 0066 did. No core principle of
  `docs/architecture.md` changes. Decision 7 was amended on 2026-11-30 by the owner's decision:
  the learner's file moved from the project to the home of the user.
- Date: 2026-11-30
- Changes: ADR 0012, ADR 0066, ADR 0086, ADR 0090.

## Context

On 2026-11-30 five people used the quiz again on `main` at cb20b35. On this repository 76
questions could be asked, of which 5 asked why and 3 what a change reaches; 32 asked what a thing
is and 36 how parts connect. A lead said that what they want to see of a newcomer is whether they
can say why something was decided. On the AWS fixture four questions could be asked and
`atlas quiz --set intro`, which says it is ten, showed four without saying why. The wrong reasons
of a decision included sentences that are no reason ("A dry run says where to and when." next to
ADR 0010: the first sentence of another decision that says why further on). Options were English
records in full, and options that are parts carried their IDs ("azurerm_resource_group.main
(resource:infra/envs/dev/…)"). A freelancer found that `atlas quiz answer` writes into the
checkout of a client and did not know where.

66 of the 83 decision records of this repository are proposed (their status says so), and ADR 0012
asks nothing of a record that is not confirmed. Their contexts are confirmed: what the record says
was the situation. That is where most of the reasons of this project are.

## Decisions

### 1. The reason a record gives is its first sentence that tells it apart

The reason of a decision record is a sentence of its context (`Context: …`), one of its first three
that does not open as a sentence of another record's context does (the first four words, numbers
aside: "On 2026-11-29 five personas used …", "After ADR 0043 the coordinator …"), does not open with
a word that points back to a sentence before it (this, these, they, then, it, both) or with a
quote, does not end in a colon (it leads into a list), closes the parentheses and quotes it opens (a
sentence cut at a 「。」 inside a quote is a piece of one) and has three words of letters at least
("Reads were slow."). Those of six words or more come first. `decision-context` and
`proposal-reason` (decision 3) ask for the first that makes a question the gate of ADR 0090 lets
through, and the first is the one offered as a wrong reason next to other records. A record with
none gives no reason to ask.

### 2. The wrong reasons are the reasons of the project's other records

The reasons offered as wrong are the reasons other decision records of the project give (by
decision 1, confirmed or proposed) and what its requirements, risks and constraints say, never one
of a record tied to the one asked about. A decision's statement is not offered any more: it says
what was decided, and its first sentence is often no reason at all.

### 3. Why a proposal is proposed (`proposal-reason`, rationale)

A decision record that is proposed, with a confirmed context and a statement of the status
`proposal`, is asked why it is proposed, as its record gives the reason (decision 1), with the
reasons of other records as wrong answers. The question says that it is still a proposal and not
decided. It rests on the two claims, the context (confirmed) and the statement (a proposal), and
on the record itself, which is a proposal: like ADR 0066, a record that is not confirmed is asked
about with its standing and never taught as decided. Its importance is that of a decision.

### 4. Which of the values recorded for a setting it follows (`setting-source`, rationale)

"ORD-42 or ORD-57: which is the setting now?" A setting with a confirmed decision about it and, of
other standing, records that name another value (an issue that asks for one and is not closed, a
document that says another) is asked which of them the configuration follows now. The options are
the value each names with what names it, short ("14 days (ADR 0003)", "35 days (ORD-57)", "7 days
(docs/runbook.md)"), read from the sentences the linker of settings writes (`internal/domaindocs/settings.go`,
ADR 0057). The question rests on the decision and on the records of the other
values with their standing; its explanation says that the proposal is not decided and that neither
side of a disagreement is called right: only which value is set.

### 5. Options in Japanese, IDs after the answer

On a Japanese page and with `--lang ja`, a text of a source that is not in Japanese is marked
「原文（英語）」 and cut shorter (100 characters). It is not translated (AGENTS.md); a summary in
Japanese a model wrote is generated text and is not used (ADR 0034, ADR 0090). A question shows
the names of what it gives and offers, not their IDs; the IDs are listed with the records it rests
on after it is answered, and in `--json`.

### 6. A set that is short says so

When `atlas quiz --set intro` and the learning page find fewer than ten questions, they say how
many and why: the project gives no more (with how many records are not asked about, by their
status), what was asked for narrows it, or the rest are answered and not due yet.

### 7. The learner's file is kept in the home of the user, and says where it is

Amended on 2026-11-30 by the owner's decision. The first version of this decision kept
`.atlas/atlas-learning.json` next to the index, and one of the people interviewed said why that is
wrong: the directory of a customer's repository then holds the learning history of the person who
works in it, and a person's answers are theirs, not the project's.

The learner's file is kept in the home of the user, apart from every project, in the directory of
the file of projects (ADR 0083): `$XDG_CONFIG_HOME/context-atlas/`, or `~/.config/context-atlas/`
when XDG_CONFIG_HOME is not an absolute path. Under it each project has a directory of its own:

- `learning/projects/<id>/atlas-learning.json` for a project registered with `atlas projects add`,
  by the ID it is registered under;
- `learning/directories/<hash>/atlas-learning.json` for any other, by the first 32 hexadecimal
  digits of the SHA-256 of its directory with its links resolved.

The two are apart because a registered ID could be any word, a hash among them. The directories
and the file are for their owner only (`0700`, `0600`). Nothing of the learner is written into the
project: `atlas quiz`, `atlas explore`, `atlas export` and `atlas serve` read and write the file in
the home, and the explorer they write holds what it held before (the questions, written with the
key; no answer and not the key).

What an earlier version kept is moved once, the first time a command writes an answer (`atlas quiz
answer`, `atlas quiz run`): a file in `learning/directories/` of a project registered since, then
`.atlas/atlas-learning.json` of the project. A command that only reads (`explore`, `export`,
`serve`, `status`, `context`, `atlas quiz` and `atlas quiz progress`, the tools of `atlas mcp`)
reads such a file where it is and moves nothing: on 2026-11-30 an `atlas explore` of a fixture
moved the file of the fixture into the home of whoever ran it. When no file is found anywhere, a
command starts one in the home, as before: the questions and their fingerprints are made with its
key, and `atlas quiz answer` must find the questions `atlas quiz` listed. A file that is moved is
written to where it is kept now and then removed where it was, and one line on standard error says
so: "Moved your answers from .atlas/atlas-learning.json of the project to
$XDG_CONFIG_HOME/context-atlas/learning/directories/<hash>/atlas-learning.json.". A file that does
not load is not moved and not replaced; the command refuses, as it did, and names it.

Every command that writes the file says where, without an absolute path: "Your answers are kept on
this machine in $XDG_CONFIG_HOME/context-atlas/learning/projects/<id>/atlas-learning.json, outside
the project." (`~/.config/context-atlas/...` when that is where it is), and `--json` gives the same
in `learningFile`. When neither XDG_CONFIG_HOME nor HOME is an absolute path there is nowhere to keep
it, and these commands refuse with `no_home`, as `atlas projects` does.

Costs. A project moved to another directory, or a copy of it, starts a new key unless it is
registered; registering it keeps its answers under its ID wherever it is. Removing a registration
leaves the file under the ID, and the project then starts under its hash. The tests keep
XDG_CONFIG_HOME and HOME in directories of their own (`tests/go-programs.ts` for `pnpm test` and
`pnpm e2e`, `TestMain` of `internal/cli` and `internal/integration` by `internal/testhome`, for every
program and script they run, and the IO of their tests), so a run of the tests writes nothing in the
home of whoever runs them. Each fails the run when a file was kept under the HOME of the run although
XDG_CONFIG_HOME was set, which is what atlas would do in the real home of a person who sets it.

Amended on 2026-12-03: the first version of this check compared what atlas keeps in the real home
before and after the run, and failed the tests of at least five workers in a few days when another
atlas of the same machine, run by someone else, wrote there meanwhile; in `go test` it failed a
package after `PASS` without naming a test. With both variables pointed at the run, what the tests
run cannot reach the real home through either, and what another program writes there is not looked
at. The programs the tests run that keep a cache under HOME keep it where it was: Go (`GOCACHE`,
`GOPATH`, `GOENV`), and for `pnpm test` and `pnpm e2e` the browsers of Playwright and the pnpm of
Corepack.

## Measured

`docs/measurements/learning-0097.md`, by the method of `docs/measurements/learning-0090.md`.
