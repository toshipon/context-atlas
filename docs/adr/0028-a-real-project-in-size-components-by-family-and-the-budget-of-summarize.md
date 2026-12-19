---
id: adr-0028
date: 2026-11-28
rules:
  - id: index-size
    quote: A load refuses an index over 256 MiB
    replaces: adr-0003/index-size
    subject: MaxIndexBytes
    attribute: value
    op: '<='
    value: 256
    unit: MiB
---

# ADR 0028: A real project in size: the index on disk, components by family, and what summarize sends

- Status: proposed. Implemented; the owner has not reviewed it. It changes how the index is
  written (decision 1, which replaces a line of ADR 0003) and the rule of components of ADR
  0027 (decision 2).
- Date: 2026-11-28
- Builds on: ADR 0003 (one canonical file), ADR 0005 (security boundaries), ADR 0010 (the
  recorded outputs), ADR 0027 (sections, components, explanations).

## Context

The owner ran `atlas summarize --dry-run` on their real project: Terraform for Azure in several
environments and a repository of Japanese documents, about 24,000 entities, 27,000 pieces of
evidence, 33,000 relationships and 8,800 sections. Three things went wrong.

1. **The index was refused.** It was 68 MB, and a load refuses a file over 64 MiB, so
   `summarize` stopped, and every other command that reads the index would have.
2. **Components were module instances.** More than 40 of them: `action_group_critical` and
   `action_group_dev_team_warning`, `route_table_containers` and `route_table_logic_app`,
   `storage_account`, `storage_account_admin_spa` and `storage_account_flowlogs`, `cost_budget`
   and `cost_management_budget`, `network` and `networking`. The interviews of ADR 0027 asked for
   at most 30 boxes on the first diagram.
3. **The plan ran out of tokens.** The explanation of the environments and three components
   were left out for `max_tokens`, while each prompt of a component carried about 10,000
   tokens, most of it the same `main.tf` of a module shown again for every instance of it.

No work project may be read here. Each part was measured on synthetic projects of the same
shape, written for it.

## Decisions

### 1. The index is written one record to a line, and a load reads up to 256 MiB

**One record to a line.** The canonical form of ADR 0003 stays canonical: collections sorted by
ID, keys sorted, a newline at the end, and equal records give equal bytes. What changes is the
indent: each record of a collection is written on one line, without spaces, and the collections
are the members of the outer object, two spaces in.

```
{
  "claims": [
    {"assertedBy":{"id":"terraform","kind":"extractor"},"confidence":1,...},
    {"assertedBy":...}
  ],
  ...
  "schemaVersion": 1,
  "sources": [
    {"adapter":"filesystem",...}
  ]
}
```

Most of an index of real size was the indent of its records. A record on a line of its own is
still a line of a diff and still found with `grep`. An index written in the indented form by an
earlier version is read as before: it is the same JSON, and the next save writes the new form.
An update still has to write what a full rebuild writes, to the byte.

**The limit.** A load refuses an index over 256 MiB, unread (it was 64 MiB). The limit stays,
for the reason of ADR 0005: the index lies in a directory of the project, and a file planted
or run away there must not make a command take the memory of the machine. A load reads the
whole file and parses it, which takes about eight times its size: a search on an index of
53 MB took 426 to 453 MB. 256 MiB is about 2 GB at most, and five times the index of the
project measured below. The limit is a constant, not an option: nothing that exists yet needs another
value, and one more option of the configuration would be one more thing a planted file could
set.

The recorded outputs of the command line (ADR 0010) changed where they hold the index: the
SHA-256 of the index after 40 steps, the 7 indexes the scenarios end with, the 3 indexes of the
fixtures' ground truth (the same records, written again), two steps of `errors.json` that put
back an index the run wrote before (now in the new form, as the run writes it), the digests of
the 250 generated projects and the two hashes of this repository's index. No other output
changed. The records of the large project below are the same, read with JSON, before and after.

| The large synthetic project                                                         | Before                | After        |
| ----------------------------------------------------------------------------------- | --------------------- | ------------ |
| scale 12: 21,196 entities, 31,367 relationships                                     | 53,473,242 B          | 41,516,795 B |
| scale 12 and 9,000 sections: 30,699 entities, 40,411 relationships, 31,226 evidence | 68,605,698 B, refused | 53,004,270 B |

The second row is as large as the owner's index and has more of every kind of record. It is
written by `go run ./internal/tools/largeproject -out <dir> -scale 12 -sections 9000`.

### 2. A component is the calls that are one thing, of one family

