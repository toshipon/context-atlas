package integration

import (
	"context"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/evaluation/fixtures"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/sourcefs"
)

// The measures of the specification are taken on the index a reader gets: the fixture's
// `source/`, indexed by `atlas init` and `atlas index` (ADR 0056). The ground truth is what that
// index is compared with. What it does not hold yet is listed by hand in knownGapsFile; a test
// fails when a gap that is not listed appears, and when a listed one is gone, so that the list
// only shrinks and says what is left.
//
// The index is built as `atlas init` leaves it: with the sections of documents and without
// features (ADR 0062, ADR 0095). Since the sections are records, a query of the AWS fixture and two
// of the code fixture are out of the top 5: the heading of a decision record and its Context,
// Decision and Consequences are hits next to the decision. Those three are listed as gaps; left
// to do is to rank a section after the record of its document (ADR 0095).
const knownGapsFile = "../../testdata/built-index-gaps.json"

type built struct {
	index *core.Index
	graph *core.Graph
	// The words of the texts behind the evidence (ADR 0102).
	words query.Words
}

var (
	builtOnce  sync.Mutex
	builtCache = map[string]built{}
)

// builtFixture is the index the pipeline builds from a fixture's files, built once per run.
func builtFixture(t *testing.T, name string) built {
	t.Helper()
	builtOnce.Lock()
	defer builtOnce.Unlock()
	if cached, ok := builtCache[name]; ok {
		return cached
	}
	index, graph, words, err := fixtures.BuiltWithWords(filepath.Join(examples, name))
	if err != nil {
		t.Fatal(err)
	}
	builtCache[name] = built{index, graph, words}
	return builtCache[name]
}

// ratchet holds the gaps a measure found to those listed for it in knownGapsFile.
func ratchet(t *testing.T, key string, found []string) {
	t.Helper()
	parsed, err := jsonx.Parse(readText(t, knownGapsFile))
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	value, present := parsed.(jsonx.Object).Get(key)
	if !present {
		t.Fatalf("%s lists nothing for %q; add the key, with [] when nothing is missing", knownGapsFile, key)
	}
	for _, entry := range value.([]any) {
		listed[entry.(string)] = true
	}
	seen := map[string]bool{}
	for _, gap := range found {
		seen[gap] = true
		if !listed[gap] {
			t.Errorf("%s: a new gap of the built index, not in %s: %q", key, filepath.Base(knownGapsFile), gap)
		}
	}
	var closed []string
	for gap := range listed {
		if !seen[gap] {
			closed = append(closed, gap)
		}
	}
	sort.Strings(closed)
	for _, gap := range closed {
		t.Errorf("%s: no longer a gap of the built index; remove it from %s: %q", key, filepath.Base(knownGapsFile), gap)
	}
	t.Logf("%s: %d known gaps", key, len(found))
}

// aliases maps each entity of the ground truth to the entity of the built index that stands for
// it: the one with its ID, or else the one entity of its type whose name holds the other's, or is
// held in it, without case. The pipeline mints its own IDs; the ground truth names a project
// `project:orders` where the pipeline names it after the title of its README.
func aliases(truth, index *core.Index) map[string]string {
	out := map[string]string{}
	ids := map[string]bool{}
	for _, entity := range index.Entities {
		ids[entity.ID] = true
	}
	for _, wanted := range truth.Entities {
		if ids[wanted.ID] {
			out[wanted.ID] = wanted.ID
			continue
		}
		var found []string
		for _, entity := range index.Entities {
			a, b := strings.ToLower(entity.Name), strings.ToLower(wanted.Name)
			if entity.Type == wanted.Type && (strings.Contains(a, b) || strings.Contains(b, a)) {
				found = append(found, entity.ID)
			}
		}
		if len(found) == 1 {
			out[wanted.ID] = found[0]
		}
	}
	return out
}

func edgeKey(edge core.Relationship) string { return edge.From + " " + edge.Type + " " + edge.To }

// claimKey names a claim by what a reader asks of it: its status and what it is about.
func claimKey(claim core.Claim) string {
	subjects := append([]string(nil), claim.SubjectIDs...)
	sort.Strings(subjects)
	return claim.Status + " about " + strings.Join(subjects, ", ")
}

