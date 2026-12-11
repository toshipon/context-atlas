package query

import (
	"sort"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// QuotedEvidence is the text behind one evidence record, as output quotes it. Text is present
// only when it was asked for and the source is authorized; every other outcome says why there
// is none.
type QuotedEvidence struct {
	EvidenceID string
	// fetched, stale, withheld, inaccessible or skipped.
	Outcome string
	// The text, when the outcome is fetched or stale.
	UntrustedText string
	// Why there is no text, for every other outcome.
	Reason string
}

// HoldsText reports whether the outcome carries the text.
func (q QuotedEvidence) HoldsText() bool {
	return q.Outcome == core.OutcomeFetched || q.Outcome == core.OutcomeStale
}

// JSON returns the quoted evidence as a JSON object.
func (q QuotedEvidence) JSON() any {
	out := jsonx.Object{{Key: "evidenceId", Value: q.EvidenceID}, {Key: "outcome", Value: q.Outcome}}
	if q.HoldsText() {
		return append(out, jsonx.Member{Key: "untrustedText", Value: q.UntrustedText})
	}
	return append(out, jsonx.Member{Key: "reason", Value: q.Reason})
}

// EvidenceText is quoted evidence with the notice that says what it is.
type EvidenceText struct {
	// Says that the items are quoted data. Travels with them wherever they go.
	Notice string
	Items  []QuotedEvidence
}

// JSON returns the evidence text as a JSON object.
func (e *EvidenceText) JSON() any {
	items := make([]any, len(e.Items))
	for i, item := range e.Items {
		items[i] = item.JSON()
	}
	return jsonx.Object{{Key: "notice", Value: e.Notice}, {Key: "items", Value: items}}
}

// SourceLink says where a source is, for a view that may link to its files.
type SourceLink struct {
	SourceID string
	// A relative URL of the source's root, ending in `/`. Never an absolute path.
	Base string
	// Path prefixes of locators that do not name a file of the source, and so get no link.
	NotFiles []string
}

// ExplorerDocumentOptions is what an explorer document holds besides the index.
type ExplorerDocumentOptions struct {
	GeneratedAt  string
	Domains      []*core.DomainDefinition
	SourceLinks  []SourceLink
	EvidenceText *EvidenceText
	// The questions of the project, as JSON. Nil when the document carries none. They are
	// written with the rules of the index by whoever calls, as the gaps are written here: a
	// page opened from a file can work neither out.
	Learning any
	// The icons of a local pack, as JSON (ADR 0020). Nil when the document carries none.
	Icons any
	// The components of each environment and the flows between them, as JSON (ADR 0027).
	// Worked out from the index by whoever calls; nil when the document carries none.
	Architecture any
	// What a model wrote about the project, after the citation check, as JSON (ADR 0027).
	// Nil when nothing was written.
	Explanations any
	// The families of environments that a configuration names, by source (ADR 0025). Only
	// sources that name some are listed.
	Environments []SourceEnvironments
	// The categories of features in the order a reader is shown them, with who each is for, as
	// JSON (ADR 0030). Nil when the index records none.
	FeatureCategories any
	// The features that what a model judged to be a mechanism works for, as JSON (ADR 0033).
	// Nil when there is none.
	FeatureParents any
	// The plan of the wiki and its diagrams, as JSON (ADR 0039). Nil for none.
	Wiki any
	// How fresh the index is, as JSON (ADR 0073). Nil for a document that does not say.
	Freshness any
	// The key a page served by `atlas serve` asks with (ADR 0048). Empty for a page that is a
	// file, which has no server to ask.
	ChatKey string
	// What is open, with what bears on each, and when the last run was, as JSON (ADR 0077).
	// Worked out by `Audit` with the rules of the domains; nil when the document carries none.
	Audit any
	// The files of values a source holds and does not read, as JSON (ADR 0084): the source and
	// the path of each. Nil when there is none.
	UnreadValueFiles any
	// The module calls whose module is fetched from another repository, as JSON: the ID of each
	// call, the repository, the directory in it and the version. Nil when there is none.
	RemoteModules any
	// The value of each variable of a directory that an environment calls from a remote
	// repository, in each environment, as JSON (the ninth interviews). Nil when there is none.
	EnvironmentValues any
	// What a change of each file of code reaches, as atlas impact says it, by the ID of the file
	// (FileImpacts). Nil when there is none.
	Impacts any
}

// SourceEnvironments is what the configuration of one source says its environments are.
type SourceEnvironments struct {
	SourceID string
	Families []EnvironmentFamily
}

// EnvironmentFamily is a family of environments, by name, with the directories of its
// environments relative to the root of the source.
type EnvironmentFamily struct {
	Name  string
	Roots []string
}

// Code-unit order, as the index file is written.
func byID[T any](records []T, idOf func(*T) string) []*T {
	out := make([]*T, len(records))
	for i := range records {
		out[i] = &records[i]
	}
	sort.SliceStable(out, func(i, j int) bool { return jstext.Less(idOf(out[i]), idOf(out[j])) })
	return out
}

func jsonOf[T any](records []*T, convert func(*T) any) []any {
	out := make([]any, len(records))
	for i, record := range records {
		out[i] = convert(record)
	}
	return out
}

// withoutContentHash is an evidence record without its hash, and with the word that it has none.
func withoutContentHash(record *core.Evidence) any {
	out := jsonx.Object{}
	for _, member := range record.JSON().(jsonx.Object) {
		if member.Key != "contentHash" {
			out = append(out, member)
		}
	}
	if record.ContentHash == "" {
		out = append(out, jsonx.Member{Key: "unverifiable", Value: true})
	}
	return out
}

// ExplorerDocument is everything the explorer reads, in one JSON document
// (`docs/explorer-contract.md`). The explorer runs in a browser from a file and can ask nothing
// afterwards, so what needs the rules of the index is worked out here: the gaps of every
// record, and the answering rules.
func ExplorerDocument(index *core.Index, graph *core.Graph, options ExplorerDocumentOptions) jsonx.Object {
	entities := byID(index.Entities, func(e *core.Entity) string { return e.ID })
	relationships := byID(index.Relationships, func(r *core.Relationship) string { return r.ID })
	claims := byID(index.Claims, func(c *core.Claim) string { return c.ID })

	// What `GapsOf` reports for all entities, then all relationships, then all claims.
	records := make([]core.Record, 0, len(entities)+len(relationships)+len(claims))
	for _, entity := range entities {
		records = append(records, entity)
	}
	for _, relationship := range relationships {
		records = append(records, relationship)
	}
	for _, claim := range claims {
		records = append(records, claim)
	}
	gaps := []any{}
	for _, gap := range core.GapsOf(graph, records) {
		gaps = append(gaps, gap.JSON())
	}

	domains := make([]any, len(options.Domains))
	for i, domain := range options.Domains {
		domains[i] = domain.JSON()
	}
	links := jsonx.Object{}
	for _, link := range options.SourceLinks {
		links = append(links, jsonx.Member{Key: link.SourceID, Value: jsonx.Object{
			{Key: "base", Value: link.Base},
			{Key: "notFiles", Value: append([]string{}, link.NotFiles...)},
		}})
	}

	document := jsonx.Object{
		{Key: "format", Value: 1},
		{Key: "generatedAt", Value: options.GeneratedAt},
		{Key: "index", Value: jsonx.Object{
			{Key: "schemaVersion", Value: 1},
			{Key: "sources", Value: jsonOf(byID(index.Sources, func(s *core.Source) string { return s.ID }), func(s *core.Source) any { return s.JSON() })},
			// A hash of a short line can be guessed back to the line. A reader has no use for it.
			{Key: "evidence", Value: jsonOf(byID(index.Evidence, func(e *core.Evidence) string { return e.ID }), withoutContentHash)},
			{Key: "entities", Value: jsonOf(entities, func(e *core.Entity) any { return e.JSON() })},
			{Key: "relationships", Value: jsonOf(relationships, func(r *core.Relationship) any { return r.JSON() })},
			{Key: "claims", Value: jsonOf(claims, func(c *core.Claim) any { return c.JSON() })},
		}},
		{Key: "domains", Value: domains},
		{Key: "gaps", Value: gaps},
		{Key: "answeringRules", Value: AnsweringRules},
		// The order in which JavaScript lists the keys of an object: whole numbers first.
		{Key: "sourceLinks", Value: jsonx.KeyOrder(links)},
		{Key: "searchVocabulary", Value: vocabularyJSON()},
	}
	if options.Learning != nil {
		document = append(document, jsonx.Member{Key: "learning", Value: options.Learning})
	}
	if options.Icons != nil {
		document = append(document, jsonx.Member{Key: "icons", Value: options.Icons})
	}
	if options.Architecture != nil {
		document = append(document, jsonx.Member{Key: "architecture", Value: options.Architecture})
	}
	if options.Explanations != nil {
		document = append(document, jsonx.Member{Key: "explanations", Value: options.Explanations})
	}
	if len(options.Environments) > 0 {
		bySource := jsonx.Object{}
		for _, source := range options.Environments {
			families := jsonx.Object{}
			for _, family := range source.Families {
				families = append(families, jsonx.Member{Key: family.Name, Value: append([]string{}, family.Roots...)})
			}
			bySource = append(bySource, jsonx.Member{Key: source.SourceID, Value: families})
		}
		document = append(document, jsonx.Member{Key: "environments", Value: bySource})
	}
	if options.FeatureCategories != nil {
		document = append(document, jsonx.Member{Key: "featureCategories", Value: options.FeatureCategories})
	}
	if options.FeatureParents != nil {
		document = append(document, jsonx.Member{Key: "featureParents", Value: options.FeatureParents})
	}
	if options.Wiki != nil {
		document = append(document, jsonx.Member{Key: "wiki", Value: options.Wiki})
	}
	if options.Audit != nil {
		document = append(document, jsonx.Member{Key: "audit", Value: options.Audit})
	}
	if options.UnreadValueFiles != nil {
		document = append(document, jsonx.Member{Key: "unreadValueFiles", Value: options.UnreadValueFiles})
	}
	if options.RemoteModules != nil {
		document = append(document, jsonx.Member{Key: "remoteModules", Value: options.RemoteModules})
	}
	if options.Impacts != nil {
		document = append(document, jsonx.Member{Key: "impacts", Value: options.Impacts})
	}
	if options.EnvironmentValues != nil {
		document = append(document, jsonx.Member{Key: "environmentValues", Value: options.EnvironmentValues})
	}
	if options.EvidenceText != nil {
		document = append(document, jsonx.Member{Key: "evidenceText", Value: options.EvidenceText.JSON()})
	}
	if options.Freshness != nil {
		document = append(document, jsonx.Member{Key: "freshness", Value: options.Freshness})
	}
	if options.ChatKey != "" {
		document = append(document, jsonx.Member{Key: "chat", Value: jsonx.Object{{Key: "key", Value: options.ChatKey}}})
	}
	return document
}
