---
id: adr-0184
date: 2026-12-03
---

# ADR 0184: A ticket is not untied silently, and a value is said in each environment

- Status: proposed. The owner asked for it after the ninth interviews of 2026-12-03 (B1: 田中,
  佐々木) and has not reviewed this record. No core principle of `docs/architecture.md` changes:
  every line added says what a record says, with the file it is in, or says what was not read.
- Date: 2026-12-03
- Builds on: ADR 0057 (the settings linker), 0063 (impact), 0077 (what is open), 0143, 0173,
  0176, 0182 (decision 6).

## Context

Two people used `atlas` on a copy of the AWS fixture (A) to which they added two environments:
`envs/prod`, which calls the directory `infra` of a remote repository with `git::` at v1.4.0,
passes `backup_retention_days = 30` and has a file of values that sets 7 for a variable of its own
and a value for `unknown_var`, which nothing declares; and `envs/stg`, which calls the same
directory at v1.2.0 and passes nothing for the backups. The default of the variable was 21.

- After `atlas index` (and `--full`), the open proposal ORD-57 and the done ticket ORD-42 were no
  longer tied to the setting of the backups: impact, status and inspect lost them, the proposals
  of status went from 1 to 0, and nothing said so (田中:「リリース判定で『未解決の提案はない』と読み
  違える」). The argument of the call of prod is a second setting whose name answers to the words of
  the tickets, and the linker of ADR 0057 ties a text to a phrase only one setting answers to.
- The impact and the page of the variable said 「設定は 21」 and "defaults to 21" while prod passes
  30; the impact of a variable that both environments set said "Complete" (佐々木).
- The impact of the file of values said only that no import extractor reads it, not that
  `unknown_var` is declared nowhere.
- The impact of the call of prod did not name the repository and the version it fetches.

## Decisions

1. **A ticket whose words several settings answer to is tied to each.** The settings linker ties
   an issue to every setting a phrase of its words names when two or more answer to it, by
   `affects` of status `inference`. What an open issue proposes against them is one proposal, a
   claim about every one of them and the issue, which says the value of each where it is set:
   "ORD-57 asks for 35 days and is not closed; 2 settings answer to its words: 30
   (envs/prod/main.tf), 21 (infra/main.tf)." No one of them is chosen; it is counted once, as the
   list of what is open counts it. A decision record and a document that says how things are are
   read as before.
2. **What a run drops of what it keeps is said at the end of `atlas index`.** A relationship whose
   two ends are both still in the index, and a disagreement or a proposal about records that are
   all still there, that the run did not write again, are listed last: "Gone since the last run,
   of what is still recorded (n):", ten of them, and every ID in `gone` of the JSON. A document
   that went takes its records with it, which the counts say.
3. **The value of a variable in each environment, from one place.** `environmentValues` of the
   command line works it out for the impact, for what bears on a change and for the data document
   of the explorer: of a variable of a module, what each call passes, followed to the line of a file
   of values or the default of the variable of the environment it reads; a call of the directory of
   the variable from a remote repository passes it by the argument of its name, and the version it
   fetches is said. A value set over a default that differs says so: 「prod：envs/prod/main.tf で
   30（既定値 21 を上書き。v1.4.0 を取得）、stg：既定値 21（ここで宣言された値。v1.2.0 を取得）」.
   - The impact counts what sets the variable in each environment with what depends on it, by
     `sets`, and is not complete while an environment fetches the module from a remote repository:
     what those versions declare is not read, and the defaults said are those of this source.
   - Where a proposal or a disagreement bears on the change, the impact says after them what the
     configuration sets in each environment.
   - The data document holds `environmentValues` for the variables of a directory an environment
     calls from a remote repository, which the comparison of the explorer cannot follow, and the
     page of such a variable says them under "Values by environment".
4. **The table of the environments of the wiki has the settings only some declare.** A row whose
   setting has a value in some environment and is not declared in another is drawn with
   "not declared" in the others, from the rows `#/environments` is drawn from; an output, an import
   or a move of one environment is not such a row.
5. **A file of values names each line whose variable is not declared.** Its impact says, for each,
   「unknown_var は宣言された変数がありません」, and is not complete.
6. **The impact of a call of a module from a remote repository says where it is fetched from**:
   "Fetched from: the repository …, path infra, fixed at v1.4.0", `fetchedFrom` in JSON, before
   the other environments that use the same source.

## Consequences

- The explorer page changed: the recorded outputs of the command line hold its new size and hash
  (`-accept`); no other recorded output changed, since no fixture of them calls a module from a
  remote repository or has a ticket two settings answer to.
- The value a variable is set to in an environment says what sets it, in the impact of the
  multi-environment fixture too: "stg: set 30 by infra/envs/stg/terraform.tfvars".
- The data documents of the Azure and the multi-environment fixtures hold rows of the wiki for
  variables declared in one environment only, and the second its `environmentValues`.
- What sets a value is said by its path; nothing of the text of a file is read again for it.
