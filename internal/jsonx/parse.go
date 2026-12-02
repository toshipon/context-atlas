package jsonx

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ErrSyntax is returned for text that is not JSON. It says nothing about where or why: the
// text may be private, and callers report their own message.
var ErrSyntax = errors.New("not valid JSON")

// MaxDepth is how deeply arrays and objects may nest. Deeper input is refused, so that hostile
// input cannot exhaust the stack.
const MaxDepth = 512

// Parse is JSON.parse: it returns nil, bool, float64, string, []any or Object. An object's
// keys are in JavaScript's order: those that are array indexes first, in ascending order, then
// the others in the order they were written. A key written twice keeps its first position and
// its last value.
func Parse(text string) (any, error) {
	p := parser{text: text}
	p.space()
	value, ok := p.value(0)
	if !ok {
		return nil, ErrSyntax
	}
	p.space()
	if p.at != len(p.text) {
		return nil, ErrSyntax
	}
	return value, nil
}

type parser struct {
	text string
	at   int
}

func (p *parser) space() {
	for p.at < len(p.text) {
		switch p.text[p.at] {
		case ' ', '\t', '\n', '\r':
			p.at++
		default:
			return
		}
	}
}

func (p *parser) literal(word string) bool {
	if strings.HasPrefix(p.text[p.at:], word) {
		p.at += len(word)
		return true
	}
	return false
}

func (p *parser) value(depth int) (any, bool) {
	if p.at >= len(p.text) || depth > MaxDepth {
		return nil, false
	}
	switch c := p.text[p.at]; {
	case c == '{':
		return p.object(depth)
	case c == '[':
		return p.array(depth)
	case c == '"':
		return p.str()
	case c == 't':
		return true, p.literal("true")
	case c == 'f':
		return false, p.literal("false")
	case c == 'n':
		return nil, p.literal("null")
	case c == '-' || (c >= '0' && c <= '9'):
		return p.number()
	}
	return nil, false
}

func (p *parser) number() (any, bool) {
	start := p.at
	digits := func() bool {
		from := p.at
		for p.at < len(p.text) && p.text[p.at] >= '0' && p.text[p.at] <= '9' {
			p.at++
		}
		return p.at > from
	}
	if p.at < len(p.text) && p.text[p.at] == '-' {
		p.at++
	}
	if p.at < len(p.text) && p.text[p.at] == '0' {
		p.at++
	} else if !digits() {
		return nil, false
	}
	if p.at < len(p.text) && p.text[p.at] == '.' {
		p.at++
		if !digits() {
			return nil, false
		}
	}
	if p.at < len(p.text) && (p.text[p.at] == 'e' || p.text[p.at] == 'E') {
		p.at++
		if p.at < len(p.text) && (p.text[p.at] == '+' || p.text[p.at] == '-') {
			p.at++
		}
		if !digits() {
			return nil, false
		}
	}
	f, err := strconv.ParseFloat(p.text[start:p.at], 64)
	if err != nil {
		// Out of range: JavaScript reads it as an infinity. Zero is returned for underflow.
		var numError *strconv.NumError
		if !errors.As(err, &numError) || numError.Err != strconv.ErrRange {
			return nil, false
		}
	}
	return f, true
}

func (p *parser) hex4() (rune, bool) {
	if p.at+4 > len(p.text) {
		return 0, false
	}
	var r rune
	for _, c := range []byte(p.text[p.at : p.at+4]) {
		switch {
		case c >= '0' && c <= '9':
			r = r<<4 | rune(c-'0')
		case c >= 'a' && c <= 'f':
			r = r<<4 | rune(c-'a'+10)
		case c >= 'A' && c <= 'F':
			r = r<<4 | rune(c-'A'+10)
		default:
			return 0, false
		}
	}
	p.at += 4
	return r, true
}

