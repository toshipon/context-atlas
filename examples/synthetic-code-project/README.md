# Synthetic code fixture

A made-up "Inventory" code base with files in three languages. Nothing here describes a real
system, and nothing in it is meant to be run.

- `source/` is the pretend project: two TypeScript packages, a Python worker, two Ruby scripts,
  package manifests and two decision records.
- `domain.json` is the code structure domain as data. It names no language.
- `ground-truth/atlas-index.json` is the index an ideal extractor would produce with import
  extractors for TypeScript and Python registered and none for Ruby. It was written from a
  hand-made table of the source files, not by running an extractor.

What the fixture is built to exercise (M14):

| Case                               | Where                                                                    |
| ---------------------------------- | ------------------------------------------------------------------------ |
| Directories and files              | 13 directories and 18 files, connected by `part_of`                      |
| Packages from manifests            | Three `package.json` files and one `pyproject.toml`                      |
| Dependency inside the project      | `@inventory/web` depends on `@inventory/shared`                          |
| Dependency outside the project     | `synthetic-http` and `synthetic-queue` are declared and are not recorded |
| Relative import                    | `./view.ts`, `from .util import chunk`                                   |
| Import of a package in the project | `@inventory/shared` from `packages/web/src/main.ts`                      |
| Absolute import inside a package   | `from worker.jobs import run_job`                                        |
| Import of something outside        | `node:fs/promises`, `os`                                                 |
| Imports not analysed               | The Ruby files, the manifests and the documents                          |
| Proposal                           | ADR 0002 has status `proposed`                                           |
| Conflict                           | The README says Node 20; the root manifest requires 24 or later          |
| Inference                          | The worker has its own SKU check, which may duplicate the shared one     |
