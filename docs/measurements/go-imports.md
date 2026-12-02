# Go imports

What the Go import extractor (ADR 0021) found in `examples/synthetic-go-project`, indexed by the
command line with the configuration `atlas init` writes. The table it is measured against is
`ground-truth/imports.json`, written by hand. The test that measures it is
`internal/integration/go_fixture_test.go`; a number that moves changes there and here.

| What                                                          | Table | Found | Correct |
| ------------------------------------------------------------- | ----: | ----: | ------: |
| Packages (one per `go.mod`, at the line of the module path)   |     2 |     2 |       2 |
| `depends_on` between modules of the project                   |     1 |     1 |       1 |
| Imports from a file to a directory of the project, by line    |    13 |    13 |      13 |
| Imports between packages (directory to directory, not itself) |    12 |    12 |      12 |
| Imports that lead to no directory of the project (gaps)       |     1 |     1 |       1 |
| Imports of the standard library or of a dependency (no edge)  |    13 |     0 |       - |
| Go files whose imports were not analysed                      |     0 |     0 |       - |

Precision and recall of the imports are both 1 on this fixture. It is small and was written to
hold each case once; it says that each case is handled, not how often a real repository has
which.
