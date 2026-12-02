package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/query"
)

func hitIDs(data any) []string {
	var out []string
	hits, _ := at(data, "hits").([]any)
	for _, hit := range hits {
		out = append(out, at(hit, "id").(string))
	}
	return out
}

// Search reads the words of the texts behind the evidence of documents, kept as hashes next to
// the index (ADR 0102): "Failover is automatic." is a line of ADR 0005 that no record says, and
// "reviewed at each release" one of the risks.
func TestSearchReadsTheTextBehindTheEvidence(t *testing.T) {
	p := awsFixtureProject(t)
	_, failure := p.json("search", "障害")
	if ids := hitIDs(failure); len(ids) == 0 || ids[0] != "decision:adr-0005" {
		t.Errorf("障害 finds %v", ids)
	}
	if why := at(failure, "hits.0.why.0"); at(why, "field") != "text" || at(why, "word") != "failover" {
		t.Errorf("why: %v", why)
	}
	_, release := p.json("search", "リリース")
	if ids := hitIDs(release); !strings.Contains(strings.Join(ids, " "), "file:docs/risks.md") {
		t.Errorf("リリース finds %v", ids)
	}
	// What is kept is hashes: no word of the text, and no file of code or configuration.
	words := p.read(".atlas/atlas-words.json")
	for _, said := range []string{"failover", "automatic", "release"} {
		if strings.Contains(words, said) {
			t.Errorf("the words file holds %q", said)
		}
	}
	parsed, ok := query.ParseWords(words)
	if !ok || len(parsed) == 0 {
		t.Fatalf("the words file: %.200s", words)
	}
	if !strings.Contains(words, query.WordHash("failover")) {
		t.Error("the hash of failover is not kept")
	}
}

// An update writes the words a full rebuild writes: a text is known by its hash (ADR 0102).
func TestAnUpdateWritesTheWordsAFullRebuildWrites(t *testing.T) {
	p := awsFixtureProject(t)
	p.write("docs/risks.md", p.read("docs/risks.md")+"\nA regional outage stops the orders service.\n")
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	updated := p.read(".atlas/atlas-words.json")
	if code, _, stderr := p.atlas("index", "--full"); code != 0 {
		t.Fatal(stderr)
	}
	if full := p.read(".atlas/atlas-words.json"); full != updated {
		t.Error("the words of an update are not those of a full rebuild")
	}
	_, found := p.json("search", "障害")
	if ids := hitIDs(found); !strings.Contains(strings.Join(ids, " "), "file:docs/risks.md") {
		t.Errorf("the new line is not read: %v", ids)
	}
}
