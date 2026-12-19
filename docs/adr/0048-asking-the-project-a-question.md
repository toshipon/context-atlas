---
id: adr-0048
date: 2026-11-28
rules:
  - id: excerpt-lines
    quote: at most 12 excerpts of at most 40 lines
    subject: MaxExcerptLines
    attribute: value
    op: '<='
    value: 40
---

# ADR 0048: Asking the project a question, in the explorer and on the command line

- Status: proposed. The owner asked for it and decided where it is used and which model answers;
  this ADR is how it was built. One part is flagged for the owner (a listener on this machine,
  decision 5).
- Date: 2026-11-28
- Builds on: ADR 0009 (the data block), ADR 0011 (the provider, `agentExtraction`), ADR 0027
  (explanations, their check, the providers), ADR 0029 (the quote of a citation), ADR 0034 (what a
  reader is shown is checked when it is shown).

## Context

The owner asked for a chat like the "Ask" of DeepWiki: a place to ask about the specification of
a project and get an answer. They decided two things:

1. **Where.** Both on the command line (`atlas ask "<question>"`) and in the explorer, as a panel
   beside the page, served by `atlas serve`, a server that listens on this machine only. The
   explorer opened as a file has no server; its panel says that `atlas serve` is how to use it.
2. **Which model.** The providers of `atlas summarize` (ADR 0027), with `command` (`claude -p`)
   the default, and a model of this machine (Ollama and the like) chosen by a setting.
   Sending anything off the machine needs `--allow-network`, as it does now.

## Decisions

### 1. An answer is an explanation of one question

Nothing new decides what is true. A question is answered the way an explanation is written:

1. **Retrieval, without a model.** The question is searched as `atlas context` searches it, the
   bounded walk from its seeds is taken, and the evidence of the seeds, then of the other
   entities of the walk, is read: at most 12 excerpts of at most 40 lines
   (`agent.MaxExcerptLines`). Only evidence of a source that opted in (`"agentExtraction":
true`) is read; the rest is counted and the answer says so.
2. **Nothing to ask.** When nothing matches or nothing that matches may be read, no model is
   asked: the answer is "no record answers this" (`not_found`).
3. **The model is shown the excerpts and nothing else of the project**, inside one data block,
   with the question and the conversation so far (decision 3), and answers the JSON of an
   explanation: sentences, each citing excerpts and lines with a quote.
4. **The check of ADR 0027 and 0029, unchanged.** `agent.VerifySentences` keeps a sentence only
   when it cites lines it was given, the quote is in those lines, and every quoted term,
   identifier and number of the sentence is in them. A sentence that fails is never shown; the
   answer says how many were dropped. An answer none of whose sentences pass is `not_found`
   too: a model that could say nothing it could cite has not found a record.
5. **An answer is an inference.** Every sentence carries the mark of an inference and the number
   of each citation (`[1]`); the citations are listed under the answer with the source, the file
   and the lines, and in the explorer they lead to the record the evidence belongs to. An answer
   is never a record, never evidence and never kept in the index.

The model is also given the names, types and statuses of the entities of the walk (`facts`), as
an explanation is, to choose what to say; only of an entity all of whose evidence is of a source
that opted in, as a feature is named to a model (ADR 0029). It cites an excerpt for every
sentence all the same.

### 2. The command line: `atlas ask`

`atlas ask "<question>"` prints the answer: each sentence with its marks, then the citations,
numbered, then what was not sent. `--json` prints the sentences, the citations, the excerpts that
were sent and the counts. `atlas ask` with no question reads questions from standard input, one
a line, and answers each with the ones before it as the conversation, until the input ends.

### 3. A conversation

A question is asked with the turns before it (the questions and the sentences that were kept),
at most the last 4. They are used twice:

- **In the prompt,** inside the data block: what a model wrote before is data, like any excerpt.
- **In retrieval.** A follow-up such as "where is it set?" names nothing a search finds. The
  seeds of a question are those its own words find, and then at most 2 of those the question
  before it finds; so the second question of a conversation is answered from the records of the
  first as well as its own.

A conversation lives in the memory of the process and nowhere else: `atlas ask` forgets it when
its input ends, `atlas serve` when it stops, and the server keeps at most 32 conversations,
dropping the oldest. Nothing of a conversation is written to disk. (The owner allowed an opt-in
file under `.atlas/`; nothing needs one yet, so there is none.) Unlike `atlas summarize`, `atlas
ask` writes no log of what was sent; `--json` shows it.

### 4. The model: the providers of `atlas summarize`, and the environment

`--provider command|anthropic|fake` and `--command` are those of `atlas summarize`. `atlas ask`
and `atlas serve` use `command` with `claude -p` when nothing is named. The environment of
whoever runs the command may name the model once for every command that asks one:

