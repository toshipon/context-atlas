package query

import (
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

func confirmed(status string, evidenceIDs ...string) core.Assertion {
	out := assertion(status, evidenceIDs...)
	out.AssertedBy = core.Asserter{Kind: "extractor", ID: "tester"}
	return out
}

// An index with one record of every standing a question could be tempted to use.
func quizFixture() *core.Index {
	source := core.Source{ID: "src:a", Adapter: "memory", Description: "A", Availability: "available"}
	return &core.Index{
		Sources: []core.Source{source},
		Evidence: []core.Evidence{
			evidence("ev:fresh", "src:a", "available"),
			evidence("ev:other", "src:a", "available"),
			evidence("ev:stale", "src:a", "stale"),
			evidence("ev:gone", "src:a", "inaccessible"),
		},
		Entities: []core.Entity{
			{ID: "component:api", Type: "component", Name: "orders-api", Description: "Handles requests.", Assertion: confirmed(core.ConfirmedFact, "ev:fresh")},
			{ID: "component:db", Type: "component", Name: "orders-db", Description: "Stores orders.", Assertion: confirmed(core.ConfirmedFact, "ev:stale")},
			{ID: "component:guess", Type: "component", Name: "cache", Description: "Probably a cache.", Assertion: assertion(core.Inference)},
			{ID: "decision:one", Type: "decision", Name: "ADR 1", Description: "Keep 14 days.", Assertion: confirmed(core.ConfirmedDecision, "ev:other")},
		},
		Relationships: []core.Relationship{
			{ID: "rel:api-db", Type: "depends_on", From: "component:api", To: "component:db", Assertion: confirmed(core.ConfirmedFact, "ev:fresh")},
			{ID: "rel:api-guess", Type: "depends_on", From: "component:api", To: "component:guess", Assertion: assertion(core.Inference, "ev:fresh")},
		},
		Claims: []core.Claim{
			{ID: "claim:fact", SubjectIDs: []string{"component:api"}, Statement: "The API listens on port 8080.", Assertion: confirmed(core.ConfirmedFact, "ev:fresh", "ev:other")},
			{ID: "claim:gone", SubjectIDs: []string{"component:api"}, Statement: "The API has two replicas.", Assertion: confirmed(core.ConfirmedFact, "ev:gone")},
			{ID: "claim:why", SubjectIDs: []string{"decision:one"}, Statement: "Why 14 days is not recorded.", Assertion: assertion(core.Unknown)},
			{ID: "claim:plan", SubjectIDs: []string{"component:api"}, Statement: "Move the API to another region.", Assertion: assertion(core.Proposal)},
			{ID: "claim:split", SubjectIDs: []string{"component:db"}, Statement: "Retention is 7 or 14 days.", Assertion: assertion(core.Conflict, "ev:fresh", "ev:other")},
			{ID: "claim:decided", SubjectIDs: []string{"decision:one"}, Statement: "Backups are kept for 14 days.", Assertion: confirmed(core.ConfirmedDecision, "ev:other")},
		},
	}
}

func material(t *testing.T, request QuizMaterialRequest) *QuizMaterial {
	t.Helper()
	index := quizFixture()
	found, failure := QuizMaterialOf(index, graphOf(t, index), request)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	return found
}

func idsOf[T any](records []T, idOf func(T) string) []string {
	out := []string{}
	for _, record := range records {
		out = append(out, idOf(record))
	}
	return out
}

func TestQuizMaterialIsOnlyWhatIsConfirmedAndCanBeChecked(t *testing.T) {
	found := material(t, QuizMaterialRequest{})
	same(t, "entities", idsOf(found.Entities, func(e *core.Entity) string { return e.ID }), []string{"component:api", "decision:one"})
	same(t, "relationships", idsOf(found.Relationships, func(r *core.Relationship) string { return r.ID }), []string{"rel:api-db"})
	same(t, "claims", idsOf(found.Claims, func(c *core.Claim) string { return c.ID }), []string{"claim:decided", "claim:fact"})
	// Where to check each record, and nothing else.
	same(t, "evidence", idsOf(found.Evidence, func(e EvidenceReference) string { return e.ID }), []string{"ev:fresh", "ev:other"})
	same(t, "eligible", found.Eligible, QuizCounts{Entities: 2, Relationships: 1, Claims: 2})
	// Everything left out is counted by why, so that "no material" is never read as "nothing
	// is known".
	same(t, "excluded", found.Excluded, map[string]int{
		core.Inference: 2, core.Unknown: 1, core.Proposal: 1, core.Conflict: 1, "insufficient_evidence": 2,
	})
	same(t, "truncated", found.Truncated, false)
	for _, record := range found.Claims {
		if record.Status != core.ConfirmedFact && record.Status != core.ConfirmedDecision {
			t.Errorf("%s has the status %s", record.ID, record.Status)
		}
	}
}

func TestQuizMaterialAboutSomeEntities(t *testing.T) {
	found := material(t, QuizMaterialRequest{EntityIDs: []string{"decision:one"}})
	same(t, "entities", idsOf(found.Entities, func(e *core.Entity) string { return e.ID }), []string{"decision:one"})
	same(t, "relationships", len(found.Relationships), 0)
	same(t, "claims", idsOf(found.Claims, func(c *core.Claim) string { return c.ID }), []string{"claim:decided"})
	same(t, "excluded", found.Excluded, map[string]int{core.Unknown: 1})

	// An entity that is itself left out still has material about it: what is confirmed of it.
	found = material(t, QuizMaterialRequest{EntityIDs: []string{"component:db"}})
	same(t, "entities", len(found.Entities), 0)
	same(t, "relationships", idsOf(found.Relationships, func(r *core.Relationship) string { return r.ID }), []string{"rel:api-db"})
	same(t, "excluded", found.Excluded, map[string]int{core.Conflict: 1, "insufficient_evidence": 1})
}

func TestQuizMaterialIsBoundedAndSaysWhenItWasCut(t *testing.T) {
	one := 1.0
	found := material(t, QuizMaterialRequest{Limit: &one})
	same(t, "entities", idsOf(found.Entities, func(e *core.Entity) string { return e.ID }), []string{"component:api"})
	same(t, "claims", idsOf(found.Claims, func(c *core.Claim) string { return c.ID }), []string{"claim:decided"})
	same(t, "eligible", found.Eligible, QuizCounts{Entities: 2, Relationships: 1, Claims: 2})
	same(t, "truncated", found.Truncated, true)
	// Only the evidence of what is listed.
	same(t, "evidence", idsOf(found.Evidence, func(e EvidenceReference) string { return e.ID }), []string{"ev:fresh", "ev:other"})
}

func TestQuizMaterialRefusesWhatItCannotAnswer(t *testing.T) {
	index := quizFixture()
	graph := graphOf(t, index)
	zero, many := 0.0, 1000.0
	for name, check := range map[string]struct {
		request QuizMaterialRequest
		code    string
	}{
		"an entity that is not there": {QuizMaterialRequest{EntityIDs: []string{"component:zzz"}}, "unknown_entity"},
		"an ID that is not an ID":     {QuizMaterialRequest{EntityIDs: []string{"../x"}}, "invalid_request"},
		"no records at all":           {QuizMaterialRequest{Limit: &zero}, "invalid_request"},
		"more than the maximum":       {QuizMaterialRequest{Limit: &many}, "invalid_request"},
	} {
		if _, failure := QuizMaterialOf(index, graph, check.request); failure == nil || failure.Code != check.code {
			t.Errorf("%s: %v", name, failure)
		}
	}
}

func TestQuizMaterialAsJSON(t *testing.T) {
	found := material(t, QuizMaterialRequest{EntityIDs: []string{"decision:one"}})
	document := found.JSON().(jsonx.Object)
	keys := []string{}
	for _, member := range document {
		keys = append(keys, member.Key)
	}
	same(t, "keys", keys, []string{"entityIds", "entities", "relationships", "claims", "evidence", "eligible", "excluded", "truncated"})
	same(t, "excluded", jsonx.Stringify(mustGet(document, "excluded"), 0), `{"unknown":1}`)
	same(t, "eligible", jsonx.Stringify(mustGet(document, "eligible"), 0), `{"entities":1,"relationships":0,"claims":1}`)
	// A locator, never the hash a reader has no use for and never the text.
	same(t, "evidence", jsonx.Stringify(mustGet(document, "evidence"), 0),
		`[{"id":"ev:other","locator":{"sourceId":"src:a","path":"docs/notes.md","lines":{"start":2,"end":3}},"revision":"r1","summary":"A note","availability":"available"}]`)
}

func mustGet(object jsonx.Object, key string) any {
	value, _ := object.Get(key)
	return value
}
