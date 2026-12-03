package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
)

// Asked what a change of the timeout of ask breaks, ask explained how a decision used to behave
// and said nothing of what depends on the file (the eighth interviews). A question that asks what
// a change breaks is answered with what atlas impact says: the model is handed the start, the
// counts and the tests to look at first, and the reader is told them under the answer.
func TestAskHandsTheImpactOfAChangeToTheModel(t *testing.T) {
	files := append(append([]string{}, changeStartFiles...),
		"internal/cli/cli_parts_test.go", "package cli\n\nimport \"testing\"\n\nfunc TestParts(t *testing.T) { _ = defaultAskTimeout }\n")
	p := builtProject(t, files...)
	p.write(".atlas/config.json", `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","description":"Fixture","agentExtraction":true}]}`)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	fake := &agent.Fake{ID: "fake:silent", Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	question := "ask のタイムアウトを変えると何が壊れるか"
	_, data, _ := p.with(fake, "ask", question)
	if got := at(data, "changeImpact.targetId"); got != "file:internal/cli/ask.go" {
		t.Errorf("changeImpact = %v", at(data, "changeImpact"))
	}
	if len(fake.Requests) == 0 {
		t.Fatal("the model was not asked")
	}
	prompt := fake.Requests[0].Prompt
	for _, want := range []string{`"impact":`, `"targetId":"file:internal/cli/ask.go"`, `"firstTests":["internal/cli/cli_parts_test.go"`} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt does not hold %s:\n%s", want, prompt)
		}
	}
	_, text := p.withText(fake, "ask", question, "--lang", "ja")
	for _, want := range []string{
		"\n起点：internal/cli/ask.go（名前が質問の語をすべて含む定数 defaultAskTimeout を宣言したファイル）\n",
		"\n回答：internal/cli/ask.go を変えると、コード 1 件・テスト 3 件・文書 0 件に影響します（atlas impact が数えたもの）。",
		"まず見るテスト：internal/cli/cli_parts_test.go（本文で名指し）",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the answer does not say %q:\n%s", want, text)
		}
	}
	// A question about something else is not handed an impact.
	_, other, _ := p.with(fake, "ask", "ask のタイムアウトは何秒")
	if other.Has("changeImpact") {
		t.Errorf("a question of a value: %v", at(other, "changeImpact"))
	}
}

// What a model is handed of an impact names only what may be named to it: the code and the tests
// of a source that did not opt in are left out, and the start too (ADR 0029).
func TestTheImpactHandedToAModelNamesOnlyWhatMayBeNamed(t *testing.T) {
	change := &query.ChangeImpact{
		TargetID: "file:a.go", TargetName: "a.go", Start: query.StartNamed, Code: 2, Tests: 2,
		FirstCode: []string{"a", "secret/b"}, FirstCodeIDs: []string{"dir:a", "dir:secret/b"},
		FirstTests: []string{"a_test.go", "secret/b_test.go"}, FirstTestIDs: []string{"file:a_test.go", "file:secret/b_test.go"},
		FirstTestsBy: query.TestsByText, FirstTestsInText: 2,
	}
	named := func(id string) bool { return !strings.Contains(id, "secret/") }
	got := jsonx.Stringify(changeFact(change, named), 0)
	if strings.Contains(got, "secret/") || !strings.Contains(got, `"firstTests":["a_test.go"]`) || !strings.Contains(got, `"firstCode":["a"]`) {
		t.Errorf("handed: %s", got)
	}
	if fact := changeFact(change, func(string) bool { return false }); fact != nil {
		t.Errorf("a start that may not be named is handed: %v", fact)
	}
}
