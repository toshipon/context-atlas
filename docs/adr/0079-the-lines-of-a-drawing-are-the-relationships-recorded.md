---
id: adr-0079
date: 2026-11-29
---

# ADR 0079: The lines of a drawing are the relationships recorded, and no sentence says a path they do not

- Status: proposed. The owner asked for it (X2 of the interviews of 2026-11-29) and has not
  reviewed this record. No core principle of `docs/architecture.md` changes: the lines drawn are
  relationships the index already holds, and the check added drops sentences, it writes none.
- Date: 2026-11-29
- Builds on: ADR 0027 (components and flows), ADR 0034 (what a reader is shown is checked),
  ADR 0039 (the wiki), ADR 0045 (C4 drawings), ADR 0046 and 0049 (the maze), ADR 0077 (a system
  of few parts is drawn by resource).

## Context

On 2026-11-29 five personas used the explorer and the command line on the synthetic AWS fixture
(`examples/synthetic-aws-project`), on the index `atlas init` and `atlas index` build from its
files (`main` at `845d6dd`).

- The drawing of the system on the Overview and on the page of the architecture shows
  `aws_ecs_service.api`, `aws_db_instance.orders` and `aws_security_group.db` side by side, with
  no line. The index records that the instance depends on the security group (`depends_on`, from
  `vpc_security_group_ids`) and that the group is attached to the instance (`aws:attached_to`).
  The drawing by resource took its lines from what a resource uses through its settings, and
  left out every line to what supports the rest (a security group, an identity, a network), so
  the one relationship of the project was not drawn. `atlas export --format wiki` writes the
  same drawing in Mermaid: subgraphs and no arrow. "Which one is connected to which, I can only
  find by reading the Terraform."
- The line of the drawing of the components (the page of an environment, and
  `atlas export --format drawio --level components`) says `×1`, not what the relationships are.
- The Overview says "利用者の要求は … aws_ecs_service.api に届き". That sentence was made of the
  layers of the drawing, not of its lines: nothing records that a request reaches the service, or
  that the service uses the database. A model asked to explain the architecture can write the
  same kind of path: the check of its sentences finds each name it writes in some line it cites,
  and the two ends of a path in two different blocks pass.

## Decisions

1. **A drawing by resource draws every relationship recorded between two of its resources**,
   those that support the rest included: `depends_on`, `references` and the relationships of a
   vocabulary (`aws:attached_to`, `azure:runs_in`, ...); `part_of` is what a box is, not a line.
   The arrow says which relationships it stands for (`relations`, their types, in the order of
   their IDs); one line goes for each pair of boxes, with both heads when the relationships go
   both ways (ADR 0045). The words on it are the types, in the words of the page ("depends on /
   attached to", 「依存 / 割り当て」). A drawing by part is drawn as before: lines between the
   parts that support the rest would cross every other line.
2. **The line of a flow of components says its types**: "depends_on ×1", on the page of an
   environment and in draw.io, as the drawing by resource of draw.io already did.
3. **The prose of a drawing by resource says only its lines.** In place of the sentence of the
   route, which was made of the layers ("requests reach the apps, which use the stores"), the
   Overview and the page of the architecture say which boxes a relationship joins, with its words,
   and which boxes no relationship joins to another. A drawing a document draws keeps the sentence
   of its route: the document drew that route.
4. **A sentence that says a path rests on lines that name both ends.** A sentence a model writes
   that says one thing reaches, calls, sends to, uses, goes through or connects to another
   (in English or in Japanese), naming two or more names in backticks, is kept only when one of
   its citations holds all of them in the lines it cites. Excerpts are blocks of evidence, so two
   blocks that each name one end do not make a path. The rules of the prompt say the same:
   a path is written only where the `facts` list an arrow between the two, or one cited line says
   it. The version of the prompt changes, so that every explanation is asked again.

## Measured

On the index built from the AWS fixture's files, before and after (driven with the binary and
Chromium, as `verify-context-atlas` does):

| What was observed                                 | Before                                      | After                                                                                            |
| ------------------------------------------------- | ------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| Drawing of the system (Overview, architecture)    | three boxes, no line                        | `aws_db_instance.orders` ⇄ `aws_security_group.db`, "depends on / attached to"; ECS stands alone |
| `atlas export --format wiki`, Mermaid             | subgraphs only                              | `b2 <-->                                                                                         | "depends on / attached to" | b3` |
| `atlas export --format drawio --level components` | lines `×1`                                  | `depends_on ×1`, `aws:attached_to ×1`                                                            |
| Overview, "How it is built"                       | 利用者の要求は … aws_ecs_service.api に届き | which boxes a relationship joins; `aws_ecs_service.api` joined to no other box                   |

## Left

- A drawing by part worked out from the records keeps the sentence of the route made of its
  layers; whether it should say only its lines too is for the owner.

- A drawing by part still leaves out the lines to the parts that support the rest; the page of an
  environment lists them.
- The check of a path reads names in backticks; a path written with no name in backticks is not
  recognised as a path.
