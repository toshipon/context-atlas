package languages

import (
	"fmt"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
)

func TestGoModuleReader(t *testing.T) {
	reader := GoModule{}
	for path, want := range map[string]bool{"go.mod": true, "tools/gen/go.mod": true, "go.sum": false, "go.mod.bak": false, "my.go.mod": false} {
		if reader.AppliesTo(path) != want {
			t.Errorf("%s: applies = %v", path, !want)
		}
	}
	info, ok := reader.Read(core.UntrustedText(`// The module of a made-up shop.
module example.com/kura // a comment after the path

go 1.26

require example.com/ledger v1.2.0

require (
	// a comment in the block
	golang.org/x/text v0.3.0 // indirect
	"example.com/quoted" v0.1.0
)

replace example.com/ledger => ../ledger
exclude example.com/old v0.0.1
`))
	if !ok || info.Name != "example.com/kura" || info.NameLine != 2 || info.Entry != "" ||
		dependencies(info) != "example.com/ledger:6 golang.org/x/text:10 example.com/quoted:11" {
		t.Errorf("the module path and every required module with its line: %+v", info)
	}
	if info, ok := reader.Read(`module "example.com/quoted/module"`); !ok || info.Name != "example.com/quoted/module" || info.NameLine != 1 {
		t.Errorf("a quoted module path: %+v", info)
	}
	for _, manifest := range []string{"", "go 1.26\n", "module\n", "module (\n", "modules example.com/x\n"} {
		if _, ok := reader.Read(core.UntrustedText(manifest)); ok {
			t.Errorf("%q is read as a manifest", manifest)
		}
	}
}

func statementsOf(found []domaincode.ImportStatement) string {
	var out []string
	for _, statement := range found {
		out = append(out, fmt.Sprintf("%s:%d", statement.Specifier, statement.Line))
	}
	return strings.Join(out, " ")
}

func TestGoImportsFound(t *testing.T) {
	extractor := GoImports{}
	for path, want := range map[string]bool{"main.go": true, "internal/store/store_test.go": true, "main.go.txt": false, "go.mod": false, "gopher.golden": false} {
		if extractor.AppliesTo(path) != want {
			t.Errorf("%s: applies = %v", path, !want)
		}
	}
	found := extractor.FindImports(`//go:build linux

// Package main says import "not/an/import" in a comment.
package main

import "fmt"

import (
	"errors"
	store "example.com/kura/internal/store"
	. "example.com/kura/internal/dot"
	_ "example.com/kura/internal/blank"

	/* a comment */ "example.com/kura/internal/api"
)

// #include <stdio.h>
import "C"

var text = ` + "`import \"not/an/import/either\"`" + `

func main() { fmt.Println(errors.New("x"), store.X, text) }
`)
	want := "fmt:6 errors:9 example.com/kura/internal/store:10 example.com/kura/internal/dot:11 example.com/kura/internal/blank:12 example.com/kura/internal/api:14 C:18"
	if statementsOf(found) != want {
		t.Errorf("every import with its line, and nothing in comments or strings:\n got %s\nwant %s", statementsOf(found), want)
	}
	// What comes after the imports is not read: a file whose body does not parse still has
	// its imports.
	if got := statementsOf(extractor.FindImports("package broken\n\nimport \"fmt\"\n\nfunc {{{ not go\n")); got != "fmt:3" {
		t.Errorf("a body that does not parse: %s", got)
	}
	if got := extractor.FindImports("package empty\n"); got == nil || len(got) != 0 {
		t.Errorf("a file with no import has none, which is not the same as not being read: %#v", got)
	}
}

// A file whose package clause or imports do not parse cannot be read. The layer treats an
// extractor that fails on a file as one that could not read it, so the file keeps its gap
// instead of being said to import nothing.
func TestGoImportsOfAFileThatDoesNotParse(t *testing.T) {
	for _, text := range []string{"not go at all\n", "package main\n\nimport (\n\t\"fmt\"\n", "package main\nimport fmt\n"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%q was read", text)
				}
			}()
			GoImports{}.FindImports(core.UntrustedText(text))
		}()
	}
}

func TestGoImportsResolved(t *testing.T) {
	project := domaincode.ProjectView{
		HasFile: func(string) bool { return false },
		Packages: []domaincode.ProjectPackage{
			{Name: "example.com/kura", Directory: "", Reader: "go-module"},
			{Name: "example.com/kura/tools", Directory: "tools", Reader: "go-module"},
			// A manifest of another kind with a name that looks the same is not a module.
			{Name: "example.com/web", Directory: "web", Reader: "npm-manifest"},
		},
	}
	directory := func(path string) domaincode.ImportResolution {
		return domaincode.ImportResolution{Kind: domaincode.ResolvedDirectory, Path: path}
	}
	external := domaincode.ImportResolution{Kind: domaincode.ResolvedExternal}
	unresolved := domaincode.ImportResolution{Kind: domaincode.Unresolved}
	for specifier, want := range map[string]domaincode.ImportResolution{
		"fmt":                             external,
		"net/http":                        external,
		"C":                               external,
		"golang.org/x/text/language":      external,
		"example.com/kuraextra/x":         external,
		"example.com/web/client":          external,
		"example.com/kura":                directory(""),
		"example.com/kura/internal/store": directory("internal/store"),
		// The longest module path that holds the import is its module: a module in a module.
		"example.com/kura/tools/gen": directory("tools/gen"),
		"example.com/kura/tools":     directory("tools"),
		// Relative imports name a directory from the importing file's.
		"./local":     directory("cmd/kura/local"),
		"../../pkg/a": directory("pkg/a"),
		"../../../..": unresolved,
		"":            unresolved,
	} {
		got := GoImports{}.Resolve(domaincode.ImportStatement{Specifier: specifier, Line: 1}, "cmd/kura/main.go", project)
		if got != want {
			t.Errorf("%q: %+v, want %+v", specifier, got, want)
		}
	}
	nested := domaincode.ProjectView{Packages: []domaincode.ProjectPackage{{Name: "example.com/shop", Directory: "examples/shop", Reader: "go-module"}}}
	if got := (GoImports{}).Resolve(domaincode.ImportStatement{Specifier: "example.com/shop/internal/cart"}, "examples/shop/main.go", nested); got != directory("examples/shop/internal/cart") {
		t.Errorf("a module whose go.mod is not at the root: %+v", got)
	}
}

