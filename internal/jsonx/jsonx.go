// Package jsonx reads and writes JSON the way JavaScript's JSON.parse and JSON.stringify do:
// an object keeps the order of its keys, numbers are written as JavaScript writes them, and
// strings are escaped as JavaScript escapes them. Output that must equal what the reference
// implementation wrote, byte for byte, goes through here (ADR 0010).
package jsonx

import (
	"math"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/jstext"
)

// A value is one of: nil, bool, float64, string, []any or Object. Stringify also accepts int,
// []string and anything that implements Marshaler.

// Member is one key of an object.
type Member struct {
	Key   string
	Value any
}

// Object is a JSON object. Keys are in the order they were written or added.
type Object []Member

// Marshaler is implemented by types that know their JSON form.
type Marshaler interface {
	JSON() any
}

// Get returns the value of a key.
func (o Object) Get(key string) (any, bool) {
	for i := range o {
		if o[i].Key == key {
			return o[i].Value, true
		}
	}
	return nil, false
}

// Has reports whether the object has the key.
func (o Object) Has(key string) bool {
	_, ok := o.Get(key)
	return ok
}

// Sorted returns a copy of the value in which every object's keys are in UTF-16 code-unit order.
func Sorted(value any) any {
	switch v := resolve(value).(type) {
	case Object:
		out := make(Object, len(v))
		for i, member := range v {
			out[i] = Member{member.Key, Sorted(member.Value)}
		}
		sortMembers(out)
		return out
	case []any:
		out := make([]any, len(v))
		for i, element := range v {
			out[i] = Sorted(element)
		}
		return out
	default:
		return v
	}
}

func sortMembers(members Object) {
	// Insertion sort: objects are small, and already sorted more often than not.
	for i := 1; i < len(members); i++ {
		for j := i; j > 0 && jstext.Less(members[j].Key, members[j-1].Key); j-- {
			members[j], members[j-1] = members[j-1], members[j]
		}
	}
}

// resolve turns the convenience types into the six value types.
func resolve(value any) any {
	for {
		switch v := value.(type) {
		case Marshaler:
			value = v.JSON()
			continue
		case int:
			return float64(v)
		case int64:
			return float64(v)
		case []string:
			out := make([]any, len(v))
			for i, s := range v {
				out[i] = s
			}
			return out
		case []Object:
			out := make([]any, len(v))
			for i, o := range v {
				out[i] = o
			}
			return out
		}
		return value
	}
}

// Stringify is JSON.stringify(value) for indent 0, and JSON.stringify(value, null, indent)
// otherwise.
func Stringify(value any, indent int) string {
	var out strings.Builder
	write(&out, value, indent, 0)
	return out.String()
}

func newline(out *strings.Builder, indent, depth int) {
	if indent == 0 {
		return
	}
	out.WriteByte('\n')
	for i := 0; i < indent*depth; i++ {
		out.WriteByte(' ')
	}
}

func write(out *strings.Builder, value any, indent, depth int) {
	switch v := resolve(value).(type) {
	case nil:
		out.WriteString("null")
	case bool:
		if v {
			out.WriteString("true")
		} else {
			out.WriteString("false")
		}
	case float64:
		out.WriteString(Number(v))
	case string:
		Quote(out, v)
	case []any:
		if len(v) == 0 {
			out.WriteString("[]")
			return
		}
		out.WriteByte('[')
		for i, element := range v {
			if i > 0 {
				out.WriteByte(',')
			}
			newline(out, indent, depth+1)
			write(out, element, indent, depth+1)
		}
		newline(out, indent, depth)
		out.WriteByte(']')
	case Object:
		if len(v) == 0 {
			out.WriteString("{}")
			return
		}
		out.WriteByte('{')
		for i, member := range v {
			if i > 0 {
				out.WriteByte(',')
			}
			newline(out, indent, depth+1)
			Quote(out, member.Key)
			out.WriteByte(':')
			if indent > 0 {
				out.WriteByte(' ')
			}
			write(out, member.Value, indent, depth+1)
		}
		newline(out, indent, depth)
		out.WriteByte('}')
	default:
		panic("jsonx: a value of a type JSON does not have")
	}
}

const hex = "0123456789abcdef"

// Quote writes a string as JSON.stringify does: only `"`, `\` and the control characters below
// U+0020 are escaped.
func Quote(out *strings.Builder, s string) {
	out.WriteByte('"')
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x20 && c != '"' && c != '\\' {
			continue
		}
		out.WriteString(s[start:i])
		start = i + 1
		switch c {
		case '"':
			out.WriteString(`\"`)
		case '\\':
			out.WriteString(`\\`)
		case '\b':
			out.WriteString(`\b`)
		case '\f':
			out.WriteString(`\f`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		default:
			out.WriteString(`\u00`)
			out.WriteByte(hex[c>>4])
			out.WriteByte(hex[c&0xF])
		}
	}
	out.WriteString(s[start:])
	out.WriteByte('"')
}

// Number is how JavaScript writes a number: the shortest digits that read back as the same
// value, in positional notation from 1e-6 up to 1e21 and with an exponent outside that range.
// NaN and the infinities are `null`, as in JSON.stringify.
func Number(f float64) string {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "null"
	}
	if f == 0 {
		return "0"
	}
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	// "d.ddde±xx": the shortest digits and the decimal exponent.
	text := strconv.FormatFloat(math.Abs(f), 'e', -1, 64)
	mantissa, exponentText, _ := strings.Cut(text, "e")
	exponent, _ := strconv.Atoi(exponentText)
	digits := strings.Replace(mantissa, ".", "", 1)
	k := len(digits)
	n := exponent + 1 // the value is 0.digits × 10^n

	var out strings.Builder
	if f < 0 {
		out.WriteByte('-')
	}
	switch {
	case k <= n && n <= 21:
		out.WriteString(digits)
		out.WriteString(strings.Repeat("0", n-k))
	case 0 < n && n <= 21:
		out.WriteString(digits[:n])
		out.WriteByte('.')
		out.WriteString(digits[n:])
	case -6 < n && n <= 0:
		out.WriteString("0.")
		out.WriteString(strings.Repeat("0", -n))
		out.WriteString(digits)
	default:
		out.WriteString(digits[:1])
		if k > 1 {
			out.WriteByte('.')
			out.WriteString(digits[1:])
		}
		out.WriteByte('e')
		if n-1 >= 0 {
			out.WriteByte('+')
		}
		out.WriteString(strconv.Itoa(n - 1))
	}
	return out.String()
}
