# The module-instances fixture

What `internal/integration/module_instances_fixture_test.go` measures on
`examples/synthetic-module-instances-project` (ADR 0028). Deterministic: one run says it all.

The fixture is Terraform for Azure in three environments that call 31 modules 25 (`dev`), 39
(`stg`) and 44 (`prod`) times, 108 calls in all, named as the owner's project names them: a
module called under several suffixes (`action_group_critical`, `action_group_dev_team_warning`,
`action_group_ops_info`), and names near one another for two modules (`network` and
`networking`, `cost_budget` and `cost_management_budget`, `key_vault` and
`key_vault_secret_app`, `frontdoor` and `frontdoor_waf_policy`). `ground-truth/groups.json` says
by hand, from the table of what each module declares, the box a reader draws for each call and
its family. It was written before the rule was implemented.

## Components

A pair is two calls of one environment; it is expected when the truth puts them in one box and
found when the components do.

| What                                     | Before ADR 0028  | After        |
| ---------------------------------------- | ---------------- | ------------ |
| Calls named by a component               | 108 of 108       | 108 of 108   |
| Pairs in one box: expected, found, both  | 41, 0, 0         | 41, 41, 41   |
| Calls in a component of the right family | 100              | 108          |
| Calls under the key the truth gives      | 45               | 108          |
| Components of `dev`, `stg`, `prod`       | 26, 40, 45       | 21, 26, 28   |
| Boxes of the first diagram               | 26, 12, 12       | 21, 26, 28   |
| How `stg` and `prod` are drawn           | by family (> 30) | by component |

Pairwise precision and recall go from undefined and 0 to 1.0 and 1.0. Before, every call was a
component, so `stg` and `prod` had more than 30 and were drawn as 12 families, each opening
into a list of calls; after, every environment is drawn with its components, at most 28. The 8
calls in the wrong family before were the 6 of the budgets and the cost alert (no family named
them; they were `other`) and the 2 of the Logic App (`other` too): the families gain `cost`
(`azurerm_consumption_budget_`, `azurerm_cost_`, `aws_budgets_`, `aws_ce_`) and a Logic App is
`compute`.

Pairs that share only one word stay apart, and the truth wants them apart: `cost_budget` and
`cost_anomaly_alert`, `container_app_api` and `container_registry`, `managed_identity_app` and
`role_assignment_app` (another family). The fixture holds no two calls that the rule would put
together and a reader would not; the rule's author also wrote the truth, so the numbers say the
rule does what it was written for on names of this kind, not that it is right for every project.

## Elsewhere

The other fixtures do not move: the multi-cloud fixture keeps its 131 of 131 pairs of a
component and a resource and its 54 flows (`docs/measurements/multicloud.md`), the Azure fixture
its components, and the large synthetic project at scale 12 draws the same 82 boxes and 81 lines
in its draw.io file, because no module of theirs is called twice under two names.

## What `atlas summarize` would send

`atlas summarize --provider fake --dry-run` on the fixture, which opts in its one source. A
token is estimated as four UTF-16 code units of the prompt, as the plan counts it.

| What                                              | Before ADR 0028 | After   |
| ------------------------------------------------- | --------------- | ------- |
| Explanations planned (components among them)      | 44 (40)         | 32 (28) |
| Estimated tokens of all prompts                   | 116,739         | 47,629  |
| Of the component prompts                          | 108,946         | 41,199  |
| Excerpts of a module shown in full in two prompts | 22              | 0       |
| With `--max-tokens 8000`: the environments        | left out        | asked   |

Before, the 40 largest of 48 components were planned (the most a run plans), one per call, and
each prompt of a call of `action_group`, `storage_account` or `private_endpoint` showed the same
lines of the module's `main.tf`; the facts of each listed every component of the environment.
After, there is one prompt per component, the lines of a module are shown in full once in a run
(by their first line in a later prompt), the facts list only the components it uses or is used
by, and the project, the architecture, the environments and the pointers are planned before the
components, so a run short of tokens leaves out components.

ADR 0039 plans the pages of the wiki after the pointers and before the components: on this fixture
the overview, the architecture, the data, the operations and the page of its one flow, five
prompts of 11,351 tokens; 37 explanations and 62,005 tokens in all, the components unchanged. ADR
0040 tells the architecture each layer with what it receives and sends, and names the flow as a
reader reads it: 62,236 tokens. ADR 0042 asks a model what each layer of the drawing is: one prompt
more, 66,598 tokens and 38 explanations. ADR 0055 tells every prompt to follow the later of two
excerpts that disagree, and the prompt of the layers names those of a drawing of the code: 71,398
tokens, the same 38 explanations (the fixture records no decision,
so the main decisions are not asked for). ADR 0079 tells every prompt that a path between two parts is
written only where the facts or one cited line join them: 73,803 tokens, 47,764 of them in the
components, the same 38 explanations. ADR 0099, amended, sends no line that holds a word that
suggests a secret: the two blocks of `infra/modules/key_vault_secret/main.tf`, the call of it in
`infra/env/dev/main.tf` (lines 111 to 117) and the role assignment that names "Key Vault Secrets
User" (lines 126 to 132) are not sent: 72,964 tokens, 46,925 of them in the components (710 fewer
for `key_vault`, 129 for `role_assignment`), the same 38 explanations. Topic coverage for wiki and
component prompts (`facts.topics`, traces, disputes, and the longer focus text) raises the plan to
79,817 tokens, 52,120 of them in the components, still 38 explanations: each component lists its
topics, and wiki pages carry topic and standing facts without raising sentence caps. ADR 0099,
decision 9, takes a word that is a part of a name of code, on a line that gives no value, for no
reason to withhold the text: the call of `key_vault_secret` in `infra/env/dev/main.tf`, whose lines
name the module and pass `var.api_key_reference`, is sent: 79,945 tokens, 52,248 of them in the
components, the same 38 explanations. The ninth interviews tell every prompt that the family of a component
and the kind of a part are words of atlas, to be said in the language written in: one rule of about
57 tokens in each of the 38 prompts, 82,111 tokens, 53,844 of them in the components (28 prompts),
the same 38 explanations.
