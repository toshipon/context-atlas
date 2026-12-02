package query

import "github.com/toshipon/context-atlas/internal/core"

// ConfirmedOnly is the part of an index that is confirmed (ADR 0077): the entities, the
// relationships and the claims whose status is confirmed_fact or confirmed_decision, the
// relationships only between two such entities and the claims only about them, the evidence they
// cite and the sources of that evidence.
func ConfirmedOnly(index *core.Index) *core.Index {
	confirmed := func(status string) bool {
		return status == core.ConfirmedFact || status == core.ConfirmedDecision
	}
	out := &core.Index{}
	kept := map[string]bool{}
	cited := map[string]bool{}
	cite := func(ids []string) {
		for _, id := range ids {
			cited[id] = true
		}
	}
	for _, entity := range index.Entities {
		if confirmed(entity.Status) {
			out.Entities = append(out.Entities, entity)
			kept[entity.ID] = true
			cite(entity.EvidenceIDs)
		}
	}
	for _, relationship := range index.Relationships {
		if confirmed(relationship.Status) && kept[relationship.From] && kept[relationship.To] {
			out.Relationships = append(out.Relationships, relationship)
			cite(relationship.EvidenceIDs)
		}
	}
	for _, claim := range index.Claims {
		about := confirmed(claim.Status)
		for _, subject := range claim.SubjectIDs {
			about = about && kept[subject]
		}
		if about {
			out.Claims = append(out.Claims, claim)
			cite(claim.EvidenceIDs)
		}
	}
	sources := map[string]bool{}
	for _, evidence := range index.Evidence {
		if cited[evidence.ID] {
			out.Evidence = append(out.Evidence, evidence)
			sources[evidence.Locator.SourceID] = true
		}
	}
	for _, source := range index.Sources {
		if sources[source.ID] {
			out.Sources = append(out.Sources, source)
		}
	}
	if out.Sources == nil {
		out.Sources = []core.Source{}
	}
	return out
}
