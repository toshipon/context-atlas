# Exploratory note: a model-first view of pull request 20

This note is not an ADR. It does not change `docs/architecture.md`. Issue 22 asked for a trial,
not an architecture decision. The trial is the model in
`internal/designreview/cases/pr20-adr0189.json` and the page written from it. The page is not
committed: it is disposable, and `go test ./internal/designreview` writes it again from the model.

```sh
go run ./internal/tools/designreview \
  -model internal/designreview/cases/pr20-adr0189.json \
  -o view.html
```

The package is not imported by the command line. Nothing in the index pipeline calls it.

## What was read

Pull request 20 merged as `929e369`, on top of `c528db1`, in two commits. `982cc00` stops a
sha256 digest next to a word such as `key` from counting as a value. `929e369` stops the index,
the state and the sync file from keeping a hash of text a detected secret stands in, and adds
ADR 0189 with decisions 1 to 6.

`main` at the time of this note is `b44842c`, the child of `929e369`. That commit amends ADR 0189
with decisions 7 and 8: a value the document gives as a secret counts wherever that document says
it again, including a value of letters alone, and records of that document drop it. The ADR file
a reader opens on `main` is not the file pull request 20 merged.

The ADR is still proposed. The status line says the owner has not reviewed it, and that one
sentence of the architecture document changed.

No test suite, `pnpm` run, `atlas index`, `atlas status` or `atlas doctor` was repeated for this
note. Figures below are the ones the pull request and the ADR already print. Where this note says
a text was read, that means `git show` of the named commit, not a passing test.

## What the page is for

Reviewer mode draws, from the model only:

- before and after for the index, the state, the sync file, verify, ask, and the later amendment
- the changes, the failure scenarios, the decisions, the alternatives and the short rationale
- every material constraint, with its standing
- each evidence record with one of five states: historically reported, independently verified,
  missing, unverifiable, conflicting
- the gaps: unresolved decisions, open constraints, and evidence that is missing, unverifiable
  or conflicting
- a link on every record back to a file, a commit, pull request 20, or ADR 0189, pinned to a commit

Author mode asks six questions and then shows the same gaps. The score is computed in the page.
The page says, in its own words, that a quiz score is not proof and that the view does not approve
the design. The approval checkbox is disabled. There is no request that leaves the browser: the
content security policy is `connect-src 'none'`.

"Independently verified" on this page means the text was read at the named commit. Four records
use it: the architecture sentence, the schema no longer requiring `contentHash`, the empty-hash
outcome and the kept tag in `internal/core`, and the split between `929e369` and `b44842c`. It
does not mean a test was run.

## Against the questions in issue 22

**Time to understand.** This was not a timed study with a second reader. The person who wrote the
model had already read the sources, so a clock on that reading would flatter the page. What can
be said is where the prose makes the reader open a second document. The pull request body states
the merge. The ADR at `929e369` states decisions 1 to 6. The count 713, and decisions 7 and 8,
are only in `b44842c`. A reader who opens ADR 0189 on `main` and treats it as the text of the
pull request is reading a later rule. The page's first constraint says that in one sentence and
links both commits. That is the concrete saving: one place, instead of the pull request, the
file at the merge, and the file at `HEAD`.

**Comprehension.** The six questions are the check. The pull request alone answers the first four:
the content hash is absent, the outcome is unverifiable, the sync file keeps `as-of:<revision>`,
and a declaration-only withhold can still be hashed. It cannot answer the fifth. 713 is not in
the pull request. The amended ADR says the 713 was measured on the repository at `929e369`, which
is easy to read as the pull request's own count. Read in order, 707 is the count the pull request
reported and 713 is the later rule, "where 707 had none". The page records that order as
historically reported, not as a conflict and not as a new measurement. The sixth question is not
about the design at all. It is the rule from issue 22 that a score is not proof. The page is
there so that rule is on the screen, not so that a high score can be cited later.

**Missed risks and constraints.** The pull request already has a "still kept" section: declaration
withholds, secrets no rule finds, a record in another document, the commit id, snapshots. Those
are easy to skip because they sit under the test log. The model marks them material, and the test
`TestEveryMaterialConstraintIsOnThePage` fails if one of them is dropped from the model or from
the HTML. The page also keeps a gap the prose does not settle: pull request 20 says 7 of 15,953
edges are gone, and `b44842c` says all 15,998 edges stay and that no edge is lost. Neither text
gives a shared baseline. The page marks that pair conflicting and does not pick a number.

Two reported results stay missing, on purpose. `pnpm check` and `pnpm e2e` are reported for the
commit before the last amendment of the pull request, not for `929e369`. And nothing in this trial
re-ran the suite. Both are gaps, not green badges.

**Traceability.** Each record has at least one source. The sources of truth named on the page are
the model file and pull request 20. Commit links use the 40-digit git name. The page refuses a
64-digit digest, a `sha256:` prefix of eight or more hex digits, and an assignment that looks
like a password or a token. The rules fingerprint `atlas doctor` printed is not copied. An example
secret from the amended ADR is not copied.

**Reviewer effort.** The checklist is shorter than the ADR. It does not replace the ADR. Decision 7
turns on whole words, strong words, weak words, and names in code. The page says that such forms
exist and links the commit. A reviewer who must judge the rule still reads `secrettext.go` and
the ADR. The page's job is to stop that reviewer treating decisions 7 and 8 as part of the pull
request, treating 707 and 713 as one measurement, or treating a quoted test log as a run this
review repeated.

**What prose can be replaced.** The before/after steps, the evidence legend, the standing of each
decision, the list of material constraints, and the banner that the view is not an approval. Those
are tables the model already holds. A generated paragraph that restates them would be a second
copy, so the page does not write one.

**What prose cannot be replaced.** The exact scan. The owner's review, which has not happened.
A test log as evidence that a test passed: the page can quote the log's summary and label it
historically reported, and that label is the whole of its authority. Rationale stays short on
purpose; the ADR's sentences are the audit record. If a short statement dropped a condition, the
link is how a reader finds out, which means the link has to be followed.

## What the trial does not show

The test proves the page matches the model. It does not prove the model matches the repository.
A constraint left out of the model is left out of the page. The page says so. Completeness is
the list in `TestEveryMaterialConstraintIsOnThePage`, maintained by hand beside the JSON.

The model is a second artifact. It will drift if the ADR changes and the JSON does not. Nothing
here rewrites the ADR from the model, or the model from the ADR, on a later commit.

No second person used the page. Time, accuracy and effort above are what this reading could check
against the texts, not a study. A quiz score, including 6 of 6, is not a result of that study and
is not evidence that ADR 0189 is right.
