package cloudformation

import "strings"

// A reader for as much of TOML as a configuration of the serverless command line is written
// in: tables, and under each the keys whose value is a string or a list of strings, with the
// line each string is on. Any other value is a key without text. Comments are dropped.
//
// It never fails: a line it cannot make sense of is passed over.

type tomlTable struct {
	// The name as written, with its parts joined by dots: `prod.deploy.parameters`. Empty for
	// what stands above the first table.
	name    string
	entries []tomlEntry
}

type tomlEntry struct {
	key string
	// The strings of the value, and the line each starts on, 1-based.
	texts []string
	lines []int
}

type tomlReader struct {
	text string
	at   int
	line int
}

func (t *tomlReader) more() bool { return t.at < len(t.text) }

// blank skips whitespace and comments; over line breaks too when lines is set.
func (t *tomlReader) blank(lines bool) {
	for t.more() {
		switch c := t.text[t.at]; {
		case c == ' ' || c == '\t' || c == '\r':
			t.at++
		case c == '\n' && lines:
			t.at++
			t.line++
		case c == '#':
			for t.more() && t.text[t.at] != '\n' {
				t.at++
			}
		default:
			return
		}
	}
}

// restOfLine moves behind the end of the line.
func (t *tomlReader) restOfLine() {
	for t.more() && t.text[t.at] != '\n' {
		t.at++
	}
	if t.more() {
		t.at++
		t.line++
	}
}

// quoted reads a string in quotes of either kind, on one line or, in three quotes, over
// several. It returns the text; a string that is never ended ends with its line, or with the
// document when it was opened with three quotes.
func (t *tomlReader) quoted() string {
	quote := t.text[t.at]
	triple := strings.HasPrefix(t.text[t.at:], strings.Repeat(string(quote), 3))
	if triple {
		t.at += 3
		// A line break directly behind the opening quotes is not part of the text.
		if strings.HasPrefix(t.text[t.at:], "\r\n") {
			t.at++
		}
		if t.more() && t.text[t.at] == '\n' {
			t.at++
			t.line++
		}
	} else {
		t.at++
	}
	var text strings.Builder
	for t.more() {
		c := t.text[t.at]
		switch {
		case triple && strings.HasPrefix(t.text[t.at:], strings.Repeat(string(quote), 3)):
			t.at += 3
			return text.String()
		case !triple && c == quote:
			t.at++
			return text.String()
		case !triple && c == '\n':
			return text.String()
		case c == '\\' && quote == '"' && t.at+1 < len(t.text):
			t.at++
			switch escaped := t.text[t.at]; escaped {
			case 'n':
				text.WriteByte('\n')
			case 't':
				text.WriteByte('\t')
			case 'r':
				text.WriteByte('\r')
			case 'b':
				text.WriteByte('\b')
			case 'f':
				text.WriteByte('\f')
			case 'u', 'U':
				digits := map[byte]int{'u': 4, 'U': 8}[escaped]
				value, read := rune(0), 0
				for read < digits && t.at+1+read < len(t.text) {
					digit := strings.IndexByte("0123456789abcdef", t.text[t.at+1+read]|0x20)
					if digit < 0 || (t.text[t.at+1+read] < '0') {
						break
					}
					value = value*16 + rune(digit)
					read++
				}
				if read == digits {
					text.WriteRune(value)
					t.at += digits
				} else {
					text.WriteByte(escaped)
				}
			case '\n':
				// A backslash at the end of a line joins it to the next.
				t.line++
				for t.at+1 < len(t.text) && strings.IndexByte(" \t\r\n", t.text[t.at+1]) >= 0 {
					if t.text[t.at+1] == '\n' {
						t.line++
					}
					t.at++
				}
			default:
				text.WriteByte(escaped)
			}
			t.at++
		default:
			if c == '\n' {
				t.line++
			}
			text.WriteByte(c)
			t.at++
		}
	}
	return text.String()
}

// name reads the name of a table or a key: bare or quoted parts joined by dots, up to a
// character that ends it.
func (t *tomlReader) name(end string) string {
	var parts []string
	for t.more() {
		t.blank(false)
		if !t.more() || t.text[t.at] == '\n' || strings.IndexByte(end, t.text[t.at]) >= 0 {
			break
		}
		if t.text[t.at] == '"' || t.text[t.at] == '\'' {
			parts = append(parts, t.quoted())
		} else {
			start := t.at
			for t.more() && strings.IndexByte(" \t\r\n.#"+end, t.text[t.at]) < 0 {
				t.at++
			}
			if t.at == start {
				break
			}
			parts = append(parts, t.text[start:t.at])
		}
		t.blank(false)
		if !t.more() || t.text[t.at] != '.' {
			break
		}
		t.at++
	}
	return strings.Join(parts, ".")
}

// skipValue moves behind a value that is no string: a number, a date, a list in a list, an
// inline table. Brackets are counted, so that a list over several lines is passed as a whole.
func (t *tomlReader) skipValue() {
	depth := 0
	for t.more() {
		switch c := t.text[t.at]; {
		case c == '"' || c == '\'':
			t.quoted()
			continue
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			if depth == 0 {
				return
			}
			depth--
		case c == ',' && depth == 0:
			return
		case c == '#':
			t.blank(false)
			continue
		case c == '\n':
			if depth == 0 {
				return
			}
			t.line++
		}
		t.at++
	}
}

func parseTOML(text string) []tomlTable {
	t := &tomlReader{text: strings.TrimPrefix(text, "\xef\xbb\xbf"), line: 1}
	tables := []tomlTable{{}}
	for t.more() {
		t.blank(true)
		if !t.more() {
			break
		}
		if t.text[t.at] == '[' {
			for t.more() && t.text[t.at] == '[' {
				t.at++
			}
			tables = append(tables, tomlTable{name: t.name("]")})
			t.restOfLine()
			continue
		}
		key := t.name("=")
		if !t.more() || t.text[t.at] != '=' || key == "" {
			t.restOfLine()
			continue
		}
		t.at++
		t.blank(false)
		entry := tomlEntry{key: key}
		switch {
		case !t.more():
		case t.text[t.at] == '"' || t.text[t.at] == '\'':
			entry.lines = append(entry.lines, t.line)
			entry.texts = append(entry.texts, t.quoted())
		case t.text[t.at] == '[':
			t.at++
			for t.more() {
				t.blank(true)
				if !t.more() || t.text[t.at] == ']' {
					break
				}
				if t.text[t.at] == '"' || t.text[t.at] == '\'' {
					entry.lines = append(entry.lines, t.line)
					entry.texts = append(entry.texts, t.quoted())
				} else if t.text[t.at] == ',' {
					t.at++
				} else {
					before := t.at
					t.skipValue()
					if t.at == before {
						t.at++
					}
				}
			}
		default:
			t.skipValue()
		}
		tables[len(tables)-1].entries = append(tables[len(tables)-1].entries, entry)
		t.restOfLine()
	}
	return tables
}
