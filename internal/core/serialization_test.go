package core

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

func serializationSample() *Index {
	assertion := func() Assertion {
		return Assertion{Status: ConfirmedFact, EvidenceIDs: []string{"ev:b"}, Confidence: 1, AssertedBy: Asserter{Kind: "extractor", ID: "x"}, CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z"}
	}
	return &Index{
		Sources: []Source{{ID: "src:a", Adapter: "filesystem", Description: "A", Availability: "available"}},
		Evidence: []Evidence{
			{ID: "ev:b", Locator: Locator{SourceID: "src:a", Path: "b.md"}, ContentHash: "sha256:" + strings.Repeat("0", 64), Revision: "unversioned", CapturedAt: "2026-01-01T00:00:00Z", Availability: "available"},
			{ID: "ev:a", Locator: Locator{SourceID: "src:a", Path: "a.md"}, ContentHash: "sha256:" + strings.Repeat("1", 64), Revision: "unversioned", CapturedAt: "2026-01-01T00:00:00Z", Availability: "available"},
		},
		Entities:      []Entity{{ID: "e:z", Type: "component", Name: "Z", Description: "z", Assertion: assertion()}, {ID: "e:a", Type: "component", Name: "A\nB", Description: "a", Assertion: assertion()}},
		Relationships: []Relationship{},
		Claims:        []Claim{},
	}
}

// One record to a line (ADR 0028): an index of real size is mostly the indent of the records,
// and a record on its line is still a line of a diff.
func TestAnIndexIsWrittenOneRecordToALine(t *testing.T) {
	text, err := SerializeIndex(serializationSample())
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "claims": [],
  "entities": [
    {"assertedBy":{"id":"x","kind":"extractor"},"confidence":1,"createdAt":"2026-01-01T00:00:00Z","description":"a","evidenceIds":["ev:b"],"id":"e:a","name":"A\nB","status":"confirmed_fact","type":"component","updatedAt":"2026-01-01T00:00:00Z"},
    {"assertedBy":{"id":"x","kind":"extractor"},"confidence":1,"createdAt":"2026-01-01T00:00:00Z","description":"z","evidenceIds":["ev:b"],"id":"e:z","name":"Z","status":"confirmed_fact","type":"component","updatedAt":"2026-01-01T00:00:00Z"}
  ],
  "evidence": [
`
	if !strings.HasPrefix(text, want) {
		t.Fatalf("got\n%s", text)
	}
	if !strings.HasSuffix(text, "  \"schemaVersion\": 1,\n  \"sources\": [\n    {\"adapter\":\"filesystem\",\"availability\":\"available\",\"description\":\"A\",\"id\":\"src:a\"}\n  ]\n}\n") {
		t.Errorf("ends\n%s", text[max(0, len(text)-300):])
	}
	// The same records as the indented form, and read back to the same index.
	parsed, failure := ParseIndex(text)
	if failure != nil {
		t.Fatal(failure)
	}
	again, _ := SerializeIndex(parsed)
	if again != text {
		t.Error("not the same text when read and written again")
	}
	indented, _ := jsonx.Parse(text)
	if jsonx.Stringify(jsonx.Sorted(indented.(jsonx.Object)), 0) == "" {
		t.Error("not JSON")
	}
	// An index in the indented form of earlier versions is read as before.
	old := jsonx.Stringify(jsonx.Sorted(indented.(jsonx.Object)), 2) + "\n"
	if fromOld, failure := ParseIndex(old); failure != nil {
		t.Fatal(failure)
	} else if written, _ := SerializeIndex(fromOld); written != text {
		t.Error("an indented index is not read as the same records")
	}
}
