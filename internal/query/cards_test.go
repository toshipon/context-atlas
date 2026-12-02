package query

import (
	"reflect"
	"testing"
)

// The five counts of the cards (ADR 0077), as `atlas projects list` and the switch of projects
// say them (ADR 0083): the decisions recorded, the proposals, the disagreements, the unknowns a
// person could fill of all of them, and the records the last run made or changed.
func TestTheCardsCountWhatTheOverviewCounts(t *testing.T) {
	index := auditFixture()
	index.Entities[0].UpdatedAt = "2026-11-29T00:00:00Z"
	index.Claims[1].UpdatedAt = "2026-11-29T00:00:00Z"
	_, graph := explorerDocumentOf(t, index, ExplorerDocumentOptions{})
	got := CardsOf(index, graph, auditRules, &LastRun{At: "2026-11-29T00:00:00Z", Mode: "update"})
	// The disagreement a claim says and a relationship draws is one, as the page of what is open
	// lists it (ADR 0112); one decision bears on what is open.
	want := Cards{Decisions: 1, Bearing: 1, Proposals: 2, Conflicts: 1, Unknowns: 2, Fillable: 1, Changed: 2, Entities: 6, Relationships: 5, Claims: 3, IndexedAt: "2026-11-29T00:00:00Z", Mode: "update"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cards:\n got %+v\nwant %+v", got, want)
	}
	if none := CardsOf(index, graph, auditRules, nil); none.Changed != 0 || none.IndexedAt != "" {
		t.Errorf("without a last run nothing is said to have changed: %+v", none)
	}
}
