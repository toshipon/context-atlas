package query

import (
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// EvidenceReference is evidence as output shows it: where the original is and whether it can
// still be read. Never the text itself (ADR 0007, X2), and not the hash, which a reader has no
// use for.
type EvidenceReference struct {
	ID       string
	Locator  core.Locator
	Revision string
	// Empty when there is none.
	Summary string
	// Inaccessible when the source is; otherwise the evidence's own state.
	Availability string
	// A secret was detected in the lines, so the index holds no hash of them: whether they changed
	// since they were indexed cannot be told by one (ADR 0189).
	Unverifiable bool
}

// ReferenceOf returns the reference to a piece of evidence.
func ReferenceOf(resolved *core.ResolvedEvidence) EvidenceReference {
	return EvidenceReference{
		ID:           resolved.Record.ID,
		Locator:      resolved.Record.Locator,
		Revision:     resolved.Record.Revision,
		Summary:      resolved.Record.Summary,
		Availability: resolved.Availability,
		Unverifiable: resolved.Record.ContentHash == "",
	}
}

// JSON returns the reference as a JSON object.
func (r EvidenceReference) JSON() any {
	out := jsonx.Object{
		{Key: "id", Value: r.ID},
		{Key: "locator", Value: r.Locator.JSON()},
		{Key: "revision", Value: r.Revision},
	}
	if r.Summary != "" {
		out = append(out, jsonx.Member{Key: "summary", Value: r.Summary})
	}
	out = append(out, jsonx.Member{Key: "availability", Value: r.Availability})
	if r.Unverifiable {
		out = append(out, jsonx.Member{Key: "unverifiable", Value: true})
	}
	return out
}

func references(evidence []*core.ResolvedEvidence) []EvidenceReference {
	out := make([]EvidenceReference, len(evidence))
	for i, resolved := range evidence {
		out[i] = ReferenceOf(resolved)
	}
	return out
}

// RecordProvenance is the provenance of a record, as output shows it.
type RecordProvenance struct {
	Status        string
	AssertedBy    core.Asserter
	EvidenceState string
	Evidence      []EvidenceReference
}

// Connection is one edge of the inspected entity, with the entity at its other end.
type Connection struct {
	ID     string
	Type   string
	Status string
	// The entity at the other end.
	EntityID   string
	EntityType string
	EntityName string
}

// InspectedClaim is a claim about the inspected entity, and whether its evidence suffices.
type InspectedClaim struct {
	Claim         *core.Claim
	EvidenceState string
}

// Inspection is everything the index says about one entity, and on what basis.
type Inspection struct {
	Entity     *core.Entity
	Provenance RecordProvenance
	Claims     []InspectedClaim
	// Edges that start at the entity.
	Outgoing []Connection
	// Edges that end at the entity.
	Incoming []Connection
	// True when a list was cut at the number listed.
	Truncated bool
}

const (
	defaultListed = 50
	maxListed     = 200
)

// InspectEntity returns everything the index says about one entity. maxListed bounds each
// list; zero means 50.
func InspectEntity(graph *core.Graph, entityID string, listed int) (*Inspection, *core.Failure) {
	entity := graph.Entity(entityID)
	if entity == nil {
		return nil, &core.Failure{Code: "unknown_entity", Message: `No entity "` + entityID + `" in the index`}
	}
	if listed == 0 {
		listed = defaultListed
	}
	listed = min(max(listed, 1), maxListed)
	provenance := core.ProvenanceOf(graph, &entity.Assertion)
	claims := graph.ClaimsAbout(entityID)
	edges := graph.RelationshipsOf(entityID)

	connect := func(outgoing bool) []Connection {
		out := []Connection{}
		for _, edge := range edges {
			near, far := edge.To, edge.From
			if outgoing {
				near, far = edge.From, edge.To
			}
			if near != entityID {
				continue
			}
			other := graph.Entity(far)
			if other == nil {
				continue
			}
			out = append(out, Connection{ID: edge.ID, Type: edge.Type, Status: edge.Status, EntityID: other.ID, EntityType: other.Type, EntityName: other.Name})
		}
		return out
	}
	outgoing, incoming := connect(true), connect(false)

	inspection := &Inspection{
		Entity: entity,
		Provenance: RecordProvenance{
			Status:        provenance.Status,
			AssertedBy:    provenance.AssertedBy,
			EvidenceState: provenance.EvidenceState,
			Evidence:      references(provenance.Evidence),
		},
		Claims:    []InspectedClaim{},
		Outgoing:  outgoing[:min(len(outgoing), listed)],
		Incoming:  incoming[:min(len(incoming), listed)],
		Truncated: len(claims) > listed || len(outgoing) > listed || len(incoming) > listed,
	}
	for _, claim := range claims[:min(len(claims), listed)] {
		inspection.Claims = append(inspection.Claims, InspectedClaim{Claim: claim, EvidenceState: core.ProvenanceOf(graph, &claim.Assertion).EvidenceState})
	}
	return inspection, nil
}

// JSON returns the provenance as a JSON object.
func (p RecordProvenance) JSON() any {
	evidence := make([]any, len(p.Evidence))
	for i, reference := range p.Evidence {
		evidence[i] = reference.JSON()
	}
	return jsonx.Object{
		{Key: "status", Value: p.Status},
		{Key: "assertedBy", Value: p.AssertedBy.JSON()},
		{Key: "evidenceState", Value: p.EvidenceState},
		{Key: "evidence", Value: evidence},
	}
}

// JSON returns the connection as a JSON object.
func (c Connection) JSON() any {
	return jsonx.Object{
		{Key: "id", Value: c.ID},
		{Key: "type", Value: c.Type},
		{Key: "status", Value: c.Status},
		{Key: "entity", Value: jsonx.Object{
			{Key: "id", Value: c.EntityID}, {Key: "type", Value: c.EntityType}, {Key: "name", Value: c.EntityName},
		}},
	}
}

// JSON returns the claim, with its evidence state, as a JSON object.
func (c InspectedClaim) JSON() any {
	return append(c.Claim.JSON().(jsonx.Object), jsonx.Member{Key: "evidenceState", Value: c.EvidenceState})
}

// JSON returns the inspection as a JSON object.
func (i *Inspection) JSON() any {
	claims := make([]any, len(i.Claims))
	for at, claim := range i.Claims {
		claims[at] = claim
	}
	connections := func(list []Connection) []any {
		out := make([]any, len(list))
		for at, connection := range list {
			out[at] = connection
		}
		return out
	}
	return jsonx.Object{
		{Key: "entity", Value: i.Entity},
		{Key: "provenance", Value: i.Provenance},
		{Key: "claims", Value: claims},
		{Key: "outgoing", Value: connections(i.Outgoing)},
		{Key: "incoming", Value: connections(i.Incoming)},
		{Key: "truncated", Value: i.Truncated},
	}
}
