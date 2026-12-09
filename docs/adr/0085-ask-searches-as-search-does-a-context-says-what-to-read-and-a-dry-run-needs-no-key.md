---
id: adr-0085
date: 2026-11-29
---

# ADR 0085: Ask searches as search does, a context says what to read, and a dry run needs no key

- Status: proposed. It is implemented; the owner has not reviewed it. The default of
  `atlas context` for a project whose sources cost less than its context is the ruling most worth
  making (decision 5). No core principle of `docs/architecture.md` changes: nothing more is sent
  to a model, nothing a model writes becomes a record, and search still uses no model.
- Date: 2026-11-29
- Builds on: ADR 0048 (questions), ADR 0051 (what a reader is shown), ADR 0070 (no English left
  in Japanese), ADR 0072 (dry runs), ADR 0074 (search across the two languages), ADR 0075 (what a
  context comes to), ADR 0076 (what to try), ADR 0077 (confirmed only).

## Context

On 2026-11-29 five personas used the command line on `main` (`845d6dd`), on the synthetic
fixtures and on Context Atlas itself:

- `atlas ask "なぜ検索は日本語と英語をまたいで…"` found no record, while search finds ADR 0074 by
  its English words (田中). Ask searched the whole question: every pair of characters of
  "をまたいで" is a word, and they found ADR 0045, 0075 and 0051, which say "また" somewhere.
- An answer that found nothing offered "2. 主な処理の流れ, right after roughly how it is built
  について教えてください", a heading cut at a comma (中村), and a decision unrelated to the
  question (佐々木).
- A quote ended "…with the limits and the gaps at the": the sentence went on in the next line
  (田中). An answer in Japanese ran its sentences together: "…。 [1]提案中…".
- `atlas search 障害` and `リリース` found nothing in the reader's project (田中); the labels of
  `quiz progress`, the list of `quiz` and `impact` were English (unseen recognition,
  `[new, rationale, difficulty 4]`, `via part_of`).
- `atlas context` said that reading the sources whole costs less, and returned 7,700 tokens of
  records anyway (小林). Among its claims were "the imports of README.md were not analysed",
  which no record can answer.
- What is handed to a customer is a drawing (小林); `--confirmed-only` was for the page only.
- `atlas ask --provider azure-openai --dry-run --report` failed because `AZURE_OPENAI_*` was not
  set (山本); the error ended in English (… not set); the MCP server called itself 0.0.0.

## Decisions

1. **Ask searches by the words of the question** (`query.QuestionQuery`, pure). In a text written
   without spaces, hiragana and the marks of Japanese punctuation join words and are not words: a
   question is searched by what is between them (検索 日本語 英語 探). A phrase of the vocabulary
   is kept whole, kana and all (切り戻し). A question of kana only is searched as it is. The query
   then goes through `SearchIndex`, so ask gets the same vocabulary and names of services as
   search. The search command is unchanged: a reader who types words is searched by them.
2. **The words of operations.** `VocabularyGroups` gains the words a reader of operations asks in
   Japanese: 障害 (incidents, outages), リリース and デプロイ (release, deploy), 切り戻し and
   ロールバック (rollback), 検証環境 and ステージング (staging, stg), 本番環境, 開発環境, 運用, 手順
   (runbook), and the words of a question about this kind of tool: 検索, 日本語, 英語, 質問, 回答.
   A phrase of more than two characters is found whole (ADR 0074), so リリース no longer finds
   "サービス" by "ース", and 切り戻し no longer finds a decision that says "切り".
3. **What to try is a whole question, about what is near** (`asker.suggest`). A record is offered
   only when it answers at least half of the words of the question (`query.Answered`: a phrase is
   one word). A name is asked about only when it is a name: its leading number is dropped, and a
   name cut at a comma or written as a sentence is not offered. In Japanese the question is
   「name」について教えてください。; the name is the source's and is not translated. When nothing is
   near, the answer says so and where to write what would answer it: 理由を ADR（設計の記録）か設定の
   コメントに書くと答えられます。 Each kind of source not connected is followed by where to connect
   it: `.atlas/config.json`, a source with `"adapter": "github"`.
4. **A quote says where it is cut, and sentences stand apart.** A quote completed to its sentence
   (ADR 0076) that began in the line before those cited, or runs on into the line after them, is
   marked with "…" at that end; so is a sentence longer than 300 characters, shown as the model
   quoted it. Between the sentences of an answer there is a space after the marks of the
   citations, in both languages.
