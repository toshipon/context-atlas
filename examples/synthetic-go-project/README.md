# Synthetic Go project

Kura, a made-up stock-keeping service in Go, used to measure the Go import extractor. Nothing in
it describes a real system, and it does not build: it requires a module that does not exist.

- `source/` is the project: one module (`go.mod`), a module inside it (`tools/gen/go.mod`),
  packages that import each other, an external test package, a dot import, blank imports, a cgo
  file, and an import of a package that was removed.
- `ground-truth/imports.json` holds, written by hand from the files, every import that leads to
  a directory of the project, the one that leads nowhere, and the imports of the standard
  library and of the dependency, which lead to no edge.
- `ground-truth/constants.json` holds, written by hand, the constants of `source/` with a number
  as their value, each with its line (ADR 0174).

`internal/integration/go_fixture_test.go` indexes `source/` with the command line and compares
what it finds with the table. `source/` has a `go.mod` of its own, so `go test ./...` and
`go vet ./...` of this repository do not compile it.
