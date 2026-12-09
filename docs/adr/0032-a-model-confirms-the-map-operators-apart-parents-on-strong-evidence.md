---
id: adr-0032
date: 2026-11-28
---

# ADR 0032: A model confirms every candidate of the map, operators apart, parents on strong evidence

- Status: proposed. Implemented; the owner has not reviewed it. No core principle changes. It
  changes the rules of ADR 0031 (a word of the name decided alone; a mechanism took the feature its
  headings mentioned most) and asks a model about every candidate of the map, not only about what
  the rules could not decide.
- Date: 2026-11-28
- Builds on: ADR 0031 (what the documents of a feature are), ADR 0030 (the Overview), ADR 0029
  (features, the summary of the project), ADR 0027 (explanations and their check).

## Context

The coordinator rebuilt the explorer on the owner's project and checked the map one feature at a
time. Of the 24 features of users it showed, several were not: a principle of how modules are
written, kept in the documents of the infrastructure repository; a database; a rule of how long
personal data is kept; a reconciliation of a payment provider's records with the database; a rule
against re-registering after leaving with unpaid fees; an alert to the operators. A feature at
the centre of the service was taken for a mechanism by the word フロー alone, and mechanisms
(an integration, a deployment procedure) were put under the admin screen because their headings
mentioned it. A batch that belongs to a feature had no parent.

The owner's names were not copied: the big-picture fixture gains nine documents of the same
shapes with made-up names, and `ground-truth/features.json` says by hand what each is and which
feature each mechanism is part of.

## Decisions

1. **A word of the name does not decide alone.** When a row of the table matches the name and
   the headings say a user reaches the feature (an entry point, a heading of users, use cases,
   user stories, operations or screens), the kind is not decided and the model is asked, with a
   claim of `unknown` that names the word. A row can say it decides even then (`EvenWhenReached`):
   the features of operators, and every row a configuration adds. The name is read before the
   category. Words were added for data stores, retention, restrictions, reconciliation and
   deployment; `対応` was dropped (a support desk is a feature).
2. **Features of operators** (`features:operator_feature`): by the category or a word of the
   name (管理画面, 運営画面, 運用担当, オペレーター, 検知, admin, console, operator). The Overview
   shows them under a heading of their own after the features of users.
3. **A document of a repository of infrastructure** (a directory named, as a word, infra,
   infrastructure, terraform, iac or platform) is technical, whatever its name says.
4. **A longer name joins a shorter one only when it runs on from it** without a separator
   (`為替取込バッチ`, `Pyバックエンド`); `運営画面_クライアント技術` is about a part of 運営画面, not
   運営画面 (a rule of ADR 0030, which the new fixture showed too loose).
5. **A parent only on strong evidence:** a stem the two names share; a heading of the mechanism
   that names a feature and says the part is for it (`への反映`, `のため`, `向け`, `用`...); or the
   feature listing the mechanism under its features or use cases. A heading that merely mentions a
   feature (`運営画面での確認`) is not evidence. Without one the mechanism has no parent, a claim
   says so, and the Overview lists it under "how features work inside".
6. **The model confirms every candidate of the map.** Each feature of users or of operators, and
   each the rules could not decide, is asked whether its documents are of a feature the users of
   the service use directly, of operators, a mechanism, a rule, a procedure or technical, with a
   reason that cites the excerpts of its overview, users and lists. The verdict is kept only with a
   reason that passed the check, never in the index (ADR 0031). A card says whether it was
   confirmed, not yet asked, or undecided; what a model did not confirm is folded with its reason.
   A judgment is asked again when its question changes (`judgeVersion`), and no other
   explanation is.
7. **The summary of the project** takes only the titles of the documents of mechanisms, rules and
   procedures, and a tier of what is out of scope (`対象外`, out of scope) before the users, so that
   what the service does not do is not lost among many sections of users. The test of the plan
   now runs with features on, as the owner does.

## Measured

On the big-picture fixture (37 sets of documents; 10 features of users, 4 of operators):

| Measure                                         | 88cc44d       | Now                         |
| ----------------------------------------------- | ------------- | --------------------------- |
| Kinds right                                     | 25 of 37      | 36 of 37                    |
| Cards among features of users, of them right    | 19, 10 (0.53) | 11, 10 (0.91); fake: 10, 10 |
| Parents shown, right                            | 3, 1          | 1, 1 (1 missing)            |
| Browser: non-features among users' cards (fake) | 7 of 17, FAIL | 0 of 10, pass               |
| Browser: wrong parents                          | 2             | 0                           |
| Summary of the project: facts held              | –             | 14 of 14 (13 without 7)     |

The one kind missed and the one parent missing are both 損益計算: nothing in its name or
headings says what it is; a model takes it for a mechanism, and the parent of a mechanism a model
judged is not looked for. With the fake the verdicts agree with the truth on this fixture because
the fake answers by words of the overview, written for it: that measures the path, not a model.

## What other work has to know

- `domainfeatures.KindRow` has `EvenWhenReached` and `InCategory`; `Rules` has
  `InfrastructureFolders` and `ForAFeature`; `KindOperator`, `OperatorType`; `Judged(graph, id)`
  and `Aside(graph, index)`. `featureRules` adds `operatorNames`; a configured row decides even
  when the headings say a user reaches the feature.
- `agent.FeatureTypes` has `Operator` and `Aside`; `VerdictKinds` has `operator`; the data
  document's `verdict` may be `operator`.

## Open to revisit

1. **The parent of a mechanism a model judged** is not looked for.
2. **Every candidate is a request.** On a project of a hundred features that is a hundred
   judgments, inside the budget of `atlas summarize` (ADR 0028); none is asked again until its
   documents or its question change.
3. **Words of operators** read the category and the name; a feature of operators named otherwise
   is a candidate of users until a model says otherwise.
4. **The fake is written for the fixture.** Only a real model on a real project says whether the
   question is asked well; `integrations/summarize/check-big-picture.sh` and
   `pnpm overview:check` are the way to look.
