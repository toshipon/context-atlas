---
id: adr-0189
date: 2026-12-11
---

# ADR 0189: No hash of a detected secret

- Status: proposed. The owner has not reviewed this record. It changes one sentence of
  `docs/architecture.md` ("Evidence carries the locator, revision and content hash"): evidence
  whose lines hold a detected secret has no content hash. It is flagged here for the owner.
- Date: 2026-12-11
- Builds on: ADR 0014 (the state of the last run), ADR 0078 (what a remote source lists), ADR 0099
  (the rules of the scan and what is withheld), ADR 0172 (values that changed), ADR 0188 (a document
  with a secret in the state).

## Context

A secret that is found is not written. A hash of the text it stands in was: the index held the
SHA-256 of the lines every evidence record cites, `.atlas/atlas-state.jsonl` the hash of every
document of which no record repeats the secret, of its lines, and 64 bits of the hash of every name
and word on them, and `.atlas/atlas-sync.json` the tag of every item a remote source listed, which
the trackers and the wiki make of the text. Whoever knows the rest of a line can try values for a
short secret until one hashes to it; a word that is the secret needs not even that. ADR 0188 left
the first and the last open.

`atlas doctor` failed `index-secrets` on this repository, with no secret in it. The state keeps what
a linker made of a file as text: `["KEY_HEADER",16,"sha256:e667…"]` is the name of a constant, its
line and the hash of that line. The rule `worded-value` takes a value within two words of a word
such as `key`, and took the hash for one.

## Decisions

1. **The index holds no hash of lines a secret was detected in.** `contentHash` of an evidence
   record is absent then. The text of each document that is read is looked through, whole and line
   by line, by the judgment a record is (`pipeline.ReadsAsSecret`), and for the default of a
   variable or a parameter whose name suggests a secret, which stands on another line than the name
   (`internal/pipeline/namedblock.go`). A value found so is one wherever the document says it again,
   in any case and with no word near it (decision 7).
   A range has no hash when such a value stands on one of its lines, and neither has the whole
   document.
2. **What cannot be checked by a hash is said to be that.** Reading such evidence again has an
   outcome of its own, `unverifiable`, which is neither `fetched` nor `stale`:
   - `status --verify` and a snapshot count it apart, and a confirmed record that rests on it is not
     counted as verified;
   - `status --changes` tells by the size and the time the state keeps whether the document changed,
     and of one that changed says how much of its evidence no hash can tell;
   - `inspect`, `context` and the explorer mark it (`unverifiable: true`), beside the locator;
     `impact` gives no evidence and says of none that it was checked;
   - its text is `withheld` wherever it would be quoted, as before, and `atlas summarize` does not
     send it. `atlas ask` sends the rest of such a text, as ADR 0161 decided, when the size and the
     time the state keeps say that the document is the one that was indexed. It looks for the
     secrets in the whole document again and leaves their lines out, besides those that are held;
     when it finds none on the lines, it sends nothing of them.
3. **The state holds no such hash either.** What was made of the document stays, so it is not worked
   through again and is kept when it cannot be read. The hash of its text is not kept, nor of a line
   or a range with the secret, nor a tag that is a hash. What a linker kept loses every hash that
   the linker does not also work out of the same text with the letters and digits of its secrets
   replaced: that is the hash of a secret or of a text one stands in, whichever linker it is and
   however it hashes. It loses a number so too, which may be the secret. No linker had to change how
   it hashes. The run states the hash of a line itself, so evidence a linker makes without one is
   accepted.
4. **A tag that is a hash is kept only of a text that was read and held no secret.** In its place
   stands the revision (`as-of:<revision>`), in the state and in `.atlas/atlas-sync.json` alike. A
   source that is asked for what changed lists the rest from that file, with the tag it had: the two
   are equal, and the document is not read and not new. One the source lists anew has the hash of
   its text for a tag again, and is read. `atlas index` takes such tags out of a file an earlier
   version wrote.
5. **A hash is not a value.** `worded-value` does not take `sha256:` and 64 hexadecimal digits for a
   value, except right after a word such as `password`, where a password may be kept as its hash. A
   value in that place is found as before, and so are 64 digits without the prefix. No path is
   exempt.
6. **An index of other rules is written again.** The revision of the rules is raised, so the next
   `atlas index` is a full one and says why ("the rules secrets are looked for by changed"), and
   until then `atlas doctor` fails `secret-rules` and says what to run. An index with every hash is
   still read. A build before this one does not read an index in which a hash is absent: it says
   that the index is not valid.
