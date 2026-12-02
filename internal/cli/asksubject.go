package cli

import (
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// ---------------------------------------------------------------------------------------------
// What a question is about, and where its answer would be written (ADR 0098)
// ---------------------------------------------------------------------------------------------

const (
	// The shortest and the longest name a question is about.
	minSubject = 3
	maxSubject = 64
	// Entities of the subjects a question starts from, before what search finds.
	askSubjectSeeds = 3
	// Lines of settings an answer that found nothing names, as the Deep Dive does.
	maxSettingLines = 4
)

// Kinds of entity whose names are words of a document rather than names of a thing.
var notSubjects = map[string]bool{"sections:section": true, "code:directory": true}

// subject is a name a question holds whole and the entities it is the name of.
type subject struct {
	name     string
	entities []*core.Entity
}

// subjectNames are the names of an entity a question may say: its name, and of a setting the
// part after its last dot (`var.app_replicas` is `app_replicas`). A name of one plain word says
// nothing a question would not say of anything else, and is left out.
func subjectNames(entity *core.Entity) []string {
	if notSubjects[entity.Type] {
		return nil
	}
	names := []string{entity.Name}
	if at := strings.LastIndex(entity.Name, "."); entity.Type == "configuration" && at >= 0 {
		names = append(names, entity.Name[at+1:])
	}
	out := []string{}
	for _, name := range names {
		length := jstext.Len16(name)
		if length >= minSubject && length <= maxSubject && strings.ContainsAny(name, " _.-/0123456789") {
			out = append(out, jstext.ToLower(name))
		}
	}
	return out
}

// wordCharacter is a character a name does not begin or end next to.
func wordCharacter(r byte) bool {
	return r == '_' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z'
}

// holdsWhole says whether a lower-cased question holds a name, not inside a longer word.
func holdsWhole(question, name string) bool {
	for from := 0; from < len(question); {
		at := strings.Index(question[from:], name)
		if at < 0 {
			return false
		}
		at += from
		end := at + len(name)
		if (at == 0 || !wordCharacter(question[at-1])) && (end == len(question) || !wordCharacter(question[end])) {
			return true
		}
		from = at + 1
	}
	return false
}

// subjectsOf are what a question is about: the names of records it holds whole, without those
// inside a longer one it holds, in the order the question says them.
func (a *asker) subjectsOf(question string) []subject {
	lower := jstext.ToLower(question)
	found := map[string][]*core.Entity{}
	for i := range a.opened.index.Entities {
		entity := &a.opened.index.Entities[i]
		for _, name := range subjectNames(entity) {
			if holdsWhole(lower, name) && !slices.Contains(found[name], entity) {
				found[name] = append(found[name], entity)
			}
		}
	}
	names := make([]string, 0, len(found))
	for name := range found {
		inside := false
		for other := range found {
			inside = inside || (other != name && strings.Contains(other, name))
		}
		if !inside {
			names = append(names, name)
		}
	}
	sort.SliceStable(names, func(i, j int) bool { return strings.Index(lower, names[i]) < strings.Index(lower, names[j]) })
	out := make([]subject, len(names))
	for i, name := range names {
		out[i] = subject{name: name, entities: found[name]}
	}
	return out
}

func subjectTexts(subjects []subject) []string {
	out := make([]string, len(subjects))
	for i, s := range subjects {
		out[i] = s.name
	}
	return out
}

// longestWord is the longest word of a name: what a record about it must say.
func longestWord(name string) string {
	best := ""
	for _, word := range strings.FieldsFunc(name, func(r rune) bool { return r == ' ' || r == '.' || r == '/' }) {
		if len(word) > len(best) {
			best = word
		}
	}
	return best
}

// aboutSubjects says whether an entity is about one of the subjects: its name holds one whole,
// or, for a thing that is not a heading or a folder, its ID or its name holds the longest word
// of one (internal/query/impact.go is about atlas impact; a heading that says impact is not).
func aboutSubjects(entity *core.Entity, subjects []subject) bool {
	name := unspacedLower(entity.Name)
	text := jstext.ToLower(entity.ID + " " + entity.Name)
	return slices.ContainsFunc(subjects, func(s subject) bool {
		return strings.Contains(name, unspacedLower(s.name)) || !notSubjects[entity.Type] && strings.Contains(text, longestWord(s.name))
	})
}

func unspacedLower(text string) string {
	return strings.Join(strings.Fields(jstext.ToLower(text)), "")
}

// subjectEntities are the entities the subjects are the names of, in the order of the subjects,
// and of each in the order search ranked them.
func subjectEntities(subjects []subject, found []string) []*core.Entity {
	var out []*core.Entity
	for _, s := range subjects {
		entities := slices.Clone(s.entities)
		rank := func(entity *core.Entity) int {
			if at := slices.Index(found, entity.ID); at >= 0 {
				return at
			}
			return len(found)
		}
		slices.SortStableFunc(entities, func(x, y *core.Entity) int { return rank(x) - rank(y) })
		out = append(out, entities...)
	}
	return out
}

// writeIn is where a reason would be written, as the Deep Dive says it: the folder most decision
// records are in, and the lines that set the settings a question is about, then those of what
// gives them their value.
type writeIn struct {
	decisions string
	lines     []string
}

func (a *asker) whereToWrite(settings []*core.Entity) *writeIn {
	graph := a.opened.graph
	folders := map[string]int{}
	for i := range a.opened.index.Entities {
		decision := &a.opened.index.Entities[i]
		if graph.CoreTypeOf(decision.Type) != "decision" || len(decision.EvidenceIDs) == 0 {
			continue
		}
		if resolved := graph.Evidence(decision.EvidenceIDs[0]); resolved != nil && strings.Contains(resolved.Record.Locator.Path, "/") {
			folders[path.Dir(resolved.Record.Locator.Path)]++
		}
	}
	out := &writeIn{lines: []string{}}
	best := 0
	for folder, count := range folders {
		if count > best || count == best && folder < out.decisions {
			out.decisions, best = folder, count
		}
	}
	chain := []*core.Entity{}
	for _, setting := range settings {
		if graph.CoreTypeOf(setting.Type) == "configuration" && !slices.Contains(chain, setting) {
			chain = append(chain, setting)
		}
	}
	for at := 0; at < len(chain) && len(chain) < maxSettingLines; at++ {
		for _, edge := range graph.RelationshipsOf(chain[at].ID) {
			next := graph.Entity(edge.To)
			if edge.From == chain[at].ID && valueEdges[edge.Type] && next != nil && graph.CoreTypeOf(next.Type) == "configuration" && !slices.Contains(chain, next) && len(chain) < maxSettingLines {
				chain = append(chain, next)
			}
		}
	}
	for _, setting := range chain[:min(len(chain), maxSettingLines)] {
		if len(setting.EvidenceIDs) == 0 {
			continue
		}
		if resolved := graph.Evidence(setting.EvidenceIDs[0]); resolved != nil {
			if line := locatorText(resolved.Record.Locator); !slices.Contains(out.lines, line) {
				out.lines = append(out.lines, line)
			}
		}
	}
	return out
}

// locatorText is a place as the explorer writes it: the path, and the line or the lines.
func locatorText(locator core.Locator) string {
	if locator.Lines == nil {
		return locator.Path
	}
	if locator.Lines.Start == locator.Lines.End {
		return locator.Path + ":" + number(locator.Lines.Start)
	}
	return locator.Path + ":" + number(locator.Lines.Start) + "-" + number(locator.Lines.End)
}

// sentence is where to write, in the words of the Deep Dive.
func (w *writeIn) sentence() string {
	out := "To write it down: "
	if w.decisions == "" {
		out += "a decision record (an ADR)"
	} else {
		out += "a decision record (" + w.decisions + ")"
	}
	if len(w.lines) > 0 {
		out += ", or a comment next to the line that sets it (" + strings.Join(w.lines, ", ") + ")"
	}
	return out + "."
}
