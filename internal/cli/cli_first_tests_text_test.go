package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
)

// "Tests, nearest first" were in the order of their names, and of the three tests that set the
// timeout only one was among them (the eighth interviews). The tests whose text names the
// constant the question names, or every word of it, come first, and the context says so; where
// none does, it says the tests were chosen by the closeness of their names.
func TestTheTestsThatNameTheChangeInTheirTextComeFirst(t *testing.T) {
	files := append([]string{}, changeStartFiles...)
	files = append(files,
		"internal/cli/cli_aaa_test.go", "package cli\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
		"internal/cli/cli_bbb_test.go", "package cli\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n",
		"internal/cli/cli_parts_test.go", "package cli\n\nimport \"testing\"\n\nfunc TestParts(t *testing.T) { _ = defaultAskTimeout }\n",
		"internal/cli/cli_window_test.go", "package cli\n\nimport \"testing\"\n\n// The ask timeout is given to the model.\nfunc TestWindow(t *testing.T) {}\n",
		"internal/cli/render.go", "package cli\n\n// Draw draws.\nfunc Draw() {}\n",
		"internal/cli/cli_render_test.go", "package cli\n\nimport \"testing\"\n\nfunc TestDraw(t *testing.T) { Draw() }\n",
	)
	p := builtProject(t, files...)
	question := "ask のタイムアウトを変えると何が壊れるか"
	_, data := p.json("context", question)
	first := texts(at(data, "summary.changeImpact.firstTests"))
	if len(first) < 2 || first[0] != "internal/cli/cli_parts_test.go" || first[1] != "internal/cli/cli_window_test.go" {
		t.Errorf("the tests to look at first: %v", first)
	}
	if got := at(data, "summary.changeImpact.firstTestsBy"); got != "text" {
		t.Errorf("chosen by %v", got)
	}
	_, text, _ := p.atlas("--lang", "ja", "context", question)
	if !strings.Contains(text, "\n  本文で名指ししているテスト：internal/cli/cli_parts_test.go, internal/cli/cli_window_test.go") {
		t.Errorf("the context:\n%s", text)
	}
	// What no test names in its text: the nearest by what they use, each with why (the ninth
	// interviews).
	_, text, _ = p.atlas("context", "What breaks if render.go changes?")
	if !strings.Contains(text, "\n  Tests to look at first, the nearest by what they use: internal/cli/cli_render_test.go (uses Draw, which it declares), ") {
		t.Errorf("by names:\n%s", text)
	}
	_, impact, _ := p.atlas("impact", "internal/cli/serve.go")
	if !strings.Contains(impact, "  Look at first (7), the nearest by what they use:\n    internal/cli/cli_serve_test.go  (uses Serve, which it declares)\n") {
		t.Errorf("the impact:\n%s", impact)
	}
}

// The server reads no word of a text whose source lacks agentAccess (ADR 0102): the tests it
// looks at first are not chosen by their text there, and are when the source gives access.
func TestTheServerChoosesTestsByTheirTextOnlyWithAccess(t *testing.T) {
	files := append(append([]string{}, changeStartFiles...),
		"internal/cli/cli_parts_test.go", "package cli\n\nimport \"testing\"\n\nfunc TestParts(t *testing.T) { _ = defaultAskTimeout }\n")
	p := builtProject(t, files...)
	question := jsonx.Object{{Key: "question", Value: "ask のタイムアウトを変えると何が壊れるか"}, {Key: "full", Value: true}}
	s := p.mcp(BuiltInDomains)
	s.request("initialize", jsonx.Object{{Key: "protocolVersion", Value: "2025-06-18"}})
	if by := at(s.call("context", question).data, "summary.changeImpact.firstTestsBy"); by == query.TestsByText {
		t.Errorf("chosen by the text of a source without access")
	}
	p.write(".atlas/config.json", `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","description":"Fixture","agentAccess":true}]}`)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	s = p.mcp(BuiltInDomains)
	s.request("initialize", jsonx.Object{{Key: "protocolVersion", Value: "2025-06-18"}})
	if by := at(s.call("context", question).data, "summary.changeImpact.firstTestsBy"); by != query.TestsByText {
		t.Errorf("with access, chosen by %v", by)
	}
}
