package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// What a package is for, as its README or its package comment says (ADR 0065).
func TestADirectoryIsDescribedByItsReadmeOrItsPackageComment(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files"}]}`,
		"go.mod", "module example.com/kura\n\ngo 1.26\n",
		"internal/stock/stock.go", "// Package stock is not what doc.go says.\npackage stock\n",
		"internal/stock/doc.go", "// Package stock counts what is on the\n// shelves. It reads no file.\npackage stock\n",
		"internal/api/api.go", "package api\n",
		"internal/api/README.md", "# The API\n\n![badge](b.svg)\n\nThe API serves the orders of the shop. It listens on one port.\n",
		"internal/plain/plain.go", "package plain\n",
	)
	p.with(nil, "index")
	for id, want := range map[string]string{
		"dir:internal/stock": "Directory internal/stock. Its package comment says: Package stock counts what is on the shelves.",
		"dir:internal/api":   "Directory internal/api. Its README says: The API serves the orders of the shop.",
		"dir:internal/plain": "Directory internal/plain.",
	} {
		_, data, _ := p.with(nil, "inspect", id)
		if got := at(data, "entity.description"); got != want {
			t.Errorf("%s: %v, want %q", id, got, want)
		}
	}
	_, stock, _ := p.with(nil, "inspect", "dir:internal/stock")
	claims, _ := at(stock, "claims").([]any)
	found := false
	for _, claim := range claims {
		if at(claim, "id") == "claim:dir:internal/stock/role" {
			found = at(claim, "status") == "confirmed_fact" && strings.Contains(jsonx.Stringify(claim, 0), `"ev:internal/stock/doc.go#L1-2"`)
		}
	}
	if !found {
		t.Errorf("the claim cites the comment of doc.go: %v", claims)
	}
	_, plain, _ := p.with(nil, "inspect", "dir:internal/plain")
	for _, claim := range at(plain, "claims").([]any) {
		if strings.HasSuffix(at(claim, "id").(string), "/role") {
			t.Errorf("nothing says what plain is for, and nothing is made up: %v", claim)
		}
	}
}

// What a file is for, as its first comment says, or else what its directory is for and the
// names it declares (ADR 0081).
func TestAFileIsDescribedByItsFirstCommentOrByItsDirectory(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files"}]}`,
		"go.mod", "module example.com/kura\n\ngo 1.26\n",
		"internal/stock/doc.go", "// Package stock counts what is on the\n// shelves. It reads no file.\npackage stock\n",
		"internal/stock/count.go", "// The count of one shelf.\n\npackage stock\n\nfunc Count() int { return 0 }\n",
		"internal/stock/shelf.go", "package stock\n\ntype Shelf struct{}\n\nfunc (Shelf) Size() int { return 0 }\n\nfunc NewShelf() Shelf { return Shelf{} }\n\nfunc hidden() {}\n",
		"internal/plain/plain.go", "package plain\n\nfunc lower() {}\n",
		"web/page.ts", "/**\n * The page of the shop. It is drawn once.\n */\nimport { a } from './a.ts';\n\nexport function draw() {}\n",
	)
	p.with(nil, "index")
	claimsOf := func(id string) map[string]any {
		_, data, _ := p.with(nil, "inspect", id)
		out := map[string]any{}
		claims, _ := at(data, "claims").([]any)
		for _, claim := range claims {
			out[at(claim, "id").(string)] = claim
		}
		return out
	}
	for id, want := range map[string]string{
		"file:internal/stock/count.go": "Its file comment says: The count of one shelf.",
		"file:internal/stock/doc.go":   "Its package comment says: Package stock counts what is on the shelves.",
		"file:internal/stock/shelf.go": "It is in internal/stock, whose package comment says: Package stock counts what is on the shelves.",
		"file:web/page.ts":             "Its file comment says: The page of the shop.",
	} {
		claim := claimsOf(id)["claim:"+id+"/role"]
		if claim == nil || at(claim, "statement") != want || at(claim, "status") != "confirmed_fact" {
			t.Errorf("%s: %v, want %q", id, claim, want)
		}
	}
	if claim := claimsOf("file:internal/stock/count.go")["claim:file:internal/stock/count.go/role"]; claim == nil || !strings.Contains(jsonx.Stringify(claim, 0), `"ev:internal/stock/count.go#L1"`) {
		t.Errorf("the claim cites the comment: %v", claim)
	}
	shelf := claimsOf("file:internal/stock/shelf.go")
	if claim := shelf["claim:file:internal/stock/shelf.go/declares"]; claim == nil || at(claim, "statement") != "It declares: Shelf, NewShelf (2 in all)." || !strings.Contains(jsonx.Stringify(claim, 0), `"ev:internal/stock/shelf.go#L3"`) {
		t.Errorf("shelf.go declares two names, cited: %v", claim)
	}
	if claim := claimsOf("file:internal/stock/count.go")["claim:file:internal/stock/count.go/declares"]; claim != nil {
		t.Errorf("a file that says what it is for is not described by its names: %v", claim)
	}
	if claims := claimsOf("file:internal/plain/plain.go"); len(claims) != 0 {
		for id := range claims {
			if strings.HasSuffix(id, "/role") || strings.HasSuffix(id, "/declares") {
				t.Errorf("nothing says what plain.go is for or declares, and nothing is made up: %v", claims[id])
			}
		}
	}
}

