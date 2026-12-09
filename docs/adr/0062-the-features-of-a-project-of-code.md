---
id: adr-0062
date: 2026-11-29
---

# ADR 0062: The features of a project of code

- Status: proposed. No core principle of `docs/architecture.md` changes.
- Date: 2026-11-29
- Changed by: ADR 0095 (the files of values and the sections of documents are read by default).
- Builds on: ADR 0029, ADR 0031, ADR 0055, ADR 0057.

## Context

On 2026-11-29 five personas used Context Atlas on real projects, one of them on Context Atlas
itself (`atlas init --ignore-fixtures`, `"features": true`, `atlas index`). After ADR 0055 its
wiki listed sixteen features: the commands the README shows, because no document names a
feature. On `main` after ADR 0057 it listed one, `issues-and-conflicts-tied-to-settings`, whose
entry points and parts `atlas features` reported as "not recorded".

The cause is the name of ADR 0057's file,
`docs/adr/0057-decisions-requirements-issues-and-conflicts-tied-to-settings.md`. The rules of
ADR 0029 read `<category><role word>_<feature>`: `decisions` + `requirements` +
`issues-and-conflicts-tied-to-settings`. A decision record became the requirements of a
feature, and since a document then named a feature, the commands were no longer listed
(ADR 0055 lists them only when none does).

## Decisions

1. **A decision record is not a document of a feature.** A file from which a decision record
   is recorded (an entity of the core type `decision`, ADR 0004) is not read by the rules of
   ADR 0029, whatever words its name holds. The linker learns it from the records of the run,
   not from the path, so a record of a library labelled as a decision is left out as well.
2. **`atlas features` lists the commands the README shows when no document names a feature**,
   as the wiki does (ADR 0055): one list, `domainfeatures.Commands`, used by both. The JSON
   gains `commands` (identifier, name, evidence); `count` stays the number of features
   documents name. The text says that no document is named for a feature and lists the
   commands, each with its line of the README; it no longer asks to set `"features": true`
   when that is already set.

3. **Features stay off by default, and `atlas init`, `atlas status` and `atlas doctor` say how
   to turn them on and what that gives.** Three personas found `atlas features` empty until they
   edited the configuration. Turning features on in `atlas init` was tried and measured: features
   need the sections of documents (`"features": true` turns `"sections"` on), and with every
   document's sections in the index, on the built indexes of ADR 0056, one query of the AWS
   fixture and two of the code fixture fell out of the top 5 (M13) and the edge
   `decision:adr-0003 mitigates risk:…` of ADR 0059 was no longer made. The measures are kept.
   `atlas init` prints the line that says how to list features (or the commands the README
   shows), `atlas status` says it as the next step while no source has features, and
   `atlas doctor` has a check `features` that says on which sources they are on, or how to turn
   them on.

## Consequences

- The recorded outputs of the command line change where they print `init`, `status` and
  `doctor`: the line of decision 3, and the check `features`. Nothing of an index changes.
- Left to do (decision 3): let the features linker read the sections of documents without
  writing them into the index, so that features cost search nothing, and then turn them on in
  `atlas init`. The note is also next to `testdata/built-index-gaps.json`
  (`internal/integration/built_index_test.go`).
- A project whose documents are named `<category>requirements_<feature>` inside a directory of
  decision records loses those features. A configuration cannot add them back; no such project
  is known.
- `internal/cli/cli_features_test.go` holds the three decisions to an index built from files.
