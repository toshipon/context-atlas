---
id: adr-0052
date: 2026-11-28
---

# ADR 0052: Threads, a panel of its own width, and answers shown as they are written

- Status: proposed. The owner asked for the three changes; this ADR is how they were built and
  what was measured. Three parts are flagged for the owner: the program asked when none is named
  (decision 3.1), the requests the server answers (decision 2), and the model of that program
  (decision 3.5).
- Date: 2026-11-28
- Builds on: ADR 0048 (asking a question, `atlas serve`), ADR 0050 (an answer written again),
  ADR 0051 (prose).

## Context

The owner asked three things of the panel of questions:

1. **Its width.** Dragging the edge between the page and the panel changes its width, the
   browser keeps it, it has a least and a greatest width, it works from the keyboard, and a
   narrow screen is not broken.
2. **Threads.** Questions are kept in several threads, listed, made, shown and deleted; each
   asks with the questions before it; they stay in the memory of the server and are never
   written to disk. An answer that arrives while another thread is shown goes to its own.
3. **Answers twice as fast.** Measured first, part by part, on a project the size of the real
   one, five questions three times each; what limits named before anything is changed; the
   whole answer and the first sentence shown, before and after.

## Decisions

### 1. The width of the panel

Beside the page (a screen of 80rem or more) the panel has an edge, a `separator` with
`aria-orientation="vertical"`, `aria-valuenow`, `aria-valuemin` and `aria-valuemax`, which the
focus reaches. Dragged with a pointer it sets the width to what is right of the pointer; with the
focus, the left arrow widens the panel by 16px, the right one narrows it, with Shift by 64px,
Home makes it the narrowest and End the widest. The bounds are in `src/chatwidth.ts`: at least
288px, so that a question and a citation still fit a line; at most what leaves the page 640px, and
never more than 960px. They are applied again when the window changes size.

The width is a property of the style of the body, `--chat-width`, that the grid reads. The policy
of the page allows no inline style; it does allow a script to set a property through the object
model, which is what the client does. The browser keeps the width under one name for every
explorer (`context-atlas:chat-width`), as it keeps the language (ADR 0019): it is the viewer's,
not a project's. A browser that refuses storage keeps it for as long as the page is open, and a
value that is not a number, or is out of bounds, is read as the default (384px) or held to the
bounds. Below 80rem the panel is under the page, as wide as it, and there is no edge.

### 2. Threads, kept by the server (flagged for the owner)

A thread is a conversation of the server (ADR 0048, decision 3), as before: the last 4 turns are
asked with the next question. The server now also keeps the answers of each as it sent them, at
most 50 a thread and 32 threads, the one asked longest ago forgotten first. Nothing is written to
disk. It answers two requests besides a question, both with the key of the run and from its own
origin and host, as a question is:

- `GET /api/threads`: the threads, the one asked last first, each with its answers.
- `POST /api/forget` with `{"conversation": "..."}`: the thread is forgotten. The page sends it
  when a thread is deleted.

A page opened again lists the threads the server keeps and shows the one asked last.

**The browser keeps no list of threads.** It could keep their names in its storage, as it keeps
the width, and ask the server for them. It does not, for three reasons: the server already holds
them, so a list in the browser would be a second copy to keep in step with it, and wrong as soon
as the server stops or forgets one; a question is the text of a project, which the browser would
write to the disk of the profile, the one thing the owner said not to do; and what the list is
for, a page opened again, works without it.

**An answer goes to its thread.** What the page shows is a state of threads changed only by
events (`src/threads.ts`): a question asked, the server's word of the conversation it was asked
in (the first line of the answer), a sentence checked, the answer, a failure. Each event names
the thread of its question, taken when the question was asked, so an answer that arrives while
another thread is shown changes that thread only. A thread waiting for its answer says so in the
list and cannot be deleted until it is answered.

**One question is answered at a time,** as ADR 0048 decided: a question of another thread asked
while one waits is answered after it. The program of a model is heavy, and the asker is not made
to run two at once.

**What the server answers is now three things** where AGENTS.md said one. That is the flagged
part: the listener and its address do not change, the two new requests are guarded as the first,
and the test of the architecture still holds that the server makes no request of its own.

### 3. Faster answers

#### What was measured

`internal/tools/askbench` serves a project in its own process as `atlas serve` does, asks each
question of a file in a conversation of its own, and reads the answer as the page does. A provider
around the model keeps when each request started and ended, when the first piece of a streamed
answer arrived, and, for `claude -p --output-format json`, how long Claude Code says it worked,
which tells the start of the program apart from the work. The project is the large synthetic one
at scale 12 with 300 sections of specifications (`go run ./internal/tools/largeproject -scale 12
-sections 300`): 105 files, an index of 42 MB, the size of the real project's. The five questions
are in `docs/measurements/ask-questions.txt`, each asked three times; what each run printed, and
why each number is what it is, is in `docs/measurements/ask-speed.md`.

#### What limited it

Before, the median answer took 36.8 s (11.1 to 61.1 s). Retrieval was 0.8 s and the check a few
milliseconds: the model was everything else. Fifteen questions made 28 requests of it, at a median
of 3.4 s to start the program and 14.3 s of work each. Three things made that:

1. **`claude -p` ran as the agent of whoever ran it.** With their tools, MCP servers, plugins,
   skills, settings and CLAUDE.md, it read 136,730 tokens before a prompt of one line; the
   prompts of the questions are 12 to 21 KB. The CLAUDE.md of the owner says how to end a reply;
   8 of the 28 answers were that line and not the JSON asked for: 4 first answers, asked again,
   and 4 answers written again, lost.
