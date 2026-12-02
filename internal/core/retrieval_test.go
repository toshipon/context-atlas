package core

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

func graphOf(t *testing.T, index Index) *Graph {
	t.Helper()
	graph, issues := BuildGraph(&index, mustRegistry())
	if issues != nil {
		t.Fatalf("does not build: %v", issues)
	}
	return graph
}

func limits(pairs ...any) jsonx.Object {
	out := jsonx.Object{}
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, jsonx.Member{Key: pairs[i].(string), Value: float64(pairs[i+1].(int))})
	}
	return out
}

func retrieve(t *testing.T, graph *Graph, request RetrievalRequest) *ContextBundle {
	t.Helper()
	context, failure := RetrieveContext(graph, request)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	return context
}

func sorted(values []string) []string {
	out := append([]string{}, values...)
	sort.Strings(out)
	return out
}

func evidenceIDs(items []*ResolvedEvidence) []string {
	out := []string{}
	for _, item := range items {
		out = append(out, item.Record.ID)
	}
	return out
}

// a - b - c - d - e in a line, plus x hanging off b. Edge directions alternate on purpose.
func lineIndex() Index {
	confirmed := func(status string, evidenceIDs ...string) func(*Assertion) {
		return func(a *Assertion) { a.Status, a.EvidenceIDs = status, evidenceIDs }
	}
	a := testEntity("a")
	confirmed(ConfirmedFact, "ev:1")(&a.Assertion)
	ab := testRelationship("a", "b")
	confirmed(ConfirmedFact, "ev:2")(&ab.Assertion)
	claimA := testClaim("claim:a", "a")
	confirmed(ConfirmedDecision, "ev:3")(&claimA.Assertion)
	return Index{
		Sources:       []Source{testSource("src:repo")},
		Evidence:      []Evidence{testEvidence("ev:1"), testEvidence("ev:2"), testEvidence("ev:3")},
		Entities:      []Entity{a, testEntity("b"), testEntity("c"), testEntity("d"), testEntity("e"), testEntity("x")},
		Relationships: []Relationship{ab, testRelationship("c", "b"), testRelationship("c", "d"), testRelationship("e", "d"), testRelationship("x", "b")},
		Claims:        []Claim{claimA, testClaim("claim:ab", "a", "b"), testClaim("claim:e", "e")},
	}
}

func TestRetrieveContextTraversal(t *testing.T) {
	line := graphOf(t, lineIndex())

	context := retrieve(t, line, RetrievalRequest{SeedIDs: []string{"a"}, Limits: limits("maxDepth", 0)})
	same(t, "only the seed at depth 0", entityIDs(context.Entities), []string{"a"})
	same(t, "its claims", claimIDs(context.Claims), []string{"claim:a", "claim:ab"})
	same(t, "no edges", edgeIDs(context.Relationships), []string{})
	same(t, "the limit it hit", context.Truncation.LimitsHit, []string{"maxDepth"})
	same(t, "what lies beyond", context.Truncation.Frontier, []string{"b"})

	context = retrieve(t, line, RetrievalRequest{SeedIDs: []string{"b"}, Limits: limits("maxDepth", 1)})
	same(t, "both directions, nearest first", entityIDs(context.Entities), []string{"b", "a", "c", "x"})
	same(t, "edges", edgeIDs(context.Relationships), []string{"rel:a--b", "rel:c--b", "rel:x--b"})
	same(t, "frontier", context.Truncation.Frontier, []string{"d"})
	if context.Usage.Depth != 1 {
		t.Errorf("depth = %d", context.Usage.Depth)
	}

	context = retrieve(t, line, RetrievalRequest{SeedIDs: []string{"a"}, Limits: limits("maxDepth", 8)})
	same(t, "everything reachable", sorted(entityIDs(context.Entities)), []string{"a", "b", "c", "d", "e", "x"})
	if len(context.Relationships) != 5 || len(context.Claims) != 3 {
		t.Errorf("%d edges and %d claims", len(context.Relationships), len(context.Claims))
	}
	same(t, "no truncation", context.Truncation, Truncation{LimitsHit: []string{}, Frontier: []string{}, OmittedEvidenceIDs: []string{}})

	context = retrieve(t, line, RetrievalRequest{SeedIDs: []string{"a"}})
	same(t, "default limits", context.Limits, RetrievalLimits{MaxDepth: 2, MaxEntities: 50, MaxEvidence: 60, MaxTokens: 8000})
	same(t, "entities within the defaults", entityIDs(context.Entities), []string{"a", "b", "c", "x"})

	reversedIndex := lineIndex()
	for i, j := 0, len(reversedIndex.Entities)-1; i < j; i, j = i+1, j-1 {
		reversedIndex.Entities[i], reversedIndex.Entities[j] = reversedIndex.Entities[j], reversedIndex.Entities[i]
	}
	for i, j := 0, len(reversedIndex.Relationships)-1; i < j; i, j = i+1, j-1 {
		reversedIndex.Relationships[i], reversedIndex.Relationships[j] = reversedIndex.Relationships[j], reversedIndex.Relationships[i]
	}
	reversedIndex.Claims[0], reversedIndex.Claims[2] = reversedIndex.Claims[2], reversedIndex.Claims[0]
	request := RetrievalRequest{SeedIDs: []string{"c"}, Limits: limits("maxDepth", 2, "maxEntities", 4)}
	if !reflect.DeepEqual(retrieve(t, graphOf(t, reversedIndex), request), retrieve(t, line, request)) {
		t.Error("the result depends on the order of records in the index")
	}
}