func (p *parser) str() (string, bool) {
	p.at++ // the opening quote
	start := p.at
	for p.at < len(p.text) {
		c := p.text[p.at]
		if c == '"' {
			s := p.text[start:p.at]
			p.at++
			return s, utf8.ValidString(s)
		}
		if c == '\\' {
			break
		}
		if c < 0x20 {
			return "", false
		}
		p.at++
	}
	var out strings.Builder
	out.WriteString(p.text[start:p.at])
	for p.at < len(p.text) {
		c := p.text[p.at]
		switch {
		case c == '"':
			p.at++
			s := out.String()
			return s, utf8.ValidString(s)
		case c < 0x20:
			return "", false
		case c != '\\':
			out.WriteByte(c)
			p.at++
			continue
		}
		p.at++
		if p.at >= len(p.text) {
			return "", false
		}
		escape := p.text[p.at]
		p.at++
		switch escape {
		case '"', '\\', '/':
			out.WriteByte(escape)
		case 'b':
			out.WriteByte('\b')
		case 'f':
			out.WriteByte('\f')
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 't':
			out.WriteByte('\t')
		case 'u':
			r, ok := p.hex4()
			if !ok {
				return "", false
			}
			if r >= 0xD800 && r < 0xDC00 && strings.HasPrefix(p.text[p.at:], `\u`) {
				// A high surrogate, perhaps followed by its low half.
				saved := p.at
				p.at += 2
				low, ok := p.hex4()
				if ok && low >= 0xDC00 && low < 0xE000 {
					r = 0x10000 + (r-0xD800)<<10 + (low - 0xDC00)
				} else {
					p.at = saved
				}
			}
			if r >= 0xD800 && r < 0xE000 {
				// Half a pair has no encoding in UTF-8 (ADR 0010, section 7).
				r = utf8.RuneError
			}
			out.WriteRune(r)
		default:
			return "", false
		}
	}
	return "", false
}

func (p *parser) array(depth int) (any, bool) {
	p.at++
	out := []any{}
	p.space()
	if p.at < len(p.text) && p.text[p.at] == ']' {
		p.at++
		return out, true
	}
	for {
		p.space()
		element, ok := p.value(depth + 1)
		if !ok {
			return nil, false
		}
		out = append(out, element)
		p.space()
		if p.at >= len(p.text) {
			return nil, false
		}
		switch p.text[p.at] {
		case ',':
			p.at++
		case ']':
			p.at++
			return out, true
		default:
			return nil, false
		}
	}
}

func (p *parser) object(depth int) (any, bool) {
	p.at++
	out := Object{}
	var position map[string]int
	indexes := false
	p.space()
	if p.at < len(p.text) && p.text[p.at] == '}' {
		p.at++
		return out, true
	}
	for {
		p.space()
		if p.at >= len(p.text) || p.text[p.at] != '"' {
			return nil, false
		}
		key, ok := p.str()
		if !ok {
			return nil, false
		}
		p.space()
		if p.at >= len(p.text) || p.text[p.at] != ':' {
			return nil, false
		}
		p.at++
		p.space()
		value, ok := p.value(depth + 1)
		if !ok {
			return nil, false
		}
		// A linear search while the object is small; a map once it is not.
		found := -1
		if position != nil {
			if at, seen := position[key]; seen {
				found = at
			}
		} else {
			for i := range out {
				if out[i].Key == key {
					found = i
					break
				}
			}
		}
		if found >= 0 {
			out[found].Value = value
		} else {
			out = append(out, Member{key, value})
			if position != nil {
				position[key] = len(out) - 1
			} else if len(out) > 16 {
				position = make(map[string]int, 64)
				for i := range out {
					position[out[i].Key] = i
				}
			}
			if isArrayIndex(key) {
				indexes = true
			}
		}
		p.space()
		if p.at >= len(p.text) {
			return nil, false
		}
		switch p.text[p.at] {
		case ',':
			p.at++
		case '}':
			p.at++
			if indexes {
				out = indexesFirst(out)
			}
			return out, true
		default:
			return nil, false
		}
	}
}

// isArrayIndex reports whether a key is the canonical text of an integer below 2^32 - 1, which
// JavaScript lists before every other key.
func isArrayIndex(key string) bool {
	if key == "" || len(key) > 10 || (len(key) > 1 && key[0] == '0') {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] < '0' || key[i] > '9' {
			return false
		}
	}
	n, err := strconv.ParseUint(key, 10, 64)
	return err == nil && n < 1<<32-1
}

// KeyOrder returns the members of an object in the order JavaScript lists its keys: those that
// are whole numbers first, by value, then the others as they were added.
func KeyOrder(members Object) Object { return indexesFirst(members) }

func indexesFirst(members Object) Object {
	out := make(Object, 0, len(members))
	for _, member := range members {
		if isArrayIndex(member.Key) {
			out = append(out, member)
		}
	}
	count := len(out)
	for i := 1; i < count; i++ {
		for j := i; j > 0; j-- {
			a, _ := strconv.ParseUint(out[j].Key, 10, 64)
			b, _ := strconv.ParseUint(out[j-1].Key, 10, 64)
			if a >= b {
				break
			}
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	for _, member := range members {
		if !isArrayIndex(member.Key) {
			out = append(out, member)
		}
	}
	return out
}
