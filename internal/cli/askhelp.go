package cli

import (
	"regexp"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/query"
)

// What an answer that found nothing suggests: at most this many questions and documents.
const askSuggestions = 3

// The kinds of source that hold what a reader may expect an answer to have read, in the order
// they are said, and what they hold (ADR 0076).
var consultable = []struct {
	adapter, name, holds, holdsJapanese string
	// The words of a question that touch what the kind holds, lower-cased.
	touchedBy []string
}{
	{adapterGitHub, "GitHub", "pull requests, issues, commits", "プルリクエスト・issue・コミット",
		[]string{"github", "pull request", "pr ", "prs", "commit", "merged", "プルリク", "コミット", "マージ"}},
	{adapterJira, "Jira", "issues", "課題",
		[]string{"jira", "ticket", "issue", "backlog", "チケット", "課題", "イシュー", "起票"}},
	{adapterConfluence, "Confluence", "pages", "ページ",
		[]string{"confluence", "wiki", "page", "ページ"}},
	{adapterGDrive, "Google Drive", "documents", "文書",
		[]string{"google", "drive", "spreadsheet", "slides", "ドライブ", "スプレッドシート", "スライド"}},
}

// touches says whether a question names what a kind of source holds.
func touches(question string, position int) bool {
	question = strings.ToLower(question) + " "
	return slices.ContainsFunc(consultable[position].touchedBy, func(word string) bool { return strings.Contains(question, word) })
}

// suggestions is what to try when an answer found nothing: questions about what the question's
// words find, and the documents those records stand on. No model is asked.
type suggestions struct {
	rephrasings []string
	documents   []documentRef
	// False when nothing matched the question's words: then nothing is offered but where to
	// write what would answer it (ADR 0173).
	near    bool // Where a reason would be written, for a question that asks why (ADR 0098).
	writeIn *writeIn
}

// suggest finds, by search, the records near a question that was not answered: those that
// answer at least half of its words (ADR 0085). When none does, it offers nothing and says that
// nothing is near: a record that does not share the question's words is no answer to it, however
// often a project's first decisions are read (ADR 0173).
//
// A question that names records is offered only what is about them (ADR 0098): the records it
// names, then those search finds for their names that hold the longest word of one.
func (a *asker) suggest(question string, subjects []subject) *suggestions {
	out := &suggestions{rephrasings: []string{}, documents: []documentRef{}, near: true}
	limit := 10.0
	asked := query.QuestionQuery(question)
	if len(subjects) > 0 {
		// Headings that say a word of the name come first in search, and are left out.
		asked, limit = strings.Join(subjectTexts(subjects), " "), 50
	}
	found, failure := query.SearchIndex(a.opened.index, query.SearchRequest{Query: jstext.Slice16(asked, 200), Limit: &limit, Words: a.opened.words})
	if failure != nil {
		return out
	}
	ranked := make([]string, len(found.Hits))
	for i, hit := range found.Hits {
		ranked[i] = hit.Entity.ID
	}
	if len(subjects) > 0 {
		// The question's own words rank the records it names: prod before dev.
		if own, failure := query.SearchIndex(a.opened.index, query.SearchRequest{Query: jstext.Slice16(query.QuestionQuery(question), 200), Limit: &limit, Words: a.opened.words}); failure == nil {
			ranked = ranked[:0]
			for _, hit := range own.Hits {
				ranked = append(ranked, hit.Entity.ID)
			}
		}
	}
	entities := subjectEntities(subjects, ranked)
	for _, hit := range found.Hits {
		if slices.Contains(entities, hit.Entity) {
			continue
		}
		if len(subjects) > 0 {
			if aboutSubjects(hit.Entity, subjects) {
				entities = append(entities, hit.Entity)
			}
		} else if answered, asked := query.Answered(found, hit); asked > 0 && 2*answered >= asked {
			entities = append(entities, hit.Entity)
		}
	}
	if len(entities) == 0 {
		out.near = false
		return out
	}
	names := map[string]bool{}
	seen := map[documentRef]bool{}
	for _, entity := range entities {
		if asked := a.aboutQuestion(entity.Name); len(out.rephrasings) < askSuggestions && asked != "" && !names[asked] {
			names[asked] = true
			out.rephrasings = append(out.rephrasings, asked)
		}
		for _, id := range entity.EvidenceIDs {
			resolved := a.opened.graph.Evidence(id)
			if resolved == nil || len(out.documents) >= askSuggestions {
				continue
			}
			ref := documentRef{resolved.Record.Locator.SourceID, resolved.Record.Locator.Path}
			if !seen[ref] {
				seen[ref] = true
				out.documents = append(out.documents, ref)
			}
		}
	}
	return out
}