// What a Go file says its package is for: the comment above its package clause, when it begins
// with "Package <name>", to the end of its first sentence (ADR 0065).
func TestWhatAGoFileSaysItsPackageIsFor(t *testing.T) {
	var describer domaincode.DirectoryDescriber = GoPackageComment{}
	for name, test := range map[string]struct {
		content    string
		text       string
		start, end int
	}{
		"a comment of two sentences over two lines": {"// Copyright: none.\n\n// Package stock counts what is on the\n// shelves. It reads no file.\npackage stock\n", "Package stock counts what is on the shelves.", 3, 4},
		"a comment of one line":                     {"// Package api serves the API\npackage api\n", "Package api serves the API", 1, 1},
		"a comment that does not name the package":  {"// This is the API.\npackage api\n", "", 0, 0},
		"no comment":                      {"package api\n", "", 0, 0},
		"a comment apart from the clause": {"// Package api serves.\n\npackage api\n", "", 0, 0},
		"a file that does not parse":      {"// Package api serves.\npackage\n", "", 0, 0},
	} {
		text, start, end, ok := describer.Describe(core.UntrustedText(test.content))
		if ok != (test.text != "") || text != test.text || start != test.start || end != test.end {
			t.Errorf("%s: %q %d-%d %v, want %q %d-%d", name, text, start, end, ok, test.text, test.start, test.end)
		}
	}
}

// What a README says its directory is for: the first sentence of its first paragraph after the
// title (ADR 0065).
func TestWhatAReadmeSaysItsDirectoryIsFor(t *testing.T) {
	var describer domaincode.DirectoryDescriber = Readme{}
	for name, test := range map[string]struct {
		content    string
		text       string
		start, end int
	}{
		"a title, a badge and a paragraph": {"# The API\n\n![badge](b.svg)\n\nThe API serves the orders\nof the shop. It listens.\n", "The API serves the orders of the shop.", 5, 6},
		"a title underlined":               {"The API\n=======\n\nServes orders.\n", "Serves orders.", 4, 4},
		"a paragraph in Japanese":          {"# API\n\n注文を受け付けます。ポートは一つです。\n", "注文を受け付けます。", 3, 3},
		"a paragraph with no full stop":    {"# API\n\nServes orders\n\nMore.\n", "Serves orders", 3, 3},
		"a fence and a list before it":     {"# API\n\n```sh\nrun it.\n```\n\n- an item.\n\nIt serves.\n", "It serves.", 9, 9},
		"nothing but a title and a list":   {"# API\n\n- one.\n", "", 0, 0},
	} {
		text, start, end, ok := describer.Describe(core.UntrustedText(test.content))
		if ok != (test.text != "") || text != test.text || start != test.start || end != test.end {
			t.Errorf("%s: %q %d-%d %v, want %q %d-%d", name, text, start, end, ok, test.text, test.start, test.end)
		}
	}
}

func TestGoConstants(t *testing.T) {
	reader := GoConstants{}
	if !reader.AppliesTo("internal/cli/ask.go") || reader.AppliesTo("go.mod") {
		t.Error("a Go file only")
	}
	constants := reader.Constants(core.UntrustedText(`package cli

import "time"

const (
	// The seconds a model is given.
	defaultAskTimeout = 120
	changesTimeout    = 10 * time.Second
	ratio             = 0.5
	enabled           = true
	name              = "a string is not a value of a setting"
	first             = iota
	derived           = defaultAskTimeout * 2
)

const maxRetries int = 3

func f() {
	const local = 7
}
`))
	var got []string
	for _, constant := range constants {
		got = append(got, fmt.Sprintf("%s=%s:%d", constant.Name, constant.Value, constant.Line))
	}
	want := "defaultAskTimeout=120:7 changesTimeout=10 * time.Second:8 ratio=0.5:9 enabled=true:10 derived=defaultAskTimeout * 2:13 maxRetries=3:16"
	if strings.Join(got, " ") != want {
		t.Errorf("the constants of the top level with a number or a truth value, each with its line:\n got %s\nwant %s", strings.Join(got, " "), want)
	}
	if reader.Constants("package broken\nconst (") != nil {
		t.Error("a file that does not parse has no constants")
	}
}
