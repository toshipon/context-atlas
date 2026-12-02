package integration

import (
	"path/filepath"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The words of the texts behind the evidence (ADR 0102) take no curated query of a fixture
// further from its entity: in the top five and first as often as the records alone put it.
func TestTheWordsOfTheTextsKeepTheCuratedQueries(t *testing.T) {
	for _, name := range []string{
		"synthetic-aws-project", "synthetic-research-project", "synthetic-code-project", "synthetic-japanese-project",
		"synthetic-azure-project", "synthetic-aws-terraform-project", "synthetic-cloudformation-project",
	} {
		t.Run(name, func(t *testing.T) {
			fixture := builtFixture(t, name)
			truth, failure, _ := storage.LoadIndex(filepath.Join(examples, name, "ground-truth"))
			alias := map[string]string{}
			if failure == nil && truth != nil {
				alias = aliases(truth, fixture.index)
			}
			parsed, err := jsonx.Parse(readText(t, filepath.Join(examples, name, "ground-truth", "search-queries.json")))
			if err != nil {
				t.Fatal(err)
			}
			rank := func(text, expected string, words query.Words) int {
				limit := 5.0
				result, failure := query.SearchIndex(fixture.index, query.SearchRequest{Query: text, Limit: &limit, Words: words})
				if failure != nil {
					t.Fatal(failure.Message)
				}
				for position, hit := range result.Hits {
					if hit.Entity.ID == expected {
						return position + 1
					}
				}
				return 0
			}
			var records, texts [2]int
			for _, entry := range parsed.([]any) {
				object := entry.(jsonx.Object)
				text, _ := object.Get("query")
				written, _ := object.Get("expect")
				expected := written.(string)
				if found, ok := alias[expected]; ok {
					expected = found
				}
				for i, words := range []query.Words{nil, fixture.words} {
					counts := &records
					if i == 1 {
						counts = &texts
					}
					if at := rank(text.(string), expected, words); at > 0 {
						counts[0]++
						if at == 1 {
							counts[1]++
						}
					} else if i == 1 && rank(text.(string), expected, nil) > 0 {
						t.Errorf("%q: %s leaves the top five with the words of the texts", text, expected)
					}
				}
			}
			t.Logf("%s: top 5 / top 1, records alone %d / %d, with the words of the texts %d / %d (%d texts)", name, records[0], records[1], texts[0], texts[1], len(fixture.words))
			if texts[0] < records[0] || texts[1] < records[1] {
				t.Errorf("the words of the texts take queries further from their entities: %v, %v", records, texts)
			}
		})
	}
}
