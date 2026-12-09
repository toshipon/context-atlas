---
id: adr-0119
date: 2026-11-30
---

# ADR 0119: A rule that lets something in is drawn the way the traffic goes

- Status: proposed. The owner asked for this (Z3 of the interviews of 2026-11-30) and has not
  reviewed this record. It changes decision 1 of ADR 0091 for one kind of relationship: the way of
  a line. No core principle of `docs/architecture.md` changes: the line rests on the same record,
  is drawn and said as an inference, and no port is said that a record does not hold.
- Date: 2026-11-30
- Builds on: ADR 0079 (the lines of a drawing are the relationships recorded), ADR 0091 (one way
  lines; a line read from the name of a variable).

## Context

On 2026-11-30 (`main` at `a050975`) the drawing of the synthetic AWS fixture (A) drew `許可` from
`aws_security_group.db` to `aws_ecs_service.api`, its head at the API, and the page of the
architecture said "api は aws_security_group.db から受けます". `main.tf` says the opposite: the
group of the database lets the API in on 5432 (`ingress { from_port = 5432 … security_groups =
[var.api_security_group_id] }`). The record `aws:allows` goes from the rule to what it lets in,
as the vocabulary writes every rule from its owner; ADR 0091 draws a line the way of its first
record, so the arrow pointed against the traffic. The line was dashed, but nothing on it said it
was an inference, and a reader took it for a fact.

## Decision

1. A relationship whose type is `allows` (in any vocabulary: `aws:allows`, or a type of another
   provider of that name) is drawn from what it lets in to what lets it in: the way the traffic
   goes. The wiki's plan (`internal/wiki`, and so the explorer and the Mermaid of the wiki) and the
   draw.io file (`internal/drawio`) do this; the record itself does not change.
2. A line whose relationships are all inferences says so in its words, not only by its dash:
   `許可（推測）`, `allows (inference)`, in Mermaid, in the explorer and in draw.io.
3. The explorer says such a line as what may connect to what, on which ports: "api は
   aws_db_instance.orders に 5432 で接続できます（aws_security_group.db の規則から。推測です）". The
   ports are the values of the settings of the rule whose name ends in `port` (`ingress.from_port`,
   `ingress.to_port`; `destination_port_range` of Azure), as their claims state them; none is said
   when the rule holds none. What it connects to is what the rule is attached to (`attached_to`),
   else the rule itself. The plan carries the ports on the arrow (`ports`, `docs/explorer-contract.md`).

## Consequences

- An index, and every recorded output of the command line, stays as it was; the data documents of
  the explorer hold the arrow the other way and its ports.
- A rule of egress (`egress.security_groups`) is drawn the same way, which is again the way of the
  traffic only for ingress. No fixture holds one; when one does, its way needs its own rule.