func TestRetrieveContextDirection(t *testing.T) {
	// app -> lib -> base, and docs -> lib. `tool` uses nothing and nothing uses it.
	graph := graphOf(t, Index{
		Entities: []Entity{testEntity("app"), testEntity("base"), testEntity("docs"), testEntity("lib"), testEntity("tool")},
		Relationships: []Relationship{
			testRelationship("app", "lib"),
			testRelationship("lib", "base"),
			edit(testRelationship("docs", "lib"), func(r *Relationship) { r.Type = "references" }),
		},
	})
	walk := func(seed, direction string, depth int) *ContextBundle {
		request := RetrievalRequest{SeedIDs: []string{seed}, Direction: direction}
		if depth >= 0 {
			request.Limits = limits("maxDepth", depth)
		}
		return retrieve(t, graph, request)
	}

	context := walk("lib", "", 3)
	if context.Direction != DirectionBoth {
		t.Errorf("direction = %s", context.Direction)
	}
	same(t, "both ways by default", sorted(entityIDs(context.Entities)), []string{"app", "base", "docs", "lib"})

	context = walk("base", DirectionIncoming, 3)
	same(t, "what depends on it, transitively", entityIDs(context.Entities), []string{"base", "lib", "app", "docs"})
	same(t, "its edges", sorted(edgeIDs(context.Relationships)), []string{"rel:app--lib", "rel:docs--lib", "rel:lib--base"})
	if context.Direction != DirectionIncoming || len(context.Truncation.LimitsHit) != 0 || len(context.Truncation.Frontier) != 0 {
		t.Errorf("truncation = %+v", context.Truncation)
	}

	same(t, "what it depends on, transitively", entityIDs(walk("app", DirectionOutgoing, 3).Entities), []string{"app", "lib", "base"})
	same(t, "no reaching back, incoming", sorted(entityIDs(walk("lib", DirectionIncoming, 3).Entities)), []string{"app", "docs", "lib"})
	same(t, "no reaching back, outgoing", entityIDs(walk("lib", DirectionOutgoing, 3).Entities), []string{"lib", "base"})

	context = walk("base", DirectionIncoming, 1)
	same(t, "one step", entityIDs(context.Entities), []string{"base", "lib"})
	same(t, "limit", context.Truncation.LimitsHit, []string{"maxDepth"})
	same(t, "frontier lies further in the direction of the walk", sorted(context.Truncation.Frontier), []string{"app", "docs"})

	context = walk("app", DirectionIncoming, -1)
	same(t, "only the seed when nothing lies in that direction", entityIDs(context.Entities), []string{"app"})
	if len(context.Truncation.LimitsHit) != 0 || len(context.Truncation.Frontier) != 0 {
		t.Errorf("truncation = %+v", context.Truncation)
	}

	if _, failure := RetrieveContext(graph, RetrievalRequest{SeedIDs: []string{"app"}, Direction: "sideways"}); failure == nil || failure.Code != "invalid_request" {
		t.Errorf("a direction it does not know: %v", failure)
	}
}

