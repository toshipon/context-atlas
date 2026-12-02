package components

import (
	"slices"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// LetsIn says whether a type of relationship is a rule that lets in what it names, in any
// vocabulary (`aws:allows`): its record goes from the rule to what it lets in (ADR 0119).
func LetsIn(kind string) bool { return short(kind) == "allows" }

// Attaches says whether a type of relationship attaches its start to its end (`aws:attached_to`).
func Attaches(kind string) bool { return short(kind) == "attached_to" }

func short(kind string) string { return kind[strings.LastIndexByte(kind, ':')+1:] }

// Fold is a rule a drawing of the whole says on a line rather than as a box (ADR 0125): what it
// lets in, what it is attached to, and the relationships of both.
type Fold struct {
	Rule              string
	LetsIn, Attached  []string
	Relationships     []*core.Relationship
	Protocols, Ports  []string
	Inferred          bool
	EvidenceOfTheRule []string
}

// FoldOf is the fold of a drawn resource, or nil: a resource that lets in something drawn, is
// attached to something else drawn, and is joined to nothing drawn by any other relationship.
// drawn is the resources the drawing draws.
func FoldOf(graph *core.Graph, rule string, drawn func(string) bool) *Fold {
	fold := &Fold{Rule: rule, Inferred: true}
	var others []*core.Relationship
	for _, edge := range graph.RelationshipsOf(rule) {
		other := edge.To
		if other == rule {
			other = edge.From
		}
		if other == rule || edge.Type == "part_of" || !drawn(other) {
			continue
		}
		switch {
		case edge.From == rule && LetsIn(edge.Type):
			fold.LetsIn = appendOnce(fold.LetsIn, other)
			fold.Relationships = append(fold.Relationships, edge)
			if edge.Status == core.ConfirmedFact || edge.Status == core.ConfirmedDecision {
				fold.Inferred = false
			}
		case edge.From == rule && Attaches(edge.Type):
			fold.Attached = appendOnce(fold.Attached, other)
			fold.Relationships = append(fold.Relationships, edge)
		default:
			others = append(others, edge)
		}
	}
	if len(fold.LetsIn) == 0 || len(fold.Attached) == 0 {
		return nil
	}
	// What joins the rule to what it is attached to (the instance depends on its group) is what
	// the note says; anything else keeps the rule a box.
	for _, edge := range others {
		other := edge.To
		if other == rule {
			other = edge.From
		}
		if !slices.Contains(fold.Attached, other) {
			return nil
		}
		fold.Relationships = append(fold.Relationships, edge)
	}
	for _, letIn := range fold.LetsIn {
		if slices.Contains(fold.Attached, letIn) {
			return nil
		}
	}
	sort.SliceStable(fold.Relationships, func(i, j int) bool { return jstext.Less(fold.Relationships[i].ID, fold.Relationships[j].ID) })
	fold.Protocols, fold.Ports = Through(graph, rule)
	if entity := graph.Entity(rule); entity != nil {
		fold.EvidenceOfTheRule = entity.EvidenceIDs
	}
	return fold
}

// Through is what a rule lets through, as its settings state it: the values of those whose
// names end in `protocol`, and of those whose names end in `port` or `port_range`, each once,
// in the order of the IDs of the settings: `tcp` and `5432` of `ingress.protocol is "tcp".`,
// `ingress.from_port is 5432.` and `ingress.to_port is 5432.` (ADR 0119, ADR 0125).
func Through(graph *core.Graph, rule string) (protocols, ports []string) {
	var settings []*core.Entity
	for _, edge := range graph.RelationshipsOf(rule) {
		if edge.Type != "part_of" || edge.To != rule {
			continue
		}
		if setting := graph.Entity(edge.From); setting != nil && setting.Type == "configuration" {
			settings = append(settings, setting)
		}
	}
	sort.SliceStable(settings, func(i, j int) bool { return jstext.Less(settings[i].ID, settings[j].ID) })
	for _, setting := range settings {
		last := strings.ToLower(setting.Name[strings.LastIndexAny(setting.Name, ".")+1:])
		isPort := strings.HasSuffix(last, "port") || strings.HasSuffix(last, "port_range")
		isProtocol := strings.HasSuffix(last, "protocol")
		if !isPort && !isProtocol {
			continue
		}
		for _, claim := range graph.ClaimsAbout(setting.ID) {
			value, ok := strings.CutPrefix(claim.Statement, setting.Name+" is ")
			if !ok || claim.Status != core.ConfirmedFact {
				continue
			}
			value = strings.Trim(strings.TrimSuffix(value, "."), `"`)
			if isPort {
				ports = appendOnce(ports, value)
			} else {
				protocols = appendOnce(protocols, value)
			}
		}
	}
	return protocols, ports
}

// LetThrough is what a rule lets through in words: `TCP 5432`; empty when its settings state
// neither.
func LetThrough(protocols, ports []string) string {
	upper := make([]string, len(protocols))
	for i, protocol := range protocols {
		upper[i] = strings.ToUpper(protocol)
	}
	return strings.TrimSpace(strings.Join(upper, "/") + " " + strings.Join(ports, ", "))
}

func appendOnce(list []string, values ...string) []string {
	for _, value := range values {
		if !slices.Contains(list, value) {
			list = append(list, value)
		}
	}
	return list
}
