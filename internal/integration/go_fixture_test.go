package integration

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The synthetic Go project: one module with a module in it, packages that import each other,
// an external test package, dot and blank imports, a cgo file, imports of the standard library
// and of a dependency, and one import of a package that was removed. It is indexed by the
// command line, as its owner would, and what comes out is measured against a table written by
// hand (ground-truth/imports.json). docs/measurements/go-imports.md says what was measured.

const goFixture = "synthetic-go-project"

const goConfig = `{"version":1,"sources":[{"id":"src:kura","adapter":"filesystem","root":".","description":"Kura"}]}`

type goTruth struct {
	modules, dependsOn, imports, unresolved []string
	external                                int
}

func loadGoTruth(t *testing.T) goTruth {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(examples, goFixture, "ground-truth", "imports.json"))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := jsonx.Parse(string(data))
	if err != nil {
		t.Fatal(err)
	}
	table := parsed.(jsonx.Object)
	row := func(value any) []any { return value.([]any) }
	line := func(value any) string { return strconv.Itoa(int(value.(float64))) }
	var truth goTruth
	for _, value := range member(table, "modules").([]any) {
		module := value.(jsonx.Object)
		truth.modules = append(truth.modules, "package:"+member(module, "path").(string)+" ["+member(module, "manifest").(string)+":"+line(member(module, "line"))+"]")
	}
	for _, value := range member(table, "dependsOn").([]any) {
		fields := row(value)
		truth.dependsOn = append(truth.dependsOn, "package:"+fields[0].(string)+" -> package:"+fields[1].(string)+" ["+fields[2].(string)+":"+line(fields[3])+"]")
	}
	for _, value := range member(table, "imports").([]any) {
		fields := row(value)
		truth.imports = append(truth.imports, "file:"+fields[0].(string)+" -> dir:"+fields[1].(string)+" ["+fields[0].(string)+":"+line(fields[2])+"]")
	}
	for _, value := range member(table, "unresolved").([]any) {
		fields := row(value)
		truth.unresolved = append(truth.unresolved, fields[0].(string)+": "+fields[1].(string)+" (line "+line(fields[2])+")")
	}
	truth.external = len(member(table, "external").([]any))
	return truth
}

// packageEdges are the imports between directories: what a reader of Go calls the imports of
// one package by another. A file of a directory that imports its own directory (an external
// test package) is not one.
func packageEdges(index *core.Index) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, edge := range index.Relationships {
		if edge.Type != "code:imports" || !strings.HasPrefix(edge.To, "dir:") {
			continue
		}
		path := strings.TrimPrefix(edge.From, "file:")
		from := "."
		if at := strings.LastIndexByte(path, '/'); at >= 0 {
			from = path[:at]
		}
		to := strings.TrimPrefix(edge.To, "dir:")
		key := from + " -> " + to
		if from == to || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	return sortedKeys(out)
}

func TestGoFixtureImports(t *testing.T) {
	truth := loadGoTruth(t)
	directory := copyFixture(t, goFixture, goConfig)
	if report := atlasIn(t, directory, "index"); member(report, "ok") != true {
		t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
	}
	index, failure, err := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}

	var modules []string
	for _, entity := range index.Entities {
		if entity.Type == "code:package" {
			modules = append(modules, entity.ID+" ["+cited(index, entity.EvidenceIDs)+"]")
		}
	}
	same(t, "a package for each go.mod, at the line that states its module path", sortedKeys(modules), sortedKeys(truth.modules))
	same(t, "a module that requires another module of the project depends on it", edgesWith(index, "depends_on"), sortedKeys(truth.dependsOn))

	// Imports of Go lead to directories. Every edge of the table is found, and nothing else.
	var imports []string
	for _, edge := range index.Relationships {
		if edge.Type == "code:imports" {
			for _, id := range edge.EvidenceIDs {
				imports = append(imports, edge.From+" -> "+edge.To+" ["+cited(index, []string{id})+"]")
			}
		}
	}
	same(t, "imports, each with the line of its statement", scoreOf(imports, truth.imports), perfect(13))

	var unresolved []string
	for _, claim := range index.Claims {
		if claim.Status != core.Unknown {
			continue
		}
		if strings.HasSuffix(claim.ID, "/imports-not-analysed") && strings.HasSuffix(claim.SubjectIDs[0], ".go") {
			t.Errorf("a Go file was not analysed: %s", claim.Statement)
		}
		if file, ok := strings.CutSuffix(claim.ID, "/unresolved-imports"); ok {
			_, listed, _ := strings.Cut(claim.Statement, "project: ")
			unresolved = append(unresolved, strings.TrimPrefix(file, "claim:file:")+": "+strings.TrimSuffix(listed, "."))
		}
	}
	same(t, "an import of a package that is not there is a gap, and the only one", unresolved, truth.unresolved)

	same(t, "imports between packages", packageEdges(index), []string{
		"cmd/kura -> internal/api", "cmd/kura -> internal/config", "cmd/kura -> internal/store",
		"internal/api -> internal/store", "internal/api -> internal/store/memstore", "internal/api -> pkg/money",
		"internal/legacy -> internal/store", "internal/legacy -> pkg/money",
		"internal/store -> pkg/money", "internal/store/memstore -> internal/store",
		"tools/gen -> pkg/money", "tools/gen -> tools/gen/templates",
	})
	// The table also lists the imports of the standard library and of the dependency, so that
	// it is plain that none of them is an edge.
	if truth.external != 13 || len(imports) != 13 {
		t.Errorf("%d imports outside the project in the table, %d edges", truth.external, len(imports))
	}
}

// TestGoFixtureConstants: every constant of the fixture with a number for its value is an
// entity of its file with the value as a confirmed fact at its line, and nothing else is
// (ADR 0174, ground-truth/constants.json).
func TestGoFixtureConstants(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(examples, goFixture, "ground-truth", "constants.json"))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := jsonx.Parse(string(data))
	if err != nil {
		t.Fatal(err)
	}
	var truth []string
	for _, value := range member(parsed.(jsonx.Object), "constants").([]any) {
		fields := value.([]any)
		path, name := fields[0].(string), fields[1].(string)
		truth = append(truth, "const:"+path+"/"+name+" part of file:"+path+": "+name+" is "+fields[2].(string)+" in "+path+". ["+path+":"+strconv.Itoa(int(fields[3].(float64)))+"]")
	}
	directory := copyFixture(t, goFixture, goConfig)
	if report := atlasIn(t, directory, "index"); member(report, "ok") != true {
		t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
	}
	index, failure, err := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	parts := map[string]string{}
	for _, edge := range index.Relationships {
		if edge.Type == "part_of" {
			parts[edge.From] = edge.To
		}
	}
	var found []string
	for _, entity := range index.Entities {
		if entity.Type != "code:constant" {
			continue
		}
		for _, claim := range index.Claims {
			if claim.Status == core.ConfirmedFact && len(claim.SubjectIDs) == 1 && claim.SubjectIDs[0] == entity.ID {
				found = append(found, entity.ID+" part of "+parts[entity.ID]+": "+claim.Statement+" ["+cited(index, claim.EvidenceIDs)+"]")
			}
		}
	}
	same(t, "the constants with a number, each with its value at its line", sortedKeys(found), sortedKeys(truth))
}
