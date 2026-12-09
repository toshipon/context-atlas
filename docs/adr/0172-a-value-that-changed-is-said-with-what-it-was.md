---
id: adr-0172
date: 2026-11-30
---

# ADR 0172: A value that changed is said with what it was and what it is

- Status: proposed. The owner asked for it after the sixth interviews of 2026-11-30 (the second
  item, "atlas diff が値の変化を見落とす") and has not reviewed this record. It changes ADR 0109
  (what a snapshot holds) and ADR 0077 (the state of the last run on the page). No core principle
  of `docs/architecture.md` changes: a value is said only as a claim states it, and a value that is
  withheld (ADR 0099) is never written, only that it changed.
- Date: 2026-11-30
- Builds on: ADR 0077, ADR 0084, ADR 0099, ADR 0109.

## Context

On copies of the fixtures at `main` `0dbe466`:

- M: `app_replicas` of prod changed from 4 to 6 in `infra/envs/prod/terraform.tfvars`, a snapshot
  written before and after `atlas index`, and `atlas diff` said 「記録：追加 0 件、削除 0 件、状態の変化
  0 件」, with every list empty, while `atlas status --changes` said that 2 lines of evidence had
  changed.
- A (山本): `desired_count` from 2 to 5 and `instance_class` from `db.t4g.medium` to `db.t4g.large`
  in `infra/main.tf`: the same.

A snapshot lists the ID, the status and the evidence of each record (ADR 0109). A value changes
the statement of a claim and the hash of its line, and keeps its ID, its status and where its line
is: nothing a snapshot held. `atlas index` said how many documents it worked through, and the
page listed the claim among the records the last run changed with its new statement only.

## Decisions

1. **One reading of a value.** `query.SettingValues` reads, of every confirmed fact about a
   configuration, the setting (the name of the entity), where its first line is (`path:line`) and
   the value its statement states (`app_replicas is 4 in …` → `4`), or, when the claim withholds
   what its lines hold (`terraform.Withholds`, `cloudformation.Withholds`: declared sensitive,
   NoEcho, a name that suggests a secret), no value and a hash of the hashes of its lines, keyed
   (HMAC-SHA-256) with a key of the project: `.atlas/snapshot-key`, made the first time a snapshot
   is written, mode 0600, in the directory of atlas that ignores itself and never exported. An
   unkeyed hash of a line would let whoever holds a snapshot try values until one matches; a
   short password falls to that. Two snapshots of the same project compare.
   `query.ValueChanges` compares two of those by claim: a value said differently, or, for a value
   that is withheld on either side, lines that hash differently. A claim that is new or gone is a
   record added or removed, as before.
2. **A snapshot holds the values (version 3).** A record of a snapshot that is such a claim also
   has `setting` and `value`, or `setting` and `valueHash` for a value that is withheld. ADR 0109
   said a snapshot holds no text of the documents; it now holds the values of settings that are
   not withheld, which the owner asked for. `atlas diff` reads versions 2 and 3; it lists a value
   that changed under `records.changed` with `setting` and `value` (`from` and `to`, or
   `withheld: true`) and says "Records: 0 added, 0 removed, 0 changed status, 1 changed value",
   「記録：追加 0 件、削除 0 件、状態の変化 0 件、値の変化 1 件」, and the line
   `~ infra/envs/prod/terraform.tfvars:4 app_replicas 4 → 6`.
3. **The run that took a change in says it.** `atlas index` compares the index before it with the
   one it wrote: "Values changed since the last run (1):" and the same line, 「前回の実行から値が変わった
   設定（1 件）：」; `--json` has `changedValues`. The state of the run keeps them, and the page lists
   each, with its line, its setting and its old and new value, above the claim among the records
   the last run changed (`audit.lastRun.values`, `docs/explorer-contract.md`).
4. **A value that is withheld is said to have changed, and not said.** "db_admin_password changed
   (the value is withheld)", 「db_admin_password は変わりました（値は非公開）」. Neither value is
   written into a snapshot, the output of diff or index, the state or the page.

## Consequences

- A snapshot of version 3 holds the values of settings. A person who shares a snapshot shares
  them; a value that is withheld stays out.
- The recorded outputs of `export --format snapshot` and of the page change where a snapshot or
  the audit is written; they are recorded again with `-accept`.
