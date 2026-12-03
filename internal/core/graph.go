package core

import (
	"sort"

	"github.com/toshipon/context-atlas/internal/jstext"
)

// ResolvedEvidence is an evidence record together with its source and its effective
// availability.
type ResolvedEvidence struct {
	Record *Evidence
	Source *Source
	// Inaccessible when the source is; otherwise the evidence's own value. Never stored.
	Availability string
}

// GraphIssue is one reason an index does not build into a graph.
type GraphIssue struct {
	// duplicate_id, unknown_type or dangling_reference.
	Code     string
	RecordID string
	Message  string
}

// Graph is a validated, internally consistent index. Every reference inside it resolves.
type Graph struct {
	registry              *TypeRegistry
	entities              map[string]*Entity
	entityOrder           []*Entity
	evidence              map[string]*ResolvedEvidence
	relationshipsByEntity map[string][]*Relationship
	claimsByEntity        map[string][]*Claim
}

// Entity returns the entity with the ID, or nil.
func (g *Graph) Entity(id string) *Entity { return g.entities[id] }

// Evidence returns the evidence with the ID, resolved, or nil.
func (g *Graph) Evidence(id string) *ResolvedEvidence { return g.evidence[id] }

// CoreTypeOf returns the core type that a type is or extends; empty when there is none.
func (g *Graph) CoreTypeOf(entityType string) string { return g.registry.CoreTypeOf(entityType) }

// RelationshipsOf returns the edges that start or end at the entity, ordered by ID.
func (g *Graph) RelationshipsOf(entityID string) []*Relationship {
	return g.relationshipsByEntity[entityID]
}

// ClaimsAbout returns the claims that name the entity as a subject, ordered by ID.
func (g *Graph) ClaimsAbout(entityID string) []*Claim { return g.claimsByEntity[entityID] }

// Contradicted is whether the sources contradict an entity or a part of it: a claim or a
// relationship of status conflict about it. Every drawing marks a box by it (the seventh and the
// eighth interviews).
func (g *Graph) Contradicted(entityID string) bool {
	records := []string{entityID}
	for _, edge := range g.RelationshipsOf(entityID) {
		if edge.Type == "part_of" && edge.To == entityID {
			records = append(records, edge.From)
		}
	}
	for _, record := range records {
		for _, claim := range g.ClaimsAbout(record) {
			if claim.Status == Conflict {
				return true
			}
		}
		for _, edge := range g.RelationshipsOf(record) {
			if edge.Status == Conflict {
				return true
			}
		}
	}
	return false
}

// Entities returns every entity, ordered by ID.
func (g *Graph) Entities() []*Entity { return g.entityOrder }

// EntitiesOfCoreType returns the entities whose type is, or extends, the given core type,
// ordered by ID.
func (g *Graph) EntitiesOfCoreType(coreType string) []*Entity {
	var out []*Entity
	for _, entity := range g.entityOrder {
		if g.registry.CoreTypeOf(entity.Type) == coreType {
			out = append(out, entity)
		}
	}
	return out
}

// collect orders records by ID and reports the IDs that appear more than once.
func collect[T any](kind string, records []T, idOf func(*T) string, issues *[]GraphIssue) (map[string]*T, []*T) {
	ordered := make([]*T, len(records))
	for i := range records {
		ordered[i] = &records[i]
	}
	// Code-unit order, so that results do not depend on the machine's locale.
	sort.SliceStable(ordered, func(i, j int) bool { return jstext.Less(idOf(ordered[i]), idOf(ordered[j])) })
	byID := make(map[string]*T, len(records))
	unique := ordered[:0:0]
	for _, record := range ordered {
		id := idOf(record)
		if _, seen := byID[id]; seen {
			*issues = append(*issues, GraphIssue{
				Code:     "duplicate_id",
				RecordID: id,
				Message:  kind + ` "` + id + `" appears more than once`,
			})
			continue
		}
		byID[id] = record
		unique = append(unique, record)
	}
	return byID, unique
}

// BuildGraph checks that every reference in an index resolves and that every type is
// registered. It returns the graph, or what is wrong with the index.
func BuildGraph(index *Index, registry *TypeRegistry) (*Graph, []GraphIssue) {
	var issues []GraphIssue
	dangling := func(recordID, field, target string) {
		issues = append(issues, GraphIssue{
			Code:     "dangling_reference",
			RecordID: recordID,
			Message:  `"` + recordID + `" refers to "` + target + `" in ` + field + `, which does not exist`,
		})
	}
	unknownType := func(recordID, typeName string) {
		issues = append(issues, GraphIssue{
			Code:     "unknown_type",
			RecordID: recordID,
			Message:  `"` + recordID + `" has type "` + typeName + `", which no registered domain defines`,
		})
	}

	sources, _ := collect("source", index.Sources, func(s *Source) string { return s.ID }, &issues)
	evidenceRecords, evidenceOrder := collect("evidence", index.Evidence, func(e *Evidence) string { return e.ID }, &issues)
	entities, entityOrder := collect("entity", index.Entities, func(e *Entity) string { return e.ID }, &issues)
	_, relationshipOrder := collect("relationship", index.Relationships, func(r *Relationship) string { return r.ID }, &issues)
	_, claimOrder := collect("claim", index.Claims, func(c *Claim) string { return c.ID }, &issues)

	checkEvidence := func(recordID string, evidenceIDs []string) {
		for _, evidenceID := range evidenceIDs {
			if _, ok := evidenceRecords[evidenceID]; !ok {
				dangling(recordID, "evidenceIds", evidenceID)
			}
		}
	}

	evidence := make(map[string]*ResolvedEvidence, len(evidenceOrder))
	for _, record := range evidenceOrder {
		source, ok := sources[record.Locator.SourceID]
		if !ok {
			dangling(record.ID, "locator.sourceId", record.Locator.SourceID)
			continue
		}
		availability := record.Availability
		if source.Availability == "inaccessible" {
			availability = "inaccessible"
		}
		evidence[record.ID] = &ResolvedEvidence{Record: record, Source: source, Availability: availability}
	}

	for _, entity := range entityOrder {
		if !registry.HasEntityType(entity.Type) {
			unknownType(entity.ID, entity.Type)
		}
		checkEvidence(entity.ID, entity.EvidenceIDs)
	}

	relationshipsByEntity := map[string][]*Relationship{}
	for _, edge := range relationshipOrder {
		if !registry.HasRelationshipType(edge.Type) {
			unknownType(edge.ID, edge.Type)
		}
		for _, end := range [2][2]string{{"from", edge.From}, {"to", edge.To}} {
			if _, ok := entities[end[1]]; ok {
				relationshipsByEntity[end[1]] = append(relationshipsByEntity[end[1]], edge)
			} else {
				dangling(edge.ID, end[0], end[1])
			}
		}
		checkEvidence(edge.ID, edge.EvidenceIDs)
	}

	claimsByEntity := map[string][]*Claim{}
	for _, claim := range claimOrder {
		for _, subjectID := range claim.SubjectIDs {
			if _, ok := entities[subjectID]; ok {
				claimsByEntity[subjectID] = append(claimsByEntity[subjectID], claim)
			} else {
				dangling(claim.ID, "subjectIds", subjectID)
			}
		}
		checkEvidence(claim.ID, claim.EvidenceIDs)
	}

	if len(issues) > 0 {
		return nil, issues
	}
	return &Graph{
		registry:              registry,
		entities:              entities,
		entityOrder:           entityOrder,
		evidence:              evidence,
		relationshipsByEntity: relationshipsByEntity,
		claimsByEntity:        claimsByEntity,
	}, nil
}
