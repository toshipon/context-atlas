package core

import (
	"errors"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/schema"
)

// Failure is why something was refused: a code for programs and a message for people.
type Failure struct {
	Code    string
	Message string
}

func (f *Failure) Error() string { return f.Message }

func sortedByID(records []any) []any {
	out := append([]any(nil), records...)
	idOf := func(record any) string {
		id, _ := record.(jsonx.Object).Get("id")
		s, _ := id.(string)
		return s
	}
	// Code-unit order, so the output does not depend on the machine's locale.
	sort.SliceStable(out, func(i, j int) bool { return jstext.Less(idOf(out[i]), idOf(out[j])) })
	return out
}

// SerializeIndex returns the canonical text of an index: collections sorted by ID, keys sorted,
// each record on a line of its own, trailing newline (ADR 0003, ADR 0028). Equal indexes give
// equal bytes, which is what lets an incremental update be compared with a full rebuild. It
// fails if the index breaks the schema, so no invalid artifact is ever written.
func SerializeIndex(index *Index) (string, error) {
	valid, issues := schema.Parse(IndexSchema, index.JSON())
	if len(issues) > 0 {
		return "", errors.New(schema.Prettify(issues))
	}
	object := jsonx.Sorted(valid.(jsonx.Object)).(jsonx.Object)
	var out strings.Builder
	out.WriteString("{")
	for i, member := range object {
		if i > 0 {
			out.WriteString(",")
		}
		out.WriteString("\n  ")
		jsonx.Quote(&out, member.Key)
		out.WriteString(": ")
		list, isList := member.Value.([]any)
		if !isList {
			out.WriteString(jsonx.Stringify(member.Value, 0))
			continue
		}
		if len(list) == 0 {
			out.WriteString("[]")
			continue
		}
		out.WriteString("[")
		for n, record := range sortedByID(list) {
			if n > 0 {
				out.WriteString(",")
			}
			out.WriteString("\n    ")
			out.WriteString(jsonx.Stringify(record, 0))
		}
		out.WriteString("\n  ]")
	}
	out.WriteString("\n}\n")
	return out.String(), nil
}

// ParseIndex parses and validates index text. The only way text becomes an Index.
func ParseIndex(text string) (*Index, *Failure) {
	value, err := jsonx.Parse(text)
	if err != nil {
		return nil, &Failure{Code: "invalid_json", Message: "The index is not valid JSON"}
	}
	valid, issues := schema.Parse(IndexSchema, value)
	if len(issues) > 0 {
		return nil, &Failure{Code: "invalid_index", Message: schema.Prettify(issues)}
	}
	index := indexFromJSON(valid.(jsonx.Object))
	return &index, nil
}