7. **A value the document gives as a secret is one wherever the same document says it again**
   (amended after the first version looked for values with a digit or a sign only, so that
   `password: correcthorse` left the hash of "Then say correcthorse to the guard"). One of letters
   alone is looked for as a whole word, and only when the text gives it: right after a strong word
   of a login, assigned with `=` or `:` to a name with a word of `pipeline.SecretWords`, or in a
   known form. A word that only follows a weak one ("the token is written"), a word of code or of a
   sentence (`string`, `required`, `without`), what is called (`append(`) and a user name are not.
   The hash of any value that was found is emptied in what a linker keeps, also where the masked
   text gives it.
8. **The records do not hold such a value either.** ADR 0099 accepted that a record repeats a secret
   in words that do not read as one, as the heading `## Correcthorse` does. Within one document the
   run knows the value, so it is taken out of the texts of every record made of that document. A
   record that has it in its ID, however the ID joins its words, or whose ID holds a fingerprint of
   a name with it, is left out (`secret_unredactable`). For this the text must be surer of it than
   for a hash: something joins a strong word and the value, or the value ends what is said, or a
   name with a word of `pipeline.SecretWords` is given it (with `=` or `:`, and in a sentence only
   when it holds a digit or a sign). In a file of code a name without quotes (`token: accessToken`)
   stays in the records, which hold the name itself. So does a value that only follows a weak word
   (`key: …`, `login …`): taken out there too, 9 entities of this repository, two of them files, and
   26 edges went with it.

## Consequences

- On this repository, at c528db1, 690 of 14,343 evidence records have no hash. Most of them hold no
  secret: the rules take a line for one that only reads like it, as the owner chose (ADR 0099). There
  `status --verify` says "Evidence verified: 13653 of 14343".
- Decisions 7 and 8, measured on this repository at 929e369: 713 of 14,400 evidence records have no
  hash where 707 had none, all 15,998 edges stay, and no text of a record changes. Looked for with
  no condition, the words `number`, `withheld` and `nothing` alone are on 473 more lines.
- `atlas doctor` does not look at `.atlas/atlas-words.json` or `.atlas/atlas-sync.json`. They hold
  hashes, revisions and paths and no text, so there is nothing in them that could read as a secret;
  a hash does not say what it is of. The run that writes them keeps none of a text with a secret, a
  test looks for such hashes in every file under `.atlas`, and `secret-rules` fails while the files
  are of a run with earlier rules.
- A word of a detected secret links nothing. On this repository 7 of 15,953 edges are gone: in a
  Japanese listing of one evaluation, `decision:adr-0020（ADR …` reads as a name and a password. The
  edges of every fixture are the same.
- `atlas index` no longer says that a withheld value changed when a secret was detected on its line:
  there is nothing to compare. Two snapshots still do: their keyed hash is made of the lines as they
  are read when the snapshot is written (ADR 0172), outside the index.
- `atlas ask` sends nothing of such a text when the state next to the index is missing or of another
  build: whether the document changed is then not known.
- A document of the drive with a detected secret is downloaded again by a run that lists the drive
  whole, and the commits of a merged pull request whose text holds one are asked for again.
- A document nobody reads is settled again in a run that lists its source whole. Nothing is read for
  it.
- A file with a detected secret that was written less than 3 seconds before a run, as after a clone,
  has no tag yet (ADR 0014, section 2) and no hash to compare by: the next run works it through once
  more. On a fresh clone of this repository the second run worked 532 documents through.
- A full run on this repository took 51 s where it took 45 s (one run of each, on one machine):
  every text is looked through. An update looks only through what it reads and took what it took.
- Not changed: a value that is withheld for a declaration alone (`sensitive`, `NoEcho`), under a
  name and in a form that suggest no secret, was not detected, and the hash of its line is kept (ADR
  0015, open). So is the hash of a line with a secret no rule finds. A record of another document
  that repeats the secret in words that do not read as one is stored, as ADR 0099 decided for free
  text: an update does not read the documents that did not change, so it cannot look for the values
  of one in another. The ID of a commit is kept, which is a hash of its message among other things:
  it is the name of the commit. A snapshot holds keyed hashes, and the key is in `.atlas`: one
  written there is next to its key.
- Tests that fail without these decisions: `internal/cli/cli_secret_hashes_test.go`,
  `internal/pipeline/secrettext_test.go`, `TestEvidenceWithoutAHashIsNotVerified` and `TestKeptTag`
  of `internal/core`, `TestAskSendsNoLineThatOnlyItsDocumentShowsToHoldASecret`, and
  `packages/explorer/test/unverifiable.test.ts`.
