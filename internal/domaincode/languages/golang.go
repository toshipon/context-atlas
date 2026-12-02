package languages

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
)

// Go, read with the standard library's own parser (ADR 0021). A package of Go is the files of
// one directory, so an import resolves to a directory: the module that holds it is the one
// whose path is the longest prefix of the import, found by its go.mod, and the rest of the
// import is a directory under that go.mod. An import no module of the project holds is the
// standard library or a dependency. It does not read `replace` directives, `go.work`,
// `vendor/` or build constraints: every file is read, whatever it is built for.

const goModuleReaderID = "go-module"

// GoModule reads `go.mod`: the module path, where it is stated, and the modules it requires.
// It reads the directives line by line and is not the go command's parser.
type GoModule struct{}

// ReaderID returns "go-module".
func (GoModule) ReaderID() string { return goModuleReaderID }

// AppliesTo reports whether a path is a go.mod.
func (GoModule) AppliesTo(path string) bool {
	return path == "go.mod" || strings.HasSuffix(path, "/go.mod")
}

// modulePath reads a module path as go.mod writes it: bare, or in either kind of quotes.
func modulePath(field string) (string, bool) {
	if strings.HasPrefix(field, `"`) || strings.HasPrefix(field, "`") {
		unquoted, err := strconv.Unquote(field)
		if err != nil {
			return "", false
		}
		field = unquoted
	}
	if field == "" || field == "(" || field == ")" || strings.ContainsAny(field, " \t\"`") {
		return "", false
	}
	return field, true
}

// Read reads a go.mod. It returns false when no module path is stated.
func (GoModule) Read(content core.UntrustedText) (domaincode.ManifestInfo, bool) {
	info := domaincode.ManifestInfo{Dependencies: []domaincode.Dependency{}}
	// The directive of the block a line is in, or empty outside a block.
	block := ""
	for position, raw := range strings.Split(string(content), "\n") {
		line := raw
		if at := strings.Index(line, "//"); at >= 0 {
			line = line[:at]
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if block != "" {
			if fields[0] == ")" {
				block = ""
			} else if block == "require" {
				if path, ok := modulePath(fields[0]); ok {
					info.Dependencies = append(info.Dependencies, domaincode.Dependency{Name: path, Line: position + 1})
				}
			}
			continue
		}
		if len(fields) >= 2 && fields[1] == "(" {
			block = fields[0]
			continue
		}
		switch fields[0] {
		case "module":
			if len(fields) == 2 && info.Name == "" {
				if path, ok := modulePath(fields[1]); ok {
					info.Name, info.NameLine = path, position+1
				}
			}
		case "require":
			if len(fields) >= 2 {
				if path, ok := modulePath(fields[1]); ok {
					info.Dependencies = append(info.Dependencies, domaincode.Dependency{Name: path, Line: position + 1})
				}
			}
		}
	}
	return info, info.Name != ""
}

// GoImports finds and resolves the imports of Go files.
type GoImports struct{}

// ExtractorID returns "go-imports".
func (GoImports) ExtractorID() string { return "go-imports" }

// AppliesTo reports whether a path is a Go file.
func (GoImports) AppliesTo(path string) bool { return strings.HasSuffix(path, ".go") }

// FindImports returns the imports of a file, in the order they appear. Only the package clause
// and the imports are parsed; what follows them is not read. It panics on a file whose package
// clause or imports do not parse: the code structure layer takes an extractor that fails as
// one that could not read the file, which is what it is, and keeps the file's gap.
func (GoImports) FindImports(content core.UntrustedText) []domaincode.ImportStatement {
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, "", string(content), parser.ImportsOnly|parser.SkipObjectResolution)
	if err != nil || parsed == nil {
		panic("the package clause or the imports do not parse as Go")
	}
	statements := []domaincode.ImportStatement{}
	for _, spec := range parsed.Imports {
		if len(statements) >= maxStatements {
			break
		}
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		statements = append(statements, domaincode.ImportStatement{Specifier: path, Line: files.Position(spec.Path.Pos()).Line})
	}
	return statements
}

// GoPackageComment says what a directory is for by the comment above the package clause of
// its Go files (ADR 0065); doc.go comes first, as Go keeps the comment of a package there.
type GoPackageComment struct{}

// AppliesTo reports whether a path is a Go file.
func (GoPackageComment) AppliesTo(path string) bool { return strings.HasSuffix(path, ".go") }

// Rank puts doc.go before the other files.
func (GoPackageComment) Rank(path string) int {
	if path == "doc.go" || strings.HasSuffix(path, "/doc.go") {
		return 1
	}
	return 2
}

// From is how the claim names where its sentence comes from.
func (GoPackageComment) From() string { return "package comment" }

