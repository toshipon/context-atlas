---
id: adr-0074
date: 2026-11-29
---

# ADR 0074: Search across the two languages and the names of services, and leave out weak hits

- Status: proposed. It is implemented; the owner has not reviewed it. No core principle of
  `docs/architecture.md` changes: search still reads no source and uses no model.
- Date: 2026-11-29
- Builds on: ADR 0006 (the explorer knows no domain), ADR 0015 (text without spaces), ADR 0023
  (words that answer each other).

## Context

On 2026-11-29 five personas used the command line on the synthetic fixtures. Three searches
failed:

- `atlas search バックアップ` on the AWS fixture found nothing; `backup` found 10 entities.
- `atlas search RDS` did not find `aws_db_instance.orders`: the index names the type, a reader
  names the service.
- `atlas search 'Service Bus'` on the Azure fixture, which has no Service Bus, listed 8 entities
  that each said "service" (`private_service_connection.*`, a webhook's `service_uri`).

## Decisions

1. **A vocabulary of the field.** `VocabularyGroups` (`internal/query/vocabulary.go`) is a short
   table of groups, like those of ADR 0023: a Japanese word and its English words (バックアップ,
   backup), and the names a service goes by with the types of resource that are it (RDS,
   `aws:db_instance`, `aws_db_instance`). Every word of a group answers every other at 0.6. It is
   written by hand from common usage; no model is asked.
2. **Phrases.** A word of the table written with a space (`service bus`, `key vault`) or in a
   script without spaces and longer than two characters (バックアップ) is a phrase. A text holding
   it, word by word (`key_vault` holds `key vault`), gets one more word for it (`keyvault`). In a
   query, the words of a phrase belong to it: they count for an entity only where the phrase is
   answered, and the phrase counts once, as well as its words answered it or as well as it did
   itself. "service" of "Service Bus" therefore finds no service connection, while a resource of
   type `azurerm_servicebus_namespace` is found. A phrase has no stem (`service` is not the stem
   of `servicebus`).
3. **Types.** The name of a resource carries its type as one more word: the type a domain gave
   it (`aws:db_instance`) and, for a resource no domain knows, the type its name begins with
   (`aws_sqs_queue`).
4. **Weak hits are left out.** A hit whose score, before an exact name adds to it, is below a
   tenth of the best of its search is left out, and `total` counts what is left. When nothing is
   left, the command line says that nothing matches (一致するエンティティはありません。).
5. **The explorer reads the table from its data document** (`searchVocabulary`), because it names
   no domain itself (ADR 0006). `packages/explorer/src/search.ts` follows the same rules;
   `tests/integration/explorer-conformance.test.ts` compares the two on the curated queries and on
   seven queries of the vocabulary.

Leaving the words of a phrase out of the query was tried first. It found Service Bus right, but
"Key Vault" then weighed as one word instead of two, and the context of q09 of the Azure fixture
lost `env/prod/main.tf`. Counting the phrase once, at the better of its words or itself, keeps
the scores of the hits that hold the words.

A cut-off by the share of the query's words a hit answers was measured and not taken: the
expected entity of "ruby report script" answers one word of three and is first. The cut-off by
score never removed an expected entity of a curated query: the lowest share of the best among
them was 0.247 ("why is validation shared").

## Measured

Before (`main`, `da83629`) and after, on the indexes `atlas index` builds from the fixtures:

| Measure                                                       | Before                        | After                              |
| ------------------------------------------------------------- | ----------------------------- | ---------------------------------- |
| `search バックアップ` (AWS)                                   | nothing                       | 10, the backup records             |
| `search RDS` (AWS)                                            | 2, not the database           | 3, `aws_db_instance.orders` second |
| `search 'Service Bus'` (Azure)                                | 8 entities that say "service" | nothing matches                    |
| M13 AWS / code / research, top 5                              | 20 / 17 / 17                  | 20 / 17 / 17                       |
| Azure, Japanese queries first, of 20                          | 16                            | 17                                 |
| Large project, hit@5 (grouped)                                | 17 (18) of 21                 | 18 (19) of 21                      |
| M4 AWS, questions at ≥ 90% of their evidence                  | 9 of 10, mean 13,089.7 tokens | 9 of 10, mean 12,878.9             |
| Files the contexts name: Azure, AWS Terraform, CloudFormation | 49, 30, 30                    | 49, 30, 30                         |

The recorded outputs of the command line change where a search or a context lists fewer hits or
other seeds, and where the explorer file is written (its size and hash).

## Left

- The table is short and general. A project's own words are not in it; a configuration could add
  rows as `featureRules` do (ADR 0029), when a project asks for it.
- RDS finds the decision record whose file is named for it first, and the database second.
