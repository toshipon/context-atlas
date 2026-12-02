package languages

import (
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// Imports of Python, found by pattern after comments and strings have been blanked. A
// statement is written back in a normal form, one per module or imported name:
// `import a.b` or `from .pkg import name`. An absolute import is looked for under each
// directory above the importing file; one that is found nowhere is taken to be the standard
// library or an installed package. It does not know `sys.path`, namespace packages or
// imports made at run time.

var (
	pythonModule  = jstext.MustCompile(`^[A-Za-z_][\w.]*$`, "")
	pythonName    = jstext.MustCompile(`^(?:[A-Za-z_]\w*|\*)$`, "")
	importClause  = jstext.MustCompile(`^import\s+(.+)$`, "")
	fromImport    = jstext.MustCompile(`^from\s+(\.*[\w.]*)\s+import\s+(.+)$`, "")
	normalImport  = jstext.MustCompile(`^import ([\w.]+)$`, "")
	normalFrom    = jstext.MustCompile(`^from (\.*)([\w.]*) import (\S+)$`, "")
	startsImport  = jstext.MustCompile(`^\s*(?:import|from)\s`, "")
	alias         = jstext.MustCompile(`\s+as\s+`, "")
	continuations = jstext.MustCompile(`[()\\]`, "g")
	spaces        = jstext.MustCompile(`\s+`, "g")
)

const maxLinesPerStatement = 200

// parenthesisDepth returns opening parentheses on a line, minus closing ones.
func parenthesisDepth(line string) int {
	return strings.Count(line, "(") - strings.Count(line, ")")
}

// blankPython replaces comments and the contents of strings with spaces. Line breaks stay.
func blankPython(source string) string {
	var output strings.Builder
	output.Grow(len(source))
	blank := func(text string) {
		for _, r := range text {
			switch {
			case r == '\n':
				output.WriteByte('\n')
			case r >= 0x10000:
				output.WriteString("  ")
			default:
				output.WriteByte(' ')
			}
		}
	}
	position := 0
	for position < len(source) {
		c := source[position]
		switch {
		case c == '#':
			stop := len(source)
			if end := strings.IndexByte(source[position:], '\n'); end != -1 {
				stop = position + end
			}
			// A comment has no line break in it.
			blank(source[position:stop])
			position = stop
		case c == '"' || c == '\'':
			quote := string(c)
			triple := strings.HasPrefix(source[position:], strings.Repeat(quote, 3))
			if triple {
				quote = strings.Repeat(quote, 3)
			}
			end := position + len(quote)
			for end < len(source) && !strings.HasPrefix(source[end:], quote) {
				if !triple && source[end] == '\n' {
					break
				}
				if source[end] == '\\' {
					end += 2
				} else {
					end++
				}
			}
			end = min(end+len(quote), len(source))
			blank(source[position:end])
			position = end
		default:
			output.WriteByte(c)
			position++
		}
	}
	return output.String()
}

// withoutAlias: `a as b` names `a`.
func withoutAlias(part string) string {
	return jstext.Trim(alias.Split(jstext.Trim(part), 2)[0])
}

func statementsIn(logicalLine string, line int) []domaincode.ImportStatement {
	var statements []domaincode.ImportStatement
	for _, part := range strings.Split(logicalLine, ";") {
		text := jstext.Trim(spaces.ReplaceAllString(continuations.ReplaceAllString(part, " "), " "))
		if found := importClause.FindStringSubmatch(text); found != nil {
			for _, module := range strings.Split(found[1], ",") {
				if module = withoutAlias(module); pythonModule.MatchString(module) {
					statements = append(statements, domaincode.ImportStatement{Specifier: "import " + module, Line: line})
				}
			}
			continue
		}
		found := fromImport.FindStringSubmatch(text)
		if found == nil || found[1] == "" {
			continue
		}
		for _, name := range strings.Split(found[2], ",") {
			if name = withoutAlias(name); pythonName.MatchString(name) {
				statements = append(statements, domaincode.ImportStatement{Specifier: "from " + found[1] + " import " + name, Line: line})
			}
		}
	}
	return statements
}

// moduleFiles returns the files a dotted module may be, as a module or as a package.
func moduleFiles(base string) []string {
	if base == "" {
		return []string{"__init__.py", "__init__.pyi"}
	}
	return []string{base + ".py", base + "/__init__.py", base + ".pyi", base + "/__init__.pyi"}
}

func firstPythonFile(candidates []string, project domaincode.ProjectView) (string, bool) {
	for _, candidate := range candidates {
		if project.HasFile(candidate) {
			return candidate, true
		}
	}
	return "", false
}

// pythonCandidates: for `from <base> import <name>` the name may be a submodule, or something
// the module defines.
func pythonCandidates(base, name string, hasName bool) []string {
	var candidates []string
	if hasName && name != "*" {
		if submodule, ok := joinPath(base, name); ok {
			candidates = append(candidates, moduleFiles(submodule)...)
		}
	}
	return append(candidates, moduleFiles(base)...)
}

// PythonImports finds and resolves the imports of Python files.
type PythonImports struct{}

// ExtractorID returns "python-imports".
func (PythonImports) ExtractorID() string { return "python-imports" }

// AppliesTo reports whether a path is a Python file.
func (PythonImports) AppliesTo(path string) bool {
	return strings.HasSuffix(path, ".py") || strings.HasSuffix(path, ".pyi")
}

// FindImports returns the import statements of a file, in the order they appear.
func (PythonImports) FindImports(content core.UntrustedText) []domaincode.ImportStatement {
	lines := strings.Split(blankPython(string(content)), "\n")
	var statements []domaincode.ImportStatement
	for position := 0; position < len(lines); position++ {
		if len(statements) >= maxStatements {
			break
		}
		first := lines[position]
		if !startsImport.MatchString(first) {
			continue
		}
		// A statement continues while a parenthesis is open or the line ends with a backslash.
		// The depth is kept as lines are added, and a statement is given up after a fixed
		// number of lines, so a parenthesis that never closes costs no more than that.
		start := position
		parts := []string{first}
		depth := parenthesisDepth(first)
		last := first
		for (depth > 0 || strings.HasSuffix(jstext.TrimEnd(last), `\`)) && position+1 < len(lines) && len(parts) < maxLinesPerStatement {
			position++
			last = lines[position]
			depth += parenthesisDepth(last)
			parts = append(parts, last)
		}
		statements = append(statements, statementsIn(strings.Join(parts, " "), start+1)...)
	}
	if len(statements) > maxStatements {
		statements = statements[:maxStatements]
	}
	if statements == nil {
		statements = []domaincode.ImportStatement{}
	}
	return statements
}

// Resolve says where an import leads.
func (PythonImports) Resolve(statement domaincode.ImportStatement, fromPath string, project domaincode.ProjectView) domaincode.ImportResolution {
	unresolved := domaincode.ImportResolution{Kind: domaincode.Unresolved}
	file := func(path string) domaincode.ImportResolution {
		return domaincode.ImportResolution{Kind: domaincode.ResolvedFile, Path: path}
	}
	var dots, module, name string
	hasName := false
	if plain := normalImport.FindStringSubmatch(statement.Specifier); plain != nil {
		module = plain[1]
	} else if from := normalFrom.FindStringSubmatch(statement.Specifier); from != nil {
		dots, module, name, hasName = from[1], from[2], from[3], true
	} else {
		return unresolved
	}
	modulePath := strings.ReplaceAll(module, ".", "/")
	directory := directoryOf(fromPath)

	if dots != "" {
		// One dot is the package of the importing file; each further dot is one directory up.
		base, ok := joinPath(directory, strings.Repeat("../", len(dots)-1)+modulePath)
		if !ok {
			return unresolved
		}
		if path, found := firstPythonFile(pythonCandidates(base, name, hasName), project); found {
			return file(path)
		}
		return unresolved
	}

	roots := ancestorsOf(directory)
	for _, root := range roots {
		base, ok := joinPath(root, modulePath)
		if !ok {
			continue
		}
		if path, found := firstPythonFile(pythonCandidates(base, name, hasName), project); found {
			return file(path)
		}
	}
	// Not found. If its top-level package is in the project, the module is ours and missing;
	// otherwise it is the standard library or an installed package.
	top, _, _ := strings.Cut(module, ".")
	for _, root := range roots {
		base, ok := joinPath(root, top)
		if !ok || base == "" {
			continue
		}
		if _, found := firstPythonFile(moduleFiles(base), project); found {
			return unresolved
		}
	}
	return domaincode.ImportResolution{Kind: domaincode.ResolvedExternal}
}
