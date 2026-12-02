package terraform

import (
	"strings"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A variable file written as JSON (`*.tfvars.json`) is one object: each member sets the variable
// of its name, and a member whose value is an object has entries, as an object written out in a
// variable file of HCL has (ADR 0095). What is read of it is what is read of the other: the
// name, the value as written with its spaces collapsed, the lines. JSON has no comment and
// nothing in a value is evaluated.

// The depth of arrays and objects read, at most, as for HCL.
const maxJSONDepth = 64

type jsonReader struct {
	text string
	at   int
	line int
}

// parseVariablesJSON reads the members of a variable file written as JSON. It returns false for
// text that is not one object of members.
func parseVariablesJSON(text string) ([]Node, bool) {
	r := &jsonReader{text: text, line: 1}
	r.space()
	if r.at >= len(r.text) || r.text[r.at] != '{' {
		return nil, false
	}
	_, _, members, ok := r.value(0)
	if !ok {
		return nil, false
	}
	r.space()
	if r.at != len(r.text) {
		return nil, false
	}
	return members, true
}

func (r *jsonReader) space() {
	for r.at < len(r.text) {
		switch r.text[r.at] {
		case '\n':
			r.line++
		case ' ', '\t', '\r':
		default:
			return
		}
		r.at++
	}
}

// value reads one value. It returns the value as written with the spaces between its tokens
// collapsed, the line it ends on, and for an object its members.
func (r *jsonReader) value(depth int) (string, int, []Node, bool) {
	if depth > maxJSONDepth || r.at >= len(r.text) {
		return "", 0, nil, false
	}
	switch c := r.text[r.at]; {
	case c == '{' || c == '[':
		object := c == '{'
		closing := byte('}')
		if !object {
			closing = ']'
		}
		r.at++
		var written strings.Builder
		written.WriteByte(c)
		var members []Node
		first := true
		for {
			r.space()
			if r.at < len(r.text) && r.text[r.at] == closing && first {
				break
			}
			if !first {
				if r.at >= len(r.text) || r.text[r.at] != ',' {
					return "", 0, nil, false
				}
				r.at++
				written.WriteByte(',')
				r.space()
			}
			first = false
			written.WriteByte(' ')
			if object {
				start := r.line
				key, ok := r.str()
				if !ok {
					return "", 0, nil, false
				}
				name, err := jsonx.Parse(key)
				if err != nil {
					return "", 0, nil, false
				}
				r.space()
				if r.at >= len(r.text) || r.text[r.at] != ':' {
					return "", 0, nil, false
				}
				r.at++
				r.space()
				inner, end, entries, ok := r.value(depth + 1)
				if !ok {
					return "", 0, nil, false
				}
				written.WriteString(key + ": " + inner)
				members = append(members, Node{Name: name.(string), Expression: inner, Entries: entries, Line: start, EndLine: end})
			} else {
				inner, _, _, ok := r.value(depth + 1)
				if !ok {
					return "", 0, nil, false
				}
				written.WriteString(inner)
			}
			r.space()
			if r.at < len(r.text) && r.text[r.at] == closing {
				break
			}
		}
		if written.Len() > 1 {
			written.WriteByte(' ')
		}
		r.at++
		written.WriteByte(closing)
		if !object {
			members = nil
		} else if members == nil {
			members = []Node{}
		}
		return written.String(), r.line, members, true
	case c == '"':
		written, ok := r.str()
		return written, r.line, nil, ok
	default:
		start := r.at
		for r.at < len(r.text) && strings.IndexByte(",:]} \t\r\n{[\"", r.text[r.at]) < 0 {
			r.at++
		}
		written := r.text[start:r.at]
		if _, err := jsonx.Parse(written); err != nil || written == "" {
			return "", 0, nil, false
		}
		return written, r.line, nil, true
	}
}

// str reads a string, and returns it as JSON writes it, with its quotes: an escape of what can
// be written as it is is not kept, so that a rule that reads names and values reads what the
// string says (`api_\u0074oken` is `api_token`).
func (r *jsonReader) str() (string, bool) {
	if r.at >= len(r.text) || r.text[r.at] != '"' {
		return "", false
	}
	start := r.at
	for r.at++; r.at < len(r.text); r.at++ {
		switch r.text[r.at] {
		case '\\':
			r.at++
		case '\n':
			return "", false
		case '"':
			r.at++
			decoded, err := jsonx.Parse(r.text[start:r.at])
			if err != nil {
				return "", false
			}
			return jsonx.Stringify(decoded, 0), true
		}
	}
	return "", false
}
