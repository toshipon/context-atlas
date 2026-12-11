package pipeline

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// secretText is what a run knows of a document in whose text a secret was detected. No hash of
// the document, of a line or of a range that meets the secret is kept, nor one of a word of it:
// whoever knows the rest, or guesses at a short secret, could try values until one hashes to it
// (ADR 0189).
type secretText struct {
	// Where the secrets stand, in order; one may meet the next.
	spans [][2]int
	// The lines they stand on, from 1.
	lines map[int]bool
}

// secretIn looks for secrets in the text of a document, by the judgment of ReadsAsSecret: in the
// whole of it, for one that spans lines, and line by line; and for the default of what is declared
// under a name that suggests one (namedDefaults). A value that was found is one wherever the document
// says it again, in any case, also with no word near it. Nil when it holds none. What the path of the
// document holds is none: the index names the document by it, as the header of an item of a tracker
// or a drive does (`Key: …`).
func secretIn(text, path string) *secretText {
	// Across lines, what ends with a colon is the next name of a block (`Password:`, `  Type: …`).
	spans := slices.DeleteFunc(secretValues(text), func(span [2]int) bool { return text[span[1]-1] == ':' })
	for _, span := range namedDefaults(text) {
		if !placeholder.MatchString(text[span[0]:span[1]]) && !givenElsewhere.MatchString(text[span[0]:span[1]]) {
			spans = append(spans, span)
		}
	}
	offset := 0
	for line := range strings.SplitSeq(text, "\n") {
		for _, span := range secretValues(line) {
			spans = append(spans, [2]int{offset + span[0], offset + span[1]})
		}
		offset += len(line) + 1
	}
	spans = slices.DeleteFunc(spans, func(span [2]int) bool { return strings.Contains(path, text[span[0]:span[1]]) })
	if len(spans) == 0 {
		return nil
	}
	spans = append(spans, saidAgain(text, spans)...)
	sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
	out := &secretText{spans: spans, lines: map[int]bool{}}
	line, position := 1, 0
	for _, span := range spans {
		line += strings.Count(text[position:span[0]], "\n")
		position = span[0]
		for n := range strings.Count(text[span[0]:span[1]], "\n") + 1 {
			out.lines[line+n] = true
		}
	}
	return out
}

// SecretLines are the lines of a document, from 1, that a detected secret stands on: those of which
// the index holds no hash. text is the whole of it.
func SecretLines(text, path string) map[int]bool {
	if found := secretIn(text, path); found != nil {
		return found.lines
	}
	return nil
}

// saidAgain is where a text repeats a value that was found in it, in any case: a linker hashes a word
// in lower case. A value of letters alone is not looked for, for it may be a word of prose.
func saidAgain(text string, spans [][2]int) [][2]int {
	values := map[string]bool{}
	for _, span := range spans {
		if value := text[span[0]:span[1]]; valueLike(value) && !strings.Contains(value, "\n") {
			values[lowerASCII(value)] = true
		}
	}
	var again [][2]int
	lower := lowerASCII(text)
	for value := range values {
		for position := 0; ; {
			next := strings.Index(lower[position:], value)
			if next < 0 {
				break
			}
			position += next
			again = append(again, [2]int{position, position + len(value)})
			position += len(value)
		}
	}
	return again
}

// lowerASCII is a text of the same length with its ASCII letters in lower case.
func lowerASCII(text string) string {
	out := []byte(text)
	for i, c := range out {
		if c >= 'A' && c <= 'Z' {
			out[i] = c | 0x20
		}
	}
	return string(out)
}

// masked is the text with every letter and digit of its secrets replaced by another.
func (s *secretText) masked(text string) string {
	var out strings.Builder
	position := 0
	for _, span := range s.spans {
		start := max(span[0], position)
		if span[1] <= position {
			continue
		}
		out.WriteString(text[position:start])
		out.WriteString(strings.Map(maskRune, text[start:span[1]]))
		position = span[1]
	}
	return out.String() + text[position:]
}

// maskRune is another letter for a letter and another digit for a digit, so that no word of a
// secret is what it was, and what reads the text still reads its form.
func maskRune(r rune) rune {
	switch {
	case r == 'x':
		return 'y'
	case r == '1':
		return '2'
	case unicode.IsDigit(r):
		return '1'
	case unicode.IsLetter(r):
		return 'x'
	}
	return r
}

// hashOf is the hash of a range of lines of a text as evidence states it, or empty when a secret
// stands on one of them. s is what secretIn says of the text.
func (s *secretText) hashOf(text string, lines *core.Lines) string {
	if s != nil {
		if lines == nil {
			return ""
		}
		for line := range s.lines {
			if line >= lines.Start && line <= lines.End {
				return ""
			}
		}
	}
	return core.ContentHashOf(core.SelectLines(text, lines))
}

// A hash as a linker keeps one: of a text, whole, or of a name or a word, its first 64 bits; and a
// number, which one keeps as it is.
var keptHash = regexp.MustCompile(`^(?:sha256:[0-9a-f]{64}|[0-9a-f]{16}|[0-9][0-9.,]*)$`)

// withoutHashesOfSecrets empties in what a linker worked out of a text every hash, and every number,
// that it does not work out of the text with its secrets masked too: that is a hash of a secret, or
// of a text one stands in, or a secret of digits alone. The run puts in the hash of a line that lacks
// one (see validate). Any other text a linker keeps is looked at as a text (remembered.holdsSecret).
func withoutHashesOfSecrets(worked, ofMasked any) any {
	clean := map[string]bool{}
	var visit func(value any, leaf func(string) string) any
	visit = func(value any, leaf func(string) string) any {
		switch v := value.(type) {
		case string:
			return leaf(v)
		case []any:
			out := make([]any, len(v))
			for i, element := range v {
				out[i] = visit(element, leaf)
			}
			return out
		case jsonx.Object:
			out := make(jsonx.Object, len(v))
			for i, member := range v {
				out[i] = jsonx.Member{Key: member.Key, Value: visit(member.Value, leaf)}
			}
			return out
		}
		return value
	}
	visit(ofMasked, func(text string) string { clean[text] = true; return text })
	return visit(worked, func(text string) string {
		if keptHash.MatchString(text) && !clean[text] {
			return ""
		}
		return text
	})
}
