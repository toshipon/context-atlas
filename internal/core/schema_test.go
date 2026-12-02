package core

import (
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/schema"
)

var agent = jsonx.Object{{Key: "kind", Value: "agent"}, {Key: "id", Value: "some-model"}}

func TestAssertionRules(t *testing.T) {
	entity, relationship, claim := testEntity("a"), testRelationship("a", "b"), testClaim("c", "a")
	for _, kind := range []struct {
		name   string
		schema schema.Schema
		valid  any
	}{
		{"entity", EntitySchema, entity.JSON()},
		{"relationship", RelationshipSchema, relationship.JSON()},
		{"claim", ClaimSchema, claim.JSON()},
	} {
		t.Run(kind.name, func(t *testing.T) {
			check := func(overrides ...any) bool {
				value := kind.valid
				for i := 0; i < len(overrides); i += 2 {
					value = with(value, overrides[i].(string), overrides[i+1])
				}
				return ok(kind.schema, value)
			}
			cases := []struct {
				name      string
				overrides []any
				want      bool
			}{
				{"accepts the minimal valid record", nil, true},
				{"requires evidence for confirmed_fact", []any{"status", ConfirmedFact, "evidenceIds", strs()}, false},
				{"accepts evidence for confirmed_fact", []any{"status", ConfirmedFact, "evidenceIds", strs("ev:1")}, true},
				{"requires evidence for confirmed_decision", []any{"status", ConfirmedDecision, "evidenceIds", strs()}, false},
				{"accepts evidence for confirmed_decision", []any{"status", ConfirmedDecision, "evidenceIds", strs("ev:1")}, true},
				{"requires two pieces of evidence for a conflict", []any{"status", Conflict, "evidenceIds", strs("ev:1")}, false},
				{"accepts two pieces of evidence for a conflict", []any{"status", Conflict, "evidenceIds", strs("ev:1", "ev:2")}, true},
				{"accepts an unknown without evidence", []any{"status", Unknown, "evidenceIds", strs()}, true},
				{"rejects evidence on an unknown", []any{"status", Unknown, "evidenceIds", strs("ev:1")}, false},
				{"never lets an agent assert confirmed_fact", []any{"status", ConfirmedFact, "evidenceIds", strs("ev:1"), "assertedBy", agent}, false},
				{"never lets an agent assert confirmed_decision", []any{"status", ConfirmedDecision, "evidenceIds", strs("ev:1"), "assertedBy", agent}, false},
				{"lets an agent infer", []any{"status", Inference, "evidenceIds", strs("ev:1"), "assertedBy", agent}, true},
				{"rejects duplicate evidence IDs", []any{"status", Conflict, "evidenceIds", strs("ev:1", "ev:1")}, false},
				{"bounds confidence above", []any{"confidence", 1.01}, false},
				{"bounds confidence below", []any{"confidence", -0.1}, false},
				{"rejects unknown keys", []any{"extra", true}, false},
				{"rejects unknown statuses", []any{"status", "verified"}, false},
				{"requires a time in a timestamp", []any{"updatedAt", "2026-01-01"}, false},
				{"requires UTC in a timestamp", []any{"updatedAt", "2026-01-01T09:00:00+09:00"}, false},
			}
			for _, c := range cases {
				if got := check(c.overrides...); got != c.want {
					t.Errorf("%s: valid = %v, want %v", c.name, got, c.want)
				}
			}
		})
	}

	statuses := make([]string, 0, len(EvidenceRules))
	for status := range EvidenceRules {
		statuses = append(statuses, status)
	}
	sort.Strings(statuses)
	if got := strings.Join(statuses, " "); got != "confirmed_decision confirmed_fact conflict inference proposal unknown" {
		t.Errorf("one rule per status: %s", got)
	}
}

