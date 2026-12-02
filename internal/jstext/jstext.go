// Package jstext gives Go strings the behaviour the reference implementation got from
// JavaScript strings: length and order in UTF-16 code units, JavaScript's set of white space,
// its lower-casing, and the way a TextDecoder reads bytes. The index format is defined by what
// that implementation wrote, so these details are part of the format (ADR 0010).
package jstext

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Len16 is the length of s in UTF-16 code units: what `s.length` is in JavaScript.
func Len16(s string) int {
	n := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			n++
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
		i += size
	}
	return n
}

// Compare orders two strings by UTF-16 code units, as `<` does in JavaScript. It differs from
// byte order only between a character outside the BMP and one in U+E000..U+FFFF.
func Compare(a, b string) int {
	n := min(len(a), len(b))
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	if i == n {
		switch {
		case len(a) < len(b):
			return -1
		case len(a) > len(b):
			return 1
		}
		return 0
	}
	if a[i] < utf8.RuneSelf && b[i] < utf8.RuneSelf {
		if a[i] < b[i] {
			return -1
		}
		return 1
	}
	// Back to the start of the character that differs.
	for i > 0 && !utf8.RuneStart(a[i]) {
		i--
	}
	ra, _ := utf8.DecodeRuneInString(a[i:])
	rb, _ := utf8.DecodeRuneInString(b[i:])
	ka, kb := firstUnit(ra), firstUnit(rb)
	if ka != kb {
		if ka < kb {
			return -1
		}
		return 1
	}
	if ra < rb {
		return -1
	}
	if ra > rb {
		return 1
	}
	return 0
}

// firstUnit is the first UTF-16 code unit of a character.
func firstUnit(r rune) rune {
	if r >= 0x10000 {
		return 0xD800 + (r-0x10000)>>10
	}
	return r
}

// Less reports whether a sorts before b in UTF-16 code-unit order.
func Less(a, b string) bool { return Compare(a, b) < 0 }

// IsSpace reports whether r is white space or a line terminator in JavaScript: what `\s`
// matches and what `trim` removes.
func IsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// SpaceClass is the inside of a character class that matches what IsSpace accepts.
const SpaceClass = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

// Trim removes JavaScript white space from both ends.
func Trim(s string) string { return strings.TrimFunc(s, IsSpace) }

// TrimEnd removes JavaScript white space from the end.
func TrimEnd(s string) string { return strings.TrimRightFunc(s, IsSpace) }

// IsBlank reports whether s holds nothing but JavaScript white space.
func IsBlank(s string) bool { return Trim(s) == "" }

// ToLower is `toLowerCase`: Unicode lower-casing with the two rules Go's strings.ToLower leaves
// out, a capital I with a dot (U+0130) and a sigma at the end of a word.
func ToLower(s string) string {
	plain := true
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			plain = false
			break
		}
	}
	if plain || !strings.ContainsAny(s, "İΣ") {
		return strings.ToLower(s)
	}
	runes := []rune(s)
	var out strings.Builder
	for i, r := range runes {
		switch r {
		case 0x130:
			out.WriteString("i\U00000307")
		case 0x3A3:
			if finalSigma(runes, i) {
				out.WriteRune(0x3C2)
			} else {
				out.WriteRune(0x3C3)
			}
		default:
			out.WriteRune(unicode.ToLower(r))
		}
	}
	return out.String()
}

func cased(r rune) bool { return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r) }

func caseIgnorable(r rune) bool {
	switch r {
	case '\'', '.', ':', '^', '`', 0xA8, 0xAD, 0xAF, 0xB4, 0xB7, 0xB8, 0x2018, 0x2019, 0x2024, 0x2027:
		return true
	}
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}

// finalSigma is the Final_Sigma condition of the Unicode standard: a cased letter before, none
// after, looking past characters that case mapping ignores.
func finalSigma(runes []rune, at int) bool {
	before := false
	for i := at - 1; i >= 0; i-- {
		if caseIgnorable(runes[i]) {
			continue
		}
		before = cased(runes[i])
		break
	}
	if !before {
		return false
	}
	for i := at + 1; i < len(runes); i++ {
		if caseIgnorable(runes[i]) {
			continue
		}
		return !cased(runes[i])
	}
	return true
}

// Slice16 is `s.slice(0, end)` with end in UTF-16 code units. A character that the cut would
// split is left out whole.
func Slice16(s string, end int) string {
	if end <= 0 {
		return ""
	}
	n := 0
	for i, r := range s {
		width := 1
		if r >= 0x10000 {
			width = 2
		}
		if n+width > end {
			return s[:i]
		}
		n += width
	}
	return s
}

// DecodeUTF8 reads bytes as `new TextDecoder().decode` does: a byte order mark at the start is
// dropped, and each ill-formed sequence becomes one U+FFFD, where a sequence ends at the first
// byte that cannot continue it.
func DecodeUTF8(data []byte) string {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}
	return BufferToString(data)
}

// BufferToString reads bytes as `readFile(file, 'utf8')` does: like DecodeUTF8, except that a
// byte order mark stays, as the character U+FEFF.
func BufferToString(data []byte) string {
	if utf8.Valid(data) {
		return string(data)
	}
	var out strings.Builder
	out.Grow(len(data) + 8)
	var (
		needed, seen int
		lower, upper byte = 0x80, 0xBF
		start        int
	)
	for i := 0; i < len(data); i++ {
		c := data[i]
		if needed == 0 {
			switch {
			case c < 0x80:
				out.WriteByte(c)
			case c >= 0xC2 && c <= 0xDF:
				needed, start = 1, i
			case c >= 0xE0 && c <= 0xEF:
				if c == 0xE0 {
					lower = 0xA0
				}
				if c == 0xED {
					upper = 0x9F
				}
				needed, start = 2, i
			case c >= 0xF0 && c <= 0xF4:
				if c == 0xF0 {
					lower = 0x90
				}
				if c == 0xF4 {
					upper = 0x8F
				}
				needed, start = 3, i
			default:
				out.WriteRune(utf8.RuneError)
			}
			continue
		}
		if c < lower || c > upper {
			// The sequence ends here, unfinished. This byte starts a new one.
			needed, seen, lower, upper = 0, 0, 0x80, 0xBF
			out.WriteRune(utf8.RuneError)
			i--
			continue
		}
		lower, upper = 0x80, 0xBF
		seen++
		if seen == needed {
			out.Write(data[start : i+1])
			needed, seen = 0, 0
		}
	}
	if needed != 0 {
		out.WriteRune(utf8.RuneError)
	}
	return out.String()
}

// SplitLines is `text.split('\n')`.
func SplitLines(text string) []string { return strings.Split(text, "\n") }
