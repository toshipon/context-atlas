package agent

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// TaskEmbed is the task of a request for vectors (ADR 0188).
const TaskEmbed = "embed"

// How many texts one request asks vectors for, and the longest text sent, in UTF-16 units.
const (
	embedBatch       = 32
	maxEmbeddingText = 2000
)

// Embed asks a provider for one vector per text, in the order of the texts. A request is the
// JSON `{"task":"embed","texts":[...]}` written to the provider; the answer must be
// `{"vectors":[[...],...]}`, one vector per text, all of one length, every number finite. What
// the provider answers otherwise is refused, and the error repeats none of it.
func Embed(ctx context.Context, provider Provider, texts []string) ([][]float64, error) {
	out := make([][]float64, 0, len(texts))
	dimensions := 0
	for start := 0; start < len(texts); start += embedBatch {
		batch := texts[start:min(start+embedBatch, len(texts))]
		prompt, _ := json.Marshal(map[string]any{"task": TaskEmbed, "texts": batch})
		answer, err := provider.Generate(ctx, Request{Task: TaskEmbed, Prompt: string(prompt), MaxOutputCharacters: 4 << 20})
		if err != nil {
			return nil, errors.New("the embedder failed")
		}
		var read struct {
			Vectors [][]float64 `json:"vectors"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(answer)), &read) != nil || len(read.Vectors) != len(batch) {
			return nil, errors.New("the embedder did not answer one vector per text")
		}
		for _, vector := range read.Vectors {
			if dimensions == 0 {
				dimensions = len(vector)
			}
			if len(vector) == 0 || len(vector) != dimensions {
				return nil, errors.New("the embedder answered vectors of different lengths")
			}
			for _, value := range vector {
				if math.IsNaN(value) || math.IsInf(value, 0) {
					return nil, errors.New("the embedder answered a number that is not finite")
				}
			}
			out = append(out, vector)
		}
	}
	return out, nil
}

// EmbeddingText is what is embedded of a record: its name, its description and the statements
// of the claims about it, each on a line. A claim with the status unknown says nothing of it,
// and a claim withheld names is left out (ADR 0099). It holds no line of a document.
func EmbeddingText(entity *core.Entity, claims []*core.Claim, withheld func(claimID string) bool) string {
	lines := []string{entity.Name}
	if entity.Description != "" {
		lines = append(lines, entity.Description)
	}
	for _, claim := range claims {
		if claim.Status == core.Unknown || withheld(claim.ID) {
			continue
		}
		lines = append(lines, claim.Statement)
	}
	return jstext.Slice16(strings.Join(lines, "\n"), maxEmbeddingText)
}
