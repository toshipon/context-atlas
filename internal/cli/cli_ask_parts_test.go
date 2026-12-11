package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A question that asks two things is searched for each (ADR 0161), and a decision is sent by the
// lines its decision cites, not by the first lines of its document: the document holds, far
// below, a word that suggests a secret, which keeps the whole of it from being sent.
func TestAskFindsTheDecisionOfEachPartOfAQuestion(t *testing.T) {
	filler := strings.Repeat("More notes on the walk.\n\n", 30)
	p := newProject(t, `{"version":1,"sources":[
  {"id":"src:docs","adapter":"filesystem","root":".","description":"Docs","sections":true,"agentExtraction":true}]}`,
		"docs/adr/0014-incremental-index.md", "# ADR 0014: The incremental index\n\n- Status: accepted\n\n## Context\n\nA full rebuild of a large project is slow.\n\n## Decision\n\nAn update writes what a full rebuild writes, and keeps what it read.\n\n## Consequences\n\n"+filler+"The credential of a remote source is never kept.\n",
		"docs/release.md", "# Release\n\n## Before a release\n\nCheck that every test is green before a release.\n",
		"scripts/release-evidence.ts", "// The evidence of a release: what was run.\nexport const evidence = 'release';\n",
	)
	p.with(nil, "index")
	_, data, _ := p.with(agent.NewFakeExplainer(), "ask", "差分インデックスを採用した理由と、リリース前に確認すべきことは", "--dry-run")
	excerpts, _ := at(data, "excerpts").([]any)
	var paths []string
	decided, release := -1, -1
	for i, excerpt := range excerpts {
		path := at(excerpt, "path").(string)
		paths = append(paths, path)
		if path == "docs/adr/0014-incremental-index.md" && at(excerpt, "lines.start") != 1.0 && decided < 0 {
			decided = i
		}
		if path == "docs/release.md" && release < 0 {
			release = i
		}
	}
	if decided != 0 || release < 0 {
		t.Errorf("the excerpts: %v (the decision at %d, the release at %d)", paths, decided, release)
	}
}

// A line of a text that reads as if it gave a secret is left out of what is sent, and the rest
// of the text is sent (ADR 0161, the owner: "secret らしい語を含む行を伏せる"): the code that sets
// the timeout of a command is sent from the line that sets it, and the dry run names the line it
// left out and why.
func TestAskSendsATextWithoutTheLinesThatReadAsASecret(t *testing.T) {
	code := "package cli\n\n// Package cli is the command line.\n\nconst (\n\tdefaultAskTimeout = 120\n)\n\n" +
		strings.Repeat("// More of the command line.\n", 40) + "var example = \"api_key = Inv3nted-77-Zq\"\n"
	p := newProject(t, `{"version":1,"sources":[
  {"id":"src:code","adapter":"filesystem","root":".","description":"Code","sections":true,"agentExtraction":true}]}`,
		"README.md", "# Tool\n\n## atlas ask\n\n`atlas ask` answers a question.\n",
		"internal/cli/ask.go", code,
	)
	p.with(nil, "index")
	_, data, _ := p.with(agent.NewFakeExplainer(), "ask", "ask のタイムアウトは何秒ですか", "--dry-run")
	excerpts, _ := at(data, "excerpts").([]any)
	sent := false
	for _, excerpt := range excerpts {
		if at(excerpt, "path") == "internal/cli/ask.go" {
			start, _ := at(excerpt, "lines.start").(float64)
			end, _ := at(excerpt, "lines.end").(float64)
			sent = start <= 6 && 6 <= end
		}
	}
	if !sent {
		t.Errorf("the line of the timeout is not sent: %v", excerpts)
	}
	_, text := p.withText(agent.NewFakeExplainer(), "--lang", "ja", "ask", "ask のタイムアウトは何秒ですか", "--dry-run")
	if !strings.Contains(text, "internal/cli/ask.go") || !strings.Contains(text, "49") || !strings.Contains(text, "secret らしい") {
		t.Errorf("the dry run does not name the line it left out:\n%s", text)
	}
}

// Of a text with a detected secret a line is left out also when only the rest of the document says
// that the secret is on it: a value given before with its word and then again with none, the default
// of a variable named for it, a line of a key whose first line is elsewhere (ADR 0189).
func TestAskSendsNoLineThatOnlyItsDocumentShowsToHoldASecret(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[
  {"id":"src:code","adapter":"filesystem","root":".","description":"Code","sections":true,"agentExtraction":true}]}`,
		"README.md", "# Tool\n\n## Console\n\nThe console password is "+shortSecret+" today.\n\n"+strings.Repeat("Filler.\n\n", 5)+
			"## Reaching the gateway\n\nThe gateway is reached on port 8443.\n\nThen type "+shortSecret+" and wait.\n",
		"docs/keys.md", "# Signing\n\nHow the gateway signs.\n\n-----BEGIN ENCRYPTED KEY-----\n"+keyLineOfPEM+"\n\n## Gateway rotation\n\n"+keyLineOfPEM+"\n-----END ENCRYPTED KEY-----\n",
	)
	p.with(nil, "index")
	for _, question := range []string{"How is the gateway reached?", "gateway rotation"} {
		provider := agent.NewFakeExplainer()
		_, data, _ := p.with(provider, "ask", question, "--dry-run")
		shown := jsonx.Stringify(data, 0)
		p.with(provider, "ask", question)
		shown += fmt.Sprint(provider.Requests)
		if strings.Contains(shown, shortSecret) || strings.Contains(shown, keyLineOfPEM) {
			t.Errorf("%s: a secret is sent: %s", question, shown)
		}
		if question == "How is the gateway reached?" && !strings.Contains(shown, "port 8443") {
			t.Errorf("the rest of the text is not sent: %s", shown)
		}
	}

	// Once the document changed nothing of such a text is sent, as of any that changed.
	p.write("README.md", strings.Replace(p.read("README.md"), "port 8443", "port 9999", 1))
	provider := agent.NewFakeExplainer()
	p.with(provider, "ask", "How is the gateway reached?")
	if strings.Contains(fmt.Sprint(provider.Requests), "port 9999") {
		t.Error("a text that changed is sent")
	}
}
