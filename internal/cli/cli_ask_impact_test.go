package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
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
		"\n影響（atlas impact file:internal/cli/ask.go）：コード 1 件・テスト 3 件・文書 0 件\n",
		"\n  本文で名指ししているテスト：internal/cli/cli_parts_test.go",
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
