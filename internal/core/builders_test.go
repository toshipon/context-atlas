package core

import (
	"regexp"
	"strings"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/schema"
)

const timestamp = "2026-01-01T00:00:00Z"

var human = Asserter{Kind: "human", ID: "tester"}

// Records default to an inference without evidence, the smallest valid assertion, so a test
// only spells out the fields it is about.
func assertion() Assertion {
	return Assertion{Status: Inference, EvidenceIDs: []string{}, Confidence: 0.5, AssertedBy: human, CreatedAt: timestamp, UpdatedAt: timestamp}
}

func testSource(id string) Source {
	return Source{ID: id, Adapter: "memory", Description: "Test source", Availability: "available"}
}

func testEvidence(id string) Evidence {
	return Evidence{
		ID:           id,
		Locator:      Locator{SourceID: "src:repo", Path: "docs/notes.md"},
		Revision:     "r1",
		ContentHash:  "sha256:" + strings.Repeat("0", 64),
		CapturedAt:   timestamp,
		Availability: "available",
	}
}

func testEntity(id string) Entity {
	return Entity{ID: id, Type: "component", Name: id, Description: "Entity " + id, Assertion: assertion()}
}

var notIDText = regexp.MustCompile(`[^A-Za-z0-9._:/@#-]`)

func testRelationship(from, to string) Relationship {
	return Relationship{
		ID:        notIDText.ReplaceAllString("rel:"+from+"->"+to, "-"),
		Type:      "depends_on",
		From:      from,
		To:        to,
		Assertion: assertion(),
	}
}

func testClaim(id string, subjectIDs ...string) Claim {
	return Claim{ID: id, SubjectIDs: subjectIDs, Statement: "Statement " + id, Assertion: assertion()}
}

// with returns a copy of an object with a key set, added when it is not there.
func with(object any, key string, value any) jsonx.Object {
	source := object.(jsonx.Object)
	out := append(jsonx.Object(nil), source...)
	for i := range out {
		if out[i].Key == key {
			out[i].Value = value
			return out
		}
	}
	return append(out, jsonx.Member{Key: key, Value: value})
}

func strs(values ...string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

func ok(s schema.Schema, value any) bool { return Valid(s, value) }

func mustRegistry(domains ...*DomainDefinition) *TypeRegistry {
	registry, failure := NewTypeRegistry(domains)
	if failure != nil {
		panic(failure.Message)
	}
	return registry
}
