package query

import (
	"reflect"
	"testing"
)

func TestStandingIsDecidedByKindAndState(t *testing.T) {
	cases := []struct {
		kind       string
		superseded bool
		state      string
		want       Standing
	}{
		{"decision", false, "", Live},
		{"decision", true, "", Settled},
		{"issue", false, "Open", Live},
		{"issue", false, "closed", Settled},
		{"issue", false, "Done", Settled},
		{"issue", false, "", Live},
		{"tracker:change", false, "merged", Settled},
		{"tracker:change", false, "open", Live},
		{"issue", false, "完了", Settled},
		{"requirement", false, "closed", Neither},
		{"code:file", true, "", Neither},
	}
	for _, c := range cases {
		if got := StandingOf(c.kind, c.superseded, c.state); got != c.want {
			t.Errorf("StandingOf(%q, %v, %q) = %v, want %v", c.kind, c.superseded, c.state, got, c.want)
		}
	}
}

// A chain of replaced decisions with the parts of their documents, and a closed issue that the
// current decision rests on.
func foldFixture() ([]FoldRecord, []FoldEdge) {
	records := []FoldRecord{
		{ID: "decision:new", Standing: Live},
		{ID: "decision:mid", Standing: Settled},
		{ID: "decision:old", Standing: Settled},
		{ID: "section:old/1", Standing: PartOfSettled, Of: "decision:old"},
		{ID: "section:mid/1", Standing: PartOfSettled, Of: "decision:mid"},
		{ID: "issue:cited", Standing: Settled},
		{ID: "issue:lonely", Standing: Settled},
		{ID: "issue:open", Standing: Live},
		{ID: "file:code", Standing: Neither},
	}
	edges := []FoldEdge{
		{From: "decision:new", To: "decision:mid", Type: "supersedes"},
		{From: "decision:mid", To: "decision:old", Type: "supersedes"},
		{From: "decision:mid", To: "decision:new", Type: "references"},
		{From: "decision:old", To: "file:code", Type: "references"},
		{From: "decision:new", To: "issue:cited", Type: "references"},
		{From: "section:old/1", To: "decision:old", Type: "part_of"},
		// Something that is not a live record reaching a settled one does not put it in use.
		{From: "file:code", To: "issue:lonely", Type: "references"},
	}
	return records, edges
}

func TestUnusedLeavesOutWhatALiveRecordReaches(t *testing.T) {
	records, edges := foldFixture()
	got := UnusedSettled(records, edges)
	want := map[string]bool{
		"decision:mid": true, "decision:old": true, "section:old/1": true, "section:mid/1": true,
		"issue:lonely": true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unused = %v, want %v", got, want)
	}
}

func TestAPartIsInUseWithItsRecord(t *testing.T) {
	records, edges := foldFixture()
	// A live decision that cites a section of a replaced one puts the whole record in use.
	edges = append(edges, FoldEdge{From: "decision:new", To: "section:old/1", Type: "references"})
	got := UnusedSettled(records, edges)
	for _, id := range []string{"decision:old", "section:old/1"} {
		if got[id] {
			t.Errorf("%s is unused, but a live decision cites a part of it", id)
		}
	}
	// Only supersedes leads to decision:mid, so it stays unused.
	if !got["decision:mid"] {
		t.Errorf("decision:mid is in use, but only supersedes leads to it: %v", got)
	}
}

func TestInUseSpreadsThroughSettledRecordsOnly(t *testing.T) {
	records := []FoldRecord{
		{ID: "decision:now", Standing: Live},
		{ID: "issue:a", Standing: Settled},
		{ID: "issue:b", Standing: Settled},
		{ID: "issue:c", Standing: Settled},
		{ID: "file:x", Standing: Neither},
	}
	edges := []FoldEdge{
		{From: "decision:now", To: "issue:a", Type: "references"},
		{From: "issue:a", To: "issue:b", Type: "references"},
		// Through a record that is neither, nothing spreads.
		{From: "decision:now", To: "file:x", Type: "references"},
		{From: "file:x", To: "issue:c", Type: "references"},
	}
	got := UnusedSettled(records, edges)
	if !reflect.DeepEqual(got, map[string]bool{"issue:c": true}) {
		t.Fatalf("unused = %v, want only issue:c", got)
	}
}

func TestGroupsAreConnectedUnusedRecords(t *testing.T) {
	records, edges := foldFixture()
	unused := UnusedSettled(records, edges)
	got := FoldGroups(records, unused, edges)
	want := [][]string{
		{"decision:mid", "decision:old", "section:mid/1", "section:old/1"},
		{"issue:lonely"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("groups = %v, want %v", got, want)
	}
}

func TestGroupsDoNotDependOnTheOrderOfTheInput(t *testing.T) {
	records, edges := foldFixture()
	reversedRecords := make([]FoldRecord, len(records))
	for i := range records {
		reversedRecords[len(records)-1-i] = records[i]
	}
	reversedEdges := make([]FoldEdge, len(edges))
	for i := range edges {
		reversedEdges[len(edges)-1-i] = edges[i]
	}
	a := FoldGroups(records, UnusedSettled(records, edges), edges)
	b := FoldGroups(reversedRecords, UnusedSettled(reversedRecords, reversedEdges), reversedEdges)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("groups depend on the order: %v and %v", a, b)
	}
}

func TestSignatureChangesWithTheContentOnly(t *testing.T) {
	members := []SignedMember{{ID: "decision:old", Type: "decision", Name: "Old", Status: "confirmed_decision", Hashes: []string{"sha256:aa"}}}
	same := []SignedMember{{ID: "decision:old", Type: "decision", Name: "Old", Status: "confirmed_decision", Hashes: []string{"sha256:aa"}}}
	changed := []SignedMember{{ID: "decision:old", Type: "decision", Name: "Old", Status: "confirmed_decision", Hashes: []string{"sha256:bb"}}}
	if FoldSignature(members) != FoldSignature(same) {
		t.Fatal("the same content signs differently")
	}
	if FoldSignature(members) == FoldSignature(changed) {
		t.Fatal("changed content signs the same")
	}
	// A member without a hash (its lines held a secret, ADR 0189) is signed by what it is.
	if FoldSignature([]SignedMember{{ID: "x", Type: "issue"}}) == "" {
		t.Fatal("no signature")
	}
}

func TestTheRecordThatReplacesAnotherDoesNotPutItInUseByNamingIt(t *testing.T) {
	records := []FoldRecord{{ID: "decision:new", Standing: Live}, {ID: "decision:old", Standing: Settled}}
	edges := []FoldEdge{
		{From: "decision:new", To: "decision:old", Type: "supersedes"},
		{From: "decision:new", To: "decision:old", Type: "references"},
	}
	if got := UnusedSettled(records, edges); !got["decision:old"] {
		t.Fatalf("the replaced decision is in use because its replacement names it: %v", got)
	}
}