```sh
export ATLAS_MODEL_PROVIDER=command
export ATLAS_MODEL_COMMAND="ollama run qwen3"
export ATLAS_MODEL_LOCAL=1
```

A command line overrides it. `ATLAS_MODEL_LOCAL=1` is the word of whoever runs the command that
the program of `ATLAS_MODEL_COMMAND` sends what it is given to nothing outside this machine (a
model of this machine, such as Ollama); a provider said to be local needs no `--allow-network`.
Without it, or for a program named on the command line, a command provider is said to reach the
network, as in ADR 0027, and is refused without `--allow-network`. Nothing checks the word, and
`atlas ask` prints which provider answered.

**Why the environment and not `.atlas/config.json`.** The owner asked for the model to be chosen
"by a setting". A first version read it from the configuration of the project. A repository can
carry that file, so cloning one and running `atlas ask` would have run a program the repository
named, and its word that the program is local would have let it run without `--allow-network`.
The address and the credential of a service already come from the environment and never from the
configuration (AGENTS.md); the program of a model is the same kind of thing. A configuration that
names `model` is refused (`invalid_config`).

`atlas summarize` reads the same variables: with a model named there, `--provider` may be left
out. Without one, it asks for `--provider` as before.

### 5. `atlas serve`: the explorer with the panel (flagged for the owner)

`atlas serve [--port <n>]` builds the explorer page as `atlas explore` does, and serves it at
`http://127.0.0.1:<port>/` (7878 when no port is given), until it is stopped. It serves two
things: the page, at `/`, and answers, as a POST of JSON to `/api/ask`. Nothing else, and no file
of a source.

**Flagged.** Rule 3 of AGENTS.md says no network calls. The server makes none: it listens, and only
on the loopback address, which is fixed and not an option. The test of the architecture holds
that only `internal/serve` listens, that it listens on `127.0.0.1` only, and that it imports no
client. What it answers is asked of the provider exactly as `atlas ask` asks it.

A page on another site can reach `127.0.0.1` from the same browser. It is kept out in three ways:

- **The host.** A request whose `Host` is not `127.0.0.1:<port>` or `localhost:<port>` is refused
  (a name that resolves to this machine later, DNS rebinding).
- **A key of the run.** The page carries a random key made when the server starts; `/api/ask`
  refuses a request without it in the header `X-Atlas-Key`. A header of its own also means a page
  of another origin cannot send the request without asking first, and the server answers no
  such asking.
- **The origin.** A request whose `Origin` is present and is not the server's own is refused.

A request is at most 16 KiB, a question at most 1,000 characters; the server answers one question
at a time, and a second one waits.

The page is the explorer of `atlas explore` with two differences: its data document says the page
is served (`chat`, with the key; `docs/explorer-contract.md`), and its content security policy
allows a connection to its own origin (`connect-src 'self'`), which the page of a file never
does. Links to the files of a source are not drawn in the served page (the files are not
served); a citation leads to its record.

### 6. The panel

The panel stands beside the page on a wide screen and below it on a narrow one, and stays as the
page changes. It holds the conversation, a field for a question and a button to start again. Each
answer is marked as an inference (the words of the explorer, in both languages, ADR 0019), its
sentences carry `[n]`, and its citations are listed under it, each leading to the record of its
evidence. "No record answers this" is said as such. In the page of a file the panel says `atlas
serve` and nothing else. What a model wrote is never translated.

## What was measured

No model was called: the tests answer with fakes, and the e2e test with the fake of `--provider
fake`.

| What                                                                                  | Result                                     |
| ------------------------------------------------------------------------------------- | ------------------------------------------ |
| A sentence whose quote is not in its lines, or that cites an excerpt it was not shown | dropped, counted; the rest shown           |
| A question nothing matches                                                            | `not_found`, no model asked                |
| An answer none of whose sentences pass                                                | `not_found`                                |
| The second question of a conversation                                                 | the first turn in its prompt and its seeds |
| A request without the key, from another host or another origin                        | refused, no model asked                    |
| The panel in a browser, served, with the fake                                         | an answer with `[1]` and its citations     |

## Open to revisit

1. **The lexical check is weak** (ADR 0027, open point 1): a sentence can cite the right lines and
   still draw the wrong conclusion. That is why an answer is an inference and its citations are
   links.
2. **Retrieval is lexical.** A question in other words than the documents finds nothing; then the
   answer says no record answers it rather than guess. A model could rewrite the question for
   search; it would be a second request, and is not done.
3. **No MCP tool.** An agent that uses `atlas mcp` has a model of its own and gets the context
   (`atlas_context`); asking a second model through it would add nothing it cannot do.
4. **`ATLAS_MODEL_LOCAL=1` is trusted.** A program said to be local could still send what it is
   given. It is the word of whoever runs the command, in their own environment, as the command
   itself is.
