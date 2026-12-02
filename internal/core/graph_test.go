package core

import (
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

var lab = &DomainDefinition{
	ID:          "lab",
	Version:     "1",
	Description: "A made-up laboratory domain",
	EntityTypes: []EntityTypeDefinition{
		{Name: "lab:sample", Extends: "resource", Description: "A physical sample"},
		{Name: "lab:protocol", Description: "A written procedure"},
	},
	RelationshipTypes: []RelationshipTypeDefinition{{Name: "lab:measured_by", Description: "Sample measured by an instrument"}},
}

func mustBuild(t *testing.T, index Index) *Graph {
	t.Helper()
	graph, issues := BuildGraph(&index, mustRegistry(lab))
	if issues != nil {
		t.Fatalf("does not build: %v", issues)
	}
	return graph
}

func issuesOf(index Index) []string {
	_, issues := BuildGraph(&index, mustRegistry(lab))
	out := []string{}
	for _, issue := range issues {
		out = append(out, issue.Code+" "+issue.RecordID)
	}
	return out
}

func edit[T any](record T, change func(*T)) T {
	change(&record)
	return record
}

func idsOf[T any](records []*T, idOf func(*T) string) []string {
	out := []string{}
	for _, record := range records {
		out = append(out, idOf(record))
	}
	return out
}

func entityIDs(records []*Entity) []string {
	return idsOf(records, func(e *Entity) string { return e.ID })
}

func edgeIDs(records []*Relationship) []string {
	return idsOf(records, func(r *Relationship) string { return r.ID })
}

func claimIDs(records []*Claim) []string {
	return idsOf(records, func(c *Claim) string { return c.ID })
}

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %v\nwant %v", name, got, want)
	}
}

func TestBuildGraphIntegrity(t *testing.T) {
	if _, issues := BuildGraph(&Index{}, mustRegistry(lab)); issues != nil {
		t.Error("an empty index does not build")
	}
	same(t, "duplicate IDs in every collection", issuesOf(Index{
		Sources:       []Source{testSource("src:repo"), testSource("src:repo")},
		Evidence:      []Evidence{testEvidence("ev:1"), testEvidence("ev:1")},
		Entities:      []Entity{testEntity("a"), testEntity("a"), testEntity("b")},
		Relationships: []Relationship{testRelationship("a", "b"), testRelationship("a", "b")},
		Claims:        []Claim{testClaim("c", "a"), testClaim("c", "a")},
	}), []string{"duplicate_id src:repo", "duplicate_id ev:1", "duplicate_id a", "duplicate_id rel:a--b", "duplicate_id c"})

	same(t, "types that no registered domain defines", issuesOf(Index{
		Entities: []Entity{
			edit(testEntity("a"), func(e *Entity) { e.Type = "other:thing" }),
			edit(testEntity("b"), func(e *Entity) { e.Type = "lab:sample" }),
		},
		Relationships: []Relationship{edit(testRelationship("a", "b"), func(r *Relationship) { r.Type = "other:link" })},
	}), []string{"unknown_type a", "unknown_type rel:a--b"})

	same(t, "every dangling reference", issuesOf(Index{
		Evidence:      []Evidence{testEvidence("ev:1")}, // its source is missing
		Entities:      []Entity{edit(testEntity("a"), func(e *Entity) { e.EvidenceIDs = []string{"ev:missing"} })},
		Relationships: []Relationship{testRelationship("a", "ghost")},
		Claims:        []Claim{edit(testClaim("c", "ghost"), func(c *Claim) { c.EvidenceIDs = []string{"ev:missing"} })},
	}), []string{"dangling_reference ev:1", "dangling_reference a", "dangling_reference rel:a--ghost", "dangling_reference c", "dangling_reference c"})
}

func wikiSource() Source {
	return edit(testSource("src:wiki"), func(s *Source) { s.Availability = "inaccessible" })
}

func wikiEvidence() Evidence {
	return edit(testEvidence("ev:wiki"), func(e *Evidence) { e.Locator = Locator{SourceID: "src:wiki", Path: "page"} })
}

func staleEvidence() Evidence {
	return edit(testEvidence("ev:stale"), func(e *Evidence) { e.Availability = "stale" })
}

