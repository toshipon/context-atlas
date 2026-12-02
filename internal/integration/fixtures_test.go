// Package integration holds the tests that cross packages: the fixtures, what the extractors
// find in them, and parity with the reference implementation.
package integration

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/sourcefs"
	"github.com/toshipon/context-atlas/internal/storage"
)

const examples = "../../examples"

type fixture struct {
	domain    *core.DomainDefinition
	index     *core.Index
	indexText string
	graph     *core.Graph
	// Adapter over the fixture's source directory.
	sourceAdapter *sourcefs.Adapter
}

func readText(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return jstext.BufferToString(data)
}

// loadFixture loads a fixture the way a real run would: validate the domain, load the index,
// build.
func loadFixture(t *testing.T, name, repositorySourceID string) *fixture {
	t.Helper()
	directory := filepath.Join(examples, name)
	groundTruth := filepath.Join(directory, "ground-truth")
	value, err := jsonx.Parse(readText(t, filepath.Join(directory, "domain.json")))
	if err != nil {
		t.Fatal(err)
	}
	domain, failure := core.ParseDomainDefinition(value)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	index, failure, err := storage.LoadIndex(groundTruth)
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	registry, failure := core.NewTypeRegistry([]*core.DomainDefinition{domain})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal(issues)
	}
	adapter, err := sourcefs.New(sourcefs.Options{SourceID: repositorySourceID, Root: filepath.Join(directory, "source"), Revision: "fixture-1"})
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{
		domain:        domain,
		index:         index,
		indexText:     readText(t, filepath.Join(groundTruth, storage.IndexFileName)),
		graph:         graph,
		sourceAdapter: adapter,
	}
}

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %v\nwant %v", name, got, want)
	}
}

func limits(pairs ...any) jsonx.Object {
	out := jsonx.Object{}
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, jsonx.Member{Key: pairs[i].(string), Value: float64(pairs[i+1].(int))})
	}
	return out
}

func entityIDs(entities []*core.Entity) []string {
	out := []string{}
	for _, entity := range entities {
		out = append(out, entity.ID)
	}
	return out
}

// Every fixture passes this same suite through the same core code. Adding a domain means adding
// a row here and files under examples/; nothing in core changes (ADR 0006). This is M8.
func TestFixtureContract(t *testing.T) {
	for _, row := range []struct {
		name, repositorySourceID, seedID string
		resourceIDs                      []string
	}{
		{"synthetic-aws-project", "src:orders-repo", "config:infra/aws_db_instance.orders/backup_retention_period",
			[]string{"resource:infra/aws_db_instance.orders", "resource:infra/aws_ecs_service.api", "resource:infra/aws_security_group.db"}},
		{"synthetic-research-project", "src:study-folder", "project:sleep-memory", []string{"dataset:sleep-recall-v1"}},
		{"synthetic-code-project", "src:inventory-repo", "package:inventory", []string{}},
	} {
		t.Run(row.name, func(t *testing.T) {
			fixture := loadFixture(t, row.name, row.repositorySourceID)

			// The ground truth was written by the reference implementation's serializer.
			if text, err := core.SerializeIndex(fixture.index); err != nil || text != fixture.indexText {
				t.Errorf("is not stored in the canonical form: %v", err)
			}

			plain, _ := core.NewTypeRegistry(nil)
			_, issues := core.BuildGraph(fixture.index, plain)
			if len(issues) == 0 {
				t.Error("builds without its domain definition")
			}
			for _, issue := range issues {
				if issue.Code != "unknown_type" {
					t.Errorf("without its domain: %v", issue)
				}
			}

			used := map[string]bool{}
			for _, entity := range fixture.index.Entities {
				used[entity.Type] = true
			}
			for _, edge := range fixture.index.Relationships {
				used[edge.Type] = true
			}
			defined := 0
			for _, definition := range fixture.domain.EntityTypes {
				defined++
				if !used[definition.Name] {
					t.Errorf("defines %s and does not use it", definition.Name)
				}
			}
			for _, definition := range fixture.domain.RelationshipTypes {
				defined++
				if !used[definition.Name] {
					t.Errorf("defines %s and does not use it", definition.Name)
				}
			}
			if defined == 0 {
				t.Error("defines no domain type")
			}

			statuses := map[string]bool{}
			for _, entity := range fixture.index.Entities {
				statuses[entity.Status] = true
			}
			for _, edge := range fixture.index.Relationships {
				statuses[edge.Status] = true
			}
			for _, claim := range fixture.index.Claims {
				statuses[claim.Status] = true
			}
			if len(statuses) != len(core.ClaimStatuses) {
				t.Errorf("does not exercise every claim status: %v", statuses)
			}

			same(t, "domain subtypes under the core type they extend", entityIDs(fixture.graph.EntitiesOfCoreType("resource")), row.resourceIDs)

			if problems := core.CheckSourceAdapter(fixture.sourceAdapter); len(problems) != 0 {
				t.Errorf("adapter contract: %v", problems)
			}
			discovered := map[string]bool{}
			if err := fixture.sourceAdapter.Discover(context.Background(), func(item core.SourceItem) bool {
				discovered[item.Locator.Path] = true
				return true
			}); err != nil {
				t.Fatal(err)
			}
			var evidenceIDs []string
			for _, evidence := range fixture.index.Evidence {
				if evidence.Locator.SourceID != row.repositorySourceID {
					continue
				}
				evidenceIDs = append(evidenceIDs, evidence.ID)
				if !discovered[evidence.Locator.Path] {
					t.Errorf("cites %s, which the adapter does not list", evidence.Locator.Path)
				}
			}

			outcomes, failure := core.FetchEvidence(context.Background(), fixture.graph, evidenceIDs,
				map[string]core.SourceAdapter{row.repositorySourceID: fixture.sourceAdapter},
				core.FetchOptions{Limits: limits("maxDocuments", 100)})
			if failure != nil {
				t.Fatal(failure.Message)
			}
			if len(outcomes) != len(evidenceIDs) {
				t.Errorf("%d outcomes for %d evidence records", len(outcomes), len(evidenceIDs))
			}
			for _, outcome := range outcomes {
				switch outcome.Outcome {
				case core.OutcomeFetched:
				case core.OutcomeStale:
					// This is the hash to put in ground-truth/atlas-index.json.
					t.Errorf("%s: the source now hashes to %s", outcome.EvidenceID, core.ContentHashOf(string(outcome.Text)))
				default:
					t.Errorf("%s: %s", outcome.EvidenceID, outcome.Reason)
				}
			}

			context, failure := core.RetrieveContext(fixture.graph, core.RetrievalRequest{SeedIDs: []string{row.seedID}})
			if failure != nil {
				t.Fatal(failure.Message)
			}
			if context.Entities[0].ID != row.seedID || len(context.Entities) < 2 || context.Usage.EstimatedTokens > context.Limits.MaxTokens {
				t.Errorf("a default retrieval around the seed: %d entities, %d tokens", len(context.Entities), context.Usage.EstimatedTokens)
			}
			kinds := map[string]bool{}
			for _, gap := range context.Gaps {
				kinds[gap.Kind] = true
			}
			if !kinds["conflict"] || !kinds["unknown"] {
				t.Errorf("gaps: %v", kinds)
			}
		})
	}
}

