// Package core holds the record model of the knowledge index and what follows from it alone:
// the schemas, the type registry, the graph, provenance, bounded retrieval, bounded evidence
// fetch and the canonical serialization. It reads no file, opens no connection and asks no
// clock, and it knows no domain and no source system (docs/architecture.md).
package core

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/schema"
)

// ---------------------------------------------------------------------------------------------
// Primitives
// ---------------------------------------------------------------------------------------------

// IDSchema is an opaque, stable record ID. Extractors mint it from a natural key, never from a
// position.
var IDSchema = schema.String().Pattern(
	`^[A-Za-z0-9][A-Za-z0-9._:/@#-]{0,199}$`,
	"must be 1-200 characters of [A-Za-z0-9._:/@#-]",
)

// TypeNameSchema is a type name. Core types are unprefixed (`component`); domain types are
// namespaced (`domain:name`).
var TypeNameSchema = schema.String().Max(100).Pattern(
	`^(?:[a-z][a-z0-9-]*:)?[a-z][a-z0-9_]*$`,
	"must be `name` or `domain:name` in lower case",
)

// Stored text ends up in terminals, rendered pages and agent prompts. Control characters can
// drive a terminal; format characters (zero-width, direction overrides, tag characters) can hide
// or reorder what a reader sees; private-use characters and lone surrogates have no agreed
// meaning. All are rejected. The cost is that zero-width joiners are rejected too, which affects
// joined emoji and a few scripts (docs/security.md).
func unsafeCharacter(r rune) bool {
	return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co, unicode.Cs, unicode.Zl, unicode.Zp)
}

// hasUnsafeCharacters reports whether text holds a character that stored text may not. Tab and
// newline are the only control characters allowed in multi-line text.
func hasUnsafeCharacters(text string) bool {
	for _, r := range text {
		if r != '\t' && r != '\n' && unsafeCharacter(r) {
			return true
		}
	}
	return false
}

// Text is stored free text of at most maxLength characters: not blank, and without control or
// invisible characters.
func Text(maxLength int) *schema.StringSchema {
	return schema.String().Max(maxLength).
		Refine(func(value string) bool { return !jstext.IsBlank(value) }, "must not be blank").
		Refine(func(value string) bool { return !hasUnsafeCharacters(value) }, "must not contain control or invisible characters")
}

var timestampSchema = schema.String().DateTime()

// ContentHashSchema is `sha256:` and 64 hex digits.
var ContentHashSchema = schema.String().Pattern(`^sha256:[0-9a-f]{64}$`, "must be `sha256:` followed by 64 hex digits")

