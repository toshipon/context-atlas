package languages

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
)

// The names of the tests a file declares (ADR 0194), read from its text. No test is run, and
// whether one is skipped is not read.

// GoTests reads the tests of a `_test.go` file: its functions named Test, Fuzz, Example or
// Benchmark. A subtest has no name before it runs, and is not read.
type GoTests struct{}

// AppliesTo reports whether a path is a file of tests of Go.
func (GoTests) AppliesTo(path string) bool { return strings.HasSuffix(path, "_test.go") }

var goTestName = regexp.MustCompile(`^(?:Test|Fuzz|Example|Benchmark)(?:$|[^a-z])`)

// Tests returns the tests of a file; a file that does not parse has none.
func (GoTests) Tests(content core.UntrustedText) []domaincode.Declared {
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, "", string(content), parser.SkipObjectResolution)
	if err != nil || parsed == nil {
		return nil
	}
	var out []domaincode.Declared
	for _, declaration := range parsed.Decls {
		if function, ok := declaration.(*ast.FuncDecl); ok && function.Recv == nil && goTestName.MatchString(function.Name.Name) {
			out = append(out, domaincode.Declared{Name: function.Name.Name, Line: files.Position(function.Name.Pos()).Line})
		}
	}
	return out
}

// EcmascriptTests reads the tests of a file of TypeScript or JavaScript: what `it`, `test` and
// `describe` are called with first, when that is a quoted string. A name put together when the
// test runs (a template, `it.each`) is not read.
type EcmascriptTests struct{}

// AppliesTo reports whether a path has an extension of the language.
func (EcmascriptTests) AppliesTo(path string) bool { return EcmascriptImports{}.AppliesTo(path) }

var (
	ecmascriptTest = regexp.MustCompile(`(?m)(?:^|[^\w$.'"])(?:it|test|describe)(?:\.(?:only|skip|concurrent|sequential|fails|todo))?\(\s*('(?:[^'\\\n]|\\.)*'|"(?:[^"\\\n]|\\.)*")`)
	escaped        = regexp.MustCompile(`\\(.)`)
)

// Tests returns the tests of a file, in its order.
func (EcmascriptTests) Tests(content core.UntrustedText) []domaincode.Declared {
	code := blankNonCode(string(content))
	var out []domaincode.Declared
	for _, at := range ecmascriptTest.FindAllStringSubmatchIndex(code, -1) {
		name := escaped.ReplaceAllString(code[at[2]+1:at[3]-1], "$1")
		out = append(out, domaincode.Declared{Name: name, Line: strings.Count(code[:at[2]], "\n") + 1})
	}
	return out
}

// PythonTests reads the tests of a file of Python: its functions and methods named `test…`.
type PythonTests struct{}

// AppliesTo reports whether a path is a file of Python.
func (PythonTests) AppliesTo(path string) bool { return PythonImports{}.AppliesTo(path) }

var pythonTest = regexp.MustCompile(`(?m)^[ \t]*(?:async[ \t]+)?def[ \t]+(test\w*)[ \t]*\(`)

// Tests returns the tests of a file, in its order.
func (PythonTests) Tests(content core.UntrustedText) []domaincode.Declared {
	code := blankPython(string(content))
	var out []domaincode.Declared
	for _, at := range pythonTest.FindAllStringSubmatchIndex(code, -1) {
		out = append(out, domaincode.Declared{Name: code[at[2]:at[3]], Line: strings.Count(code[:at[2]], "\n") + 1})
	}
	return out
}
