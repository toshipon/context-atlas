package query

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// The two lines that enclose everything output takes from indexed sources when an agent reads
// it as text. Neither can occur between them: the data is JSON in which `<` and `>` are written
// as escapes. They are the markers of a Context Bridge prompt (ADR 0009), so that an agent meets
// one convention on both paths.
const (
	DataOpen  = "<<<ATLAS-DATA"
	DataClose = "ATLAS-DATA>>>"
)

const hexDigits = "0123456789abcdef"

// fenced is JSON for a data block, on one line. `<`, `>`, the two Unicode line separators and
// every format character (zero-width, direction overrides, tags) are written as `\u` escapes,
// which a JSON reader turns back into the same characters. So nothing in a block can look like
// a marker, start a line of its own or hide from a person who reads it.
func fenced(value any) string {
	text := jsonx.Stringify(value, 0)
	var out strings.Builder
	out.Grow(len(text))
	for _, r := range text {
		if r != '<' && r != '>' && r != '\u2028' && r != '\u2029' && !unicode.Is(unicode.Cf, r) {
			out.WriteRune(r)
			continue
		}
		units := []uint16{uint16(r)}
		if r > 0xFFFF {
			high, low := utf16.EncodeRune(r)
			units = []uint16{uint16(high), uint16(low)}
		}
		for _, unit := range units {
			out.WriteString(`\u`)
			for shift := 12; shift >= 0; shift -= 4 {
				out.WriteByte(hexDigits[unit>>shift&15])
			}
		}
	}
	return out.String()
}

// DataBlock is a JSON document between the two markers: one key of the document per line, and
// one element per line for a key that holds a list, so that the block stays readable and no
// record spans lines. Everything a caller takes from a source goes into the document; what the
// caller says in its own words stands outside the block.
func DataBlock(data jsonx.Object) string {
	lines := []string{DataOpen, "{"}
	for position, member := range data {
		comma := ","
		if position == len(data)-1 {
			comma = ""
		}
		list, isList := member.Value.([]any)
		if !isList || len(list) == 0 {
			lines = append(lines, " "+fenced(member.Key)+": "+fenced(member.Value)+comma)
			continue
		}
		lines = append(lines, " "+fenced(member.Key)+": [")
		for at, item := range list {
			separator := ","
			if at == len(list)-1 {
				separator = ""
			}
			lines = append(lines, "  "+fenced(item)+separator)
		}
		lines = append(lines, " ]"+comma)
	}
	return strings.Join(append(lines, "}", DataClose), "\n")
}

// DataOfBlock reads the data of a text that holds exactly one data block. For tests, and for
// anyone who wants to check what an agent was given.
func DataOfBlock(text string) (any, error) {
	lines := strings.Split(text, "\n")
	open, shut := -1, -1
	for position, line := range lines {
		switch line {
		case DataOpen:
			if open != -1 {
				return nil, errors.New("more than one data block opens")
			}
			open = position
		case DataClose:
			if shut != -1 {
				return nil, errors.New("more than one data block closes")
			}
			shut = position
		}
	}
	if open == -1 || shut <= open {
		return nil, errors.New("no data block")
	}
	return jsonx.Parse(strings.Join(lines[open+1:shut], "\n"))
}
