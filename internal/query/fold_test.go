package query

import (
	"slices"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

func refersTo(from, to string) core.Relationship {
	return core.Relationship{ID: "rel:" + from + "--references--" + to, Type: "references", From: from, To: to, Assertion: assertion(core.Inference)}
}

// foldContextFixture is a chain of three decisions about a setting, of which two are replaced,
// and two issues about it, one closed and one open.
func foldContextFixture() *core.Index {
	index := decisionsFixture()
	index.Entities = append(index.Entities,
		entity("issue:QUE-1", "issue", "The queue fills up", ""),
		entity("issue:QUE-2", "issue", "Measure the queue", ""))
	index.Relationships = append(index.Relationships,
		refersTo("decision:adr-0001", "config:queue/size"),
		refersTo("decision:adr-0002", "config:queue/size"),
		refersTo("decision:adr-0003", "config:queue/size"),
		refersTo("issue:QUE-1", "config:queue/size"),
		refersTo("issue:QUE-2", "config:queue/size"))
	index.Claims = append(index.Claims,
		claim("claim:issue:QUE-1/state", core.ConfirmedFact, "Recorded state: Closed.", "issue:QUE-1"),
		claim("claim:issue:QUE-2/state", core.ConfirmedFact, "Recorded state: Open.", "issue:QUE-2"),
		claim("claim:decision:adr-0001/why", core.Unknown, "Why a queue is not recorded.", "decision:adr-0001"))
	return index
}

func contextOf(t *testing.T, index *core.Index, fold bool) *GroundedContext {
	t.Helper()
	found, failure := GroundContext(index, graphOf(t, index), ContextRequest{Question: "queue size", SeedIDs: []string{"config:queue/size"}, FoldSettled: fold})
	if failure != nil {
		t.Fatal(failure)
	}
	return found
}

func entityIDs(found *GroundedContext) []string {
	out := []string{}
	for _, entity := range found.Entities {
		out = append(out, entity.ID)
	}
	slices.Sort(out)
	return out
}

func TestAContextIsWrittenAsBeforeUnlessFoldingIsAskedFor(t *testing.T) {
	found := contextOf(t, foldContextFixture(), false)
	if found.Folded != nil {
		t.Fatalf("folded without being asked: %v", found.Folded)
	}
	same(t, "entities", entityIDs(found), []string{"config:queue/size", "decision:adr-0001", "decision:adr-0002", "decision:adr-0003", "issue:QUE-1", "issue:QUE-2"})
}

func TestFoldingKeepsEveryLiveRecordAndSummarizesTheSettled(t *testing.T) {
	found := contextOf(t, foldContextFixture(), true)
	// The current decision and the open issue stay; the replaced decisions fold together. The
	// closed issue is alone in its group, and one record is not folded.
	same(t, "entities", entityIDs(found), []string{"config:queue/size", "decision:adr-0003", "issue:QUE-1", "issue:QUE-2"})
	if len(found.Folded) != 1 {
		t.Fatalf("summaries: %+v", found.Folded)
	}
	summary := found.Folded[0]
	same(t, "covers", summary.Covers, []string{"decision:adr-0001", "decision:adr-0002"})
	same(t, "newest first", []string{summary.Settled[0].ID, summary.Settled[1].ID}, []string{"decision:adr-0002", "decision:adr-0001"})
	same(t, "the rule now", summary.Settled[1].Current, "decision:adr-0003")
	same(t, "period", []string{summary.From, summary.To}, []string{"2026-01-05", "2026-02-01"})
	// What went with them: their edges, their claims and the gap of the unknown one.
	for _, edge := range found.Relationships {
		if edge.From == "decision:adr-0001" || edge.To == "decision:adr-0001" {
			t.Errorf("an edge of a folded record stayed: %s", edge.ID)
		}
	}
	for _, claim := range found.Claims {
		if claim.SubjectIDs[0] == "decision:adr-0001" {
			t.Errorf("a claim of a folded record stayed: %s", claim.ID)
		}
	}
	for _, gap := range found.Gaps {
		if gap.RecordID == "claim:decision:adr-0001/why" {
			t.Errorf("the gap of a folded record stayed")
		}
	}
	if summary.Claims == 0 || summary.Relationships == 0 {
		t.Errorf("nothing counted as left out: %+v", summary)
	}
	// They are named by the summary, not listed as replaced, and the rules say so.
	same(t, "replaced", len(found.Replaced), 0)
	same(t, "last rule", found.AnsweringRules[len(found.AnsweringRules)-1], FoldedRule)
	if slices.Contains(found.AnsweringRules, ReplacedRule) {
		t.Errorf("the rule of replaced decisions stayed with none listed")
	}
}

func TestASettledRecordALiveOneReachesIsNotFolded(t *testing.T) {
	index := foldContextFixture()
	// The current decision cites the first one: it is in use, and the second with it is alone.
	index.Relationships = append(index.Relationships, refersTo("decision:adr-0003", "decision:adr-0001"))
	found := contextOf(t, index, true)
	same(t, "folded", len(found.Folded), 0)
	if !slices.Contains(entityIDs(found), "decision:adr-0001") {
		t.Errorf("a decision in use was folded")
	}
}

func TestClosedWorkFoldsWithWhatItIsJoinedTo(t *testing.T) {
	index := foldContextFixture()
	index.Entities = append(index.Entities, entity("issue:QUE-3", "issue", "Retry the queue", ""))
	index.Relationships = append(index.Relationships,
		refersTo("issue:QUE-3", "issue:QUE-1"),
		refersTo("issue:QUE-3", "config:queue/size"))
	index.Claims = append(index.Claims, claim("claim:issue:QUE-3/state", core.ConfirmedFact, "Recorded state: Done.", "issue:QUE-3"))
	found := contextOf(t, index, true)
	if len(found.Folded) != 2 {
		t.Fatalf("summaries: %+v", found.Folded)
	}
	issues := found.Folded[1]
	same(t, "covers", issues.Covers, []string{"issue:QUE-1", "issue:QUE-3"})
	same(t, "state", issues.Settled[0].State, "Closed")
	if slices.Contains(entityIDs(found), "issue:QUE-1") || !slices.Contains(entityIDs(found), "issue:QUE-2") {
		t.Errorf("entities: %v", entityIDs(found))
	}
}

func TestASummaryIsTheSameUntilAMemberChanges(t *testing.T) {
	first := contextOf(t, foldContextFixture(), true).Folded[0]
	again := contextOf(t, foldContextFixture(), true).Folded[0]
	same(t, "the same group", again.ID, first.ID)
	same(t, "the same signature", again.Signature, first.Signature)
	changed := foldContextFixture()
	changed.Entities[0].Name = "ADR 0001: Use a queue, renamed"
	other := contextOf(t, changed, true).Folded[0]
	if other.ID == first.ID || other.Signature == first.Signature {
		t.Errorf("a member changed and the summary did not: %s", other.ID)
	}
}

func TestWhatHoldsRecordsOfOtherDocumentsIsNotAPartOfOne(t *testing.T) {
	at := func(id, path string) core.Evidence {
		item := evidence(id, "src:project", "available")
		item.Locator.Path = path
		return item
	}
	withEvidence := func(e core.Entity, ids ...string) core.Entity { e.EvidenceIDs = ids; return e }
	index := foldContextFixture()
	index.Sources = []core.Source{{ID: "src:project", Adapter: "memory", Description: "Project", Availability: "available"}}
	index.Evidence = append(index.Evidence, at("ev:a", "docs/adr/0001.md"), at("ev:x", "docs/adr/0010.md"))
	index.Entities[0] = withEvidence(index.Entities[0], "ev:a")
	index.Entities = append(index.Entities,
		withEvidence(entity("decision:adr-0010", "decision", "ADR 0010: Keep jobs a week", ""), "ev:x"),
		entity("decision:adr-0011", "decision", "ADR 0011: Keep jobs a day", ""),
		withEvidence(entity("component:adr-0010-heading", "component", "Keep jobs a week", ""), "ev:x"),
		// A folder whose evidence lies in the document of the first decision, as a directory's does.
		withEvidence(entity("component:folder", "component", "docs/adr", ""), "ev:a"))
	part := func(from, to string) core.Relationship {
		return core.Relationship{ID: "rel:" + from + "--part_of--" + to, Type: "part_of", From: from, To: to, Assertion: assertion(core.Inference)}
	}
	index.Relationships = append(index.Relationships,
		supersedes("decision:adr-0011", "decision:adr-0010"),
		part("component:adr-0010-heading", "decision:adr-0010"),
		part("component:adr-0010-heading", "component:folder"),
		refersTo("decision:adr-0010", "config:queue/size"))
	graph := graphOf(t, index)
	found, failure := GroundContext(index, graph, ContextRequest{Question: "queue", SeedIDs: []string{"config:queue/size", "component:folder"}, FoldSettled: true})
	if failure != nil {
		t.Fatal(failure)
	}
	if len(found.Folded) != 2 {
		t.Fatalf("the two chains are one group through the folder: %+v", found.Folded)
	}
	// Groups come in the order of their first IDs.
	same(t, "the other chain", found.Folded[0].Covers, []string{"component:adr-0010-heading", "decision:adr-0010"})
	same(t, "the first chain", found.Folded[1].Covers, []string{"decision:adr-0001", "decision:adr-0002"})
	if !slices.Contains(entityIDs(found), "component:folder") {
		t.Errorf("the folder was folded as a part of a decision: %v", entityIDs(found))
	}
}
