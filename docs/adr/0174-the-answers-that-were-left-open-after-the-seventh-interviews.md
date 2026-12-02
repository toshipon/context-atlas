# ADR 0174: The answers that were left open after the seventh interviews

- Status: proposed. The owner asked for it after the seventh interviews of 2026-12-03 (W2: 中村,
  小林, 佐々木) and has not reviewed this record. No core principle of `docs/architecture.md`
  changes: every sentence added here is what a record says, with its status, and nothing is said
  that a record does not say.
- Date: 2026-12-03
- Builds on: ADR 0021 (Go), ADR 0151 (a context is judged before its budget), ADR 0171 (the one
  rule of a reason), ADR 0172 (a value that changed), ADR 0173 (impact names its environments).

## Context

Three people used `atlas` on `main` at `e5f73ef` on a copy of the AWS fixture (A), on
context-atlas itself with its fixtures left out (B) and on a copy of the multi-environment
fixture (M).

## Decisions

1. **The constants of the code are records.** `atlas context "ask のタイムアウトは何秒"` on B could
   not say 120: `const defaultAskTimeout = 120` was nowhere in the index. A file of the code now
   gives, for each constant it declares at its top level whose value is a number or a truth
   value, an entity `code:constant` (`const:<path>/<name>`, part of its file) and a confirmed fact
   cited at its line: "defaultAskTimeout is 120 in internal/cli/ask.go." The description of the
   entity holds the words of a name written in camel case ("default ask timeout"), so that search
   finds it by those words; the vocabulary already answers タイムアウト by timeout. A string is
   left out: it is a word of the code more often than a value, and may be a secret. The domain of
   the code reads the constants through a reader it is handed (`domaincode.ConstantReader`); Go is
   the one there is (`languages.GoConstants`), and the type `code:constant` is in the vocabulary
   only when a reader is. `ground-truth/constants.json` of the Go fixture holds by hand what its
   constants are.

## Consequences

- An index of a project of Go holds an entity and a claim more for each such constant.
- The vocabulary of the code domain the command line writes has the type `code:constant`: the
  data documents of the explorer and the recorded outputs where the page is written change, and
  are written again with `-update` and `-accept`.
