package cli

import (
	"strings"
	"testing"
)

// A module of Go whose package is named by three decision records: one that lists every package,
// one about two files of it, and one that names only the first record (the interviews of
// 2026-11-30, where ADR 0010 and 0070 were shown for internal/query and ADR 0063 was not).
func impactDecisionsProject(t *testing.T) *testProject {
	t.Helper()
	files := []string{
		"go.mod", "module example.com/kura\n\ngo 1.26\n",
		"internal/stock/stock.go", "package stock\n\n// Count counts.\nfunc Count() int { return 1 }\n",
		"internal/api/api.go", "package api\n\nimport \"example.com/kura/internal/stock\"\n\n// Serve serves.\nfunc Serve() int { return stock.Count() }\n",
		"docs/adr/0001-layout.md", "# ADR 0001: The layout of the module\n\n## Status\n\nAccepted\n\n## Context\n\nWe need a layout.\n\n## Decision\n\n**One module**, with `internal/stock`, `internal/api`, `internal/web`, `internal/mail` and `internal/jobs` under it. Everything is under `internal/`, so nothing is an API anyone can import, and a package costs a directory.\n",
		"docs/adr/0002-counting-stock.md", "# ADR 0002: How stock is counted\n\n## Status\n\nAccepted\n\n## Context\n\nCounts were wrong.\n\n## Decision\n\n`internal/stock/stock.go` counts what is on the shelves, and `internal/stock/stock_test.go` holds it to a table.\n",
		"docs/adr/0003-options.md", "# ADR 0003: Options before the command\n\n## Status\n\nAccepted\n\n## Context\n\nAs ADR 0001 says.\n\n## Decision\n\n1. **Options may come first.** The value of `--dir` given next is skipped.\n",
	}
	for _, dir := range []string{"a", "b", "c", "d"} {
		files = append(files, "internal/stock/"+dir+"/"+dir+"_test.go", "package "+dir+"\n\nimport (\n\t\"testing\"\n\n\t\"example.com/kura/internal/stock\"\n)\n\nfunc TestIt(t *testing.T) { stock.Count() }\n")
	}
	files = append(files, "internal/stock/stock_test.go", "package stock\n\nimport \"testing\"\n\nfunc TestCount(t *testing.T) {}\n")
	p := newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files"}]}`, files...)
	p.catalog = BuiltInDomains
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	return p
}

// The decisions of an impact are said by their title and one line, the one that names what
// changes first; the tests are counted by directory unless --full lists them.
func TestTheImpactSaysTheDecisionThatNamesItFirstInOneLineAndCountsTestsByDirectory(t *testing.T) {
	p := impactDecisionsProject(t)
	_, text, _ := p.atlas("impact", "internal/stock")
	decided := []string{}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "  Decided in ") {
			decided = append(decided, line)
		}
	}
	if len(decided) == 0 || !strings.HasPrefix(decided[0], "  Decided in “ADR 0002: How stock is counted”: internal/stock/stock.go counts what is on the shelves, and internal/stock/stock_test.go holds it to a table.") {
		t.Errorf("the decision about the package first, in one line without marks:\n%s", strings.Join(decided, "\n"))
	}
	for _, line := range decided {
		if strings.Contains(line, "**") || strings.Contains(line, "`") || len([]rune(line)) > 200 {
			t.Errorf("a decision in one plain line: %q", line)
		}
	}
	if !strings.Contains(text, "  Decided in “ADR 0001: The layout of the module”: One module, with internal/stock, internal/api,") {
		t.Errorf("the first sentence of a decision, without its marks:\n%s", text)
	}
	// The tests that import it straight are looked at first, then the test of its package (the
	// ninth interviews), and the rest counted by directory (ADR 0176).
	if !strings.Contains(text, "  Look at first (5), the nearest by what they use:\n    internal/stock/a/a_test.go  (uses it directly)\n    internal/stock/b/b_test.go  (uses it directly)\n    internal/stock/c/c_test.go  (uses it directly)\n    internal/stock/d/d_test.go  (uses it directly)\n    internal/stock/stock_test.go  (in the same package)\n") || !strings.Contains(text, "    internal/stock/: 4 tests (a/, b/, c/, …)") || strings.Contains(text, "  1  internal/stock/a/a_test.go") {
		t.Errorf("the tests counted by directory:\n%s", text)
	}
	if !strings.Contains(text, "--full lists every test") {
		t.Errorf("how to list every test:\n%s", text)
	}
	_, full, _ := p.atlas("impact", "internal/stock", "--full")
	if !strings.Contains(full, "internal/stock/a/a_test.go") {
		t.Errorf("--full lists every test:\n%s", full)
	}
	_, ja, _ := p.atlas("impact", "internal/stock", "--lang", "ja")
	for _, want := range []string{"  決定「ADR 0002: How stock is counted」：原文（英語）「internal/stock/stock.go counts", "    internal/stock/：テスト 4 件（a/, b/, c/, …）", "  まず見るテスト（5 件、使っているものが近い順）：", "--full ですべてのテストを表示"} {
		if !strings.Contains(ja, want) {
			t.Errorf("in Japanese, %q:\n%s", want, ja)
		}
	}
}
