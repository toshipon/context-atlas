package cli

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
)

// What of the target itself an impact does not analyse (the eighth interviews): an impact is
// never said to be complete while something of the target is left.

// constantUse is a line of the file that declares a constant that names it.
type constantUse struct {
	path string
	line int
}

// The type of a constant of the code (ADR 0176).
const constantEntityType = "code:constant"

// leftOf leaves on the impact what of its target is not analysed, and returns the lines of the
// file of a constant that name it: where a constant is used is read from its file only, and its
// uses elsewhere are not analysed; a line of a file of values whose variable no root declares
// is not tied to what reads it.
func leftOf(p *project, graph *core.Graph, impact *query.Impact, readable map[string]bool) []constantUse {
	entity := graph.Entity(impact.TargetID)
	if entity == nil {
		return nil
	}
	if entity.Type == constantEntityType {
		file := ""
		for _, edge := range graph.RelationshipsOf(entity.ID) {
			if edge.Type == "part_of" && edge.From == entity.ID {
				file = edge.To
			}
		}
		if file == "" {
			return nil
		}
		impact.Leave(query.Reason{Reason: "usage_not_analysed", Detail: file, Resolve: "atlas impact " + file})
		return usesInFile(p, graph, entity, file, readable)
	}
	// A file of values: each of its lines whose variable no root declares, by name (the ninth
	// interviews).
	if path, isFile := strings.CutPrefix(entity.ID, "file:"); isFile && tfvarsFile.MatchString(path) {
		var names []string
		for _, line := range graph.Entities() {
			if at, ok := firstLocator(graph, line); ok && at.Path == path && graph.CoreTypeOf(line.Type) == "configuration" && !setsAVariable(graph, line.ID) {
				names = append(names, line.Name)
			}
		}
		if len(names) > 0 {
			slices.SortFunc(names, func(a, b string) int { return strings.Compare(a, b) })
			impact.Leave(query.Reason{Reason: "variables_not_found", Detail: strings.Join(names, ", "),
				Resolve: "declare each variable in the root this file of values is applied to, or remove its line"})
		}
		return nil
	}
	if at, ok := firstLocator(graph, entity); ok && graph.CoreTypeOf(entity.Type) == "configuration" && tfvarsFile.MatchString(at.Path) {
		if setsAVariable(graph, entity.ID) {
			return nil
		}
		impact.Leave(query.Reason{Reason: "variable_not_found", Detail: entity.Name,
			Resolve: `declare variable "` + entity.Name + `" in the root this file of values is applied to, or remove the line`})
	}
	return nil
}

// setsAVariable says whether a variable depends on a line of a file of values.
func setsAVariable(graph *core.Graph, lineID string) bool {
	for _, edge := range graph.RelationshipsOf(lineID) {
		if edge.To == lineID && edge.Type == "depends_on" {
			return true
		}
	}
	return false
}

// A file of values of Terraform.
var tfvarsFile = regexp.MustCompile(`\.tfvars(\.json)?$`)

// usesInFile are the lines of a file, other than those of the declaration, that name a constant
// as a word. Only the numbers of the lines are kept: nothing of their text is said.
func usesInFile(p *project, graph *core.Graph, constant *core.Entity, fileID string, readable map[string]bool) []constantUse {
	file := graph.Entity(fileID)
	if file == nil || len(file.EvidenceIDs) == 0 {
		return nil
	}
	declared, _ := firstLocator(graph, constant)
	text, read := readableText(p, graph, readable)(fileID)
	cited := graph.Evidence(file.EvidenceIDs[0])
	if !read || cited == nil {
		return nil
	}
	word := regexp.MustCompile(`\b` + regexp.QuoteMeta(constant.Name) + `\b`)
	var out []constantUse
	for at, line := range strings.Split(text, "\n") {
		number := at + 1
		if declared.Lines != nil && number >= declared.Lines.Start && number <= declared.Lines.End {
			continue
		}
		if word.MatchString(line) {
			out = append(out, constantUse{path: cited.Record.Locator.Path, line: number})
		}
	}
	return out
}

