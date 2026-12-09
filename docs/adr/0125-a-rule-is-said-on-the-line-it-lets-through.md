---
id: adr-0125
date: 2026-11-30
---

# ADR 0125: A rule is said on the line it lets through, and a line says one kind of relationship

- Status: proposed. The owner asked for this (V5 of the interviews of 2026-11-30, the sixth round)
  and has not reviewed this record. It changes how ADR 0079, ADR 0091 and ADR 0119 draw a line,
  not what a line rests on. No core principle of `docs/architecture.md` changes: every line rests
  on recorded relationships, an inference is drawn and said as one, and no port, protocol or
  purpose is said that a record or a table of this repository does not hold.
- Date: 2026-11-30
- Builds on: ADR 0027 (components), ADR 0077 (a system of few parts drawn by its resources),
  ADR 0079 (the lines of a drawing are the relationships recorded), ADR 0091, ADR 0096 (the words
  of a drawing in its language), ADR 0119 (a rule that lets in is drawn the way the traffic goes).

## Context

On 2026-11-30 (`main` at `0dbe466`) two readers who were to hand a drawing to a customer looked at
the synthetic AWS fixture (A) and the synthetic multi-environment fixture (M):

- The drawing of A, in the wiki (`atlas export --format wiki`), in the explorer and in draw.io
  (`atlas export --format drawio`), was `api → aws_security_group.db ← orders`. That the API talks
  to the database was not to be read from it: the group stood between them as a box, and in the
  explorer its box was named `db`, the name of the database. `main.tf` says it plainly: the group
  of the database lets the API in on TCP 5432 (`ingress { protocol = "tcp", from_port = 5432,
security_groups = [var.api_security_group_id] }`) and is attached to the instance
  (`vpc_security_group_ids`).
- A line of a drawing by resource said two relationships at once (`依存 / 割り当て`: the instance
  depends on the group, and the group is attached to it), and the fifteen lines of M's drawing of
  components all said `依存`. Without `--lang` and with an English locale the lines said the types
  as code writes them (`depends_on`, `aws:attached_to`).
- The explorer cut the names of boxes inside a word (`web_applicatio… firewall_policy`), and every
  box of an environment in draw.io said `（リビジョン unversioned）`.

## Decision

1. **A rule is a note on a line, in a drawing of the whole.** A resource that is the start of a
   relationship that lets something in (`allows`, ADR 0119) and of one that attaches it to
   something else (`attached_to`), and that no other line joins, is not drawn as a box in the
   drawings of the whole: the wiki's plan (and so its Mermaid and the explorer), and the draw.io
   file a system of few parts is drawn by when no level is asked for (ADR 0077). In its place there
   is one line from what it lets in to what it is attached to, the way the traffic goes, which
   rests on the records of both relationships and of the rule, and says what the rule lets through
   and the rule: `TCP 5432・aws_security_group.db が許可（推測）`, `TCP 5432, allowed by
aws_security_group.db (inference)`. The lines between the rule and what it is attached to are
   what that note says and are not drawn again. The plan carries the rule (`rule`) and its
   protocols (`protocols`) on the line (`docs/explorer-contract.md`). A rule that lets in but is
   attached to nothing drawn stays a box.
2. **What a rule lets through** is the protocol its settings whose names end in `protocol` state,
   upper-cased, and its ports (ADR 0119): `TCP 5432`. Nothing is said that the settings do not
   state.
3. **One line for each kind of relationship, at the level of resources.** `--level resources` of
   draw.io draws the rule as a box, and a line for each type of relationship between two
   resources, each the way its records go (a rule the way the traffic goes): `orders → db 依存`,
   `db → orders 割り当て`, `api → db 許可 TCP 5432（推測）`. A line of a rule says what it lets
   through.
4. **The words of a line of components say what it reaches.** A dependency between components is
   said by the family of the component it reaches, by a table of each language (`reached` of the
   words of `internal/drawio`): a call (`呼び出し`, `calls`) of the edge and of what runs apps,
   `メッセージ` of messaging, `データの読み書き` of a database, `ファイルの読み書き` of storage,
   `配置先` (`placed in`) of the group that holds resources, `ログの送信先` of monitoring,
   `シークレットの参照` of secrets, and `依存` of anything else. A rule between components is drawn
   the way the traffic goes, as between resources. It is a reading of the records by a rule of this
   repository, as the wiki already says what an arrow carries by what it reaches. Every other type
   of relationship is a line of its own with its word. The file keeps the types and their counts
   (`types`) for whoever needs them.
5. **A drawing in English says words, not types.** The English of a type of relationship is a
   table of `internal/terms` (`depends on`, `attached to`, `allows`), used by the wiki and by
   draw.io; the language is the one of `--lang`, else of the locale (ADR 0096).
6. **A revision is said only when there is one.** `unversioned` is what a source that is not
   versioned records; draw.io says no revision then.
7. **A box of a resource says its kind and its name.** In the drawings of the explorer a box of a
   resource has two lines: its type without the word of its provider, and its own name
   (`security_group` / `db`). A type too wide for the box loses its first words, never a part of a
   word (`…firewall_policy`). The full name stays its title.

## Consequences

- An index stays as it was; the data documents of the explorer, the pages of the wiki and the
  recorded outputs of the command line that write a drawing change.
- A drawing of the whole of A shows two boxes and one line, `api → orders`; the draw.io file of
  `--level resources` still shows the group, with three lines.
- The words of a line of components are a reading by family. Where a family says nothing of the
  purpose (`other`, `networking`, `identity`), the line says `依存`; a new word goes into the table
  with a test.
