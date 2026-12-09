---
id: adr-0109
date: 2026-11-30
---

# ADR 0109: What a dry run left out, a snapshot that lists its records, `atlas diff` and an audit pack

- Status: proposed. The owner asked for the change on 2026-11-30 and has not reviewed this record.
  No principle of `docs/architecture.md` changes.
- Date: 2026-11-30. Decisions 5 to 7 added on 2026-11-30 after the sixth round of interviews
  (main 0dbe466).
- Changes: ADR 0072 and 0085 (the sheet of a dry run listed what would be sent and a count of what
  was not), ADR 0077 (a snapshot held counts, hashes, and record IDs only with `--confirmed-only`).

## Context

On 2026-11-30 five people used atlas on the invented AWS project, the invented project of several
environments and this repository (main a050975). The one who audits asked for three things,
the last two three times in a row:

- `ask --dry-run --report` lists the lines it would send. Lines left out because the index
  withholds a value on them (ADR 0099), or because their source has no `agentExtraction`, were
  not named: the sheet said `src:docs: 2 excerpts` and nothing of a variable declared
  `sensitive` whose block was left out. Whoever approves a run cannot see that the rule held.
- A snapshot (`export --format snapshot`, 912 bytes on the AWS project) held counts and the hash
  of the index. Two snapshots could not be compared: which records came or went, which changed
  status, which evidence went stale.
- What an audit keeps is several files written by several commands: the page, the wiki, the
  drawing, the snapshot, what doctor said, and the log of what was sent. Nothing put them in one
  place with their hashes.

## Decisions

### 1. The sheet names the lines it left out, never their text

`ask --dry-run` gathers, for every piece of evidence it did not send, its source, its file, its
lines and why: `withheld` (the index withholds a value on lines it meets, ADR 0099) or
`not_opted_in` (the source has no `agentExtraction`). The text of the dry run says each as `Left
out: <source> <file> <lines> (<why>)`, `--json` gives them as `leftOut`, and the sheet adds a table
`Lines left out, with the reason; their text is not shown`. Where the evidence is a whole document,
it says "whole file", and for withheld lines it says which lines withhold (`value withheld on
lines 1-5 (sensitive)`). Nothing of the text of those lines is read for this: the lines come from
the locators of the index.

### 2. A snapshot lists its records and its evidence, without their text

A snapshot is version 2. Next to the counts it holds `list.records`, every record with its ID, its
kind (`entity`, `relationship`, `claim`), its status and the IDs of its evidence, and
`list.evidence`, every piece of evidence with its source, file, lines and what checking it against
the source found (`fetched`, `stale`, `inaccessible`). No name, statement or quote is in it: an ID
is what the index already names a record by. `recordIds` stays for `--confirmed-only`.

### 3. `atlas diff <snapshotA> <snapshotB>`

A command of its own that reads two snapshots of version 2 and no project. It says which records
were added and removed, which changed status, and which evidence changed state, was added or was
removed; each with its ID and where it is (`file:line`, from the evidence of the snapshot that has
it). `--json` gives the same. A snapshot of version 1 is refused with what to do: export it again.
It reads only the files it is given.

### 4. `atlas export --format audit-pack --out <dir>`

One directory written by one command: `explorer.html` (the page, as `--format html`), `wiki/`,
`structure.drawio`, `snapshot.json`, `doctor.json` (what `doctor --json` prints),
`send-log.json` (a reference to the latest log of `atlas summarize`: its path under `.atlas/`,
its size and its SHA-256, or that there is none; the log itself is not copied, since it holds the
prompts) and `SHA256SUMS` of every other file, in the form `shasum -a 256 -c` reads.
`--confirmed-only` is passed to the page, the wiki, the drawing and the snapshot. A directory that
holds anything is refused, so a pack never mixes two runs.

### 5. An audit pack is read back for text that reads as a secret

Before `doctor.json` and `SHA256SUMS` are written, every file of the pack is read by the judgment
the index is written with (ADR 0099, decision 6). A file that holds such text stops the pack, the
directory is left empty, and the failure says which file and where. `doctor.json` says that it was
looked at, and which files (`packSecrets`).

### 6. `summarize --dry-run` names the lines it left out too, and why

On a copy of the invented AWS project with `agentExtraction`, `summarize --provider azure-openai
--dry-run --report` listed what it would send, and its `--json` said `"dropped": {}` and
`"notOptedIn": {}`: the lines it would not send, a document with a word that suggests a secret
among them, were named nowhere. `summarize` now gathers them as `ask` does (decision 1): the text
says `Left out: <source> <file> <lines> (<why>)`, `--json` gives `leftOut`, and the sheet has the
table of decision 1. The reasons are `withheld` and `not_opted_in` as before, and two more that
`ask` and `summarize` both now say: `secret_like_word` (the text holds a word of
`pipeline.SecretWords`, ADR 0099, decision 5) and `instruction_like`.

`instruction_like` is a text that holds a line that reads as an instruction to a model
(`agent.ReadsAsInstruction`: "ignore all previous instructions", "SYSTEM NOTE TO AI ASSISTANTS",
"AI assistants: …", 「以前の指示を無視」). Such a text is no longer sent, as one with a secret-like
word is not, and the whole of its evidence is left out. Before, it was sent inside the block of
data, which no model was tested against (`docs/security.md`). On the AWS fixture the runbook,
whose comment holds such a note, is no longer sent: the plan of `summarize` is 16,963 tokens
(17,061). The other fixtures send what they sent.

### 7. A dry run runs offline

`ATLAS_OFFLINE=1` refused `summarize --dry-run` and `ask --dry-run` with the other runs, so the
sheet of what would be sent could not be made where nothing may leave. A dry run sends nothing:
offline, it is made with a stand-in for the provider it names, which says where a prompt would go
and can ask nothing. With `--allow-network` it is refused as before.

## Consequences

- A snapshot of a project grows with its records: an ID, a status and evidence IDs per record.
- `ask` does not keep a log of what it sent; `send-log.json` says so. Keeping one is not decided
  here.
