package query

import (
	"math"
	"testing"
)

func TestCosine(t *testing.T) {
	if got := Cosine([]float64{1, 0}, []float64{2, 0}); math.Abs(got-1) > 1e-9 {
		t.Errorf("same direction: %v", got)
	}
	if got := Cosine([]float64{1, 0}, []float64{0, 3}); got != 0 {
		t.Errorf("at right angles: %v", got)
	}
	if got := Cosine([]float64{0, 0}, []float64{1, 0}); got != 0 {
		t.Errorf("a zero vector: %v", got)
	}
	if got := Cosine([]float64{1, 0}, []float64{1, 0, 0}); got != 0 {
		t.Errorf("of different lengths: %v", got)
	}
}

// Keyword and vector ranks are fused by their reciprocal ranks: a record both find comes first,
// then what either finds, and a record neither finds is not a hit (ADR 0188).
func TestHybridRanking(t *testing.T) {
	index := decisionsFixture()
	keyword, failure := SearchIndex(index, SearchRequest{Query: "queue"})
	if failure != nil {
		t.Fatal(failure)
	}
	vectors := map[string][]float64{
		"decision:adr-0003": {1, 0},
		"decision:adr-0004": {0.9, 0.1},
		"config:queue/size": {0, 1},
	}
	result := Hybrid(index, keyword, vectors, []float64{1, 0}, HybridRequest{Limit: 10, Types: []string{"decision"}})
	var got []string
	for _, hit := range result.Hits {
		got = append(got, hit.Entity.ID)
	}
	if len(got) < 2 || got[0] != "decision:adr-0003" {
		t.Errorf("hits: %v", got)
	}
	for _, hit := range result.Hits {
		if hit.Entity.ID == "config:queue/size" {
			t.Errorf("a type that was not asked for: %v", got)
		}
		if hit.Entity.ID == "decision:adr-0004" && (hit.SemanticRank != 2 || hit.KeywordRank != 0) {
			t.Errorf("adr-0004 found by its vector only: %+v", hit)
		}
	}
	if result.Embedded != 3 {
		t.Errorf("embedded %d", result.Embedded)
	}
}