// A non-infrastructure domain through the same core: hypotheses, datasets, analyses.
func TestResearchStudy(t *testing.T) {
	fixture := loadFixture(t, "synthetic-research-project", "src:study-folder")
	retrieve := func(seed string, depth int) *core.ContextBundle {
		context, failure := core.RetrieveContext(fixture.graph, core.RetrievalRequest{SeedIDs: []string{seed}, Limits: limits("maxDepth", depth)})
		if failure != nil {
			t.Fatal(failure.Message)
		}
		return context
	}

	context := retrieve("decision:sample-size", 1)
	same(t, "from the planned sample size to the decision that contradicts it", entityIDs(context.Entities), []string{"decision:sample-size", "decision:stop-recruitment"})
	if len(context.Relationships) != 1 || context.Relationships[0].Type != "contradicts" || context.Relationships[0].Status != core.Conflict {
		t.Errorf("relationships: %v", context.Relationships)
	}
	same(t, "gaps", context.Gaps, []core.Gap{
		{Kind: "conflict", RecordID: "claim:sample-size-conflict"},
		{Kind: "conflict", RecordID: "rel:stop-recruitment-contradicts-sample-size"},
	})

	context = retrieve("hypothesis:H1", 2)
	found := map[string]bool{}
	for _, entity := range context.Entities {
		found[entity.ID] = true
	}
	for _, edge := range context.Relationships {
		found[edge.Type] = true
	}
	var missing []string
	for _, want := range []string{"analysis:A1", "dataset:sleep-recall-v1", "risk:underpowered", "research:tests", "research:uses"} {
		if !found[want] {
			missing = append(missing, want)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("domain relationship types are not followed like any other: missing %v", missing)
	}

	for i := range fixture.index.Claims {
		claim := &fixture.index.Claims[i]
		if claim.ID != "claim:nap-group-rationale" {
			continue
		}
		if claim.Status != core.Unknown || len(core.ProvenanceOf(fixture.graph, &claim.Assertion).Evidence) != 0 {
			t.Error("the dropped nap group is not recorded as an unknown")
		}
		found["claim"] = true
	}
	if !found["claim"] {
		t.Error("claim missing")
	}
	same(t, "analyses under the core component type", entityIDs(fixture.graph.EntitiesOfCoreType("component")), []string{"analysis:A1"})
}