// A walk told which edges to follow follows those and no other (ADR 0107): here the edges that end at
// what it took in, but not from a document, and the edge that leaves `tool` for `base`.
func TestRetrieveContextFollowsTheEdgesItIsTold(t *testing.T) {
	graph := graphOf(t, Index{
		Entities: []Entity{testEntity("app"), testEntity("base"), testEntity("docs"), testEntity("lib"), testEntity("notes"), testEntity("tool")},
		Relationships: []Relationship{
			testRelationship("app", "lib"),
			testRelationship("lib", "base"),
			testRelationship("tool", "app"),
			edit(testRelationship("docs", "lib"), func(r *Relationship) { r.Type = "references" }),
			edit(testRelationship("notes", "docs"), func(r *Relationship) { r.Type = "references" }),
		},
	})
	follows := func(at *Entity, edge *Relationship) bool {
		return edge.To == at.ID && at.ID != "docs"
	}
	context := retrieve(t, graph, RetrievalRequest{SeedIDs: []string{"base"}, Follows: follows, Limits: limits("maxDepth", 8)})
	same(t, "what depends on it, not past the document", sorted(entityIDs(context.Entities)), []string{"app", "base", "docs", "lib", "tool"})
	context = retrieve(t, graph, RetrievalRequest{SeedIDs: []string{"docs"}, Follows: func(at *Entity, edge *Relationship) bool { return edge.To == at.ID }})
	same(t, "a seed is walked from", sorted(entityIDs(context.Entities)), []string{"docs", "notes"})
}

