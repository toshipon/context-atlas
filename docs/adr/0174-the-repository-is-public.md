---
id: adr-0174
date: 2026-12-03
---

# ADR 0174: The repository is public, and nothing of real work goes into it

- Status: accepted. Decided by the owner on 2026-12-03 ("public 用に書き換え、新しい ADR で置き
  換える"). It supersedes "The repository stays private" of D1 in ADR 0000 and rewrites rule 1
  of `AGENTS.md`. The rest of D1 (the MIT license, `"private": true`, nothing released) stands.
  No core principle of `docs/architecture.md` changes.
- Date: 2026-12-03
- Supersedes: ADR 0000, D1 (the repository stays private).

## Context

- ADR 0000 (D1) kept the repository private, and rule 1 of `AGENTS.md` forbade publishing,
  pushing to a new remote or creating a public repository without the owner's authorization.
- The owner decided to make the project public. The history of the first repository could not
  go public as it was: earlier commits held the names of work projects and a personal email
  address in their authors.
- On 2026-12-03 the project moved to a new repository. The old one stays private and is
  archived. The new one began with the tree as it was, in a single commit, so that none of that
  history came with it. The new repository is private for now and is to be made public on the
  owner's decision.

## Decisions

1. **The repository is public.** Its code, documents, fixtures, tests, issues, pull requests and
   commits may be read by anyone.
2. **Nothing of real work goes into it.** The name, content, identifiers, hosts, account IDs and
   secrets of a real project are never written into a file, a fixture, a test, a commit message,
   a pull request or an issue. A text that has to mention one says "a work project" or "a real
   project". Fixtures stay synthetic (rule 2 of `AGENTS.md`).
3. **A release needs the owner.** A tag, a package or a binary is published only with the owner's
   explicit authorization. Every `package.json` stays `"private": true`, every Go package stays
   under `internal/`, and CI publishes nothing.
4. **Commits carry no personal email address.** The author and the committer of every commit use
   the GitHub noreply address of their account (`<id>+<login>@users.noreply.github.com`).
5. **A vulnerability is reported privately**, through the Security tab of the repository, not in
   a public issue (`docs/security.md`).

## Consequences

- Rule 1 of `AGENTS.md` says the decisions above in place of "Private.". `docs/security.md` says
  that a release, not a push, needs the owner's authorization.
- ADR 0000 is left as it was written, as the record of what was decided on 2026-11-27, with one
  line under its table of decisions saying that this record supersedes "The repository stays
  private" of D1.
- Nothing checks the decisions 2 and 4 by machine. A reviewer reads a pull request for them;
  `git log --format='%ae %ce'` shows the addresses of a branch.
