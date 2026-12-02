package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// The sheet of `ask --dry-run --report` names the lines it left out and why: the lines on which
// the index withholds a value, and the lines of a source that did not opt in. Never their text
// (ADR 0109).
func TestTheSheetOfADryRunNamesTheLinesLeftOut(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[`+
		`{"id":"src:infra","adapter":"filesystem","root":"infra","description":"Infrastructure","agentExtraction":true},`+
		`{"id":"src:docs","adapter":"filesystem","root":"docs","description":"Documents"}]}`,
		"infra/main.tf", "variable \"db_password\" {\n  description = \"Password of the orders database\"\n  sensitive   = true\n  default     = \"invented-secret-4Fd\"\n}\n\n"+
			"resource \"aws_db_instance\" \"orders\" {\n  identifier        = \"orders\"\n  allocated_storage = 20\n  password          = var.db_password\n}\n",
		"docs/orders.md", "# Orders database\n\nThe orders database keeps the orders. Its password is set by db_password.\n",
	)
	p.catalog = BuiltInDomains
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	model := &agent.Fake{ID: "fake:recording", Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	code, data, printed := p.with(model, "ask", "What is the password of the orders database?", "--dry-run", "--report", "ask.md")
	if code != 0 {
		t.Fatalf("ask: %s", printed)
	}
	sheet := p.read("ask.md")
	for _, want := range []string{
		"Lines left out, with the reason; their text is not shown:",
		"| src:infra | main.tf | whole file | value withheld on lines 1-5 (sensitive) |",
		"| src:docs | orders.md | whole file | source without agentExtraction |",
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("the sheet lacks %q:\n%s", want, sheet)
		}
	}
	left := jsonx.Stringify(at(data, "leftOut"), 0)
	for _, want := range []string{
		`{"sourceId":"src:infra","path":"main.tf","start":null,"end":null,"reason":"withheld","withheldAt":[{"start":1,"end":5}]}`,
		`{"sourceId":"src:docs","path":"orders.md","start":null,"end":null,"reason":"not_opted_in"}`,
	} {
		if !strings.Contains(left, want) {
			t.Errorf("--json lacks %s: %s", want, left)
		}
	}
	if strings.Contains(sheet+printed, "invented-secret-4Fd") {
		t.Error("a withheld value is in the sheet")
	}
	_, text := p.withText(model, "ask", "What is the password of the orders database?", "--dry-run")
	if !strings.Contains(text, "Left out: src:infra main.tf whole file (value withheld on lines 1-5 (sensitive))") {
		t.Errorf("the text of the dry run:\n%s", text)
	}

	// In Japanese.
	var ja strings.Builder
	Main([]string{"ask", "What is the password of the orders database?", "--dry-run", "--lang", "ja"}, IO{Cwd: p.directory, Stdout: func(text string) { ja.WriteString(text) },
		Stderr: func(string) {}, Now: func() string { return p.now }, Catalog: BuiltInDomains, Provider: model})
	if !strings.Contains(ja.String(), "除いた行：src:infra main.tf ファイル全体（1-5 行で値を伏せている（sensitive））") {
		t.Errorf("the Japanese text of the dry run:\n%s", ja.String())
	}
	p.with(model, "ask", "What is the password of the orders database?", "--dry-run", "--report", "ask-ja.md", "--lang", "ja")
	sheet = p.read("ask-ja.md")
	for _, want := range []string{"除いた行（理由つき。本文は表示しません）：", "| src:infra | main.tf | ファイル全体 | 1-5 行で値を伏せている（sensitive） |", "| src:docs | orders.md | ファイル全体 | agentExtraction のないソース |"} {
		if !strings.Contains(sheet, want) {
			t.Errorf("the Japanese sheet lacks %q:\n%s", want, sheet)
		}
	}
}