func TestRetrieveContextLimits(t *testing.T) {
	line := graphOf(t, lineIndex())

	context := retrieve(t, line, RetrievalRequest{SeedIDs: []string{"b"}, Limits: limits("maxDepth", 8, "maxEntities", 2)})
	same(t, "stops at maxEntities", entityIDs(context.Entities), []string{"b", "a"})
	same(t, "limit", context.Truncation.LimitsHit, []string{"maxEntities"})
	same(t, "the rest of the queue is the frontier", context.Truncation.Frontier, []string{"c", "x"})

	context = retrieve(t, line, RetrievalRequest{SeedIDs: []string{"a"}, Limits: limits("maxDepth", 8, "maxEvidence", 2)})
	same(t, "stops at maxEvidence", evidenceIDs(context.Evidence), []string{"ev:1", "ev:3"})
	same(t, "limit", context.Truncation.LimitsHit, []string{"maxEvidence"})
	same(t, "the evidence it left out", context.Truncation.OmittedEvidenceIDs, []string{"ev:2"})

	for _, maxTokens := range []int{1, 60, 150, 400, 900, 2000} {
		context := retrieve(t, line, RetrievalRequest{SeedIDs: []string{"a"}, Limits: limits("maxDepth", 8, "maxTokens", maxTokens)})
		if context.Usage.EstimatedTokens > maxTokens {
			t.Errorf("a budget of %d is exceeded: %d", maxTokens, context.Usage.EstimatedTokens)
		}
		everything := len(context.Entities) == 6 && len(context.Evidence) == 3
		if hit := strings.Contains(strings.Join(context.Truncation.LimitsHit, " "), "maxTokens"); hit == everything {
			t.Errorf("a budget of %d: everything = %v, limit hit = %v", maxTokens, everything, hit)
		}
	}

	// The least a context holds is its first seed with where it comes from, without its claims
	// and its edges (ADR 0098); when even that does not fit, it says what it would cost.
	alone := EstimateTokens(line.Entity("a")) + EstimateTokens(line.Evidence("ev:1").Record)
	context = retrieve(t, line, RetrievalRequest{SeedIDs: []string{"a"}, Limits: limits("maxTokens", alone)})
	same(t, "the seed alone", entityIDs(context.Entities), []string{"a"})
	same(t, "with its evidence", evidenceIDs(context.Evidence), []string{"ev:1"})
	same(t, "without its claims", claimIDs(context.Claims), []string{})
	same(t, "limit", context.Truncation.LimitsHit, []string{"maxTokens"})
	same(t, "the seed again, for its claims", context.Truncation.Frontier, []string{"a"})
	same(t, "what it cost", context.Usage.EstimatedTokens, alone)
	same(t, "nothing needed beyond the budget", context.Truncation.MinimumTokens, 0)
	claimA := EstimateTokens(line.ClaimsAbout("a")[0]) + EstimateTokens(line.Evidence("ev:3").Record)
	context = retrieve(t, line, RetrievalRequest{SeedIDs: []string{"a"}, Limits: limits("maxTokens", alone+claimA)})
	same(t, "the claims of the seed that fit", claimIDs(context.Claims), []string{line.ClaimsAbout("a")[0].ID})
	same(t, "and their evidence", evidenceIDs(context.Evidence), []string{"ev:1", "ev:3"})

	context = retrieve(t, line, RetrievalRequest{SeedIDs: []string{"a"}, Limits: limits("maxTokens", 1)})
	same(t, "nothing when even the seed does not fit", entityIDs(context.Entities), []string{})
	same(t, "limit", context.Truncation.LimitsHit, []string{"maxTokens"})
	same(t, "frontier", context.Truncation.Frontier, []string{"a"})
	same(t, "the least it needs", context.Truncation.MinimumTokens, alone)

	seen := map[string]bool{}
	seedIDs := []string{"a"}
	for round := 0; len(seedIDs) > 0 && round < 10; round++ {
		context := retrieve(t, line, RetrievalRequest{SeedIDs: seedIDs, Limits: limits("maxDepth", 1, "maxEntities", 2)})
		for _, id := range entityIDs(context.Entities) {
			seen[id] = true
		}
		seedIDs = nil
		for _, id := range context.Truncation.Frontier {
			if !seen[id] {
				seedIDs = append(seedIDs, id)
			}
		}
	}
	if len(seen) != 6 {
		t.Errorf("expanding from the frontier covered %v", seen)
	}
}

func TestRetrieveContextGaps(t *testing.T) {
	claim := func(id, status string, evidenceIDs ...string) Claim {
		return edit(testClaim(id, "a"), func(c *Claim) { c.Status, c.EvidenceIDs = status, evidenceIDs })
	}
	graph := graphOf(t, Index{
		Sources:  []Source{testSource("src:repo"), wikiSource()},
		Evidence: []Evidence{testEvidence("ev:ok"), staleEvidence(), wikiEvidence()},
		Entities: []Entity{testEntity("a")},
		Claims: []Claim{
			claim("c:conflict", Conflict, "ev:ok", "ev:stale"),
			claim("c:fact", ConfirmedFact, "ev:ok"),
			claim("c:lost", ConfirmedFact, "ev:wiki"),
			claim("c:unknown", Unknown),
		},
	})
	same(t, "unknowns, conflicts, unsupported records and unusable evidence",
		retrieve(t, graph, RetrievalRequest{SeedIDs: []string{"a"}}).Gaps,
		[]Gap{
			{"conflict", "c:conflict"},
			{"insufficient_evidence", "c:conflict"},
			{"insufficient_evidence", "c:lost"},
			{"unknown", "c:unknown"},
			{"stale_evidence", "ev:stale"},
			{"inaccessible_evidence", "ev:wiki"},
		})
	context := retrieve(t, graph, RetrievalRequest{SeedIDs: []string{"a"}, Limits: limits("maxEvidence", 1)})
	same(t, "evidence within the limit", evidenceIDs(context.Evidence), []string{"ev:ok"})
	found := false
	for _, gap := range context.Gaps {
		found = found || gap == Gap{"inaccessible_evidence", "ev:wiki"}
	}
	if !found {
		t.Error("unusable evidence that the limit left out is not reported")
	}
}

