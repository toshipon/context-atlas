// Package sourcefs is a directory tree as a source: contained in its root, following no
// symbolic link, with an ignore list a caller cannot shorten.
package sourcefs

import (
	"strings"
	"unicode"
	"unicode/utf16"
)

// DefaultIgnore lists paths no filesystem source ever lists or reads: version control data,
// installed dependencies, local Atlas indexes, and files that commonly hold credentials. A
// caller can add patterns but cannot remove these, with the one exception of IgnoreOf.
var DefaultIgnore = []string{
	".git/",
	".atlas/",
	"node_modules/",
	".terraform/",
	".aws/",
	".ssh/",
	".gnupg/",
	".env",
	".env.*",
	".npmrc",
	".netrc",
	".pypirc",
	"credentials",
	"credentials.*",
	"*.pem",
	"*.key",
	"*.p12",
	"*.pfx",
	"*.jks",
	"*.keystore",
	"id_rsa*",
	"id_dsa*",
	"id_ecdsa*",
	"id_ed25519*",
	"*.tfstate",
	"*.tfstate.*",
	"*.tfvars",
	"*.tfvars.json",
}

// variableFiles are the patterns of DefaultIgnore a source can be told to do without: the
// variable files of Terraform, in HCL and in JSON. They hold what each environment sets, which is
// what a reader of such a project asks about; they also commonly hold credentials, which is why
// what is made of them states no value that may be one, and no text of a line that holds one is
// quoted (ADR 0015, ADR 0095). A source reads them unless its configuration says it does not.
var variableFiles = map[string]bool{"*.tfvars": true, "*.tfvars.json": true}

// IgnoreOf returns the patterns a source never lists or reads: DefaultIgnore, without the
// variable files of Terraform for a source that reads them.
func IgnoreOf(readVariableFiles bool) []string {
	patterns := make([]string, 0, len(DefaultIgnore))
	for _, pattern := range DefaultIgnore {
		if readVariableFiles && variableFiles[pattern] {
			continue
		}
		patterns = append(patterns, pattern)
	}
	return patterns
}

// The pieces of a compiled glob.
const (
	literal        = iota // one code unit, compared without regard to case
	anyInSegment          // `?`: one code unit that is not a slash
	runInSegment          // `*`: any run without a slash
	anyRun                // `**`: any run
	directoriesRun        // `**/`: nothing, or any run that ends with a slash
)

type piece struct {
	kind int
	unit uint16
}

type pattern struct {
	pieces []piece
	// Matched against the whole relative path; otherwise against one path segment.
	anchored      bool
	directoryOnly bool
}

// fold is how a code unit is compared without regard to case. It follows the reference
// implementation's engine: upper-case it, unless that leaves the BMP or turns a character that
// is not ASCII into one that is. Ignoring too much is the safe mistake; this ignores what the
// reference ignored.
func fold(unit uint16) uint16 {
	if unit < 0x80 {
		if unit >= 'a' && unit <= 'z' {
			return unit - 0x20
		}
		return unit
	}
	if utf16.IsSurrogate(rune(unit)) {
		return unit
	}
	upper := unicode.ToUpper(rune(unit))
	if upper < 0x80 || upper > 0xFFFF {
		return unit
	}
	return uint16(upper)
}

func compile(glob string) pattern {
	directoryOnly := strings.HasSuffix(glob, "/")
	body := strings.TrimSuffix(glob, "/")
	if !directoryOnly {
		body = glob
	}
	anchored := strings.Contains(body, "/")
	units := utf16.Encode([]rune(strings.TrimPrefix(body, "/")))
	var pieces []piece
	for i := 0; i < len(units); i++ {
		switch {
		case units[i] == '*' && i+1 < len(units) && units[i+1] == '*':
			// `a/**/b` also matches `a/b`.
			if i+2 < len(units) && units[i+2] == '/' {
				pieces = append(pieces, piece{kind: directoriesRun})
				i += 2
			} else {
				pieces = append(pieces, piece{kind: anyRun})
				i++
			}
		case units[i] == '*':
			pieces = append(pieces, piece{kind: runInSegment})
		case units[i] == '?':
			pieces = append(pieces, piece{kind: anyInSegment})
		default:
			pieces = append(pieces, piece{kind: literal, unit: fold(units[i])})
		}
	}
	return pattern{pieces: pieces, anchored: anchored, directoryOnly: directoryOnly}
}

// `**` does not run over a line break, as `.` does not in the reference's patterns. `*` and
// `?` do.
func lineBreak(unit uint16) bool {
	return unit == '\n' || unit == '\r' || unit == 0x2028 || unit == 0x2029
}

// match reports whether the pieces match the whole of text. The work is bounded by the product
// of the two lengths.
func (p pattern) match(text []uint16) bool {
	// reachable[i] says that the pieces so far can end at text[:i].
	reachable := make([]bool, len(text)+1)
	next := make([]bool, len(text)+1)
	reachable[0] = true
	for _, piece := range p.pieces {
		clear(next)
		switch piece.kind {
		case literal:
			for i := 0; i < len(text); i++ {
				next[i+1] = reachable[i] && fold(text[i]) == piece.unit
			}
		case anyInSegment:
			for i := 0; i < len(text); i++ {
				next[i+1] = reachable[i] && text[i] != '/'
			}
		case runInSegment, anyRun:
			open := false
			for i := 0; i <= len(text); i++ {
				open = open || reachable[i]
				next[i] = open
				if i < len(text) {
					if stops := lineBreak(text[i]); (piece.kind == anyRun && stops) || (piece.kind == runInSegment && text[i] == '/') {
						open = false
					}
				}
			}
		case directoriesRun:
			open := false
			for i := 0; i <= len(text); i++ {
				// Nothing at all, or a run that has just ended with a slash.
				next[i] = reachable[i] || (i > 0 && open && text[i-1] == '/')
				open = open || reachable[i]
				if i < len(text) && lineBreak(text[i]) {
					open = false
				}
			}
		}
		reachable, next = next, reachable
	}
	return reachable[len(text)]
}

// NewIgnoreMatcher compiles patterns in a subset of gitignore: a pattern without a slash
// matches a name at any depth, a pattern with a slash is relative to the root, a trailing slash
// matches directories only, and `*`, `**` and `?` are wildcards. There is no negation and no
// character class. Matching is case-insensitive: on a case-insensitive filesystem `.ENV` is
// `.env`.
//
// The function returned reports whether the path, or any directory above it, matches a pattern.
func NewIgnoreMatcher(patterns []string) func(path string, isDirectory bool) bool {
	compiled := make([]pattern, len(patterns))
	for i, glob := range patterns {
		compiled[i] = compile(glob)
	}
	matches := func(path, name []uint16, isDirectory bool) bool {
		for _, p := range compiled {
			if !isDirectory && p.directoryOnly {
				continue
			}
			text := name
			if p.anchored {
				text = path
			}
			if p.match(text) {
				return true
			}
		}
		return false
	}
	return func(path string, isDirectory bool) bool {
		units := utf16.Encode([]rune(path))
		start := 0
		for i := 0; i <= len(units); i++ {
			if i < len(units) && units[i] != '/' {
				continue
			}
			isLast := i == len(units)
			if matches(units[:i], units[start:i], isDirectory || !isLast) {
				return true
			}
			start = i + 1
		}
		return false
	}
}