func isSafeRelativePath(path string) bool {
	for _, r := range path {
		if unsafeCharacter(r) || r == '\\' {
			return false
		}
	}
	if strings.HasPrefix(path, "/") {
		return false
	}
	if len(path) >= 2 && path[1] == ':' && (path[0]|0x20) >= 'a' && (path[0]|0x20) <= 'z' {
		return false
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

var linesSchema = schema.Object(
	schema.Field{Key: "start", Schema: schema.Int().Min(1)},
	schema.Field{Key: "end", Schema: schema.Int().Min(1)},
).Check(func(lines jsonx.Object, report schema.Report) {
	start, _ := lines.Get("start")
	end, _ := lines.Get("end")
	if s, ok := start.(float64); ok {
		if e, ok := end.(float64); ok && e < s {
			report(nil, "end must not precede start")
		}
	}
})

// LocatorSchema is where a piece of evidence lives, relative to its source. Never an absolute
// path or a URL: the mapping from a source ID to a real location belongs to local
// configuration, not to the index.
var LocatorSchema = schema.Object(
	schema.Field{Key: "sourceId", Schema: IDSchema},
	schema.Field{Key: "path", Schema: schema.String().Min(1).Max(1024).Refine(isSafeRelativePath, "must be a source-relative path")},
	schema.Field{Key: "lines", Schema: schema.Optional(linesSchema)},
)

// ---------------------------------------------------------------------------------------------
// Sources and evidence
// ---------------------------------------------------------------------------------------------

// SourceSchema is a place evidence comes from.
var SourceSchema = schema.Object(
	schema.Field{Key: "id", Schema: IDSchema},
	// ID of the source adapter that can read this source.
	schema.Field{Key: "adapter", Schema: IDSchema},
	schema.Field{Key: "description", Schema: Text(500)},
	schema.Field{Key: "availability", Schema: schema.Enum("available", "inaccessible")},
)

// EvidenceSchema is a pointer to original material.
var EvidenceSchema = schema.Object(
	schema.Field{Key: "id", Schema: IDSchema},
	schema.Field{Key: "locator", Schema: LocatorSchema},
	schema.Field{Key: "revision", Schema: Text(200)},
	// SHA-256 of the text the locator resolved to when it was captured. Absent when a secret was
	// detected in that text: it could be tried until one hashes to it (ADR 0189).
	schema.Field{Key: "contentHash", Schema: schema.Optional(ContentHashSchema)},
	schema.Field{Key: "capturedAt", Schema: timestampSchema},
	// A short pointer for humans. The original text is fetched on demand, never stored.
	schema.Field{Key: "summary", Schema: schema.Optional(Text(300))},
	schema.Field{Key: "availability", Schema: schema.Enum("available", "stale", "inaccessible")},
)

// ---------------------------------------------------------------------------------------------
// Assertions: the fields and rules shared by entities, relationships and claims
// ---------------------------------------------------------------------------------------------

// The statuses a record can have.
const (
	ConfirmedFact     = "confirmed_fact"
	ConfirmedDecision = "confirmed_decision"
	Proposal          = "proposal"
	Inference         = "inference"
	Conflict          = "conflict"
	Unknown           = "unknown"
)

// ClaimStatuses lists every status, in the order of the schema.
var ClaimStatuses = []string{ConfirmedFact, ConfirmedDecision, Proposal, Inference, Conflict, Unknown}

// EvidenceRule is what a status demands of a record.
type EvidenceRule struct {
	// Fewest evidence items a record with this status may cite.
	Min int
	// Most evidence items a record with this status may cite.
	Max int
	// Whether a record asserted by an agent may have this status.
	AgentMayAssert bool
}

const maxEvidencePerRecord = 100

// EvidenceRules is the single definition of what each status demands (ADR 0004).
var EvidenceRules = map[string]EvidenceRule{
	ConfirmedFact:     {Min: 1, Max: maxEvidencePerRecord, AgentMayAssert: false},
	ConfirmedDecision: {Min: 1, Max: maxEvidencePerRecord, AgentMayAssert: false},
	Proposal:          {Min: 0, Max: maxEvidencePerRecord, AgentMayAssert: true},
	Inference:         {Min: 0, Max: maxEvidencePerRecord, AgentMayAssert: true},
	Conflict:          {Min: 2, Max: maxEvidencePerRecord, AgentMayAssert: true},
	Unknown:           {Min: 0, Max: 0, AgentMayAssert: true},
}

var asserterSchema = schema.Object(
	schema.Field{Key: "kind", Schema: schema.Enum("human", "extractor", "agent")},
	schema.Field{Key: "id", Schema: IDSchema},
)

func assertionFields() []schema.Field {
	return []schema.Field{
		{Key: "status", Schema: schema.Enum(ClaimStatuses...)},
		{Key: "evidenceIds", Schema: schema.Array(IDSchema).Max(maxEvidencePerRecord)},
		// The asserter's own estimate that the record is correct. Never gates behaviour.
		{Key: "confidence", Schema: schema.Number().Min(0).Max(1)},
		{Key: "assertedBy", Schema: asserterSchema},
		{Key: "createdAt", Schema: timestampSchema},
		{Key: "updatedAt", Schema: timestampSchema},
	}
}

func hasDuplicates(values []any) bool {
	seen := make(map[any]bool, len(values))
	for _, value := range values {
		if seen[value] {
			return true
		}
		seen[value] = true
	}
	return false
}

func checkAssertion(record jsonx.Object, report schema.Report) {
	status, _ := record.Get("status")
	evidenceIDs, _ := record.Get("evidenceIds")
	assertedBy, _ := record.Get("assertedBy")
	statusText, _ := status.(string)
	ids, _ := evidenceIDs.([]any)
	rule := EvidenceRules[statusText]
	if hasDuplicates(ids) {
		report([]any{"evidenceIds"}, "evidence IDs must be unique")
	}
	if len(ids) < rule.Min || len(ids) > rule.Max {
		report([]any{"evidenceIds"}, "status "+statusText+" needs "+strconv.Itoa(rule.Min)+".."+strconv.Itoa(rule.Max)+" evidence items, got "+strconv.Itoa(len(ids)))
	}
	if asserter, ok := assertedBy.(jsonx.Object); ok {
		if kind, _ := asserter.Get("kind"); kind == "agent" && !rule.AgentMayAssert {
			report([]any{"status"}, "an agent cannot assert "+statusText+"; a human or an extractor must confirm it")
		}
	}
}

// ---------------------------------------------------------------------------------------------
// Entities, relationships, claims
// ---------------------------------------------------------------------------------------------

// EntitySchema is a graph node.
var EntitySchema = schema.Object(append([]schema.Field{
	{Key: "id", Schema: IDSchema},
	{Key: "type", Schema: TypeNameSchema},
	{Key: "name", Schema: Text(200)},
	{Key: "description", Schema: Text(500)},
	// For configuration entities: the property path inside the owning resource.
	{Key: "configPath", Schema: schema.Optional(Text(500))},
}, assertionFields()...)...).Check(checkAssertion)

// RelationshipSchema is a typed, directed edge between two entities.
var RelationshipSchema = schema.Object(append([]schema.Field{
	{Key: "id", Schema: IDSchema},
	{Key: "type", Schema: TypeNameSchema},
	{Key: "from", Schema: IDSchema},
	{Key: "to", Schema: IDSchema},
}, assertionFields()...)...).Check(checkAssertion).Check(func(edge jsonx.Object, report schema.Report) {
	from, _ := edge.Get("from")
	to, _ := edge.Get("to")
	if from == to {
		report(nil, "a relationship must connect two different entities")
	}
})

// ClaimSchema is a statement about one or more entities that is not an edge.
var ClaimSchema = schema.Object(append([]schema.Field{
	{Key: "id", Schema: IDSchema},
	// The entities this statement is about.
	{Key: "subjectIds", Schema: schema.Array(IDSchema).Min(1).Max(20).Refine(func(ids []any) bool { return !hasDuplicates(ids) }, "subject IDs must be unique")},
	{Key: "statement", Schema: Text(1000)},
}, assertionFields()...)...).Check(checkAssertion)

// ---------------------------------------------------------------------------------------------
// The index
// ---------------------------------------------------------------------------------------------

// IndexSchema is the whole knowledge index.
var IndexSchema = schema.Object(
	schema.Field{Key: "schemaVersion", Schema: schema.Literal(1)},
	schema.Field{Key: "sources", Schema: schema.Array(SourceSchema)},
	schema.Field{Key: "evidence", Schema: schema.Array(EvidenceSchema)},
	schema.Field{Key: "entities", Schema: schema.Array(EntitySchema)},
	schema.Field{Key: "relationships", Schema: schema.Array(RelationshipSchema)},
	schema.Field{Key: "claims", Schema: schema.Array(ClaimSchema)},
)
