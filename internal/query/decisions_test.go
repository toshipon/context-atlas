package query

import (
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

func supersedes(from, to string) core.Relationship {
	return core.Relationship{ID: "rel:" + from + "--supersedes--" + to, Type: "supersedes", From: from, To: to, Assertion: assertion(core.Inference)}
}

func decisionsFixture() *core.Index {
	return &core.Index{
		Entities: []core.Entity{
			entity("decision:adr-0001", "decision", "ADR 0001: Use a queue", ""),
			entity("decision:adr-0002", "decision", "ADR 0002: Use a bigger queue", ""),
			entity("decision:adr-0003", "decision", "ADR 0003: Use a log", ""),
			entity("decision:adr-0004", "decision", "ADR 0004: Undated", ""),
			entity("config:queue/size", "configuration", "size", ""),
		},
		Relationships: []core.Relationship{
			supersedes("decision:adr-0002", "decision:adr-0001"),
			supersedes("decision:adr-0003", "decision:adr-0002"),
		},
		Claims: []core.Claim{
			claim("claim:decision:adr-0001/date", core.Inference, "Recorded date: 2026-01-05.", "decision:adr-0001"),
			claim("claim:decision:adr-0002/date", core.Inference, "Recorded date: 2026-02-01.", "decision:adr-0002"),
			claim("claim:decision:adr-0003/date", core.Inference, "Recorded date: 2026-03-01.", "decision:adr-0003"),
			claim("claim:decision:adr-0001/tags", core.Inference, "Tags: queue, storage.", "decision:adr-0001"),
			claim("claim:decision:adr-0003/tags", core.Inference, "Tags: queue.", "decision:adr-0003"),
			claim("claim:decision:adr-0004/tags", core.Inference, "Tags: storage.", "decision:adr-0004"),
		},
	}
}

func ids(entries []DecisionEntry) []string {
	out := []string{}
	for _, entry := range entries {
		out = append(out, entry.Entity.ID)
	}
	return out
}

func TestDecisionsNewestFirst(t *testing.T) {
	graph := graphOf(t, decisionsFixture())
	all, failure := Decisions(graph, DecisionsRequest{})
	if failure != nil {
		t.Fatal(failure)
	}
	// Newest first; a record without a date after every dated one.
	same(t, "order", ids(all), []string{"decision:adr-0003", "decision:adr-0002", "decision:adr-0001", "decision:adr-0004"})
	first := all[2]
	same(t, "date", first.Date, "2026-01-05")
	same(t, "tags", first.Tags, []string{"queue", "storage"})
	same(t, "superseded by", first.SupersededBy, []string{"decision:adr-0002"})
	// What is the rule now: the end of the chain of replacements.
	same(t, "current", first.Current, "decision:adr-0003")
	same(t, "the current one", all[0].Current, "")
	same(t, "what it supersedes", all[0].Supersedes, []string{"decision:adr-0002"})
}

func TestDecisionsByTagAndDate(t *testing.T) {
	graph := graphOf(t, decisionsFixture())
	tagged, _ := Decisions(graph, DecisionsRequest{Tags: []string{"Queue"}})
	same(t, "tagged queue", ids(tagged), []string{"decision:adr-0003", "decision:adr-0001"})
	both, _ := Decisions(graph, DecisionsRequest{Tags: []string{"queue", "storage"}})
	same(t, "tagged queue and storage", ids(both), []string{"decision:adr-0001"})
	since, _ := Decisions(graph, DecisionsRequest{Since: "2026-02-01"})
	same(t, "since", ids(since), []string{"decision:adr-0003", "decision:adr-0002"})
	if _, failure := Decisions(graph, DecisionsRequest{Since: "February"}); failure == nil || failure.Code != "invalid_request" {
		t.Errorf("a date that is not one: %+v", failure)
	}
}

func TestWhichDecisionsOfASetAreReplaced(t *testing.T) {
	graph := graphOf(t, decisionsFixture())
	replaced := Replaced(graph, []string{"config:queue/size", "decision:adr-0003", "decision:adr-0001"})
	same(t, "replaced", ids(replaced), []string{"decision:adr-0001"})
	same(t, "by", replaced[0].SupersededBy, []string{"decision:adr-0002"})
	same(t, "now", replaced[0].Current, "decision:adr-0003")
}

func TestACycleOfReplacementsHasNoCurrentRule(t *testing.T) {
	index := decisionsFixture()
	index.Relationships = append(index.Relationships, supersedes("decision:adr-0001", "decision:adr-0003"))
	graph := graphOf(t, index)
	all, _ := Decisions(graph, DecisionsRequest{})
	for _, entry := range all {
		if entry.Current != "" {
			t.Errorf("%s: current %s in a cycle", entry.Entity.ID, entry.Current)
		}
	}
}

func TestTheTagsOfAnEntity(t *testing.T) {
	graph := graphOf(t, decisionsFixture())
	same(t, "tags", TagsOf(graph, "decision:adr-0004"), []string{"storage"})
	same(t, "none", TagsOf(graph, "config:queue/size"), []string(nil))
}

func TestSearchByTag(t *testing.T) {
	found, failure := SearchIndex(decisionsFixture(), SearchRequest{Query: "queue", Tags: []string{"Storage"}})
	if failure != nil {
		t.Fatal(failure)
	}
	var got []string
	for _, hit := range found.Hits {
		got = append(got, hit.Entity.ID)
	}
	same(t, "hits", got, []string{"decision:adr-0001"})
}