// fileText is the text of a file the index holds, read again from its source, or false when it
// cannot be read. It is read to find what it names, never to be said.
func fileText(p *project, graph *core.Graph, fileID string) (string, bool) {
	textRead(fileID)
	file := graph.Entity(fileID)
	if file == nil || len(file.EvidenceIDs) == 0 {
		return "", false
	}
	fetched, failure := core.FetchEvidence(context.Background(), graph, file.EvidenceIDs[:1], p.adapters, core.FetchOptions{
		Limits: jsonx.Object{{Key: "maxDocuments", Value: 1.0}, readAgain},
	})
	if failure != nil || len(fetched) == 0 || fetched[0].Outcome != core.OutcomeFetched && fetched[0].Outcome != core.OutcomeUnverifiable {
		return "", false
	}
	return string(fetched[0].Text), true
}

// textRead is told of every file fileText reads; a test sets it.
var textRead = func(string) {}

// readableText reads the text of a file: a test for a context (query.ContextRequest.TestText), the
// file of a constant for an impact. With readable, only of the sources it holds: the server reads no
// word of a text whose source lacks agentAccess (ADR 0102).
func readableText(p *project, graph *core.Graph, readable map[string]bool) func(string) (string, bool) {
	return func(id string) (string, bool) {
		if readable != nil {
			file := graph.Entity(id)
			if file == nil {
				return "", false
			}
			if at, ok := firstLocator(graph, file); !ok || !readable[at.SourceID] {
				return "", false
			}
		}
		return fileText(p, graph, id)
	}
}

// declaredBy reads the names a file declares (domaincode.FileDescriber), by its ID, of the sources
// readable holds when it is not nil (ADR 0102). Nothing of the text is said: a name is matched in
// the text of a test (the ninth interviews).
func declaredBy(p *project, graph *core.Graph, readable map[string]bool) func(string) []string {
	text := readableText(p, graph, readable)
	return func(id string) []string {
		file := graph.Entity(id)
		if file == nil || file.Type != "code:file" {
			return nil
		}
		content, read := text(id)
		if !read {
			return nil
		}
		for _, describer := range fileDescribers {
			if !describer.AppliesTo(file.Name) {
				continue
			}
			// The code of its package may use what a file does not export.
			declares := describer.Declares
			if every, ok := describer.(interface {
				Names(core.UntrustedText) []domaincode.Declared
			}); ok {
				declares = every.Names
			}
			var names []string
			for _, declared := range declares(core.UntrustedText(content)) {
				names = append(names, declared.Name)
			}
			return names
		}
		return nil
	}
}

// testReading is what impact reads to choose the tests to look at first.
func testReading(p *project, graph *core.Graph, readable map[string]bool) query.TestReading {
	return query.TestReading{Declared: declaredBy(p, graph, readable), Text: readableText(p, graph, readable)}
}

func usagesJSON(uses []constantUse) []any {
	out := make([]any, len(uses))
	for i, use := range uses {
		out[i] = jsonx.Object{{Key: "path", Value: use.path}, {Key: "line", Value: use.line}}
	}
	return out
}

// usageLine says the lines of its file that name a constant.
func usageLine(uses []constantUse, file string) string {
	if len(uses) == 0 {
		return "Used in " + file + ": no other line names it"
	}
	lines := make([]string, len(uses))
	for i, use := range uses {
		lines[i] = number(use.line)
	}
	if len(uses) == 1 {
		return "Used in " + file + ": line " + lines[0]
	}
	return "Used in " + file + ": lines " + strings.Join(lines, ", ")
}

// leftLines say what of the target is not analysed, in the reasons an impact is not complete.
func leftLines(reason query.Reason) []string {
	switch reason.Reason {
	case "usage_not_analysed":
		return []string{"  where a constant is used outside the file that declares it is not analysed"}
	case "variable_not_found":
		return []string{"  unknown: the variable it sets is not found (no variable " + reason.Detail + " is declared), so what reads the value is not known"}
	case "variables_not_found":
		var lines []string
		for _, name := range strings.Split(reason.Detail, ", ") {
			lines = append(lines, "  unknown: "+name+": no variable "+name+" is declared, so what reads the value is not known")
		}
		return lines
	}
	return nil
}
