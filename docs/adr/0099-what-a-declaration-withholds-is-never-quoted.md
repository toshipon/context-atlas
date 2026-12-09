---
id: adr-0099
date: 2026-11-30
---

# ADR 0099: What a declaration withholds is never quoted

- Status: proposed. The owner asked for the change on 2026-11-30 and has not reviewed this record.
  It extends two sentences of `docs/architecture.md` (Terraform: "the lines on which a value or a
  comment is withheld are never quoted", said of variable files only; and what a linker adds),
  flagged here for the owner. No other principle of that document changes.
- Date: 2026-11-30. Decision 5 added on 2026-11-30 by the owner's decision; it replaces the
  exception for a mention in decision 1. Decision 6 added on 2026-11-30 after the sixth round of
  interviews (main 0dbe466); it extends the sentence of `docs/architecture.md` on what is never
  stored to the free text of a record, flagged here for the owner. Decision 7 added on 2026-12-03
  after the seventh round of canaries; it extends the same sentence to secrets known by their form
  alone and to the description of what is declared sensitive, flagged here for the owner. Decision 8
  added on 2026-12-03 after the eighth round of canaries; it extends the same sentence to a value
  near a word such as login, user, pass or key, and makes every command that reads an index refuse
  one that holds a secret, flagged here for the owner. Decision 9 added on 2026-12-03 after the ninth
  round of interviews; it makes the lines a text is quoted and sent without one judgment, and lets a
  line that names code and gives no value be quoted and sent (decision 5 withheld it for the word),
  flagged here for the owner.
- Changes: ADR 0095, decision 2 (only the lines of a file of values were withheld) and the item
  it left open; ADR 0015, decision on module calls (what a call gives a module was stated by the
  extractor).

## Context

ADR 0095 kept the lines of a file of values out of every quote where the index withholds a value.
It left open what it found next to it: in a Terraform file, the default of a variable declared
`sensitive` was withheld by the index (`var.db_password has a default, withheld because the
variable is sensitive.`), and the lines of the block were quoted all the same to a source given
`agentAccess`, and sent to a model by `ask` and `summarize` for one given `agentExtraction`.

Reproduced with an invented project (`TestAValueDeclaredSensitiveReachesNoOutput`): a variable
declared sensitive with a default on one line and one in a heredoc, an output declared sensitive
with a literal, a parameter of CloudFormation declared `NoEcho` with a default, a parameter file
and a stack that set it, a stack whose template is not in the source, and a call of a module of
the source that gives a variable the module declares sensitive. None of the values has the form of
a secret the scan of the pipeline knows. Before this change every one of them was in what
`context --evidence-text` printed, in the explorer file, in what `atlas export` wrote as a page, a
wiki and a snapshot, in what the tool `context` of `atlas mcp` returned, and in the prompts a
model was sent. `ask --dry-run --report` held none: it lists lines, not their text.

The call of a module was worse: the value it gave was in the index itself and in what the run
remembers (`setup_phrase is "..."`). Whether a variable is sensitive is said where the module
declares it, another document, and an extractor reads one document.

## Decisions

### 1. The lines on which the index withholds a value or a comment are never quoted

Wherever text behind evidence is quoted or sent (`context --evidence-text`, the explorer and
`atlas export` with evidence text, the tool of `atlas mcp`, `ask`, `summarize`), evidence whose
lines meet the lines of a claim that withholds is `withheld` with the reason `value_withheld`, in
every document of Terraform and of CloudFormation, not only in files of values. A claim withholds
when it says that a value is not stated because a declaration says so or because it cannot be
told: a variable or an output declared `sensitive`, a parameter declared `NoEcho`, a value of a
file of values or of a parameter file whose declaration is sensitive or not known, a value a stack
gives where the template withholds it or is not read, an argument of a call as in decision 2, a
value under a name that suggests a secret, and a comment that is not repeated.
`terraform.Withholds` and `cloudformation.Withholds` say which claims those are, from the
sentences their extractors and linkers write; the command line asks them and nothing else.

A value withheld because it mentions a secret-like name (`"Key Vault Secrets User"`) is not one of
them: the mention is a word, not a declaration, and withholding its lines took a whole resource
block out of the explanations of two fixtures. Its lines were quoted, redacted by the scan, until
decision 5, which withholds them for the word.

The lines of a block withheld this way are the whole block where the claim cites the block: the
default of a variable is cited by the block that declares it, so its description is not quoted
either. The index still states the description.

### 2. What a call gives a variable of a module of the source is stated by the linker

The extractor states nothing of the value of an argument of a call whose module is a directory of
the source, nor of what the value holds, nor a comment next to it. The linker states it, under the
same IDs and in the same words, when the module declares the variable and no declaration of it is
sensitive. Otherwise the value is `withheld because the module declares that variable sensitive`,
or `not repeated here` because the module declares no variable of that name or a Terraform file
of the source could not be read; its entries say the same, and a comment next to it is located and
not repeated. A value that only points elsewhere (`var.x`, `data.….value`) is stated wherever it
is given: it names where the value comes from and is not the value. The text of the call is read
again in every run and nothing of it is kept, as for a file of values.

### 3. What a model wrote before is shown without what these lines held

An explanation kept by an earlier `summarize` may cite lines that are now withheld. Every place
that shows what a model wrote (the explorer, `export --format wiki`, the map of features) and
`summarize` when it keeps the explanations of the other language reads them through one function
that leaves out each sentence citing such lines; the count of what was dropped says so.

### 4. The explorer says it in Japanese

A record that withholds a default, an output or a `NoEcho` default is shown in Japanese by a
pattern of its own, and an argument of a call by the reasons of ADR 0096, which this adds to: "…の
既定値は示しません。変数が sensitive と宣言されているためです。", "…の値は示しません。モジュールがその変数を
sensitive と宣言しているためです。" (`JAPANESE_PATTERNS`, `WITHHELD_BECAUSE`, ADR 0037).

### 5. A line that holds a word that suggests a secret is never quoted and never sent

Added on 2026-11-30 by the owner's decision. It extends the sentence of `docs/architecture.md` on what is never quoted (Terraform), flagged here for the owner. A value that no declaration withholds was still quoted
when its line said what it was: `The staging Password is ... Hunter-Shaped-71x` in a document, `Ask
ops for the API-Key ...`, `connection_string = "Server=db;Password=..."` in a setting whose name
suggests nothing. The scan redacts a secret of a form it knows, and these have none.

So a text read behind evidence that holds a word of `pipeline.SecretWords` (password, passwd, pwd,
secret, token, api_key, access_key, private_key, credential; in any case, with `_` standing for
`_`, `-` or nothing, so `API-Key` and `apikey` are `api_key`) is treated as the lines of decision 1:

- it is not quoted: `context --evidence-text`, the explorer and `atlas export` with evidence text and
  the tool `context` of `atlas mcp` list it as `withheld` with the reason `secret_like_word`, "it
  holds a word that suggests a secret", and `atlas explore` says how many were withheld so apart
  from those of a source that is not authorized;
- it is not sent: `ask` and `summarize` leave it out of the excerpts, so a dry run and its report do
  not list it either;
- it keeps no words for search (ADR 0102); the file of words is of version 2, so one an earlier
  version wrote, which may hold the words of such a text, is read as no words;
- a sentence a model wrote before whose text or quote holds such a word is not shown
  (`shownExplanations`, decision 3).

The word is looked for in the text itself, when it is read: the index holds no text and is not
changed by this decision. A line that holds such a word and no secret ("the token budget", "the
Key Vault Secrets User role") is withheld all the same: the owner chose that over a value that is
quoted. The evidence is withheld whole, as in decision 1: a section of a document that holds the
word in one of its lines is not quoted.

`pipeline.SecretWords` is the one list. The readings of Terraform and of CloudFormation make the
rule of a name that suggests a secret and of a comment that reads as if it gave one from it, so the
reading of Terraform now takes `api-key`, `apikey` and `private-key` for such names as the reading
of CloudFormation did, and both take `pwd` as their rule for comments did. In the module-instances
fixture one value more is withheld for its name (`"${var.name}-api-key"`).

What it costs, on this branch (`go test ./internal/integration`, the golden documents written again
with `-update`): the built indexes of the AWS, code and research fixtures, and every measure of ADR
0056, do not move. What a model is sent does: the plan of `summarize` of the module-instances
fixture sends 72,964 tokens (73,803), 46,925 in the components (47,764): the module
`key_vault_secret`, its call and the role assignment that names "Key Vault Secrets User" are not
sent, 710 tokens fewer for `key_vault` and 129 for `role_assignment`. The explanations the fake
writes of the multi-cloud fixture lose the sentence about that role assignment in each language
(198 proposed, 149 kept; 199 and 150), and those of the big-picture fixture the Japanese one. The
recorded outputs of the command line differ in 3 of the 1,945 steps, all of the scenario of errors,
whose decision record holds `token` and `password`: its `context --evidence-text` lists 3 texts as
withheld for the word, and `explore --evidence-text` quotes 7 texts in place of 11.
`TestALineWithASecretLikeWordIsNeitherQuotedNorSent` and
`TestAnExplanationThatQuotesASecretLikeWordIsNotShown` hold it.

### 6. Free text that reads as a secret is not stored, and every output is checked by the same judgment

Added on 2026-11-30. Decisions 1 to 5 hold for the lines of a document and for values; they did not
reach the words a source gives a record of its own. Reproduced on a copy of the invented AWS
project (main 0dbe466) with `variable "db_password" { description = "Master password
CANARY-PW-9f3a1c77" ... sensitive = true }` and `description = "Use api_key CANARY-DESC-KEY-99 to
reach"`: both canaries were in `.atlas/atlas-index.json`, `.atlas/atlas-state.jsonl`,
`.atlas/explorer.html`, the `explorer.html` of `atlas export --format audit-pack` and the
`description` of `atlas search db_password --json`, and `atlas doctor` said `ok index-secrets No
secret detected`. The scan knew no form in them, and decision 5 looks at lines quoted, not at a
description stored.

- **One judgment.** `pipeline.ReadsAsSecret` says whether a text reads as if it gave a secret: a
  secret of a form the scan knows, or a word of `pipeline.SecretWords` and a value after it. After
  `=`, `:` and a space, "is", "was" or "to", a value is anything of six characters or more, as the
  rule for comments of Terraform and CloudFormation had it: "the password is changeme" reads as a
  secret. After a space alone, it is a word of six characters or more that holds a digit or a sign
  other than `-`, `_` and `.`. A reference, a placeholder, the marker of the scan and an ARN are no
  value. So "Master password Inv3nted-77" and "use api_key Abc-12 to reach" read as secrets, and so
  does "DbPassword is declared with Type String", which gives none: as decision 5, a text that
  gives no secret is withheld rather than one that does is shown (the owner's decision of
  2026-11-30). "Password of the database", "the token budget" and "MasterUserPassword of OrdersDb"
  do not. The readings of Terraform and CloudFormation ask it of a comment, in place of the rule
  each had.
- **At the boundary of the index.** `pipeline.RedactSecrets`, which every record passes before the
  index and what the run remembers are written, writes the free text of a record whole when it
  still reads as a secret after the known forms are redacted: the description of an entity becomes
  "The description is not shown: it reads as if it gave a secret." (in Japanese
  「説明は秘密らしいため出しません。」), and a name of an entity, a statement of a claim, a summary of
  evidence or a description of a source "The text is not shown: it reads as if it gave a secret."
  (「秘密らしい文のため出しません。」, pattern `withheld-description` and `withheld-text`, ADR 0037). A
  known form keeps the marker `[redacted]` in place, as before: what it removes is the secret
  alone, and the recorded outputs of ADR 0010 are not changed. A document whose records hold such
  text is not remembered (`.atlas/atlas-state.jsonl`), and neither is what a linker kept that holds
  it. An identifier is not judged by words: only a known form drops a record, as before.
- **Every output.** What is not in the index is in no output built from it: the explorer, every
  format of `atlas export`, `search`, `inspect`, `context`, the tools of `atlas mcp`, `ask` and
  `summarize`. An index an earlier version wrote is found by `ScanForSecrets` when it is loaded,
  which now asks the same judgment, so `explore`, `export`, `mcp` and the others refuse it until
  `atlas index` writes it again. `TestFreeTextThatReadsAsASecretReachesNoOutput` holds all of them
  to six canaries: two descriptions of Terraform, one of a variable declared sensitive, a
  Description of a CloudFormation parameter, a comment and a heading of a document.
- **doctor.** `index-secrets` reads the index and `.atlas/explorer.html` (its data document) by the
  same judgment, and says `failed` ("要対応") with where: `.atlas/atlas-index.json: entity
config:infra/var.db_password (description)`, `.atlas/explorer.html: config:infra/var.db_password
(description)`; never the text.
- **The audit pack** is read back before `doctor.json` and `SHA256SUMS` are written: the data of
  the page, every string of a JSON file, the labels of the drawing and every line of the wiki. A
  file that holds such text stops the pack, which leaves the directory empty, and the failure says
  where. `doctor.json` says what was looked at (`packSecrets`).
- **An index written before this decision** may hold such text. The next `atlas index` writes it
  without it, whatever the run remembered (`TestDoctorFindsFreeTextThatReadsAsASecretAndTheNextIndexRemovesIt`);
  `docs/security-summary.md` asks for every index of an earlier version to be written again.

What it costs: the built indexes of thirteen of the fourteen fixtures, the explorer documents of
the golden files and the measures of ADR 0056 do not move (`go test ./internal/integration`, and
the explorer documents compared as they are). In the CloudFormation fixture four claims are
written as "The text is not shown": the declaration of `Parameters.DbPassword` in two templates,
the condition of `Outputs.DbSecretArn` and the name it exports. They give no secret; they hold the
word and a value after "is". One condition fewer is stated (5 of 6) and the query
`prod-hanabi-db-secret-arn` no longer finds its entity in the first five (19 of 20;
`docs/measurements/cloudformation.md`). The recorded outputs of the command line differ in 93 of
1,945 steps: the 28 of `doctor` say what `index-secrets` assures in other words, and those of
`explore` and `export` the size and the hash of the explorer file, whose table of Japanese
sentences grew. A comment such as "the password is changeme", unquoted, is not repeated, as
before; quoted, the scan redacts it as before.

### 7. A secret known by its form is withheld whatever word stands near it, and judged in one place

Added on 2026-12-03 after the seventh round of canaries, which were put into copies of the invented
AWS project and of the multi-environment fixture, and reproduced here with an invented project
(`shapedSecretsProject`): secrets that no word of `pipeline.SecretWords`
names: `Bearer` and a token of three parts, a `ghp_` token shorter than 36 characters, an
`AccountKey=` of a connection string, `Authorization: Basic …`, `login admin/…`, the `sig=` of a
shared access signature, an access key ID of 21 characters, the description `Primary key: …` of an
output declared `sensitive = true`, and the default `Bearer …` of a variable. Each was in the index,
in what the run remembers, in the explorer, in `search`, `context`, `inspect`, the tools of `atlas
mcp`, every format of `atlas export`, the audit pack and the snapshot. Lines that held a word were
withheld; the judgment of `ask` left out a line the index kept, because each place asked its own.

- **The forms.** The table of rules of `internal/pipeline/secretscan.go` is the one place a form is
  written. It now knows a token of two or three parts that starts with `eyJ`; `ghp_`, `gho_`,
  `ghu_`, `ghs_`, `ghr_` and `github_pat_` with 16 characters or more; `AccountKey=` and
  `SharedAccessKey=`; `SharedAccessSignature` and `sig=`; what an `Authorization` header carries,
  and a value of `Basic` or `Bearer` that holds a digit or a sign; any block of PEM that holds a key
  (`BEGIN … KEY`, not only a private one); `login user/password` whose password holds a digit or a
  sign, and `user:password@host`; an access key ID of 20 characters or more; and a run of 24
  letters, digits, `+`, `_` or `-` that mixes at least two capitals, two small letters and two
  digits, holds `_` or `-` at most once in twelve characters, and has four bits of entropy a
  character or more (`high-entropy`). A broad rule (`high-entropy`, `user:password@host`) does not
  add a match where a narrower one already found it. A hash in hexadecimal, a UUID, a path, a key
  made of a sentence and a name in camel case are not taken; some text that is no secret is, which
  the owner chose ("誤って伏せる行が出てもよい").
- **One judgment.** `pipeline.ReadsAsSecret` (a form, or a word and a value) judges what is stored:
  the boundary of the index and what the run remembers, doctor, the audit pack, and every output
  built from the index. `pipeline.SuggestsSecret` (a word, or `ReadsAsSecret`) judges a text read
  behind evidence: `context --evidence-text`, the explorer and `atlas export` with evidence text, the
  tools of `atlas mcp`, the words kept for search, and what `ask` and `summarize` send. A text that
  holds a secret of a known form is now `withheld` (`secret_like_word`) where it was quoted with the
  marker. `ask` leaves out the lines `pipeline.SecretLines` names: those of `SuggestsSecret`, and every
  line a secret of a known form spans (the lines of a key in PEM between its first and its last).
  The reason a dry run and a sheet give is "holds a word or a form that suggests a secret".
- **What is declared sensitive.** The description of a Terraform variable or output declared
  sensitive, and of a CloudFormation parameter declared `NoEcho`, is not stored: the entity says
  "The description is not shown: what it describes is declared sensitive." (in Japanese 「説明は出しま
  せん。sensitive と宣言されているためです。」, pattern `withheld-sensitive-description`).
- **doctor.** `index-secrets` reads the index, `.atlas/atlas-state.jsonl` (line by line),
  `.atlas/explorer.html` and `.atlas/atlas-explanations.json` by `ReadsAsSecret`. Found, it says
  `failed` with how many places and where (an ID and a field, or a line), never the text. Not found,
  it no longer says "No secret detected": it names the files read, every rule looked for, and what is
  not looked for. `atlas doctor --scan <file|directory>` reads what an export wrote (a snapshot, a
  page, a drawing, a wiki, a pack) the same way, as the check `export-secrets`, and asks for it to be
  written again with `atlas export`: a snapshot or a page an earlier version wrote is found so.
- **The run after an earlier index.** The index before a run, which an earlier version may have
  written, is read by `pipeline.RedactSecrets` before the values it stated are compared with the
  new ones: otherwise the value of a setting before (`values.from`) wrote the secret of the earlier
  index into what the run remembers and into the explorer, which a run of the binary on a copy of
  the AWS fixture found (`TestTheRunAfterAnEarlierIndexDoesNotSayItsSecretAsTheValueBefore`).
- **The audit pack** still stops and leaves its directory empty when a file of it reads as a
  secret, and says that `--force` writes it all the same; with `--force`, `doctor.json` says
  `packSecrets` `failed` and where. Its message names the rules looked for. `--force` is refused for
  any other format.

`TestASecretKnownByItsFormReachesNoOutput` holds every output to fourteen canaries built at run
time; `TestASecretIsKnownByItsForm` and `TestAKeyMadeOfASentenceIsNoSecret` hold the rules;
`TestDoctorNamesTheRulesAndFindsWhatAnEarlierVersionWrote`,
`TestDoctorFindsASecretInAFileAnEarlierExportWrote` and `TestAnAuditPackWithASecretNeedsForce` hold
doctor and the pack.

What it costs: `redactText` of the recorded vectors differs for 174 of 1,500 generated inputs
(`-accept-vectors`), all made of credential-like pieces: 101 found by `high-entropy`, the others by
the longer GitHub tokens and access key IDs and `user:password@host`. The built indexes of the
fixtures and the measures of ADR 0056 do not move. The data document of the Azure fixture says the
new sentence for the two variables declared sensitive that have a description
(`azure.data.json`). The recorded outputs of the command line differ in 69 of 1,945 steps: those of
`doctor`, which says what `index-secrets` read and looked for; `help` and the usage of `export` and
`doctor`, which name `--force` and `--scan`; the size and the hash of the explorer file, whose table
of Japanese sentences grew; and `explore --evidence-text` of the scenario of errors, which says
"a word or a form". `TestEvidenceTextInTheExplorer` and `TestAToolWithholdsASecretInWhatItQuotes`
now expect a text with a known form to be withheld, not quoted with the marker.

### 8. A value near a word of a login is a secret, and every command refuses an index that holds one

Added on 2026-12-03 after the eighth round of canaries, put into copies of the invented AWS project
and of the multi-environment fixture, and reproduced here with an invented project
(`wordedSecretsProject`): `login: svc / …` and `login svc / …`, `user svc pass …`, `ID svc, PW …`,
`svc:…`, `ユーザー svc、パスワード …`, `pass=…`, `… is the root passphrase`, `ssh svc@host with …`,
`x-functions-key …`, `key` and sixteen characters, and a secret access key of AWS of 40 characters
with no word near it. None was of a form decision 7 knows or after a word of `pipeline.SecretWords`,
so each was in the index, what the run remembers, the explorer, every format of `atlas export`, the
audit pack, the snapshot, the tools `search` and `context` of `atlas mcp`, and the prompt of `ask`
(sent to a local command that kept its standard input). With a secret planted in the index, `ask` and
`export` refused it and `search`, `context`, `inspect`, `impact` and `atlas mcp` returned it; `doctor`
said `ok index-secrets` alone; a signature of a SAS changed alone was not in `atlas diff`, since both
snapshots said `sig=[redacted]`.

- **The forms.** The table of `internal/pipeline/secretscan.go` gains five rules. `worded-value`: a
  word of six characters or more within two words after a word of a login, on the same line and in the
  same sentence, the words separated by `:`, `,`, `、`, `=` or a space (a `/` alone separates too; a
  word that holds `/` is a path or an ID, neither a word nor a value). After a strong word (password,
  passwd, pwd, pw, pass, passphrase, passcode, パスワード, 暗証番号, 暗証, 合言葉) any such word is taken;
  after a weak one (login, logon, user, username, userid, id, secret, key, apikey, token,
  credential(s), ユーザー, ユーザ, ログイン), which names and prose say often, only one that holds a digit
  or a sign. A word is matched whole or as a part of a name (`db_password`, `x-functions-key`). The name
  of a record or of code (`aws_db_instance.orders`), a UUID, the key of an issue (`ORD-60`), a tag of a
  CloudFormation function (`!ImportValue`), a reference and the marker are no value, and a member of
  JSON named `"key"` or `"id"` names a record. `value-before-word` (`… is the root passphrase`),
  `ssh-with` (`ssh svc@host with …`), `colon-pair` (`svc:…` standing alone, whose password mixes
  capitals, small letters and digits) and `base64-40` (36 to 44 characters of base64 with `/` or `+`,
  two capitals, two small letters, a digit and four bits of entropy a character). The four that go by a
  word are rules of prose: an identifier, a reference or a path is judged by a form only, so they drop
  no record. What one of them finds in a description, a name, a statement or a summary writes it whole,
  as decision 6 does. Some text that is no secret is taken for one; the owner chose that
  ("誤検出は許容").
- **The version of the rules.** `pipeline.SecretRulesVersion` is made of every rule, every word list and
  a revision raised when what a rule finds changes in code. What the run remembers keeps it
  (`secretRules`); a run whose memory was written by other rules works everything through ("the rules
  secrets are looked for by changed"), and `doctor` says `failed` (要対応) as the check `secret-rules`:
  `Run "atlas index --full" to write it by these.` (「atlas index --full で再 index してください。」).
- **One refusal.** `openIndex`, which every command that reads an index calls, scans what it loaded by
  `pipeline.ScanForSecrets` and refuses an index that holds a secret with the error of `ask`
  (`secret_detected`, `The index holds a detected secret. Run "atlas index" again.`): `search`,
  `inspect`, `context`, `impact`, `quiz`, `features`, `explore`, every format of `export`, `summarize`,
  `ask`, `serve` and the tools of `atlas mcp` alike. The checks each command made are gone. `doctor`
  reads the index without the refusal, to say where.
- **What doctor says.** `index-secrets` no longer says `ok` with no scope: "Nothing found within the 23
  rules in <files>: <rules>. Outside them, for example: a value of words alone with no label before it
  ("correct horse battery"), a random string shorter than 24 characters with no label near it
  ("Xk9pQ2Lm"), a value split over two lines, and a value in a file atlas did not write."
  (「…は、規則 23 件の範囲で検出なし（…）。対象外の形（例）：…」). `export-secrets` and `packSecrets` of an
  audit pack say the same, and `doctor.json` holds `secret-rules`. `doctor.json`, which holds doctor's
  own words, the names of rules and IDs, is judged as an identifier is, by a form only.
- **A value redacted in place that changes.** A value of a setting whose statement holds the marker is
  withheld in a snapshot as a value a declaration withholds is (ADR 0172): the keyed hash of its lines,
  never the value or the marker. `atlas diff` says it changed (`withheld: true`, 「… の値は非公開で
  変わりました」, and the explorer the same).
- **What ask sends.** The sheet of `ask --dry-run --report` holds a section of the text of every excerpt
  as it would be sent, of a source of this machine only; a line the judgment left out is empty. A line
  that no rule takes for a secret but that holds a word near which the scan looks (but the words of a
  person: user, id, ユーザー), or that is next to a line left out for a secret, is left out too, as
  `needs_review` ("near a word of a secret; needs a look, not sent", 「秘密の語に近いため要確認（送り
  ません）」).
- **What index says.** `Secrets redacted: N, by rule: <rule> <count>, …` and `Where they were: <kind> <ID>
(<field>), …` for the first five (「秘密を伏せた所：N か所。規則：…」「伏せた場所：…」), in place of "(see --json
  for where)". In Japanese, the command line and the sentences of records in the explorer say the marker
  as 「[伏せ字]」: it is atlas's word, not the source's.

`TestAValueNearACredentialWordReachesNoOutput` holds every output, `impact` among them, to twelve
canaries built at run time; `TestAValueNearACredentialWordIsASecret` and
`TestAnIdentifierIsNotJudgedByAWordNearIt` hold the rules; `TestEveryCommandRefusesAnIndexThatHoldsASecret`,
`TestDoctorSaysTheScopeOfTheRulesAndWhenTheyChanged`, `TestARedactedValueThatChangesIsSaidToHaveChanged`,
`TestTheSheetOfAskSaysTheLinesItWouldSend` and `TestIndexSaysWhereSecretsWereRedacted` hold the rest.

What it costs: the built indexes of the fixtures, their explorer documents and the measures of ADR
0056 do not move. `redactText` of the recorded vectors differs for 38 of 1,500 generated inputs and
`safeText` for 3 of 500 (a cut no longer goes between a word and its value), and the generated
projects for 16 of 250 (`-accept-vectors`), all made of credential-like pieces. The recorded outputs
of the command line differ in 94 of 1,819 invocations: 28 of `doctor`, which says what
`index-secrets` covers and adds `secret-rules`; 1 of `index`, which says where it redacted; and 65 of
`explore` and `export`, the size and the hash of the explorer file. The judgment of `doctor` and the
pack found, before it was narrowed, a value in what the run remembers (`"key":"ORD-60"`,
`["vpc_id",false]`) and in the names of records: hence the names, the keys of issues, a `/` and a line
being bounds of a value.

### 9. One judgment of the lines of a text, a value on the lines after its word, and what is said of the rules

Added on 2026-12-03 after the ninth round of interviews, reproduced here with invented projects
(`splitValueProject` and the others of `internal/cli/cli_secret_gaps_test.go`).

- **What was found.** A document said "社外秘のキーは次の通り。" and gave two short values, each alone on
  the next lines. `ask --dry-run --report` listed both in the text it would send, while `context
--evidence-text`, `atlas export` and the tool `context` of `atlas mcp` withheld the section: `ask`
  judged each line by `pipeline.SecretLines` and `NearSecretWord`, the others the whole text by
  `pipeline.SuggestsSecret`, and the line after one to look at was neither. A value withheld from the
  index that was changed, and indexed again, was in no `atlas diff` of the snapshots before and after:
  decision 8 gave a hash to the value of a setting only, not to a description the scan redacted in
  place, a statement it wrote whole or a line of a document that is never quoted. An index written by
  other rules for secrets was said by `doctor` alone; `status`, `search`, `context` and `ask` read it
  without a word. The refusal of an index that holds a secret did not say where. In the dry run of a
  question about atlas itself, `ask` left out more than ten lines of `internal/cli/ask.go` and eleven
  of `AGENTS.md` for a word that was a part of a name of code (`askSecret`, `secretscan`). Nothing
  said what a rule of `doctor` (`worded-value`) looks for.
- **One judgment.** `pipeline.HeldLines` says which lines of a text read behind evidence are held, and
  for which word or rule; `ask` leaves those lines out of what it sends (ADR 0161), and every output
  that quotes a text or sends it whole (`context --evidence-text`, the explorer and `atlas export`
  with evidence text, the tools of `atlas mcp`, `summarize`, the words kept for search) withholds a
  text that has one that may give a value (`pipeline.WithholdsText`): a line that suggests a secret,
  a line next to it, and a value alone after a word. `SecretLines` and `NearSecretWord` are gone;
  `SuggestsSecret` judges what a model wrote. A line held only for a word near which the scan looks
  ("the login screen"), which gives no value, is left out of what `ask` sends as `needs_review` and
  does not withhold the whole text, as before.
- **A value on the lines after its word.** The lines after a line held for a word that hold a value
  alone (one to three words of letters and digits, no sign) are held too, as `needs_review`. `キー`
  is a word near which a line is looked at (not a rule of the scan: what the index holds does not
  change, nor `SecretRulesVersion`).
- **A name of code.** A word of `pipeline.SecretWords` that is a part of a name (`askSecret`,
  `secretscan`, `db_password`, `pipeline.SecretWords`; a name that holds a digit, such as
  `Secret2024`, is taken for a value), on a line that gives no value, is no reason:
  the line is quoted and sent. A line gives a value when, but for such names, it holds a literal in
  quotes of six characters or more or a word after `=` or `:` with a digit or a sign, neither a
  reference (`var.`, `data.`, `!Ref`, `${…}`) nor a path. A word alone, in quotes or plural, is prose
  and still held: the owner's choice of a line withheld wrongly over a value that is quoted holds for
  every line that gives a value. A weak word written as the first word of a proper name (`Key
Vault`) is a part of the name, and a member of JSON named `"key"` or `"id"` names a record, as in
  the scan. The reason of a line left out names the word or the rule (`"word": "token"` in JSON,
  "holds a word or a form that suggests a secret (token)", 「secret らしい語か形を含む：token」); never
  the text.
- **A withheld value that changes.** A snapshot lists, for a record whose text the scan wrote whole or
  redacted in place, and for the first record of each evidence of lines whose text holds a line that
  may give a value that no record listed stands for, `withheldHash`: an HMAC-SHA-256 of the hashes of
  its evidence keyed with `.atlas/snapshot-key` (ADR 0172). `atlas diff` says it changed and never
  what it was ("changed (the value is withheld)", 「値は非公開で変わりました」). The index is not changed:
  the hashes of the evidence it holds already change with the lines, and only the key, which never
  leaves the project, makes them unguessable in a snapshot.
- **The rules changed.** When what the run remembers says the index was written by other rules for
  secrets, every command that opens it says so in one line on the standard error
  (`warning: The index was written by other rules for secrets. Run "atlas index --full" to write it
by these.`, 「警告：インデックスは別の秘密の規則で書かれています。…」), and `ask`, `summarize` and a
  question to `serve` send nothing (`secret_rules_changed`).
- **Where.** The refusal of an index that holds a secret names the first place, as `doctor` does,
  and how many more: `The index holds a detected secret, at entity config:infra/var.retention_days
(description). Run "atlas index" again.` (「…（場所：…）」); never the text.
- **The sheet of a dry run.** It begins by saying that forms no rule looks for may be in it (a value
  split over two lines, a short string with no label near it) and marks a line of fewer than 24
  letters and digits alone, with a digit or a capital after its first letter, with `⟵`; the mark is
  not sent. The reasons it gives are in the language of the run, `--lang` or the locale.
- **What each rule looks for.** `doctor --json` lists for `index-secrets` and `export-secrets` every
  rule with what it looks for, in English and in Japanese, and an invented example cut short with
  `…`, never of the form itself (`pipeline.SecretRuleNotes`); `docs/security-summary.md` holds the
  same table.

`TestAValueOnTheLinesAfterItsWordReachesNoOutput`, `TestTheLinesAfterAWordOfASecretAreHeld`,
`TestANameOfCodeAloneIsSentAndTheReasonNamesTheWord`,
`TestAWithheldValueThatChangesIsSaidToHaveChangedAfterIndex`,
`TestAnIndexWrittenByOtherRulesIsSaidAndNotSent`, `TestTheRefusalOfAnIndexWithASecretSaysWhere`,
`TestTheSheetOfAskSaysWhatNoRuleLooksFor`, `TestDoctorSaysWhatEachRuleLooksFor` and
`TestEveryRuleSaysWhatItLooksFor` hold it.

What it costs: the built indexes of the fixtures, their explorer documents and the measures of ADR
0056 do not move, nor what the generated inputs of ADR 0010 come to. The plan of `summarize` of the
module-instances fixture sends 79,945 tokens (79,817), 52,248 in the components (52,120): the call of
`key_vault_secret`, whose lines name the module and pass `var.api_key_reference`, is sent. What `ask`
leaves out for a word near which the scan looks is as before (`key = "dev.tfstate"` of a backend, a
requirement of login), but for a line that names Key Vault (nine lines of the Azure and big-picture
fixtures), which is sent now. The recorded outputs of the command line differ in
18 of 1,945 invocations: 14 of `doctor --json`, which lists the rules, and 4 of `explore` and `export`
of the scenario of errors, whose refusal says where. The file of words is of version 3: one of an
earlier version may hold the words of a text now withheld, and is read as no words.

## Consequences

- The built indexes of the fixtures hold the same records: the explorer documents of six fixtures
  (`go test ./internal/integration -run ExplorerDocuments -update`) differ only in the asserter of
  the claims of what calls give, `terraform-project` where it was `terraform`. The one argument of
  a fixture that gives a sensitive variable (`alert_webhook_url` of the Azure fixture) gives a
  reference, which is stated as before. No measure moves.
- The recorded outputs of the command line differ in the size and the hash of the explorer file
  only (36 sizes and 64 hashes, `go test ./internal/cli -run TestCommandLineEqualsTheReference
-accept`), because its table of Japanese sentences grew.
- `TestCommentsAreClaims` reads a call of a module from a registry: a comment on an argument of a
  call of a local module is the linker's now (`TestWhatACallGivesAModuleIsStatedAsTheModuleAllows`).
- Open: a description that gives a secret of no form decisions 7 and 8 know, with no word of a login
  on its line, or a value of letters alone after a weak word ("key abcdefghij"), or on the line after
  its word, is stored, as `docs/security.md` says. Read behind evidence, a value on the lines after
  its word is held (decision 9); one with a sign in it, or of more than three words, is not. A value next to a word in a member of JSON named
  `"key"` or `"id"` is stored.
- Open: a value under a name that gives no hint, in a variable not declared sensitive, on a line
  that holds no word of `pipeline.SecretWords`, is stated and quoted, as `docs/security.md` says.
  A sentence an earlier `summarize` kept that repeats the value of such a line without the word,
  and quotes none, is shown until `summarize` runs again: what it is sent changes, so the
  explanation is asked for again. A `locals` value is never sensitive in Terraform's terms
  and is treated as any other value.
