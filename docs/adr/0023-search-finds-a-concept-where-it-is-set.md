---
id: adr-0023
date: 2026-11-27
---

# ADR 0023: Search finds a concept where it is set, and says why

- Status: proposed. It is implemented; the owner has not reviewed it. "Open to revisit" lists
  what most needs a ruling.
- Date: 2026-11-27
- Builds on: ADR 0010 (recorded outputs), ADR 0015 (search over text written without spaces),
  ADR 0022 (the explorer on a large project).

## Context

On a real Terraform project the owner searched for concepts and missed. "disable Overseer" did
not find the answer, which was a switch (`count = var.enable_… ? 1 : 0`) and the comments next
to it. Three things stood in the way:

1. A switch is named for what it turns on, and asked about by what turning it off is called:
   "disable" shares no word with `enable_overseer`.
2. What a resource is for is often said only by its properties: a role assignment grants
   "Key Vault Secrets User" in its `role_definition_name`, and the resource itself says
   nothing of secrets.
3. A reader could not see why a result came up, so a wrong one could not be told from a right
   one at a glance.

The change was measured before it was made, on queries written before search was measured
with them: the 21 queries of the large synthetic project (`internal/largeproject`), and the 20
written by hand for each of the AWS Terraform, the CloudFormation and the Azure fixtures. No
query was edited.

No core principle changes. Search still reads no source and uses no model.

## Decisions

### 1. Words that answer each other

A short list of groups, spelled out in `internal/query/search.go` and again in
`packages/explorer/src/search.ts`: enable, disable, 有効, 無効; enabled, disabled; allow, deny,
許可, 拒否; prod, production, 本番; stg, staging; dev, development, 開発. A word of a group
answers every other at 0.6: below the same word (1) and a word it begins (0.7), above a stem
(0.5). The list is of words, not of a domain: switches and environments are how any project
written by people names what it turns on and where.

### 2. What the parts of an entity say

The claims about the parts of an entity (what is `part_of` it, one level: the properties of a
resource, the arguments of a module call) answer the words of a query for the entity too, with
a weight of 0.5, below the claims about the entity itself (1.5). They do not count towards how
rare a word is: a word of a property is already counted for the property. A weight of 1 was
tried first: it put one more query of the AWS Terraform fixture first (14 rather than 13), and
made one context of the Azure fixture leave out a file it needs (a resource found by its
properties is a larger seed than the property, and fills the context sooner). It was lowered
to 0.5, where no measure of any fixture is worse than before.

### 3. Each hit says why

A hit carries `why`: for each word of the query that was found, the field it was found in
best, the word of the index that answered it, and how (`same`, `prefix`, `related`, `stem`). It
also carries `partClaimIds`, the claims of its parts that matched. `atlas search --json`, the
`search` tool of `atlas mcp` and the explorer show them; the explorer says, for example,
"disable" in name as "enable" (a word that answers it).

## What was measured

| Query set                                   | Before (hit@5 / hit@1) | After   |
| ------------------------------------------- | ---------------------- | ------- |
| AWS Terraform fixture, 20                   | 19 / 13                | 20 / 13 |
| CloudFormation fixture, 20                  | 19 / 13                | 20 / 14 |
| Azure fixture, 20                           | 20 / 16                | 20 / 16 |
| Large project, 21, as ranked                | 17 / 9                 | 17 / 9  |
| Large project, 21, as the explorer shows it | 18 / 9                 | 18 / 9  |

"As the explorer shows it" counts the same declaration in several environments once (ADR 0022,
section 5): that alone found one more query of the large project. Of the four queries of the
large project missed, two name one answer where several answer as well (any of twelve role
assignments that read the vault; the replicas of the module as well as the variables that set
them), and one shares no word with its answer. What the change did there was to raise the
switches: "disable Overseer" now finds `enable_overseer` by both of its words, with a score of
25.5 where it was 8.2.

The contexts of the evaluation harness grew: 8949 estimated tokens on average where they were
7792, 10 of 10 questions with every piece of evidence as before. A resource found by its
properties brings more of the graph with it.

Recorded outputs (ADR 0010): 229 of the 1,819 invocations of the command line print something
else: 126 searches (the two new fields and the ranking), 38 contexts (the scores of their
seeds), and 65 explorer files (the page changed with ADR 0022 and this). They were recorded
again with `-accept`.

## Open to revisit

- The list of words is short on purpose. A word added to it changes every search; it needs a
  query that fails without it.
- A question that shares no word with its answer ("turn off Defender plans" for a switch
  named `enable_soc_tooling`) is still missed. The page of what it finds (the module that the
  switch turns on) shows the switch and the comment; a search through what refers to an entity
  would find it directly, and is not done.