// The number a heading begins with ("2. ", "3.1 ").
var headingNumber = regexp.MustCompile(`^\d+(\.\d+)*\.?\s+`)

// The longest name a question is asked about.
const maxAskedName = 80

// aboutQuestion is a whole question about a record, in the language of the answers, or empty
// when its name is not one a question can be about: a heading cut at a comma, or a sentence
// (ADR 0085). The name is the source's, and is not translated.
func (a *asker) aboutQuestion(name string) string {
	name = strings.TrimSpace(headingNumber.ReplaceAllString(name, ""))
	if name == "" || jstext.Len16(name) > maxAskedName || strings.Contains(name, ", ") || strings.Contains(name, "、") || strings.ContainsAny(name, "。?？") {
		return ""
	}
	if a.language == "ja" {
		return "「" + name + "」について教えてください。"
	}
	return "Tell me about " + name + "."
}

// notConnected are the kinds of source the configuration has none of.
func (a *asker) notConnected() []int {
	var out []int
	for position, kind := range consultable {
		connected := false
		for _, source := range a.project.config.sources {
			connected = connected || source.adapter == kind.adapter
		}
		if !connected {
			out = append(out, position)
		}
	}
	return out
}

func (s *suggestions) JSON() jsonx.Object {
	documents := make([]any, len(s.documents))
	for i, ref := range s.documents {
		documents[i] = jsonx.Object{{Key: "sourceId", Value: ref.sourceID}, {Key: "path", Value: ref.path}}
	}
	out := jsonx.Object{{Key: "near", Value: s.near}, {Key: "rephrasings", Value: s.rephrasings}, {Key: "documents", Value: documents}}
	if s.writeIn != nil {
		out = append(out, jsonx.Member{Key: "writeIn", Value: jsonx.Object{{Key: "decisions", Value: nilIfEmpty(s.writeIn.decisions)}, {Key: "lines", Value: s.writeIn.lines}}})
	}
	return out
}

// notConnectedJSON names each kind and what it holds, in the language of the answers, for a
// page that names no source system itself.
func notConnectedJSON(kinds []int, language string) []any {
	out := make([]any, len(kinds))
	for i, position := range kinds {
		kind := consultable[position]
		holds := kind.holds
		if language == "ja" {
			holds = kind.holdsJapanese
		}
		out[i] = jsonx.Object{{Key: "adapter", Value: kind.adapter}, {Key: "name", Value: kind.name}, {Key: "holds", Value: holds}}
	}
	return out
}

// notConnectedLines say what was not consulted: how to connect a kind the question touches, and
// the others in one line (the interviews of 2026-11-30: eight lines after every answer).
func notConnectedLines(kinds []int, question string) []string {
	var lines, others []string
	for _, position := range kinds {
		kind := consultable[position]
		if !touches(question, position) {
			others = append(others, kind.name)
			continue
		}
		lines = append(lines, "Not consulted, as it is not connected: "+kind.name+" ("+kind.holds+")",
			"  To connect "+kind.name+`, add a source with "adapter": "`+kind.adapter+`" to `+configFile+".")
	}
	if len(others) > 0 {
		lines = append(lines, "Not connected: "+strings.Join(others, ", ")+" (atlas doctor says how to connect them)")
	}
	return lines
}
