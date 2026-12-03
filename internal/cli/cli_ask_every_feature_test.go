package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
)

// A made-up tool whose README shows three commands, and a decision.
var everyFeatureFiles = []string{
	"go.mod", "module example.com/kumo\n\ngo 1.26\n",
	"README.md", "# Kumo (synthetic)\n\nKumo is a made-up tool.\n\n## Usage\n\n```sh\nkumo init     # writes the configuration\nkumo index    # reads the files\nkumo search x # finds words\n```\n",
	"docs/adr/0001-files.md", "# ADR 0001: Use files\n\n## Status\n\nAccepted\n\n## Decision\n\nWe keep the index in a file.\n",
}

// Asked to list every command of atlas, ask named four and did not say there were 17; only a
// question of decisions was told the answer may be a part (the eighth interviews). A question that
// asks for all of the features, or how many there are, is told how many the records hold and
// where every one is listed, whether or not anything answered it; when nothing did, that is where
// it is pointed.
func TestAQuestionForEveryFeatureIsToldHowManyThereAre(t *testing.T) {
	p := builtProject(t, everyFeatureFiles...)
	p.write(".atlas/config.json", `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","description":"Fixture","agentExtraction":true,"features":true}]}`)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	silent := &agent.Fake{ID: "fake:silent", Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	_, data, _ := p.with(silent, "ask", "kumo のコマンドを全部挙げて")
	whole, _ := at(data, "whole").([]any)
	if len(whole) != 1 || at(whole[0], "kind") != "feature" || at(whole[0], "count") != 3.0 {
		t.Errorf("whole = %v", at(data, "whole"))
	}
	_, text := p.withText(silent, "ask", "kumo のコマンドを全部挙げて", "--lang", "ja")
	if !strings.Contains(text, "記録には機能が 3 件あります。すべては atlas features と explorer の #/overview で一覧できます。") {
		t.Errorf("nothing answered, and the reader is not pointed to the whole list:\n%s", text)
	}
	if strings.Contains(text, "決定の記録（ADR）") || strings.Contains(text, "この答えは一部かもしれません") {
		t.Errorf("a question that lists is pointed to write a reason, or told it has a part:\n%s", text)
	}
	_, english := p.withText(silent, "ask", "How many commands does kumo have?")
	if !strings.Contains(english, "The records hold 3 features: atlas features and the explorer on #/overview list every one.") {
		t.Errorf("in English:\n%s", english)
	}
	// With an answer, it may be a part.
	_, answered := p.withText(agent.NewFakeExplainer(), "ask", "List all the commands of kumo", "--lang", "ja")
	if !strings.Contains(answered, "機能が 3 件") {
		t.Errorf("with an answer:\n%s", answered)
	}
}
