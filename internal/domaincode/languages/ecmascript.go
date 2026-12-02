package languages

import (
	"regexp"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// Imports of JavaScript and TypeScript, found by pattern after comments and template literals
// have been blanked. It reads `import`, `export ... from`, `import()` and `require()` with a
// literal specifier. It does not read computed specifiers, and it knows nothing of path
// aliases or bundler configuration: those are reported as unresolved, not guessed.

var ecmascriptExtensions = []string{".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs"}

// A specifier written for the compiled file names the source next to it.
var sourceOfCompiled = []struct {
	compiled string
	sources  []string
}{
	{".js", []string{".ts", ".tsx"}},
	{".jsx", []string{".tsx"}},
	{".mjs", []string{".mts"}},
	{".cjs", []string{".cts"}},
}

// A specifier in quotes of either kind, closed by the kind that opened it.
const quotedSpecifier = `(?:'([^'"\n]*)'|"([^'"\n]*)")`

var (
	// Between the keyword and `from` a statement stays on its line, except inside one pair of
	// braces, where an import list may run over lines. How much the braces may hold is checked
	// on what matched (maxBraced).
	fromClause = jstext.MustCompile("^[ \\t]*(?:import|export)\\b(?:[^'\"`;{}\\n]|\\{[^'\"`;{}]*\\})*?\\bfrom\\s*"+quotedSpecifier, "m")
	sideEffect = jstext.MustCompile(`^[ \t]*import\s*`+quotedSpecifier, "m")
	// `import(...)` and `require(...)`, not as a property or as the end of a longer name. That
	// is checked on the character before the match.
	call = jstext.MustCompile(`(?:import|require)\s*\(\s*`+quotedSpecifier+`\s*[,)]`, "")
)

// Statements read from one file. A file with more is cut here.
const maxStatements = 2000

// maxBraced is how many UTF-16 code units the braces of an import list may hold.
const maxBraced = 5000

// oversizedBrace returns where, in code[from:to], a pair of braces opens that holds more than
// maxBraced, or -1.
func oversizedBrace(code string, from, to int) int {
	for at := from; at < to; at++ {
		if code[at] != '{' {
			continue
		}
		end := strings.IndexByte(code[at:to], '}')
		if end == -1 {
			return -1
		}
		if end-1 > maxBraced && jstext.Len16(code[at+1:at+end]) > maxBraced {
			return at
		}
		at += end
	}
	return -1
}

// blankNonCode replaces comments and template literals with spaces, one for each UTF-16 code
// unit, as the reference did. Line breaks and quoted strings stay.
func blankNonCode(source string) string {
	var output strings.Builder
	output.Grow(len(source))
	position := 0
	blankUntil := func(end int) {
		for _, r := range source[position:end] {
			switch {
			case r == '\n':
				output.WriteByte('\n')
			case r >= 0x10000:
				output.WriteString("  ")
			default:
				output.WriteByte(' ')
			}
		}
		position = end
	}
	// skip moves past one character, or past a backslash and the code unit after it.
	next := func(at int) int {
		if source[at] != '\\' {
			return at + 1
		}
		return at + 2
	}
	for position < len(source) {
		c := source[position]
		var following byte
		if position+1 < len(source) {
			following = source[position+1]
		}
		switch {
		case c == '/' && following == '/':
			end := strings.IndexByte(source[position:], '\n')
			if end == -1 {
				blankUntil(len(source))
			} else {
				blankUntil(position + end)
			}
		case c == '/' && following == '*':
			end := strings.Index(source[position+2:], "*/")
			if end == -1 {
				blankUntil(len(source))
			} else {
				blankUntil(position + 2 + end + 2)
			}
		case c == '`':
			end := position + 1
			for end < len(source) && source[end] != '`' {
				end = next(end)
			}
			blankUntil(min(end+1, len(source)))
		case c == '\'' || c == '"':
			end := position + 1
			for end < len(source) && source[end] != c && source[end] != '\n' {
				end = next(end)
			}
			end = min(end+1, len(source))
			output.WriteString(source[position:end])
			position = end
		default:
			output.WriteByte(c)
			position++
		}
	}
	return output.String()
}

// candidatesFor returns the files a path without a fixed extension may name, most likely
// first.
func candidatesFor(base string) []string {
	candidates := []string{base}
	for _, entry := range sourceOfCompiled {
		if !strings.HasSuffix(base, entry.compiled) {
			continue
		}
		for _, extension := range entry.sources {
			candidates = append(candidates, strings.TrimSuffix(base, entry.compiled)+extension)
		}
	}
	for _, extension := range append(append([]string{}, ecmascriptExtensions...), ".d.ts", ".json") {
		candidates = append(candidates, base+extension)
	}
	for _, extension := range ecmascriptExtensions {
		candidates = append(candidates, base+"/index"+extension)
	}
	return candidates
}

func firstFile(candidates []string, project domaincode.ProjectView) domaincode.ImportResolution {
	for _, candidate := range candidates {
		if project.HasFile(candidate) {
			return domaincode.ImportResolution{Kind: domaincode.ResolvedFile, Path: candidate}
		}
	}
	return domaincode.ImportResolution{Kind: domaincode.Unresolved}
}

// EcmascriptImports finds and resolves the imports of JavaScript and TypeScript files.
type EcmascriptImports struct{}

// ExtractorID returns "ecmascript-imports".
func (EcmascriptImports) ExtractorID() string { return "ecmascript-imports" }

// AppliesTo reports whether a path has an extension of the language.
func (EcmascriptImports) AppliesTo(path string) bool {
	for _, extension := range ecmascriptExtensions {
		if strings.HasSuffix(path, extension) {
			return true
		}
	}
	return false
}

func partOfName(c byte) bool {
	return c == '.' || c == '$' || c == '_' || (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

// FindImports returns the import statements of a file, in the order they appear.
func (EcmascriptImports) FindImports(content core.UntrustedText) []domaincode.ImportStatement {
	code := blankNonCode(string(content))
	// Where the specifier starts, to the specifier. A statement that two patterns find is one.
	found := map[int]string{}
	collect := func(match []int) {
		for group := 2; group+1 < len(match); group += 2 {
			if match[group] >= 0 {
				found[match[group]] = code[match[group]:match[group+1]]
			}
		}
	}
	// The search goes on from a character that cannot begin a statement, so that the start of
	// what is left is never taken for the start of a line.
	for position := 0; position < len(code); {
		match := fromClause.FindStringSubmatchIndex(code[position:])
		if match == nil {
			break
		}
		for i := range match {
			if match[i] >= 0 {
				match[i] += position
			}
		}
		specifier := max(match[2], match[4])
		if brace := oversizedBrace(code, match[0], specifier); brace >= 0 {
			// Too long a list: this is not a statement. Nothing between its start and the
			// brace can be one either, since it would have to get past the same brace.
			position = brace
			continue
		}
		collect(match)
		position = match[1] - 1
	}
	for _, match := range sideEffect.FindAllStringSubmatchIndex(code, -1) {
		collect(match)
	}
	for position := 0; position < len(code); {
		match := call.FindStringSubmatchIndex(code[position:])
		if match == nil {
			break
		}
		start := position + match[0]
		if start > 0 && partOfName(code[start-1]) {
			// Not a call of its own. The next one may start right after this keyword's first
			// letter.
			position = start + 1
			continue
		}
		for i := range match {
			if match[i] >= 0 {
				match[i] += position
			}
		}
		collect(match)
		position = match[1]
	}

	starts := make([]int, 0, len(found))
	for start := range found {
		starts = append(starts, start)
	}
	sort.Ints(starts)
	if len(starts) > maxStatements {
		starts = starts[:maxStatements]
	}
	// Line numbers are counted once, walking the matches in order.
	statements := make([]domaincode.ImportStatement, 0, len(starts))
	line, cursor := 1, 0
	for _, start := range starts {
		line += strings.Count(code[cursor:start], "\n")
		cursor = start
		statements = append(statements, domaincode.ImportStatement{Specifier: found[start], Line: line})
	}
	return statements
}

var (
	relativeSpecifier = regexp.MustCompile(`^\.\.?/`)
	// An alias or a root-relative path names something in the project that only the build
	// configuration can locate.
	aliasSpecifier = regexp.MustCompile(`^(?:[@~]/|[#~/])`)
)

// Resolve says where an import leads.
func (EcmascriptImports) Resolve(statement domaincode.ImportStatement, fromPath string, project domaincode.ProjectView) domaincode.ImportResolution {
	unresolved := domaincode.ImportResolution{Kind: domaincode.Unresolved}
	external := domaincode.ImportResolution{Kind: domaincode.ResolvedExternal}
	specifier := statement.Specifier
	if specifier == "." || specifier == ".." || relativeSpecifier.MatchString(specifier) {
		base, ok := joinPath(directoryOf(fromPath), specifier)
		if !ok {
			return unresolved
		}
		return firstFile(candidatesFor(base), project)
	}
	if aliasSpecifier.MatchString(specifier) {
		return unresolved
	}
	if strings.Contains(specifier, ":") {
		return external
	}

	segments := strings.Split(specifier, "/")
	name := segments[0]
	if strings.HasPrefix(specifier, "@") {
		name = strings.Join(segments[:min(2, len(segments))], "/")
	}
	var owner *domaincode.ProjectPackage
	for i := range project.Packages {
		if project.Packages[i].Name == name {
			owner = &project.Packages[i]
			break
		}
	}
	if owner == nil {
		return external
	}

	rest := ""
	if len(specifier) > len(name)+1 {
		rest = specifier[len(name)+1:]
	}
	if rest != "" {
		base, ok := joinPath(owner.Directory, rest)
		if !ok {
			return unresolved
		}
		return firstFile(candidatesFor(base), project)
	}
	var candidates []string
	if owner.Entry != "" {
		if entry, ok := joinPath(owner.Directory, owner.Entry); ok {
			candidates = candidatesFor(entry)
		}
	}
	index, ok := joinPath(owner.Directory, "index")
	if !ok {
		index = "index"
	}
	sourceIndex, ok := joinPath(owner.Directory, "src/index")
	if !ok {
		sourceIndex = "src/index"
	}
	for _, extension := range ecmascriptExtensions {
		candidates = append(candidates, index+extension, sourceIndex+extension)
	}
	return firstFile(candidates, project)
}
