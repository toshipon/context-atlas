package cli

import (
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
)

// ---------------------------------------------------------------------------------------------
// decisions
// ---------------------------------------------------------------------------------------------

var decisionsCommand = command{
	name:    "decisions",
	summary: "List the decision records newest first, with their tags and what replaced them",
	usage:   "atlas decisions [--tag <tag>]... [--since <YYYY-MM-DD>]",
	options: map[string]option{"tag": {takesValue: true, multiple: true}, "since": {takesValue: true}},
	run: func(in input) (*output, *core.Failure) {
		if len(in.positionals) > 0 {
			return nil, fail(usage, "decisions takes no argument; use --tag or --since")
		}
		opened, failure := openIndex(in.project)
		if failure != nil {
			return nil, failure
		}
		since, _ := in.arguments.value("since")
		data, lines, failure := decisionsOf(opened.graph, query.DecisionsRequest{Tags: in.arguments.lists["tag"], Since: since})
		if failure != nil {
			return nil, failure
		}
		return &output{data: data, text: lines}, nil
	},
}

// decisionsOf is what `atlas decisions` prints, and the tool `decisions` of the server returns.
func decisionsOf(graph *core.Graph, request query.DecisionsRequest) (jsonx.Object, []string, *core.Failure) {
	entries, failure := query.Decisions(graph, request)
	if failure != nil {
		return nil, nil, failure
	}
	listed := make([]any, len(entries))
	var lines []string
	replaced := 0
	for i, entry := range entries {
		listed[i] = entry.JSON()
		date := entry.Date
		if date == "" {
			date = "(no date)"
		}
		line := date + "  " + entry.Entity.ID + "  [" + entry.Entity.Status + "]  " + oneLine(entry.Entity.Name)
		if len(entry.Tags) > 0 {
			line += "  tags: " + strings.Join(entry.Tags, ", ")
		}
		if len(entry.SupersededBy) > 0 {
			replaced++
			line += "  replaced by " + strings.Join(entry.SupersededBy, ", ")
			if entry.Current != "" {
				line += "; the rule now is " + entry.Current
			}
		}
		lines = append(lines, line)
	}
	if len(entries) == 0 {
		lines = []string{"No decision record matches."}
	} else {
		lines = append(lines, number(len(entries))+" decision records, "+number(replaced)+" replaced")
	}
	return jsonx.Object{
		{Key: "decisions", Value: listed},
		{Key: "total", Value: len(entries)},
		{Key: "replaced", Value: replaced},
	}, lines, nil
}