func TestGraphLookups(t *testing.T) {
	graph := mustBuild(t, Index{
		Sources:  []Source{testSource("src:repo"), wikiSource()},
		Evidence: []Evidence{testEvidence("ev:ok"), staleEvidence(), wikiEvidence()},
		Entities: []Entity{
			testEntity("b"),
			testEntity("a"),
			edit(testEntity("s"), func(e *Entity) { e.Type = "lab:sample" }),
			edit(testEntity("r"), func(e *Entity) { e.Type = "resource" }),
		},
		Relationships: []Relationship{testRelationship("b", "a"), testRelationship("a", "s"), testRelationship("s", "r")},
		Claims:        []Claim{testClaim("c2", "a", "b"), testClaim("c1", "a")},
	})
	if graph.Entity("a").ID != "a" || graph.Entity("missing") != nil || graph.Evidence("ev:ok").Source.ID != "src:repo" {
		t.Error("does not find records by ID")
	}
	same(t, "edges touching an entity, in ID order", edgeIDs(graph.RelationshipsOf("a")), []string{"rel:a--s", "rel:b--a"})
	same(t, "edges of a missing entity", edgeIDs(graph.RelationshipsOf("missing")), []string{})
	same(t, "claims about a", claimIDs(graph.ClaimsAbout("a")), []string{"c1", "c2"})
	same(t, "claims about b", claimIDs(graph.ClaimsAbout("b")), []string{"c2"})
	same(t, "entities by core type, with domain subtypes", entityIDs(graph.EntitiesOfCoreType("resource")), []string{"r", "s"})
	for id, want := range map[string]string{"ev:ok": "available", "ev:stale": "stale", "ev:wiki": "inaccessible"} {
		if got := graph.Evidence(id).Availability; got != want {
			t.Errorf("availability of %s = %s, want %s", id, got, want)
		}
	}
}

func TestProvenanceOf(t *testing.T) {
	graph := mustBuild(t, Index{
		Sources:  []Source{testSource("src:repo"), wikiSource()},
		Evidence: []Evidence{testEvidence("ev:ok"), testEvidence("ev:ok2"), staleEvidence(), wikiEvidence()},
		Entities: []Entity{testEntity("a")},
	})
	stateOf := func(status string, evidenceIDs ...string) string {
		claim := testClaim("c", "a")
		claim.Status, claim.EvidenceIDs = status, evidenceIDs
		return ProvenanceOf(graph, &claim.Assertion).EvidenceState
	}
	claim := testClaim("c", "a")
	claim.Status, claim.EvidenceIDs = ConfirmedFact, []string{"ev:ok", "ev:wiki"}
	provenance := ProvenanceOf(graph, &claim.Assertion)
	var resolved []string
	for _, item := range provenance.Evidence {
		resolved = append(resolved, item.Record.ID+" "+item.Source.ID+" "+item.Availability)
	}
	same(t, "resolved evidence", resolved, []string{"ev:ok src:repo available", "ev:wiki src:wiki inaccessible"})
	if provenance.Status != ConfirmedFact || provenance.AssertedBy != human || provenance.EvidenceState != "sufficient" {
		t.Errorf("provenance = %+v", provenance)
	}
	for _, c := range []struct {
		status string
		ids    []string
		want   string
	}{
		{ConfirmedFact, []string{"ev:wiki"}, "insufficient"},
		{ConfirmedDecision, []string{"ev:stale"}, "insufficient"},
		{Conflict, []string{"ev:ok", "ev:stale"}, "insufficient"},
		{Conflict, []string{"ev:ok", "ev:ok2"}, "sufficient"},
		{Unknown, nil, "sufficient"},
		{Inference, nil, "sufficient"},
		{Proposal, []string{"ev:wiki"}, "sufficient"},
	} {
		if got := stateOf(c.status, c.ids...); got != c.want {
			t.Errorf("%s with %v is %s, want %s", c.status, c.ids, got, c.want)
		}
	}
}

func TestDomainDefinitionSchema(t *testing.T) {
	entityTypes := func(types ...jsonx.Object) []any {
		out := make([]any, len(types))
		for i, definition := range types {
			out[i] = definition
		}
		return out
	}
	definition := func(name string) jsonx.Object {
		return jsonx.Object{{Key: "name", Value: name}, {Key: "description", Value: "x"}}
	}
	if !ok(DomainDefinitionSchema, lab.JSON()) {
		t.Error("rejects a valid definition")
	}
	for _, name := range []string{"component", "other:sample", "lab"} {
		if ok(DomainDefinitionSchema, with(lab.JSON(), "entityTypes", entityTypes(definition(name)))) {
			t.Errorf("accepts the entity type %s, which is outside the domain namespace", name)
		}
	}
	if ok(DomainDefinitionSchema, with(lab.JSON(), "relationshipTypes", entityTypes(definition("depends_on")))) {
		t.Error("accepts a relationship type outside the domain namespace")
	}
	if ok(DomainDefinitionSchema, with(lab.JSON(), "entityTypes", entityTypes(definition("lab:sample"), definition("lab:sample")))) {
		t.Error("accepts duplicate type names")
	}
	if ok(DomainDefinitionSchema, with(lab.JSON(), "entityTypes", entityTypes(append(definition("lab:x"), jsonx.Member{Key: "extends", Value: "lab:sample"})))) {
		t.Error("accepts an extends target that is not a core type")
	}
	withHint := func(hint jsonx.Object) bool {
		return ok(DomainDefinitionSchema, with(lab.JSON(), "entityTypes", entityTypes(append(definition("lab:x"), jsonx.Member{Key: "visualization", Value: hint}))))
	}
	if !withHint(jsonx.Object{{Key: "group", Value: "Samples"}, {Key: "shape", Value: "hexagon"}, {Key: "color", Value: "#1f77b4"}}) {
		t.Error("rejects safe visualization hints")
	}
	if withHint(jsonx.Object{{Key: "color", Value: "red; background: url(//example.invalid)"}}) || withHint(jsonx.Object{{Key: "shape", Value: "<script>"}}) {
		t.Error("accepts unsafe visualization hints")
	}
	parsed, failure := ParseDomainDefinition(lab.JSON())
	if failure != nil || !reflect.DeepEqual(parsed, lab) {
		t.Errorf("a definition does not read back: %+v, %v", parsed, failure)
	}
}

