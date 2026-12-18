package query

import (
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// FoldedRule travels with a context that folded settled records (ADR 0190).
const FoldedRule = "A summary in folded stands for settled records (replaced decisions, closed work) that no current decision and no open work reaches: they are left out of entities, claims, relationships and evidence. Do not take them for the rule now. Inspect an ID of covers to see one."

// maxListedSettled is how many settled records a summary names; the rest are counted.
const maxListedSettled = 20

// FoldedSettled is one summary of a context folded: a group of settled records no live one
// reaches, of which the context held two or more. It lies beside the records of the context,
// not among them: no edge of the index is rewritten, and no walk reads it.
type FoldedSettled struct {
	// summary:<the first 16 digits of the signature>: the same summary while its group is the
	// same, a new one when a member changed.
	ID, Signature string
	// How many records the group holds in the index.
	Size int
	// The records of the context it stands for, sorted: what it signs and names.
	Covers []string
	// How many records of each type it stands for in the context, by type.
	Kinds []TypeCount
	// The settled records it stands for, and those whose parts it stands for, the newest first,
	// at most maxListedSettled.
	Settled []SettledEntry
	// How many of them are not listed.
	MoreSettled int
	// The first and the last day a settled record it names was decided. Empty when none
	// says.
	From, To string
	// What the context left out with the records: claims, relationships (those to a record kept
	// too) and evidence.
	Claims, Relationships, Evidence int
}

// TypeCount is how many records of a type.
type TypeCount struct {
	Type  string
	Count int
}

// SettledEntry is a settled record as a summary names it.
type SettledEntry struct {
	ID, Type, Name string
	// Of a decision: the day it was recorded. Empty when none is.
	Date string
	// Of an issue or a change: the state its tracker records.
	State string
	// Of a decision: those that replaced it, and the rule now at the end of the chain.
	SupersededBy []string
	Current      string
}

// foldView is the index as the fold sees it.
type foldView struct {
	records []FoldRecord
	edges   []FoldEdge
	byID    map[string]FoldRecord
}

// stateOf is the state the tracker records of an item, or "".
func stateOf(graph *core.Graph, id string) string {
	return claimText(graph, id, "/state", "Recorded state: ")
}

// foldKindOf is the core type of an entity, or its own type for a change of a tracker, which has no
// core type.
func foldKindOf(graph *core.Graph, entity *core.Entity) string {
	if entity.Type == "tracker:change" {
		return entity.Type
	}
	return graph.CoreTypeOf(entity.Type)
}

// viewOf judges every record of the index: live, settled, a part of a settled record, or
// neither.
func viewOf(index *core.Index, graph *core.Graph) foldView {
	view := foldView{byID: map[string]FoldRecord{}}
	settledIn := map[string]string{}
	entities := graph.Entities()
	standings := make([]Standing, len(entities))
	documents := make(map[string]string, len(entities))
	for i, entity := range entities {
		documents[entity.ID] = documentOf(graph, entity)
		superseded := false
		for _, edge := range graph.RelationshipsOf(entity.ID) {
			superseded = superseded || (edge.Type == "supersedes" && edge.To == entity.ID)
		}
		kind := foldKindOf(graph, entity)
		state := ""
		if kind != "decision" {
			state = stateOf(graph, entity.ID)
		}
		standings[i] = StandingOf(kind, superseded, state)
		if document := documents[entity.ID]; standings[i] == Settled && document != "" {
			if owner, taken := settledIn[document]; !taken || entity.ID < owner {
				settledIn[document] = entity.ID
			}
		}
	}
	// What holds a record of another document (a directory, whose evidence may lie in one file
	// of it) is not a part of a document.
	holders := map[string]bool{}
	for i := range index.Relationships {
		edge := &index.Relationships[i]
		if edge.Type == "part_of" && documents[edge.From] != documents[edge.To] {
			holders[edge.To] = true
		}
	}
	for i, entity := range entities {
		record := FoldRecord{ID: entity.ID, Standing: standings[i]}
		if owner, ok := settledIn[documents[entity.ID]]; ok && record.Standing == Neither && !holders[entity.ID] {
			record = FoldRecord{ID: entity.ID, Standing: PartOfSettled, Of: owner}
		}
		view.records = append(view.records, record)
		view.byID[entity.ID] = record
	}
	for i := range index.Relationships {
		edge := &index.Relationships[i]
		view.edges = append(view.edges, FoldEdge{From: edge.From, To: edge.To, Type: edge.Type})
	}
	return view
}

// FoldSettled folds the settled records of a context that no live record reaches into
// summaries, a group of which the context holds two or more: they leave its entities, the
// claims about them alone, the relationships that touch them, the evidence nothing kept cites
// and the gaps of what left (ADR 0190). The walk is not done again: what the budget spent on
// them is not given to others.
func FoldSettled(index *core.Index, graph *core.Graph, found *GroundedContext) {
	found.Folded = []FoldedSettled{}
	view := viewOf(index, graph)
	unused := UnusedSettled(view.records, view.edges)
	if len(unused) == 0 {
		return
	}
	inContext := map[string]bool{}
	for _, entity := range found.Entities {
		inContext[entity.ID] = true
	}
	folded := map[string]bool{}
	for _, group := range FoldGroups(view.records, unused, view.edges) {
		var covers []string
		for _, id := range group {
			if inContext[id] {
				covers = append(covers, id)
			}
		}
		if len(covers) < 2 {
			continue
		}
		for _, id := range covers {
			folded[id] = true
		}
		found.Folded = append(found.Folded, summaryOf(graph, view, group, covers))
	}
	if len(folded) == 0 {
		return
	}
	leaveOutFolded(found, folded)
}

// summaryOf writes the summary of a group from what the index says of it: no model, and no text
// of a source beyond the names of the records.
func summaryOf(graph *core.Graph, view foldView, group, covers []string) FoldedSettled {
	members := make([]SignedMember, 0, len(covers))
	var settled []SettledEntry
	named := map[string]bool{}
	name := func(id string) {
		entity := graph.Entity(id)
		if named[id] || entity == nil {
			return
		}
		named[id] = true
		entry := SettledEntry{ID: id, Type: entity.Type, Name: entity.Name}
		if foldKindOf(graph, entity) == "decision" {
			decision := DecisionOf(graph, entity)
			entry.Date, entry.SupersededBy, entry.Current = decision.Date, decision.SupersededBy, decision.Current
		} else {
			entry.State = stateOf(graph, id)
		}
		settled = append(settled, entry)
	}
	for _, id := range covers {
		entity := graph.Entity(id)
		if entity == nil {
			continue
		}
		var hashes []string
		for _, evidenceID := range entity.EvidenceIDs {
			if resolved := graph.Evidence(evidenceID); resolved != nil && resolved.Record.ContentHash != "" {
				hashes = append(hashes, resolved.Record.ContentHash)
			}
		}
		members = append(members, SignedMember{ID: id, Type: entity.Type, Name: entity.Name, Status: entity.Status, Hashes: hashes})
		// A settled record is named; a part, by the record it is a part of.
		if record := view.byID[id]; record.Standing == Settled {
			name(id)
		} else if record.Standing == PartOfSettled {
			name(record.Of)
		}
	}
	sort.SliceStable(settled, func(i, j int) bool {
		if settled[i].Date != settled[j].Date {
			return settled[i].Date > settled[j].Date
		}
		return settled[i].ID < settled[j].ID
	})
	summary := FoldedSettled{Signature: FoldSignature(members), Size: len(group), Covers: covers}
	summary.ID = "summary:" + strings.TrimPrefix(summary.Signature, "sha256:")[:16]
	for _, entry := range settled {
		if entry.Date == "" {
			continue
		}
		if summary.From == "" || entry.Date < summary.From {
			summary.From = entry.Date
		}
		if entry.Date > summary.To {
			summary.To = entry.Date
		}
	}
	if len(settled) > maxListedSettled {
		summary.MoreSettled = len(settled) - maxListedSettled
		settled = settled[:maxListedSettled]
	}
	summary.Settled = settled
	kinds := map[string]int{}
	for _, id := range covers {
		if entity := graph.Entity(id); entity != nil {
			kinds[entity.Type]++
		}
	}
	for kind, count := range kinds {
		summary.Kinds = append(summary.Kinds, TypeCount{Type: kind, Count: count})
	}
	sort.Slice(summary.Kinds, func(i, j int) bool { return summary.Kinds[i].Type < summary.Kinds[j].Type })
	return summary
}

// leaveOutFolded takes the folded records out of a context, and what went with them, and counts
// what each summary stands for.
func leaveOutFolded(found *GroundedContext, folded map[string]bool) {
	summaryOf := map[string]int{}
	for i, summary := range found.Folded {
		for _, id := range summary.Covers {
			summaryOf[id] = i
		}
	}
	left := map[string]bool{}
	var entities []*core.Entity
	for _, entity := range found.Entities {
		if !folded[entity.ID] {
			entities = append(entities, entity)
		}
	}
	var claims []*core.Claim
	for _, claim := range found.Claims {
		kept := len(claim.SubjectIDs) == 0
		for _, subject := range claim.SubjectIDs {
			kept = kept || !folded[subject]
		}
		if kept {
			claims = append(claims, claim)
			continue
		}
		left[claim.ID] = true
		found.Folded[summaryOf[claim.SubjectIDs[0]]].Claims++
	}
	var relationships []*core.Relationship
	for _, edge := range found.Relationships {
		if !folded[edge.From] && !folded[edge.To] {
			relationships = append(relationships, edge)
			continue
		}
		left[edge.ID] = true
		end := edge.From
		if !folded[end] {
			end = edge.To
		}
		found.Folded[summaryOf[end]].Relationships++
	}
	cited := map[string]bool{}
	for _, entity := range entities {
		for _, id := range entity.EvidenceIDs {
			cited[id] = true
		}
	}
	for _, claim := range claims {
		for _, id := range claim.EvidenceIDs {
			cited[id] = true
		}
	}
	for _, edge := range relationships {
		for _, id := range edge.EvidenceIDs {
			cited[id] = true
		}
	}
	// Evidence is counted against the first summary whose records cite it.
	citedBy := map[string]int{}
	for _, entity := range found.Entities {
		if folded[entity.ID] {
			for _, id := range entity.EvidenceIDs {
				if _, seen := citedBy[id]; !seen {
					citedBy[id] = summaryOf[entity.ID]
				}
			}
		}
	}
	var evidence []EvidenceReference
	for _, item := range found.Evidence {
		if cited[item.ID] {
			evidence = append(evidence, item)
			continue
		}
		left[item.ID] = true
		found.Folded[citedBy[item.ID]].Evidence++
	}
	var gaps []core.Gap
	for _, gap := range found.Gaps {
		if !folded[gap.RecordID] && !left[gap.RecordID] {
			gaps = append(gaps, gap)
		}
	}
	found.Entities, found.Claims, found.Relationships = nonNil(entities), nonNil(claims), nonNil(relationships)
	found.Evidence, found.Gaps = nonNil(evidence), nonNil(gaps)
	// A replaced decision that was folded is named by its summary.
	var replaced []DecisionEntry
	for _, entry := range found.Replaced {
		if !folded[entry.Entity.ID] {
			replaced = append(replaced, entry)
		}
	}
	found.Replaced = nonNil(replaced)
	rules := []string{}
	for _, rule := range found.AnsweringRules {
		if rule != ReplacedRule || len(found.Replaced) > 0 {
			rules = append(rules, rule)
		}
	}
	found.AnsweringRules = append(rules, FoldedRule)
}

func nonNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

// JSON returns the summary as a JSON object.
func (f FoldedSettled) JSON() any {
	text := func(value string) any {
		if value == "" {
			return nil
		}
		return value
	}
	list := func(values []string) []any {
		out := []any{}
		for _, value := range values {
			out = append(out, value)
		}
		return out
	}
	kinds := jsonx.Object{}
	for _, kind := range f.Kinds {
		kinds = append(kinds, jsonx.Member{Key: kind.Type, Value: kind.Count})
	}
	settled := []any{}
	for _, entry := range f.Settled {
		object := jsonx.Object{{Key: "id", Value: entry.ID}, {Key: "type", Value: entry.Type}, {Key: "name", Value: entry.Name}}
		if entry.Type == "decision" || len(entry.SupersededBy) > 0 {
			object = append(object,
				jsonx.Member{Key: "date", Value: text(entry.Date)},
				jsonx.Member{Key: "supersededBy", Value: list(entry.SupersededBy)},
				jsonx.Member{Key: "current", Value: text(entry.Current)})
		} else {
			object = append(object, jsonx.Member{Key: "state", Value: text(entry.State)})
		}
		settled = append(settled, object)
	}
	return jsonx.Object{
		{Key: "id", Value: f.ID},
		{Key: "signature", Value: f.Signature},
		{Key: "size", Value: f.Size},
		{Key: "covers", Value: list(f.Covers)},
		{Key: "kinds", Value: kinds},
		{Key: "settled", Value: settled},
		{Key: "moreSettled", Value: f.MoreSettled},
		{Key: "period", Value: jsonx.Object{{Key: "from", Value: text(f.From)}, {Key: "to", Value: text(f.To)}}},
		{Key: "leftOut", Value: jsonx.Object{{Key: "claims", Value: f.Claims}, {Key: "relationships", Value: f.Relationships}, {Key: "evidence", Value: f.Evidence}}},
	}
}
