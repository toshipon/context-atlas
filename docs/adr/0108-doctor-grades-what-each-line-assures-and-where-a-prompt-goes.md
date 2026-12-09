---
id: adr-0108
date: 2026-11-30
---

# ADR 0108: doctor grades its lines, says what each assures, and where a prompt goes

- Status: proposed. The owner asked for the change on 2026-11-30 and has not reviewed this record.
  No principle of `docs/architecture.md` changes.
- Date: 2026-11-30
- Changes: ADR 0071, decision on what doctor says of the model (the line said what the providers
  do, not where this environment sends).

## Context

Five people used atlas on the invented AWS project, the invented project of several environments
and this repository (2026-11-30, main a050975). `atlas doctor` printed `ok` on every line:

```
ok      offline  Not offline: a command given --allow-network may read a remote source or ask a model off this machine. ...
ok      model  No model is named in the environment. ask and serve ask "claude -p", summarize the provider its command line names; ...
ok      index-secrets  No secret detected
```

Two of them, twice in a row, said the model line did not answer the question they had: with this
environment, does a prompt of `ask`, `serve` or `summarize` leave this machine, and to where? The
line explained the providers. One said `ok` on `index-secrets` read as "there is no secret",
where the check is a scan by patterns. With `--json` the messages were English, as every value of
`--json` is (ADR 0019), and nothing in the document said where a prompt would go except that
English sentence.

A person deciding whether atlas may be used on a project, and one auditing it afterwards, read
doctor for what it vouches for. A line that is `ok` and does not say what it checked vouches for
more than it did.

## Decisions

### 1. Three grades

A line is `ok`, `warning` or `failed`, as before; the command line in Japanese says `ok`, `注意` and
`要対応`. What changed is which lines are which:

- `offline` is `warning` when `ATLAS_OFFLINE` is not `1`: something may leave this machine on the
  word of a command line. It is `ok` when it is `1`.
- `model` is `ok` only when nothing a prompt of `ask`, `serve` or `summarize` is sent to can be
  off this machine (offline, or the fake provider); `warning` otherwise; `failed` when the
  environment names a provider atlas does not have, since `ask` and `serve` then fail.

`failed` still makes the exit status 1, and only it does. `--json` keeps the three words as they
were, so a script that read it reads it the same.

### 2. Every line says what it assures and what it does not

Each check has two sentences, fixed by its kind: what the line vouches for when it is `ok`, and
what it does not (`index-secrets`: no text of the index matches the patterns of known secrets; not
that it holds no secret of a form the patterns do not know). The command line prints them on the
line after the check, indented, as `Shows: … Does not show: …`. `--json` gives them as `assures`
and `doesNotAssure` of each check. They are the words of atlas, written in both languages here,
not worked out from a source.

### 3. The model line says where a prompt goes

The line answers for the environment of this run, for each of `ask`, `serve` and `summarize`: a
prompt goes nowhere, to a program of this machine, or off this machine to an address, and whether
`--allow-network` is needed for it to be sent. The address is the scheme and the host that
`agenthttp.Planned` gives a dry run (ADR 0085); a variable is named, never its value, and the
program `ATLAS_MODEL_COMMAND` names is not shown. With no provider named, `ask` and `serve` use
`claude -p`, a program of this machine that sends the prompt to a model off it; `summarize` sends
nothing until its command line names a provider. With `ATLAS_OFFLINE=1` the line says that nothing
is sent by any of them.

`--json` gives the same under `sendsTo` of the check: one member per command, with `kind` (`none`,
`command` or `external`), `to` (the address or the program, when atlas may name it) and
`needsAllowNetwork`. A script decides from those, not from a sentence.

### 4. A build checked against a SHA256SUMS

atlas is not signed and not published (docs/security-summary.md). Who receives a binary can check
it against a SHA256SUMS they received by another way: `atlas doctor --verify-build <SHA256SUMS>`
adds a line `build` that is `ok` when the SHA-256 of the running program is one of the file and
`failed` otherwise, and, with `--snapshot <file>`, a line `snapshot-build` that says the same of
the build a snapshot records (`tool.build`, ADR 0077). Nothing is signed and nothing is fetched:
the file is read where the caller says, and only its lines of a hash and a name.

## Consequences

- A default environment prints two warnings: not offline, and a model that may be off this
  machine. Both are true, and neither changes the exit status.
- The recorded outputs of the command line change for every invocation of doctor; they are
  recorded again in the same commit.
- A new check needs its two sentences; `TestEveryCheckOfDoctorSaysWhatItAssures` fails without
  them.
