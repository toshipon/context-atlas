package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

func vectorsFake(dimensions int) *Fake {
	return &Fake{ID: "fake:embedder", Answer: func(request Request) (string, error) {
		var asked struct {
			Task  string   `json:"task"`
			Texts []string `json:"texts"`
		}
		if err := json.Unmarshal([]byte(request.Prompt), &asked); err != nil || asked.Task != TaskEmbed {
			return "", err
		}
		vectors := make([][]float64, len(asked.Texts))
		for i, text := range asked.Texts {
			vector := make([]float64, dimensions)
			vector[len(text)%dimensions] = 1
			vectors[i] = vector
		}
		out, _ := json.Marshal(map[string]any{"vectors": vectors})
		return string(out), nil
	}}
}

func TestEmbedAsksInBatchesAndKeepsTheOrder(t *testing.T) {
	fake := vectorsFake(3)
	texts := make([]string, embedBatch+2)
	for i := range texts {
		texts[i] = strings.Repeat("a", i)
	}
	vectors, err := Embed(context.Background(), fake, texts)
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.Requests) != 2 || len(vectors) != len(texts) {
		t.Fatalf("%d requests, %d vectors", len(fake.Requests), len(vectors))
	}
	if vectors[4][4%3] != 1 {
		t.Errorf("vector 4: %v", vectors[4])
	}
	if fake.Requests[0].Task != TaskEmbed {
		t.Errorf("task %q", fake.Requests[0].Task)
	}
}

func TestEmbedRefusesWhatCannotBeAVector(t *testing.T) {
	for name, answer := range map[string]string{
		"not JSON":            "here are your vectors",
		"too few":             `{"vectors":[[1,0]]}`,
		"of different length": `{"vectors":[[1,0],[1,0,0]]}`,
		"empty":               `{"vectors":[[],[]]}`,
	} {
		fake := &Fake{ID: "fake:broken", Answer: func(Request) (string, error) { return answer, nil }}
		if _, err := Embed(context.Background(), fake, []string{"a", "b"}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// What is embedded of a record is what the index says of it, never a line of a document, and
// never a claim whose lines are withheld (ADR 0099).
func TestTheTextOfARecordToEmbed(t *testing.T) {
	entity := &core.Entity{ID: "decision:adr-0001", Type: "decision", Name: "ADR 0001: Keep secrets out", Description: "Values are withheld."}
	claims := []*core.Claim{
		{ID: "claim:decision:adr-0001/context", Statement: "Context: Keys leaked once."},
		{ID: "claim:decision:adr-0001/withheld", Statement: "The value is AKIA-like."},
		{ID: "claim:decision:adr-0001/gap", Statement: "Not recorded.", Assertion: core.Assertion{Status: core.Unknown}},
	}
	got := EmbeddingText(entity, claims, func(id string) bool { return strings.HasSuffix(id, "/withheld") })
	want := "ADR 0001: Keep secrets out\nValues are withheld.\nContext: Keys leaked once."
	if got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
