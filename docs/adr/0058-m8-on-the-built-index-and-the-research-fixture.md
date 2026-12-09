---
id: adr-0058
date: 2026-11-29
---

# ADR 0058: M8 on the built index, and the research fixture without an extractor

- Status: accepted. The owner decided on 2026-11-29: no extractor of a research domain; that the pipeline depends on no domain is shown with the code fixture. Implemented as a measurement only; no code of a domain is added. No core principle of `docs/architecture.md` changes.
- Date: 2026-11-29
- Builds on: ADR 0006, ADR 0056, ADR 0057.

## Context

M8 asks that a fixture outside AWS pass the same suite with no change under `internal/core`. Until
ADR 0056 the suite read each fixture's hand-written ground truth, so M8 said that core can hold the
records of another domain. On the index a reader gets, the research fixture
(`examples/synthetic-research-project`) gives none of the 8 entities of its ground truth:
`domain.json` defines hypotheses, datasets and analyses, and no extractor reads them from its
files. M13 on it is 1 of 20, and the one is the project its README names.

Writing an extractor of a research domain would close those gaps. It would also be a domain with
no consumer but the fixture written for it: no user has asked for one, and AGENTS.md asks for a
consumer that exists now before a new package.

## Decisions

1. **M8 is two claims, measured apart.** That core holds another domain's records with no change
   is measured on the ground truth, as before (`TestFixtureContract`, `TestResearchStudy`). That
   the pipeline reads a project outside AWS is measured on the built index of the code fixture
   (`TestFixtureContractOnTheBuiltIndex`), whose domain has extractors: 37 of its 38 entities
   are built.
2. **No extractor of a research domain is written now.** The research fixture's gaps on the built
   index stay listed in `testdata/built-index-gaps.json` (`truth`, `M13`). They say what a
   reader of such a project gets today: its files, its README's project, and nothing of its
   study. They are not counted as a failure of M8, and not hidden either.
3. **The criterion of M8, from now on:** with no change under `internal/core`, (a) the research
   and code fixtures' ground truths build and pass the fixture suite (core holds another domain's
   records), and (b) the code fixture's files, indexed by `atlas init` and `atlas index`, give its
   resources, its seed and every piece of evidence verified, with what they still lack listed
   under `M8 synthetic-code-project`. The research fixture's built index is not part of M8
   (`TestFixtureContractOnTheBuiltIndex` has no row for it); its gaps under `truth` and `M13` stay listed as what a reader of such a project gets, and are
   not a failure.
4. **What would change this:** a project of research, or of any domain outside infrastructure and
   code, that a user indexes. Its domain is then written with its extractors, and the research
   fixture is measured with it, closing the listed gaps.

## Left

- The code fixture's built index has no conflict around its seed: the ground truth's conflict is
  about a version of Node two files state, which no rule of ADR 0057 reads (it is not a setting of
  a resource). Listed under `M8 synthetic-code-project`.
