package domaindocs

import (
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// recordsOf extracts decision records as the run would have accepted them.
func recordsOf(t *testing.T, documents map[string]string) core.ExtractionResult {
	t.Helper()
	var out core.ExtractionResult
	paths := make([]string, 0, len(documents))
	for path := range documents {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		result := extract(t, DecisionRecordExtractor{}, path, documents[path])
		out.Evidence = append(out.Evidence, result.Evidence...)
		out.Entities = append(out.Entities, result.Entities...)
		out.Relationships = append(out.Relationships, result.Relationships...)
		out.Claims = append(out.Claims, result.Claims...)
	}
	return out
}

func link(t *testing.T, records core.ExtractionResult) core.ExtractionResult {
	t.Helper()
	result, err := NewDecisionRelationsLinker().Link(pipeline.LinkInput{Records: records})
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range result.Relationships {
		if !core.Valid(core.RelationshipSchema, edge.JSON()) {
			t.Errorf("%s breaks the schema: %+v", edge.ID, edge)
		}
	}
	for _, claim := range result.Claims {
		if !core.Valid(core.ClaimSchema, claim.JSON()) {
			t.Errorf("%s breaks the schema: %+v", claim.ID, claim)
		}
	}
	return result
}

func edges(result core.ExtractionResult) []string {
	var out []string
	for _, edge := range result.Relationships {
		out = append(out, edge.From+" "+edge.Type+" "+edge.To+" "+strings.Join(edge.EvidenceIDs, ","))
	}
	sort.Strings(out)
	return out
}

func TestWhatFrontMatterSaysOfOtherRecordsBecomesEdges(t *testing.T) {
	records := recordsOf(t, map[string]string{
		"docs/adr/0001-a.md": "# A\n\nStatus: superseded\n",
		"docs/adr/0002-b.md": "---\nstatus: superseded\nsuperseded_by: [adr-0003]\n---\n# B\n",
		// Both sides written: one edge, cited by both.
		"docs/adr/0003-c.md": "---\nstatus: accepted\nsupersedes: [adr-0001, 0002]\nrelates: [adr-0004, adr-0001]\n---\n# C\n",
		"docs/adr/0004-d.md": "# D\n\nStatus: accepted\n",
	})
	// A reference the text made already is not made again.
	records.Relationships = append(records.Relationships, core.Relationship{
		ID: pipeline.RelationshipID("references", "decision:adr-0003", "decision:adr-0001"), Type: "references",
		From: "decision:adr-0003", To: "decision:adr-0001",
	})
	got := edges(link(t, records))
	want := []string{
		"decision:adr-0003 references decision:adr-0004 ev:docs/adr/0003-c.md#L4",
		"decision:adr-0003 supersedes decision:adr-0001 ev:docs/adr/0003-c.md#L3",
		"decision:adr-0003 supersedes decision:adr-0002 ev:docs/adr/0002-b.md#L3,ev:docs/adr/0003-c.md#L3",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("edges:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestARecordFrontMatterNamesThatIsNotThereIsAGap(t *testing.T) {
	records := recordsOf(t, map[string]string{
		"docs/adr/0003-c.md": "---\nsupersedes: [adr-0099]\n---\n# C\n",
	})
	result := link(t, records)
	if len(result.Relationships) != 0 {
		t.Errorf("an edge to nothing: %v", edges(result))
	}
	if len(result.Claims) != 1 {
		t.Fatalf("claims: %+v", result.Claims)
	}
	claim := result.Claims[0]
	if claim.ID != "claim:decision:adr-0003/supersedes/decision:adr-0099/unresolved" || claim.Status != core.Unknown ||
		claim.Statement != "The record says it supersedes adr-0099, and no decision record of that ID was indexed." {
		t.Errorf("claim: %+v", claim)
	}
}