// Describe reads the comment above the package clause, when it begins with "Package <name>" as
// the convention of Go has it, to the end of its first sentence. A file whose package clause
// does not parse says nothing.
func (GoPackageComment) Describe(content core.UntrustedText) (string, int, int, bool) {
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, "", string(content), parser.PackageClauseOnly|parser.ParseComments)
	if err != nil || parsed == nil || parsed.Doc == nil || parsed.Name == nil {
		return "", 0, 0, false
	}
	var words []string
	start, end := 0, 0
	for _, comment := range parsed.Doc.List {
		line := strings.TrimSpace(strings.TrimPrefix(comment.Text, "//"))
		if !strings.HasPrefix(comment.Text, "//") {
			return "", 0, 0, false
		}
		at := files.Position(comment.Pos()).Line
		if start == 0 {
			if !strings.HasPrefix(line, "Package "+parsed.Name.Name+" ") && line != "Package "+parsed.Name.Name {
				return "", 0, 0, false
			}
			start = at
		}
		end = at
		for _, word := range strings.Fields(line) {
			words = append(words, word)
			if strings.HasSuffix(word, ".") {
				return strings.Join(words, " "), start, end, true
			}
		}
	}
	return strings.Join(words, " "), start, end, len(words) > 0
}

// Resolve says which directory an import leads to.
func (GoImports) Resolve(statement domaincode.ImportStatement, fromPath string, project domaincode.ProjectView) domaincode.ImportResolution {
	unresolved := domaincode.ImportResolution{Kind: domaincode.Unresolved}
	directory := func(path string, ok bool) domaincode.ImportResolution {
		if !ok {
			return unresolved
		}
		return domaincode.ImportResolution{Kind: domaincode.ResolvedDirectory, Path: path}
	}
	specifier := statement.Specifier
	if specifier == "" {
		return unresolved
	}
	// A relative import, which only GOPATH allowed, names a directory from the file's own.
	if specifier == "." || specifier == ".." || strings.HasPrefix(specifier, "./") || strings.HasPrefix(specifier, "../") {
		return directory(joinPath(directoryOf(fromPath), specifier))
	}
	holder := -1
	for position, candidate := range project.Packages {
		if candidate.Reader != goModuleReaderID {
			continue
		}
		if specifier != candidate.Name && !strings.HasPrefix(specifier, candidate.Name+"/") {
			continue
		}
		if holder < 0 || len(candidate.Name) > len(project.Packages[holder].Name) {
			holder = position
		}
	}
	if holder < 0 {
		return domaincode.ImportResolution{Kind: domaincode.ResolvedExternal}
	}
	module := project.Packages[holder]
	return directory(joinPath(module.Directory, strings.TrimPrefix(specifier[len(module.Name):], "/")))
}

// GoConstants reads the constants a Go file declares at its top level whose value is a number
// or a truth value (ADR 0174): `defaultAskTimeout = 120`, `changesTimeout = 10 * time.Second`.
// A string is left out: it is a word of the code more often than a value someone looks up, and
// may be a secret. A constant with no value of its own (iota, the line above repeated) is left
// out too.
type GoConstants struct{}

// The longest value a constant is kept with, in bytes of its source text.
const maxConstantValue = 80

// AppliesTo reports whether a path is a Go file.
func (GoConstants) AppliesTo(path string) bool { return strings.HasSuffix(path, ".go") }

// Constants returns the constants of a file, in its order, each with the source text of its
// value and its line. A file that does not parse has none.
func (GoConstants) Constants(content core.UntrustedText) []domaincode.Constant {
	files := token.NewFileSet()
	text := string(content)
	parsed, err := parser.ParseFile(files, "", text, parser.SkipObjectResolution)
	if err != nil || parsed == nil {
		return nil
	}
	var out []domaincode.Constant
	for _, declaration := range parsed.Decls {
		general, ok := declaration.(*ast.GenDecl)
		if !ok || general.Tok != token.CONST {
			continue
		}
		for _, spec := range general.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Values) != len(value.Names) {
				continue
			}
			for i, name := range value.Names {
				expression := value.Values[i]
				start, end := files.Position(expression.Pos()).Offset, files.Position(expression.End()).Offset
				if name.Name == "_" || !aValue(expression) || end-start > maxConstantValue || strings.Contains(text[start:end], "\n") {
					continue
				}
				out = append(out, domaincode.Constant{Name: name.Name, Value: text[start:end], Line: files.Position(name.Pos()).Line})
			}
		}
	}
	return out
}

// aValue says whether an expression is a number or a truth value: made of numbers, names and
// operators, with a number in it, or the name true or false.
func aValue(expression ast.Expr) bool {
	if name, ok := expression.(*ast.Ident); ok {
		return name.Name == "true" || name.Name == "false"
	}
	number, plain := false, true
	ast.Inspect(expression, func(node ast.Node) bool {
		switch typed := node.(type) {
		case nil, *ast.Ident, *ast.SelectorExpr, *ast.BinaryExpr, *ast.ParenExpr, *ast.UnaryExpr, *ast.CallExpr:
		case *ast.BasicLit:
			number = number || typed.Kind == token.INT || typed.Kind == token.FLOAT
			plain = plain && (typed.Kind == token.INT || typed.Kind == token.FLOAT)
		default:
			plain = false
		}
		return plain
	})
	return number && plain
}
