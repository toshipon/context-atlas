package core

import (
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// Reason is records that say why a setting is as it is, of one entity and one status: a
// decision it was decided by, an issue that affects it, a comment next to the line that sets it
// (ADR 0024, 0060, 0171). Every surface that says whether a reason is recorded (a context, the
// tool of the server, inspect, the wiki and the explorer) says it of these, so that none says
// "none" where another names one.
type Reason struct {
	Entity, Status string
	Records        []string
}

// ReasonsJSON is reasons as a list of JSON objects: `entity`, `status`, `records`.
func ReasonsJSON(reasons []Reason) []any {
	out := make([]any, len(reasons))
	for i, reason := range reasons {
		out[i] = jsonx.Object{{Key: "entity", Value: reason.Entity}, {Key: "status", Value: reason.Status}, {Key: "records", Value: reason.Records}}
	}
	return out
}

// ReasonLookup is what the reasons are read from: the graph of an index, or the records of a
// context.
type ReasonLookup interface {
	Entity(id string) *Entity
	CoreTypeOf(entityType string) string
	RelationshipsOf(entityID string) []*Relationship
	ClaimsAbout(entityID string) []*Claim
}

var (
	reasonFrom  = map[string]bool{"decided_by": true, "justified_by": true, "satisfies": true, "constrained_by": true}
	reasonTo    = map[string]bool{"affects": true, "contradicts": true}
	reasonKinds = map[string]bool{"decision": true, "requirement": true, "issue": true, "risk": true, "constraint": true}
	// The edges a value comes through, from a setting to what gives it its value (ADR 0105).
	valueEdges = map[string]bool{"references": true, "depends_on": true}
)

// CommentOpening is what an extractor writes before the text of a comment next to a value
// (ADR 0024).
const CommentOpening = "A comment on "

// ReasonsOf are the records that say why the settings related are as they are: of those
// entities and of the configurations that refer to them, never worked out. A comment counts only
// on a setter, the line that sets a value; a comment on a declaration says what it is.
func ReasonsOf(lookup ReasonLookup, related, setters []string) []Reason {
	isRelated := map[string]bool{}
	var order []string
	relate := func(id string) {
		if !isRelated[id] {
			isRelated[id] = true
			order = append(order, id)
		}
	}
	isSetter := map[string]bool{}
	for _, id := range related {
		relate(id)
	}
	for _, id := range append([]string{}, order...) {
		for _, edge := range lookup.RelationshipsOf(id) {
			if edge.Type != "references" || edge.To != id {
				continue
			}
			if from := lookup.Entity(edge.From); from != nil && lookup.CoreTypeOf(from.Type) == "configuration" {
				relate(from.ID)
			}
		}
	}
	for _, id := range setters {
		isSetter[id] = true
		relate(id)
	}
	var groups []*Reason
	at := map[string]int{}
	seen := map[string]bool{}
	add := func(entity *Entity, id, status string) {
		if entity == nil || seen[id] {
			return
		}
		seen[id] = true
		key := entity.ID + "\n" + status
		n, known := at[key]
		if !known {
			n = len(groups)
			at[key] = n
			groups = append(groups, &Reason{Entity: entity.ID, Status: status})
		}
		groups[n].Records = append(groups[n].Records, id)
	}
	sorted := append([]string{}, order...)
	sort.SliceStable(sorted, func(i, j int) bool { return jstext.Less(sorted[i], sorted[j]) })
	for _, id := range sorted {
		for _, edge := range lookup.RelationshipsOf(id) {
			if edge.From == id && reasonFrom[edge.Type] && !isRelated[edge.To] {
				add(lookup.Entity(edge.To), edge.ID, edge.Status)
			} else if edge.To == id && !isRelated[edge.From] {
				from := lookup.Entity(edge.From)
				kind := ""
				if from != nil {
					kind = lookup.CoreTypeOf(from.Type)
				}
				if reasonTo[edge.Type] || (edge.Type == "references" && reasonKinds[kind]) {
					add(from, edge.ID, edge.Status)
				}
			}
		}
		for _, claim := range lookup.ClaimsAbout(id) {
			other := ""
			for _, subject := range claim.SubjectIDs {
				if !isRelated[subject] {
					other = subject
					break
				}
			}
			if other != "" {
				add(lookup.Entity(other), claim.ID, claim.Status)
			} else if isSetter[id] && strings.HasPrefix(claim.Statement, CommentOpening) {
				add(lookup.Entity(id), claim.ID, claim.Status)
			}
		}
	}
	out := make([]Reason, len(groups))
	for i, group := range groups {
		out[i] = *group
	}
	return out
}

// ReasonsOfSetting are the reasons of one setting (ADR 0171): of it and of the settings its value
// comes through, with the lines that set a value as the setters (SettingChain).
func ReasonsOfSetting(lookup ReasonLookup, id string) []Reason {
	related, setters := SettingChain(lookup, id)
	if related == nil && setters == nil {
		return nil
	}
	return ReasonsOf(lookup, related, setters)
}

// SettingChain is a setting and the settings its value comes through (`references`,
// `depends_on`, between configurations), apart from the setters: the ends of that chain that a
// configuration depends on, the lines that set a value. Both are nil when there is no such
// entity.
func SettingChain(lookup ReasonLookup, id string) (related, setters []string) {
	if lookup.Entity(id) == nil {
		return nil, nil
	}
	isConfiguration := func(entity *Entity) bool {
		return entity != nil && lookup.CoreTypeOf(entity.Type) == "configuration"
	}
	chain := []string{id}
	inChain := map[string]bool{id: true}
	isSetter := map[string]bool{}
	for at := 0; at < len(chain); at++ {
		onward, setBy := false, false
		for _, edge := range lookup.RelationshipsOf(chain[at]) {
			if !valueEdges[edge.Type] {
				continue
			}
			if edge.From == chain[at] && isConfiguration(lookup.Entity(edge.To)) {
				onward = true
				if !inChain[edge.To] {
					inChain[edge.To] = true
					chain = append(chain, edge.To)
				}
			}
			if edge.To == chain[at] && edge.Type == "depends_on" && isConfiguration(lookup.Entity(edge.From)) {
				setBy = true
			}
		}
		if !onward && setBy && isConfiguration(lookup.Entity(chain[at])) {
			isSetter[chain[at]] = true
			setters = append(setters, chain[at])
		}
	}
	related = []string{}
	for _, member := range chain {
		if !isSetter[member] {
			related = append(related, member)
		}
	}
	return related, setters
}
