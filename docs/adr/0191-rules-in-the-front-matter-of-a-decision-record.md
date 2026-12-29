---
id: adr-0191
status: accepted
date: 2026-12-19
tags: [decision-records, front-matter, conflicts]
relates: [adr-0186, adr-0057, adr-0060, adr-0004]
---

# ADR 0191: Rules in the front matter of a decision record, checked against the values the index holds

- Status: accepted on 2026-12-19. The owner decided to build it as written here: the prose of
  the record is the source of truth and the rules are in its front matter. It was first proposed
  on 2026-12-18 after the measurement of `docs/measurements/rules.md`. No principle of
  `docs/architecture.md` changes: a rule is an assertion with a status and the lines it was read
  from, read from a source document as data and never executed. How it was built is in
  "Implementation" below.
- Date: 2026-12-18 (proposed), 2026-12-19 (accepted)
- Builds on: ADR 0186 (front matter), ADR 0057 (decisions tied to settings, conflicts), ADR 0060
  (a value per environment), ADR 0004 (statuses and evidence).

## Context

A decision record says what was decided in prose. The index keeps the decision as a sentence, and
ADR 0057 ties it to a setting when its words name the setting and a number with a unit agrees or
disagrees with the setting's value. 36 records and requirements were written by hand as rules of
the form subject, attribute, operator, value, unit, condition, with the lines they were read from
(`docs/measurements/rules.json`):

- 31 of 36 documents could be written whole, and the other 5 but for one unit each (a plan, two
  policies, a permission, a judgment). Reasons and trade-offs stay prose.
- Of the 27 rules of the fixtures, 23 (85%) can be compared with a value today's index holds, and
  every one that an adopted decision or a requirement states holds. ADR 0057 ties 3 of the 20 of
  infrastructure, one of them as a conflict a condition (`environment: prod`) resolves.
- Of the 200 rules of this repository, 50 (25%) can be compared; 112 (56%) describe what the
  program does, which a test shows and the index cannot.
- Checking the 73 comparable rules found 6 sentences of accepted records that no longer hold.
  Comparing rules with each other found 9 pairs that cannot both hold: 1 settled by
  `superseded_by`, 1 a proposal, 7 left to prose or to nothing, because ADR 0186 can say only
  that a whole record replaced another.

So rules are worth having where the value lies in configuration or code, and to hold records to
each other. They are not worth extending to behaviour.

## Decision

1. **A decision record may carry `rules:` in its front matter**, a list of maps, each rule with
   the words of the Decision section it rests on. In the variable-files fixture, ADR 0010 and ADR 0028 they
   would read:

   ```yaml
   rules:
     - id: prod-backups
       quote: Set the backup retention period of the production database to 35 days.
       subject: aws_db_instance.ledger
       attribute: backup_retention_period
       op: '='
       value: 35
       unit: days
       when: { environment: prod }
   ---
   rules:
     - id: core-imports
       quote: the three above; no file, network, clock
       subject: internal/core
       attribute: imports
       op: in
       value: [internal/jstext, internal/jsonx, internal/schema]
   ---
   rules:
     - id: index-size
       quote: A load refuses an index over 256 MiB
       replaces: adr-0003/index-size
       subject: index file
       attribute: largest size a load reads
       op: '<='
       value: 256
       unit: MiB
   ```

   The keys are `id`, `quote` (words of the Decision section, which the reader finds and cites
   by their lines, so that the rule does not move when the front matter grows), `subject`,
   `attribute`, `op` (`=`, `!=`, `<`, `<=`, `>`, `>=`, `in`, `not-in`, `contains`, `must`,
   `must-not`), `value` (a number, a boolean, a word or a list of them), `unit`, `when` (a map of
   conditions; `environment` is the one that is compared, as ADR 0060 reads environments) and
   `replaces` (`<record>/<rule id>`). The reader of ADR 0186 learns a list of maps whose values
   are scalars, lists and one level of map, and nothing more. What it cannot read is as if it
   were not written, as in ADR 0186.

2. **The record stays the source of truth**, and its prose the explanation. A rule is written by
   the author of the record and reviewed in the same pull request, beside the words it quotes;
   no rule is derived from the prose, by a model or otherwise. A rule whose quote is not in the
   Decision section, once, is not read. The value is not required to stand in the quoted lines
   as the rule writes it: of the 73 rules measured that can be compared, 25 would fail such a
   check (a boolean said as "deletion protection is on", "seven" for 7, "1,000" for 1000), so the
   reviewer, not a match of text, holds a rule to the words it quotes.

3. **A rule is a claim.** `claim:<record>/rule/<id>`, about the subject and the record, with the
   status of the record's standing (`confirmed_decision` for an adopted record, `proposal`
   otherwise) and the lines it quotes as its evidence. The subject is an entity of the
   index, named by its ID or by the name a setting is named by (ADR 0057, decision 1); a subject
   nothing in the index is gives an `unknown` claim that names it.

4. **A linker compares, and calls no model.** For a rule whose subject is a setting, a constant or
   a set of edges (`code:imports`, `depends_on`), it compares the value the index states (of the
   environment `when` names, where one is named) with the rule:
   - it holds: the setting is `decided_by` the record, `confirmed_decision`, citing the lines the
     rule quotes and the line of the value;
   - it does not hold: a claim of the status `conflict` citing both lines, and a `contradicts`
     edge from the record to the subject, as ADR 0057 writes one. Neither side is called right;
   - the index holds no value to compare: an `unknown` claim that says the rule was not checked
     and why;
   - it is replaced (decision 5): it is not compared with the index at all. A claim says it is
     `replaced` and by what, citing its lines and those of what replaced it; it is no conflict,
     and `atlas rules --check` does not fail on it. A value that moved on is expected not to
     agree with a rule that was replaced.

   It works from the claims the extractors wrote, as `decision-relations` does (ADR 0186,
   decision 3), so an update writes what a full rebuild writes.

