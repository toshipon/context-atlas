# The multi-cloud fixture

What `internal/integration/multicloud_fixture_test.go` measures on
`examples/synthetic-multicloud-project` (ADR 0027). Deterministic: one run says it all.

## Components and flows

| What                                                         | Expected | Found | Correct |
| ------------------------------------------------------------ | -------- | ----- | ------- |
| Environments (Azure `dev`, `stg`, `prod`; AWS `stg`, `prod`) | 5        | 5     | 5       |
| Pairs of a component and a resource in it                    | 131      | 131   | 131     |
| Flows, as pairs of components                                | 52       | 54    | 52      |

Precision and recall of membership are 1.0 and 1.0; of flows, 0.963 (52 of 54) and 1.0. The
most components in one environment is 8, under the 30 at which an environment is drawn by
family.

The two flows that are not in the truth are `network -> ingest`, in both AWS environments. The
AWS vocabulary records that the security group of `network` is attached to the function of
`ingest` (`aws:attached_to`), from the group to what it is bound to, while the truth counts a
flow from the component whose declaration names the other: the function names the group. Both
are true of the files; the flow is drawn in the direction of the vocabulary.

Membership is exact because each module holds at most 15 resources, so every module call is
one component, named for the call, and the resources declared in an environment itself are
grouped by family. A project with a module of more than 15 resources would have it split by
family, and the truth of such a project would have to say whether a reader expects that.

## Explanations

`TestExplanationsOfTheMultiCloudFixture` runs `atlas summarize --provider fake --lang ja` and
reads every kept citation again from the files, by a reading that shares nothing with
`agent.VerifySentences`: the evidence is in the index, the lines are inside it and on the same
path, and every term the sentence quotes is in them.

| What                                                                       | Measured           |
| -------------------------------------------------------------------------- | ------------------ |
| Explanations planned, asked for and written                                | 15, 15, 15         |
| Sentences proposed by the fake                                             | 120                |
| Kept                                                                       | 90                 |
| Dropped by the check: an excerpt it was not shown; a term not in the lines | 15; 15 (30 of 120) |
| Kept citations that hold when read again from the files                    | 90 of 90           |

With the pages of the wiki (ADR 0039), five explanations more: 20 asked and written, 180
sentences proposed, 134 kept, 134 of 134 citations hold; of the 46 dropped, 20 cite an excerpt
the fake was not shown and 20 quote a term the lines do not hold (planted by the fake), and 6 say
what a document is: 5 planted, and the fake's copy of `この文書は Kumo 受注プラットフォームが何を
するシステムかを定める。` (`docs/spec/01-システム概要.md:3`), which a page of the wiki does not show.
| Bytes of the index before and after `atlas summarize` | the same |

What these numbers say and do not say. The fake writes, for each excerpt it is shown, one
sentence that quotes a term of a line and cites that line, and plants two that must be dropped:
one citing an excerpt it was not shown and one quoting a term the lines do not hold. So the
dropped rate of 25 % is the rate the fake was built to have, and the validity of 100 % says the
check and the stored citations agree with the files; neither says how often a real model's
sentences are dropped, or whether a kept sentence is true. That is measured with the owner on a
real project. The deterministic run is the same bytes twice (`TestExplorerDocumentOfTheMultiCloudFixture`
holds the data document, explanations included, to a golden file).

The draw.io file of the fixture (`TestTheDrawioFileOfTheMultiCloudFixtureDrawsItsComponents`)
draws 31 components in 5 environments and the 54 flows the explorer draws, each as a line for
each type of relationship it holds: 65 lines (ADR 0125).

ADR 0042 asks a model what each layer of the drawing is (a page of the wiki more): 21 asked and
written, 192 sentences proposed, 146 kept, 146 of 146 citations hold; the 46 dropped as before.
ADR 0055 asks for the main decisions: 22 asked and written, 199 proposed, 150 kept. ADR 0099,
amended, sends no line that holds a word that suggests a secret: the role assignment of
`infra/azure/modules/app/main.tf` (lines 108 to 112) names "Key Vault Secrets User" and is not
sent, and the sentence about it in each language goes: 198 proposed, 149 kept, 149 of 149
citations hold.
