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

// What a file says of itself, and the names it declares (ADR 0081).

const (
	fromFileComment    = "file comment"
	fromPackageComment = "package comment"
)

// commentLine is a line of a comment without its marks, and the line of the file it is on.
type commentLine struct {
	text string
	line int
}

// firstSentence is the first sentence of the first paragraph of the lines of a comment: up to
// a word that ends with a full stop, a 。, or the end of the paragraph.
func firstSentence(lines []commentLine) (string, int, int, bool) {
	var words []string
	start, end := 0, 0
	for _, current := range lines {
		text := strings.TrimSpace(current.text)
		if text == "" {
			if start != 0 {
				break
			}
			continue
		}
		if start == 0 {
			start = current.line
		}
		end = current.line
		if cut := strings.Index(text, "。"); cut >= 0 {
			words = append(words, text[:cut+len("。")])
			return strings.Join(words, " "), start, end, true
		}
		for _, word := range strings.Fields(text) {
			words = append(words, word)
			if strings.HasSuffix(word, ".") {
				return strings.Join(words, " "), start, end, true
			}
		}
	}
	return strings.Join(words, " "), start, end, len(words) > 0
}

// GoFile reads what a Go file says of itself: the first comment before its package clause, but
// for build constraints, directives and a copyright; and the names it exports at the top level.
type GoFile struct{}

// AppliesTo reports whether a path is a Go file.
func (GoFile) AppliesTo(path string) bool { return strings.HasSuffix(path, ".go") }

// Whether a comment of Go is a directive (//go:build, //go:generate, //line) or a constraint.
var goDirective = regexp.MustCompile(`^//(?:[a-z0-9]+:\S|line |\s*\+build)`)

// About returns the first sentence of the first comment before the package clause.
func (GoFile) About(content core.UntrustedText) (string, int, int, string, bool) {
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, "", string(content), parser.PackageClauseOnly|parser.ParseComments)
	if err != nil || parsed == nil || parsed.Name == nil {
		return "", 0, 0, "", false
	}
	for _, group := range parsed.Comments {
		if group.End() >= parsed.Package {
			break
		}
		var lines []commentLine
		for _, comment := range group.List {
			at := files.Position(comment.Pos()).Line
			if goDirective.MatchString(comment.Text) {
				continue
			}
			if text, line := strings.CutPrefix(comment.Text, "//"); line {
				lines = append(lines, commentLine{text, at})
				continue
			}
			body := strings.TrimSuffix(strings.TrimPrefix(comment.Text, "/*"), "*/")
			for offset, text := range strings.Split(body, "\n") {
				lines = append(lines, commentLine{text, at + offset})
			}
		}
		text, start, end, ok := firstSentence(lines)
		if !ok || strings.HasPrefix(text, "Copyright") || strings.HasPrefix(text, "SPDX-License-Identifier") {
			continue
		}
		from := fromFileComment
		if text == "Package "+parsed.Name.Name || strings.HasPrefix(text, "Package "+parsed.Name.Name+" ") {
			from = fromPackageComment
		}
		return text, start, end, from, true
	}
	return "", 0, 0, "", false
}

// Declares returns the types and functions the file exports at its top level, not methods, in
// the order of the file, and then its variables and constants. A file that does not parse
// declares nothing.
func (GoFile) Declares(content core.UntrustedText) []domaincode.Declared {
	return goDeclared(content, true)
}

// Names returns every name the file declares at its top level, exported or not, not methods, as
// Declares orders them: what the code of its package may use (the ninth interviews).
func (GoFile) Names(content core.UntrustedText) []domaincode.Declared {
	return goDeclared(content, false)
}

func goDeclared(content core.UntrustedText, exportedOnly bool) []domaincode.Declared {
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, "", string(content), parser.SkipObjectResolution)
	if err != nil || parsed == nil {
		return nil
	}
	// Types and functions say most of what a file is for: they come first, then the values.
	var out, values []domaincode.Declared
	add := func(to *[]domaincode.Declared, name *ast.Ident) {
		if name != nil && name.Name != "_" && (name.IsExported() || !exportedOnly) {
			*to = append(*to, domaincode.Declared{Name: name.Name, Line: files.Position(name.Pos()).Line})
		}
	}
	for _, declaration := range parsed.Decls {
		switch declared := declaration.(type) {
		case *ast.FuncDecl:
			if declared.Recv == nil {
				add(&out, declared.Name)
			}
		case *ast.GenDecl:
			for _, spec := range declared.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					add(&out, spec.Name)
				case *ast.ValueSpec:
					for _, name := range spec.Names {
						add(&values, name)
					}
				}
			}
		}
	}
	return append(out, values...)
}

// EcmascriptFile reads what a file of TypeScript or JavaScript says of itself: a `/** … */`
// that is the first thing in the file and is followed by a blank line or an import, as the
// comment of a declaration is not; and the names it exports by a declaration.
type EcmascriptFile struct{}

// AppliesTo reports whether a path has an extension of the language.
func (EcmascriptFile) AppliesTo(path string) bool { return EcmascriptImports{}.AppliesTo(path) }

// About returns the first sentence of the comment the file begins with.
func (EcmascriptFile) About(content core.UntrustedText) (string, int, int, string, bool) {
	text := strings.TrimPrefix(string(content), "\xef\xbb\xbf")
	leading := len(text) - len(strings.TrimLeft(text, " \t\r\n"))
	if !strings.HasPrefix(text[leading:], "/**") {
		return "", 0, 0, "", false
	}
	closing := strings.Index(text[leading+3:], "*/")
	if closing < 0 {
		return "", 0, 0, "", false
	}
	end := leading + 3 + closing + 2
	after, _, _ := strings.Cut(text[end:], "\n")
	if strings.TrimSpace(after) != "" {
		return "", 0, 0, "", false
	}
	next := ""
	if _, rest, found := strings.Cut(text[end:], "\n"); found {
		next, _, _ = strings.Cut(rest, "\n")
	}
	if next = strings.TrimSpace(next); next != "" && !strings.HasPrefix(next, "import ") && !strings.HasPrefix(next, "import{") {
		return "", 0, 0, "", false
	}
	first := strings.Count(text[:leading], "\n") + 1
	var lines []commentLine
	for offset, line := range strings.Split(text[leading+3:end-2], "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimSpace(strings.TrimPrefix(line, "*"))
		if strings.HasPrefix(line, "@") {
			break
		}
		lines = append(lines, commentLine{line, first + offset})
	}
	sentence, start, last, ok := firstSentence(lines)
	return sentence, start, last, fromFileComment, ok
}

var exported = regexp.MustCompile(`^export\s+(?:default\s+)?(?:declare\s+)?(?:abstract\s+)?(?:async\s+)?(?:function\s*\*?|class|const|let|var|interface|type|enum|namespace)\s+([A-Za-z_$][\w$]*)`)

// Declares returns the names the file exports by a declaration at the start of a line.
func (EcmascriptFile) Declares(content core.UntrustedText) []domaincode.Declared {
	var out []domaincode.Declared
	for position, line := range strings.Split(blankNonCode(string(content)), "\n") {
		if match := exported.FindStringSubmatch(line); match != nil {
			out = append(out, domaincode.Declared{Name: match[1], Line: position + 1})
		}
	}
	return out
}