5. **Rules are held to each other.** Two rules of records that are not replaced, with the same
   subject, attribute and condition, that cannot both hold give a `conflict` claim citing both.
   A rule that another `replaces`, and every rule of a record another supersedes (ADR 0186), is
   replaced: it is compared neither with other rules nor with the index (decision 4). A
   `replaces` counts whatever the standing of the record that says it, as `supersedes` does
   (ADR 0186), unless that record is itself superseded. A proposal is compared with no other
   rule: it is what it asks (ADR 0066).

6. **Behaviour is not written as rules.** What a program does is held by its tests. A rule whose
   value would be a sentence is not written.

## Alternatives

- **A file of rules beside the records.** Two places for one decision, reviewed apart; the record
  would stop being the source of truth (ADR 0186).
- **Rules read from the prose by a model.** Generated text is never evidence. A model may later
  propose a rule as a `proposal`, never confirm one.
- **A policy language and a solver** (as checks by automated reasoning use). Every conflict
  measured was found by comparing two rules; nothing needed a quantifier or a solver, and a
  dependency outside the standard library needs its own record (ADR 0010).

## Consequences

- An author names the subject of every rule. In the measurement every comparable rule needed a
  person to say which entity it is about, and the comparison itself was mechanical. That is the
  price of the 17 rules of infrastructure of the fixtures that ADR 0057 does not tie.
- 29 rules of this repository need a value no extractor states. 20 of them would be compared with
  four small extractions (string constants of Go, constants of TypeScript and CSS, imports of the
  standard library, `private` of a manifest); each is a change of its own, not decided here.
- The sentences of the new claims are said in Japanese by `JAPANESE_PATTERNS` and
  `internal/terms/sentences.go` (ADR 0037, ADR 0106).

## Not decided here

- Whether requirements documents carry rules too (2 of the 36 documents were requirements, with 7
  rules; 3 of them can be compared today).
- Which more of this repository's own records get rules. A few were given rules as examples
  (ADR 0003, 0010, 0028, 0048); three of them do not hold, and whether the sentences they quote
  are corrected is for the owner to rule on.
- Whether a rule may name the test that holds a behaviour (`heldBy`), so that a record of behaviour
  can say what checks it. ADR 0194 proposes to name tests beside the rules, not in them.

## Implementation

- `internal/domaindocs/rules.go` reads `rules:` and writes `claim:<record>/rule/<id>`; a statement
  of the form ``Rule `id`: `attribute` of `subject` `op` `value` `unit`, when `k` is `v`; it
replaces `ref`.`` is read back by the linker, so the linker needs nothing but claims. A rule
  that cannot be read (a key that is not known, a missing key, an operator that is not known, a
  quote that is not in the Decision section once) does not stop the run: it is the `unknown`
  claim `claim:<record>/rule-unread/<line>`, which names the line of the front matter and why.
  The reader of ADR 0186 reads up to 200 lines of front matter, up from 60.
- `internal/domaindocs/ruleslinker.go` (`decision-rules`) runs after `decision-relations` and
  writes one claim per rule, `…/rule/<id>/holds`, `…/conflict`, `…/differs`, `…/unchecked` or
  `…/replaced`. A
  rule of an adopted record that holds is `confirmed_decision` with `decided_by` from the subject;
  one of a proposal that holds is `confirmed_fact`; a proposal whose value is not the index's is
  `differs`, of the proposal's standing, with no edge (ADR 0066). Two rules that cannot both hold
  give `…/rule/<id>/against/<record>/<id>`; a `replaces` that names no rule gives
  `…/replaces-nothing`. A replaced rule is `…/replaced`, `confirmed_fact`, citing its lines and the
  lines of the rule or the `supersedes` that replaced it; it gets no edge. An edge that another
  linker already wrote (ADR 0057) is not written twice.
- The subject is an entity ID or a name; when several entities share the name, the one under the
  directory of the record is taken, and a choice that is still not one is `unchecked`. A setting
  is the configuration of the subject named by the attribute; `value` compares the subject's own
  value. A value given by a variable is followed to the file of values of the environment `when`
  names (ADR 0060), and to the default where that file sets nothing. Units of bytes (B, KiB, MiB,
  GiB) are converted for `value` only. `imports`, `depends_on` and the other relationships compare
  the set of their targets, outside the subject, with `in`, `not-in`, `contains`, `=`, `must` and
  `must-not`.
- `atlas rules` prints what became of each rule (`--json`, `--lang ja`; `--check` ends with 1 on a
  rule that does not hold or two that cannot both hold, never on one that is replaced), and the tool `rules` of `atlas mcp`
  returns the same. The fixtures of variable files, AWS Terraform and CloudFormation carry ten
  rules, held to `ground-truth/rules.json` by `internal/integration/rules_fixture_test.go`.
- Requirements documents are not read for rules (above). ADR 0057 still ties a record to a
  setting by its words, whatever the environment; where it and a rule disagree both claims stand.
