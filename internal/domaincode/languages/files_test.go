package languages

import (
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
)

type about struct {
	text, from string
	start, end int
}

func aboutOf(describer domaincode.FileDescriber, content string) about {
	text, start, end, from, ok := describer.About(core.UntrustedText(content))
	if !ok {
		return about{}
	}
	return about{text, from, start, end}
}

// What a Go file says of itself: the first comment before its package clause (ADR 0081).
func TestWhatAGoFileSaysOfItself(t *testing.T) {
	for name, test := range map[string]struct {
		content string
		want    about
	}{
		"a file comment apart from the clause": {"// The diagram of the containers, by\n// layer. It reads no file.\n\npackage wiki\n", about{"The diagram of the containers, by layer.", "file comment", 1, 2}},
		"a package comment":                    {"// Package wiki plans a wiki.\npackage wiki\n", about{"Package wiki plans a wiki.", "package comment", 1, 1}},
		"a build constraint first":             {"//go:build linux\n\n// Reads the clock of Linux.\npackage clock\n", about{"Reads the clock of Linux.", "file comment", 3, 3}},
		"a copyright first":                    {"// Copyright 2026 Someone.\n\n// Reads orders.\npackage orders\n", about{"Reads orders.", "file comment", 3, 3}},
		"a block comment":                      {"/*\nWrites the page.\nIt is one file.\n*/\npackage page\n", about{"Writes the page.", "file comment", 2, 2}},
		"a sentence that ends at a blank line": {"// Reads orders\n//\n// More.\npackage orders\n", about{"Reads orders", "file comment", 1, 1}},
		"no comment":                           {"package wiki\n", about{}},
		"a comment after the clause":           {"package wiki\n\n// Plan plans.\nfunc Plan() {}\n", about{}},
		"a file that does not parse":           {"// Reads.\npackage\n", about{}},
	} {
		if got := aboutOf(GoFile{}, test.content); got != test.want {
			t.Errorf("%s: %+v, want %+v", name, got, test.want)
		}
	}
}

// What a file of TypeScript or JavaScript says of itself: a JSDoc that is the first thing in
// it, and not the comment of a declaration (ADR 0081).
func TestWhatAnEcmascriptFileSaysOfItself(t *testing.T) {
	for name, test := range map[string]struct {
		content string
		want    about
	}{
		"before the imports":        {"/**\n * The width of the panel, in pixels. It is kept.\n */\nimport { a } from './a.ts';\n", about{"The width of the panel, in pixels.", "file comment", 2, 2}},
		"before a blank line":       {"/** Where the data goes. */\n\nexport const A = 1;\n", about{"Where the data goes.", "file comment", 1, 1}},
		"over two lines":            {"/**\n * Learning in the browser: what\n * answers come to.\n *\n * More.\n */\n\nexport {};\n", about{"Learning in the browser: what answers come to.", "file comment", 2, 3}},
		"the comment of a function": {"/** Adds. */\nexport function add() {}\n", about{}},
		"not first in the file":     {"import { a } from './a.ts';\n/** Adds. */\n\nexport {};\n", about{}},
		"a line comment":            {"// Adds.\n\nexport {};\n", about{}},
		"a comment not closed":      {"/** Adds.\n", about{}},
	} {
		if got := aboutOf(EcmascriptFile{}, test.content); got != test.want {
			t.Errorf("%s: %+v, want %+v", name, got, test.want)
		}
	}
}

// The names a file declares that other code can use, in the order of the file (ADR 0081).
func TestTheNamesAFileDeclares(t *testing.T) {
	for name, test := range map[string]struct {
		describer domaincode.FileDescriber
		content   string
		want      []domaincode.Declared
	}{
		"Go": {GoFile{}, "package wiki\n\nimport \"strings\"\n\nconst Limit = 3\nconst hidden = 1\n\ntype Plan struct{}\n\nfunc (Plan) Method() {}\n\nfunc Build() Plan { return Plan{} }\n\nvar (\n\tOne, two = 1, 2\n)\n\nfunc helper() { _ = strings.ToLower }\n",
			[]domaincode.Declared{{Name: "Plan", Line: 8}, {Name: "Build", Line: 12}, {Name: "Limit", Line: 5}, {Name: "One", Line: 15}}},
		"Go that does not parse": {GoFile{}, "package wiki\n\nfunc Build( {\n", nil},
		"TypeScript": {EcmascriptFile{}, "import { a } from './a.ts';\n\nexport function contextFor() {}\nexport const LIMIT = 3;\nconst hidden = 1;\nexport interface Lookup {}\nexport default class Page {}\nexport type Words = string;\n  export const nested = 1;\n// export function commented() {}\nexport async function load() {}\n",
			[]domaincode.Declared{{Name: "contextFor", Line: 3}, {Name: "LIMIT", Line: 4}, {Name: "Lookup", Line: 6}, {Name: "Page", Line: 7}, {Name: "Words", Line: 8}, {Name: "load", Line: 11}}},
	} {
		if got := test.describer.Declares(core.UntrustedText(test.content)); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: %+v, want %+v", name, got, test.want)
		}
	}
}

// Names are every name a Go file declares at its top level, exported or not: what the code of its
// package may use (the ninth interviews). Methods and the blank name are not among them.
func TestTheNamesAGoFileGivesItsPackage(t *testing.T) {
	source := "package p\n\ntype rows struct{}\n\nfunc (rows) arrange() {}\n\nfunc ArrangeRows() {}\n\nfunc layout() {}\n\nvar _ = 1\n\nconst limit = 3\n"
	var got []string
	for _, name := range (GoFile{}).Names(core.UntrustedText(source)) {
		got = append(got, name.Name)
	}
	if strings.Join(got, ",") != "rows,ArrangeRows,layout,limit" {
		t.Errorf("names: %v", got)
	}
	var exported []string
	for _, name := range (GoFile{}).Declares(core.UntrustedText(source)) {
		exported = append(exported, name.Name)
	}
	if strings.Join(exported, ",") != "ArrangeRows" {
		t.Errorf("declares: %v", exported)
	}
}
