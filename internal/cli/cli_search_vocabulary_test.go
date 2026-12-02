package cli

import (
	"strings"
	"testing"
)

// The words of failures and of redundancy find what the records say in English, and the search
// says which word of the table each hit was found by (ADR 0098, decision 5).
func TestTheWordsOfOperationsFindTheRecordsInEnglish(t *testing.T) {
	p := awsFixtureProject(t)
	for query, want := range map[string]string{
		"冗長":   "decision:adr-0005",
		"冗長化":  "decision:adr-0005",
		"災害":   "constraint:policies/disaster-recovery",
		"災害復旧": "constraint:policies/disaster-recovery",
	} {
		_, data := p.json("search", query)
		hits, _ := at(data, "hits").([]any)
		found := false
		for _, hit := range hits {
			found = found || at(hit, "id") == want
		}
		if !found {
			t.Errorf("%s does not find %s: %v", query, want, hits)
		}
	}
	_, text, _ := p.atlas("search", "冗長")
	if !strings.Contains(text, "冗長 → multi-az") {
		t.Errorf("does not say which word found it:\n%s", text)
	}
}