2. **An answer was written whole twice in 9 of 15 questions**, once more for the sentences the
   check had dropped: 962 to 1,571 tokens again, for one or two sentences.
3. **The sentences most often dropped named their document**, `ADR 0002`, `main.tf`, by a name or
   a number that is in the path of the excerpt and not in the lines it cites.

#### 3.1 The program asked when none is named (flagged for the owner)

`atlas ask`, `atlas serve` and `atlas summarize` run `claude -p` without what belongs to the person
who runs it: `--tools ""`, `--strict-mcp-config`, `--setting-sources ""`, `--disable-slash-commands`,
`--no-session-persistence` and a system prompt of one line (`cli.DefaultAgentArgs`). It reads the
prompt and nothing else: 863 tokens before a prompt of one line instead of 136,730, and no
instruction of a CLAUDE.md. The program starts in 0.8 s instead of 3.4 s. Its arguments are a list in the code, as
some of them are empty, which a command line split on spaces cannot say; `--command "claude -p"`
still runs it as before.

What this drops is also what a person may have set on purpose for Claude Code, such as a model in
their settings, which is why it is flagged. `ATLAS_MODEL` names the model (decision 3.5).

#### 3.2 Sentences shown as they are written

A provider that can, streams: `claude -p --output-format stream-json --include-partial-messages`
prints events, whose text `internal/agentcmd` reads piece by piece, and any other program is read
as it prints; the Messages API is asked with `"stream": true`, still one POST of the prompt. As the
answer is written, each sentence object that is whole is checked alone, as `VerifySentences`
checks it in the whole answer, and handed over when it passes, with how a reader is shown it after
the ones before (ADR 0051). The server sends it to the page at once, a line of JSON. The answer at
the end is the whole of it, and the page shows it in place of what came before, so nothing shown
is anything the check did not keep. Nothing in the check changes.

#### 3.3 Only the dropped sentences are written again

The prompt that asks again holds the sentences that were kept and the ones that were dropped,
with why, as data; the model writes again the dropped ones only. What passes is added after the
kept ones, which stay as they were; a sentence that repeats a kept one is not added. The answer
is still partial when a sentence written again is dropped. It is still asked only when a sentence
was dropped. Asking for each dropped sentence apart, at the same time, was not done: there are one
or two, and the second request costs the start of a program again.

#### 3.4 The model is told what the check drops most

One rule is added to the prompt of an answer: every number, identifier and term a sentence writes
must be in the lines it cites, and the path of an excerpt is not one of its lines; to name a
document, cite the line that names it, such as its title, or leave the name out.

#### 3.5 The model and its effort (flagged for the owner)

The same fifteen answers, with the code of this ADR, by the model of the default program:

| Model                             | Total, median (min-max) | First sentence    | Rewrites | Sentences shown |
| --------------------------------- | ----------------------- | ----------------- | -------- | --------------- |
| Opus 5.5 (default of the account) | 11.7 s (4.7-23.6)       | 7.9 s (4.4-11.7)  | 4 of 15  | 68              |
| Opus 5.5, `--effort low`          | 9.3 s (4.6-19.7)        | 4.6 s (3.5-7.9)   | 3 of 15  | 69              |
| Sonnet 5.5 (`ATLAS_MODEL=sonnet`) | 7.7 s (3.0-20.7)        | 4.5 s (2.6-17.6)  | 4 of 15  | 69              |
| Haiku 5.5 (`ATLAS_MODEL=haiku`)   | 15.0 s (3.4-25.8)       | 12.9 s (7.3-17.8) | 6 of 15  | 51              |

`--effort low` halves the time before the model's first piece (6.3 s to 2.7 s) and shows as many
sentences: it is part of the default program (decision 4 is measured with it). The model stays the default of the account, which
the owner chose for it; `ATLAS_MODEL` names another for the default program as it does for the
Messages API, and Sonnet is the fastest of the three. Haiku is slower here, not faster: its first
piece came after 11.6 s at the median, and it showed a quarter fewer sentences. Why it waits that
long was not measured (UNVERIFIED: thinking before it writes is the likely cause).

#### Not done

- **A program kept running between questions.** After 3.1 the program starts in 0.8 s of an answer
  of 10.7 s; keeping one would also keep what it was asked before, which each question must not
  see.
- **A cache of answers**, by question and the hashes of the excerpts. The measurement asks each
  question three times, and a cache would have made the second and the third instant, which is
  not what a person asking a new question gets. A question asked twice is rare in a panel, and a
  cache is state the server would have to keep in step with the index.
- **Shorter answers or fewer excerpts.** Retrieval is 0.8 s and the prompt 12 to 21 KB; the work of the
  model is in the answer it writes, and an answer of at most 6 sentences is what ADR 0048 decided
  a person is shown.

### 4. Before and after

Fifteen answers each, medians, with the range (`docs/measurements/ask-speed.md`):

|                                       | Total              | First sentence     | Requests | Rewrites |
| ------------------------------------- | ------------------ | ------------------ | -------- | -------- |
| Before (main, `claude -p`)            | 36.8 s (11.1-61.1) | 38.6 s (17.5-61.1) | 28       | 9 of 15  |
| Main, `claude -p` apart from its user | 19.5 s (4.5-31.6)  | 23.8 s (12.7-31.6) | 23       | 8 of 15  |
| After (this ADR)                      | 10.7 s (4.5-17.1)  | 5.2 s (3.4-6.0)    | 20       | 5 of 15  |

The whole answer is 3.4 times as fast and the first sentence 7.4 times. What limits it now is the
model: its first answer is 7.9 s of the 10.7, 3.4 s of it before the first piece of text. Every
other part together is under a second.
