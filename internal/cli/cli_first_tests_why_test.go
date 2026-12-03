package cli

import (
	"strconv"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// The tests to look at first were chosen by the closeness of their names only, and a file no test
// is named for had none (the ninth interviews). They are chosen by how near they are to it, each
// with the reason: a test that uses a name the file declares, one that imports it, one in the same
// package, one whose name is close, then the nearest by the path of dependencies.
func TestTheTestsToLookAtFirstAreTheNearestWithTheirReason(t *testing.T) {
	p := builtProject(t,
		"go.mod", "module example.com/shop\n\ngo 1.26\n",
		"layout/layout.go", "package layout\n\n// ArrangeRows arranges the rows.\nfunc ArrangeRows() {}\n",
		"layout/rows_test.go", "package layout\n\nimport \"testing\"\n\nfunc TestRows(t *testing.T) { ArrangeRows() }\n",
		"layout/zzz_test.go", "package layout\n\nimport \"testing\"\n\nfunc TestNothing(t *testing.T) {}\n",
	)
	_, data := p.json("impact", "layout/layout.go")
	want := []struct{ id, why string }{
		{"file:layout/rows_test.go", "uses"},
		{"file:layout/zzz_test.go", "same_package"},
	}
	for i, w := range want {
		if id, why := at(data, "firstTests."+strconv.Itoa(i)+".id"), at(data, "firstTests."+strconv.Itoa(i)+".why"); id != w.id || why != w.why {
			t.Errorf("firstTests.%d = %v %v, want %s %s; %v", i, id, why, w.id, w.why, at(data, "firstTests"))
		}
	}
	if got := at(data, "firstTests.0.uses"); got != "ArrangeRows" {
		t.Errorf("firstTests.0.uses = %v", got)
	}
	_, text, _ := p.atlas("impact", "layout/layout.go")
	for _, line := range []string{
		"  Look at first (2), the nearest by what they use:",
		"    layout/rows_test.go  (uses ArrangeRows, which it declares)",
		"    layout/zzz_test.go  (in the same package)",
	} {
		if !strings.Contains(text, "\n"+line+"\n") {
			t.Errorf("no %q:\n%s", line, text)
		}
	}
	_, ja, _ := p.atlas("--lang", "ja", "impact", "layout/layout.go")
	for _, line := range []string{
		"  まず見るテスト（2 件、使っているものが近い順）：",
		"    layout/rows_test.go（これが宣言する ArrangeRows を使う）",
		"    layout/zzz_test.go（同じ package）",
	} {
		if !strings.Contains(ja, "\n"+line+"\n") {
			t.Errorf("no %q:\n%s", line, ja)
		}
	}
}

// A file no test is named for, used, imported or packaged with has the nearest tests by the path
// of dependencies to look at first, with the way (wikilayout.ts of the explorer had none).
func TestAFileNoTestIsNamedForHasTheNearestTestsToLookAtFirst(t *testing.T) {
	p := builtProject(t,
		"package.json", `{"name":"shop","private":true}`,
		"src/layout.ts", "export function arrangeRows(): void {}\n",
		"src/wiki.ts", "import { arrangeRows } from './layout';\n\nexport function wiki(): void {\n  arrangeRows();\n}\n",
		"test/wiki.test.ts", "import { wiki } from '../src/wiki';\n\nwiki();\n",
	)
	_, data := p.json("impact", "src/layout.ts")
	if id, why := at(data, "firstTests.0.id"), at(data, "firstTests.0.why"); id != "file:test/wiki.test.ts" || why != "nearest" {
		t.Errorf("firstTests = %v", at(data, "firstTests"))
	}
	_, text, _ := p.atlas("impact", "src/layout.ts")
	if !strings.Contains(text, "\n    test/wiki.test.ts  (2 steps away, through src/wiki.ts)\n") {
		t.Errorf("the impact:\n%s", text)
	}
	_, ja, _ := p.atlas("--lang", "ja", "impact", "src/layout.ts")
	if !strings.Contains(ja, "\n    test/wiki.test.ts（2 段先、src/wiki.ts 経由）\n") {
		t.Errorf("in Japanese:\n%s", ja)
	}
}

// An impact the limits cut says first what it reaches with the limits at their most (the ninth
// interviews), before the lower bound it lists.
func TestAnImpactTheLimitsCutSaysFirstWhatItReachesAtTheirMost(t *testing.T) {
	p := exampleProject(t, "synthetic-aws-project")
	_, text, _ := p.atlas("impact", "aws_security_group.db", "--depth", "1")
	lines := strings.Split(text, "\n")
	if len(lines) < 2 || lines[1] != "With the limits at their most it affects 17 of code, 0 tests and 6 documents (atlas impact resource:infra/aws_security_group.db --depth 8)." {
		t.Errorf("the impact:\n%s", text)
	}
	_, ja, _ := p.atlas("--lang", "ja", "impact", "aws_security_group.db", "--depth", "1")
	if !strings.Contains(ja, "\n上限を最大にすると、コード 17 件・テスト 0 件・文書 6 件に影響します（atlas impact resource:infra/aws_security_group.db --depth 8）。\n") {
		t.Errorf("in Japanese:\n%s", ja)
	}
	_, data := p.json("impact", "aws_security_group.db", "--depth", "1")
	if got := at(data, "atMost.counts.code"); got != float64(17) {
		t.Errorf("atMost = %v", at(data, "atMost"))
	}
	_, text, _ = p.atlas("impact", "aws_security_group.db")
	if strings.Contains(text, "With the limits at their most") {
		t.Errorf("said where no limit cut it:\n%s", text)
	}
}

// The explorer holds what a change of each file of code reaches, for the page of the file (the
// ninth interviews): the counts, why they are a lower bound and the tests to look at first.
func TestTheExplorerHoldsWhatAChangeOfEachFileReaches(t *testing.T) {
	p := builtProject(t,
		"go.mod", "module example.com/shop\n\ngo 1.26\n",
		"layout/layout.go", "package layout\n\n// ArrangeRows arranges the rows.\nfunc ArrangeRows() {}\n",
		"layout/rows_test.go", "package layout\n\nimport \"testing\"\n\nfunc TestRows(t *testing.T) { ArrangeRows() }\n",
		"docs/notes.md", "# Notes\n\nlayout/layout.go arranges.\n",
	)
	if code, _, stderr := p.atlas("explore"); code != 0 {
		t.Fatal(stderr)
	}
	_, data := p.embedded(".atlas/explorer.html")
	impacts, _ := at(data, "impacts").(jsonx.Object)
	layout, _ := impacts.Get("file:layout/layout.go")
	if got := at(layout, "firstTests.0.id"); got != "file:layout/rows_test.go" {
		t.Errorf("impacts of layout.go = %v", layout)
	}
	if got := at(layout, "counts.test"); got != float64(1) {
		t.Errorf("counts = %v", at(layout, "counts"))
	}
	if _, found := impacts.Get("file:docs/notes.md"); found {
		t.Error("a document has an impact")
	}
}
