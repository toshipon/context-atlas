# How long a question takes (ADR 0052)

What `atlas serve` takes to answer a question, part by part, before and after ADR 0052.

## How it was measured

```sh
go run ./internal/tools/largeproject -out /tmp/big -scale 12 -sections 300
go run ./cmd/atlas index --dir /tmp/big
go run ./internal/tools/askbench -dir /tmp/big -questions docs/measurements/ask-questions.txt -runs 3
```

The project is the large synthetic one (`docs/measurements/large-project.md`) at scale 12 with
300 sections of specifications in Japanese: 105 files and an index of 42 MB, as large as the real
project's. Every name and value in it is invented, which is why a model may be sent its text. The
five questions of `ask-questions.txt` were each asked three times, each in a conversation of its
own; `askbench` serves the project in its own process as `atlas serve` does and reads each answer
as the page does, a line at a time. Nothing else heavy ran on the machine (Apple silicon, 10
cores) during a run; the model is Claude Opus 5.5, the default of the account, unless a row says
otherwise.

The parts:

- **retrieval**: from the request to the first request of the model (search, the walk, the
  excerpts, the prompt).
- **model**: the first answer, from its request to its end; with `-json-output`, the time before
  Claude Code began its work (**start**) is told apart from the time it says it worked.
- **first piece**: from the request of the model to the first piece of text it streamed.
- **check and the rest**: what is left: reading the answer, the check, the answer as JSON.
- **rewrite**: the second request, for the sentences the check dropped.
- **first sentence**: from the request to the first sentence the page could show, over the
  answers that showed one (the question of WAF is answered by none in every run: the model
  answers an empty list).

## Before: `claude -p` as it is (main at 37e78ca)

`-command "claude -p" -json-output`. 15 answers, 28 requests of the model.

| Part                | Median | Min    | Max    |
| ------------------- | ------ | ------ | ------ |
| total               | 36.8 s | 11.1 s | 61.1 s |
| first sentence      | 38.6 s | 17.5 s | 61.1 s |
| retrieval           | 0.84 s | 0.39 s | 1.45 s |
| model, first answer | 17.6 s | 10.2 s | 41.0 s |
| of it, start        | 3.6 s  | 3.2 s  | 7.1 s  |
| of it, work         | 13.8 s | 6.7 s  | 34.5 s |
| check and the rest  | 4 ms   | 2 ms   | 25 ms  |
| rewrite             | 14.9 s | 0      | 25.0 s |

What limits it: the model, in all but 0.8 s. Per request, a median of 3.4 s to start and 14.3 s
of work for 1,120 tokens out. Claude Code ran with the tools, MCP servers, plugins, settings and
CLAUDE.md of whoever ran it: 136,730 tokens of input before a prompt of one line. 8 of the 28
answers were the last line the owner's CLAUDE.md asks for instead of the JSON: 4 first answers,
asked again, and 4 rewrites, lost. 9 of the 15 questions were written whole a second time (962 to
1,571 tokens), for one or two dropped sentences, most often a sentence that named its document
(`ADR 0002`, `main.tf`) by a name its cited lines do not hold.

## The same code, `claude -p` apart from its user

To tell what the program alone changes, main was measured again with `claude -p --tools ""
--strict-mcp-config --disable-slash-commands --setting-sources "" --no-session-persistence
--system-prompt "..."` (a script, `-json-output`). 15 answers, 23 requests, none of them the
line of a CLAUDE.md, none asked again.

| Part                | Median | Min    | Max    |
| ------------------- | ------ | ------ | ------ |
| total               | 19.5 s | 4.5 s  | 31.6 s |
| first sentence      | 23.8 s | 12.7 s | 31.6 s |
| model, first answer | 11.8 s | 3.6 s  | 16.6 s |
| of it, start        | 0.79 s | 0.68 s | 1.04 s |
| of it, work         | 11.0 s | 2.6 s  | 16.0 s |
| rewrite             | 11.3 s | 0      | 17.2 s |

