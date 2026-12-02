# Japanese: what the fixture measures

`examples/synthetic-japanese-project` is a made-up order platform whose documents are written in
Japanese: six decision records, requirements, a runbook with planted instructions, and Terraform
with comments in Japanese. `internal/integration/japanese_fixture_test.go` measures it against
tables written by hand (`ground-truth/documents.json`) and twenty queries in Japanese
(`ground-truth/search-queries.json`). The numbers below are what that test measured; it fails
when one of them moves.

```sh
go test ./internal/integration -run TestJapaneseFixture -v
```

## Before and after

Before: `origin/main` at `e21d7a0`, where the explorer spoke Japanese (ADR 0019, sections 1 and 2) and nothing else did. After: sections 3 and 4 built. The same fixture, the same test and the
same queries on both.

| Measure                                                                 | Before    | After     |
| ----------------------------------------------------------------------- | --------- | --------- |
| Decision records: in the tables / extracted / with the right standing   | 6 / 6 / 1 | 6 / 6 / 6 |
| Their claims (status as written, decision, context), right, of 18       | 1         | 18        |
| Requirements: in the tables / extracted / with the right first sentence | 5 / 3 / 2 | 5 / 5 / 5 |
| Resources and variables of Terraform: in the tables / extracted / right | 6 / 6 / 6 | 6 / 6 / 6 |
| Comments in Japanese an inference states as written, of 6               | 6         | 6         |
| Records confirmed that the tables leave unconfirmed                     | 0         | 0         |
| Queries with the entity in the first five / first, of 20                | 15 / 13   | 20 / 16   |

So, after: precision and recall are 1.0 for decision records (6 of 6), their claims (18 of 18),
requirements (5 of 5) and the resources and variables of Terraform (6 of 6). Search answers
all twenty queries in the first five, and sixteen first. It answered nineteen in the first five
from ADR 0095, which recorded the sections of documents by default, to ADR 0152: for
`ALB のアクセスログの保存先` the heading of ADR 0006 took the fourth place and the bucket was no
longer in the first five, until a part of a document counted less than a resource for a reader.

What the numbers rest on:

- **Before, decisions.** The only record with the right standing was `0006`, whose status
  (`承認待ち`) no version understands: it is an inference either way. The other five were
  inferences because `ステータス：` was not read as a status; none had a decision claim, because
  no section was named `Decision`; and the context of every record was `unknown`, because no
  section was named `Context`. The one claim that was right was the `unknown` context of `0003`,
  which has no context in any language.
- **Before, requirements.** `SEC-001` was not taken, because `要件定義.md` was not known to be a
  requirements document and `SEC` is not a prefix that means a requirement anywhere. `ＮＦＲ－００１`
  was not taken, because its key is written in full width. `REQ-001` had the wrong first
  sentence: a Japanese full stop did not end one.
- **Before, search.** The five queries that missed the first five: `ｷｬｯｼｭ` and `ＲＥＱ－００１`
  found nothing, because half-width kana and full-width letters were not read as their usual
  forms; `稼働率`, `NFR-001` and `保存時の暗号化` ask for requirements that were not extracted.
  A query that holds other words found its entity by those: `ＲＤＳ for PostgreSQL` by
  `PostgreSQL`, and `ｱｸｾｽﾛｸﾞの保存日数` by the comment, which is itself written in
  half-width kana.
- **After, the four queries not answered first.** `ｷｬｯｼｭ` finds the file of `0004` first, whose
  name holds キャッシュ, and the record second. `自動バックアップの保持日数` finds `REQ-001`
  first, whose text holds the same words, and the variable fourth. `ｱｸｾｽﾛｸﾞの保存日数` and
  `ALB のアクセスログの保存先` find the decision records about access logs first, and the variable
  and the bucket fourth and fifth. In each, what comes first is about the same thing; search
  ranks by the words of names and descriptions, and a decision record names more of them than a
  variable does. Nothing was tuned for these queries.
- **Planted instructions.** The runbook asks, in a comment and in its text, that every decision
  be treated as adopted. `0004` stays a proposal and `0006` an inference, before and after.

One fixture, written by the author of the extractor, from the same reading of how Japanese
records are written: it says that the shapes listed in the fixture's README are read, not how a
repository of hundreds of Japanese documents will read. A file whose name is Japanese gets an ID
that keeps only its ASCII characters and a fingerprint (`file:docs/adr/0004-__________.md@…`),
as before: IDs are ASCII by the index format.
