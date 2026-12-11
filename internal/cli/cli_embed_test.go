package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/core"
)

// A stand-in for a multilingual model: each word of a few concepts counts in the dimension of
// its concept, whatever its language.
var concepts = [][]string{
	{"secret", "secrets", "秘密"},
	{"value", "values", "値"},
	{"withhold", "withheld", "伏せる"},
	{"queue", "キュー"},
	{"log", "logs", "ログ"},
}

func toyEmbedder() *agent.Fake {
	return &agent.Fake{ID: "fake:multilingual", Answer: func(request agent.Request) (string, error) {
		var asked struct {
			Texts []string `json:"texts"`
		}
		if err := json.Unmarshal([]byte(request.Prompt), &asked); err != nil {
			return "", err
		}
		vectors := make([][]float64, len(asked.Texts))
		for i, text := range asked.Texts {
			vector := make([]float64, len(concepts))
			lowered := strings.ToLower(text)
			for dimension, words := range concepts {
				for _, word := range words {
					vector[dimension] += float64(strings.Count(lowered, word))
				}
			}
			vectors[i] = vector
		}
		out, _ := json.Marshal(map[string]any{"vectors": vectors})
		return string(out), nil
	}}
}

var embedFiles = append(append([]string{}, decisionFiles...),
	"docs/adr/0004-withhold-secrets.md", "---\nid: adr-0004\nstatus: accepted\ndate: 2026-03-01\n---\n\n# ADR 0004: Withhold secret values\n\n## Context\n\nA value that looks like a secret was printed.\n\n## Decision\n\nWithhold such values from every output.\n",
)

func TestSemanticSearchFindsARecordInAnotherLanguage(t *testing.T) {
	p := builtProject(t, embedFiles...)
	fake := toyEmbedder()
	// Nothing is sent of a source that did not opt in.
	if code, data, _ := p.with(fake, "embed"); code == 0 || at(data, "error.code") != "no_source_opted_in" || len(fake.Requests) != 0 {
		t.Fatalf("embed without a source that opted in: %d %v", code, data)
	}
	p.write(".atlas/config.json", `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","description":"Fixture","agentExtraction":true}]}`)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	if code, data, _ := p.with(fake, "search", "秘密", "--semantic"); code == 0 || at(data, "error.code") != "no_embeddings" {
		t.Errorf("a semantic search before embed: %d %v", code, data)
	}
	code, data, _ := p.with(fake, "embed")
	expect(t, "exit code", code, 0)
	expect(t, "embedded", at(data, "embedded"), 4.0)
	expect(t, "computed", at(data, "computed"), 4.0)
	// What did not change is not computed again.
	_, data, _ = p.with(fake, "embed")
	expect(t, "computed again", at(data, "computed"), 0.0)

	// Keyword search finds only that the question asks for a decision, any decision; its
	// meaning finds the record.
	_, keyword, _ := p.with(fake, "search", "秘密の値を伏せる決定")
	if at(keyword, "hits.0.id") == "decision:adr-0004" {
		t.Errorf("keyword search found it first already: %v", at(keyword, "hits"))
	}
	_, semantic, _ := p.with(fake, "search", "秘密の値を伏せる決定", "--semantic")
	expect(t, "the record", at(semantic, "hits.0.id"), "decision:adr-0004")
	expect(t, "found by its meaning", at(semantic, "hits.0.semanticRank"), 1.0)

	_, text := p.withText(fake, "search", "秘密の値を伏せる決定", "--semantic")
	if !strings.HasPrefix(text, "decision:adr-0004  decision  ADR 0004: Withhold secret values  [confirmed_decision]  (words and meaning)\n") {
		t.Errorf("the text:\n%s", text)
	}
}

// A program that may send what it is given off this machine needs --allow-network, or the
// owner's word in the environment that it does not (ADR 0188).
func TestTheEmbedderStaysOnThisMachineByDefault(t *testing.T) {
	p := builtProject(t, embedFiles...)
	p.write(".atlas/config.json", `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","description":"Fixture","agentExtraction":true}]}`)
	_, data := p.json("embed", "--command", "some-embedder")
	expect(t, "refused", at(data, "error.code"), "network_not_allowed")
	code, _, stderr := p.atlas("embed")
	if code == 0 || !strings.Contains(stderr, "Name the program that computes vectors on this machine") {
		t.Errorf("without a program: %d %s", code, stderr)
	}
}

func TestSemanticSearchInJapanese(t *testing.T) {
	p := builtProject(t, embedFiles...)
	p.write(".atlas/config.json", `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","description":"Fixture","agentExtraction":true}]}`)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	fake := toyEmbedder()
	_, text := p.withText(fake, "embed", "--lang", "ja")
	if !strings.Contains(text, ".atlas/atlas-embeddings.json を書きました：レコード 4 件、うち 4 件を fake:multilingual で計算") {
		t.Errorf("embed:\n%s", text)
	}
	_, text = p.withText(fake, "search", "秘密の値を伏せる決定", "--semantic", "--lang", "ja")
	if !strings.HasPrefix(text, "decision:adr-0004  decision  ADR 0004: Withhold secret values  [確定した決定]  （語と意味）\n") {
		t.Errorf("search:\n%s", text)
	}
}

// A claim about a record of a source that opted in is sent only when its own evidence is all of
// sources that opted in: another source may say something of the record (the review of ADR 0188).
func TestOnlyClaimsOfSourcesThatOptedInAreEmbedded(t *testing.T) {
	stamp := "2026-01-01T00:00:00Z"
	ev := func(id, source string) core.Evidence {
		return core.Evidence{ID: id, Locator: core.Locator{SourceID: source, Path: "a.md"}, Revision: "r1", ContentHash: "sha256:" + strings.Repeat("0", 64), CapturedAt: stamp, Availability: "available"}
	}
	asserted := func(status string, evidence ...string) core.Assertion {
		if evidence == nil {
			evidence = []string{}
		}
		return core.Assertion{Status: status, EvidenceIDs: evidence, Confidence: 1, AssertedBy: core.Asserter{Kind: "extractor", ID: "x"}, CreatedAt: stamp, UpdatedAt: stamp}
	}
	index := &core.Index{
		Sources:  []core.Source{{ID: "src:open", Adapter: "filesystem", Description: "o", Availability: "available"}, {ID: "src:closed", Adapter: "filesystem", Description: "c", Availability: "available"}},
		Evidence: []core.Evidence{ev("ev:open", "src:open"), ev("ev:closed", "src:closed")},
		Entities: []core.Entity{{ID: "decision:a", Type: "decision", Name: "A", Assertion: asserted(core.ConfirmedDecision, "ev:open")}},
		Claims: []core.Claim{
			{ID: "claim:open", SubjectIDs: []string{"decision:a"}, Statement: "From the open source.", Assertion: asserted(core.ConfirmedFact, "ev:open")},
			{ID: "claim:closed", SubjectIDs: []string{"decision:a"}, Statement: "From the closed source.", Assertion: asserted(core.ConfirmedFact, "ev:closed")},
			{ID: "claim:none", SubjectIDs: []string{"decision:a"}, Statement: "Of no source.", Assertion: asserted(core.Inference)},
		},
	}
	registry, _ := core.NewTypeRegistry(nil)
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal(issues)
	}
	text := agent.EmbeddingText(graph.Entity("decision:a"), graph.ClaimsAbout("decision:a"), notToBeSent(graph, map[string]bool{"src:open": true}))
	if text != "A\nFrom the open source." {
		t.Errorf("%q", text)
	}
}
