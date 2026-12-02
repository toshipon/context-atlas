package integration

import (
	"path/filepath"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/storage"
)

// M13: metadata search on the curated queries of each fixture, on the index `atlas index`
// builds from its files (ADR 0056). The queries were written before the search was, against the
// ground truth; they are not edited to make a number come out. A query whose entity the built
// index does not rank in the top 5, or does not hold, is a known gap.
//
// A ranking that puts five of the entities first at random would reach 5 / (number of
// entities).
func TestMetadataSearchQuality(t *testing.T) {
	for _, name := range []string{"synthetic-aws-project", "synthetic-research-project", "synthetic-code-project"} {
		t.Run(name, func(t *testing.T) {
			index := builtFixture(t, name).index
			truth, failure, err := storage.LoadIndex(filepath.Join(examples, name, "ground-truth"))
			if err != nil || failure != nil {
				t.Fatal(err, failure)
			}
			alias := aliases(truth, index)
			parsed, err := jsonx.Parse(readText(t, filepath.Join(examples, name, "ground-truth", "search-queries.json")))
			if err != nil {
				t.Fatal(err)
			}
			queries := parsed.([]any)
			if len(queries) != 20 {
				t.Fatalf("%d curated queries, want 20", len(queries))
			}
			ids := map[string]bool{}
			for _, entity := range index.Entities {
				ids[entity.ID] = true
			}
			top5, top1 := 0, 0
			var gaps []string
			limit := 5.0
			for _, entry := range queries {
				object := entry.(jsonx.Object)
				text, _ := object.Get("query")
				written, _ := object.Get("expect")
				// The entity of the built index that stands for the one the query was written for.
				expected := written
				if found, ok := alias[written.(string)]; ok {
					expected = found
				}
				result, failure := query.SearchIndex(index, query.SearchRequest{Query: text.(string), Limit: &limit, ForReader: true})
				if failure != nil {
					t.Fatal(failure.Message)
				}
				rank := 0
				for position, hit := range result.Hits {
					if hit.Entity.ID == expected {
						rank = position + 1
						break
					}
				}
				switch {
				case rank == 1:
					top1++
					top5++
				case rank > 1:
					top5++
				case !ids[expected.(string)]:
					gaps = append(gaps, text.(string)+": "+written.(string)+" is not in the index")
				default:
					gaps = append(gaps, text.(string)+": "+written.(string)+" is not in the top 5")
				}
			}
			if float64(top5)/float64(len(queries)) < 0.9 {
				gaps = append(gaps, "the expected entity is in the top 5 for less than 90% of the queries")
			}
			t.Logf("top 5: %d of %d, top 1: %d", top5, len(queries), top1)
			ratchet(t, "M13 "+name, gaps)
		})
	}
}
