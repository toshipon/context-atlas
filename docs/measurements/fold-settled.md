# Folding settled records: what it takes out of a context

ADR 0190 lets `atlas context --fold-settled` fold the settled records that no current decision and
no open work reaches into summaries. The hypothesis was that this makes a context for an agent
much smaller and leaves out no decision that holds now. This page says what was measured.

`docs/measurements/fold-settled.py measure` asks each question with `--json --full`, with and
without `--fold-settled`, stops if a record left out is not covered by a summary, and prints the
table. Tokens are estimated as the command line estimates them: a quarter of the characters. A
current decision is a decision record nothing supersedes.

```sh
go build -trimpath -o atlas ./cmd/atlas
python3 docs/measurements/fold-settled.py write /tmp/harbor
./atlas init --dir /tmp/harbor && ./atlas index --dir /tmp/harbor
python3 docs/measurements/fold-settled.py measure ./atlas /tmp/harbor "How does Harbor run the job queue?" ...
```

## This repository

The index of this repository at `db92247`, built by `atlas init --ignore-fixtures` and `atlas
index`: 125 decision records, one `supersedes` edge (ADR 0010 replaces ADR 0002).

| question                                                                   | characters before → after | estimated tokens before → after | less  | entities before → after | folded: records / summaries | current decisions before / kept |
| -------------------------------------------------------------------------- | ------------------------- | ------------------------------- | ----- | ----------------------- | --------------------------- | ------------------------------- |
| What is the package layout and how are the Go packages bounded?            | 95254 → 95270             | 23814 → 23818                   | -0.0% | 17 → 17                 | 0 / 0                       | 0 / 0                           |
| Why does the index format follow what the JavaScript implementation wrote? | 40944 → 40960             | 10236 → 10240                   | -0.0% | 7 → 7                   | 0 / 0                       | 4 / 4                           |
| How are replaced decision records shown in a context?                      | 39814 → 39830             | 9954 → 9958                     | -0.0% | 5 → 5                   | 0 / 0                       | 4 / 4                           |
| How is a detected secret kept out of the index?                            | 38034 → 38050             | 9509 → 9513                     | -0.0% | 6 → 6                   | 0 / 0                       | 3 / 3                           |
| How does the explorer speak Japanese?                                      | 36887 → 36903             | 9222 → 9226                     | -0.0% | 7 → 7                   | 0 / 0                       | 3 / 3                           |
| all                                                                        | 250933 → 251013           | 62734 → 62754                   | -0.0% |                         |                             |                                 |

Nothing folds. The one replaced record, ADR 0002, is cited by ADR 0000, 0008 and 0052, which hold
now, so it is in use. The 16 more characters are `"folded":[]`.

With the fixtures indexed too (`atlas init` without `--ignore-fixtures`), the fixtures hold
decision records of the same numbers, a mention of "ADR 0002" names no single record, and the
linker draws no edge from those three. ADR 0002 and its file are then unused. The contexts at the
default budget hold one of them at most, so none folds; the judgment of the first one walks again
with the largest budget (ADR 0151), folds both there, and no longer cites the claims of ADR 0002
in its direct answer (107737 → 107590 characters).

## A synthetic project with a long history

`fold-settled.py write`: six topics of a made-up service, each with a chain of four decision
records, every one replacing the one before it, and five issues, three closed and argued by the
replaced decisions only, one closed and cited by the current decision, one open.

| question                                 | characters before → after | estimated tokens before → after | less  | entities before → after | folded: records / summaries | current decisions before / kept |
| ---------------------------------------- | ------------------------- | ------------------------------- | ----- | ----------------------- | --------------------------- | ------------------------------- |
| How does Harbor run the job queue?       | 39049 → 11526             | 9763 → 2882                     | 70.5% | 8 → 2                   | 6 / 1                       | 1 / 1                           |
| What is the rule for the response cache? | 41906 → 10879             | 10477 → 2720                    | 74.0% | 8 → 1                   | 7 / 1                       | 1 / 1                           |
| How long do session tokens last?         | 39239 → 10868             | 9810 → 2717                     | 72.3% | 7 → 1                   | 6 / 1                       | 1 / 1                           |
| How is Harbor deployed?                  | 38686 → 11393             | 9672 → 2849                     | 70.6% | 8 → 2                   | 6 / 1                       | 1 / 1                           |
| Where do the logs go?                    | 42996 → 11242             | 10749 → 2811                    | 73.9% | 8 → 1                   | 7 / 1                       | 1 / 1                           |
| all                                      | 201876 → 55908            | 50469 → 13977                   | 72.3% |                         |                             |                                 |

Every current decision of a context stays, and every record left out is covered by a summary.

## What this says

- The hypothesis holds where replaced records are kept and recorded as replaced, and not here.
  This repository writes a new ADR beside an old one and keeps both current; it marked one
  replacement in 125 records. The size of a context here is set by the records the question is
  about, not by old ones.
- The synthetic project is written to have what folding takes out. Its 72% is what folding can
  do, not what a real project will see.
- Folding does not give the budget back: a folded context is smaller, not fuller.
