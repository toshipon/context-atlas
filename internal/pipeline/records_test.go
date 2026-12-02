package pipeline

import (
	"regexp"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

func TestRecordKey(t *testing.T) {
	for _, key := range []string{"infra/main.tf", "packages/@scope/pkg"} {
		if RecordKey(key) != key {
			t.Errorf("a key that is already a valid ID fragment is changed: %s", RecordKey(key))
		}
	}

	spaced := RecordKey("docs/my notes (v2).md")
	if !core.Valid(core.IDSchema, "x:"+spaced) || !regexp.MustCompile(`^docs/my_notes__v2_\.md@[0-9a-f]{16}$`).MatchString(spaced) {
		t.Errorf("not a valid key: %s", spaced)
	}
	if spaced == RecordKey("docs/my_notes__v2_.md") || spaced != RecordKey("docs/my notes (v2).md") || RecordKey("docs/日本語.md") == RecordKey("docs/中文字.md") {
		t.Error("keys are not distinct and stable")
	}

	long := strings.Repeat("a/", 150)
	if key := RecordKey(long + "x.md"); len(key) > 160 || key == RecordKey(long+"y.md") {
		t.Errorf("a long key: %d characters", len(key))
	}

	// `#` introduces the line range of an evidence ID, and `@<16 hex>` is a fingerprint.
	if !regexp.MustCompile(`^a\.md_L1@[0-9a-f]{16}$`).MatchString(RecordKey("a.md#L1")) {
		t.Errorf("a key with a line suffix: %s", RecordKey("a.md#L1"))
	}
	fingerprinted := RecordKey("docs/my notes.md")
	if RecordKey(fingerprinted) == fingerprinted {
		t.Error("a key can pose as another's fingerprinted key")
	}
	if EvidenceID(core.Locator{SourceID: "s", Path: "a.md#L1"}) == EvidenceID(core.Locator{SourceID: "s", Path: "a.md", Lines: &core.Lines{Start: 1, End: 1}}) {
		t.Error("a path can pose as a line range")
	}

	id := RelationshipID("depends_on", "resource:"+strings.Repeat("x", 190), "resource:"+strings.Repeat("y", 190))
	if !core.Valid(core.IDSchema, id) || RelationshipID("part_of", "a", "b") != "rel:1/a/part_of/b" || RelationshipID("part_of", "a", "b") == RelationshipID("part_of", "b", "a") {
		t.Errorf("relationship IDs: %s", id)
	}
	if RelationshipID("part_of", "x", "y/part_of/z") == RelationshipID("part_of", "x/part_of/y", "z") {
		t.Error("different edges whose parts concatenate alike share an ID")
	}
}

func TestSafeText(t *testing.T) {
	if got := SafeText("a\U0000200bb\U0000202ec  d\a\te", 100); got != "abc d e" {
		t.Errorf("characters stored text may not hold: %q", got)
	}
	if got := SafeText("abcdefghij", 6); got != "abcde…" {
		t.Errorf("truncated: %q", got)
	}
	if got := SafeText(" \U0000200b ", 10, "fallback"); got != "fallback" {
		t.Errorf("fallback: %q", got)
	}
	if got := SafeText("", 10); got != "(empty)" {
		t.Errorf("empty: %q", got)
	}
}

func TestRecordBuilder(t *testing.T) {
	item := core.SourceItem{Locator: core.Locator{SourceID: "src:repo", Path: "docs/a.md"}, Revision: "r9"}
	content := "first\nsecond\nthird\n"

	records := NewRecordBuilder("x", item, content)
	whole := records.Evidence(nil, "")
	same(t, "evidence for the whole item", whole, core.Evidence{
		ID: "ev:docs/a.md", Locator: core.Locator{SourceID: "src:repo", Path: "docs/a.md"}, Revision: "r9",
		ContentHash: core.ContentHashOf(content), CapturedAt: Unstamped, Availability: "available",
	})
	lines := records.Evidence(&core.Lines{Start: 2, End: 3}, "Second and third")
	if lines.ID != "ev:docs/a.md#L2-3" || *lines.Locator.Lines != (core.Lines{Start: 2, End: 3}) || lines.ContentHash != core.ContentHashOf("second\nthird") ||
		lines.Summary != "Second and third" || !core.Valid(core.EvidenceSchema, lines.JSON()) {
		t.Errorf("evidence for a line range: %+v", lines)
	}
	// Every range hashes to what the rule for locators selects.
	for _, r := range []core.Lines{{Start: 1, End: 1}, {Start: 3, End: 3}, {Start: 4, End: 4}, {Start: 3, End: 9}, {Start: 9, End: 9}, {Start: 1, End: 4}} {
		if got, want := records.Evidence(&r, "").ContentHash, core.ContentHashOf(core.SelectLines(content, &r)); got != want {
			t.Errorf("lines %d-%d hash to something else than the lines a locator selects", r.Start, r.End)
		}
	}

	// Evidence for text whose hash is known is the record the text itself would give: a linker
	// that remembers the hash of a line need not hold the document.
	without := NewRecordBuilder("x", item, "")
	same(t, "evidence from a known hash", without.EvidenceAt(&core.Lines{Start: 2, End: 3}, core.ContentHashOf("second\nthird"), "Second and third"), lines)
	same(t, "evidence for the whole item from a known hash", without.EvidenceAt(nil, core.ContentHashOf(content), ""), whole)
	same(t, "asking twice for the same lines", without.EvidenceAt(&core.Lines{Start: 2, End: 3}, "sha256:another", "Another summary"), lines)
	same(t, "records made", len(without.Result().Evidence), 2)

	records = NewRecordBuilder("x", item, content)
	records.Evidence(&core.Lines{Start: 1, End: 1}, "")
	records.Evidence(&core.Lines{Start: 1, End: 1}, "")
	if len(records.Result().Evidence) != 1 {
		t.Error("an evidence record is returned more than once")
	}

	records = NewRecordBuilder("x", item, content)
	evidence := []core.Evidence{records.Evidence(&core.Lines{Start: 1, End: 1}, "")}
	records.Entity("component:a", "component", "a", "A.", "", Asserted{Evidence: evidence})
	records.Relationship("depends_on", "component:a", "component:b", Asserted{Evidence: evidence})
	records.Claim("claim:a", []string{"component:a"}, "A exists.", Asserted{Evidence: evidence})
	records.Claim("claim:gap", []string{"component:a"}, "Unknown.", Asserted{Status: core.Unknown})
	result := records.Result()
	entity, edge, claim, gap := result.Entities[0], result.Relationships[0], result.Claims[0], result.Claims[1]
	same(t, "asserted by the extractor, confirmed by its evidence", entity.Assertion, core.Assertion{
		Status: core.ConfirmedFact, EvidenceIDs: []string{"ev:docs/a.md#L1"}, Confidence: 1,
		AssertedBy: core.Asserter{Kind: "extractor", ID: "x"}, CreatedAt: Unstamped, UpdatedAt: Unstamped,
	})
	if edge.ID != "rel:11/component:a/depends_on/component:b" || gap.Status != core.Unknown || len(gap.EvidenceIDs) != 0 {
		t.Errorf("edge %s, gap %+v", edge.ID, gap.Assertion)
	}
	if !core.Valid(core.EntitySchema, entity.JSON()) || !core.Valid(core.RelationshipSchema, edge.JSON()) || !core.Valid(core.ClaimSchema, claim.JSON()) || !core.Valid(core.ClaimSchema, gap.JSON()) {
		t.Error("a record the builder made breaks its schema")
	}
	if len(result.Evidence) != 1 || len(result.Entities) != 1 || len(result.Relationships) != 1 || len(result.Claims) != 2 {
		t.Errorf("result: %+v", result)
	}
}