func TestRetrieveContextRequestValidation(t *testing.T) {
	line := graphOf(t, lineIndex())
	if _, failure := RetrieveContext(line, RetrievalRequest{SeedIDs: []string{"a", "ghost"}}); failure == nil || failure.Code != "unknown_seed" || !strings.Contains(failure.Message, "ghost") {
		t.Errorf("seeds that are not in the graph: %v", failure)
	}
	for name, request := range map[string]RetrievalRequest{
		"an empty seed list":               {SeedIDs: []string{}},
		"depth beyond the hard maximum":    {SeedIDs: []string{"a"}, Limits: limits("maxDepth", 9)},
		"entities beyond the hard maximum": {SeedIDs: []string{"a"}, Limits: limits("maxEntities", 501)},
		"evidence beyond the hard maximum": {SeedIDs: []string{"a"}, Limits: limits("maxEvidence", 201)},
		"tokens beyond the hard maximum":   {SeedIDs: []string{"a"}, Limits: limits("maxTokens", 200_001)},
		"a negative depth":                 {SeedIDs: []string{"a"}, Limits: limits("maxDepth", -1)},
		"a limit it does not have":         {SeedIDs: []string{"a"}, Limits: limits("depth", 3)},
	} {
		if _, failure := RetrieveContext(line, request); failure == nil || failure.Code != "invalid_request" {
			t.Errorf("%s: %v", name, failure)
		}
	}
	_, failure := RetrieveContext(line, RetrievalRequest{SeedIDs: []string{"a"}, Limits: limits("maxDepth", 9, "maxTokens", 0)})
	if want := "✖ Too big: expected number to be <=8\n  → at limits.maxDepth\n✖ Too small: expected number to be >=1\n  → at limits.maxTokens"; failure == nil || failure.Message != want {
		t.Errorf("message = %v", failure)
	}
}

func TestGapsOf(t *testing.T) {
	index := Index{
		Sources: []Source{testSource("src:repo"), wikiSource()},
		Evidence: []Evidence{
			testEvidence("ev:ok"), staleEvidence(),
			edit(testEvidence("ev:unused"), func(e *Evidence) { e.Availability = "stale" }),
			wikiEvidence(),
		},
		Entities: []Entity{
			edit(testEntity("a"), func(e *Entity) { e.Status, e.EvidenceIDs = ConfirmedFact, []string{"ev:wiki"} }),
			testEntity("b"),
		},
		Relationships: []Relationship{
			edit(testRelationship("a", "b"), func(r *Relationship) { r.Status, r.EvidenceIDs = Conflict, []string{"ev:ok", "ev:stale"} }),
		},
		Claims: []Claim{edit(testClaim("c:unknown", "b"), func(c *Claim) { c.Status = Unknown })},
	}
	graph := graphOf(t, index)
	a, b := &index.Entities[0], &index.Entities[1]

	same(t, "the gap rule for the records given, records first, then their evidence",
		GapsOf(graph, []Record{a, b, &index.Relationships[0], &index.Claims[0]}),
		[]Gap{
			{"insufficient_evidence", "a"},
			{"conflict", "rel:a--b"},
			{"insufficient_evidence", "rel:a--b"},
			{"unknown", "c:unknown"},
			{"inaccessible_evidence", "ev:wiki"},
			{"stale_evidence", "ev:stale"},
		})

	same(t, "each piece of evidence once, and none that no given record cites",
		GapsOf(graph, []Record{a, a}),
		[]Gap{
			{"insufficient_evidence", "a"},
			{"insufficient_evidence", "a"},
			{"inaccessible_evidence", "ev:wiki"},
		})
	same(t, "no records", GapsOf(graph, nil), []Gap{})

	context := retrieve(t, graph, RetrievalRequest{SeedIDs: []string{"a"}})
	included := []Record{}
	ids := []string{}
	for _, entity := range context.Entities {
		included = append(included, entity)
	}
	for _, claim := range context.Claims {
		included = append(included, claim)
	}
	for _, edge := range context.Relationships {
		included = append(included, edge)
	}
	for _, record := range included {
		ids = append(ids, record.RecordID())
	}
	same(t, "what retrieval includes", ids, []string{"a", "b", "c:unknown", "rel:a--b"})
	same(t, "what retrieval reports is the gap rule for what it includes", context.Gaps, GapsOf(graph, included))
}