func TestIdentifiersTypesAndText(t *testing.T) {
	entity := testEntity("a")
	entityOK := func(key string, value any) bool { return ok(EntitySchema, with(entity.JSON(), key, value)) }

	for _, id := range []string{"", " a", "a b", "a\nb", strings.Repeat("x", 201)} {
		if entityOK("id", id) {
			t.Errorf("accepts the ID %q", id)
		}
	}
	for _, name := range []string{"component", "cloud:db_instance", "my-domain:thing"} {
		if !entityOK("type", name) {
			t.Errorf("rejects the type %s", name)
		}
	}
	for _, name := range []string{"Component", "cloud:Db", "a:b:c", ":x", "x:"} {
		if entityOK("type", name) {
			t.Errorf("accepts the type %s", name)
		}
	}
	for description, want := range map[string]bool{
		"red \x1b[31m alert":     false,
		strings.Repeat("x", 501): false,
		"   ":                    false,
		"two\nlines":             true,
	} {
		if got := entityOK("description", description); got != want {
			t.Errorf("description %q: valid = %v, want %v", description, got, want)
		}
	}

	self := testRelationship("a", "a")
	if ok(RelationshipSchema, self.JSON()) {
		t.Error("accepts a relationship from an entity to itself")
	}
	none, twice := testClaim("c"), testClaim("c", "a", "a")
	if ok(ClaimSchema, none.JSON()) || ok(ClaimSchema, twice.JSON()) {
		t.Error("a claim needs at least one distinct subject")
	}
}

func TestSourceLocators(t *testing.T) {
	locator := func(path string) jsonx.Object {
		return jsonx.Object{{Key: "sourceId", Value: "src:repo"}, {Key: "path", Value: path}}
	}
	for _, path := range []string{"infra/main.tf", "README.md", "issues/ORD-42", "a/b.c/d-e_f"} {
		if !ok(LocatorSchema, locator(path)) {
			t.Errorf("rejects %s", path)
		}
	}
	for _, path := range []string{"/etc/passwd", "../secrets", "a/../../b", "./a", "a//b", "a/", `a\b`, "C:/Users/x", "a\x00b", ""} {
		if ok(LocatorSchema, locator(path)) {
			t.Errorf("accepts %q", path)
		}
	}
	withLines := func(start, end float64) bool {
		return ok(LocatorSchema, append(locator("a"), jsonx.Member{Key: "lines", Value: jsonx.Object{{Key: "start", Value: start}, {Key: "end", Value: end}}}))
	}
	if !withLines(3, 3) || !withLines(3, 9) || withLines(9, 3) || withLines(0, 3) {
		t.Error("accepts an ordered line range only")
	}
}

func TestEvidenceAndIndex(t *testing.T) {
	evidence := testEvidence("ev:1")
	if !ok(EvidenceSchema, evidence.JSON()) {
		t.Error("rejects valid evidence")
	}
	if ok(EvidenceSchema, with(evidence.JSON(), "contentHash", "md5:abc")) {
		t.Error("accepts a hash that is not sha256")
	}
	if ok(EvidenceSchema, with(evidence.JSON(), "summary", strings.Repeat("x", 301))) {
		t.Error("the summary is not bounded")
	}
	empty := Index{}
	if !ok(IndexSchema, empty.JSON()) {
		t.Error("rejects an empty index")
	}
	if ok(IndexSchema, with(empty.JSON(), "schemaVersion", 2.0)) {
		t.Error("accepts another schema version")
	}
}

func TestInvisibleAndDirectionChangingCharacters(t *testing.T) {
	entity := testEntity("a")
	descriptionOK := func(description string) bool {
		return ok(EntitySchema, with(entity.JSON(), "description", description))
	}
	for name, value := range map[string]string{
		"C1 control":                     "a\U00000085b",
		"C1 control sequence introducer": "a\U0000009b31mb",
		"zero-width space":               "a\U0000200bb",
		"right-to-left override":         "a\U0000202eb",
		"directional isolate":            "a\U00002066b",
		"byte order mark":                "\U0000feffab",
		"line separator":                 "a\U00002028b",
		"tag character":                  "a\U000e0041b",
		"private use":                    "a\U0000e000b",
		"carriage return":                "a\rb",
	} {
		if descriptionOK(value) {
			t.Errorf("accepts a %s", name)
		}
	}
	if !descriptionOK("バックアップ保持期間は 14 日\n\tRétention: 14 jours — ok ✅") {
		t.Error("rejects ordinary multilingual text, tabs and newlines")
	}
	if ok(LocatorSchema, jsonx.Object{{Key: "sourceId", Value: "s"}, {Key: "path", Value: "docs/a\U0000202eb.md"}}) {
		t.Error("the same rule does not apply to locator paths")
	}
}

// Text lengths are counted in characters, as the reference counted them.
func TestTextLengthIsInCodePoints(t *testing.T) {
	entity := testEntity("a")
	if !ok(EntitySchema, with(entity.JSON(), "name", strings.Repeat("😀", 200))) {
		t.Error("200 characters outside the BMP are refused")
	}
	if ok(EntitySchema, with(entity.JSON(), "name", strings.Repeat("😀", 201))) {
		t.Error("201 characters are accepted")
	}
}
