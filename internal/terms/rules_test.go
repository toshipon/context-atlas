package terms

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The sentences of the rules of decision records (ADR 0191) in Japanese. The explorer is held
// to the same file (packages/explorer/test/sentences.test.ts).
func TestTheSentencesOfRulesInJapanese(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "rule-sentences.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ English, Japanese string }
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, one := range cases {
		said := SentenceInJapanese(SentenceOf{Record: "claim", ID: "claim:decision:adr-0001/rule/x", Type: "decision"}, one.English)
		if said != one.Japanese {
			t.Errorf("%s\n said %s\n want %s", one.English, said, one.Japanese)
		}
	}
}