// A context says where what it holds comes from. A record is taken in together with the
// evidence it cites, at one cost, so that the budget is not spent on records whose evidence
// then has no room.
func TestAContextHasRoomForTheEvidenceOfWhatItHolds(t *testing.T) {
	// A hub with thirty spokes, each with evidence of its own, and an edge with its own too.
	index := Index{Sources: []Source{testSource("src:repo")}, Entities: []Entity{testEntity("hub")}}
	for i := 0; i < 30; i++ {
		id := "s" + string(rune('a'+i/10)) + string(rune('0'+i%10))
		spoke := testEntity(id)
		spoke.Status, spoke.EvidenceIDs = ConfirmedFact, []string{"ev:" + id}
		edge := testRelationship("hub", id)
		edge.Status, edge.EvidenceIDs = ConfirmedFact, []string{"ev:edge-" + id}
		index.Entities = append(index.Entities, spoke)
		index.Relationships = append(index.Relationships, edge)
		index.Evidence = append(index.Evidence, testEvidence("ev:"+id), testEvidence("ev:edge-"+id))
	}
	graph := graphOf(t, index)
	cited := func(context *ContextBundle) []string {
		ids := []string{}
		for _, entity := range context.Entities {
			ids = append(ids, entity.EvidenceIDs...)
		}
		for _, edge := range context.Relationships {
			ids = append(ids, edge.EvidenceIDs...)
		}
		return sorted(ids)
	}

	for _, maxTokens := range []int{600, 1500, 4000, 7000} {
		context := retrieve(t, graph, RetrievalRequest{SeedIDs: []string{"hub"}, Limits: limits("maxEntities", 500, "maxEvidence", 200, "maxTokens", maxTokens)})
		if len(context.Entities) < 2 || len(context.Entities) == 31 {
			t.Fatalf("a budget of %d holds %d entities: the test shows nothing", maxTokens, len(context.Entities))
		}
		same(t, "every piece of evidence that what is held cites", sorted(evidenceIDs(context.Evidence)), cited(context))
		same(t, "nothing is left out for want of room", context.Truncation.OmittedEvidenceIDs, []string{})
		same(t, "the walk was cut for size", context.Truncation.LimitsHit, []string{"maxTokens"})
		if context.Usage.EstimatedTokens > maxTokens {
			t.Errorf("a budget of %d is exceeded: %d", maxTokens, context.Usage.EstimatedTokens)
		}
	}

	// The count of evidence is a limit of its own: beyond it, records are still taken in, and
	// the evidence that was left out is named.
	context := retrieve(t, graph, RetrievalRequest{SeedIDs: []string{"hub"}, Limits: limits("maxEntities", 500, "maxEvidence", 5, "maxTokens", 200000)})
	if len(context.Entities) != 31 || len(context.Evidence) != 5 || len(context.Truncation.OmittedEvidenceIDs) != 55 {
		t.Errorf("%d entities, %d evidence, %d left out", len(context.Entities), len(context.Evidence), len(context.Truncation.OmittedEvidenceIDs))
	}
	same(t, "the limit that was hit", context.Truncation.LimitsHit, []string{"maxEvidence"})
	same(t, "the first evidence in the order of the walk", evidenceIDs(context.Evidence), []string{"ev:sa0", "ev:edge-sa0", "ev:sa1", "ev:edge-sa1", "ev:sa2"})
}
