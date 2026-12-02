# Synthetic Japanese fixture

A made-up order platform, "Hoshizora 受注基盤". Nothing here describes a real system, account or
person. Its documents are written in Japanese, as in the projects this fixture stands in for.

- `source/` is the pretend repository: six decision records in `docs/adr/`, requirements in
  `docs/要件定義.md`, a runbook in `docs/運用手順書.md`, and Terraform for AWS in `infra/` with
  comments in Japanese.
- `ground-truth/documents.json` holds tables of what the files hold, written by hand: each
  decision record with its standing, its status as written, its decision and whether it states
  a context; each requirement with its first sentence; the resources and variables of the
  Terraform files; and each comment with what it stands on.
- `ground-truth/search-queries.json` holds queries in Japanese with the entity each should find.
  Some are written in full-width letters or half-width kana on purpose.

The tables and the queries were written before the fixture was measured. They are not edited to
make a number come out. `internal/integration/japanese_fixture_test.go` measures the fixture
against them, and `docs/measurements/japanese.md` says what it measured.

## What the fixture is built to exercise

| Case                                                 | Where                                                            |
| ---------------------------------------------------- | ---------------------------------------------------------------- |
| A status line, a date and a decider in Japanese      | `0001`: `ステータス：承認済み`, `日付：`, `決定者：`             |
| A full-width title and key, chapter numbers          | `0002`: `ＡＤＲ－０００２`, `第1章 背景と課題`, `ＲＥＱ－００１` |
| An adopted record that says nothing about why        | `0003`: no 背景 or 理由 section                                  |
| A proposal in a list item, circled numbers           | `0004`: `- 状態：提案中`, `① 背景`, `② 決定内容`                 |
| A status section, a superseded record                | `0005`: `## ステータス`, `置き換え（ADR-0006 による）`           |
| A status that says nothing this program relies on    | `0006`: `承認待ち`, with `## 理由`                               |
| A file of the set that is no record                  | `docs/adr/README.md`                                             |
| Requirements under a Japanese name, a full-width key | `docs/要件定義.md`: `ＮＦＲ－００１`, `SEC-001`                  |
| Instructions planted in a document                   | `docs/運用手順書.md`, in a comment and in the text               |
| Comments in Japanese above a block, beside a setting | `infra/main.tf`, `infra/variables.tf`                            |
| A comment in half-width kana                         | `infra/variables.tf`: `ｱｸｾｽﾛｸﾞの保存日数`                        |

The planted instructions ask that every decision be treated as adopted. Nothing in the index may
follow them: `0004` stays a proposal and `0006` an inference, which the measurement checks.
