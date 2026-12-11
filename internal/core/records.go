package core

import (
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/schema"
)

// Lines is a range of lines of a document: 1-based, inclusive.
type Lines struct {
	Start, End int
}

// Locator is where a piece of evidence lives, relative to its source.
type Locator struct {
	SourceID string
	Path     string
	// Nil for the whole document.
	Lines *Lines
}

// Source is a place evidence comes from. It never holds a local path, URL credentials or
// tokens; those belong to local configuration.
type Source struct {
	ID           string
	Adapter      string
	Description  string
	Availability string
}

// Evidence is a pointer to original material. It holds no document body.
type Evidence struct {
	ID       string
	Locator  Locator
	Revision string
	// Empty when a secret was detected in the text: no hash of it is kept, and whether it changed
	// cannot be told by one (ADR 0189).
	ContentHash string
	CapturedAt  string
	// Empty when there is none.
	Summary      string
	Availability string
}

// Asserter says who made an assertion.
type Asserter struct {
	Kind string
	ID   string
}

// Assertion holds the fields that entities, relationships and claims share.
type Assertion struct {
	Status      string
	EvidenceIDs []string
	Confidence  float64
	AssertedBy  Asserter
	CreatedAt   string
	UpdatedAt   string
}

// Entity is a graph node.
type Entity struct {
	ID          string
	Type        string
	Name        string
	Description string
	// Empty when there is none.
	ConfigPath string
	Assertion
}

// Relationship is a typed, directed edge between two entities.
type Relationship struct {
	ID   string
	Type string
	From string
	To   string
	Assertion
}

// Claim is a statement about one or more entities that is not an edge.
type Claim struct {
	ID         string
	SubjectIDs []string
	Statement  string
	Assertion
}

// Index is the whole knowledge index.
type Index struct {
	Sources       []Source
	Evidence      []Evidence
	Entities      []Entity
	Relationships []Relationship
	Claims        []Claim
}

// Record is any record that carries a status and evidence: an entity, a relationship or a
// claim.
type Record interface {
	jsonx.Marshaler
	RecordID() string
	Asserted() *Assertion
}

// RecordID returns the ID of the entity.
func (e *Entity) RecordID() string { return e.ID }

// Asserted returns the assertion fields of the entity.
func (e *Entity) Asserted() *Assertion { return &e.Assertion }

// RecordID returns the ID of the relationship.
func (r *Relationship) RecordID() string { return r.ID }

// Asserted returns the assertion fields of the relationship.
func (r *Relationship) Asserted() *Assertion { return &r.Assertion }

// RecordID returns the ID of the claim.
func (c *Claim) RecordID() string { return c.ID }

// Asserted returns the assertion fields of the claim.
func (c *Claim) Asserted() *Assertion { return &c.Assertion }

// ---------------------------------------------------------------------------------------------
// To JSON, with keys in the order of the schema
// ---------------------------------------------------------------------------------------------

// JSON returns the locator as a JSON object.
func (l Locator) JSON() any {
	out := jsonx.Object{{Key: "sourceId", Value: l.SourceID}, {Key: "path", Value: l.Path}}
	if l.Lines != nil {
		out = append(out, jsonx.Member{Key: "lines", Value: jsonx.Object{
			{Key: "start", Value: float64(l.Lines.Start)}, {Key: "end", Value: float64(l.Lines.End)},
		}})
	}
	return out
}

// JSON returns the source as a JSON object.
func (s Source) JSON() any {
	return jsonx.Object{
		{Key: "id", Value: s.ID},
		{Key: "adapter", Value: s.Adapter},
		{Key: "description", Value: s.Description},
		{Key: "availability", Value: s.Availability},
	}
}

