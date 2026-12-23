---
id: adr-0194
status: proposed
date: 2026-12-23
tags: [decision-records, front-matter, tests]
relates: [adr-0186, adr-0191, adr-0014, adr-0081]
held_by:
  - internal/cli/cli_held_by_test.go#TestTheTestsARecordNamesAreLookedUp
  - internal/cli/cli_held_by_test.go#TestATestThatIsThereDoesNotSayThatTheDecisionIsKept
  - internal/cli/cli_held_by_test.go#TestATestThatGetsAnotherNameIsOpen
---

# ADR 0194: The tests a decision record names

- Status: proposed. The owner asked for it and has not reviewed this record. No principle of
  `docs/architecture.md` changes: a name is read from the record as data and looked up.
- Date: 2026-12-23
- Builds on: ADR 0186 (front matter), ADR 0191 (rules), ADR 0014 (an update writes what a full
  rebuild writes), ADR 0081 (what a file declares).

## Context

ADR 0191 holds the values a record decides to the values of the index and leaves behaviour out: "What
a program does is held by its tests." Of the 200 rules measured in this repository, 112 are
behaviour (`docs/measurements/rules.md`). ADR 0191 left open whether a record may name the test.

The idea comes from "ソフトウェアダークファクトリー" (sections 5.5 and 10.2): one condition is
followed by one name through the design, the tests and the checks of production.

## Decision

1. **`held_by:` in the front matter of a decision record** is a list of `<path>#<name of a test>`. It
   is not a key of `rules:`, and ADR 0191 stands: behaviour is still not written as a rule, and
   `atlas rules` neither counts nor checks these.
2. **Each entry is a claim** of the record (`…/held-by/<n>`, `confirmed_fact`: the record says so). An
   entry of another form is an `unknown` claim that says on which line it is.
3. **What is looked up is the name, and nothing else.** A file of the index that has a test of the
   name gives a fact on both lines (`…/there`). Otherwise there is an `unknown` (`…/not-found`) that
   says why: the file is not in the index, it has no test of that name, its language is not read, or
   it could not be read. So a test taken away or given another name is open from the next run on, on
   `#/gaps`.
4. **It is never said that a decision is kept.** The sentence of a test that is there says that what
   it checks and whether it passes were not read. No test is run.
5. **Names are read in Go, TypeScript, JavaScript and Python**: functions `Test…`, `Fuzz…`,
   `Example…` and `Benchmark…` of a `_test.go` file; what `it`, `test` and `describe` are called with,
   when it is a quoted string; functions and methods `test…`. A name put together when the test runs
   (a subtest of Go, a template string, `it.each`) is not read.
6. **What is kept of a file of tests between runs** is the hash of each name, its line and the hash of
   that line.
7. **What a superseded record names is not looked up.**

## Alternatives

- **`heldBy` as a key of a rule.** A rule has a subject, an attribute and a value of the index;
  behaviour has none, and the rule would be one that is never checked.
- **An entity for each test.** This repository would get well over a thousand, for the few a record
  names.
- **Reading the result of a run of the tests.** It would say more. It needs a format of results as
  a source, and is another decision.

## What was measured

By hand, before it was built: 20 of the 112 rules of behaviour, one in every 5.6. For 15, one to
three tests could be named. For 5 no test was found. They were matched by the names of the tests and by
reading parts of them, not by breaking the code to see the test fail.

## Limits

- A name can stay while the test under it checks something else. Nothing here sees that.
- A test that is skipped is there.
- A name with a comma is written on a line of its own, not in a list in brackets.