func TestTypeRegistry(t *testing.T) {
	plain := mustRegistry()
	for _, name := range CoreEntityTypes {
		if !plain.HasEntityType(name) || plain.CoreTypeOf(name) != name {
			t.Errorf("does not know the core type %s", name)
		}
	}
	for _, name := range CoreRelationshipTypes {
		if !plain.HasRelationshipType(name) {
			t.Errorf("does not know the core relationship type %s", name)
		}
	}
	if !plain.HasRelationshipType("part_of") || plain.HasEntityType("lab:sample") || plain.HasRelationshipType("lab:measured_by") {
		t.Error("knows a domain type before its domain is registered")
	}
	registry := mustRegistry(lab)
	if !registry.HasEntityType("lab:sample") || !registry.HasRelationshipType("lab:measured_by") {
		t.Error("does not know a registered domain type")
	}
	if registry.CoreTypeOf("lab:sample") != "resource" || registry.CoreTypeOf("lab:protocol") != "" || registry.CoreTypeOf("lab:missing") != "" {
		t.Error("does not resolve a domain type to the core type it extends")
	}
	if _, failure := NewTypeRegistry([]*DomainDefinition{lab, lab}); failure == nil || !strings.Contains(failure.Message, "lab") {
		t.Error("accepts two domains with the same ID")
	}
}

func sample() Index {
	return Index{
		Sources:  []Source{testSource("src:repo")},
		Evidence: []Evidence{testEvidence("ev:2"), testEvidence("ev:1")},
		Entities: []Entity{testEntity("b"), edit(testEntity("a"), func(e *Entity) {
			e.Status, e.EvidenceIDs = ConfirmedFact, []string{"ev:2", "ev:1"}
		})},
		Relationships: []Relationship{testRelationship("b", "a")},
		Claims:        []Claim{testClaim("c2", "b", "a"), testClaim("c1", "a")},
	}
}

func mustSerialize(t *testing.T, index Index) string {
	t.Helper()
	text, err := SerializeIndex(&index)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestSerializeIndex(t *testing.T) {
	index := sample()
	text := mustSerialize(t, index)

	shuffled := sample()
	shuffled.Evidence = []Evidence{shuffled.Evidence[1], shuffled.Evidence[0]}
	shuffled.Entities = []Entity{shuffled.Entities[1], shuffled.Entities[0]}
	shuffled.Claims = []Claim{shuffled.Claims[1], shuffled.Claims[0]}
	if mustSerialize(t, shuffled) != text {
		t.Error("the bytes depend on the order of the records")
	}

	parsed, failure := ParseIndex(text)
	if failure != nil {
		t.Fatal(failure)
	}
	same(t, "entities sorted by ID", []string{parsed.Entities[0].ID, parsed.Entities[1].ID}, []string{"a", "b"})
	same(t, "evidence sorted by ID", []string{parsed.Evidence[0].ID, parsed.Evidence[1].ID}, []string{"ev:1", "ev:2"})
	same(t, "order inside a record is kept", parsed.Entities[0].EvidenceIDs, []string{"ev:2", "ev:1"})
	same(t, "subjects keep their order", parsed.Claims[1].SubjectIDs, []string{"b", "a"})
	if !strings.HasSuffix(text, "}\n") || !strings.Contains(text, "\n  \"claims\": [\n") {
		t.Error("not indented JSON that ends with a newline")
	}
	if mustSerialize(t, *parsed) != text {
		t.Error("what was written does not read back to the same bytes")
	}

	broken := Index{Entities: []Entity{edit(testEntity("a"), func(e *Entity) { e.Status = ConfirmedFact })}}
	if _, err := SerializeIndex(&broken); err == nil || !strings.Contains(err.Error(), "evidence items") {
		t.Errorf("serializes an index that breaks the schema: %v", err)
	}
}

func TestParseIndex(t *testing.T) {
	if _, failure := ParseIndex("{ not json"); failure == nil || failure.Code != "invalid_json" {
		t.Errorf("text that is not JSON: %v", failure)
	}
	index := sample()
	index.Claims = []Claim{edit(testClaim("c", "a"), func(c *Claim) { c.Status = Conflict })}
	_, failure := ParseIndex(jsonx.Stringify(index.JSON(), 0))
	if failure == nil || failure.Code != "invalid_index" || failure.Message != "✖ status conflict needs 2..100 evidence items, got 0\n  → at claims[0].evidenceIds" {
		t.Errorf("an index that breaks the schema: %v", failure)
	}
	// Keys in any order are the same index.
	reordered := `{"claims":[],"relationships":[],"entities":[],"evidence":[],"sources":[],"schemaVersion":1}`
	if _, failure := ParseIndex(reordered); failure != nil {
		t.Error(failure)
	}
}