// What of the ground truth the built index holds: its entities by ID, its relationships by their
// ends and type, and the claims a reader most needs to be told (conflicts, unknowns, proposals,
// decisions) by status and subjects. The records of files and directories the pipeline adds are
// not counted against it.
func TestTheBuiltIndexAgainstTheGroundTruth(t *testing.T) {
	for _, row := range []struct{ name, sourceID string }{
		{"synthetic-aws-project", "src:orders-repo"},
		{"synthetic-research-project", "src:study-folder"},
		{"synthetic-code-project", "src:inventory-repo"},
	} {
		name := row.name
		t.Run(name, func(t *testing.T) {
			truth := loadFixture(t, name, row.sourceID)
			index := builtFixture(t, name).index
			alias := aliases(truth.index, index)
			as := func(id string) string {
				if found, ok := alias[id]; ok {
					return found
				}
				return id
			}
			entities, edges, claims := map[string]bool{}, map[string]bool{}, map[string]bool{}
			for _, entity := range index.Entities {
				entities[entity.ID] = true
			}
			for _, edge := range index.Relationships {
				edges[edgeKey(edge)] = true
			}
			for _, claim := range index.Claims {
				claims[claimKey(claim)] = true
			}
			var missing []string
			for _, entity := range truth.index.Entities {
				if !entities[as(entity.ID)] {
					missing = append(missing, "entity "+entity.ID)
				}
			}
			// A gap is named by the IDs of the ground truth, which do not change.
			for _, edge := range truth.index.Relationships {
				built := edge
				built.From, built.To = as(edge.From), as(edge.To)
				if !edges[edgeKey(built)] {
					missing = append(missing, "relationship "+edgeKey(edge))
				}
			}
			for _, claim := range truth.index.Claims {
				built := claim
				built.SubjectIDs = make([]string, len(claim.SubjectIDs))
				for i, id := range claim.SubjectIDs {
					built.SubjectIDs[i] = as(id)
				}
				switch claim.Status {
				case core.Conflict, core.Unknown, core.Proposal, core.ConfirmedDecision:
					if !claims[claimKey(built)] {
						missing = append(missing, "claim "+claimKey(claim))
					}
				}
			}
			ratchet(t, "truth "+name, missing)
		})
	}
}

// M8 on the index a reader gets: each fixture's files, indexed by the same command line with no
// change for its domain, give the records the fixture suite asks for. What the suite asks that
// the built index does not give is a known gap. The research fixture has no row: no extractor of
// its domain is written, and its built index is not part of M8 (ADR 0058, decision 3).
func TestFixtureContractOnTheBuiltIndex(t *testing.T) {
	for _, row := range []struct {
		name, seedID string
		resourceIDs  []string
	}{
		{"synthetic-aws-project", "config:infra/aws_db_instance.orders/backup_retention_period",
			[]string{"resource:infra/aws_db_instance.orders", "resource:infra/aws_ecs_service.api", "resource:infra/aws_security_group.db"}},
		{"synthetic-code-project", "package:inventory", []string{}},
	} {
		t.Run(row.name, func(t *testing.T) {
			fixture := builtFixture(t, row.name)
			var gaps []string
			if got := entityIDs(fixture.graph.EntitiesOfCoreType("resource")); !reflect.DeepEqual(got, row.resourceIDs) {
				gaps = append(gaps, "resources: ["+strings.Join(got, ", ")+"]")
			}

			// Every piece of evidence points at the files as they are.
			var evidenceIDs []string
			adapters := map[string]core.SourceAdapter{}
			for _, source := range fixture.index.Sources {
				adapter, err := sourcefs.New(sourcefs.Options{SourceID: source.ID, Root: filepath.Join(examples, row.name, "source"), Revision: "fixture-1"})
				if err != nil {
					t.Fatal(err)
				}
				adapters[source.ID] = adapter
			}
			for _, evidence := range fixture.index.Evidence {
				evidenceIDs = append(evidenceIDs, evidence.ID)
			}
			outcomes, failure := core.FetchEvidence(context.Background(), fixture.graph, evidenceIDs, adapters,
				core.FetchOptions{Limits: limits("maxDocuments", 100)})
			if failure != nil {
				t.Fatal(failure.Message)
			}
			for _, outcome := range outcomes {
				if outcome.Outcome != core.OutcomeFetched {
					t.Errorf("%s: %s %s", outcome.EvidenceID, outcome.Outcome, outcome.Reason)
				}
			}

			if fixture.graph.Entity(row.seedID) == nil {
				gaps = append(gaps, "the seed "+row.seedID+" is not in the index")
			} else {
				context, failure := core.RetrieveContext(fixture.graph, core.RetrievalRequest{SeedIDs: []string{row.seedID}})
				if failure != nil {
					t.Fatal(failure.Message)
				}
				if context.Usage.EstimatedTokens > context.Limits.MaxTokens || len(context.Entities) < 2 {
					t.Errorf("a default retrieval around the seed: %d entities, %d tokens", len(context.Entities), context.Usage.EstimatedTokens)
				}
				kinds := map[string]bool{}
				for _, gap := range context.Gaps {
					kinds[gap.Kind] = true
				}
				for _, kind := range []string{"conflict", "unknown"} {
					if !kinds[kind] {
						gaps = append(gaps, "a retrieval around the seed names no "+kind)
					}
				}
			}
			ratchet(t, "M8 "+row.name, gaps)
		})
	}
}
