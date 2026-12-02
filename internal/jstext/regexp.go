package jstext

import (
	"fmt"
	"regexp"
	"strings"
)

// MustCompile translates a regular expression written for JavaScript into RE2 syntax and
// compiles it, so that the patterns of the reference implementation can be kept as they were
// written. flags is a subset of JavaScript's: i, m and s change the translation; g, d, u and y
// say how the caller uses the pattern and are accepted and ignored.
//
// What is translated:
//   - `\s` and `\S` are JavaScript's white space, which is wider than RE2's.
//   - `.` does not match a line terminator (LF, CR, U+2028, U+2029) unless s is set.
//   - With i, only ASCII letters fold, as in JavaScript without u: `k` never matches U+212A.
//   - With m, `^` is also the position after CR, U+2028 and U+2029. (That character is then
//     part of the match; read positions from groups.)
//   - `\uXXXX` and `\/`.
//
// Lookarounds and back-references do not exist in RE2. A pattern that has one panics here, and
// the caller writes that part as code.
func MustCompile(source, flags string) *regexp.Regexp {
	translated, err := translate(source, flags)
	if err != nil {
		panic(fmt.Sprintf("jstext: %s: /%s/%s", err, source, flags))
	}
	return regexp.MustCompile(translated)
}

const notLineTerminator = `[^\n\r\x{2028}\x{2029}]`

func translate(source, flags string) (string, error) {
	for _, flag := range flags {
		if !strings.ContainsRune("gimsduy", flag) {
			return "", fmt.Errorf("unknown flag %q", flag)
		}
	}
	fold := strings.Contains(flags, "i")
	multiline := strings.Contains(flags, "m")
	dotAll := strings.Contains(flags, "s")

	var out strings.Builder
	runes := []rune(source)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r == '\\':
			if i+1 >= len(runes) {
				return "", fmt.Errorf("trailing backslash")
			}
			i++
			escaped, err := translateEscape(runes, &i, false, fold)
			if err != nil {
				return "", err
			}
			out.WriteString(escaped)
		case r == '.':
			if dotAll {
				out.WriteString(`(?s:.)`)
			} else {
				out.WriteString(notLineTerminator)
			}
		case r == '^' && multiline:
			out.WriteString(`(?:(?m:^)|[\r\x{2028}\x{2029}])`)
		case r == '$' && multiline:
			return "", fmt.Errorf("`$` with the m flag is not translated")
		case r == '(':
			if i+2 < len(runes) && runes[i+1] == '?' {
				next := runes[i+2]
				if next == '=' || next == '!' || next == '<' {
					return "", fmt.Errorf("lookaround or named group")
				}
			}
			out.WriteRune(r)
		case r == '[' && strings.HasPrefix(string(runes[i:]), `[\s\S]`):
			// Any character at all, line terminators included.
			out.WriteString(`(?s:.)`)
			i += len(`[\s\S]`) - 1
		case r == '[':
			class, end, err := translateClass(runes, i, fold)
			if err != nil {
				return "", err
			}
			out.WriteString(class)
			i = end
		case fold && isASCIILetter(r):
			out.WriteString(foldedLetter(r))
		default:
			out.WriteRune(r)
		}
	}
	return out.String(), nil
}

func isASCIILetter(r rune) bool { return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') }

func foldedLetter(r rune) string {
	lower := r | 0x20
	return "[" + string(lower) + string(lower-0x20) + "]"
}

// translateEscape handles the character after a backslash, at runes[*i].
func translateEscape(runes []rune, i *int, inClass, fold bool) (string, error) {
	r := runes[*i]
	switch r {
	case 's':
		if inClass {
			return SpaceClass, nil
		}
		return "[" + SpaceClass + "]", nil
	case 'S':
		if inClass {
			return "", fmt.Errorf(`\S inside a class`)
		}
		return "[^" + SpaceClass + "]", nil
	case 'd', 'D', 'w', 'W', 'n', 'r', 't', 'f', 'v':
		return `\` + string(r), nil
	case 'b', 'B':
		if inClass {
			return "", fmt.Errorf(`\b inside a class`)
		}
		return `\` + string(r), nil
	case '/':
		return "/", nil
	case 'p', 'P':
		end := *i
		for end < len(runes) && runes[end] != '}' {
			end++
		}
		if end >= len(runes) {
			return "", fmt.Errorf("unterminated property")
		}
		property := `\` + string(runes[*i:end+1])
		*i = end
		return property, nil
	case 'u':
		if *i+4 >= len(runes) {
			return "", fmt.Errorf(`short \u escape`)
		}
		code := string(runes[*i+1 : *i+5])
		*i += 4
		return `\x{` + code + `}`, nil
	}
	if r >= '0' && r <= '9' {
		return "", fmt.Errorf("back-reference or octal escape")
	}
	if isASCIILetter(r) {
		return "", fmt.Errorf(`escape \%c is not translated`, r)
	}
	_ = fold
	return regexp.QuoteMeta(string(r)), nil
}

// translateClass handles `[...]` starting at runes[start] and returns the index of its `]`.
func translateClass(runes []rune, start int, fold bool) (string, int, error) {
	var out strings.Builder
	out.WriteByte('[')
	i := start + 1
	if i < len(runes) && runes[i] == '^' {
		out.WriteByte('^')
		i++
	}
	// Ranges and single characters, kept so that the other case can be added with i.
	type span struct{ low, high rune }
	var spans []span
	first := true
	for ; i < len(runes); i++ {
		r := runes[i]
		if r == ']' && !first {
			break
		}
		first = false
		var piece string
		low := rune(-1)
		switch {
		case r == '\\':
			if i+1 >= len(runes) {
				return "", 0, fmt.Errorf("trailing backslash in a class")
			}
			i++
			escaped, err := translateEscape(runes, &i, true, fold)
			if err != nil {
				return "", 0, err
			}
			piece = escaped
		case r == '[':
			piece = `\[`
		default:
			piece = string(r)
			low = r
		}
		// A range of literal characters: `a-z`.
		if low >= 0 && i+2 < len(runes) && runes[i+1] == '-' && runes[i+2] != ']' && runes[i+2] != '\\' {
			high := runes[i+2]
			out.WriteString(piece + "-" + string(high))
			spans = append(spans, span{low, high})
			i += 2
			continue
		}
		out.WriteString(piece)
		if low >= 0 {
			spans = append(spans, span{low, low})
		}
	}
	if i >= len(runes) {
		return "", 0, fmt.Errorf("unterminated class")
	}
	if fold {
		for _, s := range spans {
			if low, high := max(s.low, 'a'), min(s.high, 'z'); low <= high {
				out.WriteString(string(low-0x20) + "-" + string(high-0x20))
			}
			if low, high := max(s.low, 'A'), min(s.high, 'Z'); low <= high {
				out.WriteString(string(low+0x20) + "-" + string(high+0x20))
			}
		}
	}
	out.WriteByte(']')
	return out.String(), i, nil
}