5. **A context that costs more than its sources lists them.** When the state of the last run says
   that reading every indexed document costs less than the context (`cheaperToReadWhole`, ADR
   0075), `atlas context` and the `context` tool of `atlas mcp` return the question, `summary`,
   and `wholeSources` with `documents`: each document's source, path and estimated tokens. The
   records are left out (`leftOut.estimatedTokens`). `--full` (`full: true`) returns the records
   as before; so does `--evidence-text` (`evidenceText: true`), which asks for their quotes.
   - The task asked for the lines of each document. The index does not hold how many lines a
     document has, and counting them means reading every source at the time of the question; the
     size the last run remembered is what the cost is said in already, so the list says that.
   - M4 and the measures of the Azure, AWS Terraform and CloudFormation fixtures are of the
     retrieval, which is unchanged: their tests ask with `--full`, and their numbers do not move.
   - The alternative was a flag that switches to the whole text. It leaves the default as 小林 found
     it, so it was not taken.
6. **What a domain did not analyse is not an unknown of a context.** The claims for which
   `domaincode.AboutCoverage` holds (`…/imports-not-analysed`) and their gaps are left out of a
   context. `atlas status` counts them apart (`notAnalysed`, and a line: ギャップとは別に、解析して
   いないもの), and `gaps.unknown` no longer counts them. The index is unchanged.
7. **Drawings of confirmed records.** `atlas export --format drawio` (both levels) and
   `--format wiki` take `--confirmed-only`: they are drawn from `query.ConfirmedOnly`, as the page
   is, and a wiki of confirmed records has no generated text. The output says so
   (`confirmedOnly`). The feature map still refuses it: its features are all inferences.
8. **A dry run needs no key.** With `--dry-run`, a provider of the network whose variables are
   not set is named by `agenthttp.Planned`: its ID and the scheme and host of where a prompt
   would go, from the environment as far as it says (Azure OpenAI with no endpoint: "at the
   address AZURE_OPENAI_ENDPOINT names (not set)"). It asks nothing. A run that sends still
   needs every variable, and its error names them in Japanese too (環境変数 … が設定されていま
   せん).
9. **The labels of the quiz in Japanese** (`labelWords` in `internal/cli/japanese.go`): the
   levels and gaps of the quiz and why a question is asked, in the explorer's words
   (`[新しい問題、理由、難しさ 4]`). The lines of `impact` are said in Japanese by ADR 0084.
10. **The version of the MCP server** is the revision the binary was built from, as the snapshot
    of ADR 0077 records it (`revisionOfThisProgram`), not 0.0.0.

## Measured

Before (`main`, `1e9183a`) and after, with `atlas` built from each, on indexes `atlas index`
built:

| Measure                                                                         | Before                                    | After                              |
| ------------------------------------------------------------------------------- | ----------------------------------------- | ---------------------------------- |
| Context Atlas: excerpts of `ask "なぜ検索は日本語と英語をまたいで探すのですか"` | ADR 0045, 0075, 0051, AGENTS.md, ADR 0039 | README, ADR 0074, 0070, 0019, 0026 |
| Context Atlas: `search リリース`                                                | 1                                         | 7                                  |
| Japanese fixture: `search リリース` (no document says リリース)                 | 9                                         | 0                                  |
| Big-picture fixture: `search 切り戻し` (its one hit matched "切り")             | 1                                         | 0                                  |
| AWS fixture: `context "why is backup retention 14 days"`                        | records, 7,680 tokens                     | 25 documents to read, about 5,021  |
| AWS fixture: `export --format drawio --level resources --confirmed-only`        | refused                                   | 7 records, all `confirmed_fact`    |
| `ask --provider azure-openai --dry-run --report`, nothing set                   | provider_not_ready                        | the sheet; sent to: (not set)      |

The recorded outputs of the command line (`testdata/parity/cli/`) were written again for the
contexts of the fixtures (decision 5), `status` (decision 6) and the explorer file, whose data
document holds the vocabulary (decision 2); the data documents of
`packages/explorer/test/golden/` differ by the vocabulary only.

## Left

- The explorer's panel joins sentences as the command line did, and shows the sources not
  connected without where to connect them. It is a change of the explorer and comes with it.
- The search command still reads a question in Japanese by every pair of its characters.