// A question about the structure is answered first by what each directory is for (ADR 0081),
// every one of them, the most depended on first, whatever the budget cuts; the files and the
// documents of the context are counted, not listed (ADR 0115).
func TestAQuestionAboutThePackagesListsTheirRolesFirst(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files"}]}`,
		"go.mod", "module example.com/kura\n\ngo 1.26\n",
		"internal/stock/doc.go", "// Package stock counts what is on the shelves.\npackage stock\n\nimport \"example.com/kura/internal/core\"\n\nvar _ = core.X\n",
		"internal/api/api.go", "// Package api serves the orders.\npackage api\n\nimport \"example.com/kura/internal/core\"\n\nvar _ = core.X\n",
		"internal/core/core.go", "// Package core holds the types.\npackage core\n\nconst X = 1\n",
		"docs/adr/0001-packages.md", "# ADR 0001: Which package does what\n\n## Status\n\nAccepted.\n\n## Decision\n\nEach package does one thing.\n",
	)
	p.with(nil, "index")
	want := []string{
		"Question: どのパッケージが何をしているか",
		"Direct answer: yes (what each directory is for, below)",
		"Roles (3, the most depended on first):",
		"  internal/core (2 depend on it): Its package comment says: Package core holds the types.",
		"  internal/api: Its package comment says: Package api serves the orders.",
		"  internal/stock: Its package comment says: Package stock counts what is on the shelves.",
	}
	for _, budget := range [][]string{nil, {"--max-tokens", "600"}} {
		_, text := p.withText(nil, append([]string{"context", "どのパッケージが何をしているか"}, budget...)...)
		lines := strings.Split(text, "\n")
		if len(lines) < len(want) || strings.Join(lines[:len(want)], "\n") != strings.Join(want, "\n") {
			t.Errorf("every role comes first, %v:\n%s", budget, text)
		}
		for _, line := range lines {
			if strings.HasPrefix(line, "  file:") || strings.Contains(line, "file:internal/") {
				t.Errorf("a file is counted, not listed, %v: %q\n%s", budget, line, text)
			}
		}
		if !strings.Contains(text, "Also in the context (--json lists them): directories ") {
			t.Errorf("what else the context holds is counted, %v:\n%s", budget, text)
		}
	}
	// The project is so small that reading it whole costs less: --full asks for the records (ADR 0085).
	_, data, _ := p.with(nil, "context", "どのパッケージが何をしているか", "--full")
	if roles := jsonx.Stringify(at(data, "summary.roles"), 0); roles != `["claim:dir:internal/core/role","claim:dir:internal/api/role","claim:dir:internal/stock/role"]` {
		t.Errorf("the summary names the roles, the most depended on first: %s", roles)
	}
	parts, _ := at(data, "parts").([]any)
	if len(parts) != 3 || at(parts[0], "id") != "dir:internal/core" || at(parts[0], "dependents") != 2.0 || at(parts[0], "role") != "claim:dir:internal/core/role" {
		t.Errorf("the JSON lists every part: %s", jsonx.Stringify(parts, 0))
	}
	_, cut, _ := p.with(nil, "context", "どのパッケージが何をしているか", "--full", "--max-tokens", "600")
	if parts, _ := at(cut, "parts").([]any); len(parts) != 3 {
		t.Errorf("a budget does not cut the parts: %s", jsonx.Stringify(at(cut, "parts"), 0))
	}
}
