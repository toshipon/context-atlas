package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A repository that holds synthetic fixtures and recorded test data next to its own files
// (ADR 0021). Most of its entities are made up.
var filesWithFixtures = []string{
	"README.md", "# Shop\n",
	"own.notes", "entity component:own Our own service",
	"examples/shop/source/a.notes", "entity component:made-up-a Made-up A\nentity component:made-up-b Made-up B",
	// Inside a directory that is reported already: not reported again.
	"examples/shop/testdata/b.notes", "entity component:made-up-c Made-up C",
	"testdata/recorded.notes", "entity component:recorded Recorded output",
	"internal/cli/testdata/c.notes", "entity component:recorded-cli Recorded output of the command line",
	"packages/web/test/golden/d.notes", "entity component:golden A golden document",
	"src/__fixtures__/e.notes", "entity component:fixture A fixture",
	// A file named like one is not a directory of them.
	"docs/examples", "not a directory",
	// A Go package named like one is code: Go compiles every directory but testdata. What is
	// under it is looked at.
	"internal/fixtures/load.go", "package fixtures\n",
	"internal/fixtures/load_test.go", "package fixtures\n",
	"tools/fixture/only_test.go", "package fixture\n",
	// What no source reads is not reported; a hidden directory is read, and is.
	"node_modules/lib/fixtures/f.notes", "entity component:installed Installed",
	".hidden/testdata/g.notes", "entity component:hidden Hidden",
}

var fixturesFound = []any{".hidden/testdata/", "examples/", "internal/cli/testdata/", "packages/web/test/golden/", "src/__fixtures__/", "testdata/", "tools/fixture/"}

func TestInitSaysWhichDirectoriesLookLikeFixturesAndLeavesThemIn(t *testing.T) {
	p := newProject(t, "", filesWithFixtures...)
	code, output := p.json("init", "--adapter", "filesystem")
	expect(t, "exit code", code, 0)
	same(t, "what looks like fixtures or test data", at(output, "fixtures"), fixturesFound)
	same(t, "nothing is left out unless asked", at(output, "ignored"), []any{})
	expect(t, "the configuration is the one init always writes", p.read(".atlas/config.json"), "{\n  \"version\": 1,\n  \"sources\": [\n    {\n      \"id\": \"src:project\",\n      \"adapter\": \"filesystem\",\n      \"root\": \".\",\n      \"description\": \"Project files\",\n      \"tfvars\": true,\n      \"sections\": true,\n      \"features\": true\n    }\n  ]\n}\n")

	_, text, _ := newProject(t, "", filesWithFixtures...).atlas("init", "--adapter", "filesystem")
	for _, want := range []string{
		"7 directories look like fixtures or test data: .hidden/testdata/, examples/, internal/cli/testdata/, packages/web/test/golden/, src/__fixtures__/, testdata/, tools/fixture/.",
		"They are indexed. To leave them out, run atlas init --ignore-fixtures, or add them to \"ignore\" in .atlas/config.json.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("init does not say %q:\n%s", want, text)
		}
	}

	_, output = newProject(t, "", "README.md", "# Plain\n").json("init", "--adapter", "filesystem")
	same(t, "a project without them", at(output, "fixtures"), []any{})

	// A name that would write to the terminal is not followed, and so never printed.
	_, text, _ = newProject(t, "", "clear\x1b[2J/examples/a.notes", "entity component:a A", "rtl\u202e/testdata/b.notes", "entity component:b B").atlas("init", "--adapter", "filesystem")
	if strings.Contains(text, "\x1b") || strings.Contains(text, "\u202e") || strings.Contains(text, "look like fixtures") {
		t.Errorf("a name with a control character: %q", text)
	}
}

func TestInitLeavesOutFixturesWhenAsked(t *testing.T) {
	p := newProject(t, "", filesWithFixtures...)
	code, output := p.json("init", "--adapter", "filesystem", "--ignore-fixtures")
	expect(t, "exit code", code, 0)
	anchored := []any{"/.hidden/testdata/", "/examples/", "/internal/cli/testdata/", "/packages/web/test/golden/", "/src/__fixtures__/", "/testdata/", "/tools/fixture/"}
	same(t, "what is left out, anchored at the root", at(output, "ignored"), anchored)
	config, err := jsonx.Parse(p.read(".atlas/config.json"))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "written into the source's ignore list", at(config, "sources.0.ignore"), anchored)

	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatalf("index: %s", stderr)
	}
	_, inspected := p.json("search", "Made-up")
	if hits, _ := inspected.Get("hits"); len(hits.([]any)) != 0 {
		t.Errorf("an entity of a fixture was indexed: %v", hits)
	}
	if code, _, _ := p.atlas("inspect", "component:own"); code != 0 {
		t.Error("the project's own entity is not indexed")
	}

	// Only what was found is left out; a directory that only resembles one is not.
	_, text, _ := newProject(t, "", "README.md", "# Plain\n", "docs/examples.md", "x").atlas("init", "--adapter", "filesystem", "--ignore-fixtures")
	if !strings.Contains(text, "No directory looks like fixtures or test data; nothing is left out.") {
		t.Errorf("nothing to leave out: %s", text)
	}
}

func TestDoctorWarnsWhenMostEntitiesComeFromFixtures(t *testing.T) {
	needsGit(t)
	p := newProject(t, "", filesWithFixtures...)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(p.directory))
	p.json("init", "--adapter", "filesystem")
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatalf("index: %s", stderr)
	}
	_, output := p.json("doctor")
	expect(t, "a warning, with where they come from and what to do", checks(output)["fixtures"],
		"warning: 8 of 10 entities come from directories that look like fixtures or test data (.hidden/testdata/, examples/, internal/cli/testdata/, packages/web/test/golden/, src/__fixtures__/, testdata/). "+
			"The explorer and search will mostly show them. To leave them out, add them to \"ignore\" in .atlas/config.json, as atlas init --ignore-fixtures does.")

	// Some, not most: said, and not a warning.
	few := newProject(t, "", "own.notes", "entity component:own Own\nentity component:other Other", "testdata/r.notes", "entity component:recorded Recorded")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(few.directory))
	few.json("init", "--adapter", "filesystem")
	few.atlas("index")
	_, output = few.json("doctor")
	expect(t, "a few", checks(output)["fixtures"], "ok: 1 of 3 entities come from directories that look like fixtures or test data (testdata/).")

	// A Go package named like one is code here too: the code structure, which this build
	// indexes with, says which files are Go.
	code := newProject(t, "", "own.notes", "entity component:own Own", "internal/fixtures/load.go", "package fixtures\n", "internal/fixtures/load.notes", "entity component:loader Loader")
	code.catalog = BuiltInDomains
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(code.directory))
	code.json("init", "--adapter", "filesystem")
	code.atlas("index")
	_, output = code.json("doctor")
	if found, listed := checks(output)["fixtures"]; listed {
		t.Errorf("a Go package is counted as fixtures: %s", found)
	}

	// None: no line at all.
	ignored := newProject(t, "", filesWithFixtures...)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(ignored.directory))
	ignored.json("init", "--adapter", "filesystem", "--ignore-fixtures")
	ignored.atlas("index")
	_, output = ignored.json("doctor")
	if found, listed := checks(output)["fixtures"]; listed {
		t.Errorf("a project whose fixtures are left out: %s", found)
	}
}
