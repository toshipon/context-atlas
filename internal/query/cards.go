package query

import (
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// Cards are the five counts a reader who comes back picks up from (ADR 0077), as the command line
// says them of a project (ADR 0083). The explorer counts the same from its data document. What is
// open is counted as the page of what is open lists it, an item each (ADR 0112): a disagreement
// or a proposal that a claim says and a relationship draws is one.
type Cards struct {
	// Decision entities that are confirmed decisions, and those of them that bear on a
	// disagreement or a proposal.
	Decisions int
	Bearing   int
	Proposals int
	Conflicts int
	// Every unknown, and those a document could answer.
	Unknowns int
	Fillable int
	// The records whose time is the time of the last run: those it made or changed; of them,
	// those it made; and the records of the index before it that it dropped.
	Changed int
	Added   int
	Removed int
	// Whether the last run was the first, and the records of the index by kind.
	First                           bool
	Entities, Relationships, Claims int
	// When the last run was, and whether it was full or an update; empty when not known.
	IndexedAt string
	Mode      string
}

// CardsOf counts the cards of an index by the items of its audit.
func CardsOf(index *core.Index, graph *core.Graph, rules AuditRules, last *LastRun) Cards {
	var cards Cards
	for _, entity := range graph.EntitiesOfCoreType("decision") {
		if entity.Status == core.ConfirmedDecision {
			cards.Decisions++
		}
	}
	if last != nil {
		cards.IndexedAt, cards.Mode = last.At, last.Mode
	}
	items, _ := Audit(index, graph, rules, last).Get("items")
	bearing := map[string]bool{}
	for _, value := range items.([]any) {
		item := value.(jsonx.Object)
		kind, _ := item.Get("kind")
		switch kind {
		case core.Proposal, core.Conflict:
			if kind == core.Proposal {
				cards.Proposals++
			} else {
				cards.Conflicts++
			}
			decisions, _ := item.Get("decisions")
			for _, id := range decisions.([]any) {
				bearing[id.(string)] = true
			}
		case core.Unknown:
			cards.Unknowns++
			if could, _ := item.Get("fillable"); could == true {
				cards.Fillable++
			}
		}
	}
	cards.Bearing = len(bearing)
	cards.Entities, cards.Relationships, cards.Claims = len(index.Entities), len(index.Relationships), len(index.Claims)
	if last != nil {
		cards.First, cards.Removed = last.First, last.Removed
		count := func(assertion *core.Assertion) {
			if assertion.UpdatedAt == last.At {
				cards.Changed++
				if assertion.CreatedAt == last.At {
					cards.Added++
				}
			}
		}
		for i := range index.Entities {
			count(&index.Entities[i].Assertion)
		}
		for i := range index.Relationships {
			count(&index.Relationships[i].Assertion)
		}
		for i := range index.Claims {
			count(&index.Claims[i].Assertion)
		}
	}
	return cards
}

// JSON is the cards as the command line and the data document of a served page say them.
func (c Cards) JSON() jsonx.Object {
	out := jsonx.Object{
		{Key: "decisions", Value: c.Decisions}, {Key: "bearing", Value: c.Bearing}, {Key: "proposals", Value: c.Proposals}, {Key: "conflicts", Value: c.Conflicts},
		{Key: "unknowns", Value: c.Unknowns}, {Key: "fillable", Value: c.Fillable}, {Key: "changed", Value: c.Changed},
	}
	if c.IndexedAt != "" {
		out = append(out, jsonx.Member{Key: "indexedAt", Value: c.IndexedAt}, jsonx.Member{Key: "mode", Value: c.Mode},
			jsonx.Member{Key: "first", Value: c.First}, jsonx.Member{Key: "added", Value: c.Added}, jsonx.Member{Key: "removed", Value: c.Removed})
	}
	out = append(out, jsonx.Member{Key: "records", Value: jsonx.Object{
		{Key: "entities", Value: c.Entities}, {Key: "relationships", Value: c.Relationships}, {Key: "claims", Value: c.Claims},
	}})
	return out
}