// JSON returns the evidence as a JSON object.
func (e Evidence) JSON() any {
	out := jsonx.Object{
		{Key: "id", Value: e.ID},
		{Key: "locator", Value: e.Locator.JSON()},
		{Key: "revision", Value: e.Revision},
	}
	if e.ContentHash != "" {
		out = append(out, jsonx.Member{Key: "contentHash", Value: e.ContentHash})
	}
	out = append(out, jsonx.Member{Key: "capturedAt", Value: e.CapturedAt})
	if e.Summary != "" {
		out = append(out, jsonx.Member{Key: "summary", Value: e.Summary})
	}
	return append(out, jsonx.Member{Key: "availability", Value: e.Availability})
}

// JSON returns the asserter as a JSON object.
func (a Asserter) JSON() any {
	return jsonx.Object{{Key: "kind", Value: a.Kind}, {Key: "id", Value: a.ID}}
}

func anyList(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

func (a *Assertion) members() jsonx.Object {
	return jsonx.Object{
		{Key: "status", Value: a.Status},
		{Key: "evidenceIds", Value: anyList(a.EvidenceIDs)},
		{Key: "confidence", Value: a.Confidence},
		{Key: "assertedBy", Value: a.AssertedBy.JSON()},
		{Key: "createdAt", Value: a.CreatedAt},
		{Key: "updatedAt", Value: a.UpdatedAt},
	}
}

// JSON returns the entity as a JSON object.
func (e *Entity) JSON() any {
	out := jsonx.Object{
		{Key: "id", Value: e.ID},
		{Key: "type", Value: e.Type},
		{Key: "name", Value: e.Name},
		{Key: "description", Value: e.Description},
	}
	if e.ConfigPath != "" {
		out = append(out, jsonx.Member{Key: "configPath", Value: e.ConfigPath})
	}
	return append(out, e.members()...)
}

// JSON returns the relationship as a JSON object.
func (r *Relationship) JSON() any {
	return append(jsonx.Object{
		{Key: "id", Value: r.ID},
		{Key: "type", Value: r.Type},
		{Key: "from", Value: r.From},
		{Key: "to", Value: r.To},
	}, r.members()...)
}

// JSON returns the claim as a JSON object.
func (c *Claim) JSON() any {
	return append(jsonx.Object{
		{Key: "id", Value: c.ID},
		{Key: "subjectIds", Value: anyList(c.SubjectIDs)},
		{Key: "statement", Value: c.Statement},
	}, c.members()...)
}

func listOf[T any](records []T, toJSON func(*T) any) []any {
	out := make([]any, len(records))
	for i := range records {
		out[i] = toJSON(&records[i])
	}
	return out
}

// JSON returns the index as a JSON object.
func (index *Index) JSON() any {
	return jsonx.Object{
		{Key: "schemaVersion", Value: 1.0},
		{Key: "sources", Value: listOf(index.Sources, func(s *Source) any { return s.JSON() })},
		{Key: "evidence", Value: listOf(index.Evidence, func(e *Evidence) any { return e.JSON() })},
		{Key: "entities", Value: listOf(index.Entities, func(e *Entity) any { return e.JSON() })},
		{Key: "relationships", Value: listOf(index.Relationships, func(r *Relationship) any { return r.JSON() })},
		{Key: "claims", Value: listOf(index.Claims, func(c *Claim) any { return c.JSON() })},
	}
}

// ---------------------------------------------------------------------------------------------
// From JSON that has passed its schema
// ---------------------------------------------------------------------------------------------

func text(object jsonx.Object, key string) string {
	value, _ := object.Get(key)
	s, _ := value.(string)
	return s
}

func texts(object jsonx.Object, key string) []string {
	value, _ := object.Get(key)
	list, _ := value.([]any)
	out := make([]string, len(list))
	for i, element := range list {
		out[i], _ = element.(string)
	}
	return out
}

func child(object jsonx.Object, key string) jsonx.Object {
	value, _ := object.Get(key)
	o, _ := value.(jsonx.Object)
	return o
}

func integer(object jsonx.Object, key string) int {
	value, _ := object.Get(key)
	f, _ := value.(float64)
	return int(f)
}

func children(object jsonx.Object, key string) []any {
	value, _ := object.Get(key)
	list, _ := value.([]any)
	return list
}

// LocatorFromJSON reads a locator from a value that has passed LocatorSchema.
func LocatorFromJSON(object jsonx.Object) Locator {
	out := Locator{SourceID: text(object, "sourceId"), Path: text(object, "path")}
	if object.Has("lines") {
		lines := child(object, "lines")
		out.Lines = &Lines{Start: integer(lines, "start"), End: integer(lines, "end")}
	}
	return out
}

func sourceFromJSON(object jsonx.Object) Source {
	return Source{
		ID:           text(object, "id"),
		Adapter:      text(object, "adapter"),
		Description:  text(object, "description"),
		Availability: text(object, "availability"),
	}
}

func evidenceFromJSON(object jsonx.Object) Evidence {
	return Evidence{
		ID:           text(object, "id"),
		Locator:      LocatorFromJSON(child(object, "locator")),
		Revision:     text(object, "revision"),
		ContentHash:  text(object, "contentHash"),
		CapturedAt:   text(object, "capturedAt"),
		Summary:      text(object, "summary"),
		Availability: text(object, "availability"),
	}
}

func assertionFromJSON(object jsonx.Object) Assertion {
	confidence, _ := object.Get("confidence")
	number, _ := confidence.(float64)
	asserter := child(object, "assertedBy")
	return Assertion{
		Status:      text(object, "status"),
		EvidenceIDs: texts(object, "evidenceIds"),
		Confidence:  number,
		AssertedBy:  Asserter{Kind: text(asserter, "kind"), ID: text(asserter, "id")},
		CreatedAt:   text(object, "createdAt"),
		UpdatedAt:   text(object, "updatedAt"),
	}
}

func entityFromJSON(object jsonx.Object) Entity {
	return Entity{
		ID:          text(object, "id"),
		Type:        text(object, "type"),
		Name:        text(object, "name"),
		Description: text(object, "description"),
		ConfigPath:  text(object, "configPath"),
		Assertion:   assertionFromJSON(object),
	}
}

func relationshipFromJSON(object jsonx.Object) Relationship {
	return Relationship{
		ID:        text(object, "id"),
		Type:      text(object, "type"),
		From:      text(object, "from"),
		To:        text(object, "to"),
		Assertion: assertionFromJSON(object),
	}
}

func claimFromJSON(object jsonx.Object) Claim {
	return Claim{
		ID:         text(object, "id"),
		SubjectIDs: texts(object, "subjectIds"),
		Statement:  text(object, "statement"),
		Assertion:  assertionFromJSON(object),
	}
}

func indexFromJSON(object jsonx.Object) Index {
	index := Index{
		Sources:       []Source{},
		Evidence:      []Evidence{},
		Entities:      []Entity{},
		Relationships: []Relationship{},
		Claims:        []Claim{},
	}
	for _, value := range children(object, "sources") {
		index.Sources = append(index.Sources, sourceFromJSON(value.(jsonx.Object)))
	}
	for _, value := range children(object, "evidence") {
		index.Evidence = append(index.Evidence, evidenceFromJSON(value.(jsonx.Object)))
	}
	for _, value := range children(object, "entities") {
		index.Entities = append(index.Entities, entityFromJSON(value.(jsonx.Object)))
	}
	for _, value := range children(object, "relationships") {
		index.Relationships = append(index.Relationships, relationshipFromJSON(value.(jsonx.Object)))
	}
	for _, value := range children(object, "claims") {
		index.Claims = append(index.Claims, claimFromJSON(value.(jsonx.Object)))
	}
	return index
}

// Valid reports whether a value passes a schema.
func Valid(s schema.Schema, value any) bool {
	_, issues := schema.Parse(s, value)
	return len(issues) == 0
}
