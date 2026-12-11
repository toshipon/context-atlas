package query

import (
	"math"
	"sort"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// Semantic search (ADR 0188): the vectors of records, computed on this machine by a program the
// owner names, ranked against the vector of a question and fused with keyword search by their
// reciprocal ranks. No vector is in the index; they are kept beside it and are derived from it.

// The constant of reciprocal rank fusion, and how many of the nearest vectors are ranked.
const (
	fusionConstant     = 60
	semanticCandidates = 50
)

// Cosine is the cosine of the angle between two vectors: 0 for vectors of different lengths or
// a zero vector.
func Cosine(a, b []float64) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		dot += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

// HybridRequest says how many hits to return and which records may be one.
type HybridRequest struct {
	Limit int
	// Nil for every type; otherwise only entities of these types.
	Types []string
	// Only entities whose front matter gives every one of these tags.
	Tags []string
}

// HybridHit is a record keyword search, its vector, or both found.
type HybridHit struct {
	Entity *core.Entity
	// The fused score: comparable within one search only.
	Score float64
	// The rank among the keyword hits and among the nearest vectors, from 1; 0 when it is not
	// among them.
	KeywordRank, SemanticRank int
	// The cosine of its vector and the question's; 0 when it has no vector.
	Similarity float64
}

// HybridResult is what a semantic search found.
type HybridResult struct {
	Query string
	Hits  []HybridHit
	// How many records have a vector.
	Embedded int
}

// Hybrid fuses the hits of a keyword search with the records nearest the vector of the question.
func Hybrid(index *core.Index, keyword *SearchResult, vectors map[string][]float64, question []float64, request HybridRequest) *HybridResult {
	var types map[string]bool
	if request.Types != nil {
		types = map[string]bool{}
		for _, name := range request.Types {
			types[name] = true
		}
	}
	var tagged map[string]bool
	if len(request.Tags) > 0 {
		tagged = taggedWithEvery(index, request.Tags)
	}
	entities := map[string]*core.Entity{}
	for i := range index.Entities {
		entity := &index.Entities[i]
		if (types == nil || types[entity.Type]) && (tagged == nil || tagged[entity.ID]) {
			entities[entity.ID] = entity
		}
	}
	hits := map[string]*HybridHit{}
	hit := func(id string) *HybridHit {
		if hits[id] == nil {
			hits[id] = &HybridHit{Entity: entities[id]}
		}
		return hits[id]
	}
	rank := 0
	for _, found := range keyword.Hits {
		if entities[found.Entity.ID] == nil {
			continue
		}
		rank++
		one := hit(found.Entity.ID)
		one.KeywordRank = rank
		one.Score += 1 / float64(fusionConstant+rank)
	}
	type near struct {
		id         string
		similarity float64
	}
	var nearest []near
	for id, vector := range vectors {
		if entities[id] == nil {
			continue
		}
		if similarity := Cosine(vector, question); similarity > 0 {
			nearest = append(nearest, near{id, similarity})
		}
	}
	sort.Slice(nearest, func(i, j int) bool {
		if nearest[i].similarity != nearest[j].similarity {
			return nearest[i].similarity > nearest[j].similarity
		}
		return nearest[i].id < nearest[j].id
	})
	for i, one := range nearest[:min(len(nearest), semanticCandidates)] {
		found := hit(one.id)
		found.SemanticRank = i + 1
		found.Similarity = one.similarity
		found.Score += 1 / float64(fusionConstant+i+1)
	}
	out := &HybridResult{Query: keyword.Query, Embedded: len(vectors)}
	for _, one := range hits {
		out.Hits = append(out.Hits, *one)
	}
	sort.Slice(out.Hits, func(i, j int) bool {
		if out.Hits[i].Score != out.Hits[j].Score {
			return out.Hits[i].Score > out.Hits[j].Score
		}
		return out.Hits[i].Entity.ID < out.Hits[j].Entity.ID
	})
	out.Hits = out.Hits[:min(len(out.Hits), request.Limit)]
	return out
}

// JSON returns the result as a JSON object.
func (r *HybridResult) JSON() any {
	hits := make([]any, len(r.Hits))
	for i, hit := range r.Hits {
		hits[i] = jsonx.Object{
			{Key: "id", Value: hit.Entity.ID},
			{Key: "type", Value: hit.Entity.Type},
			{Key: "name", Value: hit.Entity.Name},
			{Key: "status", Value: hit.Entity.Status},
			{Key: "score", Value: hit.Score},
			{Key: "keywordRank", Value: hit.KeywordRank},
			{Key: "semanticRank", Value: hit.SemanticRank},
			{Key: "similarity", Value: hit.Similarity},
		}
	}
	return jsonx.Object{
		{Key: "query", Value: r.Query},
		{Key: "semantic", Value: true},
		{Key: "embedded", Value: r.Embedded},
		{Key: "hits", Value: hits},
	}
}