This replaces the second rule of ADR 0027, decision 2 ("a component is the resources of one
module instance"). An **instance** is still the resources of one module call, followed into the
module, or of one stack, and an instance of more than 15 resources is still split by family.
What changes is that a component may be made of several instances:

- Across the project, the instances of one family are one component when they **call the same
  module** (`route_table_containers` and `route_table_logic_app` both call
  `modules/route_table`), or when **their names say they are the same thing**: every word of one
  name is a word of the other (`cost_budget` and `cost_management_budget`, `key_vault` and
  `key_vault_secret_app`), or the two begin with the same two words (`action_group_critical`
  and `action_group_dev_team_warning`). A word is what lies between underscores, hyphens and
  dots, in lower case and without the ending of a plural or of `-ing`, so `network` and
  `networking` are one.
- The component is named for what its instances share: the start of their names, cut where a
  word ends, when it is two words or more or one of the names (`action_group`,
  `storage_account`); else the name whose words are words of all the others (`cost_budget`,
  `network`); else the start they share; else the module they all call; else the first name.
  The name is the same in every environment, because the instances are grouped across the
  project, so `storage_account` of `dev` (two calls) and of `prod` (three) are one component in
  two environments.
- Two instances of different families are never one component, and two that share one word are
  not (`cost_budget` and `cost_anomaly_alert`, `container_app_api` and `container_registry`).
- **Membership stays traceable.** A component lists the calls and stacks it was made of
  (`instances` in the data document, with the entity of each), and its page in the explorer
  lists them, each leading to the lines of its call, then its resources, as before. The grouping
  is still a rule and the page says so.

The families gain `cost`, for budgets and alerts of spending (`azurerm_consumption_budget_`,
`azurerm_cost_`, `aws_budgets_`, `aws_ce_`, which were `management` or `other`), and a Logic App
is `compute`. The first diagram is still drawn by component when an environment has at most 30
of them and by family beyond that; a family opens into its components, a component into its
calls and resources.

On the module-instances fixture (`docs/measurements/module-instances.md`), 108 calls in three
environments, against a truth written by hand before the rule:

| What                                  | Before           | After             |
| ------------------------------------- | ---------------- | ----------------- |
| Components of `dev`, `stg`, `prod`    | 26, 40, 45       | 21, 26, 28        |
| Boxes of the first diagram            | 26, 12, 12       | 21, 26, 28        |
| Pairs of calls in one box (precision) | none found       | 41 of 41 (1.0)    |
| Pairs of calls in one box (recall)    | 0 of 41          | 41 of 41 (1.0)    |
| Calls in the right family, right key  | 100, 45 (of 108) | 108, 108 (of 108) |

The multi-cloud fixture keeps its 131 of 131 pairs of a component and a resource and its 54
flows; the large synthetic project writes the same draw.io file (82 vertices, 81 edges).

### 3. What summarize sends: the whole first, a share for each component, a module once

- **The order.** The plan asks for the explanations of the project, the architecture, the
  environments and the pointers first, and then the components, the largest first
  (`agent.AskOrder`). The budget of tokens is spent in that order, so a run short of it leaves
  out the smallest components and never the environments. The explanations file keeps its own
  order.
- **A share for each component.** A component's prompt is held to the smaller of 6,000
  estimated tokens and an equal share of what is left of the budget for the components still to
  plan; what it wants least (the last of its excerpts: sections, then the last resources) is
  left out of it first, and it keeps at least one excerpt. A run of 40 components therefore
  spends at most 240,000 tokens on them, and the default budget of 400,000 leaves room for the
  four explanations of the whole at their largest (24 excerpts of 40 lines each). The default
  did not change; it now fits a project of the owner's size, where 40 prompts of about 10,000
  tokens, as the owner's run planned them, did not.
- **A module once.** The calls of one module are one component (decision 2), so its lines are in
  one prompt. Beyond that, a piece of evidence shown in full in one component's prompt is shown
  in a later one by its first line only, and an excerpt whose lines lie within another of the
  same prompt is not shown. The facts of a component list only the components it uses or is
  used by, and its calls; what the whole environment holds is told to the architecture.
- `ExplanationPromptVersion` is 2: what was cached under the prompt of ADR 0027 is asked again.

| What, by `atlas summarize --provider fake --dry-run`          | Before                      | After       |
| ------------------------------------------------------------- | --------------------------- | ----------- |
| Module-instances fixture: estimated tokens                    | 116,739                     | 47,629      |
| Module-instances fixture: excerpts repeated across prompts    | 22                          | 0           |
| Large project with 9,000 sections: estimated tokens           | 57,219                      | 51,745      |
| Large project, `--max-tokens 30000`: left out                 | 11, environments among them | 0           |
| A module of 20 declarations of 40 lines: its component prompt | 15,840                      | under 6,000 |

The large synthetic project does not reproduce the owner's 10,000 tokens a component: its
modules declare fewer and shorter resources. The test of the last row
(`internal/cli/cli_summarize_test.go`) builds such a module and holds its prompt to its share.

## Open to revisit

1. **The rule of names is lexical.** Two calls whose names share their first two words are one
   component even when a reader would keep them apart (`app_service_api` and
   `app_service_admin` would be one). The fixture was written by the rule's author; a project
   that names its calls by business (`orders_app`, `billing_app`) is grouped only by the module
   they call.
2. **The limit of 256 MiB is a constant.** An index four times the owner's is read; one larger
   needs a format that is read in parts (ADR 0003, "per-collection files or SQLite").
3. **The share of a component is an estimate.** A token is four UTF-16 code units, which counts
   Japanese text as fewer tokens than a model does.
4. **The owner has not run it.** Nothing here was measured on the owner's project; the numbers
   are of synthetic projects of the same shape.

## What other work has to know

- `core.SerializeIndex` writes one record to a line. A test that looks for text in an index
  looks for `"id":"..."`, without a space.
- A component of the data document has `instances` (`name`, `id`) in place of `instance` and
  `instanceId` (`docs/explorer-contract.md`). `components.Component.Instances` likewise.
- The families have `cost`, between `management` and `other`.
- `agent.PlanExplanations` returns its tasks in `agent.AskOrder`, components largest first.