The start went from 3.4 s to 0.8 s and the work from 14.3 s to 11.0 s a request. What was left
was the work of the model on the first answer, and a second answer written whole in 8 of 15
questions (1,500 tokens).

## After: ADR 0052

`askbench` with no `-command`: the program atlas runs by default (`cli.DefaultAgentArgs`, Opus
at `--effort low`), streaming. 15 answers, 20 requests.

| Part                        | Median | Min    | Max    |
| --------------------------- | ------ | ------ | ------ |
| total                       | 10.7 s | 4.5 s  | 17.1 s |
| first sentence              | 5.2 s  | 3.4 s  | 6.0 s  |
| first piece of the model    | 3.4 s  | 2.1 s  | 3.9 s  |
| retrieval                   | 0.82 s | 0.39 s | 1.18 s |
| model, first answer         | 7.9 s  | 3.7 s  | 11.7 s |
| check and the rest          | 2 ms   | 1 ms   | 4 ms   |
| rewrite (5 of 15 questions) | 0      | 0      | 8.3 s  |

| Question                                   | Total, median (min-max) | First sentence | Requests | Sentences |
| ------------------------------------------ | ----------------------- | -------------- | -------- | --------- |
| Overseer はどの環境で有効にしますか？      | 11.9 s (7.8-12.6)       | 5.6 s          | 1/1/1    | 5/6/6     |
| 本番のデータベースは何日前まで戻せますか？ | 14.5 s (10.2-15.9)      | 5.0 s          | 2/2/1    | 4/5/6     |
| ログはどれだけの期間保持しますか？         | 10.3 s (8.6-10.7)       | 5.7 s          | 1/1/1    | 6/6/6     |
| WAF を使うと決めたのはなぜですか？         | 4.8 s (4.5-5.3)         | none           | 1/1/1    | 0/0/0     |
| NAT Gateway について何が決まっていますか？ | 16.7 s (12.6-17.1)      | 4.2 s          | 2/2/2    | 5/6/6     |

The whole answer is 3.4 times as fast (36.8 s to 10.7 s) and the first sentence 7.4 times
(38.6 s to 5.2 s).

What limits it now is the model and nothing else: the first answer is 7.9 s of the 10.7, of which
3.4 s pass before its first piece of text (the start of the program, 0.8 s, then the model reading
a prompt of 12 to 21 KB and thinking), and the rest is the answer written, about 1,100 tokens.
Retrieval is 0.8 s, the check milliseconds. A question whose answer loses a sentence is asked a
second time (5 of 15), which adds 4 to 8 s to the whole but nothing to the first sentence, which
is shown before it is asked. The first sentence cannot come before the model has written one
whole sentence object; the end cannot come before it has written all of them.

The same configuration measured earlier, as the default plus `-extra "--effort low"`, gave 9.3 s
and 4.6 s: between two runs of fifteen the medians moved by about 1.4 s and 0.6 s.

## The model and its effort

The code of ADR 0052, the default program with another model or effort, fifteen answers each:

| Model                             | Total, median (min-max) | First sentence    | Rewrites | Sentences shown |
| --------------------------------- | ----------------------- | ----------------- | -------- | --------------- |
| Opus 5.5, the account's effort    | 11.7 s (4.7-23.6)       | 7.9 s (4.4-11.7)  | 4 of 15  | 68              |
| Opus 5.5, `--effort low`          | 9.3 s (4.6-19.7)        | 4.6 s (3.5-7.9)   | 3 of 15  | 69              |
| Sonnet 5.5 (`ATLAS_MODEL=sonnet`) | 7.7 s (3.0-20.7)        | 4.5 s (2.6-17.6)  | 4 of 15  | 69              |
| Haiku 5.5 (`ATLAS_MODEL=haiku`)   | 15.0 s (3.4-25.8)       | 12.9 s (7.3-17.8) | 6 of 15  | 51              |

`--effort low` halved the time to the first piece (6.3 s to 2.7 s) with as many sentences shown.
Haiku waited 11.6 s for its first piece at the median and showed a quarter fewer sentences; why
was not measured.
